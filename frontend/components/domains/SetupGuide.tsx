"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { ArrowLeft, ArrowUpRight, Globe, Inbox, Loader2, Send } from "lucide-react";
import { useDomain } from "@/lib/context/DomainContext";
import { Button, buttonStyles } from "@/components/ui/Button";
import { Select } from "@/components/ui/Field";
import { segmentItem, segmentTrack } from "@/components/ui/Segmented";
import { EmptyState } from "@/components/ui/EmptyState";
import { CopyField } from "@/components/ui/CopyButton";
import { CodeBlock } from "@/components/ui/CodeBlock";
import { useAuth } from "@/lib/context/AuthContext";
import { CloudflareConnect } from "@/components/domains/CloudflareConnect";

// One Worker serves every domain, the same one Connect automatically deploys.
// Each domain's signing secret is its own secret in it, named by secretName.
const WORKER = "mailservice-inbound";

// The Worker's secret for domain: HMAC_KEY_ and the domain in capitals with
// "-" as "__" and "." as "_" (worker/index.js reads the same name)
function secretName(domain: string) {
    return "HMAC_KEY_" + domain.toUpperCase().replace(/-/g, "__").replace(/\./g, "_");
}

// addresses makes Wrangler set the domains' catch-alls to this Worker on
// deploy (Wrangler 4.113 or later), which is step 5 done for you. It lists
// every domain the Worker serves.
function wranglerToml(domain: string) {
    return `name = "${WORKER}"
main = "index.js"
compatibility_date = "2025-01-01"
# One entry per domain this Worker serves; keep the ones already here
addresses = ["*@${domain}"]`;
}

function cliCommands(domain: string) {
    return `npx wrangler login
npx wrangler deploy
npx wrangler secret put ${secretName(domain)}   # paste the signing secret from step 4
npx wrangler secret put INBOUND_API   # paste the inbound URL from step 4 (once)`;
}

// Deep links into the Cloudflare dashboard; they survive menu renames better
// than written paths do
const LINKS = {
    dashboard: "https://dash.cloudflare.com/",
    emailRouting: "https://dash.cloudflare.com/?to=/:account/email-service/routing",
    workers: "https://dash.cloudflare.com/?to=/:account/workers-and-pages",
    routingDocs: "https://developers.cloudflare.com/email-service/get-started/route-emails/",
    workerDocs: "https://developers.cloudflare.com/email-service/api/route-emails/email-handler/",
};

function Code({ children }: { children: React.ReactNode }) {
    return <code className="rounded bg-muted px-1 py-0.5 font-mono text-[12px] text-foreground">{children}</code>;
}

// A location in the Cloudflare dashboard, e.g. Compute › Email Service
function Where({ path }: { path: string[] }) {
    return <span className="font-medium text-foreground">{path.join(" › ")}</span>;
}

function External({ href, children }: { href: string; children: React.ReactNode }) {
    return (
        <a href={href} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-0.5 font-medium text-foreground underline underline-offset-4">
            {children}
            <ArrowUpRight className="h-3 w-3" />
        </a>
    );
}

// One step of the sequence. A rail runs from its number down to the next step,
// so the order reads at a glance without boxing each step.
function Step({ n, title, id, children }: { n: number; title: string; id?: string; children: React.ReactNode }) {
    return (
        <li id={id} className="group relative scroll-mt-6 pb-10 pl-10 last:pb-0">
            <span className="absolute bottom-1 left-[11.5px] top-8 w-px bg-border group-last:hidden" aria-hidden />
            <span className="absolute left-0 top-0 flex h-6 w-6 items-center justify-center rounded-full bg-secondary text-xs font-medium tabular-nums">
                {n}
            </span>
            <h3 className="pt-[3px] text-sm font-medium leading-tight">{title}</h3>
            <div className="mt-3 space-y-3 text-[13px] leading-relaxed text-muted-foreground">{children}</div>
        </li>
    );
}

const problems: { signal: string; fix: (domain: string) => React.ReactNode }[] = [
    { signal: "403 Invalid signature", fix: (d) => <>The Worker&apos;s <Code>{secretName(d)}</Code> doesn&apos;t match this domain&apos;s secret. Copy it again from step 4 and redeploy.</> },
    { signal: "403 Domain not configured", fix: (d) => <>The mail was for a domain other than <Code>{d}</Code> as added here. Check for a typo or a subdomain.</> },
    { signal: "400 Mailbox does not belong to domain", fix: () => <>The worker forwarded an address on another domain. Give each domain its own routing rule.</> },
    { signal: "507 Insufficient Storage", fix: () => <>This account is past its storage limit. See Settings › Account.</> },
    { signal: "413 Email too large", fix: () => <>The message is larger than this server accepts.</> },
    { signal: "Senders get “Address does not exist”", fix: () => <>No routing rule matched. Turn on the catch-all from step 5.</> },
    { signal: "Timeouts or 5xx errors", fix: () => <>INBOUND_API must be exactly the URL from step 4, reachable over HTTPS.</> },
];

// Step-by-step instructions for routing a domain's mail here through
// Cloudflare Email Routing and an Email Worker
export function SetupGuide({ script }: { script: string | null }) {
    const router = useRouter();
    const params = useSearchParams();
    const { domains, isLoading, setCurrentDomain } = useDomain();
    const { isAdmin } = useAuth();
    const [method, setMethod] = useState<"dashboard" | "cli">("dashboard");

    const domain = domains.find((d) => d.id === params.get("domain")) ?? domains[0];
    const worker = WORKER;
    const secret = domain ? secretName(domain.name) : "";
    // maild serves this page, so its origin is where the Worker posts mail
    const apiBase = typeof window !== "undefined" ? window.location.origin : "";
    const inboundUrl = `${apiBase}/api/inbound/email`;

    if (!domain) {
        return isLoading ? (
            <div className="flex justify-center py-16 text-muted-foreground">
                <Loader2 className="h-5 w-5 animate-spin" />
            </div>
        ) : (
            <div className="rounded-lg border">
                <EmptyState
                    icon={Globe}
                    title="Add a domain first"
                    description="The guide fills in your domain's signing secret, so start by adding the domain."
                    action={<Link href="/settings/domains" className={buttonStyles()}>Go to domains</Link>}
                />
            </div>
        );
    }

    const openInbox = () => {
        setCurrentDomain(domain);
        router.push("/");
    };

    return (
        <div className="space-y-6">
            <div className="flex flex-wrap items-center justify-between gap-3">
                <Link href="/settings/domains" className="inline-flex items-center gap-1.5 text-[13px] text-muted-foreground hover:text-foreground">
                    <ArrowLeft className="h-4 w-4" />
                    Domains
                </Link>
                {domains.length > 1 && (
                    <Select
                        value={domain.id}
                        onChange={(e) => router.replace(`/settings/domains/setup?domain=${e.target.value}`)}
                        className="w-56"
                        aria-label="Domain to set up"
                    >
                        {domains.map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}
                    </Select>
                )}
            </div>

            <div className="space-y-1.5">
                <h2 className="text-xl font-semibold">Connect {domain.name}</h2>
                <p className="max-w-2xl text-[13px] leading-relaxed text-muted-foreground">
                    Cloudflare Email Routing receives mail for your domain, and a small Email Worker forwards each
                    message here, signed with this domain&apos;s secret. It takes about ten minutes, all in the free
                    Cloudflare plan. Sending to outside addresses uses your own SMTP provider (step 7).
                </p>
            </div>

            {isAdmin && <CloudflareConnect domain={domain} inboundUrl={inboundUrl} />}

            <p className="text-[13px] text-muted-foreground">
                {isAdmin ? "Or do it by hand, step by step:" : "Step by step:"}
            </p>

            <ol>
                <Step n={1} title="Put the domain on Cloudflare">
                    <p>
                        Email Routing works for domains whose DNS Cloudflare manages. If <Code>{domain.name}</Code> isn&apos;t
                        on Cloudflare yet, add it in the <External href={LINKS.dashboard}>Cloudflare dashboard</External> and
                        switch your registrar to the nameservers Cloudflare gives you.
                    </p>
                </Step>

                <Step n={2} title="Turn on Email Routing">
                    <p>
                        Open <External href={LINKS.emailRouting}>Email Routing</External> (in Cloudflare it&apos;s under{" "}
                        <Where path={["Compute", "Email Service", "Email Routing"]} />), choose{" "}
                        <span className="font-medium text-foreground">Onboard Domain</span>, pick <Code>{domain.name}</Code> and
                        select <span className="font-medium text-foreground">Done</span>. Cloudflare adds and locks these DNS records:
                    </p>
                    <div className="overflow-x-auto rounded-lg border">
                        <table className="w-full text-left font-mono text-xs">
                            <thead className="bg-muted/40 text-muted-foreground">
                                <tr>
                                    <th className="px-3 py-2 font-medium">Type</th>
                                    <th className="px-3 py-2 font-medium">Name</th>
                                    <th className="px-3 py-2 font-medium">Content</th>
                                </tr>
                            </thead>
                            <tbody className="text-foreground">
                                {["route1", "route2", "route3"].map((r) => (
                                    <tr key={r} className="border-t">
                                        <td className="px-3 py-2">MX</td>
                                        <td className="px-3 py-2">{domain.name}</td>
                                        <td className="px-3 py-2">{r}.mx.cloudflare.net</td>
                                    </tr>
                                ))}
                                <tr className="border-t">
                                    <td className="px-3 py-2">TXT</td>
                                    <td className="px-3 py-2">{domain.name}</td>
                                    <td className="px-3 py-2">v=spf1 include:_spf.mx.cloudflare.net ~all</td>
                                </tr>
                                <tr className="border-t">
                                    <td className="px-3 py-2">TXT</td>
                                    <td className="px-3 py-2">cf2024-1._domainkey.{domain.name}</td>
                                    <td className="px-3 py-2">v=DKIM1; … (generated by Cloudflare)</td>
                                </tr>
                            </tbody>
                        </table>
                    </div>
                    <p>
                        If onboarding stops with error 2008 (&ldquo;Non-Cloudflare MX records exist&rdquo;), delete the old
                        provider&apos;s MX records under <Where path={["DNS", "Records"]} /> and onboard again straight away:
                        mail can only be delivered to one place. If you already have an SPF record, add{" "}
                        <Code>include:_spf.mx.cloudflare.net</Code> to it rather than adding a second one.
                    </p>
                </Step>

                <Step n={3} title="Create the Email Worker">
                    <div className={segmentTrack} role="tablist" aria-label="How to create the worker">
                        {(["dashboard", "cli"] as const).map((m) => (
                            <button
                                key={m}
                                type="button"
                                role="tab"
                                aria-selected={method === m}
                                onClick={() => setMethod(m)}
                                className={segmentItem(method === m, "h-7 px-2.5")}
                            >
                                {m === "dashboard" ? "In the dashboard" : "With Wrangler (CLI)"}
                            </button>
                        ))}
                    </div>

                    {method === "dashboard" ? (
                        <p>
                            Already have the <Code>{worker}</Code> worker from another domain? Skip to step 4. Otherwise open{" "}
                            <External href={LINKS.workers}>Workers &amp; Pages</External>, choose{" "}
                            <span className="font-medium text-foreground">Create</span>, start from the{" "}
                            <span className="font-medium text-foreground">Hello world</span> template, name it <Code>{worker}</Code> and
                            deploy. Then choose <span className="font-medium text-foreground">Edit code</span>, replace the code with the
                            script below, and deploy again.
                        </p>
                    ) : (
                        <>
                            <p>
                                With Node.js installed, save the script below as <Code>index.js</Code> next to this <Code>wrangler.toml</Code> in
                                a new folder, then run these commands there:
                            </p>
                            <CodeBlock code={wranglerToml(domain.name)} filename="wrangler.toml" />
                            <CodeBlock code={cliCommands(domain.name)} title="Terminal" />
                        </>
                    )}

                    {script ? (
                        <CodeBlock code={script} filename="index.js" />
                    ) : (
                        <p>The worker script ships with MailService as <Code>worker/index.js</Code>.</p>
                    )}
                    <p>The worker only signs each message and forwards it here. It doesn&apos;t read or keep your mail.</p>
                </Step>

                <Step n={4} title="Give the worker its two secrets" id="secrets">
                    <p>
                        {method === "dashboard" ? (
                            <>Open <Where path={["Workers & Pages", worker, "Settings", "Variables and Secrets"]} />, choose <span className="font-medium text-foreground">Add</span>, add both of these with type <span className="font-medium text-foreground">Secret</span>, and deploy.</>
                        ) : (
                            <>The <Code>wrangler secret put</Code> commands from step 3 ask for these values.</>
                        )}
                    </p>
                    <div className="grid gap-3 sm:grid-cols-[minmax(8rem,auto)_1fr] sm:items-center">
                        <span className="break-all font-mono text-xs text-foreground">{secret}</span>
                        <CopyField value={domain.hmac_secret} masked />
                        <span className="font-mono text-xs text-foreground">INBOUND_API</span>
                        <CopyField value={inboundUrl} />
                    </div>
                    <p>
                        One worker serves all your domains: each domain has its own secret in it, named after the domain
                        as above, and INBOUND_API is shared. If you rotate this domain&apos;s secret, update{" "}
                        <Code>{secret}</Code> straight away, because its mail is refused until you do.
                    </p>
                </Step>

                <Step n={5} title="Send the domain's mail to the worker">
                    {method === "cli" ? (
                        <p>
                            Already done: the <Code>addresses</Code> line in <Code>wrangler.toml</Code> made{" "}
                            <Code>wrangler deploy</Code> point the catch-all at <Code>{worker}</Code>. To check, open the domain in{" "}
                            <External href={LINKS.emailRouting}>Email Routing</External> and look under{" "}
                            <span className="font-medium text-foreground">Routing Rules</span>.
                        </p>
                    ) : (
                        <p>
                            In <External href={LINKS.emailRouting}>Email Routing</External>, select <Code>{domain.name}</Code> and
                            open <span className="font-medium text-foreground">Routing Rules</span>. Turn on the{" "}
                            <span className="font-medium text-foreground">Catch-all rule</span> so it shows as Active, set the action
                            to <span className="font-medium text-foreground">Send to a Worker</span>, choose <Code>{worker}</Code> and
                            save. Every address at <Code>{domain.name}</Code> now arrives here.
                        </p>
                    )}
                    <p>
                        Cloudflare checks address rules before the catch-all, so if <Code>{domain.name}</Code> already has rules
                        that forward an address somewhere else, edit each one to <span className="font-medium text-foreground">Send to a Worker</span>{" "}
                        → <Code>{worker}</Code> too, or that address&apos;s mail never arrives here. Connect automatically does this
                        for every enabled rule.
                    </p>
                </Step>

                <Step n={6} title="Send a test email">
                    <p>
                        From any other mailbox, send a message to <Code>test@{domain.name}</Code>. It shows up in your inbox
                        within a few seconds.
                    </p>
                    <Button variant="outline" size="sm" onClick={openInbox}>
                        <Inbox />
                        Open inbox for {domain.name}
                    </Button>
                </Step>

                <Step n={7} title="Set up sending with your SMTP provider" id="sending">
                    {domain.can_send ? (
                        <p>
                            Sending is set up: mail to outside addresses goes out through your SMTP relay. Mail between
                            addresses on this server never leaves it.
                        </p>
                    ) : (
                        <>
                            <p>
                                Cloudflare only receives mail. To send to outside addresses (Gmail, customers, anyone not
                                on this server), add the SMTP credentials from your email provider, such as Resend, Brevo,
                                Amazon SES, Mailgun or Postmark: <span className="font-medium text-foreground">host</span>,{" "}
                                <span className="font-medium text-foreground">port</span> (587, or 465 for TLS),{" "}
                                <span className="font-medium text-foreground">username</span> and{" "}
                                <span className="font-medium text-foreground">password</span>.
                            </p>
                            <p>
                                Verify <Code>{domain.name}</Code> with that provider first and add the DNS records it
                                gives you, so your mail isn&apos;t marked as spam. Keep a single SPF record: add the
                                provider&apos;s include to the one Email Routing created. Until then, people on this
                                domain can still mail each other.
                            </p>
                        </>
                    )}
                    <Link
                        href={`/settings/domains?sending=${domain.id}`}
                        className={buttonStyles({ variant: "outline", size: "sm" })}
                    >
                        <Send />
                        {domain.can_send ? "Change sending settings" : "Add SMTP credentials"}
                    </Link>
                </Step>
            </ol>

            <section className="space-y-3 border-t pt-8">
                <h3 className="text-sm font-medium">If mail doesn&apos;t arrive</h3>
                <p className="text-[13px] text-muted-foreground">
                    Check the worker&apos;s logs in <Where path={["Workers & Pages", worker, "Logs"]} /> (or
                    run <Code>npx wrangler tail</Code>). They show what this service answered:
                </p>
                <dl className="divide-y rounded-lg border text-[13px]">
                    {problems.map((p) => (
                        <div key={p.signal} className="grid gap-1 px-3 py-2.5 sm:grid-cols-[16rem_1fr] sm:gap-4">
                            <dt className="font-mono text-xs leading-5 text-foreground">{p.signal}</dt>
                            <dd className="text-muted-foreground">{p.fix(domain.name)}</dd>
                        </div>
                    ))}
                </dl>
                <p className="text-[13px] text-muted-foreground">
                    Cloudflare docs: <External href={LINKS.routingDocs}>Route emails</External> and{" "}
                    <External href={LINKS.workerDocs}>Email handler for Workers</External>
                </p>
            </section>
        </div>
    );
}

"use client";

import { useState } from "react";
import { ArrowUpRight, Check, Loader2, X, Zap } from "lucide-react";
import { MailServiceAPI, type CloudflareConnectResult, type Domain } from "@/lib/api";
import { errorMessage } from "@/lib/format";
import { Button } from "@/components/ui/Button";
import { Field, FormMessage } from "@/components/ui/Field";
import { Input } from "@/components/ui/Input";

const TOKEN_PAGE = "https://dash.cloudflare.com/profile/api-tokens";

// What the token needs, as Cloudflare's "Create Custom Token" form names it
const PERMISSIONS = [
    ["Zone", "Zone", "Read"],
    ["Zone", "Zone Settings", "Edit"],
    ["Zone", "Email Routing Rules", "Edit"],
    ["Account", "Workers Scripts", "Edit"],
];

// Sets up a domain's whole inbound path in Cloudflare in one go, with an API
// token the admin pastes for this run only. maild uses it and forgets it.
export function CloudflareConnect({ domain, inboundUrl }: { domain: Domain; inboundUrl: string }) {
    const [token, setToken] = useState("");
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");
    const [result, setResult] = useState<CloudflareConnectResult | null>(null);

    const httpsOrigin = inboundUrl.startsWith("https://");

    const connect = async (e: React.FormEvent) => {
        e.preventDefault();
        setBusy(true);
        setError("");
        setResult(null);
        try {
            setResult(await MailServiceAPI.connectCloudflare(domain.id, { api_token: token.trim(), inbound_url: inboundUrl }));
        } catch (err) {
            setError(errorMessage(err));
        } finally {
            // The token is for this run only; don't keep it around in the page either
            setToken("");
            setBusy(false);
        }
    };

    return (
        <section className="space-y-4 rounded-lg border p-5">
            <div className="space-y-1.5">
                <h3 className="flex items-center gap-2 text-sm font-medium">
                    <Zap className="h-4 w-4" />
                    Connect automatically
                </h3>
                <p className="text-[13px] leading-relaxed text-muted-foreground">
                    Paste a Cloudflare API token and MailService does steps 2 to 5 for <code className="font-mono text-foreground">{domain.name}</code>:
                    it deploys the Email Worker with this domain&apos;s secret, turns on Email Routing and sends every
                    address to the Worker. The token is used once and not saved. Run it again any time, for example
                    after rotating the domain&apos;s secret.
                </p>
            </div>

            <details className="text-[13px] text-muted-foreground">
                <summary className="cursor-pointer font-medium text-foreground">How to create the token</summary>
                <ol className="mt-2 list-decimal space-y-1.5 pl-5 leading-relaxed">
                    <li>
                        Open{" "}
                        <a href={TOKEN_PAGE} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-0.5 font-medium text-foreground underline underline-offset-4">
                            API Tokens
                            <ArrowUpRight className="h-3 w-3" />
                        </a>{" "}
                        in Cloudflare and choose <span className="font-medium text-foreground">Create Token</span>, then <span className="font-medium text-foreground">Create Custom Token</span>.
                    </li>
                    <li>
                        Add these permissions:
                        <ul className="mt-1 space-y-0.5 font-mono text-xs text-foreground">
                            {PERMISSIONS.map(([kind, name, level]) => (
                                <li key={name}>{kind} › {name} › {level}</li>
                            ))}
                        </ul>
                    </li>
                    <li>
                        Under <span className="font-medium text-foreground">Zone Resources</span>, include only{" "}
                        <code className="font-mono text-foreground">{domain.name}</code> (or the domains you&apos;ll connect). Give it a
                        short TTL; you can delete it once the domain is connected.
                    </li>
                </ol>
            </details>

            {httpsOrigin ? (
                <form onSubmit={connect} className="space-y-3">
                    <Field label="Cloudflare API token" htmlFor="cf-token">
                        <Input
                            id="cf-token"
                            type="password"
                            autoComplete="off"
                            spellCheck={false}
                            value={token}
                            onChange={(e) => setToken(e.target.value)}
                            disabled={busy}
                        />
                    </Field>
                    <p className="text-[13px] text-muted-foreground">
                        The Worker will post mail to <code className="font-mono text-foreground">{inboundUrl}</code>. Open this page at your
                        mail host&apos;s public address so this is right.
                    </p>
                    {error && <FormMessage>{error}</FormMessage>}
                    <Button type="submit" disabled={busy || token.trim() === ""}>
                        {busy ? <Loader2 className="animate-spin" /> : <Zap />}
                        {busy ? "Connecting…" : "Connect to Cloudflare"}
                    </Button>
                </form>
            ) : (
                <FormMessage>
                    Cloudflare&apos;s Worker can only reach this server over HTTPS. Open this page at your mail host&apos;s
                    public https:// address to connect automatically, or follow the steps below.
                </FormMessage>
            )}

            {result && (
                <div className="space-y-2">
                    <ul className="space-y-2">
                        {result.steps.map((s) => (
                            <li key={s.id} className="flex gap-2.5 text-[13px]">
                                {s.ok ? (
                                    <Check className="mt-0.5 h-4 w-4 shrink-0 text-foreground" aria-label="Done" />
                                ) : (
                                    <X className="mt-0.5 h-4 w-4 shrink-0 text-destructive" aria-label="Failed" />
                                )}
                                <div>
                                    <div className="font-medium text-foreground">{s.title}</div>
                                    <div className={s.ok ? "text-muted-foreground" : "text-destructive"}>{s.detail}</div>
                                </div>
                            </li>
                        ))}
                    </ul>
                    <FormMessage tone={result.ok ? "success" : "error"}>
                        {result.ok
                            ? `Done. Send a test email to test@${domain.name} (step 6).`
                            : "Stopped at the failed step. Fix it and connect again; finished steps are skipped or safely repeated."}
                    </FormMessage>
                </div>
            )}
        </section>
    );
}

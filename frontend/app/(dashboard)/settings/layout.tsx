"use client";

import { usePathname } from "next/navigation";
import { useAuth } from "@/lib/context/AuthContext";
import { PageHeader, TabNav } from "@/components/ui/Layout";

export default function SettingsLayout({ children }: { children: React.ReactNode }) {
    const pathname = usePathname();
    const { isAdmin } = useAuth();
    const active = ["domains", "templates", "agents"].find((tab) => pathname.startsWith(`/settings/${tab}`)) ?? "account";

    return (
        <div className="h-full overflow-y-auto">
            <div className="mx-auto max-w-4xl px-5 py-8 md:px-10 md:py-10">
                <PageHeader
                    title="Settings"
                    description={isAdmin ? "Your account, the server's domains, your templates and agent access." : "Your account, templates and agent access."}
                />
                <TabNav
                    className="mt-6"
                    active={active}
                    items={[
                        { key: "account", label: "Account", href: "/settings" },
                        ...(isAdmin ? [{ key: "domains", label: "Domains", href: "/settings/domains" }] : []),
                        { key: "templates", label: "Templates", href: "/settings/templates" },
                        { key: "agents", label: "Agent access", href: "/settings/agents" },
                    ]}
                />
                <div className="mt-6">{children}</div>
            </div>
        </div>
    );
}

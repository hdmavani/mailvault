"use client"

import { AppShell } from "@/components/layout/AppShell";
import { AuthProvider } from "@/lib/context/AuthContext";
import { ComposeProvider } from "@/lib/context/ComposeContext";
import { DomainProvider } from "@/lib/context/DomainContext";
import { TagsProvider } from "@/lib/context/TagsContext";

export default function DashboardLayout({
    children,
}: Readonly<{
    children: React.ReactNode;
}>) {
    // Providers load in order: account first, then that account's domains and tags
    return (
        <AuthProvider>
            <DomainProvider>
                <TagsProvider>
                    <ComposeProvider>
                        <AppShell>{children}</AppShell>
                    </ComposeProvider>
                </TagsProvider>
            </DomainProvider>
        </AuthProvider>
    );
}

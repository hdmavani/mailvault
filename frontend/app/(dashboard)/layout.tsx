"use client"

import { AppShell } from "@/components/layout/AppShell";
import { AuthProvider } from "@/lib/context/AuthContext";
import { ComposeProvider } from "@/lib/context/ComposeContext";
import { DomainProvider } from "@/lib/context/DomainContext";

export default function DashboardLayout({
    children,
}: Readonly<{
    children: React.ReactNode;
}>) {
    // Providers load in order: account first, then that account's domains
    return (
        <AuthProvider>
            <DomainProvider>
                <ComposeProvider>
                    <AppShell>{children}</AppShell>
                </ComposeProvider>
            </DomainProvider>
        </AuthProvider>
    );
}

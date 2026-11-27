"use client"

import { cn } from "@/lib/utils"
import { decodeMimeWords, displayName, formatListDate } from "@/lib/format"
import { isRead, type Email, type Folder } from "@/lib/api"
import { Badge } from "@/components/ui/Badge"

interface EmailListItemProps {
    email: Email
    folder: Folder
    isSelected?: boolean
    onClick?: () => void
}

export function EmailListItem({ email, folder, isSelected, onClick }: EmailListItemProps) {
    const outgoing = folder === "sent" || folder === "drafts"
    const unread = !isRead(email) && !outgoing

    // Outgoing mail is identified by who it goes to; everything else by who sent it
    const counterpart = outgoing
        ? `To ${displayName(email.recipients?.[0] ?? "")}`
        : displayName(email.sender || "")

    const delivery = email.flags?.includes("failed")
        ? ({ label: "Not sent", variant: "danger" } as const)
        : email.flags?.includes("sending")
            ? ({ label: "Sending", variant: "outline" } as const)
            : null

    // The receiving address matters with catch-all routing across many mailboxes
    const address = email.mailbox.includes("@") ? email.mailbox : email.domain

    return (
        <button
            type="button"
            onClick={onClick}
            aria-current={isSelected ? "true" : undefined}
            className={cn(
                "flex w-full gap-3 rounded-lg py-2.5 pl-3 pr-3 text-left transition-colors focus-visible:bg-accent focus-visible:outline-none",
                isSelected ? "bg-accent" : "hover:bg-accent/60"
            )}
        >
            {/* The dot's column is always there, so read and unread rows share one text edge */}
            <span className="flex h-5 w-1.5 shrink-0 items-center">
                {unread && <span className="h-1.5 w-1.5 rounded-full bg-foreground" aria-label="Unread" />}
            </span>

            <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="flex items-baseline justify-between gap-3">
                    <span className={cn("truncate text-[13px] leading-5", unread ? "font-semibold" : "text-foreground/85")}>
                        {counterpart}
                    </span>
                    <time className={cn("shrink-0 text-xs tabular-nums", unread ? "text-foreground" : "text-muted-foreground")}>
                        {formatListDate(email.received_at)}
                    </time>
                </span>

                <span className={cn("flex items-center gap-2 text-[13px] leading-5", unread ? "text-foreground" : "text-muted-foreground")}>
                    {/* The relay refused or never received it; without this it reads as delivered */}
                    {delivery && <Badge variant={delivery.variant}>{delivery.label}</Badge>}
                    <span className="truncate">{decodeMimeWords(email.subject) || "(no subject)"}</span>
                </span>

                <span className="truncate text-xs text-muted-foreground/70">{address}</span>
            </span>
        </button>
    )
}

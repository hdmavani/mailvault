"use client"

import { cn } from "@/lib/utils"
import { decodeMimeWords, displayName, formatListDate, parseAddress } from "@/lib/format"
import { isRead, type Email, type Folder } from "@/lib/api"
import { Badge } from "@/components/ui/Badge"
import { Avatar } from "@/components/ui/Avatar"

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
    // Who the avatar stands for: the other side of the conversation
    const person = outgoing ? (email.recipients?.[0] ?? "") : email.sender || ""

    return (
        <button
            type="button"
            onClick={onClick}
            aria-current={isSelected ? "true" : undefined}
            className={cn(
                "relative flex w-full gap-3 rounded-lg py-2.5 pl-2.5 pr-3 text-left transition-colors focus-visible:bg-accent focus-visible:outline-none",
                isSelected ? "bg-accent" : "hover:bg-accent/60"
            )}
        >
            {isSelected && <span className="absolute inset-y-2 left-0 w-0.5 rounded-full bg-brand" aria-hidden />}
            {/* The avatar carries the unread dot, so read and unread rows share one text edge */}
            <span className="relative mt-0.5">
                <Avatar fallback={displayName(person).slice(0, 1) || "?"} seed={parseAddress(person).address || person} />
                {unread && (
                    <span className="absolute -right-0.5 -top-0.5 h-2.5 w-2.5 rounded-full border-2 border-background bg-brand" aria-label="Unread" />
                )}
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

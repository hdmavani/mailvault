"use client"

import { useEffect, useState } from "react"
import PostalMime, { type Address, type Attachment, type Email as ParsedEmail } from "postal-mime"
import {
    Archive,
    ArrowLeft,
    Download,
    Mail,
    MailOpen,
    MoreHorizontal,
    Paperclip,
    Pencil,
    Reply,
    Trash2,
    Undo2,
} from "lucide-react"

import { MailServiceAPI, type Email, type Folder } from "@/lib/api"
import { decodeMimeWords, displayName, errorMessage, formatBytes, formatDateTime, parseAddress } from "@/lib/format"
import { Avatar } from "@/components/ui/Avatar"
import { Button } from "@/components/ui/Button"
import { Skeleton } from "@/components/ui/Skeleton"
import { EmptyState } from "@/components/ui/EmptyState"
import { Menu, MenuItem } from "@/components/ui/Menu"
import { useCompose } from "@/lib/context/ComposeContext"
import { useToast } from "@/components/ui/Toast"
import { MessageBody } from "./MessageBody"

export type EmailAction = "archive" | "delete" | "restore" | "destroy"

interface ReadingPaneProps {
    emailId: string | null
    folder: Folder
    read: boolean
    onClose: () => void
    onAction: (id: string, action: EmailAction) => void
    onToggleRead: (id: string, read: boolean) => void
}

interface LoadedMessage {
    email: Email
    parsed: ParsedEmail
    html?: string
    attachments: Attachment[]
}

function mailboxOf(address?: Address): { name: string; address: string } | null {
    if (!address) return null
    if (address.address) return { name: address.name, address: address.address }
    const first = address.group?.[0]
    return first ? { name: first.name, address: first.address } : null
}

function toBase64(buffer: ArrayBuffer): string {
    const bytes = new Uint8Array(buffer)
    let binary = ""
    for (let i = 0; i < bytes.length; i += 0x8000) {
        binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
    }
    return btoa(binary)
}

// Inline images (signatures, logos) are referenced as cid: URLs; swap in
// data URIs so they render, and leave them out of the attachment list
function inlineImages(parsed: ParsedEmail): { html?: string; attachments: Attachment[] } {
    let html = parsed.html
    const attachments: Attachment[] = []

    for (const att of parsed.attachments) {
        const cid = att.contentId?.replace(/^<|>$/g, "")
        if (html && cid && typeof att.content !== "string" && html.includes(`cid:${cid}`)) {
            html = html.split(`cid:${cid}`).join(`data:${att.mimeType};base64,${toBase64(att.content)}`)
            continue
        }
        attachments.push(att)
    }

    return { html, attachments }
}

// The address the user received this message at, used as From when replying
function identityFor(email: Email): string {
    if (email.mailbox.includes("@")) return email.mailbox
    const own = (email.recipients ?? [])
        .map((r) => parseAddress(r).address)
        .find((a) => a.toLowerCase().endsWith(`@${email.domain.toLowerCase()}`))
    return own ?? `support@${email.domain}`
}

function downloadAttachment(att: Attachment) {
    const url = URL.createObjectURL(new Blob([att.content], { type: att.mimeType }))
    const link = document.createElement("a")
    link.href = url
    link.download = att.filename || "attachment"
    link.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
}

function attachmentSize(att: Attachment) {
    return typeof att.content === "string" ? att.content.length : att.content.byteLength
}

export function ReadingPane({ emailId, folder, read, onClose, onAction, onToggleRead }: ReadingPaneProps) {
    const [message, setMessage] = useState<LoadedMessage | null>(null)
    const [loading, setLoading] = useState(false)
    const [error, setError] = useState<string | null>(null)
    const [attempt, setAttempt] = useState(0)
    const [translatedSubject, setTranslatedSubject] = useState<string | null>(null)
    const { openCompose, openDraft } = useCompose()
    const toast = useToast()

    useEffect(() => {
        setTranslatedSubject(null)
        if (!emailId) {
            setMessage(null)
            return
        }

        let cancelled = false
        setLoading(true)
        setError(null)

        Promise.all([MailServiceAPI.getEmail(emailId), MailServiceAPI.getRawEmail(emailId)])
            .then(async ([email, raw]) => {
                const parsed = await new PostalMime().parse(raw)
                if (!cancelled) setMessage({ email, parsed, ...inlineImages(parsed) })
            })
            .catch((err) => {
                if (!cancelled) setError(errorMessage(err))
            })
            .finally(() => {
                if (!cancelled) setLoading(false)
            })

        return () => {
            cancelled = true
        }
    }, [emailId, attempt])

    if (!emailId) {
        return (
            <div className="flex h-full items-center justify-center">
                <EmptyState icon={MailOpen} title="No message selected" description="Choose a message from the list to read it here." />
            </div>
        )
    }

    if (loading || (!message && !error)) {
        return (
            <div className="mx-auto max-w-3xl space-y-6 px-6 py-8 md:px-10">
                <Skeleton className="h-7 w-2/3" />
                <div className="space-y-2">
                    <Skeleton className="h-3.5 w-64" />
                    <Skeleton className="h-3.5 w-48" />
                    <Skeleton className="h-3.5 w-56" />
                </div>
                <div className="space-y-2.5 pt-2">
                    <Skeleton className="h-3.5 w-full" />
                    <Skeleton className="h-3.5 w-full" />
                    <Skeleton className="h-3.5 w-4/5" />
                </div>
            </div>
        )
    }

    if (error || !message) {
        return (
            <div className="flex h-full flex-col items-center justify-center gap-3 px-6 text-center">
                <p className="text-sm text-muted-foreground">Couldn&apos;t open this message: {error}</p>
                <Button variant="outline" size="sm" onClick={() => setAttempt((n) => n + 1)}>Try again</Button>
            </div>
        )
    }

    const { email, parsed, html, attachments } = message
    const isSent = email.mailbox === "sent"
    const from = mailboxOf(parsed.from) ?? parseAddress(decodeMimeWords(email.sender || ""))
    const mailboxes = (list?: Address[]) =>
        (list ?? []).map((a) => mailboxOf(a)).filter((a): a is { name: string; address: string } => !!a)
    const names = (list?: Address[]) => mailboxes(list).map((a) => a.name || a.address)
    // A recipient field as it would be typed into compose
    const addressLine = (list?: Address[]) => mailboxes(list).map((a) => a.address).join(", ")

    const recipients = names(parsed.to)
    const copied = names(parsed.cc)
    // Only the sender's own copy carries Bcc; received mail never does
    const blindCopied = names(parsed.bcc)
    const subject = parsed.subject || decodeMimeWords(email.subject) || "(no subject)"

    const reply = () => {
        // Replying to sent mail continues the thread with its recipient
        const to = isSent
            ? parseAddress(email.recipients?.[0] ?? "").address
            : mailboxOf(parsed.replyTo?.[0])?.address || from.address

        openCompose({
            messageId: email.message_id,
            references: [],
            sender: to,
            myIdentity: isSent ? parseAddress(email.sender).address : identityFor(email),
            subject,
            body: parsed.text || "",
            originalHtml: parsed.html,
            date: email.received_at,
        })
    }

    const editDraft = () => {
        openDraft({
            id: email.id,
            to: addressLine(parsed.to) || parseAddress(email.recipients?.[0] ?? "").address,
            cc: addressLine(parsed.cc),
            bcc: addressLine(parsed.bcc),
            subject: email.subject || parsed.subject || "",
            body: parsed.html || (parsed.text ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/\n/g, "<br>"),
            fromAddress: parseAddress(email.sender).address,
            inReplyTo: parsed.inReplyTo?.trim() || undefined,
            references: parsed.references?.match(/<[^<>\s]+>/g) ?? [],
        })
    }

    const download = () => {
        MailServiceAPI.downloadRawEmail(email.id).catch((err) =>
            toast({ title: "Download failed", description: errorMessage(err), tone: "error" })
        )
    }

    const act = (action: EmailAction) => () => onAction(email.id, action)

    return (
        <div className="flex h-full flex-col">
            <div className="flex h-12 shrink-0 items-center justify-between gap-2 border-b px-2.5">
                <div className="flex items-center gap-0.5">
                    <Button variant="ghost" size="icon-sm" className="md:hidden" onClick={onClose} aria-label="Back to list">
                        <ArrowLeft />
                    </Button>
                    {folder === "drafts" && (
                        <Button variant="ghost" size="sm" onClick={editDraft}>
                            <Pencil />
                            Edit draft
                        </Button>
                    )}
                    {folder !== "trash" && folder !== "drafts" && (
                        <Button variant="ghost" size="sm" onClick={reply}>
                            <Reply />
                            Reply
                        </Button>
                    )}
                    {folder !== "sent" && folder !== "drafts" && (
                        <Button
                            variant="ghost"
                            size="icon-sm"
                            onClick={() => onToggleRead(email.id, !read)}
                            title={read ? "Mark as unread" : "Mark as read"}
                            aria-label={read ? "Mark as unread" : "Mark as read"}
                        >
                            {read ? <Mail /> : <MailOpen />}
                        </Button>
                    )}
                    {folder === "inbox" && (
                        <Button variant="ghost" size="icon-sm" onClick={act("archive")} title="Archive" aria-label="Archive">
                            <Archive />
                        </Button>
                    )}
                    {(folder === "archive" || folder === "trash") && (
                        <Button
                            variant="ghost"
                            size="sm"
                            onClick={act("restore")}
                            title={folder === "trash" ? "Restore" : "Move to inbox"}
                        >
                            <Undo2 />
                            {folder === "trash" ? "Restore" : "Move to inbox"}
                        </Button>
                    )}
                    {folder === "trash" ? (
                        <Button variant="ghost" size="sm" onClick={act("destroy")} className="text-destructive hover:bg-destructive/10 hover:text-destructive">
                            <Trash2 />
                            Delete forever
                        </Button>
                    ) : (
                        <Button variant="ghost" size="icon-sm" onClick={act("delete")} title="Delete" aria-label="Delete">
                            <Trash2 />
                        </Button>
                    )}
                </div>

                <Menu
                    trigger={
                        <Button variant="ghost" size="icon-sm" aria-label="More actions">
                            <MoreHorizontal />
                        </Button>
                    }
                >
                    <MenuItem icon={Download} onSelect={download}>Download .eml</MenuItem>
                </Menu>
            </div>

            <div className="min-h-0 flex-1 overflow-y-auto">
                <article className="mx-auto max-w-3xl px-6 py-8 md:px-10">
                    <h1 className="text-xl font-semibold leading-snug">{translatedSubject ?? subject}</h1>

                    {/* Who it's from carries the weight; the other header fields sit quietly beneath */}
                    <div className="mt-5 flex items-start gap-3">
                        <Avatar fallback={(from.name || from.address || "?").slice(0, 1)} className="mt-0.5 h-9 w-9 text-[13px]" />
                        <div className="min-w-0 flex-1 text-[13px] leading-5">
                            <div className="flex items-baseline justify-between gap-4">
                                <p className="truncate">
                                    <span className="font-medium">{from.name || from.address}</span>
                                    {from.name && <span className="ml-1.5 text-muted-foreground">{from.address}</span>}
                                </p>
                                <time dateTime={email.received_at} className="shrink-0 text-xs text-muted-foreground">
                                    {formatDateTime(email.received_at)}
                                </time>
                            </div>
                            <p className="truncate text-muted-foreground">
                                To {recipients.length ? recipients.join(", ") : displayName(email.mailbox)}
                            </p>
                            {copied.length > 0 && <p className="truncate text-muted-foreground">Cc {copied.join(", ")}</p>}
                            {blindCopied.length > 0 && <p className="truncate text-muted-foreground">Bcc {blindCopied.join(", ")}</p>}
                        </div>
                    </div>

                    <div className="mt-7 border-t pt-7">
                        <MessageBody
                            key={email.id}
                            html={html}
                            text={parsed.text}
                            subject={subject}
                            onSubjectTranslated={setTranslatedSubject}
                        />
                    </div>

                    {attachments.length > 0 && (
                        <div className="mt-8 border-t pt-5">
                            <p className="mb-3 flex items-center gap-1.5 text-xs text-muted-foreground">
                                <Paperclip className="h-3.5 w-3.5" />
                                {attachments.length} {attachments.length === 1 ? "attachment" : "attachments"}
                            </p>
                            <div className="flex flex-wrap gap-2">
                                {attachments.map((att, i) => (
                                    <button
                                        key={i}
                                        type="button"
                                        onClick={() => downloadAttachment(att)}
                                        className="group flex max-w-xs items-center gap-3 rounded-lg border py-2 pl-2 pr-3 text-left transition-colors hover:bg-accent/60"
                                    >
                                        <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-secondary text-[10px] font-medium uppercase text-muted-foreground">
                                            {(att.filename?.split(".").pop() || "file").slice(0, 4)}
                                        </span>
                                        <span className="min-w-0">
                                            <span className="block truncate text-[13px] font-medium">{att.filename || "attachment"}</span>
                                            <span className="block text-xs text-muted-foreground">{formatBytes(attachmentSize(att))}</span>
                                        </span>
                                        <Download className="h-4 w-4 shrink-0 text-muted-foreground transition-colors group-hover:text-foreground" />
                                    </button>
                                ))}
                            </div>
                        </div>
                    )}
                </article>
            </div>
        </div>
    )
}

"use client"

import type { Attachment } from "postal-mime"
import { Download, Paperclip } from "lucide-react"

import { formatBytes } from "@/lib/format"
import { attachmentSize, downloadAttachment } from "@/lib/parsedMail"

// A message's attachments, each downloaded from the copy already in the browser
export function AttachmentList({ attachments }: { attachments: Attachment[] }) {
    if (attachments.length === 0) return null
    return (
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
    )
}

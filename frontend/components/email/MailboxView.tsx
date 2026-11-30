"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { ChevronLeft, ChevronRight, RefreshCw, Search, X } from "lucide-react";

import { MAIL_CHANGED, MailServiceAPI, isRead, notifyUnreadChanged, type Email, type Folder } from "@/lib/api";
import { errorMessage, formatNumber } from "@/lib/format";
import { cn } from "@/lib/utils";
import { useDomain } from "@/lib/context/DomainContext";
import { useAuth } from "@/lib/context/AuthContext";
import { useToast } from "@/components/ui/Toast";
import { useConfirm } from "@/components/ui/Confirm";
import { Button } from "@/components/ui/Button";
import { Input } from "@/components/ui/Input";
import { segmentItem, segmentTrack } from "@/components/ui/Segmented";
import { EmailList } from "./EmailList";
import { ReadingPane, type EmailAction } from "./ReadingPane";

const PAGE_SIZE = 50;

// New mail is picked up on this interval while the tab is visible
const POLL_INTERVAL_MS = 60_000;

const titles: Record<Folder, string> = {
  inbox: "Inbox",
  sent: "Sent",
  drafts: "Drafts",
  archive: "Archive",
  trash: "Trash",
  spam: "Spam",
  promotions: "Promotions",
};

const confirmations: Record<EmailAction, string> = {
  archive: "Archived",
  delete: "Moved to Trash",
  restore: "Restored",
  destroy: "Deleted forever",
  spam: "Moved to Spam",
  inbox: "Moved to Inbox",
};

export function MailboxView({ folder }: { folder: Folder }) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const query = searchParams.get("q") || "";
  // Admins can narrow any folder to one account's mail (from Admin, "View mail")
  const owner = searchParams.get("owner") || undefined;
  const ownerName = searchParams.get("name") || "one account";
  // Sent mail and drafts are always read, so the filter only applies elsewhere
  const canFilterUnread = folder !== "sent" && folder !== "drafts";
  const unreadOnly = canFilterUnread && searchParams.get("unread") === "1";
  const { currentDomain, currentInbox, setCurrentInbox } = useDomain();
  const address = currentInbox ?? undefined;
  const { me } = useAuth();
  const domainId = currentDomain?.id;
  const toast = useToast();
  const confirm = useConfirm();

  // Data State
  const [emails, setEmails] = useState<Email[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // UI State
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [search, setSearch] = useState(query);

  // Paging resets whenever the listing itself changes
  const listKey = `${folder}|${query}|${domainId ?? ""}|${address ?? ""}|${owner ?? ""}|${unreadOnly}`;
  const [page, setPage] = useState({ key: listKey, offset: 0 });
  const offset = page.key === listKey ? page.offset : 0;

  const [reloadKey, setReloadKey] = useState(0);
  const quietReload = useRef(false);
  const reload = useCallback((quiet = false) => {
    quietReload.current = quiet;
    setReloadKey((k) => k + 1);
  }, []);

  useEffect(() => setSearch(query), [query]);
  useEffect(() => setSelectedId(null), [listKey]);

  useEffect(() => {
    let cancelled = false;
    if (!quietReload.current) setLoading(true);
    quietReload.current = false;
    setError(null);

    MailServiceAPI.listEmails({ folder, q: query || undefined, domain: domainId, address, owner, unread: unreadOnly, limit: PAGE_SIZE, offset })
      .then((res) => {
        if (cancelled) return;
        setEmails(res.emails ?? []);
        setTotal(res.total);
        // New mail may have arrived; keep the sidebar count in step
        notifyUnreadChanged();
      })
      .catch((err) => {
        if (!cancelled) setError(errorMessage(err));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [folder, query, domainId, address, owner, unreadOnly, offset, reloadKey]);

  // Sending mail elsewhere in the app (compose) refreshes this list
  useEffect(() => {
    const onChange = () => reload(true);
    window.addEventListener(MAIL_CHANGED, onChange);
    return () => window.removeEventListener(MAIL_CHANGED, onChange);
  }, [reload]);

  // Check for new mail periodically, but not from a background tab
  useEffect(() => {
    const timer = setInterval(() => {
      if (document.visibilityState === "visible") reload(true);
    }, POLL_INTERVAL_MS);
    return () => clearInterval(timer);
  }, [reload]);

  const submitSearch = (e: React.FormEvent) => {
    e.preventDefault();
    const params = new URLSearchParams(searchParams.toString());
    if (search.trim()) params.set("q", search.trim());
    else params.delete("q");
    const qs = params.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname);
  };

  const clearSearch = () => {
    setSearch("");
    const params = new URLSearchParams(searchParams.toString());
    params.delete("q");
    const qs = params.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname);
  };

  const setUnreadOnly = (on: boolean) => {
    const params = new URLSearchParams(searchParams.toString());
    if (on) params.set("unread", "1");
    else params.delete("unread");
    const qs = params.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname);
  };

  const clearOwner = () => {
    const params = new URLSearchParams(searchParams.toString());
    params.delete("owner");
    params.delete("name");
    const qs = params.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname);
  };

  const setRead = (id: string, read: boolean) => {
    setEmails((list) =>
      list.map((e) => {
        if (e.id !== id) return e;
        const flags = (e.flags ?? []).filter((f) => f !== "read" && f !== "seen");
        return { ...e, flags: read ? [...flags, "read"] : flags };
      })
    );
  };

  const handleSelect = (id: string) => {
    setSelectedId(id);

    // Opening a message marks it read, optimistically. An admin looking at
    // another account's mail leaves it unread for its owner.
    const email = emails.find((e) => e.id === id);
    const readsItself = email && (email.owner_id === me.user.id || email.owner_id === "");
    if (email && readsItself && !isRead(email)) {
      setRead(id, true);
      MailServiceAPI.markAsRead(id)
        .then(notifyUnreadChanged)
        .catch((err) => {
          setRead(id, false);
          console.error(err);
        });
    }
  };

  const handleToggleRead = async (id: string, read: boolean) => {
    setRead(id, read);
    // Leave a message marked unread closed, or reopening it would read it again
    if (!read && selectedId === id) setSelectedId(null);

    try {
      await (read ? MailServiceAPI.markAsRead(id) : MailServiceAPI.markAsUnread(id));
      notifyUnreadChanged();
    } catch (err) {
      setRead(id, !read);
      toast({ title: "That didn't work", description: errorMessage(err), tone: "error" });
    }
  };

  const handleAction = async (id: string, action: EmailAction) => {
    if (action === "destroy") {
      const ok = await confirm({
        title: "Delete this message forever?",
        description: "The message and its stored file are removed from the server. This can't be undone.",
        confirmLabel: "Delete forever",
        destructive: true,
      });
      if (!ok) return;
    }

    // Optimistic update
    setEmails((list) => list.filter((e) => e.id !== id));
    setTotal((t) => Math.max(0, t - 1));
    if (selectedId === id) setSelectedId(null);

    try {
      if (action === "archive") await MailServiceAPI.archiveEmail(id);
      if (action === "delete") await MailServiceAPI.deleteEmail(id);
      if (action === "restore") await MailServiceAPI.restoreEmail(id);
      if (action === "destroy") await MailServiceAPI.deleteEmailPermanently(id);
      if (action === "spam") await MailServiceAPI.fileEmail(id, "spam");
      if (action === "inbox") await MailServiceAPI.fileEmail(id, "inbox");
      toast({ title: confirmations[action] });
      notifyUnreadChanged();
    } catch (err) {
      toast({ title: "That didn't work", description: errorMessage(err), tone: "error" });
      reload(true); // Revert
    }
  };

  const selectedEmail = emails.find((e) => e.id === selectedId);

  const goTo = (nextOffset: number) => setPage({ key: listKey, offset: nextOffset });

  return (
    <div className="flex h-full">
      {/* Message list */}
      <section
        className={cn(
          "flex w-full min-w-0 flex-col md:w-[340px] md:shrink-0 md:border-r lg:w-[384px]",
          selectedId && "hidden md:flex"
        )}
      >
        <header className="shrink-0 space-y-2.5 px-4 pb-2 pt-2.5">
          <div className="flex h-7 items-center justify-between gap-2">
            <div className="flex min-w-0 items-baseline gap-2">
              <h1 className="text-[15px] font-semibold">{titles[folder]}</h1>
              {currentDomain && (
                <span className="truncate text-[13px] text-muted-foreground">{currentDomain.name}</span>
              )}
            </div>
            <div className="flex shrink-0 items-center gap-1.5">
              {canFilterUnread && (
                <div className={segmentTrack} role="group" aria-label="Show">
                  {[
                    { label: "All", on: false },
                    { label: "Unread", on: true },
                  ].map(({ label, on }) => (
                    <button
                      key={label}
                      type="button"
                      onClick={() => setUnreadOnly(on)}
                      aria-pressed={unreadOnly === on}
                      className={segmentItem(unreadOnly === on)}
                    >
                      {label}
                    </button>
                  ))}
                </div>
              )}
              <Button variant="ghost" size="icon-sm" onClick={() => reload()} aria-label="Refresh" title="Refresh">
                <RefreshCw className={cn("!size-3.5", loading && "animate-spin")} />
              </Button>
            </div>
          </div>
          {address && (
            <div className="flex h-8 items-center justify-between gap-2 rounded-md bg-muted px-2.5 text-[13px]">
              <span className="truncate">
                Showing <span className="font-medium">{address}</span>
              </span>
              <button type="button" onClick={() => setCurrentInbox(null)} className="shrink-0 text-xs text-muted-foreground hover:text-foreground">
                All of {currentDomain?.name ?? "this domain"}
              </button>
            </div>
          )}
          {owner && (
            <div className="flex h-8 items-center justify-between gap-2 rounded-md bg-muted px-2.5 text-[13px]">
              <span className="truncate">
                Showing mail for <span className="font-medium">{ownerName}</span>
              </span>
              <button type="button" onClick={clearOwner} className="shrink-0 text-xs text-muted-foreground hover:text-foreground">
                Show all
              </button>
            </div>
          )}
          <form onSubmit={submitSearch} className="relative">
            <Input
              startIcon={Search}
              placeholder="Search mail"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              className="pr-8"
              aria-label="Search mail"
            />
            {search && (
              <button
                type="button"
                onClick={clearSearch}
                aria-label="Clear search"
                className="absolute right-2 top-1/2 -translate-y-1/2 rounded p-0.5 text-muted-foreground hover:text-foreground"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            )}
          </form>
        </header>

        <div className="min-h-0 flex-1 overflow-y-auto">
          {error ? (
            <div className="m-4 rounded-md border border-destructive/25 bg-destructive/5 px-3 py-2 text-[13px] text-destructive">
              Couldn&apos;t load messages: {error}
            </div>
          ) : (
            <EmailList
              emails={emails}
              folder={folder}
              loading={loading}
              searchTerm={query}
              unreadOnly={unreadOnly}
              selectedId={selectedId}
              onSelect={handleSelect}
            />
          )}
        </div>

        <footer className="flex h-10 shrink-0 items-center justify-between border-t pl-4 pr-2 text-xs text-muted-foreground">
          <span className="tabular-nums">
            {total === 0
              ? "No messages"
              : `${formatNumber(offset + 1)}–${formatNumber(Math.min(offset + PAGE_SIZE, total))} of ${formatNumber(total)}`}
          </span>
          <div className="flex gap-0.5">
            <Button variant="ghost" size="icon-sm" disabled={offset === 0} onClick={() => goTo(Math.max(0, offset - PAGE_SIZE))} aria-label="Newer">
              <ChevronLeft />
            </Button>
            <Button variant="ghost" size="icon-sm" disabled={offset + PAGE_SIZE >= total} onClick={() => goTo(offset + PAGE_SIZE)} aria-label="Older">
              <ChevronRight />
            </Button>
          </div>
        </footer>
      </section>

      {/* Reading pane */}
      <section className={cn("min-w-0 flex-1", !selectedId && "hidden md:block")}>
        <ReadingPane
          emailId={selectedId}
          folder={folder}
          read={selectedEmail ? isRead(selectedEmail) : true}
          onClose={() => setSelectedId(null)}
          onAction={handleAction}
          onToggleRead={handleToggleRead}
        />
      </section>
    </div>
  );
}

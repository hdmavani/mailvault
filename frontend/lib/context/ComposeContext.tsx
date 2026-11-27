"use client";

import { createContext, useContext, useState, ReactNode } from "react";
import { ComposeModal, type DraftContext, type ReplyContext } from "@/components/email/ComposeModal";

interface ComposeContextType {
    isOpen: boolean;
    openCompose: (replyContext?: ReplyContext) => void;
    openDraft: (draftContext: DraftContext) => void;
    closeCompose: () => void;
}

const ComposeContext = createContext<ComposeContextType | undefined>(undefined);

export function ComposeProvider({ children }: { children: ReactNode }) {
    const [isOpen, setIsOpen] = useState(false);
    const [replyContext, setReplyContext] = useState<ReplyContext | undefined>(undefined);
    const [draftContext, setDraftContext] = useState<DraftContext | undefined>(undefined);

    const openCompose = (ctx?: ReplyContext) => {
        setDraftContext(undefined);
        setReplyContext(ctx);
        setIsOpen(true);
    };

    const openDraft = (ctx: DraftContext) => {
        setReplyContext(undefined);
        setDraftContext(ctx);
        setIsOpen(true);
    };

    // Lists refresh through notifyMailChanged() after sends and saves,
    // so closing doesn't need to reload the page
    const closeCompose = () => {
        setIsOpen(false);
        setReplyContext(undefined);
        setDraftContext(undefined);
    };

    return (
        <ComposeContext.Provider value={{ isOpen, openCompose, openDraft, closeCompose }}>
            {children}
            <ComposeModal isOpen={isOpen} onClose={closeCompose} replyContext={replyContext} draftContext={draftContext} />
        </ComposeContext.Provider>
    );
}

export function useCompose() {
    const context = useContext(ComposeContext);
    if (context === undefined) {
        throw new Error("useCompose must be used within a ComposeProvider");
    }
    return context;
}

"use client";

import { createContext, useCallback, useContext, useState, type ReactNode } from "react";

export interface PendingPrompt {
  id: number;
  prompt: string;
  enableGoogleSearch?: boolean;
}

interface CopilotContextValue {
  isOpen: boolean;
  pendingPrompt: PendingPrompt | null;
  openDrawer: () => void;
  closeDrawer: () => void;
  openWithPrompt: (prompt: string, opts?: { enableGoogleSearch?: boolean }) => void;
  clearPendingPrompt: () => void;
}

const CopilotContext = createContext<CopilotContextValue | null>(null);

export function CopilotProvider({ children }: { children: ReactNode }) {
  const [isOpen, setIsOpen] = useState(false);
  const [pendingPrompt, setPendingPrompt] = useState<PendingPrompt | null>(null);

  const openDrawer = useCallback(() => setIsOpen(true), []);
  const closeDrawer = useCallback(() => setIsOpen(false), []);
  const openWithPrompt = useCallback(
    (prompt: string, opts?: { enableGoogleSearch?: boolean }) => {
      setIsOpen(true);
      setPendingPrompt({
        id: Date.now(),
        prompt,
        enableGoogleSearch: opts?.enableGoogleSearch,
      });
    },
    []
  );
  const clearPendingPrompt = useCallback(() => setPendingPrompt(null), []);

  return (
    <CopilotContext.Provider
      value={{
        isOpen,
        pendingPrompt,
        openDrawer,
        closeDrawer,
        openWithPrompt,
        clearPendingPrompt,
      }}
    >
      {children}
    </CopilotContext.Provider>
  );
}

export function useCopilot(): CopilotContextValue {
  const ctx = useContext(CopilotContext);
  if (!ctx) {
    throw new Error("useCopilot must be used within CopilotProvider");
  }
  return ctx;
}

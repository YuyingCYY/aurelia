"use client";

import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";

interface PrivacyBlurContextValue {
  isBlurred: boolean;
  toggleBlur: () => void;
  setBlurred: (next: boolean) => void;
}

const PrivacyBlurContext = createContext<PrivacyBlurContextValue | null>(null);

function isEditableElement(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  const tag = target.tagName;
  return tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || target.isContentEditable;
}

export function PrivacyBlurProvider({ children }: { children: ReactNode }) {
  const [isBlurred, setIsBlurred] = useState(false);

  const toggleBlur = useCallback(() => {
    setIsBlurred((prev) => !prev);
  }, []);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.metaKey || event.ctrlKey || event.altKey) return;
      if (isEditableElement(event.target)) return;
      if (event.key.toLowerCase() === "p") {
        event.preventDefault();
        toggleBlur();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [toggleBlur]);

  return (
    <PrivacyBlurContext.Provider value={{ isBlurred, toggleBlur, setBlurred: setIsBlurred }}>
      {children}
    </PrivacyBlurContext.Provider>
  );
}

export function usePrivacyBlur(): PrivacyBlurContextValue {
  const ctx = useContext(PrivacyBlurContext);
  if (!ctx) {
    throw new Error("usePrivacyBlur must be used within PrivacyBlurProvider");
  }
  return ctx;
}

"use client";

import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { usePathname, useRouter } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { fetchCurrentUser, logout, type UserProfile } from "@/lib/auth";

export type AuthStatus = "loading" | "authenticated" | "unauthenticated";

interface AuthContextValue {
  user: UserProfile | null;
  status: AuthStatus;
  refreshUser: () => Promise<UserProfile | null>;
  setAuthenticatedUser: (user: UserProfile) => void;
  signOut: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

const PUBLIC_PATHS = new Set(["/login", "/register"]);

export function AuthProvider({ children }: { children: ReactNode }) {
  const router = useRouter();
  const pathname = usePathname();
  const qc = useQueryClient();
  const [user, setUser] = useState<UserProfile | null>(null);
  const [status, setStatus] = useState<AuthStatus>("loading");

  const refreshUser = useCallback(async (): Promise<UserProfile | null> => {
    try {
      const me = await fetchCurrentUser();
      setUser(me);
      setStatus("authenticated");
      return me;
    } catch {
      setUser(null);
      setStatus("unauthenticated");
      return null;
    }
  }, []);

  const setAuthenticatedUser = useCallback((nextUser: UserProfile) => {
    setUser(nextUser);
    setStatus("authenticated");
  }, []);

  const signOut = useCallback(async () => {
    try {
      await logout();
    } catch {
      // Ignore network error on logout; clear client state regardless
    }
    setUser(null);
    setStatus("unauthenticated");
    qc.clear();
    router.replace("/login");
  }, [qc, router]);

  useEffect(() => {
    void refreshUser();
  }, [refreshUser]);

  useEffect(() => {
    if (status === "loading") return;
    const isPublic = PUBLIC_PATHS.has(pathname);
    if (status === "unauthenticated" && !isPublic) {
      router.replace("/login");
    } else if (status === "authenticated" && isPublic) {
      router.replace("/");
    }
  }, [status, pathname, router]);

  return (
    <AuthContext.Provider value={{ user, status, refreshUser, setAuthenticatedUser, signOut }}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth must be used within AuthProvider");
  }
  return ctx;
}

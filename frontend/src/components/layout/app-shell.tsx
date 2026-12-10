"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Eye, EyeOff, LayoutDashboard, LogOut, Plane, Receipt, Repeat, Settings, Sparkles, Target, TrendingUp } from "lucide-react";
import type { ReactNode } from "react";
import { CopilotDrawer } from "@/components/ai/copilot-drawer";
import { AuthProvider, useAuth } from "@/components/providers/auth-provider";
import { CopilotProvider, useCopilot } from "@/components/providers/copilot-provider";
import { usePrivacyBlur } from "@/components/providers/privacy-blur-provider";
import { cn } from "@/lib/utils";

const navItems = [
  { href: "/", label: "總覽", icon: LayoutDashboard },
  { href: "/expenses", label: "花費", icon: Receipt },
  { href: "/cashflow", label: "收支", icon: Repeat },
  { href: "/stocks", label: "股票", icon: TrendingUp },
  { href: "/goals", label: "目標", icon: Target },
  { href: "/trips", label: "旅遊", icon: Plane },
  { href: "/settings", label: "設定", icon: Settings },
] as const;

export function AppShell({ children }: { children: ReactNode }) {
  return (
    <AuthProvider>
      <CopilotProvider>
        <AppShellInner>{children}</AppShellInner>
      </CopilotProvider>
    </AuthProvider>
  );
}

function AppShellInner({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const { user, status, signOut } = useAuth();
  const { isBlurred, toggleBlur } = usePrivacyBlur();
  const { openDrawer } = useCopilot();
  const isAuthPage = pathname === "/login" || pathname === "/register";

  // Dedicated clean full-screen layout for login & register pages
  if (isAuthPage) {
    return (
      <div className="flex min-h-screen flex-col items-center justify-center bg-[#0b0f17] px-4 py-10 text-slate-100">
        <div className="mb-2 text-center">
          <span className="text-2xl font-bold tracking-wider text-amber-400">Aurelia</span>
          <p className="mt-1 text-xs text-slate-400">個人智慧資產管理系統</p>
        </div>
        <main className="w-full">{children}</main>
      </div>
    );
  }

  // While checking session or redirecting unauthenticated user to /login, avoid flashing empty 0.00 dashboard
  if (status !== "authenticated") {
    return (
      <div className="flex min-h-screen flex-col items-center justify-center gap-3 bg-[#0b0f17] text-slate-300">
        <div className="h-6 w-6 animate-spin rounded-full border-2 border-amber-400 border-t-transparent" />
        <p className="text-xs text-slate-400">
          {status === "loading" ? "正在驗證登入狀態..." : "正在前往登入頁面..."}
        </p>
      </div>
    );
  }

  return (
    <div className="flex min-h-screen flex-col bg-[#0b0f17] text-slate-100 md:flex-row">
      {/* Desktop Sidebar */}
      <aside className="hidden w-60 shrink-0 flex-col border-r border-slate-800 bg-[#111827] p-4 md:flex">
        <div className="mb-8 flex items-center justify-between px-2">
          <span className="text-lg font-semibold tracking-wide text-amber-400">Aurelia</span>
          <button
            type="button"
            onClick={toggleBlur}
            aria-label={isBlurred ? "顯示金額" : "隱藏金額"}
            title="切換隱私模糊模式 (快捷鍵 P)"
            className="rounded-md p-1.5 text-slate-400 hover:bg-slate-800 hover:text-slate-100"
          >
            {isBlurred ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
          </button>
        </div>
        <nav className="flex flex-1 flex-col gap-1">
          {navItems.map(({ href, label, icon: Icon }) => {
            const active = href === "/" ? pathname === "/" : pathname === href || pathname.startsWith(`${href}/`);
            return (
              <Link
                key={href}
                href={href}
                className={cn(
                  "flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors",
                  active
                    ? "bg-amber-500/15 text-amber-300"
                    : "text-slate-400 hover:bg-slate-800/70 hover:text-slate-100",
                )}
              >
                <Icon className="h-4 w-4" />
                {label}
              </Link>
            );
          })}
        </nav>

        <button
          type="button"
          onClick={openDrawer}
          className="mt-4 flex items-center justify-center gap-2 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs font-semibold text-amber-300 hover:bg-amber-500/20"
        >
          <Sparkles className="h-4 w-4" />
          AI 財務助理
        </button>

        {/* Signed-in User Footer & Sign Out */}
        {user && (
          <div className="mt-4 flex items-center justify-between gap-2 border-t border-slate-800 pt-3">
            <div className="min-w-0">
              <p className="truncate text-xs font-medium text-slate-200">{user.display_name}</p>
              <p className="truncate text-[11px] text-slate-500">{user.email}</p>
            </div>
            <button
              type="button"
              onClick={() => void signOut()}
              title="登出"
              aria-label="登出"
              className="shrink-0 rounded-md p-1.5 text-slate-400 hover:bg-slate-800 hover:text-rose-400"
            >
              <LogOut className="h-4 w-4" />
            </button>
          </div>
        )}
      </aside>

      {/* Mobile Top Header */}
      <div className="flex items-center justify-between border-b border-slate-800 bg-[#111827] px-4 py-2.5 md:hidden">
        <span className="text-base font-semibold tracking-wide text-amber-400">Aurelia</span>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={toggleBlur}
            aria-label={isBlurred ? "顯示金額" : "隱藏金額"}
            className="rounded-md p-1.5 text-slate-400 hover:bg-slate-800 hover:text-slate-100"
          >
            {isBlurred ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
          </button>
          <button
            type="button"
            onClick={() => void signOut()}
            aria-label="登出"
            className="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs text-slate-400 hover:bg-slate-800 hover:text-rose-400"
          >
            <LogOut className="h-3.5 w-3.5" />
            登出
          </button>
        </div>
      </div>

      {/* Main Content */}
      <main className="flex-1 px-4 py-6 pb-24 md:px-8 md:pb-8">{children}</main>

      <button
        type="button"
        onClick={openDrawer}
        aria-label="開啟 AI 財務助理"
        className="fixed bottom-20 right-4 z-30 inline-flex items-center gap-1.5 rounded-full bg-amber-500 px-3.5 py-2.5 text-xs font-semibold text-slate-950 shadow-lg hover:bg-amber-400 md:bottom-6 md:right-6"
      >
        <Sparkles className="h-4 w-4" />
        <span className="hidden sm:inline">AI 助理</span>
      </button>
      <CopilotDrawer />

      {/* Mobile Bottom Tab */}
      <nav
        aria-label="行動導覽"
        className="fixed inset-x-0 bottom-0 z-30 flex items-center justify-around border-t border-slate-800 bg-[#111827]/95 px-2 py-2 backdrop-blur md:hidden"
      >
        {navItems.map(({ href, label, icon: Icon }) => {
          const active = pathname === href;
          return (
            <Link
              key={href}
              href={href}
              className={cn(
                "flex flex-col items-center gap-1 rounded-md px-3 py-1 text-xs",
                active ? "text-amber-400" : "text-slate-400",
              )}
            >
              <Icon className="h-5 w-5" />
              <span>{label}</span>
            </Link>
          );
        })}
      </nav>
    </div>
  );
}

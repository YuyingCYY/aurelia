"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Eye, EyeOff, LayoutDashboard, Receipt, Repeat, Settings, TrendingUp } from "lucide-react";
import type { ReactNode } from "react";
import { usePrivacyBlur } from "@/components/providers/privacy-blur-provider";
import { cn } from "@/lib/utils";

const navItems = [
  { href: "/", label: "總覽", icon: LayoutDashboard },
  { href: "/expenses", label: "花費", icon: Receipt },
  { href: "/cashflow", label: "收支", icon: Repeat },
  { href: "/stocks", label: "股票", icon: TrendingUp },
  { href: "/settings", label: "設定", icon: Settings },
] as const;

export function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const { isBlurred, toggleBlur } = usePrivacyBlur();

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
            const active = pathname === href;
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
      </aside>

      {/* Main Content */}
      <main className="flex-1 px-4 py-6 pb-24 md:px-8 md:pb-8">{children}</main>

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

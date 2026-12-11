"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, Camera, Landmark, TrendingUp, Wallet, ShieldAlert } from "lucide-react";
import { NetWorthChart } from "@/components/dashboard/net-worth-chart";
import { MoneyAmount } from "@/components/ui/money-amount";
import { Select } from "@/components/ui/select";
import { ApiClientError } from "@/lib/api-client";
import { ledgerMetaApi } from "@/lib/ledger-meta";
import { upsertBudgetSchema, wealthApi } from "@/lib/wealth";

const RANGE_OPTIONS = [
  { days: 30, label: "近 30 天" },
  { days: 90, label: "近 90 天" },
  { days: 365, label: "近 1 年" },
] as const;

export default function HomePage() {
  const qc = useQueryClient();
  const [days, setDays] = useState<number>(30);
  const [error, setError] = useState<string | null>(null);

  // Budget form state
  const [categoryId, setCategoryId] = useState<string>("");
  const [budgetAmount, setBudgetAmount] = useState<string>("");
  const [threshold, setThreshold] = useState<string>("80");

  const dashboardQuery = useQuery({
    queryKey: ["dashboard", "net-worth", days],
    queryFn: () => wealthApi.getDashboard(days),
  });

  const categoriesQuery = useQuery({
    queryKey: ["categories", "EXPENSE"],
    queryFn: () => ledgerMetaApi.listCategories("EXPENSE"),
  });

  const snapshotMut = useMutation({
    mutationFn: wealthApi.takeSnapshotNow,
    onSuccess: () => {
      setError(null);
      void qc.invalidateQueries({ queryKey: ["dashboard", "net-worth"] });
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "建立今日快照失敗"),
  });

  const saveBudgetMut = useMutation({
    mutationFn: wealthApi.upsertBudget,
    onSuccess: () => {
      setBudgetAmount("");
      setError(null);
      void qc.invalidateQueries({ queryKey: ["dashboard", "net-worth"] });
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "儲存預算失敗"),
  });

  const deleteBudgetMut = useMutation({
    mutationFn: wealthApi.deleteBudget,
    onSuccess: () => {
      setError(null);
      void qc.invalidateQueries({ queryKey: ["dashboard", "net-worth"] });
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "刪除預算失敗"),
  });

  const handleSaveBudget = (e: FormEvent) => {
    e.preventDefault();
    const parsed = upsertBudgetSchema.safeParse({
      category_id: categoryId === "" ? null : categoryId,
      amount: budgetAmount,
      currency: dashboardQuery.data?.current.base_currency ?? "TWD",
      alert_threshold: threshold,
    });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "預算欄位格式錯誤");
      return;
    }
    saveBudgetMut.mutate(parsed.data);
  };

  const data = dashboardQuery.data;
  const currency = data?.current.base_currency ?? "TWD";

  return (
    <section className="mx-auto max-w-6xl space-y-6">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight text-slate-50">
            總淨資產儀表板
          </h1>
          <p className="text-sm text-slate-400">
            多幣別即時換算總淨資產、現金與股票配置，以及本月預算執行預警。按下{" "}
            <kbd className="rounded bg-slate-800 px-1.5 py-0.5 text-xs text-amber-300">P</kbd>{" "}
            切換隱私模糊。
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            disabled={snapshotMut.isPending}
            onClick={() => snapshotMut.mutate()}
            className="inline-flex items-center gap-1.5 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs font-medium text-amber-300 hover:bg-amber-500/20 disabled:opacity-50"
          >
            <Camera className="h-3.5 w-3.5" />
            {snapshotMut.isPending ? "快照計算中..." : "立即產生今日快照"}
          </button>
          <Link
            href="/reports/annual"
            className="rounded-lg border border-sky-500/40 bg-sky-500/10 px-3 py-2 text-xs font-medium text-sky-300 hover:bg-sky-500/20"
          >
            年度財務回顧
          </Link>
          <Link
            href="/expenses?quickAdd=1"
            className="rounded-lg bg-amber-500 px-3 py-2 text-xs font-semibold text-slate-950 hover:bg-amber-400"
          >
            + 快速記帳
          </Link>
        </div>
      </header>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-300">
          {error}
        </div>
      )}

      {/* Budget Alert Banner */}
      {data && data.alerts.length > 0 && (
        <div
          role="status"
          className="rounded-xl border border-amber-500/40 bg-amber-500/10 p-4 space-y-2"
        >
          <div className="flex items-center gap-2 text-sm font-semibold text-amber-300">
            <AlertTriangle className="h-4 w-4 shrink-0" />
            <span>本月預算預警（{data.alerts.length} 項達到或超過門檻）</span>
          </div>
          <ul className="space-y-1 text-xs text-slate-200">
            {data.alerts.map((a) => (
              <li key={a.id} className="flex flex-wrap items-center justify-between gap-2">
                <span>
                  <span className="font-medium">{a.category_name}</span>：已用{" "}
                  <span className={a.status === "EXCEEDED" ? "font-semibold text-rose-400" : "font-semibold text-amber-300"}>
                    {a.usage_percent}%
                  </span>
                  （門檻 {a.alert_threshold}%）
                </span>
                <span className="font-mono text-slate-300">
                  <MoneyAmount value={a.spent_amount} currency={a.currency} /> /{" "}
                  <MoneyAmount value={a.amount} currency={a.currency} />
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}

      {/* Net Worth Summary Cards */}
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <div className="rounded-xl border border-amber-500/30 bg-gradient-to-br from-[#111827] to-[#1e1b13] p-5">
          <div className="flex items-center justify-between text-xs text-amber-300/90">
            <span>總淨資產 ({currency})</span>
            <Landmark className="h-4 w-4" />
          </div>
          <p className="mt-3 text-2xl font-bold text-amber-400">
            <MoneyAmount value={data?.current.net_worth ?? "0"} currency={currency} />
          </p>
          <p className="mt-1 text-[11px] text-slate-400">
            現金 + 股票市值 − 負債
          </p>
        </div>

        <div className="rounded-xl border border-slate-800 bg-[#111827] p-5">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>現金與銀行帳戶</span>
            <Wallet className="h-4 w-4 text-sky-400" />
          </div>
          <p className="mt-3 text-xl font-semibold text-slate-100">
            <MoneyAmount value={data?.current.cash_total ?? "0"} currency={currency} />
          </p>
          <Link href="/settings" className="mt-1 inline-block text-[11px] text-sky-400 hover:underline">
            管理多幣別帳戶 →
          </Link>
        </div>

        <div className="rounded-xl border border-slate-800 bg-[#111827] p-5">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>台美股投資市值</span>
            <TrendingUp className="h-4 w-4 text-emerald-400" />
          </div>
          <p className="mt-3 text-xl font-semibold text-emerald-400">
            <MoneyAmount value={data?.current.stock_market_value ?? "0"} currency={currency} />
          </p>
          <p className="mt-1 text-[11px] text-slate-400">
            投入成本：<MoneyAmount value={data?.current.stock_cost_basis ?? "0"} currency={currency} />
          </p>
        </div>

        <div className="rounded-xl border border-slate-800 bg-[#111827] p-5">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>貸款與信用卡負債</span>
            <ShieldAlert className="h-4 w-4 text-rose-400" />
          </div>
          <p className="mt-3 text-xl font-semibold text-rose-400">
            <MoneyAmount value={data?.current.liabilities_total ?? "0"} currency={currency} />
          </p>
          <Link href="/cashflow" className="mt-1 inline-block text-[11px] text-rose-300 hover:underline">
            檢視貸款還款進度 →
          </Link>
        </div>
      </div>

      {/* Historical Net Worth Trend Chart */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-base font-semibold text-slate-100">歷史淨資產走勢</h2>
            <p className="text-xs text-slate-400">
              系統每日 08:00 (Asia/Taipei) 自動快照，並依最新匯率換算至 {currency}。
            </p>
          </div>
          <div className="flex gap-1.5">
            {RANGE_OPTIONS.map((opt) => (
              <button
                key={opt.days}
                type="button"
                onClick={() => setDays(opt.days)}
                className={`rounded-lg px-3 py-1.5 text-xs font-medium transition ${
                  days === opt.days
                    ? "bg-amber-500 text-slate-950"
                    : "border border-slate-700 bg-slate-900 text-slate-300 hover:border-amber-400"
                }`}
              >
                {opt.label}
              </button>
            ))}
          </div>
        </div>
        <NetWorthChart history={data?.history ?? []} baseCurrency={currency} />
      </div>

      {/* Monthly Budgets & Threshold Alerts */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-base font-semibold text-slate-100">
              本月預算追蹤 ({data?.year_month ?? ""})
            </h2>
            <p className="text-xs text-slate-400">
              設定全站總支出或特定類別月預算，達到 80%（可自訂）自動黃燈警告、100% 紅燈警示。
            </p>
          </div>
        </div>

        <form onSubmit={handleSaveBudget} className="grid gap-2 sm:grid-cols-5">
          <Select
            value={categoryId}
            onChange={setCategoryId}
            ariaLabel="預算類別"
            className="sm:col-span-2"
            options={[
              { value: "", label: "每月總支出（全類別）" },
              ...(categoriesQuery.data?.map((cat) => ({ value: cat.id, label: cat.name })) ?? []),
            ]}
          />
          <input
            type="text"
            value={budgetAmount}
            onChange={(e) => setBudgetAmount(e.target.value)}
            placeholder="每月預算上限"
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
          />
          <input
            type="number"
            min={1}
            max={100}
            value={threshold}
            onChange={(e) => setThreshold(e.target.value)}
            placeholder="預警門檻 (%)"
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
          />
          <button
            type="submit"
            disabled={saveBudgetMut.isPending}
            className="rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
          >
            儲存預算
          </button>
        </form>

        {data?.budgets.length ? (
          <ul className="space-y-3">
            {data.budgets.map((b) => {
              const pct = Math.min(100, Math.max(0, Number(b.usage_percent)));
              const barColor =
                b.status === "EXCEEDED"
                  ? "bg-rose-500"
                  : b.status === "WARNING"
                    ? "bg-amber-400"
                    : "bg-emerald-500";
              return (
                <li key={b.id} className="rounded-lg border border-slate-800 bg-slate-950/60 p-3.5 space-y-2">
                  <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
                    <div className="flex items-center gap-2">
                      <span
                        className="h-2.5 w-2.5 rounded-full"
                        style={{ backgroundColor: b.category_color }}
                      />
                      <span className="font-medium text-slate-100">{b.category_name}</span>
                      <span
                        className={`rounded px-2 py-0.5 text-[11px] font-medium ${
                          b.status === "EXCEEDED"
                            ? "bg-rose-500/20 text-rose-300"
                            : b.status === "WARNING"
                              ? "bg-amber-500/20 text-amber-300"
                              : "bg-emerald-500/20 text-emerald-300"
                        }`}
                      >
                        {b.usage_percent}%
                      </span>
                    </div>
                    <div className="flex items-center gap-3 text-xs">
                      <span className="font-mono text-slate-300">
                        <MoneyAmount value={b.spent_amount} currency={b.currency} /> /{" "}
                        <MoneyAmount value={b.amount} currency={b.currency} />
                      </span>
                      <button
                        type="button"
                        onClick={() => deleteBudgetMut.mutate(b.id)}
                        className="text-slate-500 hover:text-rose-400"
                      >
                        刪除
                      </button>
                    </div>
                  </div>
                  <div className="h-2 w-full overflow-hidden rounded-full bg-slate-800">
                    <div
                      className={`h-full rounded-full transition-all ${barColor}`}
                      style={{ width: `${pct}%` }}
                    />
                  </div>
                </li>
              );
            })}
          </ul>
        ) : (
          <p className="text-xs text-slate-400">尚未設定任何月預算，立即新增第一筆預算控管開支。</p>
        )}
      </div>
    </section>
  );
}

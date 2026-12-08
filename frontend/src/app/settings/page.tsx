"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bell, FileSpreadsheet, ShieldCheck, Sparkles } from "lucide-react";
import { MoneyAmount } from "@/components/ui/money-amount";
import { ApiClientError } from "@/lib/api-client";
import {
  createAccountSchema,
  createCategorySchema,
  createTagSchema,
  ledgerMetaApi,
  type AccountType,
  type CategoryType,
} from "@/lib/ledger-meta";
import { systemJobsApi } from "@/lib/system-jobs";

const accountTypeLabels: Record<AccountType, string> = {
  CASH: "現金",
  BANK: "銀行活存",
  CREDIT_CARD: "信用卡",
  BROKERAGE: "證券交割戶",
  LOAN: "貸款帳戶",
};

const jobNameLabels: Record<string, string> = {
  sync_tw_stock_prices: "台股收盤價同步",
  sync_us_stock_prices: "美股收盤價同步",
  sync_fx_rates: "每日匯率同步",
  generate_recurring_tx: "固定開銷自動扣款",
  generate_monthly_incomes: "每月固定薪資入帳",
  snapshot_daily_net_worth: "每日總淨資產快照",
};

const jobStatusConfig: Record<string, { label: string; className: string }> = {
  SUCCESS: { label: "執行成功", className: "bg-emerald-500/15 text-emerald-300" },
  SKIPPED_HOLIDAY: { label: "休市略過", className: "bg-sky-500/15 text-sky-300" },
  RUNNING: { label: "執行中", className: "bg-amber-500/15 text-amber-300" },
  FAILED: { label: "執行失敗", className: "bg-rose-500/15 text-rose-300" },
};

export default function SettingsPage() {
  const qc = useQueryClient();
  const [error, setError] = useState<string | null>(null);

  // Account form state
  const [accName, setAccName] = useState("");
  const [accType, setAccType] = useState<AccountType>("BANK");
  const [accCurrency, setAccCurrency] = useState("TWD");
  const [accBalance, setAccBalance] = useState("0");

  // Category form state
  const [catName, setCatName] = useState("");
  const [catType, setCatType] = useState<CategoryType>("EXPENSE");

  // Tag form state
  const [tagName, setTagName] = useState("");

  const accountsQuery = useQuery({
    queryKey: ["accounts"],
    queryFn: () => ledgerMetaApi.listAccounts(true),
  });
  const categoriesQuery = useQuery({
    queryKey: ["categories"],
    queryFn: () => ledgerMetaApi.listCategories(),
  });
  const tagsQuery = useQuery({
    queryKey: ["tags"],
    queryFn: () => ledgerMetaApi.listTags(),
  });
  const jobsQuery = useQuery({
    queryKey: ["system", "jobs"],
    queryFn: systemJobsApi.listRuns,
  });
  const triggerJobMut = useMutation({
    mutationFn: systemJobsApi.trigger,
    onSuccess: () => {
      setError(null);
      void qc.invalidateQueries({ queryKey: ["system", "jobs"] });
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "觸發排程同步失敗"),
  });

  const createAccMut = useMutation({
    mutationFn: ledgerMetaApi.createAccount,
    onSuccess: () => {
      setAccName("");
      setAccBalance("0");
      setError(null);
      void qc.invalidateQueries({ queryKey: ["accounts"] });
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "建立帳戶失敗"),
  });

  const deleteAccMut = useMutation({
    mutationFn: ledgerMetaApi.deleteAccount,
    onSuccess: () => {
      setError(null);
      void qc.invalidateQueries({ queryKey: ["accounts"] });
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "無法刪除帳戶"),
  });

  const createCatMut = useMutation({
    mutationFn: ledgerMetaApi.createCategory,
    onSuccess: () => {
      setCatName("");
      setError(null);
      void qc.invalidateQueries({ queryKey: ["categories"] });
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "建立類別失敗"),
  });

  const deleteCatMut = useMutation({
    mutationFn: ledgerMetaApi.deleteCategory,
    onSuccess: () => {
      setError(null);
      void qc.invalidateQueries({ queryKey: ["categories"] });
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "無法刪除類別"),
  });

  const createTagMut = useMutation({
    mutationFn: ledgerMetaApi.createTag,
    onSuccess: () => {
      setTagName("");
      setError(null);
      void qc.invalidateQueries({ queryKey: ["tags"] });
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "建立標籤失敗"),
  });

  const deleteTagMut = useMutation({
    mutationFn: ledgerMetaApi.deleteTag,
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["tags"] }),
  });

  const handleCreateAccount = (e: FormEvent) => {
    e.preventDefault();
    const parsed = createAccountSchema.safeParse({
      name: accName,
      type: accType,
      currency: accCurrency.toUpperCase(),
      initial_balance: accBalance,
    });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "帳戶欄位格式錯誤");
      return;
    }
    createAccMut.mutate(parsed.data);
  };

  const handleCreateCategory = (e: FormEvent) => {
    e.preventDefault();
    const parsed = createCategorySchema.safeParse({ name: catName, type: catType });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "類別名稱無效");
      return;
    }
    createCatMut.mutate(parsed.data);
  };

  const handleCreateTag = (e: FormEvent) => {
    e.preventDefault();
    const parsed = createTagSchema.safeParse({ name: tagName });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "標籤名稱無效");
      return;
    }
    createTagMut.mutate(parsed.data);
  };

  return (
    <section className="mx-auto max-w-4xl space-y-6">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold text-slate-50">系統與帳務設定</h1>
          <p className="text-sm text-slate-400">管理您的多幣別帳戶、收支類別、標籤與帳號安全。</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Link
            href="/settings/notifications"
            className="inline-flex items-center gap-2 rounded-lg border border-purple-500/40 bg-purple-500/10 px-3 py-2 text-xs font-medium text-purple-300 hover:bg-purple-500/20"
          >
            <Bell className="h-4 w-4" />
            預警推播通知
          </Link>
          <Link
            href="/settings/data"
            className="inline-flex items-center gap-2 rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-3 py-2 text-xs font-medium text-emerald-300 hover:bg-emerald-500/20"
          >
            <FileSpreadsheet className="h-4 w-4" />
            資料匯出與匯入
          </Link>
          <Link
            href="/settings/ai"
            className="inline-flex items-center gap-2 rounded-lg border border-sky-500/40 bg-sky-500/10 px-3 py-2 text-xs font-medium text-sky-300 hover:bg-sky-500/20"
          >
            <Sparkles className="h-4 w-4" />
            AI 助理 (Gemini BYOK)
          </Link>
          <Link
            href="/settings/security"
            className="inline-flex items-center gap-2 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs font-medium text-amber-300 hover:bg-amber-500/20"
          >
            <ShieldCheck className="h-4 w-4" />
            2FA 與安全設定
          </Link>
        </div>
      </header>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-300">
          {error}
        </div>
      )}

      {/* Accounts */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <h2 className="text-base font-semibold text-slate-100">多帳戶管理</h2>
        <form onSubmit={handleCreateAccount} className="grid gap-2 sm:grid-cols-5">
          <input
            type="text"
            value={accName}
            onChange={(e) => setAccName(e.target.value)}
            placeholder="帳戶名稱（例：玉山活存）"
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 sm:col-span-2"
          />
          <select
            value={accType}
            onChange={(e) => setAccType(e.target.value as AccountType)}
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
          >
            {Object.entries(accountTypeLabels).map(([k, label]) => (
              <option key={k} value={k}>
                {label}
              </option>
            ))}
          </select>
          <input
            type="text"
            value={accBalance}
            onChange={(e) => setAccBalance(e.target.value)}
            placeholder="期初餘額"
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
          />
          <div className="flex gap-2">
            <input
              type="text"
              value={accCurrency}
              onChange={(e) => setAccCurrency(e.target.value)}
              maxLength={3}
              className="w-16 rounded-lg border border-slate-700 bg-slate-950 px-2 py-2 text-center font-mono text-sm uppercase text-slate-100"
            />
            <button
              type="submit"
              className="flex-1 rounded-lg bg-amber-500 px-3 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400"
            >
              新增
            </button>
          </div>
        </form>

        <ul className="divide-y divide-slate-800">
          {accountsQuery.data?.map((acc) => (
            <li key={acc.id} className="flex items-center justify-between py-3 text-sm">
              <div>
                <span className="font-medium text-slate-100">{acc.name}</span>
                <span className="ml-2 rounded bg-slate-800 px-2 py-0.5 text-xs text-slate-400">
                  {accountTypeLabels[acc.type]}
                </span>
                {acc.is_archived && (
                  <span className="ml-2 rounded bg-slate-800 px-2 py-0.5 text-xs text-amber-400">已封存</span>
                )}
              </div>
              <div className="flex items-center gap-4">
                <MoneyAmount value={acc.current_balance} currency={acc.currency} className="text-slate-200" />
                <button
                  type="button"
                  onClick={() => deleteAccMut.mutate(acc.id)}
                  className="text-xs text-slate-400 hover:text-rose-400"
                >
                  刪除
                </button>
              </div>
            </li>
          ))}
        </ul>
      </div>

      {/* Categories */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <h2 className="text-base font-semibold text-slate-100">收支類別管理</h2>
        <form onSubmit={handleCreateCategory} className="flex flex-wrap gap-2">
          <input
            type="text"
            value={catName}
            onChange={(e) => setCatName(e.target.value)}
            placeholder="新增類別名稱"
            className="flex-1 rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
          />
          <select
            value={catType}
            onChange={(e) => setCatType(e.target.value as CategoryType)}
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
          >
            <option value="EXPENSE">支出</option>
            <option value="INCOME">收入</option>
          </select>
          <button
            type="submit"
            className="rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400"
          >
            新增類別
          </button>
        </form>

        <div className="flex flex-wrap gap-2">
          {categoriesQuery.data?.map((cat) => (
            <span
              key={cat.id}
              className="inline-flex items-center gap-2 rounded-full border border-slate-700 bg-slate-900 px-3 py-1 text-xs text-slate-200"
            >
              <span>{cat.name}</span>
              <span className="text-[10px] text-slate-400">{cat.type === "EXPENSE" ? "支出" : "收入"}</span>
              <button
                type="button"
                onClick={() => deleteCatMut.mutate(cat.id)}
                className="text-slate-500 hover:text-rose-400"
                aria-label={`刪除類別 ${cat.name}`}
              >
                ×
              </button>
            </span>
          ))}
        </div>
      </div>

      {/* Tags */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <h2 className="text-base font-semibold text-slate-100">自訂標籤 (Tags)</h2>
        <form onSubmit={handleCreateTag} className="flex gap-2">
          <input
            type="text"
            value={tagName}
            onChange={(e) => setTagName(e.target.value)}
            placeholder="例：出差、旅遊、可報帳"
            className="flex-1 rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
          />
          <button
            type="submit"
            className="rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400"
          >
            新增標籤
          </button>
        </form>

        <div className="flex flex-wrap gap-2">
          {tagsQuery.data?.map((tag) => (
            <span
              key={tag.id}
              className="inline-flex items-center gap-1.5 rounded-full border border-slate-700 bg-slate-900 px-3 py-1 text-xs text-amber-200"
            >
              #{tag.name}
              <button
                type="button"
                onClick={() => deleteTagMut.mutate(tag.id)}
                className="text-slate-500 hover:text-rose-400"
                aria-label={`刪除標籤 ${tag.name}`}
              >
                ×
              </button>
            </span>
          ))}
        </div>
      </div>

      {/* Scheduler Job Runs */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-base font-semibold text-slate-100">排程與自動化任務狀態</h2>
            <p className="text-xs text-slate-400">檢視最近一次台股、美股收盤價、匯率、固定扣款與月收排程執行紀錄。</p>
          </div>
          <div className="flex flex-wrap gap-2">
            {(
              [
                ["sync_tw_stock_prices", "同步台股"],
                ["sync_us_stock_prices", "同步美股"],
                ["sync_fx_rates", "同步匯率"],
                ["generate_recurring_tx", "執行固定扣款"],
                ["generate_monthly_incomes", "初始化本月薪資"],
                ["snapshot_daily_net_worth", "產生每日淨資產快照"],
              ] as const
            ).map(([jobName, label]) => (
              <button
                key={jobName}
                type="button"
                disabled={triggerJobMut.isPending}
                onClick={() => triggerJobMut.mutate(jobName)}
                className="rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs text-slate-200 hover:border-amber-400 hover:text-amber-300 disabled:opacity-50"
              >
                {label}
              </button>
            ))}
          </div>
        </div>

        {jobsQuery.data?.length ? (
          <ul className="divide-y divide-slate-800 text-xs">
            {jobsQuery.data.slice(0, 8).map((run) => {
              const statusInfo = jobStatusConfig[run.status] ?? {
                label: run.status,
                className: "bg-slate-800 text-slate-300",
              };
              return (
                <li key={run.id} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
                  <div className="flex items-center gap-2">
                    <span className="font-medium text-slate-100">
                      {jobNameLabels[run.job_name] ?? run.job_name}
                    </span>
                    <span className={`rounded px-2 py-0.5 text-[11px] font-medium ${statusInfo.className}`}>
                      {statusInfo.label}
                    </span>
                    <span className="text-slate-400">處理 {run.processed_count} 筆</span>
                  </div>
                  <span className="font-mono text-slate-500">
                    {new Date(run.started_at).toLocaleString("zh-TW")}
                  </span>
                </li>
              );
            })}
          </ul>
        ) : (
          <p className="text-xs text-slate-400">尚無排程執行紀錄。</p>
        )}
      </div>
    </section>
  );
}

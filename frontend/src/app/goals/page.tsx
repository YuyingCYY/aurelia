"use client";

import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, ShieldCheck, Sparkles, Target, Trash2 } from "lucide-react";
import { useCopilot } from "@/components/providers/copilot-provider";
import { MoneyAmount } from "@/components/ui/money-amount";
import { ApiClientError } from "@/lib/api-client";
import { ledgerMetaApi } from "@/lib/ledger-meta";
import { upsertGoalSchema, wealthApi, type GoalCategory } from "@/lib/wealth";

const categoryLabels: Record<GoalCategory, string> = {
  EMERGENCY_FUND: "緊急預備金",
  SAVINGS: "儲蓄目標",
  HOUSE: "買房頭期款",
  RETIREMENT: "退休金",
  TRAVEL: "旅遊基金",
  OTHER: "其他目標",
};

export default function GoalsPage() {
  const qc = useQueryClient();
  const { openWithPrompt } = useCopilot();
  const [error, setError] = useState<string | null>(null);

  const [name, setName] = useState("");
  const [category, setCategory] = useState<GoalCategory>("EMERGENCY_FUND");
  const [targetAmount, setTargetAmount] = useState("");
  const [currentAmount, setCurrentAmount] = useState("0");
  const [linkedAccountId, setLinkedAccountId] = useState("");
  const [targetDate, setTargetDate] = useState("");

  const goalsQuery = useQuery({
    queryKey: ["goals"],
    queryFn: wealthApi.listGoals,
  });

  const accountsQuery = useQuery({
    queryKey: ["accounts"],
    queryFn: () => ledgerMetaApi.listAccounts(false),
  });

  const createMut = useMutation({
    mutationFn: wealthApi.createGoal,
    onSuccess: () => {
      setName("");
      setTargetAmount("");
      setCurrentAmount("0");
      setLinkedAccountId("");
      setTargetDate("");
      setError(null);
      void qc.invalidateQueries({ queryKey: ["goals"] });
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "建立財務目標失敗"),
  });

  const deleteMut = useMutation({
    mutationFn: wealthApi.deleteGoal,
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["goals"] }),
  });

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    const parsed = upsertGoalSchema.safeParse({
      name,
      category,
      target_amount: targetAmount,
      current_amount: currentAmount || "0",
      linked_account_id: linkedAccountId === "" ? null : linkedAccountId,
      currency: "TWD",
      target_date: targetDate || undefined,
    });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "請檢查目標欄位");
      return;
    }
    createMut.mutate(parsed.data);
  };

  const ov = goalsQuery.data;

  return (
    <section className="mx-auto max-w-5xl space-y-6">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold text-slate-50">財務目標與緊急預備金追蹤</h1>
          <p className="text-sm text-slate-400">
            依據近 3 個月平均月儲蓄自動推算各目標的預估達標月份，並對照 6 個月緊急預備金建議額度。
          </p>
        </div>
        <button
          type="button"
          onClick={() =>
            openWithPrompt(
              "請呼叫 get_cashflow_overview 評估我目前的財務目標達成進度、近 3 個月平均月儲蓄率以及緊急預備金水位，並給我具體的儲蓄配置建議。"
            )
          }
          className="inline-flex items-center gap-1.5 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs font-semibold text-amber-300 hover:bg-amber-500/20"
        >
          <Sparkles className="h-3.5 w-3.5" />
          ✨ AI 財務目標健檢
        </button>
      </header>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-300">
          {error}
        </div>
      )}

      {/* Savings & Emergency Fund KPI */}
      <div className="grid gap-4 sm:grid-cols-3">
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">近 3 個月平均月儲蓄</p>
          <p
            className={`mt-1 text-xl font-semibold ${
              Number(ov?.avg_monthly_savings ?? 0) > 0 ? "text-emerald-400" : "text-rose-400"
            }`}
          >
            <MoneyAmount value={ov?.avg_monthly_savings ?? "0"} />
          </p>
          <p className="mt-1 text-[11px] text-slate-500">用於推算所有目標的預估達標月份</p>
        </div>

        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>建議緊急預備金（6 個月支出）</span>
            <ShieldCheck className="h-4 w-4 text-sky-400" />
          </div>
          <p className="mt-1 text-xl font-semibold text-sky-300">
            <MoneyAmount value={ov?.recommended_emergency_fund ?? "0"} />
          </p>
          <p className="mt-1 text-[11px] text-slate-500">
            近 3 個月平均月支出：<MoneyAmount value={ov?.avg_monthly_expense ?? "0"} />
          </p>
        </div>

        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">目前現金可支應月數</p>
          <p className="mt-1 font-mono text-xl font-semibold text-amber-300">
            {ov?.emergency_fund_months ?? "0.0"} 個月
          </p>
          <p className="mt-1 text-[11px] text-slate-500">建議維持 6 個月以上生活費作為安全網</p>
        </div>
      </div>

      {/* Create Goal Form */}
      <form onSubmit={handleSubmit} className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <div className="flex items-center gap-2">
          <Target className="h-4 w-4 text-amber-400" />
          <h2 className="text-base font-semibold text-slate-100">新增財務目標</h2>
        </div>

        <div className="grid gap-3 sm:grid-cols-3">
          <div className="space-y-1">
            <label htmlFor="goal-name" className="block text-xs font-medium text-slate-300">
              目標名稱
            </label>
            <input
              id="goal-name"
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="例：緊急預備金 30 萬、買房頭期款"
              required
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
          </div>
          <div className="space-y-1">
            <label htmlFor="goal-category" className="block text-xs font-medium text-slate-300">
              目標類型
            </label>
            <select
              id="goal-category"
              value={category}
              onChange={(e) => setCategory(e.target.value as GoalCategory)}
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            >
              {Object.entries(categoryLabels).map(([k, label]) => (
                <option key={k} value={k}>
                  {label}
                </option>
              ))}
            </select>
          </div>
          <div className="space-y-1">
            <label htmlFor="goal-target" className="block text-xs font-medium text-slate-300">
              目標金額 (TWD)
            </label>
            <input
              id="goal-target"
              type="text"
              value={targetAmount}
              onChange={(e) => setTargetAmount(e.target.value)}
              placeholder="例：300000"
              required
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
            />
          </div>
        </div>

        <div className="grid gap-3 sm:grid-cols-4 items-end">
          <div className="space-y-1">
            <label htmlFor="goal-account" className="block text-xs font-medium text-slate-300">
              綁定帳戶（選填，自動連動餘額）
            </label>
            <select
              id="goal-account"
              value={linkedAccountId}
              onChange={(e) => setLinkedAccountId(e.target.value)}
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            >
              <option value="">手動填寫累積金額</option>
              {accountsQuery.data?.map((acc) => (
                <option key={acc.id} value={acc.id}>
                  {acc.name} ({acc.currency})
                </option>
              ))}
            </select>
          </div>
          <div className="space-y-1">
            <label htmlFor="goal-current" className="block text-xs font-medium text-slate-300">
              目前累積金額（未綁定帳戶時）
            </label>
            <input
              id="goal-current"
              type="text"
              value={currentAmount}
              onChange={(e) => setCurrentAmount(e.target.value)}
              disabled={linkedAccountId !== ""}
              placeholder="0"
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100 disabled:opacity-50"
            />
          </div>
          <div className="space-y-1">
            <label htmlFor="goal-date" className="block text-xs font-medium text-slate-300">
              預計達成日期（選填）
            </label>
            <input
              id="goal-date"
              type="date"
              value={targetDate}
              onChange={(e) => setTargetDate(e.target.value)}
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
          </div>
          <button
            type="submit"
            disabled={createMut.isPending}
            className="rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
          >
            新增目標
          </button>
        </div>
      </form>

      {/* Goals Progress List */}
      <div className="space-y-3">
        {ov?.goals.length ? (
          ov.goals.map((g) => {
            const pct = Math.min(100, Math.max(0, Number(g.progress_percent)));
            const achieved = g.status === "ACHIEVED";
            return (
              <div key={g.id} className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-base font-semibold text-slate-100">{g.name}</span>
                    <span className="rounded bg-slate-800 px-2 py-0.5 text-xs text-slate-300">
                      {categoryLabels[g.category] ?? g.category}
                    </span>
                    {g.linked_account_name && (
                      <span className="rounded bg-sky-500/15 px-2 py-0.5 text-xs text-sky-300">
                        連動：{g.linked_account_name}
                      </span>
                    )}
                    {achieved && (
                      <span className="inline-flex items-center gap-1 rounded bg-emerald-500/15 px-2 py-0.5 text-xs font-medium text-emerald-300">
                        <CheckCircle2 className="h-3.5 w-3.5" />
                        已達成
                      </span>
                    )}
                  </div>
                  <button
                    type="button"
                    onClick={() => deleteMut.mutate(g.id)}
                    aria-label={`刪除目標 ${g.name}`}
                    className="text-slate-500 hover:text-rose-400"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>

                <div className="h-2.5 w-full overflow-hidden rounded-full bg-slate-800">
                  <div
                    className={`h-full rounded-full transition-all ${achieved ? "bg-emerald-400" : "bg-amber-400"}`}
                    style={{ width: `${pct}%` }}
                  />
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-400">
                  <span>
                    進度 <strong className="font-mono text-slate-100">{g.progress_percent}%</strong>（
                    <MoneyAmount value={g.effective_current_amount} currency={g.currency} className="text-slate-200" /> /{" "}
                    <MoneyAmount value={g.target_amount} currency={g.currency} className="text-slate-200" />）
                  </span>
                  <span>
                    {achieved ? (
                      <span className="text-emerald-300">恭喜！此財務目標已達標</span>
                    ) : g.estimated_months_to_goal !== null ? (
                      <>
                        依目前儲蓄速度預估於{" "}
                        <strong className="font-mono text-amber-300">{g.estimated_completion_month}</strong>{" "}
                        達標（約 {g.estimated_months_to_goal} 個月）
                      </>
                    ) : (
                      <span className="text-rose-300">{g.estimated_completion_month}</span>
                    )}
                  </span>
                </div>
              </div>
            );
          })
        ) : (
          <div className="rounded-xl border border-dashed border-slate-800 p-8 text-center text-sm text-slate-400">
            尚未建立任何財務目標，立即新增您的緊急預備金或儲蓄計畫！
          </div>
        )}
      </div>
    </section>
  );
}

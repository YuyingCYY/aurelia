"use client";

import { useMemo, useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Trash2 } from "lucide-react";
import { MoneyAmount } from "@/components/ui/money-amount";
import { ApiClientError } from "@/lib/api-client";
import {
  cashflowApi,
  createIncomeProfileSchema,
  createRecurringSchema,
  type MonthlyIncomeItem,
} from "@/lib/cashflow";

function currentYearMonth(): string {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
}

function todayISO(): string {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
}

export default function CashflowPage() {
  const qc = useQueryClient();
  const [yearMonth, setYearMonth] = useState(currentYearMonth);
  const [error, setError] = useState<string | null>(null);

  // Recurring form
  const [recName, setRecName] = useState("");
  const [recAmount, setRecAmount] = useState("");
  const [recBillingDay, setRecBillingDay] = useState("5");
  const [isLoan, setIsLoan] = useState(false);
  const [totalInst, setTotalInst] = useState("60");
  const [paidInst, setPaidInst] = useState("0");
  const [principalRem, setPrincipalRem] = useState("");

  // Income profile form
  const [profName, setProfName] = useState("");
  const [payType, setPayType] = useState<"MONTHLY" | "ANNUAL">("MONTHLY");
  const [baseAmount, setBaseAmount] = useState("");
  const [annualMonths, setAnnualMonths] = useState("14");

  // Override state
  const [editingIncome, setEditingIncome] = useState<MonthlyIncomeItem | null>(null);
  const [adjLabel, setAdjLabel] = useState("加班費 / 獎金");
  const [adjAmount, setAdjAmount] = useState("");
  const [adjNote, setAdjNote] = useState("");

  const recurringQuery = useQuery({
    queryKey: ["recurring"],
    queryFn: cashflowApi.listRecurring,
  });
  const monthlyIncomeQuery = useQuery({
    queryKey: ["incomes", "monthly", yearMonth],
    queryFn: () => cashflowApi.listMonthlyIncomes(yearMonth),
  });

  const createRecMut = useMutation({
    mutationFn: cashflowApi.createRecurring,
    onSuccess: () => {
      setRecName("");
      setRecAmount("");
      setPrincipalRem("");
      setIsLoan(false);
      setError(null);
      void qc.invalidateQueries({ queryKey: ["recurring"] });
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "新增固定開銷失敗"),
  });

  const deleteRecMut = useMutation({
    mutationFn: cashflowApi.deleteRecurring,
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["recurring"] }),
  });

  const createProfMut = useMutation({
    mutationFn: cashflowApi.createIncomeProfile,
    onSuccess: () => {
      setProfName("");
      setBaseAmount("");
      setError(null);
      void qc.invalidateQueries({ queryKey: ["incomes"] });
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "新增收入設定失敗"),
  });

  const overrideMut = useMutation({
    mutationFn: (payload: { income_profile_id: string; adjustments: Array<{ label: string; amount: string }>; note: string }) =>
      cashflowApi.overrideMonthlyIncome(yearMonth, payload),
    onSuccess: () => {
      setEditingIncome(null);
      setAdjAmount("");
      setAdjNote("");
      setError(null);
      void qc.invalidateQueries({ queryKey: ["incomes", "monthly", yearMonth] });
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "覆寫當月實領失敗"),
  });

  const totals = useMemo(() => {
    const incomeSum = (monthlyIncomeQuery.data ?? []).reduce((acc, m) => acc + Number(m.actual_amount), 0);
    const fixedSum = (recurringQuery.data ?? [])
      .filter((r) => r.is_active)
      .reduce((acc, r) => acc + Number(r.amount), 0);
    const debtSum = (recurringQuery.data ?? [])
      .filter((r) => r.is_active && r.is_loan && r.principal_remaining)
      .reduce((acc, r) => acc + Number(r.principal_remaining), 0);
    return {
      income: incomeSum.toFixed(2),
      fixed: fixedSum.toFixed(2),
      debt: debtSum.toFixed(2),
    };
  }, [monthlyIncomeQuery.data, recurringQuery.data]);

  const handleCreateRecurring = (e: FormEvent) => {
    e.preventDefault();
    const parsed = createRecurringSchema.safeParse({
      name: recName,
      amount: recAmount,
      currency: "TWD",
      frequency: "MONTHLY",
      billing_day: recBillingDay,
      start_date: todayISO(),
      is_loan: isLoan,
      total_installments: isLoan ? totalInst : undefined,
      paid_installments: isLoan ? paidInst : 0,
      principal_remaining: isLoan && principalRem ? principalRem : undefined,
    });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "請檢查固定開銷欄位");
      return;
    }
    createRecMut.mutate(parsed.data);
  };

  const handleCreateProfile = (e: FormEvent) => {
    e.preventDefault();
    const parsed = createIncomeProfileSchema.safeParse({
      name: profName,
      pay_type: payType,
      base_amount: baseAmount,
      annual_months: payType === "ANNUAL" ? annualMonths : "12",
      pay_day: 5,
      currency: "TWD",
    });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "請檢查收入設定欄位");
      return;
    }
    createProfMut.mutate(parsed.data);
  };

  const handleSaveOverride = (e: FormEvent) => {
    e.preventDefault();
    if (!editingIncome || !adjAmount.trim()) return;
    overrideMut.mutate({
      income_profile_id: editingIncome.income_profile_id,
      adjustments: [
        ...editingIncome.adjustments,
        { label: adjLabel.trim() || "當月微調", amount: adjAmount.trim() },
      ],
      note: adjNote,
    });
  };

  return (
    <section className="mx-auto max-w-5xl space-y-6">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold text-slate-50">固定開銷與彈性收入</h1>
          <p className="text-sm text-slate-400">管理房貸、車貸、訂閱制固定開銷，以及月薪／年薪與當月實領調整。</p>
        </div>
        <input
          type="month"
          value={yearMonth}
          onChange={(e) => setYearMonth(e.target.value)}
          aria-label="選擇檢視月份"
          className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
        />
      </header>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-300">
          {error}
        </div>
      )}

      {/* Summary KPI */}
      <div className="grid gap-4 sm:grid-cols-3">
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">{yearMonth} 預計／實領收入</p>
          <p className="mt-1 text-xl font-semibold text-emerald-400">
            <MoneyAmount value={totals.income} />
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">每月固定開銷總計</p>
          <p className="mt-1 text-xl font-semibold text-rose-400">
            <MoneyAmount value={totals.fixed} />
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">尚未清償貸款總本金</p>
          <p className="mt-1 text-xl font-semibold text-amber-400">
            <MoneyAmount value={totals.debt} />
          </p>
        </div>
      </div>

      {/* Fixed Expenses & Loans */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <h2 className="text-base font-semibold text-slate-100">固定開銷與貸款追蹤</h2>
        <form onSubmit={handleCreateRecurring} className="space-y-3 rounded-lg border border-slate-800 bg-slate-950/60 p-4">
          <div className="grid gap-2 sm:grid-cols-4">
            <input
              type="text"
              value={recName}
              onChange={(e) => setRecName(e.target.value)}
              placeholder="名稱（例：車貸、房租、Netflix）"
              required
              className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 sm:col-span-2"
            />
            <input
              type="text"
              value={recAmount}
              onChange={(e) => setRecAmount(e.target.value)}
              placeholder="每期金額"
              required
              className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
            />
            <input
              type="number"
              min={1}
              max={31}
              value={recBillingDay}
              onChange={(e) => setRecBillingDay(e.target.value)}
              placeholder="扣款日 (1-31)"
              className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
          </div>

          <div className="flex flex-wrap items-center gap-4">
            <label className="inline-flex items-center gap-2 text-xs text-slate-300">
              <input
                type="checkbox"
                checked={isLoan}
                onChange={(e) => setIsLoan(e.target.checked)}
                className="rounded border-slate-600"
              />
              此項為分期貸款（追蹤總期數與剩餘本金）
            </label>
            <button
              type="submit"
              className="ml-auto rounded-lg bg-amber-500 px-4 py-1.5 text-xs font-semibold text-slate-950 hover:bg-amber-400"
            >
              新增固定開銷
            </button>
          </div>

          {isLoan && (
            <div className="grid gap-2 sm:grid-cols-3">
              <input
                type="number"
                value={totalInst}
                onChange={(e) => setTotalInst(e.target.value)}
                placeholder="總期數（如 60）"
                className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-slate-100"
              />
              <input
                type="number"
                value={paidInst}
                onChange={(e) => setPaidInst(e.target.value)}
                placeholder="已繳期數"
                className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-slate-100"
              />
              <input
                type="text"
                value={principalRem}
                onChange={(e) => setPrincipalRem(e.target.value)}
                placeholder="剩餘本金"
                className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-slate-100"
              />
            </div>
          )}
        </form>

        <ul className="divide-y divide-slate-800">
          {recurringQuery.data?.map((r) => (
            <li key={r.id} className="space-y-2 py-3 text-sm">
              <div className="flex items-center justify-between">
                <div>
                  <span className="font-medium text-slate-100">{r.name}</span>
                  <span className="ml-2 text-xs text-slate-400">每月 {r.billing_day} 號扣款</span>
                  {r.is_loan && (
                    <span className="ml-2 rounded bg-amber-500/15 px-2 py-0.5 text-xs text-amber-300">
                      貸款 {r.paid_installments}/{r.total_installments ?? "?"} 期（{r.loan_progress_percent}%）
                    </span>
                  )}
                </div>
                <div className="flex items-center gap-4">
                  <MoneyAmount value={r.amount} currency={r.currency} className="text-rose-300" />
                  <button
                    type="button"
                    onClick={() => deleteRecMut.mutate(r.id)}
                    aria-label={`刪除 ${r.name}`}
                    className="text-slate-500 hover:text-rose-400"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              </div>
              {r.is_loan && r.total_installments && (
                <div className="h-1.5 w-full overflow-hidden rounded-full bg-slate-800">
                  <div
                    className="h-full rounded-full bg-amber-400"
                    style={{ width: `${Math.min(100, Number(r.loan_progress_percent))}%` }}
                  />
                </div>
              )}
            </li>
          ))}
        </ul>
      </div>

      {/* Income Profiles & Monthly Override */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <h2 className="text-base font-semibold text-slate-100">固定收入與 {yearMonth} 實領調整</h2>

        <form onSubmit={handleCreateProfile} className="grid gap-2 sm:grid-cols-5">
          <input
            type="text"
            value={profName}
            onChange={(e) => setProfName(e.target.value)}
            placeholder="收入名稱（例：本業薪資）"
            required
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 sm:col-span-2"
          />
          <select
            value={payType}
            onChange={(e) => setPayType(e.target.value as "MONTHLY" | "ANNUAL")}
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
          >
            <option value="MONTHLY">月薪制</option>
            <option value="ANNUAL">年薪制</option>
          </select>
          <input
            type="text"
            value={baseAmount}
            onChange={(e) => setBaseAmount(e.target.value)}
            placeholder={payType === "ANNUAL" ? "年薪總額" : "月薪金額"}
            required
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
          />
          <div className="flex gap-2">
            {payType === "ANNUAL" && (
              <input
                type="text"
                value={annualMonths}
                onChange={(e) => setAnnualMonths(e.target.value)}
                placeholder="月數"
                className="w-16 rounded-lg border border-slate-700 bg-slate-950 px-2 py-2 text-center font-mono text-sm text-slate-100"
              />
            )}
            <button
              type="submit"
              className="flex-1 rounded-lg bg-amber-500 px-3 py-2 text-xs font-semibold text-slate-950 hover:bg-amber-400"
            >
              新增收入
            </button>
          </div>
        </form>

        <ul className="divide-y divide-slate-800">
          {monthlyIncomeQuery.data?.map((m) => (
            <li key={m.income_profile_id} className="space-y-2 py-3 text-sm">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <span className="font-medium text-slate-100">{m.profile_name}</span>
                  {m.is_overridden && (
                    <span className="ml-2 rounded bg-emerald-500/15 px-2 py-0.5 text-xs text-emerald-300">
                      已覆寫實領
                    </span>
                  )}
                  <p className="text-xs text-slate-400">
                    預設推算：<MoneyAmount value={m.expected_amount} currency={m.currency} />
                  </p>
                </div>
                <div className="flex items-center gap-3">
                  <MoneyAmount value={m.actual_amount} currency={m.currency} className="font-semibold text-emerald-300" />
                  <button
                    type="button"
                    onClick={() => setEditingIncome(m)}
                    className="rounded-md border border-slate-700 px-3 py-1 text-xs text-slate-200 hover:border-amber-400 hover:text-amber-300"
                  >
                    微調當月實領
                  </button>
                </div>
              </div>

              {editingIncome?.income_profile_id === m.income_profile_id && (
                <form onSubmit={handleSaveOverride} className="grid gap-2 rounded-lg border border-slate-700 bg-slate-950 p-3 sm:grid-cols-4">
                  <input
                    type="text"
                    value={adjLabel}
                    onChange={(e) => setAdjLabel(e.target.value)}
                    placeholder="項目（例：加班費、請假）"
                    className="rounded border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-slate-100"
                  />
                  <input
                    type="text"
                    value={adjAmount}
                    onChange={(e) => setAdjAmount(e.target.value)}
                    placeholder="加減金額（如 +4200 或 -2100）"
                    required
                    className="rounded border border-slate-700 bg-slate-900 px-2.5 py-1.5 font-mono text-xs text-slate-100"
                  />
                  <input
                    type="text"
                    value={adjNote}
                    onChange={(e) => setAdjNote(e.target.value)}
                    placeholder="備註"
                    className="rounded border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-slate-100"
                  />
                  <div className="flex gap-2">
                    <button
                      type="submit"
                      className="flex-1 rounded bg-emerald-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400"
                    >
                      套用
                    </button>
                    <button
                      type="button"
                      onClick={() => setEditingIncome(null)}
                      className="rounded border border-slate-700 px-2.5 py-1.5 text-xs text-slate-400"
                    >
                      取消
                    </button>
                  </div>
                </form>
              )}
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}

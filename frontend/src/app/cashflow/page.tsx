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

  // Recurring & Loan form
  const [recName, setRecName] = useState("");
  const [recAmount, setRecAmount] = useState("");
  const [recBillingDay, setRecBillingDay] = useState("5");
  const [isLoan, setIsLoan] = useState(false);
  const [totalInst, setTotalInst] = useState("60");
  const [paidInst, setPaidInst] = useState("0");
  const [principalRem, setPrincipalRem] = useState("");

  // Fixed Income Profile form
  const [profName, setProfName] = useState("");
  const [payType, setPayType] = useState<"MONTHLY" | "ANNUAL">("MONTHLY");
  const [baseAmount, setBaseAmount] = useState("");
  const [annualMonths, setAnnualMonths] = useState("12");

  // Optional Monthly Override state
  const [editingIncome, setEditingIncome] = useState<MonthlyIncomeItem | null>(null);
  const [adjLabel, setAdjLabel] = useState("加班費 / 獎金");
  const [adjAmount, setAdjAmount] = useState("");
  const [adjNote, setAdjNote] = useState("");

  const recurringQuery = useQuery({
    queryKey: ["recurring"],
    queryFn: cashflowApi.listRecurring,
  });
  const incomeProfilesQuery = useQuery({
    queryKey: ["incomes", "profiles"],
    queryFn: cashflowApi.listIncomeProfiles,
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
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "新增固定收入失敗"),
  });

  const deleteProfMut = useMutation({
    mutationFn: cashflowApi.deleteIncomeProfile,
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["incomes"] }),
  });

  const overrideMut = useMutation({
    mutationFn: (payload: {
      income_profile_id: string;
      adjustments: Array<{ label: string; amount: string }>;
      note: string;
    }) => cashflowApi.overrideMonthlyIncome(yearMonth, payload),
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
      setError(parsed.error.issues[0]?.message ?? "請檢查固定收入欄位");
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
          <h1 className="text-2xl font-semibold text-slate-50">固定開銷、貸款與收入管理</h1>
          <p className="text-sm text-slate-400">
            設定常態固定支出、分期貸款進度與固定薪資基準；若有加班費或獎金，可於下方針對單月彈性微調。
          </p>
        </div>
        <div className="flex items-center gap-2">
          <label htmlFor="cashflow-month" className="text-xs text-slate-400">
            檢視月份
          </label>
          <input
            id="cashflow-month"
            type="month"
            value={yearMonth}
            onChange={(e) => setYearMonth(e.target.value)}
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
          />
        </div>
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

      {/* 1. Fixed Expenses & Loans */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <div>
          <h2 className="text-base font-semibold text-slate-100">固定開銷與貸款追蹤</h2>
          <p className="text-xs text-slate-400">
            系統將於每月扣款日凌晨自動入帳（若填 31 號，小月會自動對齊該月最後一天）。
          </p>
        </div>

        <form onSubmit={handleCreateRecurring} className="space-y-4 rounded-lg border border-slate-800 bg-slate-950/60 p-4">
          <div className="grid gap-3 sm:grid-cols-4">
            <div className="space-y-1 sm:col-span-2">
              <label htmlFor="rec-name" className="block text-xs font-medium text-slate-300">
                項目名稱
              </label>
              <input
                id="rec-name"
                type="text"
                value={recName}
                onChange={(e) => setRecName(e.target.value)}
                placeholder="例：房租、車貸、Netflix"
                required
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
              />
            </div>
            <div className="space-y-1">
              <label htmlFor="rec-amount" className="block text-xs font-medium text-slate-300">
                每月扣款金額 (TWD)
              </label>
              <input
                id="rec-amount"
                type="text"
                value={recAmount}
                onChange={(e) => setRecAmount(e.target.value)}
                placeholder="例：15000"
                required
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
              />
            </div>
            <div className="space-y-1">
              <label htmlFor="rec-day" className="block text-xs font-medium text-slate-300">
                每月扣款日（1–31 號）
              </label>
              <input
                id="rec-day"
                type="number"
                min={1}
                max={31}
                value={recBillingDay}
                onChange={(e) => setRecBillingDay(e.target.value)}
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
              />
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
            <label className="inline-flex cursor-pointer items-center gap-2 text-xs text-slate-300">
              <input
                type="checkbox"
                checked={isLoan}
                onChange={(e) => setIsLoan(e.target.checked)}
                className="h-4 w-4 rounded border-slate-600 accent-amber-500"
              />
              此項為分期貸款（額外追蹤還款期數與剩餘本金）
            </label>
            <button
              type="submit"
              className="rounded-lg bg-amber-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-amber-400"
            >
              新增固定開銷
            </button>
          </div>

          {isLoan && (
            <div className="rounded-lg border border-amber-500/25 bg-amber-500/5 p-3.5 space-y-2.5">
              <p className="text-xs font-medium text-amber-300">分期貸款進度設定（清償最後一期後將自動停用扣款）</p>
              <div className="grid gap-3 sm:grid-cols-3">
                <div className="space-y-1">
                  <label htmlFor="loan-total" className="block text-xs text-slate-300">
                    總期數（期）
                  </label>
                  <input
                    id="loan-total"
                    type="number"
                    min={1}
                    value={totalInst}
                    onChange={(e) => setTotalInst(e.target.value)}
                    placeholder="例：60（5 年期）"
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-slate-100"
                  />
                </div>
                <div className="space-y-1">
                  <label htmlFor="loan-paid" className="block text-xs text-slate-300">
                    目前已繳期數（期）
                  </label>
                  <input
                    id="loan-paid"
                    type="number"
                    min={0}
                    value={paidInst}
                    onChange={(e) => setPaidInst(e.target.value)}
                    placeholder="全新開始請填 0"
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-slate-100"
                  />
                </div>
                <div className="space-y-1">
                  <label htmlFor="loan-principal" className="block text-xs text-slate-300">
                    目前剩餘本金（選填，計入負債）
                  </label>
                  <input
                    id="loan-principal"
                    type="text"
                    value={principalRem}
                    onChange={(e) => setPrincipalRem(e.target.value)}
                    placeholder="例：500000"
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-slate-100"
                  />
                </div>
              </div>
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

      {/* 2. Fixed Income Profiles (Automation Baseline) */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <div>
          <h2 className="text-base font-semibold text-slate-100">固定收入設定（自動化基準）</h2>
          <p className="text-xs text-slate-400">
            設定您的常態薪資，系統於每月 1 號自動依此基準入帳。若您收入固定，設定一次即可，無須每月操作。
          </p>
        </div>

        <form onSubmit={handleCreateProfile} className="space-y-3 rounded-lg border border-slate-800 bg-slate-950/60 p-4">
          <div className="grid gap-3 sm:grid-cols-4">
            <div className="space-y-1 sm:col-span-2">
              <label htmlFor="prof-name" className="block text-xs font-medium text-slate-300">
                收入名稱
              </label>
              <input
                id="prof-name"
                type="text"
                value={profName}
                onChange={(e) => setProfName(e.target.value)}
                placeholder="例：本業月薪、顧問年約"
                required
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
              />
            </div>
            <div className="space-y-1">
              <label htmlFor="prof-paytype" className="block text-xs font-medium text-slate-300">
                計薪方式
              </label>
              <select
                id="prof-paytype"
                value={payType}
                onChange={(e) => setPayType(e.target.value as "MONTHLY" | "ANNUAL")}
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
              >
                <option value="MONTHLY">月薪制</option>
                <option value="ANNUAL">年薪制</option>
              </select>
            </div>
            <div className="space-y-1">
              <label htmlFor="prof-amount" className="block text-xs font-medium text-slate-300">
                {payType === "ANNUAL" ? "年薪總額 (TWD)" : "每月固定薪資 (TWD)"}
              </label>
              <input
                id="prof-amount"
                type="text"
                value={baseAmount}
                onChange={(e) => setBaseAmount(e.target.value)}
                placeholder={payType === "ANNUAL" ? "例：1200000" : "例：65000"}
                required
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
              />
            </div>
          </div>

          <div className="flex flex-wrap items-end justify-between gap-3">
            {payType === "ANNUAL" ? (
              <div className="flex flex-wrap items-center gap-3">
                <div className="space-y-1">
                  <label htmlFor="prof-months" className="block text-xs font-medium text-slate-300">
                    年薪換算月數（個月）
                  </label>
                  <input
                    id="prof-months"
                    type="text"
                    value={annualMonths}
                    onChange={(e) => setAnnualMonths(e.target.value)}
                    placeholder="12"
                    className="w-28 rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-center font-mono text-sm text-slate-100"
                  />
                </div>
                <p className="max-w-md text-[11px] text-slate-400">
                  例：保 12 個月填 12、含年終保 14 個月填 14；系統將以「年薪 ÷ 換算月數」推算您每月的固定收入基準。
                </p>
              </div>
            ) : (
              <p className="text-[11px] text-slate-500">月薪制將直接以每月固定金額自動建立紀錄。</p>
            )}
            <button
              type="submit"
              className="rounded-lg bg-amber-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-amber-400"
            >
              新增固定收入
            </button>
          </div>
        </form>

        {incomeProfilesQuery.data && incomeProfilesQuery.data.length > 0 && (
          <ul className="divide-y divide-slate-800">
            {incomeProfilesQuery.data.map((p) => (
              <li key={p.id} className="flex flex-wrap items-center justify-between gap-2 py-2.5 text-sm">
                <div>
                  <span className="font-medium text-slate-100">{p.name}</span>
                  <span className="ml-2 rounded bg-slate-800 px-2 py-0.5 text-[11px] text-slate-300">
                    {p.pay_type === "ANNUAL" ? `年薪制（÷ ${Number(p.annual_months)} 個月）` : "月薪制"}
                  </span>
                </div>
                <div className="flex items-center gap-3">
                  <span className="text-xs text-slate-400">
                    每月推算 <MoneyAmount value={p.expected_monthly} currency={p.currency} className="text-emerald-300" />
                  </span>
                  <button
                    type="button"
                    onClick={() => deleteProfMut.mutate(p.id)}
                    aria-label={`刪除固定收入 ${p.name}`}
                    className="text-slate-500 hover:text-rose-400"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>

      {/* 3. Optional Monthly Flexible Adjustments (Separate Section) */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <div>
          <h2 className="text-base font-semibold text-slate-100">
            {yearMonth} 彈性實領微調（選填）
          </h2>
          <p className="text-xs text-slate-400">
            預設直接沿用上方固定收入；僅當本月有額外加班費、績效獎金或請假扣款時，才需要針對單月新增加減項。
          </p>
        </div>

        {monthlyIncomeQuery.data && monthlyIncomeQuery.data.length > 0 ? (
          <ul className="divide-y divide-slate-800">
            {monthlyIncomeQuery.data.map((m) => (
              <li key={m.income_profile_id} className="space-y-2 py-3 text-sm">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <span className="font-medium text-slate-100">{m.profile_name}</span>
                    {m.is_overridden ? (
                      <span className="ml-2 rounded bg-emerald-500/15 px-2 py-0.5 text-xs text-emerald-300">
                        本月已微調
                      </span>
                    ) : (
                      <span className="ml-2 rounded bg-slate-800 px-2 py-0.5 text-xs text-slate-400">
                        沿用固定薪資
                      </span>
                    )}
                    <p className="text-xs text-slate-400">
                      固定基準：<MoneyAmount value={m.expected_amount} currency={m.currency} />
                    </p>
                  </div>
                  <div className="flex items-center gap-3">
                    <MoneyAmount value={m.actual_amount} currency={m.currency} className="font-semibold text-emerald-300" />
                    <button
                      type="button"
                      onClick={() => setEditingIncome(m)}
                      className="rounded-md border border-slate-700 px-3 py-1 text-xs text-slate-200 hover:border-amber-400 hover:text-amber-300"
                    >
                      新增本月加減項
                    </button>
                  </div>
                </div>

                {editingIncome?.income_profile_id === m.income_profile_id && (
                  <form onSubmit={handleSaveOverride} className="grid gap-3 rounded-lg border border-slate-700 bg-slate-950 p-3.5 sm:grid-cols-4">
                    <div className="space-y-1">
                      <label className="block text-[11px] text-slate-400">調整項目</label>
                      <input
                        type="text"
                        value={adjLabel}
                        onChange={(e) => setAdjLabel(e.target.value)}
                        placeholder="例：加班費、請假"
                        className="w-full rounded border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-slate-100"
                      />
                    </div>
                    <div className="space-y-1">
                      <label className="block text-[11px] text-slate-400">加減金額（+加項 / -扣款）</label>
                      <input
                        type="text"
                        value={adjAmount}
                        onChange={(e) => setAdjAmount(e.target.value)}
                        placeholder="例：+4200 或 -2100"
                        required
                        className="w-full rounded border border-slate-700 bg-slate-900 px-2.5 py-1.5 font-mono text-xs text-slate-100"
                      />
                    </div>
                    <div className="space-y-1">
                      <label className="block text-[11px] text-slate-400">備註（選填）</label>
                      <input
                        type="text"
                        value={adjNote}
                        onChange={(e) => setAdjNote(e.target.value)}
                        placeholder="說明"
                        className="w-full rounded border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-slate-100"
                      />
                    </div>
                    <div className="flex items-end gap-2">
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
        ) : (
          <p className="text-xs text-slate-400">請先於上方「固定收入設定」新增至少一筆收入基準。</p>
        )}
      </div>
    </section>
  );
}

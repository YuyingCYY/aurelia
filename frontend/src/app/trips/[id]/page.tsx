"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeft,
  ArrowRight,
  Calendar,
  Check,
  CheckCircle2,
  Copy,
  Download,
  MapPin,
  Plus,
  Receipt,
  RotateCcw,
  Trash2,
  UserPlus,
  Users,
  X,
} from "lucide-react";
import { MoneyAmount } from "@/components/ui/money-amount";
import { Select } from "@/components/ui/select";
import { ApiClientError } from "@/lib/api-client";
import { ledgerMetaApi } from "@/lib/ledger-meta";
import { formatLineSettlementSummary, tripsApi, type TripSplitMode } from "@/lib/trips";
import { cn } from "@/lib/utils";

const CURRENCY_OPTIONS = [
  { value: "TWD", label: "TWD" },
  { value: "JPY", label: "JPY" },
  { value: "USD", label: "USD" },
  { value: "EUR", label: "EUR" },
  { value: "KRW", label: "KRW" },
  { value: "HKD", label: "HKD" },
];

function todayISO(): string {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
}

export default function TripDetailPage() {
  const params = useParams<{ id: string }>();
  const tripId = params.id;
  const qc = useQueryClient();

  const [newFriend, setNewFriend] = useState("");
  const [expTitle, setExpTitle] = useState("");
  const [expAmount, setExpAmount] = useState("");
  const [expCurrency, setExpCurrency] = useState("TWD");
  const [expRate, setExpRate] = useState("");
  const [payerId, setPayerId] = useState("");
  const [splitMode, setSplitMode] = useState<TripSplitMode>("EQUAL");
  const [selectedShareIds, setSelectedShareIds] = useState<string[]>([]);
  const [exactAmounts, setExactAmounts] = useState<Record<string, string>>({});
  const [txDate, setTxDate] = useState(todayISO);
  const [note, setNote] = useState("");
  const [syncAccountId, setSyncAccountId] = useState("");
  const [syncCategoryId, setSyncCategoryId] = useState("");
  const [syncSuccess, setSyncSuccess] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  const detailQuery = useQuery({
    queryKey: ["trips", tripId],
    queryFn: () => tripsApi.get(tripId),
    enabled: Boolean(tripId),
  });
  const accountsQuery = useQuery({
    queryKey: ["accounts"],
    queryFn: () => ledgerMetaApi.listAccounts(false),
  });
  const categoriesQuery = useQuery({
    queryKey: ["categories", "EXPENSE"],
    queryFn: () => ledgerMetaApi.listCategories("EXPENSE"),
  });

  const detail = detailQuery.data;

  // Initialize defaults when trip loads or participants change
  useEffect(() => {
    if (!detail) return;
    setExpCurrency(detail.trip.base_currency);
    const ids = detail.participants.map((p) => p.id);
    setSelectedShareIds((prev) => (prev.length === 0 ? ids : prev.filter((id) => ids.includes(id))));
    setPayerId((prev) => {
      if (prev && ids.includes(prev)) return prev;
      const me = detail.participants.find((p) => p.is_me);
      return me?.id ?? ids[0] ?? "";
    });
  }, [detail]);

  const invalidateTrip = () => {
    void qc.invalidateQueries({ queryKey: ["trips", tripId] });
    void qc.invalidateQueries({ queryKey: ["trips"] });
  };

  const addParticipantMut = useMutation({
    mutationFn: (name: string) => tripsApi.addParticipant(tripId, { name }),
    onSuccess: (created) => {
      setNewFriend("");
      setError(null);
      setSelectedShareIds((prev) => [...prev, created.id]);
      invalidateTrip();
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "新增旅伴失敗"),
  });

  const removeParticipantMut = useMutation({
    mutationFn: (pid: string) => tripsApi.removeParticipant(tripId, pid),
    onSuccess: () => {
      setError(null);
      invalidateTrip();
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "無法移除旅伴"),
  });

  const addExpenseMut = useMutation({
    mutationFn: (payload: Parameters<typeof tripsApi.addExpense>[1]) => tripsApi.addExpense(tripId, payload),
    onSuccess: () => {
      setExpTitle("");
      setExpAmount("");
      setExpRate("");
      setNote("");
      setExactAmounts({});
      setError(null);
      invalidateTrip();
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "新增花費失敗"),
  });

  const deleteExpenseMut = useMutation({
    mutationFn: (eid: string) => tripsApi.deleteExpense(tripId, eid),
    onSuccess: () => {
      setError(null);
      invalidateTrip();
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "刪除花費失敗"),
  });

  const settleMut = useMutation({
    mutationFn: () => tripsApi.settle(tripId),
    onSuccess: () => {
      setError(null);
      invalidateTrip();
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "結算失敗"),
  });

  const reopenMut = useMutation({
    mutationFn: () => tripsApi.reopen(tripId),
    onSuccess: () => {
      setError(null);
      invalidateTrip();
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "重新開啟失敗"),
  });

  const togglePaidMut = useMutation({
    mutationFn: ({ sid, isPaid }: { sid: string; isPaid: boolean }) =>
      tripsApi.toggleSettlementPaid(tripId, sid, isPaid),
    onSuccess: () => invalidateTrip(),
  });

  const syncLedgerMut = useMutation({
    mutationFn: () =>
      tripsApi.syncToLedger(tripId, {
        account_id: syncAccountId || undefined,
        category_id: syncCategoryId || undefined,
      }),
    onSuccess: () => {
      setError(null);
      setSyncSuccess(true);
      invalidateTrip();
      void qc.invalidateQueries({ queryKey: ["transactions"] });
      void qc.invalidateQueries({ queryKey: ["accounts"] });
      void qc.invalidateQueries({ queryKey: ["dashboard"] });
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "同步至個人帳本失敗"),
  });

  const handleExportCSV = async () => {
    if (!detail) return;
    setError(null);
    try {
      await tripsApi.downloadCSV(tripId, `aurelia-trip-${detail.trip.id.slice(0, 8)}.csv`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "匯出旅遊 CSV 失敗");
    }
  };

  const handleAddParticipant = (e: FormEvent) => {
    e.preventDefault();
    const trimmed = newFriend.trim();
    if (!trimmed) return;
    addParticipantMut.mutate(trimmed);
  };

  const handleAddExpense = (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!expTitle.trim() || !expAmount.trim() || !payerId) {
      setError("請填寫消費項目、金額與付款人。");
      return;
    }

    if (splitMode === "EQUAL") {
      if (selectedShareIds.length === 0) {
        setError("請至少選擇一位參與分攤的旅伴。");
        return;
      }
      addExpenseMut.mutate({
        title: expTitle.trim(),
        amount: expAmount.trim(),
        currency: expCurrency,
        exchange_rate: expCurrency !== detail?.trip.base_currency && expRate.trim() ? expRate.trim() : undefined,
        payer_id: payerId,
        split_mode: "EQUAL",
        participant_ids: selectedShareIds,
        tx_date: txDate,
        note: note.trim() || undefined,
      });
    } else {
      const exactList = (detail?.participants ?? [])
        .map((p) => ({
          participant_id: p.id,
          amount: (exactAmounts[p.id] ?? "0").trim() || "0",
        }))
        .filter((item) => Number(item.amount) > 0);
      if (exactList.length === 0) {
        setError("請輸入各旅伴的自訂分攤金額。");
        return;
      }
      addExpenseMut.mutate({
        title: expTitle.trim(),
        amount: expAmount.trim(),
        currency: expCurrency,
        exchange_rate: expCurrency !== detail?.trip.base_currency && expRate.trim() ? expRate.trim() : undefined,
        payer_id: payerId,
        split_mode: "EXACT",
        exact_shares: exactList,
        tx_date: txDate,
        note: note.trim() || undefined,
      });
    }
  };

  const handleCopyLineSummary = async () => {
    if (!detail) return;
    const text = formatLineSettlementSummary(detail);
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      setError("無法存取剪貼簿，請手動複製。");
    }
  };

  if (detailQuery.isLoading) {
    return <p className="p-8 text-center text-sm text-slate-400">正在載入旅程分帳資料...</p>;
  }

  if (!detail) {
    return (
      <section className="mx-auto max-w-4xl space-y-4">
        <Link href="/trips" className="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-amber-300">
          <ArrowLeft className="h-3.5 w-3.5" />
          返回旅遊列表
        </Link>
        <p className="rounded-xl border border-slate-800 bg-[#111827] p-8 text-center text-sm text-rose-300">
          找不到此旅程紀錄。
        </p>
      </section>
    );
  }

  const { trip, participants, expenses, preview, settlements } = detail;
  const isSettled = trip.status === "SETTLED";
  const myNetNum = Number(preview.my_net_balance);

  return (
    <section className="mx-auto max-w-6xl space-y-6">
      {/* Header */}
      <header className="space-y-3">
        <Link href="/trips" className="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-amber-300">
          <ArrowLeft className="h-3.5 w-3.5" />
          返回旅遊與分帳列表
        </Link>

        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="text-2xl font-semibold text-slate-50">{trip.title}</h1>
              {isSettled ? (
                <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-xs font-medium text-emerald-300">
                  <CheckCircle2 className="h-3.5 w-3.5" />
                  已結算歸檔
                </span>
              ) : (
                <span className="rounded-full bg-amber-500/15 px-2.5 py-0.5 text-xs font-medium text-amber-300">
                  進行中（可編輯）
                </span>
              )}
            </div>
            <div className="flex flex-wrap items-center gap-3 text-xs text-slate-400">
              {trip.destination && (
                <span className="inline-flex items-center gap-1">
                  <MapPin className="h-3.5 w-3.5 text-amber-400" />
                  {trip.destination}
                </span>
              )}
              {(trip.start_date || trip.end_date) && (
                <span className="inline-flex items-center gap-1">
                  <Calendar className="h-3.5 w-3.5" />
                  {trip.start_date ?? "?"} ~ {trip.end_date ?? "?"}
                </span>
              )}
              <span className="inline-flex items-center gap-1">
                <Users className="h-3.5 w-3.5" />
                {participants.length} 位旅伴 · 主幣別 {trip.base_currency}
              </span>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => void handleExportCSV()}
              className="inline-flex items-center gap-1.5 rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-3 py-2 text-xs font-medium text-emerald-300 hover:bg-emerald-500/20"
            >
              <Download className="h-3.5 w-3.5" />
              匯出 CSV
            </button>
            <button
              type="button"
              onClick={() => void handleCopyLineSummary()}
              className="inline-flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 hover:border-amber-400 hover:text-amber-300"
            >
              {copied ? <Check className="h-3.5 w-3.5 text-emerald-400" /> : <Copy className="h-3.5 w-3.5" />}
              {copied ? "已複製 LINE 結算明細" : "複製 LINE 結算明細"}
            </button>
            {isSettled ? (
              <button
                type="button"
                disabled={reopenMut.isPending}
                onClick={() => reopenMut.mutate()}
                className="inline-flex items-center gap-1.5 rounded-xl border border-amber-500/40 bg-amber-500/10 px-3.5 py-2 text-xs font-semibold text-amber-300 hover:bg-amber-500/20 disabled:opacity-50"
              >
                <RotateCcw className="h-3.5 w-3.5" />
                重新開啟編輯
              </button>
            ) : (
              <button
                type="button"
                disabled={settleMut.isPending}
                onClick={() => settleMut.mutate()}
                className="inline-flex items-center gap-1.5 rounded-xl bg-amber-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
              >
                <CheckCircle2 className="h-4 w-4" />
                {settleMut.isPending ? "結算中..." : "最終結算"}
              </button>
            )}
          </div>
        </div>
      </header>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-300">
          {error}
        </div>
      )}

      {/* 4 Summary KPI Cards */}
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">旅程總花費（{preview.expense_count} 筆）</p>
          <p className="mt-1 text-xl font-semibold text-slate-50">
            <MoneyAmount value={preview.total_expense} currency={trip.base_currency} />
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">我的真實花費（應分攤總額）</p>
          <p className="mt-1 text-xl font-semibold text-amber-300">
            <MoneyAmount value={preview.my_share} currency={trip.base_currency} />
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">我已代墊總額</p>
          <p className="mt-1 text-xl font-semibold text-sky-300">
            <MoneyAmount value={preview.my_paid} currency={trip.base_currency} />
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">我的結算淨額（{myNetNum >= 0 ? "應收" : "應付"}）</p>
          <p className={cn("mt-1 text-xl font-semibold", myNetNum >= 0 ? "text-emerald-400" : "text-rose-400")}>
            <MoneyAmount value={preview.my_net_balance} currency={trip.base_currency} />
          </p>
        </div>
      </div>

      {/* Participants Strip */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-sm font-semibold text-slate-100">旅伴名單（共 {participants.length} 人）</h2>
          {!isSettled && (
            <form onSubmit={handleAddParticipant} className="flex items-center gap-2">
              <input
                type="text"
                value={newFriend}
                onChange={(e) => setNewFriend(e.target.value)}
                placeholder="新增旅伴姓名..."
                className="rounded-xl border border-slate-700 bg-slate-950 px-3 py-1.5 text-xs text-slate-100"
              />
              <button
                type="submit"
                disabled={addParticipantMut.isPending}
                className="inline-flex items-center gap-1 rounded-xl border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs font-medium text-slate-200 hover:border-amber-400 hover:text-amber-300"
              >
                <UserPlus className="h-3.5 w-3.5" />
                加入
              </button>
            </form>
          )}
        </div>
        <div className="flex flex-wrap gap-2">
          {participants.map((p) => (
            <span
              key={p.id}
              className="inline-flex items-center gap-1.5 rounded-full border border-slate-700 bg-slate-900 px-3 py-1 text-xs text-slate-200"
            >
              {p.name}
              {p.is_me && <span className="rounded bg-amber-500/20 px-1.5 py-0.5 text-[10px] text-amber-300">本人</span>}
              {!isSettled && !p.is_me && (
                <button
                  type="button"
                  onClick={() => removeParticipantMut.mutate(p.id)}
                  aria-label={`移除旅伴 ${p.name}`}
                  className="text-slate-500 hover:text-rose-400"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
            </span>
          ))}
        </div>
      </div>

      {/* Main 2-Column Workbench */}
      <div className="grid gap-6 lg:grid-cols-5">
        {/* Left: Add Expense + Expense List */}
        <div className="space-y-6 lg:col-span-3">
          {!isSettled && (
            <form onSubmit={handleAddExpense} className="space-y-4 rounded-xl border border-slate-800 bg-[#111827] p-5">
              <h2 className="text-base font-semibold text-slate-100">新增共同花費</h2>
              <div className="grid gap-3 sm:grid-cols-2">
                <div className="space-y-1">
                  <label htmlFor="exp-title" className="block text-xs font-medium text-slate-300">
                    花費項目 *
                  </label>
                  <input
                    id="exp-title"
                    type="text"
                    value={expTitle}
                    onChange={(e) => setExpTitle(e.target.value)}
                    placeholder="例：新宿飯店、一蘭拉麵、租車油錢"
                    required
                    className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
                  />
                </div>
                <div className="grid grid-cols-3 gap-2">
                  <div className="col-span-2 space-y-1">
                    <label htmlFor="exp-amount" className="block text-xs font-medium text-slate-300">
                      金額 *
                    </label>
                    <input
                      id="exp-amount"
                      type="text"
                      value={expAmount}
                      onChange={(e) => setExpAmount(e.target.value)}
                      placeholder="例：4800"
                      required
                      className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
                    />
                  </div>
                  <div className="space-y-1">
                    <label className="block text-xs font-medium text-slate-300">幣別</label>
                    <Select
                      value={expCurrency}
                      onChange={setExpCurrency}
                      ariaLabel="消費幣別"
                      options={CURRENCY_OPTIONS}
                    />
                  </div>
                </div>
              </div>

              {expCurrency !== trip.base_currency && (
                <div className="space-y-1">
                  <label htmlFor="exp-rate" className="block text-xs font-medium text-amber-300">
                    自訂匯率（1 {expCurrency} = ? {trip.base_currency}，留空將自動套用系統最新匯率）
                  </label>
                  <input
                    id="exp-rate"
                    type="text"
                    value={expRate}
                    onChange={(e) => setExpRate(e.target.value)}
                    placeholder="選填，例如日圓換台幣 0.215"
                    className="w-full rounded-xl border border-amber-500/40 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
                  />
                </div>
              )}

              <div className="grid gap-3 sm:grid-cols-2">
                <div className="space-y-1">
                  <label className="block text-xs font-medium text-slate-300">誰先付款（代墊人）*</label>
                  <Select
                    value={payerId}
                    onChange={setPayerId}
                    ariaLabel="誰先付款"
                    options={participants.map((p) => ({
                      value: p.id,
                      label: p.is_me ? `${p.name}（本人）` : p.name,
                    }))}
                  />
                </div>
                <div className="space-y-1">
                  <label htmlFor="exp-date" className="block text-xs font-medium text-slate-300">
                    消費日期
                  </label>
                  <input
                    id="exp-date"
                    type="date"
                    value={txDate}
                    onChange={(e) => setTxDate(e.target.value)}
                    className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
                  />
                </div>
              </div>

              {/* Split Mode Switch */}
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <span className="text-xs font-medium text-slate-300">分攤方式</span>
                  <div className="inline-flex rounded-lg bg-slate-950 p-0.5 text-xs">
                    {(["EQUAL", "EXACT"] as const).map((m) => (
                      <button
                        key={m}
                        type="button"
                        onClick={() => setSplitMode(m)}
                        className={cn(
                          "rounded-md px-3 py-1 font-medium transition-colors",
                          splitMode === m ? "bg-amber-500 text-slate-950" : "text-slate-400 hover:text-slate-100",
                        )}
                      >
                        {m === "EQUAL" ? "平均分攤" : "自訂金額"}
                      </button>
                    ))}
                  </div>
                </div>

                {splitMode === "EQUAL" ? (
                  <div className="flex flex-wrap gap-2 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
                    {participants.map((p) => {
                      const active = selectedShareIds.includes(p.id);
                      return (
                        <button
                          key={p.id}
                          type="button"
                          onClick={() =>
                            setSelectedShareIds((prev) =>
                              prev.includes(p.id) ? prev.filter((id) => id !== p.id) : [...prev, p.id],
                            )
                          }
                          className={cn(
                            "rounded-full px-3 py-1 text-xs font-medium transition-colors",
                            active
                              ? "border border-amber-400/60 bg-amber-500/20 text-amber-200"
                              : "border border-slate-700 bg-slate-900 text-slate-400 hover:text-slate-200",
                          )}
                        >
                          {active ? "✓ " : ""}
                          {p.name}
                        </button>
                      );
                    })}
                  </div>
                ) : (
                  <div className="grid gap-2 rounded-xl border border-slate-800 bg-slate-950/60 p-3 sm:grid-cols-2">
                    {participants.map((p) => (
                      <div key={p.id} className="flex items-center justify-between gap-2">
                        <span className="text-xs text-slate-300">{p.name}</span>
                        <input
                          type="text"
                          value={exactAmounts[p.id] ?? ""}
                          onChange={(e) => setExactAmounts((prev) => ({ ...prev, [p.id]: e.target.value }))}
                          placeholder={`0 (${trip.base_currency})`}
                          className="w-28 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1 text-right font-mono text-xs text-slate-100"
                        />
                      </div>
                    ))}
                  </div>
                )}
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <input
                  type="text"
                  value={note}
                  onChange={(e) => setNote(e.target.value)}
                  placeholder="備註（選填）"
                  className="flex-1 rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
                />
                <button
                  type="submit"
                  disabled={addExpenseMut.isPending}
                  className="inline-flex items-center gap-1.5 rounded-xl bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
                >
                  <Plus className="h-4 w-4" />
                  {addExpenseMut.isPending ? "儲存中..." : "新增花費"}
                </button>
              </div>
            </form>
          )}

          {/* Expense History List */}
          <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-3">
            <h2 className="text-base font-semibold text-slate-100">消費明細 ({expenses.length})</h2>
            {expenses.length > 0 ? (
              <ul className="divide-y divide-slate-800">
                {expenses.map((exp) => (
                  <li key={exp.id} className="flex flex-wrap items-start justify-between gap-3 py-3 text-sm">
                    <div className="space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-mono text-xs text-slate-400">{exp.tx_date}</span>
                        <span className="font-semibold text-slate-100">{exp.title}</span>
                        <span className="rounded bg-sky-500/15 px-2 py-0.5 text-[11px] text-sky-300">
                          {exp.payer_name} 先付
                        </span>
                        <span className="rounded bg-slate-800 px-2 py-0.5 text-[11px] text-slate-400">
                          {exp.split_mode === "EQUAL" ? `均分 ${exp.shares.length} 人` : "自訂分攤"}
                        </span>
                      </div>
                      <div className="flex flex-wrap gap-1.5 text-[11px] text-slate-400">
                        {exp.shares.map((sh) => (
                          <span key={sh.participant_id} className="rounded bg-slate-900 px-2 py-0.5">
                            {sh.participant_name}: <MoneyAmount value={sh.share_amount} currency={trip.base_currency} />
                          </span>
                        ))}
                      </div>
                      {exp.note && <p className="text-xs text-slate-400">備註：{exp.note}</p>}
                    </div>

                    <div className="flex items-center gap-3">
                      <div className="text-right">
                        <p className="font-semibold text-slate-100">
                          <MoneyAmount value={exp.base_amount} currency={trip.base_currency} />
                        </p>
                        {exp.currency !== trip.base_currency && (
                          <p className="text-[11px] text-slate-400">
                            原幣 <MoneyAmount value={exp.amount} currency={exp.currency} />
                          </p>
                        )}
                      </div>
                      {!isSettled && (
                        <button
                          type="button"
                          onClick={() => deleteExpenseMut.mutate(exp.id)}
                          aria-label={`刪除花費 ${exp.title}`}
                          className="text-slate-500 hover:text-rose-400"
                        >
                          <Trash2 className="h-4 w-4" />
                        </button>
                      )}
                    </div>
                  </li>
                ))}
              </ul>
            ) : (
              <p className="py-6 text-center text-sm text-slate-400">尚未新增任何共同花費。</p>
            )}
          </div>
        </div>

        {/* Right: Greedy Settlement Preview / Finalized Transfers + Balances */}
        <div className="space-y-6 lg:col-span-2">
          <div className="rounded-xl border border-amber-500/30 bg-[#111827] p-5 space-y-4">
            <div className="flex items-center justify-between gap-2">
              <div>
                <h2 className="text-base font-semibold text-amber-300">
                  {isSettled ? "最終結算轉帳清單" : "即時預覽結算結果"}
                </h2>
                <p className="text-xs text-slate-400">
                  貪婪演算法自動精簡為最少轉帳次數（最多 {Math.max(0, participants.length - 1)} 筆）。
                </p>
              </div>
            </div>

            {isSettled ? (
              settlements.length > 0 ? (
                <ul className="space-y-2.5">
                  {settlements.map((s) => (
                    <li
                      key={s.id}
                      className={cn(
                        "flex items-center justify-between gap-2 rounded-xl border p-3 text-sm transition-colors",
                        s.is_paid
                          ? "border-emerald-500/30 bg-emerald-500/10"
                          : "border-slate-700 bg-slate-950/70",
                      )}
                    >
                      <div className="space-y-0.5">
                        <div className="flex items-center gap-1.5 font-medium text-slate-100">
                          <span>{s.from_participant_name}</span>
                          <ArrowRight className="h-3.5 w-3.5 text-amber-400" />
                          <span>{s.to_participant_name}</span>
                        </div>
                        <p className="text-xs font-semibold text-amber-300">
                          <MoneyAmount value={s.amount} currency={s.currency} />
                        </p>
                      </div>
                      <button
                        type="button"
                        onClick={() => togglePaidMut.mutate({ sid: s.id, isPaid: !s.is_paid })}
                        className={cn(
                          "inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 text-xs font-medium transition-colors",
                          s.is_paid
                            ? "bg-emerald-500/20 text-emerald-300 hover:bg-emerald-500/30"
                            : "border border-slate-700 bg-slate-900 text-slate-300 hover:border-emerald-400 hover:text-emerald-300",
                        )}
                      >
                        <Check className="h-3.5 w-3.5" />
                        {s.is_paid ? "已轉帳" : "標記已付"}
                      </button>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="rounded-lg bg-slate-950/60 p-4 text-center text-xs text-emerald-300">
                  全員收支已平衡，無需額外轉帳！
                </p>
              )
            ) : (
              <>
                {preview.transfers.length > 0 ? (
                  <ul className="space-y-2">
                    {preview.transfers.map((tr, idx) => (
                      <li
                        key={`${tr.from_participant_id}-${tr.to_participant_id}-${idx}`}
                        className="flex items-center justify-between gap-2 rounded-xl border border-slate-800 bg-slate-950/70 px-3.5 py-2.5 text-sm"
                      >
                        <span className="flex items-center gap-1.5 font-medium text-slate-200">
                          <span>{tr.from_participant_name}</span>
                          <ArrowRight className="h-3.5 w-3.5 text-amber-400" />
                          <span>{tr.to_participant_name}</span>
                        </span>
                        <span className="font-semibold text-amber-300">
                          <MoneyAmount value={tr.amount} currency={tr.currency} />
                        </span>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className="rounded-lg bg-slate-950/60 p-4 text-center text-xs text-slate-400">
                    {expenses.length === 0 ? "新增消費後將在此即時預覽結算結果。" : "大家目前收支剛好平衡，無需轉帳。"}
                  </p>
                )}

                <button
                  type="button"
                  disabled={settleMut.isPending}
                  onClick={() => settleMut.mutate()}
                  className="w-full rounded-xl bg-amber-500 px-4 py-2.5 text-sm font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
                >
                  {settleMut.isPending ? "計算並歸檔中..." : "執行最終結算並保存紀錄"}
                </button>
              </>
            )}
          </div>

          {/* Sync My Share to Personal Ledger (when settled) */}
          {isSettled && (
            <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-3">
              <div className="flex items-center gap-2">
                <Receipt className="h-4 w-4 text-amber-400" />
                <h2 className="text-base font-semibold text-slate-100">同步我的花費至個人帳本</h2>
              </div>
              {trip.ledger_transaction_id ? (
                <div className="space-y-2 rounded-xl border border-emerald-500/30 bg-emerald-500/10 p-3.5 text-xs text-emerald-300">
                  <p className="font-medium">
                    ✓ 已將您的真實分攤花費（<MoneyAmount value={preview.my_share} currency={trip.base_currency} />）入帳至個人花費。
                  </p>
                  <Link href="/expenses" className="inline-block font-semibold text-amber-300 underline hover:text-amber-200">
                    前往每日花費檢視紀錄 →
                  </Link>
                </div>
              ) : Number(preview.my_share) > 0 ? (
                <div className="space-y-3">
                  <p className="text-xs text-slate-400">
                    僅將您本人的實際應分攤金額（<MoneyAmount value={preview.my_share} currency={trip.base_currency} className="text-amber-300" />）計入個人花費，不會把幫朋友代墊的金額算進您的個人開銷。
                  </p>
                  {syncSuccess && (
                    <p className="text-xs text-emerald-400">已成功同步至個人花費！</p>
                  )}
                  <div className="grid gap-2 sm:grid-cols-2">
                    <Select
                      value={syncAccountId}
                      onChange={setSyncAccountId}
                      ariaLabel="入帳帳戶"
                      options={[
                        { value: "", label: "不指定帳戶" },
                        ...(accountsQuery.data?.map((a) => ({ value: a.id, label: `${a.name} (${a.currency})` })) ?? []),
                      ]}
                    />
                    <Select
                      value={syncCategoryId}
                      onChange={setSyncCategoryId}
                      ariaLabel="支出類別"
                      options={[
                        { value: "", label: "不指定類別" },
                        ...(categoriesQuery.data?.map((c) => ({ value: c.id, label: c.name })) ?? []),
                      ]}
                    />
                  </div>
                  <button
                    type="button"
                    disabled={syncLedgerMut.isPending}
                    onClick={() => syncLedgerMut.mutate()}
                    className="w-full rounded-xl border border-amber-500/40 bg-amber-500/15 px-4 py-2 text-xs font-semibold text-amber-300 hover:bg-amber-500/25 disabled:opacity-50"
                  >
                    {syncLedgerMut.isPending ? "入帳中..." : "一鍵入帳我的真實花費至個人帳本"}
                  </button>
                </div>
              ) : (
                <p className="text-xs text-slate-400">您在本趟旅程的應分攤金額為 0，無需入帳。</p>
              )}
            </div>
          )}

          {/* Per-Participant Balance Breakdown */}
          <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-3">
            <h2 className="text-base font-semibold text-slate-100">各人已墊／應分攤總表</h2>
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-slate-800 text-slate-400">
                  <tr>
                    <th className="py-2 pr-2">旅伴</th>
                    <th className="py-2 px-2 text-right">已代墊</th>
                    <th className="py-2 px-2 text-right">應分攤</th>
                    <th className="py-2 pl-2 text-right">淨額</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800/70">
                  {preview.balances.map((b) => {
                    const netNum = Number(b.net_balance);
                    return (
                      <tr key={b.participant_id}>
                        <td className="py-2.5 pr-2 font-medium text-slate-200">
                          {b.name}
                          {b.is_me && (
                            <span className="ml-1 rounded bg-amber-500/20 px-1 py-0.5 text-[10px] text-amber-300">
                              我
                            </span>
                          )}
                        </td>
                        <td className="py-2.5 px-2 text-right text-slate-300">
                          <MoneyAmount value={b.total_paid} currency={trip.base_currency} />
                        </td>
                        <td className="py-2.5 px-2 text-right text-slate-300">
                          <MoneyAmount value={b.total_owed} currency={trip.base_currency} />
                        </td>
                        <td
                          className={cn(
                            "py-2.5 pl-2 text-right font-semibold",
                            netNum > 0 && "text-emerald-400",
                            netNum < 0 && "text-rose-400",
                            netNum === 0 && "text-slate-400",
                          )}
                        >
                          <MoneyAmount value={b.net_balance} currency={trip.base_currency} />
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}

"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo, useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Calendar, CheckCircle2, MapPin, Plane, Plus, Sparkles, Trash2, Users, X } from "lucide-react";
import { useCopilot } from "@/components/providers/copilot-provider";
import { MoneyAmount } from "@/components/ui/money-amount";
import { Select } from "@/components/ui/select";
import { ApiClientError } from "@/lib/api-client";
import { createTripSchema, tripsApi, type TripSummary } from "@/lib/trips";

const CURRENCY_OPTIONS = [
  { value: "TWD", label: "新台幣 (TWD)" },
  { value: "JPY", label: "日圓 (JPY)" },
  { value: "USD", label: "美元 (USD)" },
  { value: "EUR", label: "歐元 (EUR)" },
  { value: "KRW", label: "韓元 (KRW)" },
  { value: "HKD", label: "港幣 (HKD)" },
];

export default function TripsPage() {
  const router = useRouter();
  const qc = useQueryClient();
  const { openWithPrompt } = useCopilot();

  const [title, setTitle] = useState("");
  const [destination, setDestination] = useState("");
  const [startDate, setStartDate] = useState("");
  const [endDate, setEndDate] = useState("");
  const [baseCurrency, setBaseCurrency] = useState("TWD");
  const [friendDraft, setFriendDraft] = useState("");
  const [participants, setParticipants] = useState<Array<{ name: string; is_me: boolean }>>([
    { name: "我", is_me: true },
  ]);
  const [error, setError] = useState<string | null>(null);

  const tripsQuery = useQuery({
    queryKey: ["trips"],
    queryFn: tripsApi.list,
  });

  const createMut = useMutation({
    mutationFn: tripsApi.create,
    onSuccess: (created) => {
      setTitle("");
      setDestination("");
      setStartDate("");
      setEndDate("");
      setParticipants([{ name: "我", is_me: true }]);
      setError(null);
      void qc.invalidateQueries({ queryKey: ["trips"] });
      router.push(`/trips/${created.trip.id}`);
    },
    onError: (err) => setError(err instanceof ApiClientError ? err.message : "建立旅程失敗"),
  });

  const deleteMut = useMutation({
    mutationFn: tripsApi.delete,
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["trips"] }),
  });

  const handleAddFriendChip = () => {
    const cleaned = friendDraft.trim();
    if (!cleaned) return;
    if (participants.some((p) => p.name.toLowerCase() === cleaned.toLowerCase())) {
      setFriendDraft("");
      return;
    }
    setParticipants((prev) => [...prev, { name: cleaned, is_me: false }]);
    setFriendDraft("");
  };

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    const parsed = createTripSchema.safeParse({
      title,
      destination,
      start_date: startDate || undefined,
      end_date: endDate || undefined,
      base_currency: baseCurrency,
    });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "請檢查旅程欄位");
      return;
    }
    createMut.mutate({
      ...parsed.data,
      participants,
    });
  };

  const { activeTrips, settledTrips } = useMemo(() => {
    const all = tripsQuery.data ?? [];
    return {
      activeTrips: all.filter((t) => t.status === "ACTIVE"),
      settledTrips: all.filter((t) => t.status === "SETTLED"),
    };
  }, [tripsQuery.data]);

  const renderTripCard = (t: TripSummary) => (
    <div
      key={t.id}
      className="flex flex-col justify-between gap-4 rounded-xl border border-slate-800 bg-[#111827] p-5 transition-colors hover:border-slate-700"
    >
      <div className="space-y-2">
        <div className="flex items-start justify-between gap-2">
          <Link href={`/trips/${t.id}`} className="group space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="text-base font-semibold text-slate-100 group-hover:text-amber-300">{t.title}</h3>
              {t.status === "SETTLED" ? (
                <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2 py-0.5 text-[11px] font-medium text-emerald-300">
                  <CheckCircle2 className="h-3 w-3" />
                  已結算
                </span>
              ) : (
                <span className="rounded-full bg-amber-500/15 px-2 py-0.5 text-[11px] font-medium text-amber-300">
                  進行中
                </span>
              )}
            </div>
            <div className="flex flex-wrap items-center gap-3 text-xs text-slate-400">
              {t.destination && (
                <span className="inline-flex items-center gap-1">
                  <MapPin className="h-3.5 w-3.5 text-amber-400/80" />
                  {t.destination}
                </span>
              )}
              {(t.start_date || t.end_date) && (
                <span className="inline-flex items-center gap-1">
                  <Calendar className="h-3.5 w-3.5" />
                  {t.start_date ?? "?"} ~ {t.end_date ?? "?"}
                </span>
              )}
              <span className="inline-flex items-center gap-1">
                <Users className="h-3.5 w-3.5" />
                {t.participant_count} 位旅伴 · {t.expense_count} 筆花費
              </span>
            </div>
          </Link>

          <button
            type="button"
            onClick={() => deleteMut.mutate(t.id)}
            aria-label={`刪除旅程 ${t.title}`}
            className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-800 hover:text-rose-400"
          >
            <Trash2 className="h-4 w-4" />
          </button>
        </div>

        <div className="grid grid-cols-2 gap-3 rounded-lg bg-slate-950/70 p-3 text-xs">
          <div>
            <p className="text-slate-400">旅程總花費</p>
            <p className="mt-0.5 text-sm font-semibold text-slate-100">
              <MoneyAmount value={t.total_expense} currency={t.base_currency} />
            </p>
          </div>
          <div>
            <p className="text-slate-400">我的真實花費</p>
            <p className="mt-0.5 text-sm font-semibold text-amber-300">
              <MoneyAmount value={t.my_share} currency={t.base_currency} />
            </p>
          </div>
        </div>
      </div>

      <Link
        href={`/trips/${t.id}`}
        className="inline-flex items-center justify-center rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 hover:border-amber-400 hover:text-amber-300"
      >
        {t.status === "SETTLED" ? "查看歷史結算明細 →" : "進入記帳與分帳計算 →"}
      </Link>
    </div>
  );

  return (
    <section className="mx-auto max-w-5xl space-y-6">
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-2 text-2xl font-semibold text-slate-50">
            <Plane className="h-6 w-6 text-amber-400" />
            旅遊與多人分帳
          </h1>
          <p className="text-sm text-slate-400">
            為每趟旅遊或朋友聚會建立獨立名單與消費紀錄，透過貪婪演算法即時計算最少轉帳次數，並保存歷史旅遊花費。
          </p>
        </div>
        <button
          type="button"
          onClick={() =>
            openWithPrompt(
              "請呼叫 get_trips_overview 分析我的旅遊花費歷史，使用 Markdown 表格整理各趟旅程地點、總花費與我自己的真實分攤花費 (my_share)，並提供年度旅遊預算與儲蓄規劃建議。"
            )
          }
          className="inline-flex items-center gap-1.5 rounded-xl border border-amber-500/40 bg-amber-500/10 px-3.5 py-2 text-xs font-semibold text-amber-300 hover:bg-amber-500/20"
        >
          <Sparkles className="h-3.5 w-3.5" />
          ✨ AI 分析旅遊花費
        </button>
      </header>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-300">
          {error}
        </div>
      )}

      {/* Create New Trip Form */}
      <form onSubmit={handleSubmit} className="space-y-4 rounded-xl border border-slate-800 bg-[#111827] p-5">
        <h2 className="text-base font-semibold text-slate-100">建立新旅程／聚會分帳</h2>

        <div className="grid gap-3 sm:grid-cols-3">
          <div className="space-y-1">
            <label htmlFor="trip-title" className="block text-xs font-medium text-slate-300">
              旅程標題 *
            </label>
            <input
              id="trip-title"
              type="text"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="例：2026 東京賞楓五天四夜"
              required
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
          </div>
          <div className="space-y-1">
            <label htmlFor="trip-dest" className="block text-xs font-medium text-slate-300">
              旅遊地點（記錄用）
            </label>
            <input
              id="trip-dest"
              type="text"
              value={destination}
              onChange={(e) => setDestination(e.target.value)}
              placeholder="例：日本東京、台南"
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
          </div>
          <div className="space-y-1">
            <label className="block text-xs font-medium text-slate-300">結算主幣別</label>
            <Select
              value={baseCurrency}
              onChange={setBaseCurrency}
              ariaLabel="結算主幣別"
              options={CURRENCY_OPTIONS}
            />
          </div>
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-1">
            <label htmlFor="trip-start" className="block text-xs font-medium text-slate-300">
              出發日期（選填）
            </label>
            <input
              id="trip-start"
              type="date"
              value={startDate}
              onChange={(e) => setStartDate(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
          </div>
          <div className="space-y-1">
            <label htmlFor="trip-end" className="block text-xs font-medium text-slate-300">
              返程日期（選填）
            </label>
            <input
              id="trip-end"
              type="date"
              value={endDate}
              onChange={(e) => setEndDate(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
          </div>
        </div>

        {/* Dynamic Friends / Participants */}
        <div className="space-y-2">
          <label className="block text-xs font-medium text-slate-300">
            本次旅伴名單（共 {participants.length} 人，建立後仍可隨時增減）
          </label>
          <div className="flex flex-wrap gap-2">
            {participants.map((p, idx) => (
              <span
                key={`${p.name}-${idx}`}
                className="inline-flex items-center gap-1.5 rounded-full border border-slate-700 bg-slate-900 px-3 py-1 text-xs text-slate-200"
              >
                {p.name}
                {p.is_me && <span className="rounded bg-amber-500/20 px-1.5 py-0.5 text-[10px] text-amber-300">本人</span>}
                {!p.is_me && (
                  <button
                    type="button"
                    onClick={() => setParticipants((prev) => prev.filter((_, i) => i !== idx))}
                    aria-label={`移除 ${p.name}`}
                    className="text-slate-400 hover:text-rose-400"
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                )}
              </span>
            ))}
          </div>
          <div className="flex gap-2">
            <input
              type="text"
              value={friendDraft}
              onChange={(e) => setFriendDraft(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  handleAddFriendChip();
                }
              }}
              placeholder="輸入朋友名字後按 Enter 或點擊加入（例：小明、小美）"
              className="flex-1 rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
            <button
              type="button"
              onClick={handleAddFriendChip}
              className="inline-flex items-center gap-1 rounded-xl border border-slate-700 bg-slate-900 px-3.5 py-2 text-xs font-medium text-slate-200 hover:border-amber-400 hover:text-amber-300"
            >
              <Plus className="h-3.5 w-3.5" />
              加入旅伴
            </button>
          </div>
        </div>

        <button
          type="submit"
          disabled={createMut.isPending}
          className="inline-flex items-center gap-1.5 rounded-xl bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
        >
          <Plus className="h-4 w-4" />
          {createMut.isPending ? "建立中..." : "建立旅程並開始記帳"}
        </button>
      </form>

      {/* Active Trips */}
      <div className="space-y-3">
        <h2 className="text-base font-semibold text-slate-100">進行中的旅程 ({activeTrips.length})</h2>
        {activeTrips.length > 0 ? (
          <div className="grid gap-4 md:grid-cols-2">{activeTrips.map(renderTripCard)}</div>
        ) : (
          <div className="rounded-xl border border-dashed border-slate-800 bg-[#111827]/50 p-6 text-center text-sm text-slate-400">
            目前沒有進行中的旅程，從上方建立一趟新旅程開始分帳吧！
          </div>
        )}
      </div>

      {/* Settled Trips History */}
      <div className="space-y-3">
        <h2 className="text-base font-semibold text-slate-100">已結算旅遊歷史紀錄 ({settledTrips.length})</h2>
        {settledTrips.length > 0 ? (
          <div className="grid gap-4 md:grid-cols-2">{settledTrips.map(renderTripCard)}</div>
        ) : (
          <div className="rounded-xl border border-dashed border-slate-800 bg-[#111827]/50 p-6 text-center text-sm text-slate-400">
            完成最終結算後的旅程會歸檔於此，方便日後回顧各趟旅遊總花費與轉帳紀錄。
          </div>
        )}
      </div>
    </section>
  );
}

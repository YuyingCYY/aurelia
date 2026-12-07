"use client";

import Link from "next/link";
import { useMemo, useRef, useState, type ChangeEvent, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BarChart3, Camera, Loader2, Plus, Trash2, X } from "lucide-react";
import { TagPicker } from "@/components/ledger/tag-picker";
import { MoneyAmount } from "@/components/ui/money-amount";
import { aiChatApi, validateReceiptFile } from "@/lib/ai-chat";
import { ApiClientError } from "@/lib/api-client";
import { ledgerMetaApi } from "@/lib/ledger-meta";
import {
  transactionsApi,
  upsertTransactionSchema,
  type TxType,
} from "@/lib/transactions";
import { cn } from "@/lib/utils";

function currentYearMonth(): string {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
}

function todayISO(): string {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
}

const txTypeLabel: Record<TxType, string> = {
  EXPENSE: "支出",
  INCOME: "收入",
  TRANSFER: "轉帳",
};

export default function ExpensesPage() {
  const qc = useQueryClient();

  // Filter state
  const [yearMonth, setYearMonth] = useState(currentYearMonth);
  const [filterType, setFilterType] = useState<TxType | "">("");
  const [filterCategoryId, setFilterCategoryId] = useState("");
  const [filterTagId, setFilterTagId] = useState("");
  const [keyword, setKeyword] = useState("");

  // Modal state
  const [modalOpen, setModalOpen] = useState(false);
  const [txType, setTxType] = useState<TxType>("EXPENSE");
  const [amount, setAmount] = useState("");
  const [currency, setCurrency] = useState("TWD");
  const [txDate, setTxDate] = useState(todayISO);
  const [accountId, setAccountId] = useState("");
  const [toAccountId, setToAccountId] = useState("");
  const [categoryId, setCategoryId] = useState("");
  const [note, setNote] = useState("");
  const [selectedTagIds, setSelectedTagIds] = useState<string[]>([]);
  const [formError, setFormError] = useState<string | null>(null);
  const [ocrNotice, setOcrNotice] = useState<{ tone: "ok" | "warn" | "key"; message: string } | null>(null);
  const receiptInputRef = useRef<HTMLInputElement | null>(null);

  const txQuery = useQuery({
    queryKey: ["transactions", yearMonth, filterType, filterCategoryId, filterTagId, keyword],
    queryFn: () =>
      transactionsApi.list({
        year_month: yearMonth,
        type: filterType,
        category_id: filterCategoryId || undefined,
        tag_id: filterTagId || undefined,
        q: keyword || undefined,
      }),
  });

  const accountsQuery = useQuery({
    queryKey: ["accounts"],
    queryFn: () => ledgerMetaApi.listAccounts(false),
  });
  const categoriesQuery = useQuery({
    queryKey: ["categories"],
    queryFn: () => ledgerMetaApi.listCategories(),
  });
  const tagsQuery = useQuery({
    queryKey: ["tags"],
    queryFn: () => ledgerMetaApi.listTags(),
  });

  const accountNameMap = useMemo(
    () => new Map(accountsQuery.data?.map((a) => [a.id, a.name]) ?? []),
    [accountsQuery.data],
  );
  const categoryNameMap = useMemo(
    () => new Map(categoriesQuery.data?.map((c) => [c.id, c.name]) ?? []),
    [categoriesQuery.data],
  );

  const createTxMut = useMutation({
    mutationFn: transactionsApi.create,
    onSuccess: () => {
      setModalOpen(false);
      setAmount("");
      setNote("");
      setSelectedTagIds([]);
      setFormError(null);
      setOcrNotice(null);
      void qc.invalidateQueries({ queryKey: ["transactions"] });
      void qc.invalidateQueries({ queryKey: ["accounts"] });
    },
    onError: (err) => setFormError(err instanceof ApiClientError ? err.message : "新增交易失敗"),
  });

  const parseReceiptMut = useMutation({
    mutationFn: aiChatApi.parseReceipt,
    onSuccess: (res) => {
      setFormError(null);
      if (!res.is_receipt) {
        setOcrNotice({
          tone: "warn",
          message: res.warning || "圖片似乎不是收據或畫面過於模糊，請重新拍攝或手動輸入。",
        });
        return;
      }

      setTxType("EXPENSE");
      if (res.amount) setAmount(res.amount);
      if (res.currency) setCurrency(res.currency);
      if (res.tx_date) setTxDate(res.tx_date);
      if (res.note) setNote(res.note);

      if (res.suggested_category_id) {
        setCategoryId(res.suggested_category_id);
      } else if (res.suggested_category && categoriesQuery.data) {
        const needle = res.suggested_category.toLowerCase();
        const matched = categoriesQuery.data.find(
          (c) => c.type === "EXPENSE" && (c.name.toLowerCase() === needle || c.name.toLowerCase().includes(needle)),
        );
        if (matched) setCategoryId(matched.id);
      }

      if (res.warning) {
        setOcrNotice({ tone: "warn", message: res.warning });
      } else {
        const merchantHint = res.merchant ? `（${res.merchant}）` : "";
        setOcrNotice({
          tone: "ok",
          message: `已自動帶入收據欄位${merchantHint}，請核對後點選「儲存交易」。`,
        });
      }
    },
    onError: (err) => {
      if (err instanceof ApiClientError && err.code === "AI_KEY_NOT_CONFIGURED") {
        setOcrNotice({ tone: "key", message: err.message });
        return;
      }
      setOcrNotice({
        tone: "warn",
        message: err instanceof ApiClientError ? err.message : "收據辨識失敗，請稍後再試。",
      });
    },
  });

  const handleReceiptFileChange = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;

    const validationErr = validateReceiptFile(file);
    if (validationErr) {
      setOcrNotice({ tone: "warn", message: validationErr });
      return;
    }
    setOcrNotice(null);
    parseReceiptMut.mutate(file);
  };

  const deleteTxMut = useMutation({
    mutationFn: transactionsApi.delete,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["transactions"] });
      void qc.invalidateQueries({ queryKey: ["accounts"] });
    },
  });

  const handleQuickCreateTag = async (name: string) => {
    const created = await ledgerMetaApi.createTag({ name });
    void qc.invalidateQueries({ queryKey: ["tags"] });
    return created;
  };

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    setFormError(null);
    const parsed = upsertTransactionSchema.safeParse({
      type: txType,
      amount,
      currency: currency.toUpperCase(),
      tx_date: txDate,
      account_id: accountId || undefined,
      to_account_id: toAccountId || undefined,
      category_id: categoryId || undefined,
      note,
      tag_ids: selectedTagIds,
    });
    if (!parsed.success) {
      setFormError(parsed.error.issues[0]?.message ?? "請檢查交易欄位");
      return;
    }
    createTxMut.mutate(parsed.data);
  };

  const filteredCategoriesForForm = useMemo(
    () => (categoriesQuery.data ?? []).filter((c) => c.type === txType),
    [categoriesQuery.data, txType],
  );

  return (
    <section className="mx-auto max-w-5xl space-y-6">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold text-slate-50">每日花費與轉帳</h1>
          <p className="text-sm text-slate-400">
            支援支出、收入與帳戶間轉帳（轉帳不計入花費統計），按 <kbd className="rounded bg-slate-800 px-1.5 py-0.5 text-xs text-amber-300">P</kbd> 可模糊金額。
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Link
            href="/expenses/analytics"
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm font-medium text-slate-200 hover:border-amber-400 hover:text-amber-300"
          >
            <BarChart3 className="h-4 w-4" />
            視覺化分析
          </Link>
          <button
            type="button"
            onClick={() => setModalOpen(true)}
            className="inline-flex items-center gap-1.5 rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400"
          >
            <Plus className="h-4 w-4" />
            快速記帳
          </button>
        </div>
      </header>

      {/* Summary Cards */}
      <div className="grid gap-4 sm:grid-cols-3">
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">區間總支出（不含轉帳）</p>
          <p className="mt-1 text-xl font-semibold text-rose-400">
            <MoneyAmount value={txQuery.data?.summary.total_expense ?? "0.0000"} />
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">區間總收入（不含轉帳）</p>
          <p className="mt-1 text-xl font-semibold text-emerald-400">
            <MoneyAmount value={txQuery.data?.summary.total_income ?? "0.0000"} />
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">淨現金流</p>
          <p className="mt-1 text-xl font-semibold text-amber-400">
            <MoneyAmount value={txQuery.data?.summary.net_cashflow ?? "0.0000"} />
          </p>
        </div>
      </div>

      {/* Multi-Dimensional Filter Bar */}
      <div className="grid gap-2 rounded-xl border border-slate-800 bg-[#111827] p-4 sm:grid-cols-5">
        <input
          type="month"
          value={yearMonth}
          onChange={(e) => setYearMonth(e.target.value)}
          aria-label="選擇月份"
          className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
        />
        <select
          value={filterType}
          onChange={(e) => setFilterType(e.target.value as TxType | "")}
          aria-label="篩選類型"
          className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
        >
          <option value="">全部類型</option>
          <option value="EXPENSE">支出</option>
          <option value="INCOME">收入</option>
          <option value="TRANSFER">轉帳</option>
        </select>
        <select
          value={filterCategoryId}
          onChange={(e) => setFilterCategoryId(e.target.value)}
          aria-label="篩選類別"
          className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
        >
          <option value="">全部類別</option>
          {categoriesQuery.data?.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </select>
        <select
          value={filterTagId}
          onChange={(e) => setFilterTagId(e.target.value)}
          aria-label="篩選標籤"
          className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
        >
          <option value="">全部標籤</option>
          {tagsQuery.data?.map((t) => (
            <option key={t.id} value={t.id}>
              #{t.name}
            </option>
          ))}
        </select>
        <input
          type="search"
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          placeholder="搜尋備註關鍵字..."
          className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
        />
      </div>

      {/* Transactions List */}
      <div className="overflow-hidden rounded-xl border border-slate-800 bg-[#111827]">
        {txQuery.data?.items.length ? (
          <ul className="divide-y divide-slate-800">
            {txQuery.data.items.map((tx) => (
              <li key={tx.id} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm">
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-mono text-xs text-slate-400">{tx.tx_date}</span>
                    <span
                      className={cn(
                        "rounded px-2 py-0.5 text-xs font-medium",
                        tx.type === "EXPENSE" && "bg-rose-500/15 text-rose-300",
                        tx.type === "INCOME" && "bg-emerald-500/15 text-emerald-300",
                        tx.type === "TRANSFER" && "bg-sky-500/15 text-sky-300",
                      )}
                    >
                      {txTypeLabel[tx.type]}
                    </span>
                    <span className="font-medium text-slate-100">
                      {tx.type === "TRANSFER"
                        ? `${accountNameMap.get(tx.account_id ?? "") ?? "帳戶"} → ${accountNameMap.get(tx.to_account_id ?? "") ?? "帳戶"}`
                        : categoryNameMap.get(tx.category_id ?? "") ?? "未分類"}
                    </span>
                    {tx.note && <span className="text-slate-400">· {tx.note}</span>}
                  </div>
                  {tx.tags.length > 0 && (
                    <div className="flex flex-wrap gap-1.5">
                      {tx.tags.map((tg) => (
                        <span key={tg.id} className="rounded-full bg-slate-800 px-2 py-0.5 text-[11px] text-amber-300">
                          #{tg.name}
                        </span>
                      ))}
                    </div>
                  )}
                </div>

                <div className="flex items-center gap-4">
                  <MoneyAmount
                    value={tx.amount}
                    currency={tx.currency}
                    className={cn(
                      "font-semibold",
                      tx.type === "EXPENSE" && "text-rose-300",
                      tx.type === "INCOME" && "text-emerald-300",
                      tx.type === "TRANSFER" && "text-sky-300",
                    )}
                  />
                  <button
                    type="button"
                    onClick={() => deleteTxMut.mutate(tx.id)}
                    aria-label="刪除交易"
                    className="text-slate-500 hover:text-rose-400"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              </li>
            ))}
          </ul>
        ) : (
          <p className="p-8 text-center text-sm text-slate-400">此篩選條件下尚無交易紀錄。</p>
        )}
      </div>

      {/* Mobile PWA Floating Quick-Add Button */}
      <button
        type="button"
        onClick={() => setModalOpen(true)}
        aria-label="快速新增花費"
        className="fixed bottom-20 right-5 z-40 flex h-14 w-14 items-center justify-center rounded-full bg-amber-500 text-slate-950 shadow-lg shadow-amber-500/20 hover:bg-amber-400 md:hidden"
      >
        <Plus className="h-6 w-6" />
      </button>

      {/* Quick-Add Modal */}
      {modalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4">
          <div className="w-full max-w-lg rounded-2xl border border-slate-700 bg-[#111827] p-6 shadow-2xl">
            <div className="flex items-center justify-between">
              <h2 className="text-lg font-semibold text-slate-50">新增交易紀錄</h2>
              <button type="button" onClick={() => setModalOpen(false)} aria-label="關閉">
                <X className="h-5 w-5 text-slate-400 hover:text-slate-100" />
              </button>
            </div>

            {/* Type Tabs */}
            <div className="mt-4 grid grid-cols-3 gap-2 rounded-lg bg-slate-950 p-1">
              {(["EXPENSE", "INCOME", "TRANSFER"] as const).map((t) => (
                <button
                  key={t}
                  type="button"
                  onClick={() => setTxType(t)}
                  className={cn(
                    "rounded-md py-1.5 text-xs font-semibold transition-colors",
                    txType === t ? "bg-amber-500 text-slate-950" : "text-slate-400 hover:text-slate-100",
                  )}
                >
                  {txTypeLabel[t]}
                </button>
              ))}
            </div>

            {/* AI Multimodal Receipt OCR Upload */}
            {txType !== "TRANSFER" && (
              <div className="mt-3">
                <input
                  ref={receiptInputRef}
                  type="file"
                  accept="image/jpeg,image/png,image/webp"
                  capture="environment"
                  onChange={handleReceiptFileChange}
                  className="hidden"
                  aria-label="上傳收據或發票照片"
                />
                <button
                  type="button"
                  disabled={parseReceiptMut.isPending}
                  onClick={() => receiptInputRef.current?.click()}
                  className="flex w-full items-center justify-center gap-2 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs font-semibold text-amber-300 transition-colors hover:bg-amber-500/20 disabled:opacity-60"
                >
                  {parseReceiptMut.isPending ? (
                    <>
                      <Loader2 className="h-4 w-4 animate-spin" />
                      AI 正在辨識收據內容...
                    </>
                  ) : (
                    <>
                      <Camera className="h-4 w-4" />
                      📷 拍收據自動填寫（JPEG / PNG / WebP，上限 5MB）
                    </>
                  )}
                </button>
                <p className="mt-1 text-center text-[11px] text-slate-500">
                  照片僅於記憶體中即時辨識，不會寫入磁碟或留存於伺服器。
                </p>
              </div>
            )}

            {ocrNotice && (
              <div
                role="status"
                className={cn(
                  "mt-3 rounded-lg border px-3 py-2 text-xs",
                  ocrNotice.tone === "ok" && "border-emerald-500/40 bg-emerald-500/10 text-emerald-300",
                  ocrNotice.tone === "warn" && "border-amber-500/40 bg-amber-500/10 text-amber-200",
                  ocrNotice.tone === "key" && "border-rose-500/40 bg-rose-500/10 text-rose-200",
                )}
              >
                <p>{ocrNotice.message}</p>
                {ocrNotice.tone === "key" && (
                  <Link
                    href="/settings/ai"
                    onClick={() => setModalOpen(false)}
                    className="mt-1 inline-block font-semibold text-amber-300 underline hover:text-amber-200"
                  >
                    前往「設定 → AI 助理」綁定 Gemini API Key →
                  </Link>
                )}
              </div>
            )}

            {formError && (
              <div role="alert" className="mt-3 rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-300">
                {formError}
              </div>
            )}

            <form onSubmit={handleSubmit} className="mt-4 space-y-3">
              <div className="grid grid-cols-3 gap-2">
                <input
                  type="text"
                  value={amount}
                  onChange={(e) => setAmount(e.target.value)}
                  placeholder="金額（例：250.50）"
                  required
                  className="col-span-2 rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
                />
                <input
                  type="text"
                  value={currency}
                  onChange={(e) => setCurrency(e.target.value)}
                  maxLength={3}
                  className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-center font-mono text-sm uppercase text-slate-100"
                />
              </div>

              <div className="grid grid-cols-2 gap-2">
                <input
                  type="date"
                  value={txDate}
                  onChange={(e) => setTxDate(e.target.value)}
                  required
                  className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
                />
                <select
                  value={accountId}
                  onChange={(e) => setAccountId(e.target.value)}
                  className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
                >
                  <option value="">{txType === "TRANSFER" ? "選擇轉出帳戶*" : "選擇帳戶"}</option>
                  {accountsQuery.data?.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.name} ({a.currency})
                    </option>
                  ))}
                </select>
              </div>

              {txType === "TRANSFER" ? (
                <select
                  value={toAccountId}
                  onChange={(e) => setToAccountId(e.target.value)}
                  className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
                >
                  <option value="">選擇轉入帳戶*</option>
                  {accountsQuery.data?.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.name} ({a.currency})
                    </option>
                  ))}
                </select>
              ) : (
                <select
                  value={categoryId}
                  onChange={(e) => setCategoryId(e.target.value)}
                  className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
                >
                  <option value="">選擇類別</option>
                  {filteredCategoriesForForm.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </select>
              )}

              <input
                type="text"
                value={note}
                onChange={(e) => setNote(e.target.value)}
                placeholder="備註（選填）"
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
              />

              <TagPicker
                tags={tagsQuery.data ?? []}
                selectedIds={selectedTagIds}
                onChange={setSelectedTagIds}
                onQuickCreate={handleQuickCreateTag}
              />

              <button
                type="submit"
                disabled={createTxMut.isPending}
                className="w-full rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
              >
                {createTxMut.isPending ? "儲存中..." : "儲存交易"}
              </button>
            </form>
          </div>
        </div>
      )}
    </section>
  );
}

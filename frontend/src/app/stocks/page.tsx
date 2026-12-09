"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, RefreshCw, Sparkles, Star, Trash2, X } from "lucide-react";
import { useCopilot } from "@/components/providers/copilot-provider";
import { MoneyAmount } from "@/components/ui/money-amount";
import { Select } from "@/components/ui/select";
import { ApiClientError } from "@/lib/api-client";
import {
  createStockTxSchema,
  normalizeStockSymbol,
  stocksApi,
  type StockAction,
  type StockMarket,
} from "@/lib/stocks";
import { systemJobsApi, type SystemJobName } from "@/lib/system-jobs";
import { cn } from "@/lib/utils";

function todayISO(): string {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
}

export default function StocksPage() {
  const qc = useQueryClient();
  const { openWithPrompt } = useCopilot();
  const [marketFilter, setMarketFilter] = useState<"ALL" | StockMarket>("ALL");
  const [includeClosed, setIncludeClosed] = useState(false);
  const [modalOpen, setModalOpen] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [syncingJob, setSyncingJob] = useState<SystemJobName | null>(null);
  const [syncMessage, setSyncMessage] = useState<{ tone: "ok" | "err"; text: string } | null>(null);

  // Trade modal form
  const [symbol, setSymbol] = useState("");
  const [market, setMarket] = useState<StockMarket>("TW");
  const [securityName, setSecurityName] = useState("");
  const [action, setAction] = useState<StockAction>("BUY");
  const [shares, setShares] = useState("");
  const [price, setPrice] = useState("");
  const [fee, setFee] = useState("0");
  const [tax, setTax] = useState("0");
  const [txDate, setTxDate] = useState(todayISO);
  const [note, setNote] = useState("");

  // Watchlist form
  const [wlSymbol, setWlSymbol] = useState("");
  const [wlMarket, setWlMarket] = useState<StockMarket>("US");

  const holdingsQuery = useQuery({
    queryKey: ["stocks", "holdings", marketFilter, includeClosed],
    queryFn: () => stocksApi.listHoldings(marketFilter, includeClosed),
  });
  const watchlistQuery = useQuery({
    queryKey: ["stocks", "watchlist"],
    queryFn: stocksApi.listWatchlist,
  });

  const createTradeMut = useMutation({
    mutationFn: stocksApi.createTransaction,
    onSuccess: () => {
      setModalOpen(false);
      setSymbol("");
      setSecurityName("");
      setShares("");
      setPrice("");
      setFee("0");
      setTax("0");
      setNote("");
      setFormError(null);
      void qc.invalidateQueries({ queryKey: ["stocks"] });
    },
    onError: (err) => setFormError(err instanceof ApiClientError ? err.message : "新增股票交易失敗"),
  });

  const addWlMut = useMutation({
    mutationFn: stocksApi.addWatchlist,
    onSuccess: () => {
      setWlSymbol("");
      void qc.invalidateQueries({ queryKey: ["stocks", "watchlist"] });
    },
  });

  const removeWlMut = useMutation({
    mutationFn: stocksApi.removeWatchlist,
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["stocks", "watchlist"] }),
  });

  const syncJobLabels: Record<string, string> = {
    sync_tw_stock_prices: "台股報價",
    sync_us_stock_prices: "美股報價",
    sync_fx_rates: "每日匯率",
  };

  const syncMarketMut = useMutation({
    mutationFn: (jobName: SystemJobName) => {
      setSyncingJob(jobName);
      setSyncMessage(null);
      return systemJobsApi.trigger(jobName);
    },
    onSuccess: (res, jobName) => {
      setSyncingJob(null);
      const label = syncJobLabels[jobName] ?? jobName;
      setSyncMessage({
        tone: "ok",
        text: `${label}同步完成（處理 ${res.processed_count} 筆），詳細執行紀錄已保存於「設定」。`,
      });
      void qc.invalidateQueries({ queryKey: ["stocks"] });
      void qc.invalidateQueries({ queryKey: ["system", "jobs"] });
      void qc.invalidateQueries({ queryKey: ["dashboard"] });
    },
    onError: (err, jobName) => {
      setSyncingJob(null);
      const label = syncJobLabels[jobName] ?? jobName;
      setSyncMessage({
        tone: "err",
        text: `${label}同步失敗：${err instanceof ApiClientError ? err.message : "請稍後再試"}`,
      });
    },
  });

  const handleTradeSubmit = (e: FormEvent) => {
    e.preventDefault();
    setFormError(null);
    const parsed = createStockTxSchema.safeParse({
      symbol: normalizeStockSymbol(symbol, market),
      market,
      security_name: securityName || undefined,
      action,
      shares,
      price,
      fee: fee || "0",
      tax: tax || "0",
      tx_date: txDate,
      note: note || undefined,
    });
    if (!parsed.success) {
      setFormError(parsed.error.issues[0]?.message ?? "請檢查股票交易欄位");
      return;
    }
    createTradeMut.mutate(parsed.data);
  };

  const openQuickSell = (h: { symbol: string; market: StockMarket; name: string; held_shares: string; latest_price?: string }) => {
    setSymbol(h.symbol);
    setMarket(h.market);
    setSecurityName(h.name !== h.symbol ? h.name : "");
    setAction("SELL");
    setShares(String(Number(h.held_shares)));
    setPrice(h.latest_price ? String(Number(h.latest_price)) : "");
    setFee("0");
    setTax("0");
    setTxDate(todayISO());
    setNote("");
    setFormError(null);
    setModalOpen(true);
  };

  const handleWatchlistSubmit = (e: FormEvent) => {
    e.preventDefault();
    const normalized = normalizeStockSymbol(wlSymbol, wlMarket);
    if (!normalized) return;
    addWlMut.mutate({ symbol: normalized, market: wlMarket });
  };

  return (
    <section className="mx-auto max-w-5xl space-y-6">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold text-slate-50">台 / 美股投資組合</h1>
          <p className="text-sm text-slate-400">支援加權平均成本法、美股小數股、台股零股與未實現損益追蹤。</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() =>
              openWithPrompt(
                `請呼叫 get_stock_portfolio（market=${marketFilter}）全面健檢我的投資組合，使用 Markdown 表格整理持股權重與報酬率，分析單一標的集中度風險、台美股配置比例與股息表現，最後附上投資免責聲明。`
              )
            }
            className="inline-flex items-center gap-1.5 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs font-semibold text-amber-300 hover:bg-amber-500/20"
          >
            <Sparkles className="h-3.5 w-3.5" />
            ✨ AI 投資組合健檢
          </button>
          <button
            type="button"
            onClick={() => setModalOpen(true)}
          className="inline-flex items-center gap-1.5 rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400"
        >
          <Plus className="h-4 w-4" />
          新增交易紀錄
        </button>
        </div>
      </header>

      {/* Market Tabs, Quick Price Sync & Closed Holdings Toggle */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          {(["ALL", "TW", "US"] as const).map((m) => (
            <button
              key={m}
              type="button"
              onClick={() => setMarketFilter(m)}
              className={cn(
                "rounded-lg px-4 py-1.5 text-xs font-semibold transition-colors",
                marketFilter === m
                  ? "bg-amber-500 text-slate-950"
                  : "border border-slate-800 bg-[#111827] text-slate-300 hover:border-slate-600",
              )}
            >
              {m === "ALL" ? "全部市場" : m === "TW" ? "台股 (TW)" : "美股 (US)"}
            </button>
          ))}
          <span className="mx-1 hidden h-4 w-px bg-slate-800 sm:inline-block" />
          {(
            [
              ["sync_tw_stock_prices", "同步台股"],
              ["sync_us_stock_prices", "同步美股"],
              ["sync_fx_rates", "同步匯率"],
            ] as const
          ).map(([jobName, label]) => (
            <button
              key={jobName}
              type="button"
              disabled={syncMarketMut.isPending}
              onClick={() => syncMarketMut.mutate(jobName)}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs font-medium text-slate-200 hover:border-amber-400 hover:text-amber-300 disabled:opacity-50"
            >
              <RefreshCw className={cn("h-3.5 w-3.5", syncingJob === jobName && "animate-spin text-amber-400")} />
              {label}
            </button>
          ))}
        </div>
        <label className="inline-flex cursor-pointer items-center gap-2 text-xs text-slate-300">
          <input
            type="checkbox"
            checked={includeClosed}
            onChange={(e) => setIncludeClosed(e.target.checked)}
            className="h-4 w-4 rounded border-slate-600 accent-amber-500"
          />
          顯示已出清／已賣出標的
        </label>
      </div>

      {syncMessage && (
        <div
          role="status"
          className={cn(
            "flex flex-wrap items-center justify-between gap-2 rounded-lg border px-4 py-2.5 text-xs",
            syncMessage.tone === "ok"
              ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-300"
              : "border-rose-500/40 bg-rose-500/10 text-rose-300",
          )}
        >
          <span>{syncMessage.text}</span>
          <Link href="/settings" className="font-medium text-amber-300 underline hover:text-amber-200">
            前往設定檢視排程紀錄 →
          </Link>
        </div>
      )}

      {/* Holdings Table */}
      <div className="overflow-x-auto rounded-xl border border-slate-800 bg-[#111827]">
        {holdingsQuery.data?.length ? (
          <table className="w-full text-left text-sm">
            <thead className="border-b border-slate-800 text-xs text-slate-400">
              <tr>
                <th className="px-4 py-3">標的</th>
                <th className="px-4 py-3 text-right">持股數</th>
                <th className="px-4 py-3 text-right">均價</th>
                <th className="px-4 py-3 text-right">最新收盤</th>
                <th className="px-4 py-3 text-right">總成本</th>
                <th className="px-4 py-3 text-right">未實現／已實現損益</th>
                <th className="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800">
              {holdingsQuery.data.map((h) => {
                const sharesNum = Number(h.held_shares);
                const isClosed = sharesNum <= 0;
                const pnlNum = h.unrealized_pnl ? Number(h.unrealized_pnl) : 0;
                const realizedNum = Number(h.realized_pnl);
                return (
                  <tr key={h.symbol} className="hover:bg-slate-900/50">
                    <td className="px-4 py-3">
                      <Link href={`/stocks/${encodeURIComponent(h.symbol)}`} className="group block">
                        <span className="font-semibold text-amber-300 group-hover:underline">{h.symbol}</span>
                        <span className="ml-2 rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-300">
                          {h.market}
                        </span>
                        {isClosed && (
                          <span className="ml-1.5 rounded bg-slate-700/80 px-1.5 py-0.5 text-[10px] text-slate-300">
                            已出清
                          </span>
                        )}
                        <p className="text-xs text-slate-400">{h.name}</p>
                      </Link>
                    </td>
                    <td className="px-4 py-3 text-right font-mono text-slate-200">{sharesNum}</td>
                    <td className="px-4 py-3 text-right">
                      <MoneyAmount value={h.avg_cost} currency={h.currency} precision="unit" className="text-slate-200" />
                    </td>
                    <td className="px-4 py-3 text-right font-mono text-slate-200">
                      {h.latest_price ? (
                        <div className="flex flex-col items-end">
                          <MoneyAmount value={h.latest_price} currency={h.currency} precision="unit" className="text-slate-200" />
                          {h.is_stale && (
                            <span className="mt-0.5 rounded bg-amber-500/20 px-1.5 py-0.5 text-[10px] font-sans text-amber-300">
                              報價過期 ({h.price_date})
                            </span>
                          )}
                        </div>
                      ) : (
                        "待同步"
                      )}
                    </td>
                    <td className="px-4 py-3 text-right">
                      <MoneyAmount value={h.cost_basis} currency={h.currency} className="text-slate-300" />
                    </td>
                    <td className="px-4 py-3 text-right">
                      {isClosed ? (
                        <div className="flex flex-col items-end">
                          <span className="text-[10px] text-slate-400">已實現</span>
                          <span className={cn("font-semibold", realizedNum >= 0 ? "text-emerald-400" : "text-rose-400")}>
                            <MoneyAmount value={h.realized_pnl} currency={h.currency} />
                          </span>
                        </div>
                      ) : h.unrealized_pnl ? (
                        <span className={cn("font-semibold", pnlNum >= 0 ? "text-emerald-400" : "text-rose-400")}>
                          <MoneyAmount value={h.unrealized_pnl} currency={h.currency} />
                          {h.return_percent && <span className="ml-1 text-xs">({h.return_percent}%)</span>}
                        </span>
                      ) : (
                        <span className="text-xs text-slate-500">—</span>
                      )}
                    </td>
                    <td className="px-4 py-3 text-right">
                      <div className="inline-flex items-center gap-2">
                        {!isClosed && (
                          <button
                            type="button"
                            onClick={() => openQuickSell(h)}
                            className="rounded-md border border-rose-500/40 bg-rose-500/10 px-2.5 py-1 text-xs font-medium text-rose-300 hover:bg-rose-500/20"
                          >
                            賣出
                          </button>
                        )}
                        <Link
                          href={`/stocks/${encodeURIComponent(h.symbol)}`}
                          className="rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1 text-xs text-slate-300 hover:border-amber-400 hover:text-amber-300"
                        >
                          明細 / 刪除
                        </Link>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        ) : (
          <p className="p-8 text-center text-sm text-slate-400">尚無持股紀錄，點擊右上角「新增交易紀錄」開始追蹤。</p>
        )}
      </div>

      {/* Watchlist */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <div className="flex items-center gap-2">
          <Star className="h-4 w-4 text-amber-400" />
          <h2 className="text-base font-semibold text-slate-100">關注清單 (Watchlist)</h2>
        </div>

        <form onSubmit={handleWatchlistSubmit} className="flex flex-wrap gap-2">
          <input
            type="text"
            value={wlSymbol}
            onChange={(e) => setWlSymbol(e.target.value)}
            placeholder="輸入代號（台股直接填 0050 會自動補 .TW，美股填 AAPL）"
            className="flex-1 rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm uppercase text-slate-100"
          />
          <Select
            value={wlMarket}
            onChange={(v) => setWlMarket(v as StockMarket)}
            ariaLabel="關注市場"
            className="min-w-[120px]"
            options={[
              { value: "TW", label: "台股 (TW)" },
              { value: "US", label: "美股 (US)" },
            ]}
          />
          <button
            type="submit"
            className="rounded-lg bg-amber-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-amber-400"
          >
            加入關注
          </button>
        </form>

        <div className="flex flex-wrap gap-2">
          {watchlistQuery.data?.map((w) => (
            <span
              key={w.symbol}
              className="inline-flex items-center gap-2 rounded-full border border-slate-700 bg-slate-900 px-3 py-1 text-xs text-slate-200"
            >
              <Link href={`/stocks/${encodeURIComponent(w.symbol)}`} className="font-semibold text-amber-300 hover:underline">
                {w.symbol}
              </Link>
              <span className="text-slate-400">{w.market}</span>
              <button
                type="button"
                onClick={() => removeWlMut.mutate(w.symbol)}
                aria-label={`移除關注 ${w.symbol}`}
                className="text-slate-500 hover:text-rose-400"
              >
                <Trash2 className="h-3.5 w-3.5" />
              </button>
            </span>
          ))}
        </div>
      </div>

      {/* Add Stock Trade Modal */}
      {modalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4">
          <div className="w-full max-w-lg rounded-2xl border border-slate-700 bg-[#111827] p-6 shadow-2xl">
            <div className="flex items-center justify-between">
              <h2 className="text-lg font-semibold text-slate-50">新增股票交易</h2>
              <button type="button" onClick={() => setModalOpen(false)} aria-label="關閉">
                <X className="h-5 w-5 text-slate-400 hover:text-slate-100" />
              </button>
            </div>

            {formError && (
              <div role="alert" className="mt-3 rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-300">
                {formError}
              </div>
            )}

            <form onSubmit={handleTradeSubmit} className="mt-4 space-y-3.5">
              <div className="grid grid-cols-3 gap-2.5">
                <div className="col-span-2 space-y-1">
                  <label htmlFor="stock-symbol" className="block text-xs font-medium text-slate-300">
                    股票代碼
                  </label>
                  <input
                    id="stock-symbol"
                    type="text"
                    value={symbol}
                    onChange={(e) => setSymbol(e.target.value)}
                    placeholder="例：2330（台股自動補 .TW）或 NVDA"
                    required
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm uppercase text-slate-100"
                  />
                </div>
                <div className="space-y-1">
                  <label htmlFor="stock-market" className="block text-xs font-medium text-slate-300">
                    市場
                  </label>
                  <Select
                    value={market}
                    onChange={(v) => setMarket(v as StockMarket)}
                    ariaLabel="市場"
                    options={[
                      { value: "TW", label: "台股 (TW)" },
                      { value: "US", label: "美股 (US)" },
                    ]}
                  />
                </div>
              </div>

              <div className="grid grid-cols-2 gap-2.5">
                <div className="space-y-1">
                  <label htmlFor="stock-name" className="block text-xs font-medium text-slate-300">
                    股票名稱（選填）
                  </label>
                  <input
                    id="stock-name"
                    type="text"
                    value={securityName}
                    onChange={(e) => setSecurityName(e.target.value)}
                    placeholder="例：台積電、輝達"
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
                  />
                </div>
                <div className="space-y-1">
                  <label htmlFor="stock-action" className="block text-xs font-medium text-slate-300">
                    交易動作
                  </label>
                  <Select
                    value={action}
                    onChange={(v) => setAction(v as StockAction)}
                    ariaLabel="交易動作"
                    options={[
                      { value: "BUY", label: "買進 (BUY)" },
                      { value: "SELL", label: "賣出 (SELL)" },
                      { value: "DIVIDEND", label: "現金股利 (DIVIDEND)" },
                      { value: "STOCK_DIVIDEND", label: "股票股利 (STOCK_DIVIDEND)" },
                    ]}
                  />
                </div>
              </div>

              <div className="grid grid-cols-2 gap-2.5">
                <div className="space-y-1">
                  <label htmlFor="stock-shares" className="block text-xs font-medium text-slate-300">
                    成交股數（支援小數股）
                  </label>
                  <input
                    id="stock-shares"
                    type="text"
                    value={shares}
                    onChange={(e) => setShares(e.target.value)}
                    placeholder="例：1000 或 0.5"
                    required
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
                  />
                </div>
                <div className="space-y-1">
                  <label htmlFor="stock-price" className="block text-xs font-medium text-slate-300">
                    成交單價（{market === "US" ? "USD" : "TWD"}）
                  </label>
                  <input
                    id="stock-price"
                    type="text"
                    value={price}
                    onChange={(e) => setPrice(e.target.value)}
                    placeholder={market === "US" ? "例：135.50" : "例：980"}
                    required
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
                  />
                </div>
              </div>

              <div className="grid grid-cols-3 gap-2.5">
                <div className="space-y-1">
                  <label htmlFor="stock-fee" className="block text-xs font-medium text-slate-300">
                    手續費 (Fee)
                  </label>
                  <input
                    id="stock-fee"
                    type="text"
                    value={fee}
                    onChange={(e) => setFee(e.target.value)}
                    placeholder="0"
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
                  />
                </div>
                <div className="space-y-1">
                  <label htmlFor="stock-tax" className="block text-xs font-medium text-slate-300">
                    證交稅 (Tax)
                  </label>
                  <input
                    id="stock-tax"
                    type="text"
                    value={tax}
                    onChange={(e) => setTax(e.target.value)}
                    placeholder="0"
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
                  />
                </div>
                <div className="space-y-1">
                  <label htmlFor="stock-date" className="block text-xs font-medium text-slate-300">
                    交易日期
                  </label>
                  <input
                    id="stock-date"
                    type="date"
                    value={txDate}
                    onChange={(e) => setTxDate(e.target.value)}
                    required
                    className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
                  />
                </div>
              </div>

              <div className="space-y-1">
                <label htmlFor="stock-note" className="block text-xs font-medium text-slate-300">
                  備註（選填）
                </label>
                <input
                  id="stock-note"
                  type="text"
                  value={note}
                  onChange={(e) => setNote(e.target.value)}
                  placeholder="例：定期定額、法說會後加碼"
                  className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
                />
              </div>

              <button
                type="submit"
                disabled={createTradeMut.isPending}
                className="w-full rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
              >
                {createTradeMut.isPending ? "儲存中..." : "儲存交易"}
              </button>
            </form>
          </div>
        </div>
      )}
    </section>
  );
}

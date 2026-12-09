"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Sparkles, Trash2 } from "lucide-react";
import { useCopilot } from "@/components/providers/copilot-provider";
import { MoneyAmount, formatMoneyValue } from "@/components/ui/money-amount";
import { stocksApi } from "@/lib/stocks";

export default function StockDetailPage() {
  const params = useParams<{ symbol: string }>();
  const symbol = decodeURIComponent(params.symbol ?? "");
  const qc = useQueryClient();
  const { openWithPrompt } = useCopilot();

  const detailQuery = useQuery({
    queryKey: ["stocks", "detail", symbol],
    queryFn: () => stocksApi.getHoldingDetail(symbol),
    enabled: Boolean(symbol),
  });

  const deleteMut = useMutation({
    mutationFn: stocksApi.deleteTransaction,
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["stocks"] }),
  });

  const h = detailQuery.data?.holding;

  return (
    <section className="mx-auto max-w-5xl space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <Link href="/stocks" className="inline-flex items-center gap-1 text-xs text-slate-400 hover:text-amber-300">
            <ArrowLeft className="h-3.5 w-3.5" />
            返回投資組合
          </Link>
          <h1 className="mt-1 text-2xl font-semibold text-slate-50">
            {symbol} {h?.name && h.name !== symbol ? `· ${h.name}` : ""}
          </h1>
        </div>
        <button
          type="button"
          onClick={() =>
            openWithPrompt(
              `請先呼叫 get_holding_detail 查詢我對 ${symbol} 的持股成本與損益，再結合最新公開財報與新聞動態整理一份結構化個股情報簡報（含持倉概況、近期營運與新聞重點、主要風險與參考來源），最後附上投資免責聲明。`,
              { enableGoogleSearch: true }
            )
          }
          className="inline-flex items-center gap-1.5 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs font-semibold text-amber-300 hover:bg-amber-500/20"
        >
          <Sparkles className="h-3.5 w-3.5" />
          ✨ AI 個股情報與財報簡報
        </button>
      </header>

      {h && (
        <div className="grid gap-4 sm:grid-cols-4">
          <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
            <p className="text-xs text-slate-400">持有股數</p>
            <p className="mt-1 font-mono text-lg font-semibold text-slate-100">{Number(h.held_shares)}</p>
          </div>
          <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
            <p className="text-xs text-slate-400">平均成本</p>
            <p className="mt-1 text-lg font-semibold text-amber-300">
              <MoneyAmount value={h.avg_cost} currency={h.currency} precision="unit" />
            </p>
          </div>
          <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
            <p className="text-xs text-slate-400">已實現損益</p>
            <p className="mt-1 text-lg font-semibold text-emerald-400">
              <MoneyAmount value={h.realized_pnl} currency={h.currency} />
            </p>
          </div>
          <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
            <p className="text-xs text-slate-400">累積現金股利</p>
            <p className="mt-1 text-lg font-semibold text-sky-300">
              <MoneyAmount value={h.total_dividends} currency={h.currency} />
            </p>
          </div>
        </div>
      )}

      <div className="overflow-x-auto rounded-xl border border-slate-800 bg-[#111827]">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-slate-800 text-xs text-slate-400">
            <tr>
              <th className="px-4 py-3">日期</th>
              <th className="px-4 py-3">動作</th>
              <th className="px-4 py-3 text-right">股數</th>
              <th className="px-4 py-3 text-right">單價</th>
              <th className="px-4 py-3 text-right">手續費 / 稅</th>
              <th className="px-4 py-3 text-right">總金額</th>
              <th className="px-4 py-3 text-right">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-800">
            {detailQuery.data?.transactions.map((tx) => (
              <tr key={tx.id}>
                <td className="px-4 py-3 font-mono text-xs text-slate-400">{tx.tx_date}</td>
                <td className="px-4 py-3 font-medium text-slate-200">{tx.action}</td>
                <td className="px-4 py-3 text-right font-mono text-slate-200">{Number(tx.shares)}</td>
                <td className="px-4 py-3 text-right font-mono text-slate-200">
                  {formatMoneyValue(tx.price, tx.currency, "unit")}
                </td>
                <td className="px-4 py-3 text-right font-mono text-xs text-slate-400">
                  {formatMoneyValue(tx.fee, tx.currency)} / {formatMoneyValue(tx.tax, tx.currency)}
                </td>
                <td className="px-4 py-3 text-right">
                  <MoneyAmount value={tx.total_amount} currency={tx.currency} className="text-slate-100" />
                </td>
                <td className="px-4 py-3 text-right">
                  <button
                    type="button"
                    onClick={() => deleteMut.mutate(tx.id)}
                    aria-label="刪除交易"
                    className="inline-flex items-center gap-1 rounded-md border border-rose-500/30 bg-rose-500/10 px-2.5 py-1 text-xs text-rose-300 hover:bg-rose-500/20"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                    刪除
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

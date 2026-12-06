"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Trash2 } from "lucide-react";
import { MoneyAmount } from "@/components/ui/money-amount";
import { stocksApi } from "@/lib/stocks";

export default function StockDetailPage() {
  const params = useParams<{ symbol: string }>();
  const symbol = decodeURIComponent(params.symbol ?? "");
  const qc = useQueryClient();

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
      <header>
        <Link href="/stocks" className="inline-flex items-center gap-1 text-xs text-slate-400 hover:text-amber-300">
          <ArrowLeft className="h-3.5 w-3.5" />
          返回投資組合
        </Link>
        <h1 className="mt-1 text-2xl font-semibold text-slate-50">
          {symbol} {h?.name && h.name !== symbol ? `· ${h.name}` : ""}
        </h1>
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
              <MoneyAmount value={h.avg_cost} currency={h.currency} />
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
                <td className="px-4 py-3 text-right font-mono text-slate-200">{tx.price}</td>
                <td className="px-4 py-3 text-right font-mono text-xs text-slate-400">
                  {tx.fee} / {tx.tax}
                </td>
                <td className="px-4 py-3 text-right">
                  <MoneyAmount value={tx.total_amount} currency={tx.currency} className="text-slate-100" />
                </td>
                <td className="px-4 py-3 text-right">
                  <button
                    type="button"
                    onClick={() => deleteMut.mutate(tx.id)}
                    aria-label="刪除交易"
                    className="text-slate-500 hover:text-rose-400"
                  >
                    <Trash2 className="h-4 w-4" />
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

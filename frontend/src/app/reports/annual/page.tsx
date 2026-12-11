"use client";

import Link from "next/link";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, CalendarRange, Plane, TrendingUp } from "lucide-react";
import { AnnualCashflowChart } from "@/components/charts/annual-cashflow-chart";
import { MoneyAmount } from "@/components/ui/money-amount";
import { Select } from "@/components/ui/select";
import { wealthApi } from "@/lib/wealth";
import { cn } from "@/lib/utils";

const currentYear = new Date().getFullYear();
const YEAR_OPTIONS = Array.from({ length: 5 }, (_, i) => {
  const y = currentYear + 1 - i;
  return { value: String(y), label: `${y} 年度` };
});

export default function AnnualReportPage() {
  const [year, setYear] = useState(currentYear);

  const reportQuery = useQuery({
    queryKey: ["reports", "annual", year],
    queryFn: () => wealthApi.getAnnualReport(year),
  });

  const data = reportQuery.data;
  const currency = data?.base_currency ?? "TWD";
  const netNum = data ? Number(data.net_savings) : 0;

  return (
    <section className="mx-auto max-w-6xl space-y-6">
      <header className="space-y-2">
        <Link href="/" className="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-amber-300">
          <ArrowLeft className="h-3.5 w-3.5" />
          返回總淨資產儀表板
        </Link>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="flex items-center gap-2 text-2xl font-semibold text-slate-50">
              <CalendarRange className="h-6 w-6 text-amber-400" />
              {year} 年度財務回顧報表
            </h1>
            <p className="text-sm text-slate-400">
              彙整全年度總收支、儲蓄率走勢、類別花費排行、旅遊分帳真實支出與股票年度交易／股息表現。
            </p>
          </div>
          <Select
            value={String(year)}
            onChange={(v) => setYear(Number(v))}
            ariaLabel="選擇年度"
            className="w-36"
            options={YEAR_OPTIONS}
          />
        </div>
      </header>

      {/* 4 Annual KPI Cards */}
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">年度總收入（不含轉帳）</p>
          <p className="mt-1 text-xl font-semibold text-emerald-400">
            <MoneyAmount value={data?.total_income ?? "0"} currency={currency} />
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">年度總支出（不含轉帳）</p>
          <p className="mt-1 text-xl font-semibold text-rose-400">
            <MoneyAmount value={data?.total_expense ?? "0"} currency={currency} />
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">年度淨儲蓄</p>
          <p className={cn("mt-1 text-xl font-semibold", netNum >= 0 ? "text-amber-300" : "text-rose-400")}>
            <MoneyAmount value={data?.net_savings ?? "0"} currency={currency} />
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">年度平均儲蓄率</p>
          <p className="mt-1 font-mono text-xl font-semibold text-sky-300">
            {data?.savings_rate_percent ? `${data.savings_rate_percent}%` : "—"}
          </p>
        </div>
      </div>

      {/* Monthly Cashflow Trend Chart */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-3">
        <h2 className="text-base font-semibold text-slate-100">12 個月收支與淨儲蓄走勢</h2>
        {data ? (
          <AnnualCashflowChart monthly={data.monthly} currency={currency} />
        ) : (
          <p className="py-12 text-center text-sm text-slate-400">載入年度圖表中...</p>
        )}
      </div>

      {/* Trips + Stocks Annual Cards + Top Categories */}
      <div className="grid gap-6 lg:grid-cols-2">
        {/* Top Categories */}
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
          <h2 className="text-base font-semibold text-slate-100">年度支出類別排行 (Top 8)</h2>
          {data?.top_categories.length ? (
            <ul className="space-y-3">
              {data.top_categories.map((cat) => (
                <li key={cat.category_name} className="space-y-1 text-xs">
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-medium text-slate-200">
                      {cat.category_name} <span className="text-slate-500">({cat.tx_count} 筆)</span>
                    </span>
                    <span className="font-mono text-slate-200">
                      <MoneyAmount value={cat.amount} currency={currency} /> ({cat.ratio_percent}%)
                    </span>
                  </div>
                  <div className="h-2 overflow-hidden rounded-full bg-slate-800">
                    <div
                      className="h-full rounded-full bg-amber-500"
                      style={{ width: `${Math.min(100, Number(cat.ratio_percent))}%` }}
                    />
                  </div>
                </li>
              ))}
            </ul>
          ) : (
            <p className="py-6 text-center text-sm text-slate-400">該年度尚無支出類別資料。</p>
          )}
        </div>

        {/* Trips & Stocks Annual Highlights */}
        <div className="space-y-4">
          <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-3">
            <div className="flex items-center justify-between">
              <h2 className="flex items-center gap-2 text-base font-semibold text-slate-100">
                <Plane className="h-4 w-4 text-amber-400" />
                年度旅遊分帳摘要
              </h2>
              <Link href="/trips" className="text-xs text-amber-300 hover:underline">
                前往旅遊列表 →
              </Link>
            </div>
            <div className="grid grid-cols-3 gap-3 rounded-lg bg-slate-950/70 p-3 text-xs">
              <div>
                <p className="text-slate-400">旅遊次數</p>
                <p className="mt-1 font-mono text-base font-semibold text-slate-100">{data?.trips.trip_count ?? 0} 趟</p>
              </div>
              <div>
                <p className="text-slate-400">我的真實花費</p>
                <p className="mt-1 text-sm font-semibold text-amber-300">
                  <MoneyAmount value={data?.trips.total_my_share ?? "0"} currency={currency} />
                </p>
              </div>
              <div>
                <p className="text-slate-400">群組總消費</p>
                <p className="mt-1 text-sm font-semibold text-slate-200">
                  <MoneyAmount value={data?.trips.total_group_spend ?? "0"} currency={currency} />
                </p>
              </div>
            </div>
          </div>

          <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-3">
            <div className="flex items-center justify-between">
              <h2 className="flex items-center gap-2 text-base font-semibold text-slate-100">
                <TrendingUp className="h-4 w-4 text-emerald-400" />
                年度股票交易與股息摘要
              </h2>
              <Link href="/stocks" className="text-xs text-amber-300 hover:underline">
                前往投資組合 →
              </Link>
            </div>
            <div className="grid grid-cols-2 gap-3 rounded-lg bg-slate-950/70 p-3 text-xs sm:grid-cols-4">
              <div>
                <p className="text-slate-400">交易筆數</p>
                <p className="mt-1 font-mono text-base font-semibold text-slate-100">{data?.stocks.trade_count ?? 0} 筆</p>
              </div>
              <div>
                <p className="text-slate-400">買進總額</p>
                <p className="mt-1 text-sm font-semibold text-slate-200">
                  <MoneyAmount value={data?.stocks.buy_total ?? "0"} currency={currency} />
                </p>
              </div>
              <div>
                <p className="text-slate-400">賣出總額</p>
                <p className="mt-1 text-sm font-semibold text-slate-200">
                  <MoneyAmount value={data?.stocks.sell_total ?? "0"} currency={currency} />
                </p>
              </div>
              <div>
                <p className="text-slate-400">現金股利總計</p>
                <p className="mt-1 text-sm font-semibold text-emerald-400">
                  <MoneyAmount value={data?.stocks.dividend_total ?? "0"} currency={currency} />
                </p>
              </div>
            </div>
          </div>
        </div>
      </div>

      {/* 12-Month Breakdown Table */}
      <div className="overflow-x-auto rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-3">
        <h2 className="text-base font-semibold text-slate-100">逐月收支明細表</h2>
        <table className="w-full text-left text-xs">
          <thead className="border-b border-slate-800 text-slate-400">
            <tr>
              <th className="py-2 pr-3">月份</th>
              <th className="py-2 px-3 text-right">收入</th>
              <th className="py-2 px-3 text-right">支出</th>
              <th className="py-2 px-3 text-right">淨儲蓄</th>
              <th className="py-2 pl-3 text-right">儲蓄率</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-800/70">
            {data?.monthly.map((m) => {
              const mNet = Number(m.net_savings);
              return (
                <tr key={m.year_month} className="hover:bg-slate-900/40">
                  <td className="py-2 pr-3 font-mono text-slate-300">{m.year_month}</td>
                  <td className="py-2 px-3 text-right text-emerald-300">
                    <MoneyAmount value={m.income} currency={currency} />
                  </td>
                  <td className="py-2 px-3 text-right text-rose-300">
                    <MoneyAmount value={m.expense} currency={currency} />
                  </td>
                  <td className={cn("py-2 px-3 text-right font-semibold", mNet >= 0 ? "text-amber-300" : "text-rose-400")}>
                    <MoneyAmount value={m.net_savings} currency={currency} />
                  </td>
                  <td className="py-2 pl-3 text-right font-mono text-slate-300">
                    {m.savings_rate_percent ? `${m.savings_rate_percent}%` : "—"}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </section>
  );
}

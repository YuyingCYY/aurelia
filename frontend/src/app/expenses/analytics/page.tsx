"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import type * as echarts from "echarts";
import { ArrowLeft, Sparkles } from "lucide-react";
import { EChart } from "@/components/charts/echart";
import { useCopilot } from "@/components/providers/copilot-provider";
import { MoneyAmount } from "@/components/ui/money-amount";
import { analyticsApi, resolveTimePresetRange, type TimePreset } from "@/lib/analytics";
import { cn } from "@/lib/utils";

const presetButtons: Array<{ key: TimePreset; label: string }> = [
  { key: "this_month", label: "本月" },
  { key: "last_month", label: "上月" },
  { key: "last_3_months", label: "近 3 個月" },
  { key: "this_year", label: "今年" },
  { key: "custom", label: "自訂區間" },
];

export default function ExpenseAnalyticsPage() {
  const { openWithPrompt } = useCopilot();
  const initialRange = useMemo(() => resolveTimePresetRange("this_month"), []);
  const [preset, setPreset] = useState<TimePreset>("this_month");
  const [startDate, setStartDate] = useState(initialRange.start_date);
  const [endDate, setEndDate] = useState(initialRange.end_date);

  const handlePresetChange = (next: TimePreset) => {
    setPreset(next);
    if (next !== "custom") {
      const range = resolveTimePresetRange(next);
      setStartDate(range.start_date);
      setEndDate(range.end_date);
    }
  };

  const query = useQuery({
    queryKey: ["analytics", "expenses", startDate, endDate],
    queryFn: () => analyticsApi.getExpenses({ start_date: startDate, end_date: endDate }),
    enabled: Boolean(startDate && endDate && startDate <= endDate),
  });

  const data = query.data;

  const pieOption = useMemo<echarts.EChartsOption>(() => {
    const items = data?.by_category ?? [];
    return {
      tooltip: { trigger: "item", formatter: "{b}: {c} ({d}%)" },
      legend: { bottom: 0, textStyle: { color: "#94a3b8", fontSize: 11 } },
      series: [
        {
          name: "支出類別",
          type: "pie",
          radius: ["45%", "72%"],
          center: ["50%", "44%"],
          label: { show: false },
          data: items.map((c) => ({
            name: c.category_name,
            value: Number(c.amount),
            itemStyle: { color: c.color },
          })),
        },
      ],
    };
  }, [data]);

  const trendOption = useMemo<echarts.EChartsOption>(() => {
    const points = data?.trend ?? [];
    return {
      tooltip: { trigger: "axis" },
      grid: { left: 48, right: 16, top: 20, bottom: 32 },
      xAxis: {
        type: "category",
        data: points.map((p) => p.bucket),
        axisLabel: { color: "#94a3b8", fontSize: 11 },
      },
      yAxis: {
        type: "value",
        splitLine: { lineStyle: { color: "#1e293b" } },
        axisLabel: { color: "#94a3b8", fontSize: 11 },
      },
      series: [
        {
          name: "花費金額",
          type: "line",
          smooth: true,
          data: points.map((p) => Number(p.amount)),
          lineStyle: { color: "#f59e0b", width: 2 },
          itemStyle: { color: "#f59e0b" },
          areaStyle: { color: "rgba(245, 158, 11, 0.15)" },
        },
      ],
    };
  }, [data]);

  const tagBarOption = useMemo<echarts.EChartsOption>(() => {
    const tags = data?.by_tag ?? [];
    return {
      tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
      grid: { left: 84, right: 20, top: 12, bottom: 24 },
      xAxis: {
        type: "value",
        splitLine: { lineStyle: { color: "#1e293b" } },
        axisLabel: { color: "#94a3b8", fontSize: 11 },
      },
      yAxis: {
        type: "category",
        inverse: true,
        data: tags.map((t) => `#${t.tag_name}`),
        axisLabel: { color: "#cbd5e1", fontSize: 11 },
      },
      series: [
        {
          name: "標籤花費",
          type: "bar",
          data: tags.map((t) => ({
            value: Number(t.amount),
            itemStyle: { color: t.color || "#eab308", borderRadius: [0, 4, 4, 0] },
          })),
        },
      ],
    };
  }, [data]);

  return (
    <section className="mx-auto max-w-5xl space-y-6">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <Link href="/expenses" className="inline-flex items-center gap-1 text-xs text-slate-400 hover:text-amber-300">
            <ArrowLeft className="h-3.5 w-3.5" />
            返回每日花費清單
          </Link>
          <h1 className="mt-1 text-2xl font-semibold text-slate-50">多維度花費視覺化分析</h1>
        </div>
        <button
          type="button"
          onClick={() =>
            openWithPrompt(
              `請呼叫 get_expense_analytics 與 get_cashflow_overview 分析我在 ${startDate.slice(0, 7)} 的花費結構、MoM 變化、Top 標籤、固定開銷與預算執行情況，指出 2-3 個最值得優化的消費習慣並提供具體建議。`
            )
          }
          className="inline-flex items-center gap-1.5 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs font-semibold text-amber-300 hover:bg-amber-500/20"
        >
          <Sparkles className="h-3.5 w-3.5" />
          ✨ AI 診斷本月花費習慣
        </button>
      </header>

      {/* Time Preset Switcher */}
      <div className="flex flex-wrap items-center gap-2 rounded-xl border border-slate-800 bg-[#111827] p-4">
        {presetButtons.map((btn) => (
          <button
            key={btn.key}
            type="button"
            onClick={() => handlePresetChange(btn.key)}
            className={cn(
              "rounded-lg px-3 py-1.5 text-xs font-medium transition-colors",
              preset === btn.key
                ? "bg-amber-500 text-slate-950"
                : "bg-slate-900 text-slate-300 hover:bg-slate-800",
            )}
          >
            {btn.label}
          </button>
        ))}

        {preset === "custom" && (
          <div className="ml-auto flex items-center gap-2">
            <input
              type="date"
              value={startDate}
              onChange={(e) => setStartDate(e.target.value)}
              className="rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-slate-100"
            />
            <span className="text-xs text-slate-500">至</span>
            <input
              type="date"
              value={endDate}
              onChange={(e) => setEndDate(e.target.value)}
              className="rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-slate-100"
            />
          </div>
        )}
      </div>

      {/* KPI Summary */}
      <div className="grid gap-4 sm:grid-cols-3">
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">本期總支出</p>
          <p className="mt-1 text-xl font-semibold text-rose-400">
            <MoneyAmount value={data?.total_expense ?? "0.0000"} />
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">前一期總支出</p>
          <p className="mt-1 text-xl font-semibold text-slate-200">
            <MoneyAmount value={data?.prev_total_expense ?? "0.0000"} />
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-4">
          <p className="text-xs text-slate-400">較前一期增減 (MoM)</p>
          <p className="mt-1 font-mono text-xl font-semibold text-amber-300">
            {data?.mom_change_percent != null ? `${Number(data.mom_change_percent) > 0 ? "+" : ""}${data.mom_change_percent}%` : "N/A"}
          </p>
        </div>
      </div>

      {/* Charts Grid */}
      <div className="grid gap-6 lg:grid-cols-2">
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-5">
          <h2 className="mb-2 text-sm font-semibold text-slate-100">各類別花費佔比</h2>
          {data?.by_category.length ? (
            <EChart option={pieOption} />
          ) : (
            <p className="py-20 text-center text-xs text-slate-400">此區間尚無花費資料</p>
          )}
        </div>

        <div className="rounded-xl border border-slate-800 bg-[#111827] p-5">
          <h2 className="mb-2 text-sm font-semibold text-slate-100">
            花費趨勢（{data?.period.granularity === "MONTHLY" ? "按月" : "按日"}）
          </h2>
          {data?.trend.length ? (
            <EChart option={trendOption} />
          ) : (
            <p className="py-20 text-center text-xs text-slate-400">此區間尚無趨勢資料</p>
          )}
        </div>
      </div>

      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5">
        <h2 className="mb-2 text-sm font-semibold text-slate-100">Top 10 標籤花費排行</h2>
        {data?.by_tag.length ? (
          <EChart option={tagBarOption} className="h-64 w-full" />
        ) : (
          <p className="py-12 text-center text-xs text-slate-400">此區間尚無標記標籤的花費紀錄</p>
        )}
      </div>
    </section>
  );
}

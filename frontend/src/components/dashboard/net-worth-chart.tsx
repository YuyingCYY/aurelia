"use client";

import { useEffect, useRef } from "react";
import * as echarts from "echarts";
import { usePrivacyBlur } from "@/components/providers/privacy-blur-provider";
import type { NetWorthSnapshotItem } from "@/lib/wealth";

interface NetWorthChartProps {
  history: NetWorthSnapshotItem[];
  baseCurrency: string;
}

export function NetWorthChart({ history, baseCurrency }: NetWorthChartProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const { isBlurred } = usePrivacyBlur();

  useEffect(() => {
    const el = containerRef.current;
    if (!el || history.length === 0) return;

    const chart = echarts.init(el);
    const dates = history.map((h) => h.snapshot_date);
    const netWorthSeries = history.map((h) => Number(h.net_worth));
    const cashSeries = history.map((h) => Number(h.cash_total));
    const stockSeries = history.map((h) => Number(h.stock_market_value));
    const liabSeries = history.map((h) => Number(h.liabilities_total));

    chart.setOption({
      backgroundColor: "transparent",
      tooltip: {
        trigger: "axis",
        backgroundColor: "#0f172a",
        borderColor: "#334155",
        textStyle: { color: "#f8fafc", fontSize: 12 },
      },
      legend: {
        bottom: 0,
        textStyle: { color: "#94a3b8", fontSize: 11 },
      },
      grid: { left: 16, right: 16, top: 20, bottom: 38, containLabel: true },
      xAxis: {
        type: "category",
        data: dates,
        axisLine: { lineStyle: { color: "#334155" } },
        axisLabel: { color: "#94a3b8", fontSize: 11 },
      },
      yAxis: {
        type: "value",
        name: baseCurrency,
        nameTextStyle: { color: "#64748b", fontSize: 11 },
        splitLine: { lineStyle: { color: "#1e293b" } },
        axisLabel: { color: "#94a3b8", fontSize: 11 },
      },
      series: [
        {
          name: "總淨資產",
          type: "line",
          smooth: true,
          data: netWorthSeries,
          lineStyle: { color: "#f59e0b", width: 2.5 },
          itemStyle: { color: "#f59e0b" },
          areaStyle: {
            color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
              { offset: 0, color: "rgba(245, 158, 11, 0.25)" },
              { offset: 1, color: "rgba(245, 158, 11, 0.0)" },
            ]),
          },
        },
        {
          name: "現金與帳戶",
          type: "line",
          smooth: true,
          data: cashSeries,
          lineStyle: { color: "#38bdf8", width: 1.5, type: "dashed" },
          itemStyle: { color: "#38bdf8" },
        },
        {
          name: "股票市值",
          type: "line",
          smooth: true,
          data: stockSeries,
          lineStyle: { color: "#10b981", width: 1.5, type: "dashed" },
          itemStyle: { color: "#10b981" },
        },
        {
          name: "負債總計",
          type: "line",
          smooth: true,
          data: liabSeries,
          lineStyle: { color: "#f43f5e", width: 1.5, type: "dotted" },
          itemStyle: { color: "#f43f5e" },
        },
      ],
    });

    const onResize = () => chart.resize();
    window.addEventListener("resize", onResize);
    return () => {
      window.removeEventListener("resize", onResize);
      chart.dispose();
    };
  }, [history, baseCurrency]);

  if (history.length === 0) {
    return (
      <div className="flex h-64 items-center justify-center rounded-lg border border-dashed border-slate-800 text-sm text-slate-400">
        尚無歷史快照資料。點擊右上角「立即產生今日快照」或等待每日 08:00 自動排程記錄。
      </div>
    );
  }

  return (
    <div
      ref={containerRef}
      className={`h-72 w-full transition ${isBlurred ? "blur-md select-none" : ""}`}
      aria-label="歷史總淨資產趨勢圖"
    />
  );
}

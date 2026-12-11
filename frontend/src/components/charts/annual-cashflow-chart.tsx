"use client";

import { useEffect, useRef } from "react";
import * as echarts from "echarts";
import { usePrivacyBlur } from "@/components/providers/privacy-blur-provider";
import type { AnnualMonthPoint } from "@/lib/wealth";

interface Props {
  monthly: AnnualMonthPoint[];
  currency: string;
}

export function AnnualCashflowChart({ monthly, currency }: Props) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const { isBlurred } = usePrivacyBlur();

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;

    const chart = echarts.init(el);
    chart.setOption({
      backgroundColor: "transparent",
      tooltip: {
        trigger: "axis",
        backgroundColor: "#0f172a",
        borderColor: "#334155",
        textStyle: { color: "#f8fafc", fontSize: 12 },
        formatter: isBlurred ? () => "隱私模式已啟用" : undefined,
      },
      legend: {
        data: ["月收入", "月支出", "月淨儲蓄"],
        textStyle: { color: "#cbd5e1", fontSize: 12 },
        top: 0,
      },
      grid: { left: 16, right: 16, top: 38, bottom: 24, containLabel: true },
      xAxis: {
        type: "category",
        data: monthly.map((m) => `${m.month}月`),
        axisLine: { lineStyle: { color: "#334155" } },
        axisLabel: { color: "#94a3b8", fontSize: 11 },
      },
      yAxis: {
        type: "value",
        name: currency,
        nameTextStyle: { color: "#64748b", fontSize: 11 },
        splitLine: { lineStyle: { color: "#1e293b" } },
        axisLabel: {
          color: "#94a3b8",
          fontSize: 11,
          formatter: isBlurred ? () => "•••" : undefined,
        },
      },
      series: [
        {
          name: "月收入",
          type: "bar",
          data: monthly.map((m) => Number(m.income)),
          itemStyle: { color: "#10b981", borderRadius: [4, 4, 0, 0] },
          barMaxWidth: 16,
        },
        {
          name: "月支出",
          type: "bar",
          data: monthly.map((m) => Number(m.expense)),
          itemStyle: { color: "#f43f5e", borderRadius: [4, 4, 0, 0] },
          barMaxWidth: 16,
        },
        {
          name: "月淨儲蓄",
          type: "line",
          smooth: true,
          data: monthly.map((m) => Number(m.net_savings)),
          lineStyle: { color: "#f59e0b", width: 2.5 },
          itemStyle: { color: "#f59e0b" },
        },
      ],
    });

    const onResize = () => chart.resize();
    window.addEventListener("resize", onResize);
    return () => {
      window.removeEventListener("resize", onResize);
      chart.dispose();
    };
  }, [monthly, currency, isBlurred]);

  return <div ref={containerRef} className="h-72 w-full" />;
}

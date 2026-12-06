import { authFetch } from "./auth";

export type TimePreset = "this_month" | "last_month" | "last_3_months" | "this_year" | "custom";

export interface ExpenseAnalyticsData {
  period: {
    start_date: string;
    end_date: string;
    prev_start_date: string;
    prev_end_date: string;
    granularity: "DAILY" | "MONTHLY";
  };
  total_expense: string;
  prev_total_expense: string;
  mom_change_percent: string | null;
  by_category: Array<{
    category_id?: string;
    category_name: string;
    color: string;
    amount: string;
    ratio_percent: string;
    tx_count: number;
  }>;
  by_tag: Array<{
    tag_id: string;
    tag_name: string;
    color: string;
    amount: string;
    tx_count: number;
  }>;
  trend: Array<{
    bucket: string;
    amount: string;
  }>;
}

function fmtDate(d: Date): string {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

export function resolveTimePresetRange(
  preset: Exclude<TimePreset, "custom">,
  refDate: Date = new Date(),
): { start_date: string; end_date: string } {
  const y = refDate.getFullYear();
  const m = refDate.getMonth();

  switch (preset) {
    case "this_month": {
      const start = new Date(y, m, 1);
      const end = new Date(y, m + 1, 0);
      return { start_date: fmtDate(start), end_date: fmtDate(end) };
    }
    case "last_month": {
      const start = new Date(y, m - 1, 1);
      const end = new Date(y, m, 0);
      return { start_date: fmtDate(start), end_date: fmtDate(end) };
    }
    case "last_3_months": {
      const start = new Date(y, m - 2, 1);
      const end = new Date(y, m + 1, 0);
      return { start_date: fmtDate(start), end_date: fmtDate(end) };
    }
    case "this_year": {
      const start = new Date(y, 0, 1);
      const end = new Date(y, 11, 31);
      return { start_date: fmtDate(start), end_date: fmtDate(end) };
    }
  }
}

export const analyticsApi = {
  getExpenses: (params: { start_date: string; end_date: string }) => {
    const qs = new URLSearchParams(params);
    return authFetch<ExpenseAnalyticsData>(`/analytics/expenses?${qs.toString()}`);
  },
};

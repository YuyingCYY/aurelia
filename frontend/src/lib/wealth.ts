import { z } from "zod";
import { authFetch } from "./auth";

export interface NetWorthSnapshotItem {
  snapshot_date: string;
  base_currency: string;
  cash_total: string;
  stock_market_value: string;
  stock_cost_basis: string;
  liabilities_total: string;
  net_worth: string;
}

export interface BudgetItem {
  id: string;
  category_id?: string;
  category_name: string;
  category_color: string;
  amount: string;
  currency: string;
  alert_threshold: number;
  spent_amount: string;
  remaining: string;
  usage_percent: string;
  status: "OK" | "WARNING" | "EXCEEDED";
}

export interface DashboardNetWorthData {
  year_month: string;
  current: NetWorthSnapshotItem;
  history: NetWorthSnapshotItem[];
  budgets: BudgetItem[];
  alerts: BudgetItem[];
}

export const upsertBudgetSchema = z.object({
  category_id: z.string().uuid().nullable().optional(),
  amount: z
    .string()
    .trim()
    .regex(/^\d+(\.\d{1,4})?$/, "預算金額需為正數（最多小數 4 位）")
    .refine((v) => Number(v) > 0, "預算金額必須大於 0"),
  currency: z
    .string()
    .trim()
    .length(3, "幣別需為 3 碼 ISO 代碼")
    .default("TWD"),
  alert_threshold: z.coerce
    .number()
    .int()
    .min(1, "預警門檻需介於 1% 到 100%")
    .max(100, "預警門檻需介於 1% 到 100%")
    .default(80),
});

export type UpsertBudgetPayload = z.infer<typeof upsertBudgetSchema>;

export const wealthApi = {
  getDashboard: (days = 30, yearMonth?: string) => {
    const qs = new URLSearchParams({ days: String(days) });
    if (yearMonth) qs.set("year_month", yearMonth);
    return authFetch<DashboardNetWorthData>(`/dashboard/net-worth?${qs.toString()}`);
  },
  takeSnapshotNow: () =>
    authFetch<NetWorthSnapshotItem>("/dashboard/net-worth/snapshot", {
      method: "POST",
    }),
  listBudgets: (yearMonth?: string) => {
    const qs = yearMonth ? `?year_month=${encodeURIComponent(yearMonth)}` : "";
    return authFetch<BudgetItem[]>(`/budgets${qs}`);
  },
  upsertBudget: (payload: UpsertBudgetPayload) =>
    authFetch<BudgetItem>("/budgets", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  deleteBudget: (id: string) =>
    authFetch<{ deleted: boolean }>(`/budgets/${id}`, {
      method: "DELETE",
    }),
};

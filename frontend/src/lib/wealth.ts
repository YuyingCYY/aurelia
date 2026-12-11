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

export type GoalCategory = "EMERGENCY_FUND" | "SAVINGS" | "HOUSE" | "RETIREMENT" | "TRAVEL" | "OTHER";

export interface FinancialGoalItem {
  id: string;
  name: string;
  category: GoalCategory;
  target_amount: string;
  current_amount: string;
  effective_current_amount: string;
  linked_account_id?: string;
  linked_account_name?: string;
  currency: string;
  target_date?: string;
  progress_percent: string;
  remaining_amount: string;
  status: "ACHIEVED" | "ON_TRACK" | "STALLED";
  estimated_months_to_goal: number | null;
  estimated_completion_month: string;
}

export interface GoalsOverviewData {
  avg_monthly_income: string;
  avg_monthly_expense: string;
  avg_monthly_savings: string;
  recommended_emergency_fund: string;
  emergency_fund_months: string;
  goals: FinancialGoalItem[];
}

export const upsertGoalSchema = z.object({
  name: z.string().trim().min(1, "請輸入目標名稱").max(120),
  category: z.enum(["EMERGENCY_FUND", "SAVINGS", "HOUSE", "RETIREMENT", "TRAVEL", "OTHER"]).default("SAVINGS"),
  target_amount: z
    .string()
    .trim()
    .regex(/^\d+(\.\d{1,4})?$/, "目標金額需為正數")
    .refine((v) => Number(v) > 0, "目標金額必須大於 0"),
  current_amount: z
    .string()
    .trim()
    .regex(/^(\d+(\.\d{1,4})?)?$/, "目前累積金額格式錯誤")
    .default("0"),
  linked_account_id: z.string().uuid().nullable().optional(),
  currency: z.string().trim().length(3).default("TWD"),
  target_date: z.string().optional(),
});

export type UpsertGoalPayload = z.infer<typeof upsertGoalSchema>;

export interface AnnualMonthPoint {
  year_month: string;
  month: number;
  income: string;
  expense: string;
  net_savings: string;
  savings_rate_percent: string | null;
}

export interface AnnualCategorySlice {
  category_name: string;
  amount: string;
  ratio_percent: string;
  tx_count: number;
}

export interface AnnualReportData {
  year: number;
  base_currency: string;
  total_income: string;
  total_expense: string;
  net_savings: string;
  savings_rate_percent: string | null;
  monthly: AnnualMonthPoint[];
  top_categories: AnnualCategorySlice[];
  trips: {
    trip_count: number;
    total_my_share: string;
    total_group_spend: string;
  };
  stocks: {
    trade_count: number;
    buy_total: string;
    sell_total: string;
    dividend_total: string;
  };
}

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
  listGoals: () => authFetch<GoalsOverviewData>("/goals"),
  createGoal: (payload: UpsertGoalPayload) =>
    authFetch<FinancialGoalItem>("/goals", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  updateGoal: (id: string, payload: UpsertGoalPayload) =>
    authFetch<FinancialGoalItem>(`/goals/${id}`, {
      method: "PUT",
      body: JSON.stringify(payload),
    }),
  deleteGoal: (id: string) =>
    authFetch<{ deleted: boolean }>(`/goals/${id}`, {
      method: "DELETE",
    }),
  getAnnualReport: (year: number) =>
    authFetch<AnnualReportData>(`/reports/annual?year=${year}`),
};

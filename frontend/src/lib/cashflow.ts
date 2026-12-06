import { z } from "zod";
import { authFetch } from "./auth";

export interface RecurringRuleItem {
  id: string;
  name: string;
  amount: string;
  currency: string;
  frequency: "MONTHLY" | "QUARTERLY" | "YEARLY";
  billing_day: number;
  start_date: string;
  end_date?: string;
  is_loan: boolean;
  total_installments?: number;
  paid_installments: number;
  remaining_installments: number;
  loan_progress_percent: string;
  principal_remaining?: string;
  interest_rate?: string;
  is_active: boolean;
}

export interface IncomeProfileItem {
  id: string;
  name: string;
  pay_type: "MONTHLY" | "ANNUAL";
  base_amount: string;
  annual_months: string;
  expected_monthly: string;
  pay_day: number;
  currency: string;
  is_active: boolean;
}

export interface IncomeAdjustment {
  label: string;
  amount: string;
}

export interface MonthlyIncomeItem {
  id?: string;
  income_profile_id: string;
  profile_name: string;
  currency: string;
  year_month: string;
  expected_amount: string;
  actual_amount: string;
  adjustments: IncomeAdjustment[];
  note: string;
  is_overridden: boolean;
}

export const createRecurringSchema = z.object({
  name: z.string().trim().min(1, "請輸入固定開銷名稱").max(100),
  amount: z.string().trim().regex(/^\d+(\.\d{1,4})?$/, "金額格式錯誤"),
  currency: z.string().trim().length(3),
  frequency: z.enum(["MONTHLY", "QUARTERLY", "YEARLY"]),
  billing_day: z.coerce.number().int().min(1).max(31),
  start_date: z.string().regex(/^\d{4}-\d{2}-\d{2}$/),
  is_loan: z.boolean().default(false),
  total_installments: z.coerce.number().int().positive().optional(),
  paid_installments: z.coerce.number().int().min(0).default(0),
  principal_remaining: z.string().trim().optional(),
  interest_rate: z.string().trim().optional(),
});

export const createIncomeProfileSchema = z.object({
  name: z.string().trim().min(1, "請輸入收入來源名稱").max(100),
  pay_type: z.enum(["MONTHLY", "ANNUAL"]),
  base_amount: z.string().trim().regex(/^\d+(\.\d{1,4})?$/, "金額格式錯誤"),
  annual_months: z.string().trim().regex(/^\d+(\.\d{1,2})?$/, "年薪月數格式錯誤"),
  pay_day: z.coerce.number().int().min(1).max(31),
  currency: z.string().trim().length(3),
});

export const cashflowApi = {
  listRecurring: () => authFetch<RecurringRuleItem[]>("/recurring"),
  createRecurring: (body: z.infer<typeof createRecurringSchema>) =>
    authFetch<RecurringRuleItem>("/recurring", { method: "POST", body: JSON.stringify(body) }),
  deleteRecurring: (id: string) => authFetch(`/recurring/${id}`, { method: "DELETE" }),

  listIncomeProfiles: () => authFetch<IncomeProfileItem[]>("/incomes/profiles"),
  createIncomeProfile: (body: z.infer<typeof createIncomeProfileSchema>) =>
    authFetch<IncomeProfileItem>("/incomes/profiles", { method: "POST", body: JSON.stringify(body) }),
  deleteIncomeProfile: (id: string) => authFetch(`/incomes/profiles/${id}`, { method: "DELETE" }),

  listMonthlyIncomes: (yearMonth: string) =>
    authFetch<MonthlyIncomeItem[]>(`/incomes/monthly?year_month=${yearMonth}`),
  overrideMonthlyIncome: (
    yearMonth: string,
    body: { income_profile_id: string; adjustments: IncomeAdjustment[]; note?: string },
  ) =>
    authFetch<MonthlyIncomeItem>(`/incomes/monthly/${yearMonth}`, {
      method: "PUT",
      body: JSON.stringify(body),
    }),
};

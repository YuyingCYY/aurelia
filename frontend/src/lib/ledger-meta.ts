import { z } from "zod";
import { authFetch } from "./auth";

export type AccountType = "CASH" | "BANK" | "CREDIT_CARD" | "BROKERAGE" | "LOAN";
export type CategoryType = "EXPENSE" | "INCOME";

export interface AccountItem {
  id: string;
  name: string;
  type: AccountType;
  currency: string;
  initial_balance: string;
  current_balance: string;
  is_archived: boolean;
  created_at: string;
}

export interface CategoryItem {
  id: string;
  name: string;
  type: CategoryType;
  icon: string;
  color: string;
  is_system: boolean;
  sort_order: number;
}

export interface TagItem {
  id: string;
  name: string;
  color: string;
}

export const createAccountSchema = z.object({
  name: z.string().trim().min(1, "請輸入帳戶名稱").max(100),
  type: z.enum(["CASH", "BANK", "CREDIT_CARD", "BROKERAGE", "LOAN"]),
  currency: z.string().trim().length(3, "幣別須為 3 碼 ISO 代碼"),
  initial_balance: z
    .string()
    .trim()
    .regex(/^-?\d+(\.\d{1,4})?$/, "期初餘額格式錯誤（最多 4 位小數）"),
});

export const createCategorySchema = z.object({
  name: z.string().trim().min(1, "請輸入類別名稱").max(50),
  type: z.enum(["EXPENSE", "INCOME"]),
  color: z.string().trim().optional(),
});

export const createTagSchema = z.object({
  name: z.string().trim().min(1, "請輸入標籤名稱").max(50),
  color: z.string().trim().optional(),
});

export const ledgerMetaApi = {
  listAccounts: (includeArchived = false) =>
    authFetch<AccountItem[]>(`/accounts?include_archived=${includeArchived}`),
  createAccount: (body: z.infer<typeof createAccountSchema>) =>
    authFetch<AccountItem>("/accounts", { method: "POST", body: JSON.stringify(body) }),
  updateAccount: (
    id: string,
    body: z.infer<typeof createAccountSchema> & { is_archived: boolean },
  ) => authFetch<AccountItem>(`/accounts/${id}`, { method: "PUT", body: JSON.stringify(body) }),
  deleteAccount: (id: string) => authFetch(`/accounts/${id}`, { method: "DELETE" }),

  listCategories: (type?: CategoryType) =>
    authFetch<CategoryItem[]>(type ? `/categories?type=${type}` : "/categories"),
  createCategory: (body: z.infer<typeof createCategorySchema>) =>
    authFetch<CategoryItem>("/categories", { method: "POST", body: JSON.stringify(body) }),
  deleteCategory: (id: string) => authFetch(`/categories/${id}`, { method: "DELETE" }),

  listTags: () => authFetch<TagItem[]>("/tags"),
  createTag: (body: z.infer<typeof createTagSchema>) =>
    authFetch<TagItem>("/tags", { method: "POST", body: JSON.stringify(body) }),
  deleteTag: (id: string) => authFetch(`/tags/${id}`, { method: "DELETE" }),
};

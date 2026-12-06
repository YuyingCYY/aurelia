import { z } from "zod";
import { authFetch } from "./auth";
import type { TagItem } from "./ledger-meta";

export type TxType = "EXPENSE" | "INCOME" | "TRANSFER";

export interface TransactionItem {
  id: string;
  account_id?: string;
  to_account_id?: string;
  category_id?: string;
  type: TxType;
  amount: string;
  currency: string;
  exchange_rate: string;
  base_amount: string;
  tx_date: string;
  note: string;
  source: string;
  tags: TagItem[];
  created_at: string;
  updated_at: string;
}

export interface TransactionListData {
  items: TransactionItem[];
  summary: {
    total_expense: string;
    total_income: string;
    net_cashflow: string;
  };
}

export const upsertTransactionSchema = z
  .object({
    type: z.enum(["EXPENSE", "INCOME", "TRANSFER"]),
    amount: z
      .string()
      .trim()
      .regex(/^\d+(\.\d{1,4})?$/, "金額格式錯誤（須大於 0 且最多 4 位小數）")
      .refine((v) => Number(v) > 0, "金額必須大於 0"),
    currency: z.string().trim().length(3, "幣別須為 3 碼 ISO 代碼"),
    tx_date: z.string().regex(/^\d{4}-\d{2}-\d{2}$/, "日期格式須為 YYYY-MM-DD"),
    account_id: z.string().optional(),
    to_account_id: z.string().optional(),
    category_id: z.string().optional(),
    note: z.string().max(500).optional(),
    tag_ids: z.array(z.string()).default([]),
  })
  .superRefine((val, ctx) => {
    if (val.type === "TRANSFER") {
      if (!val.account_id || !val.to_account_id) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          message: "帳戶間轉帳必須選擇轉出與轉入帳戶",
          path: ["to_account_id"],
        });
      } else if (val.account_id === val.to_account_id) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          message: "轉出與轉入帳戶不可相同",
          path: ["to_account_id"],
        });
      }
    }
  });

export interface TxFilterParams {
  year_month?: string;
  type?: TxType | "";
  category_id?: string;
  tag_id?: string;
  q?: string;
  page?: number;
  page_size?: number;
}

export const transactionsApi = {
  list: (params: TxFilterParams) => {
    const qs = new URLSearchParams();
    if (params.year_month) qs.set("year_month", params.year_month);
    if (params.type) qs.set("type", params.type);
    if (params.category_id) qs.set("category_id", params.category_id);
    if (params.tag_id) qs.set("tag_id", params.tag_id);
    if (params.q) qs.set("q", params.q);
    if (params.page) qs.set("page", String(params.page));
    if (params.page_size) qs.set("page_size", String(params.page_size));
    const query = qs.toString();
    return authFetch<TransactionListData>(query ? `/transactions?${query}` : "/transactions");
  },
  create: (body: z.infer<typeof upsertTransactionSchema>) =>
    authFetch<TransactionItem>("/transactions", {
      method: "POST",
      body: JSON.stringify({
        ...body,
        account_id: body.account_id || undefined,
        to_account_id: body.type === "TRANSFER" ? body.to_account_id || undefined : undefined,
        category_id: body.type === "TRANSFER" ? undefined : body.category_id || undefined,
      }),
    }),
  delete: (id: string) => authFetch(`/transactions/${id}`, { method: "DELETE" }),
};

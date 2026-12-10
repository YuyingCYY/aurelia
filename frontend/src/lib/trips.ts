import { z } from "zod";
import { formatMoneyValue } from "@/components/ui/money-amount";
import { authFetch, getAccessToken } from "./auth";

const API_BASE = process.env.NEXT_PUBLIC_API_BASE_URL ?? "/api/v1";

export type TripStatus = "ACTIVE" | "SETTLED";
export type TripSplitMode = "EQUAL" | "EXACT";

export interface TripSummary {
  id: string;
  title: string;
  destination: string;
  start_date?: string;
  end_date?: string;
  base_currency: string;
  status: TripStatus;
  settled_at?: string;
  ledger_transaction_id?: string;
  note: string;
  participant_count: number;
  expense_count: number;
  total_expense: string;
  my_share: string;
  created_at: string;
}

export interface TripParticipant {
  id: string;
  name: string;
  is_me: boolean;
  sort_order: number;
}

export interface TripExpenseShare {
  participant_id: string;
  participant_name: string;
  share_amount: string;
}

export interface TripExpense {
  id: string;
  title: string;
  amount: string;
  currency: string;
  exchange_rate: string;
  base_amount: string;
  payer_id: string;
  payer_name: string;
  split_mode: TripSplitMode;
  tx_date: string;
  note: string;
  shares: TripExpenseShare[];
}

export interface ParticipantBalance {
  participant_id: string;
  name: string;
  is_me: boolean;
  total_paid: string;
  total_owed: string;
  net_balance: string;
}

export interface SettlementTransfer {
  from_participant_id: string;
  from_participant_name: string;
  to_participant_id: string;
  to_participant_name: string;
  amount: string;
  currency: string;
}

export interface SettlementPreview {
  base_currency: string;
  participant_count: number;
  expense_count: number;
  total_expense: string;
  my_share: string;
  my_paid: string;
  my_net_balance: string;
  balances: ParticipantBalance[];
  transfers: SettlementTransfer[];
}

export interface PersistedSettlement {
  id: string;
  from_participant_id: string;
  from_participant_name: string;
  to_participant_id: string;
  to_participant_name: string;
  amount: string;
  currency: string;
  is_paid: boolean;
  paid_at?: string;
}

export interface TripDetail {
  trip: TripSummary;
  participants: TripParticipant[];
  expenses: TripExpense[];
  preview: SettlementPreview;
  settlements: PersistedSettlement[];
}

export const createTripSchema = z.object({
  title: z.string().trim().min(1, "請輸入旅程標題"),
  destination: z.string().trim().optional(),
  start_date: z.string().optional(),
  end_date: z.string().optional(),
  base_currency: z.string().trim().length(3, "幣別需為 3 碼代碼"),
  note: z.string().optional(),
});

export function formatLineSettlementSummary(detail: TripDetail): string {
  const { trip, preview, settlements } = detail;
  const cur = trip.base_currency;
  const headerDest = trip.destination ? `（${trip.destination}）` : "";
  const lines: string[] = [
    `✈️ ${trip.title}${headerDest} 分帳結算明細`,
    `總花費：${cur} ${formatMoneyValue(preview.total_expense, cur)}（共 ${preview.participant_count} 人、${preview.expense_count} 筆消費）`,
    "",
    "📊 各人統計：",
  ];

  for (const b of preview.balances) {
    const netNum = Number(b.net_balance);
    const netLabel =
      netNum > 0
        ? `應收 ${cur} ${formatMoneyValue(b.net_balance, cur)}`
        : netNum < 0
          ? `應付 ${cur} ${formatMoneyValue(b.net_balance.replace(/^-/, ""), cur)}`
          : "已結清";
    lines.push(
      `• ${b.name}：已墊 ${formatMoneyValue(b.total_paid, cur)} / 應攤 ${formatMoneyValue(b.total_owed, cur)}（${netLabel}）`,
    );
  }

  lines.push("", "💸 最少轉帳結算方式：");
  const activeTransfers =
    trip.status === "SETTLED" && settlements.length > 0
      ? settlements.map((s) => ({
          from: s.from_participant_name,
          to: s.to_participant_name,
          amount: s.amount,
          currency: s.currency,
          paid: s.is_paid,
        }))
      : preview.transfers.map((t) => ({
          from: t.from_participant_name,
          to: t.to_participant_name,
          amount: t.amount,
          currency: t.currency,
          paid: false,
        }));

  if (activeTransfers.length === 0) {
    lines.push("• 大家收支剛好平衡，無需額外轉帳！");
  } else {
    for (const tr of activeTransfers) {
      const statusSuffix = tr.paid ? " [已轉帳]" : "";
      lines.push(`• ${tr.from} → ${tr.to}：${tr.currency} ${formatMoneyValue(tr.amount, tr.currency)}${statusSuffix}`);
    }
  }

  return lines.join("\n");
}

export const tripsApi = {
  list: () => authFetch<TripSummary[]>("/trips"),
  get: (id: string) => authFetch<TripDetail>(`/trips/${id}`),
  create: (payload: {
    title: string;
    destination?: string;
    start_date?: string;
    end_date?: string;
    base_currency?: string;
    note?: string;
    participants: Array<{ name: string; is_me?: boolean }>;
  }) =>
    authFetch<TripDetail>("/trips", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  delete: (id: string) =>
    authFetch<{ deleted: boolean }>(`/trips/${id}`, {
      method: "DELETE",
    }),
  addParticipant: (tripId: string, payload: { name: string; is_me?: boolean }) =>
    authFetch<TripParticipant>(`/trips/${tripId}/participants`, {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  removeParticipant: (tripId: string, participantId: string) =>
    authFetch<{ deleted: boolean }>(`/trips/${tripId}/participants/${participantId}`, {
      method: "DELETE",
    }),
  addExpense: (
    tripId: string,
    payload: {
      title: string;
      amount: string;
      currency?: string;
      exchange_rate?: string;
      payer_id: string;
      split_mode: TripSplitMode;
      participant_ids?: string[];
      exact_shares?: Array<{ participant_id: string; amount: string }>;
      tx_date?: string;
      note?: string;
    },
  ) =>
    authFetch<TripDetail>(`/trips/${tripId}/expenses`, {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  deleteExpense: (tripId: string, expenseId: string) =>
    authFetch<TripDetail>(`/trips/${tripId}/expenses/${expenseId}`, {
      method: "DELETE",
    }),
  settle: (tripId: string) =>
    authFetch<TripDetail>(`/trips/${tripId}/settle`, {
      method: "POST",
    }),
  reopen: (tripId: string) =>
    authFetch<TripDetail>(`/trips/${tripId}/reopen`, {
      method: "POST",
    }),
  toggleSettlementPaid: (tripId: string, settlementId: string, isPaid: boolean) =>
    authFetch<PersistedSettlement>(`/trips/${tripId}/settlements/${settlementId}`, {
      method: "PATCH",
      body: JSON.stringify({ is_paid: isPaid }),
    }),
  syncToLedger: (
    tripId: string,
    payload: { account_id?: string; category_id?: string; tx_date?: string; note?: string },
  ) =>
    authFetch<TripDetail>(`/trips/${tripId}/sync-ledger`, {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  downloadCSV: async (tripId: string, filenameFallback = "aurelia-trip.csv"): Promise<void> => {
    const token = getAccessToken();
    const res = await fetch(`${API_BASE}/trips/${tripId}/export.csv`, {
      method: "GET",
      credentials: "include",
      headers: token ? { Authorization: `Bearer ${token}` } : undefined,
    });
    if (!res.ok) {
      throw new Error(`匯出旅遊 CSV 失敗 (${res.status})`);
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filenameFallback;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  },
};

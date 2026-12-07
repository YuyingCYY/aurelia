import { z } from "zod";
import { authFetch } from "./auth";

export type StockMarket = "TW" | "US";
export type StockAction = "BUY" | "SELL" | "DIVIDEND" | "STOCK_DIVIDEND" | "SPLIT";

export interface HoldingItem {
  symbol: string;
  market: StockMarket;
  name: string;
  currency: string;
  sector: string;
  held_shares: string;
  avg_cost: string;
  cost_basis: string;
  realized_pnl: string;
  total_dividends: string;
  latest_price?: string;
  price_date?: string;
  is_stale?: boolean;
  change_percent?: string;
  market_value?: string;
  unrealized_pnl?: string;
  return_percent?: string;
}

export interface StockTxItem {
  id: string;
  symbol: string;
  action: StockAction;
  shares: string;
  price: string;
  fee: string;
  tax: string;
  total_amount: string;
  currency: string;
  tx_date: string;
  note: string;
  created_at: string;
}

export interface HoldingDetailData {
  holding: HoldingItem;
  transactions: StockTxItem[];
}

export interface WatchlistItem {
  symbol: string;
  market: StockMarket;
  name: string;
  currency: string;
  sector: string;
  latest_price?: string;
  change_percent?: string;
}

export const createStockTxSchema = z.object({
  symbol: z.string().trim().min(1, "請輸入股票代號（如 2330.TW 或 NVDA）").max(20),
  market: z.enum(["TW", "US"]),
  security_name: z.string().trim().max(150).optional(),
  sector: z.string().trim().max(100).optional(),
  action: z.enum(["BUY", "SELL", "DIVIDEND", "STOCK_DIVIDEND", "SPLIT"]),
  shares: z.string().trim().regex(/^\d+(\.\d{1,6})?$/, "股數格式錯誤（最多 6 位小數）"),
  price: z.string().trim().regex(/^\d+(\.\d{1,4})?$/, "單價格式錯誤（最多 4 位小數）"),
  fee: z.string().trim().regex(/^(\d+(\.\d{1,4})?)?$/, "手續費格式錯誤").default("0"),
  tax: z.string().trim().regex(/^(\d+(\.\d{1,4})?)?$/, "證交稅格式錯誤").default("0"),
  tx_date: z.string().regex(/^\d{4}-\d{2}-\d{2}$/, "日期須為 YYYY-MM-DD"),
  note: z.string().max(500).optional(),
});

export function normalizeStockSymbol(symbol: string, market: StockMarket): string {
  const s = symbol.trim().toUpperCase();
  if (!s) return "";
  if (market === "TW" && !s.includes(".")) {
    return `${s}.TW`;
  }
  return s;
}

export const stocksApi = {
  listHoldings: (market: "ALL" | StockMarket = "ALL", includeClosed = false) =>
    authFetch<HoldingItem[]>(
      `/stocks/holdings?market=${market}&include_closed=${includeClosed ? "true" : "false"}`
    ),
  getHoldingDetail: (symbol: string) =>
    authFetch<HoldingDetailData>(`/stocks/holdings/${encodeURIComponent(symbol)}`),
  createTransaction: (body: z.infer<typeof createStockTxSchema>) =>
    authFetch<StockTxItem>("/stocks/transactions", { method: "POST", body: JSON.stringify(body) }),
  deleteTransaction: (id: string) =>
    authFetch(`/stocks/transactions/${id}`, { method: "DELETE" }),

  listWatchlist: () => authFetch<WatchlistItem[]>("/stocks/watchlist"),
  addWatchlist: (body: { symbol: string; market: StockMarket; name?: string }) =>
    authFetch("/stocks/watchlist", { method: "POST", body: JSON.stringify(body) }),
  removeWatchlist: (symbol: string) =>
    authFetch(`/stocks/watchlist/${encodeURIComponent(symbol)}`, { method: "DELETE" }),
};

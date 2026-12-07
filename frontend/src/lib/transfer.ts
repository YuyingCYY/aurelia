import { authFetch, getAccessToken, silentRefresh } from "./auth";

const API_BASE = process.env.NEXT_PUBLIC_API_BASE_URL ?? "/api/v1";

export interface CSVColumnMapping {
  date_col: string;
  amount_col: string;
  type_col: string;
  currency_col: string;
  category_col: string;
  note_col: string;
}

export interface CSVPreviewRow {
  row_number: number;
  tx_date: string;
  type: string;
  amount: string;
  currency: string;
  category_name: string;
  note: string;
  status: "VALID" | "DUPLICATE" | "ERROR";
  error_message?: string;
}

export interface CSVPreviewResult {
  headers: string[];
  mapping: CSVColumnMapping;
  rows: CSVPreviewRow[];
  total_rows: number;
  valid_count: number;
  duplicate_count: number;
  error_count: number;
}

export interface CSVCommitResult {
  imported_count: number;
  duplicate_count: number;
}

async function downloadAuthenticatedCSV(path: string, fallbackFilename: string): Promise<void> {
  let token = getAccessToken();
  let res = await fetch(`${API_BASE}${path}`, {
    method: "GET",
    credentials: "include",
    headers: token ? { Authorization: `Bearer ${token}` } : {},
  });

  if (res.status === 401) {
    token = await silentRefresh();
    if (token) {
      res = await fetch(`${API_BASE}${path}`, {
        method: "GET",
        credentials: "include",
        headers: { Authorization: `Bearer ${token}` },
      });
    }
  }

  if (!res.ok) {
    throw new Error(`匯出失敗 (${res.status})`);
  }

  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = fallbackFilename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

export const transferApi = {
  downloadTransactionsCSV: (startDate?: string, endDate?: string) => {
    const qs = new URLSearchParams();
    if (startDate) qs.set("start_date", startDate);
    if (endDate) qs.set("end_date", endDate);
    const suffix = qs.toString() ? `?${qs.toString()}` : "";
    return downloadAuthenticatedCSV(`/export/transactions.csv${suffix}`, "aurelia-transactions.csv");
  },
  downloadStocksCSV: () =>
    downloadAuthenticatedCSV("/export/stocks.csv", "aurelia-stocks.csv"),
  previewTransactionsCSV: (payload: { csv_content: string; mapping?: Partial<CSVColumnMapping> }) =>
    authFetch<CSVPreviewResult>("/import/transactions/preview", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  commitTransactionsCSV: (payload: {
    csv_content: string;
    account_id?: string | null;
    mapping?: Partial<CSVColumnMapping>;
  }) =>
    authFetch<CSVCommitResult>("/import/transactions/commit", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
};

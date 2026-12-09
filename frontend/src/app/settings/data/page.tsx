"use client";

import Link from "next/link";
import { useState, type ChangeEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, CheckCircle2, Download, FileSpreadsheet, Upload } from "lucide-react";
import { Select } from "@/components/ui/select";
import { ApiClientError } from "@/lib/api-client";
import { ledgerMetaApi } from "@/lib/ledger-meta";
import { transferApi, type CSVColumnMapping, type CSVPreviewResult } from "@/lib/transfer";

const EMPTY_TEMPLATE_CSV = "日期,類型,金額,幣別,類別,備註\n";

const SAMPLE_CSV = `日期,類型,金額,幣別,類別,備註
2026-12-01,EXPENSE,185,TWD,餐飲,午餐便當
2026-12-02,EXPENSE,1200,TWD,交通,高鐵票
2026-12-05,INCOME,65000,TWD,薪資,十二月薪水`;

export default function DataTransferPage() {
  const qc = useQueryClient();
  const [startDate, setStartDate] = useState("");
  const [endDate, setEndDate] = useState("");
  const [csvContent, setCsvContent] = useState("");
  const [fileName, setFileName] = useState("");
  const [accountId, setAccountId] = useState("");
  const [mapping, setMapping] = useState<CSVColumnMapping | null>(null);
  const [preview, setPreview] = useState<CSVPreviewResult | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [successMsg, setSuccessMsg] = useState<string | null>(null);

  const accountsQuery = useQuery({
    queryKey: ["accounts"],
    queryFn: () => ledgerMetaApi.listAccounts(false),
  });

  const previewMut = useMutation({
    mutationFn: transferApi.previewTransactionsCSV,
    onSuccess: (res) => {
      setPreview(res);
      setMapping(res.mapping);
      setError(null);
      setSuccessMsg(null);
    },
    onError: (err) => {
      setPreview(null);
      setError(err instanceof ApiClientError ? err.message : "預覽 CSV 失敗");
    },
  });

  const commitMut = useMutation({
    mutationFn: transferApi.commitTransactionsCSV,
    onSuccess: (res) => {
      setError(null);
      setSuccessMsg(`匯入完成！成功新增 ${res.imported_count} 筆交易（自動略過 ${res.duplicate_count} 筆重複資料）。`);
      setPreview(null);
      setCsvContent("");
      setFileName("");
      void qc.invalidateQueries({ queryKey: ["transactions"] });
      void qc.invalidateQueries({ queryKey: ["accounts"] });
      void qc.invalidateQueries({ queryKey: ["dashboard"] });
    },
    onError: (err) => {
      setSuccessMsg(null);
      setError(err instanceof ApiClientError ? err.message : "匯入失敗，已全數回滾");
    },
  });

  const handleFileChange = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setFileName(file.name);
    const text = await file.text();
    setCsvContent(text);
    previewMut.mutate({ csv_content: text });
  };

  const handleMappingChange = (field: keyof CSVColumnMapping, value: string) => {
    if (!mapping || !csvContent) return;
    const next = { ...mapping, [field]: value };
    setMapping(next);
    previewMut.mutate({ csv_content: csvContent, mapping: next });
  };

  const handleDownloadTemplateCSV = () => {
    // Prefix UTF-8 BOM (\uFEFF) so Excel opens Traditional Chinese headers cleanly without mojibake
    const blob = new Blob(["\uFEFF" + EMPTY_TEMPLATE_CSV], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = "aurelia-import-template.csv";
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  };

  const handleDownloadTx = async () => {
    setError(null);
    try {
      await transferApi.downloadTransactionsCSV(startDate || undefined, endDate || undefined);
    } catch (err) {
      setError(err instanceof Error ? err.message : "匯出交易 CSV 失敗");
    }
  };

  const handleDownloadStocks = async () => {
    setError(null);
    try {
      await transferApi.downloadStocksCSV();
    } catch (err) {
      setError(err instanceof Error ? err.message : "匯出股票 CSV 失敗");
    }
  };

  return (
    <section className="mx-auto max-w-5xl space-y-6">
      <header className="space-y-2">
        <Link href="/settings" className="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-amber-300">
          <ArrowLeft className="h-3.5 w-3.5" />
          返回系統設定
        </Link>
        <div className="flex items-center gap-2">
          <FileSpreadsheet className="h-6 w-6 text-amber-400" />
          <h1 className="text-2xl font-semibold text-slate-50">資料匯出與帳單匯入 (CSV)</h1>
        </div>
        <p className="text-sm text-slate-400">
          一鍵匯出 Excel 相容 UTF-8 CSV（內建公式注入防護），或透過精靈式欄位對應與去重預覽匯入銀行對帳單。
        </p>
      </header>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-300">
          {error}
        </div>
      )}
      {successMsg && (
        <div role="status" className="flex items-center gap-2 rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-300">
          <CheckCircle2 className="h-4 w-4 shrink-0" />
          <span>{successMsg}</span>
        </div>
      )}

      {/* Export Section */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <div>
          <h2 className="text-base font-semibold text-slate-100">一鍵匯出 CSV（串流下載，Excel 不亂碼）</h2>
          <p className="text-xs text-slate-400">
            採用後端串流寫出並自動跳脫惡意公式字元（=、+、-、@），適合個人報稅與備份。
          </p>
        </div>

        <div className="grid gap-3 sm:grid-cols-4 items-end">
          <div className="space-y-1">
            <label htmlFor="exp-start" className="block text-xs text-slate-300">
              交易起始日（選填）
            </label>
            <input
              id="exp-start"
              type="date"
              value={startDate}
              onChange={(e) => setStartDate(e.target.value)}
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
          </div>
          <div className="space-y-1">
            <label htmlFor="exp-end" className="block text-xs text-slate-300">
              交易結束日（選填）
            </label>
            <input
              id="exp-end"
              type="date"
              value={endDate}
              onChange={(e) => setEndDate(e.target.value)}
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
          </div>
          <button
            type="button"
            onClick={() => void handleDownloadTx()}
            className="inline-flex items-center justify-center gap-1.5 rounded-lg bg-amber-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-amber-400"
          >
            <Download className="h-4 w-4" />
            匯出日常交易 CSV
          </button>
          <button
            type="button"
            onClick={() => void handleDownloadStocks()}
            className="inline-flex items-center justify-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-4 py-2 text-xs font-medium text-slate-200 hover:border-amber-400 hover:text-amber-300"
          >
            <Download className="h-4 w-4" />
            匯出股票交易 CSV
          </button>
        </div>
      </div>

      {/* Import Wizard Section */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-base font-semibold text-slate-100">CSV 對帳單匯入精靈</h2>
            <p className="text-xs text-slate-400">
              支援自訂欄位對應、自動去重指紋檢查，並於單一資料庫交易中原子寫入（任一列錯誤即全數回滾）。
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={handleDownloadTemplateCSV}
              className="inline-flex items-center gap-1.5 rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-3 py-1.5 text-xs font-medium text-emerald-300 hover:bg-emerald-500/20"
            >
              <Download className="h-3.5 w-3.5" />
              下載空白範例 CSV
            </button>
            <button
              type="button"
              onClick={() => {
                setFileName("sample-statement.csv");
                setCsvContent(SAMPLE_CSV);
                previewMut.mutate({ csv_content: SAMPLE_CSV });
              }}
              className="rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs text-slate-300 hover:border-amber-400 hover:text-amber-300"
            >
              載入範例 CSV 試用
            </button>
          </div>
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-1">
            <label htmlFor="csv-file" className="block text-xs font-medium text-slate-300">
              步驟 1：選擇 CSV 檔案（上限 2MB / 5,000 筆）
            </label>
            <input
              id="csv-file"
              type="file"
              accept=".csv,text/csv"
              onChange={(e) => void handleFileChange(e)}
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-slate-300 file:mr-3 file:rounded file:border-0 file:bg-amber-500/20 file:px-2.5 file:py-1 file:text-xs file:font-medium file:text-amber-300"
            />
            {fileName && <p className="text-[11px] text-slate-400">已載入：{fileName}</p>}
          </div>

          <div className="space-y-1">
            <label htmlFor="import-account" className="block text-xs font-medium text-slate-300">
              步驟 2：匯入至指定帳戶（選填）
            </label>
            <Select
              value={accountId}
              onChange={setAccountId}
              ariaLabel="匯入至指定帳戶"
              options={[
                { value: "", label: "不指定帳戶" },
                ...(accountsQuery.data?.map((acc) => ({
                  value: acc.id,
                  label: `${acc.name} (${acc.currency})`,
                })) ?? []),
              ]}
            />
          </div>
        </div>

        {/* Column Mapping Controls */}
        {preview && mapping && (
          <div className="space-y-4 pt-2">
            <div className="rounded-lg border border-slate-800 bg-slate-950/70 p-4 space-y-3">
              <p className="text-xs font-semibold text-amber-300">步驟 3：確認欄位對應</p>
              <div className="grid gap-2.5 sm:grid-cols-3">
                {(
                  [
                    ["date_col", "日期欄位 *"],
                    ["amount_col", "金額欄位 *"],
                    ["type_col", "類型欄位（支出/收入）"],
                    ["currency_col", "幣別欄位"],
                    ["category_col", "類別名稱欄位"],
                    ["note_col", "備註／摘要欄位"],
                  ] as const
                ).map(([field, label]) => (
                  <div key={field} className="space-y-1">
                    <label className="block text-[11px] text-slate-400">{label}</label>
                    <Select
                      value={mapping[field]}
                      onChange={(v) => handleMappingChange(field, v)}
                      ariaLabel={label}
                      buttonClassName="py-1.5 text-xs bg-slate-900"
                      options={[
                        { value: "", label: "（未使用）" },
                        ...preview.headers.map((h) => ({ value: h, label: h })),
                      ]}
                    />
                  </div>
                ))}
              </div>
            </div>

            {/* Preview Summary & Commit */}
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-slate-800 bg-slate-900/60 px-4 py-3 text-xs">
              <div className="flex flex-wrap items-center gap-3">
                <span className="text-slate-300">共 {preview.total_rows} 列：</span>
                <span className="rounded bg-emerald-500/15 px-2 py-0.5 text-emerald-300">
                  將匯入 {preview.valid_count} 筆
                </span>
                <span className="rounded bg-amber-500/15 px-2 py-0.5 text-amber-300">
                  重複略過 {preview.duplicate_count} 筆
                </span>
                {preview.error_count > 0 && (
                  <span className="rounded bg-rose-500/15 px-2 py-0.5 text-rose-300">
                    格式錯誤 {preview.error_count} 筆（請先修正檔案再匯入）
                  </span>
                )}
              </div>
              <button
                type="button"
                disabled={commitMut.isPending || preview.error_count > 0 || preview.valid_count === 0}
                onClick={() =>
                  commitMut.mutate({
                    csv_content: csvContent,
                    account_id: accountId || null,
                    mapping,
                  })
                }
                className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-40"
              >
                <Upload className="h-3.5 w-3.5" />
                {commitMut.isPending ? "匯入中..." : `確認匯入 ${preview.valid_count} 筆交易`}
              </button>
            </div>

            {/* Preview Table */}
            <div className="overflow-x-auto rounded-lg border border-slate-800">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-slate-800 bg-slate-950 text-slate-400">
                  <tr>
                    <th className="px-3 py-2">列號</th>
                    <th className="px-3 py-2">狀態</th>
                    <th className="px-3 py-2">日期</th>
                    <th className="px-3 py-2">類型</th>
                    <th className="px-3 py-2 text-right">金額</th>
                    <th className="px-3 py-2">類別</th>
                    <th className="px-3 py-2">備註 / 錯誤原因</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800">
                  {preview.rows.slice(0, 50).map((r) => (
                    <tr key={r.row_number} className="hover:bg-slate-900/40">
                      <td className="px-3 py-2 font-mono text-slate-500">#{r.row_number}</td>
                      <td className="px-3 py-2">
                        <span
                          className={`rounded px-2 py-0.5 text-[10px] font-medium ${
                            r.status === "VALID"
                              ? "bg-emerald-500/15 text-emerald-300"
                              : r.status === "DUPLICATE"
                                ? "bg-amber-500/15 text-amber-300"
                                : "bg-rose-500/15 text-rose-300"
                          }`}
                        >
                          {r.status === "VALID" ? "將匯入" : r.status === "DUPLICATE" ? "重複略過" : "格式錯誤"}
                        </span>
                      </td>
                      <td className="px-3 py-2 font-mono text-slate-200">{r.tx_date}</td>
                      <td className="px-3 py-2 text-slate-300">{r.type === "INCOME" ? "收入" : r.type === "EXPENSE" ? "支出" : r.type}</td>
                      <td className="px-3 py-2 text-right font-mono text-slate-100">
                        {r.currency} {r.amount}
                      </td>
                      <td className="px-3 py-2 text-slate-300">{r.category_name || "—"}</td>
                      <td className="px-3 py-2 text-slate-400">
                        {r.error_message ? <span className="text-rose-300">{r.error_message}</span> : r.note || "—"}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}
      </div>
    </section>
  );
}

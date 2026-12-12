"use client";

import Link from "next/link";
import { useEffect, useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, CheckCircle2, Eye, EyeOff, KeyRound, RefreshCw, Sparkles, Trash2 } from "lucide-react";
import { Select } from "@/components/ui/select";
import { ApiClientError } from "@/lib/api-client";
import { aiSettingsApi, updateAISettingsSchema, type AIModelOption } from "@/lib/ai-settings";

const FALLBACK_MODEL_OPTIONS: AIModelOption[] = [
  { id: "gemini-3.5-flash-lite", display_name: "Gemini 3.5 Flash-Lite", description: "極速低延遲、日常財務對話與收據辨識" },
  { id: "gemini-3.8-flash", display_name: "Gemini 3.8 Flash", description: "高階推理、深度財務健檢與投資組合診斷" },
  { id: "gemini-3.1-pro-preview", display_name: "Gemini 3.1 Pro Preview", description: "複雜多步驟推理與進階分析" },
  { id: "gemini-2.5-pro", display_name: "Gemini 2.5 Pro（舊版）" },
  { id: "gemini-2.5-flash", display_name: "Gemini 2.5 Flash（舊版）" },
];

export default function AISettingsPage() {
  const qc = useQueryClient();
  const [apiKeyInput, setApiKeyInput] = useState("");
  const [showKey, setShowKey] = useState(false);
  const [preferredModel, setPreferredModel] = useState<string>("gemini-3.5-flash-lite");
  const [useCustomModel, setUseCustomModel] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [successMsg, setSuccessMsg] = useState<string | null>(null);

  const settingsQuery = useQuery({
    queryKey: ["settings", "ai"],
    queryFn: aiSettingsApi.get,
  });

  const modelsQuery = useQuery({
    queryKey: ["settings", "ai", "models"],
    queryFn: aiSettingsApi.listModels,
    staleTime: 5 * 60 * 1000,
  });

  useEffect(() => {
    const m = settingsQuery.data?.preferred_model;
    if (m) {
      setPreferredModel(m);
    }
  }, [settingsQuery.data?.preferred_model]);

  const saveMut = useMutation({
    mutationFn: aiSettingsApi.update,
    onSuccess: () => {
      setApiKeyInput("");
      setError(null);
      setSuccessMsg("已加密儲存 Gemini AI 設定（金鑰採 AES-256-GCM 保護）。");
      void qc.invalidateQueries({ queryKey: ["settings", "ai"] });
      void qc.invalidateQueries({ queryKey: ["settings", "ai", "models"] });
    },
    onError: (err) => {
      setSuccessMsg(null);
      setError(err instanceof ApiClientError ? err.message : "儲存 AI 設定失敗");
    },
  });

  const deleteMut = useMutation({
    mutationFn: aiSettingsApi.deleteKey,
    onSuccess: () => {
      setError(null);
      setSuccessMsg("已移除儲存的 Gemini API Key。");
      void qc.invalidateQueries({ queryKey: ["settings", "ai"] });
    },
    onError: (err) => {
      setSuccessMsg(null);
      setError(err instanceof ApiClientError ? err.message : "移除金鑰失敗");
    },
  });

  const testMut = useMutation({
    mutationFn: aiSettingsApi.testConnection,
    onSuccess: (res) => {
      setError(null);
      setSuccessMsg(res.message);
    },
    onError: (err) => {
      setSuccessMsg(null);
      setError(err instanceof ApiClientError ? err.message : "測試連線失敗");
    },
  });

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    const parsed = updateAISettingsSchema.safeParse({
      api_key: apiKeyInput,
      preferred_model: preferredModel,
    });
    if (!parsed.success) {
      setSuccessMsg(null);
      setError(parsed.error.issues[0]?.message ?? "欄位格式錯誤");
      return;
    }
    saveMut.mutate(parsed.data);
  };

  const handleTest = () => {
    setError(null);
    setSuccessMsg(null);
    testMut.mutate({
      api_key: apiKeyInput.trim() || undefined,
      model: preferredModel,
    });
  };

  const data = settingsQuery.data;

  return (
    <section className="mx-auto max-w-3xl space-y-6">
      <header className="space-y-2">
        <Link
          href="/settings"
          className="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-amber-300"
        >
          <ArrowLeft className="h-3.5 w-3.5" />
          返回系統設定
        </Link>
        <div className="flex items-center gap-2">
          <Sparkles className="h-6 w-6 text-amber-400" />
          <h1 className="text-2xl font-semibold text-slate-50">AI 助理設定（Gemini BYOK）</h1>
        </div>
        <p className="text-sm text-slate-400">
          使用您個人的 Google Gemini API Key（Bring Your Own Key）。金鑰於後端以{" "}
          <span className="font-mono text-amber-300">AES-256-GCM</span> 搭配使用者專屬 AAD 加密儲存，API 永不回傳明文。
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

      {/* Current Binding Status */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <KeyRound className="h-4 w-4 text-amber-400" />
            <h2 className="text-base font-semibold text-slate-100">金鑰綁定狀態</h2>
          </div>
          <span
            className={`rounded-full px-2.5 py-0.5 text-xs font-medium ${
              data?.has_api_key
                ? "bg-emerald-500/15 text-emerald-300"
                : "bg-slate-800 text-slate-400"
            }`}
          >
            {data?.has_api_key ? "已加密綁定" : "尚未設定"}
          </span>
        </div>

        {data?.has_api_key ? (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-slate-800 bg-slate-950 px-3.5 py-2.5">
            <code className="font-mono text-sm text-amber-300">{data.masked_api_key}</code>
            <button
              type="button"
              disabled={deleteMut.isPending}
              onClick={() => deleteMut.mutate()}
              className="inline-flex items-center gap-1 rounded-md border border-rose-500/40 px-2.5 py-1 text-xs text-rose-300 hover:bg-rose-500/15 disabled:opacity-50"
            >
              <Trash2 className="h-3.5 w-3.5" />
              移除金鑰
            </button>
          </div>
        ) : (
          <p className="text-xs text-slate-400">
            尚未綁定 Gemini API Key。請前往 Google AI Studio 取得金鑰後於下方輸入。
          </p>
        )}
      </div>

      {/* Key & Model Form */}
      <form onSubmit={handleSubmit} className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <div className="space-y-1.5">
          <label htmlFor="gemini-api-key" className="block text-sm font-medium text-slate-200">
            {data?.has_api_key ? "更新 Gemini API Key（留空則保留現有金鑰）" : "輸入 Gemini API Key"}
          </label>
          <div className="relative">
            <input
              id="gemini-api-key"
              type={showKey ? "text" : "password"}
              value={apiKeyInput}
              onChange={(e) => setApiKeyInput(e.target.value)}
              placeholder="AIzaSy..."
              autoComplete="off"
              className="w-full rounded-lg border border-slate-700 bg-slate-950 py-2.5 pl-3 pr-10 font-mono text-sm text-slate-100 placeholder:text-slate-600"
            />
            <button
              type="button"
              onClick={() => setShowKey((v) => !v)}
              aria-label={showKey ? "隱藏金鑰" : "顯示金鑰"}
              className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-200"
            >
              {showKey ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
            </button>
          </div>
        </div>

        <div className="space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <label htmlFor="gemini-model" className="block text-sm font-medium text-slate-200">
                偏好模型
              </label>
              {modelsQuery.data?.source === "live" && (
                <span className="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[11px] font-medium text-emerald-300">
                  已從 Google 即時同步（{modelsQuery.data.models.length} 個可用）
                </span>
              )}
            </div>
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => void modelsQuery.refetch()}
                disabled={modelsQuery.isFetching}
                className="inline-flex items-center gap-1 rounded-md border border-slate-700 bg-slate-900 px-2 py-1 text-xs text-slate-300 hover:border-amber-400 hover:text-amber-300 disabled:opacity-50"
              >
                <RefreshCw className={`h-3 w-3 ${modelsQuery.isFetching ? "animate-spin" : ""}`} />
                重新取得模型清單
              </button>
              <button
                type="button"
                onClick={() => setUseCustomModel((v) => !v)}
                className="rounded-md border border-slate-700 bg-slate-900 px-2 py-1 text-xs text-slate-300 hover:border-amber-400 hover:text-amber-300"
              >
                {useCustomModel ? "改用下拉清單" : "手動輸入模型代碼"}
              </button>
            </div>
          </div>

          {useCustomModel ? (
            <input
              id="gemini-model"
              type="text"
              value={preferredModel}
              onChange={(e) => setPreferredModel(e.target.value)}
              placeholder="例如 gemini-3.5-flash-lite 或 gemini-4.0-flash"
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2.5 font-mono text-sm text-slate-100 placeholder:text-slate-600"
            />
          ) : (
            (() => {
              const rawModels = modelsQuery.data?.models?.length
                ? modelsQuery.data.models
                : FALLBACK_MODEL_OPTIONS;
              const hasCurrent = rawModels.some((m) => m.id === preferredModel);
              const options = [
                ...(!hasCurrent && preferredModel
                  ? [{ value: preferredModel, label: `${preferredModel}（目前設定）` }]
                  : []),
                ...rawModels.map((m) => ({
                  value: m.id,
                  label:
                    m.display_name && m.display_name !== m.id
                      ? `${m.display_name} (${m.id})`
                      : m.id,
                })),
              ];
              return (
                <Select
                  value={preferredModel}
                  onChange={(v) => setPreferredModel(v)}
                  ariaLabel="偏好模型"
                  buttonClassName="py-2.5"
                  options={options}
                />
              );
            })()
          )}

          {data?.preferred_model && preferredModel.trim() !== data.preferred_model && (
            <p className="text-xs text-amber-300">
              尚未儲存模型變更（目前生效模型：<span className="font-mono">{data.preferred_model}</span>），請點擊下方「儲存設定」套用新模型。
            </p>
          )}
          {preferredModel.startsWith("gemini-2.5-") && (
            <p className="text-xs text-slate-400">
              提醒：Google 已對部分新建立的 API Key 停用 Gemini 2.5 系列，若測試失敗請改選較新版本模型。
            </p>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2 pt-1">
          <button
            type="submit"
            disabled={saveMut.isPending}
            className="rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
          >
            {saveMut.isPending ? "儲存中..." : "儲存設定"}
          </button>
          <button
            type="button"
            disabled={testMut.isPending}
            onClick={handleTest}
            className="rounded-lg border border-slate-700 bg-slate-900 px-4 py-2 text-sm font-medium text-slate-200 hover:border-amber-400 hover:text-amber-300 disabled:opacity-50"
          >
            {testMut.isPending ? "測試連線中..." : "測試連線"}
          </button>
        </div>
      </form>
    </section>
  );
}

"use client";

import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiClientError } from "@/lib/api-client";
import { authFetch, type ActiveSession, type UserProfile } from "@/lib/auth";

export default function SecuritySettingsPage() {
  const qc = useQueryClient();
  const [setupData, setSetupData] = useState<{ secret: string; otpauth_url: string } | null>(null);
  const [verifyCode, setVerifyCode] = useState("");
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [disablePassword, setDisablePassword] = useState("");
  const [message, setMessage] = useState<string | null>(null);

  const meQuery = useQuery({
    queryKey: ["auth", "me"],
    queryFn: () => authFetch<UserProfile>("/auth/me"),
  });

  const sessionsQuery = useQuery({
    queryKey: ["auth", "sessions"],
    queryFn: () => authFetch<ActiveSession[]>("/auth/sessions"),
  });

  const setup2FAMut = useMutation({
    mutationFn: () => authFetch<{ secret: string; otpauth_url: string }>("/auth/2fa/setup", { method: "POST" }),
    onSuccess: (data) => {
      setSetupData(data);
      setMessage(null);
    },
    onError: (err) => setMessage(err instanceof ApiClientError ? err.message : "無法啟動 2FA 設定"),
  });

  const verify2FAMut = useMutation({
    mutationFn: (code: string) =>
      authFetch<{ enabled: boolean; recovery_codes: string[] }>("/auth/2fa/verify", {
        method: "POST",
        body: JSON.stringify({ code }),
      }),
    onSuccess: (data) => {
      setRecoveryCodes(data.recovery_codes);
      setSetupData(null);
      setVerifyCode("");
      setMessage("雙重驗證已啟用！請妥善保存以下一次性備用救援碼。");
      void qc.invalidateQueries({ queryKey: ["auth", "me"] });
    },
    onError: (err) => setMessage(err instanceof ApiClientError ? err.message : "驗證碼錯誤"),
  });

  const disable2FAMut = useMutation({
    mutationFn: (password: string) =>
      authFetch<{ enabled: boolean }>("/auth/2fa/disable", {
        method: "POST",
        body: JSON.stringify({ password }),
      }),
    onSuccess: () => {
      setDisablePassword("");
      setRecoveryCodes(null);
      setMessage("已停用雙重驗證。");
      void qc.invalidateQueries({ queryKey: ["auth", "me"] });
    },
    onError: (err) => setMessage(err instanceof ApiClientError ? err.message : "停用失敗"),
  });

  const revokeSessionMut = useMutation({
    mutationFn: (id: string) => authFetch(`/auth/sessions/${id}`, { method: "DELETE" }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["auth", "sessions"] }),
  });

  const handleVerifySubmit = (e: FormEvent) => {
    e.preventDefault();
    verify2FAMut.mutate(verifyCode);
  };

  const handleDisableSubmit = (e: FormEvent) => {
    e.preventDefault();
    disable2FAMut.mutate(disablePassword);
  };

  return (
    <section className="mx-auto max-w-3xl space-y-6">
      <header>
        <h1 className="text-2xl font-semibold text-slate-50">帳號與安全設定</h1>
        <p className="text-sm text-slate-400">管理雙重驗證 (TOTP 2FA)、備用救援碼與活躍登入裝置。</p>
      </header>

      {message && (
        <div className="rounded-lg border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm text-amber-200">
          {message}
        </div>
      )}

      {/* 2FA Section */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-4">
        <div className="flex items-center justify-between">
          <div>
            <h2 className="text-base font-semibold text-slate-100">雙重驗證 (RFC 6238 TOTP)</h2>
            <p className="text-xs text-slate-400">相容 Google Authenticator、1Password 與 Authy</p>
          </div>
          <span className="rounded-full bg-slate-800 px-3 py-1 text-xs font-medium text-amber-300">
            {meQuery.data?.totp_enabled ? "已啟用" : "未啟用"}
          </span>
        </div>

        {!meQuery.data?.totp_enabled && !setupData && (
          <button
            type="button"
            onClick={() => setup2FAMut.mutate()}
            className="rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400"
          >
            設定 2FA 驗證器
          </button>
        )}

        {setupData && (
          <form onSubmit={handleVerifySubmit} className="space-y-3 rounded-lg border border-slate-700 bg-slate-900/60 p-4">
            <p className="text-xs text-slate-300">請將以下金鑰或 URI 加入您的驗證器 App：</p>
            <div className="rounded bg-slate-950 p-2 font-mono text-xs text-amber-300 break-all">
              Secret: {setupData.secret}
            </div>
            <div className="rounded bg-slate-950 p-2 font-mono text-[11px] text-slate-400 break-all">
              {setupData.otpauth_url}
            </div>
            <div className="flex gap-2">
              <input
                type="text"
                value={verifyCode}
                onChange={(e) => setVerifyCode(e.target.value)}
                placeholder="輸入 6 碼驗證碼"
                required
                className="flex-1 rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
              />
              <button
                type="submit"
                className="rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400"
              >
                驗證並啟用
              </button>
            </div>
          </form>
        )}

        {recoveryCodes && (
          <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-4">
            <p className="text-xs font-semibold text-emerald-300">一次性備用救援碼（僅顯示這一次，請離線保存）：</p>
            <div className="mt-2 grid grid-cols-2 gap-2 font-mono text-sm text-emerald-100 sm:grid-cols-4">
              {recoveryCodes.map((c) => (
                <code key={c} className="rounded bg-slate-950/70 px-2 py-1 text-center">
                  {c}
                </code>
              ))}
            </div>
          </div>
        )}

        {meQuery.data?.totp_enabled && (
          <form onSubmit={handleDisableSubmit} className="flex gap-2 pt-2">
            <input
              type="password"
              value={disablePassword}
              onChange={(e) => setDisablePassword(e.target.value)}
              placeholder="輸入目前密碼以停用 2FA"
              required
              className="flex-1 rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
            <button
              type="submit"
              className="rounded-lg border border-rose-500/50 px-4 py-2 text-sm font-medium text-rose-300 hover:bg-rose-500/10"
            >
              停用 2FA
            </button>
          </form>
        )}
      </div>

      {/* Active Sessions */}
      <div className="rounded-xl border border-slate-800 bg-[#111827] p-5 space-y-3">
        <h2 className="text-base font-semibold text-slate-100">活躍登入裝置</h2>
        {sessionsQuery.data?.length ? (
          <ul className="divide-y divide-slate-800">
            {sessionsQuery.data.map((s) => (
              <li key={s.id} className="flex items-center justify-between py-3 text-sm">
                <div>
                  <p className="font-medium text-slate-200">{s.device_info || "Unknown Device"}</p>
                  <p className="text-xs text-slate-400">
                    IP: {s.ip_address || "N/A"} · 建立於 {new Date(s.created_at).toLocaleString("zh-TW")}
                  </p>
                </div>
                <button
                  type="button"
                  onClick={() => revokeSessionMut.mutate(s.id)}
                  className="rounded-md border border-slate-700 px-3 py-1 text-xs text-slate-300 hover:border-rose-500/50 hover:text-rose-300"
                >
                  強制登出
                </button>
              </li>
            ))}
          </ul>
        ) : (
          <p className="text-xs text-slate-400">目前沒有可顯示的活躍裝置（或尚未登入）。</p>
        )}
      </div>
    </section>
  );
}

"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";
import { useAuth } from "@/components/providers/auth-provider";
import { ApiClientError } from "@/lib/api-client";
import { login, loginSchema, loginWith2FA, totpCodeSchema } from "@/lib/auth";

export default function LoginPage() {
  const router = useRouter();
  const { setAuthenticatedUser, refreshUser } = useAuth();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [challengeToken, setChallengeToken] = useState<string | null>(null);
  const [totpCode, setTotpCode] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleLogin = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    const parsed = loginSchema.safeParse({ email, password });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "請檢查輸入欄位");
      return;
    }

    setLoading(true);
    try {
      const res = await login(parsed.data.email, parsed.data.password);
      if (res.requires_2fa && res.challenge_token) {
        setChallengeToken(res.challenge_token);
      } else {
        if (res.user) {
          setAuthenticatedUser(res.user);
        } else {
          await refreshUser();
        }
        router.replace("/");
      }
    } catch (err) {
      setError(err instanceof ApiClientError ? err.message : "登入失敗，請稍後再試");
    } finally {
      setLoading(false);
    }
  };

  const handleVerify2FA = async (e: FormEvent) => {
    e.preventDefault();
    if (!challengeToken) return;
    setError(null);

    const parsed = totpCodeSchema.safeParse({ code: totpCode });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "請輸入驗證碼");
      return;
    }

    setLoading(true);
    try {
      const res = await loginWith2FA(challengeToken, parsed.data.code);
      if (res.user) {
        setAuthenticatedUser(res.user);
      } else {
        await refreshUser();
      }
      router.replace("/");
    } catch (err) {
      setError(err instanceof ApiClientError ? err.message : "2FA 驗證失敗");
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="mx-auto mt-12 max-w-md rounded-2xl border border-slate-800 bg-[#111827] p-6 shadow-xl">
      <h1 className="text-xl font-semibold text-amber-400">
        {challengeToken ? "雙重驗證 (2FA)" : "登入 Aurelia"}
      </h1>
      <p className="mt-1 text-sm text-slate-400">
        {challengeToken
          ? "請輸入驗證器 App 的 6 碼動態驗證碼，或一次性備用救援碼。"
          : "登入以管理您的個人帳務、投資組合與 AI 智慧助理。"}
      </p>

      {error && (
        <div role="alert" className="mt-4 rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-sm text-rose-300">
          {error}
        </div>
      )}

      {!challengeToken ? (
        <form onSubmit={handleLogin} className="mt-6 space-y-4">
          <div>
            <label htmlFor="email" className="block text-xs font-medium text-slate-300">
              Email
            </label>
            <input
              id="email"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              required
              className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-slate-100 focus:border-amber-400 focus:outline-none"
            />
          </div>
          <div>
            <label htmlFor="password" className="block text-xs font-medium text-slate-300">
              密碼
            </label>
            <input
              id="password"
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
              className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-slate-100 focus:border-amber-400 focus:outline-none"
            />
          </div>
          <button
            type="submit"
            disabled={loading}
            className="w-full rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
          >
            {loading ? "登入中..." : "登入"}
          </button>
        </form>
      ) : (
        <form onSubmit={handleVerify2FA} className="mt-6 space-y-4">
          <div>
            <label htmlFor="totp" className="block text-xs font-medium text-slate-300">
              6 碼 TOTP 或備用救援碼
            </label>
            <input
              id="totp"
              type="text"
              value={totpCode}
              onChange={(e) => setTotpCode(e.target.value)}
              placeholder="123456 或 ABCD-EFGH"
              required
              className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 font-mono text-sm text-slate-100 focus:border-amber-400 focus:outline-none"
            />
          </div>
          <button
            type="submit"
            disabled={loading}
            className="w-full rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
          >
            {loading ? "驗證中..." : "驗證並登入"}
          </button>
        </form>
      )}

      <p className="mt-6 text-center text-xs text-slate-400">
        還沒有帳號？{" "}
        <Link href="/register" className="text-amber-400 hover:underline">
          建立新帳號
        </Link>
      </p>
    </div>
  );
}

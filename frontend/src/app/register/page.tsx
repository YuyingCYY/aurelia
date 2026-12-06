"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";
import { useAuth } from "@/components/providers/auth-provider";
import { ApiClientError } from "@/lib/api-client";
import { register, registerSchema } from "@/lib/auth";

export default function RegisterPage() {
  const router = useRouter();
  const { setAuthenticatedUser, refreshUser } = useAuth();
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    const parsed = registerSchema.safeParse({ email, password, display_name: displayName });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "請檢查輸入欄位");
      return;
    }

    setLoading(true);
    try {
      const res = await register(parsed.data.email, parsed.data.password, parsed.data.display_name);
      if (res.user) {
        setAuthenticatedUser(res.user);
      } else {
        await refreshUser();
      }
      router.replace("/");
    } catch (err) {
      setError(err instanceof ApiClientError ? err.message : "註冊失敗，請稍後再試");
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="mx-auto mt-12 max-w-md rounded-2xl border border-slate-800 bg-[#111827] p-6 shadow-xl">
      <h1 className="text-xl font-semibold text-amber-400">建立 Aurelia 帳號</h1>
      <p className="mt-1 text-sm text-slate-400">密碼採 Argon2id 雜湊儲存，建議註冊後立即啟用 2FA。</p>

      {error && (
        <div role="alert" className="mt-4 rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-sm text-rose-300">
          {error}
        </div>
      )}

      <form onSubmit={handleSubmit} className="mt-6 space-y-4">
        <div>
          <label htmlFor="displayName" className="block text-xs font-medium text-slate-300">
            顯示名稱
          </label>
          <input
            id="displayName"
            type="text"
            value={displayName}
            onChange={(e) => setDisplayName(e.target.value)}
            required
            className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-slate-100 focus:border-amber-400 focus:outline-none"
          />
        </div>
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
            密碼（至少 8 碼）
          </label>
          <input
            id="password"
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            minLength={8}
            required
            className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-slate-100 focus:border-amber-400 focus:outline-none"
          />
        </div>
        <button
          type="submit"
          disabled={loading}
          className="w-full rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
        >
          {loading ? "建立中..." : "註冊帳號"}
        </button>
      </form>

      <p className="mt-6 text-center text-xs text-slate-400">
        已有帳號？{" "}
        <Link href="/login" className="text-amber-400 hover:underline">
          前往登入
        </Link>
      </p>
    </div>
  );
}

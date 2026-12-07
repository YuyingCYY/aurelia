import { z } from "zod";
import { apiFetch, ApiClientError } from "./api-client";

export interface UserProfile {
  id: string;
  email: string;
  display_name: string;
  base_currency: string;
  timezone: string;
  totp_enabled: boolean;
}

export interface AuthResponse {
  requires_2fa: boolean;
  challenge_token?: string;
  access_token?: string;
  user?: UserProfile;
}

export interface ActiveSession {
  id: string;
  device_info: string;
  ip_address: string;
  expires_at: string;
  created_at: string;
}

export const loginSchema = z.object({
  email: z.string().email("請輸入有效的 Email"),
  password: z.string().min(1, "請輸入密碼"),
});

export const registerSchema = z.object({
  email: z.string().email("請輸入有效的 Email"),
  password: z.string().min(8, "密碼長度至少需要 8 個字元"),
  display_name: z.string().min(1, "請輸入顯示名稱").max(100),
});

export const totpCodeSchema = z.object({
  code: z.string().trim().min(6, "請輸入 6 碼驗證碼或備用救援碼"),
});

// Keep Access Token in memory only (never localStorage) to mitigate XSS theft.
let accessTokenMemory: string | null = null;
let inflightRefresh: Promise<string | null> | null = null;

export function getAccessToken(): string | null {
  return accessTokenMemory;
}

export function setAccessToken(token: string | null): void {
  accessTokenMemory = token;
}

export async function silentRefresh(): Promise<string | null> {
  if (inflightRefresh) {
    return inflightRefresh;
  }
  inflightRefresh = (async () => {
    try {
      const res = await apiFetch<AuthResponse>("/auth/refresh", { method: "POST" });
      accessTokenMemory = res.access_token ?? null;
      return accessTokenMemory;
    } catch {
      accessTokenMemory = null;
      return null;
    } finally {
      inflightRefresh = null;
    }
  })();
  return inflightRefresh;
}

// authFetch attaches the in-memory Bearer token and retries once after silent refresh on 401.
export async function authFetch<T>(path: string, init: RequestInit = {}): Promise<T> {
  const exec = (token: string | null) => {
    const headers = new Headers(init.headers);
    if (token) {
      headers.set("Authorization", `Bearer ${token}`);
    }
    return apiFetch<T>(path, { ...init, headers });
  };

  try {
    return await exec(accessTokenMemory);
  } catch (err) {
    if (err instanceof ApiClientError && err.status === 401) {
      const refreshed = await silentRefresh();
      if (refreshed) {
        return exec(refreshed);
      }
    }
    throw err;
  }
}

export async function login(email: string, password: string): Promise<AuthResponse> {
  const res = await apiFetch<AuthResponse>("/auth/login", {
    method: "POST",
    body: JSON.stringify({ email, password }),
  });
  if (res.access_token) {
    setAccessToken(res.access_token);
  }
  return res;
}

export async function loginWith2FA(challengeToken: string, code: string): Promise<AuthResponse> {
  const res = await apiFetch<AuthResponse>("/auth/login/2fa", {
    method: "POST",
    body: JSON.stringify({ challenge_token: challengeToken, code }),
  });
  if (res.access_token) {
    setAccessToken(res.access_token);
  }
  return res;
}

export async function register(email: string, password: string, displayName: string): Promise<AuthResponse> {
  const res = await apiFetch<AuthResponse>("/auth/register", {
    method: "POST",
    body: JSON.stringify({ email, password, display_name: displayName }),
  });
  if (res.access_token) {
    setAccessToken(res.access_token);
  }
  return res;
}

export async function fetchCurrentUser(): Promise<UserProfile> {
  return authFetch<UserProfile>("/auth/me");
}

export async function logout(): Promise<void> {
  await apiFetch("/auth/logout", { method: "POST" });
  setAccessToken(null);
}

import { afterEach, describe, expect, it, vi } from "vitest";
import { authFetch, getAccessToken, loginSchema, registerSchema, setAccessToken } from "@/lib/auth";

describe("auth schemas & silent refresh", () => {
  afterEach(() => {
    setAccessToken(null);
    vi.restoreAllMocks();
  });

  it("validates login and register inputs with Zod", () => {
    expect(loginSchema.safeParse({ email: "not-an-email", password: "abc" }).success).toBe(false);
    expect(registerSchema.safeParse({ email: "a@b.com", password: "short", display_name: "A" }).success).toBe(false);
    expect(registerSchema.safeParse({ email: "a@b.com", password: "longenough", display_name: "Alice" }).success).toBe(true);
  });

  it("automatically refreshes access token on 401 and retries original request", async () => {
    setAccessToken("expired-token");

    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      // 1. Original /auth/me returns 401
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({ success: false, error: { code: "UNAUTHORIZED", message: "expired", details: [] } }),
          { status: 401, headers: { "Content-Type": "application/json" } },
        ),
      )
      // 2. /auth/refresh succeeds with new access token
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({ success: true, data: { requires_2fa: false, access_token: "fresh-token" } }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        ),
      )
      // 3. Retried /auth/me succeeds
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({ success: true, data: { id: "u1", email: "alice@aurelia.app" } }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        ),
      );

    const me = await authFetch<{ id: string; email: string }>("/auth/me");
    expect(me.email).toBe("alice@aurelia.app");
    expect(getAccessToken()).toBe("fresh-token");
    expect(fetchMock).toHaveBeenCalledTimes(3);
  });
});

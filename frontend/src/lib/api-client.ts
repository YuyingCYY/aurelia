const API_BASE_URL = process.env.NEXT_PUBLIC_API_BASE_URL ?? "/api/v1";

export interface ApiErrorBody {
  code: string;
  message: string;
  details: unknown[];
}

export interface ApiEnvelope<T> {
  success: boolean;
  data?: T;
  meta?: {
    page: number;
    page_size: number;
    total: number;
  };
  error?: ApiErrorBody;
}

export class ApiClientError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
    message: string,
    public readonly details: unknown[] = [],
  ) {
    super(message);
    this.name = "ApiClientError";
  }
}

export async function apiFetch<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (!headers.has("Content-Type") && init.body) {
    headers.set("Content-Type", "application/json");
  }

  const res = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    headers,
    credentials: "include",
  });

  const payload = (await res.json()) as ApiEnvelope<T>;
  if (!res.ok || !payload.success) {
    throw new ApiClientError(
      res.status,
      payload.error?.code ?? "UNKNOWN_ERROR",
      payload.error?.message ?? `HTTP ${res.status}`,
      payload.error?.details ?? [],
    );
  }

  return payload.data as T;
}

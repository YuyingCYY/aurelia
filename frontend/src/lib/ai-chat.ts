import { ApiClientError, type ApiEnvelope } from "./api-client";
import { authFetch, getAccessToken } from "./auth";

const API_BASE = process.env.NEXT_PUBLIC_API_BASE_URL ?? "/api/v1";

export const MAX_RECEIPT_IMAGE_BYTES = 5 * 1024 * 1024;
export const ALLOWED_RECEIPT_MIMES = ["image/jpeg", "image/png", "image/webp"] as const;

export interface ReceiptParseResult {
  is_receipt: boolean;
  confidence: "HIGH" | "MEDIUM" | "LOW";
  merchant: string;
  amount: string;
  currency: string;
  tx_date: string;
  suggested_category: string;
  suggested_category_id?: string;
  note: string;
  items: string[];
  warning?: string;
}

export function validateReceiptFile(file: Pick<File, "size" | "type">): string | null {
  if (file.size <= 0) {
    return "上傳的收據檔案為空。";
  }
  if (file.size > MAX_RECEIPT_IMAGE_BYTES) {
    return "檔案大小超過 5MB 上限，請壓縮後再上傳。";
  }
  if (!ALLOWED_RECEIPT_MIMES.includes(file.type as (typeof ALLOWED_RECEIPT_MIMES)[number])) {
    return "僅支援 JPEG、PNG 或 WebP 格式的收據照片。";
  }
  return null;
}

export interface ConversationItem {
  id: string;
  title: string;
  created_at: string;
  updated_at: string;
}

export interface TokenUsage {
  prompt_tokens: number;
  candidates_tokens: number;
  total_tokens: number;
}

export interface CitationItem {
  title: string;
  uri: string;
}

export interface ChatMessageItem {
  id: string;
  role: "USER" | "ASSISTANT" | "TOOL";
  content: string;
  tool_calls?: Array<{ name: string; args?: Record<string, unknown> }>;
  token_usage?: TokenUsage;
  citations?: CitationItem[];
  created_at: string;
}

export interface StreamCallbacks {
  onToolStart?: (tool: string) => void;
  onToolEnd?: (tool: string, hasError: boolean) => void;
  onToken?: (delta: string) => void;
  onDone?: (msg: ChatMessageItem, citations: CitationItem[]) => void;
  onError?: (code: string, message: string) => void;
}

/**
 * Parses an SSE ReadableStream chunk-by-chunk and dispatches typed Aurelia AI events.
 * Exported separately so unit tests can feed synthetic SSE streams cleanly.
 */
export async function consumeAISSEStream(
  reader: ReadableStreamDefaultReader<Uint8Array>,
  callbacks: StreamCallbacks
): Promise<void> {
  const decoder = new TextDecoder();
  let buffer = "";

  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });

    let sepIndex = buffer.indexOf("\n\n");
    while (sepIndex !== -1) {
      const rawBlock = buffer.slice(0, sepIndex);
      buffer = buffer.slice(sepIndex + 2);
      sepIndex = buffer.indexOf("\n\n");

      let eventType = "message";
      const dataLines: string[] = [];
      for (const line of rawBlock.split("\n")) {
        const trimmed = line.trim();
        if (trimmed.startsWith("event:")) {
          eventType = trimmed.slice(6).trim();
        } else if (trimmed.startsWith("data:")) {
          dataLines.push(trimmed.slice(5).trim());
        }
      }
      if (dataLines.length === 0) continue;

      let parsed: Record<string, unknown>;
      try {
        parsed = JSON.parse(dataLines.join("\n")) as Record<string, unknown>;
      } catch {
        continue;
      }

      switch (eventType) {
        case "tool_start":
          callbacks.onToolStart?.(String(parsed.tool ?? ""));
          break;
        case "tool_end":
          callbacks.onToolEnd?.(String(parsed.tool ?? ""), Boolean(parsed.has_error));
          break;
        case "token":
          callbacks.onToken?.(String(parsed.text ?? ""));
          break;
        case "done":
          callbacks.onDone?.(
            parsed.message as ChatMessageItem,
            (parsed.citations as CitationItem[] | undefined) ?? []
          );
          break;
        case "error":
          callbacks.onError?.(
            String(parsed.code ?? "AI_ERROR"),
            String(parsed.message ?? "AI 串流發生錯誤")
          );
          break;
      }
    }
  }
}

export const aiChatApi = {
  listConversations: () => authFetch<ConversationItem[]>("/ai/conversations"),
  createConversation: (title?: string) =>
    authFetch<ConversationItem>("/ai/conversations", {
      method: "POST",
      body: JSON.stringify({ title: title ?? "新對話" }),
    }),
  listMessages: (convId: string) =>
    authFetch<ChatMessageItem[]>(`/ai/conversations/${convId}/messages`),
  deleteConversation: (convId: string) =>
    authFetch<{ deleted: boolean }>(`/ai/conversations/${convId}`, {
      method: "DELETE",
    }),
  streamChat: async (
    convId: string,
    content: string,
    callbacks: StreamCallbacks,
    options?: { enableGoogleSearch?: boolean; signal?: AbortSignal }
  ): Promise<void> => {
    const token = getAccessToken();
    const res = await fetch(`${API_BASE}/ai/conversations/${convId}/chat`, {
      method: "POST",
      credentials: "include",
      signal: options?.signal,
      headers: {
        "Content-Type": "application/json",
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
      },
      body: JSON.stringify({
        content,
        enable_google_search: Boolean(options?.enableGoogleSearch),
      }),
    });

    if (!res.ok) {
      const msg = `AI 請求失敗 (${res.status})`;
      try {
        const errJson = (await res.json()) as { error?: { code?: string; message?: string } };
        if (errJson.error?.message) {
          callbacks.onError?.(errJson.error.code ?? "HTTP_ERROR", errJson.error.message);
          return;
        }
      } catch {
        // ignore JSON parse errors
      }
      callbacks.onError?.("HTTP_ERROR", msg);
      return;
    }

    if (!res.body) {
      callbacks.onError?.("EMPTY_STREAM", "伺服器未回傳串流資料");
      return;
    }
    await consumeAISSEStream(res.body.getReader(), callbacks);
  },
  parseReceipt: async (file: File): Promise<ReceiptParseResult> => {
    const formData = new FormData();
    formData.append("file", file);

    const token = getAccessToken();
    const res = await fetch(`${API_BASE}/ai/receipt-parse`, {
      method: "POST",
      credentials: "include",
      headers: token ? { Authorization: `Bearer ${token}` } : undefined,
      body: formData,
    });

    const payload = (await res.json()) as ApiEnvelope<ReceiptParseResult>;
    if (!res.ok || !payload.success || !payload.data) {
      throw new ApiClientError(
        res.status,
        payload.error?.code ?? "RECEIPT_OCR_ERROR",
        payload.error?.message ?? `收據辨識失敗 (${res.status})`,
        payload.error?.details ?? [],
      );
    }
    return payload.data;
  },
};

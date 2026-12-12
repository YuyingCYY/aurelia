import { z } from "zod";
import { authFetch } from "./auth";

export interface AISettingsData {
  has_api_key: boolean;
  masked_api_key: string;
  preferred_model: string;
  available_models: string[];
}

export interface AIModelOption {
  id: string;
  display_name: string;
  description?: string;
}

export interface AIModelsResponse {
  models: AIModelOption[];
  source: "live" | "fallback";
}

export interface AITestResult {
  connected: boolean;
  model: string;
  message: string;
}

export const GEMINI_MODEL_ID_REGEX = /^gemini-[a-z0-9][a-z0-9._-]{1,56}$/;

export const updateAISettingsSchema = z.object({
  api_key: z
    .string()
    .trim()
    .refine(
      (v) => v === "" || (v.length >= 12 && v.length <= 256 && !/\s/.test(v)),
      "Gemini API Key 長度需為 12–256 字元且不可包含空白"
    )
    .optional(),
  preferred_model: z
    .string()
    .trim()
    .regex(GEMINI_MODEL_ID_REGEX, "請輸入有效的 Gemini 模型代碼（須以 gemini- 開頭，例如 gemini-3.5-flash-lite）"),
});

export type UpdateAISettingsPayload = z.infer<typeof updateAISettingsSchema>;

export const aiSettingsApi = {
  get: () => authFetch<AISettingsData>("/settings/ai"),
  listModels: () => authFetch<AIModelsResponse>("/settings/ai/models"),
  update: (payload: UpdateAISettingsPayload) =>
    authFetch<AISettingsData>("/settings/ai", {
      method: "PUT",
      body: JSON.stringify({
        api_key: payload.api_key && payload.api_key.length > 0 ? payload.api_key : undefined,
        preferred_model: payload.preferred_model,
      }),
    }),
  deleteKey: () =>
    authFetch<{ deleted: boolean }>("/settings/ai/key", {
      method: "DELETE",
    }),
  testConnection: (payload?: { api_key?: string; model?: string }) =>
    authFetch<AITestResult>("/settings/ai/test", {
      method: "POST",
      body: JSON.stringify(payload ?? {}),
    }),
};

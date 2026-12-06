import { describe, expect, it } from "vitest";
import { updateAISettingsSchema } from "../ai-settings";

describe("updateAISettingsSchema", () => {
  it("accepts model-only update without api_key", () => {
    const parsed = updateAISettingsSchema.safeParse({
      api_key: "",
      preferred_model: "gemini-2.5-flash",
    });
    expect(parsed.success).toBe(true);
  });

  it("rejects short or whitespace-containing api_key and unsupported models", () => {
    expect(
      updateAISettingsSchema.safeParse({
        api_key: "short",
        preferred_model: "gemini-2.5-pro",
      }).success
    ).toBe(false);

    expect(
      updateAISettingsSchema.safeParse({
        api_key: "AIzaSy valid key with space",
        preferred_model: "gemini-2.5-pro",
      }).success
    ).toBe(false);

    expect(
      updateAISettingsSchema.safeParse({
        api_key: "AIzaSyTestKey1234567890",
        preferred_model: "gpt-4o",
      }).success
    ).toBe(false);
  });
});

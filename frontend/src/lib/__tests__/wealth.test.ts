import { describe, expect, it } from "vitest";
import { upsertBudgetSchema } from "../wealth";

describe("upsertBudgetSchema", () => {
  it("accepts a valid overall monthly budget with default alert_threshold", () => {
    const parsed = upsertBudgetSchema.safeParse({
      category_id: null,
      amount: "50000",
      currency: "TWD",
    });
    expect(parsed.success).toBe(true);
    if (parsed.success) {
      expect(parsed.data.alert_threshold).toBe(80);
      expect(parsed.data.amount).toBe("50000");
    }
  });

  it("rejects zero/negative amount and out-of-range alert thresholds", () => {
    expect(
      upsertBudgetSchema.safeParse({
        amount: "0",
        currency: "TWD",
        alert_threshold: 80,
      }).success
    ).toBe(false);

    expect(
      upsertBudgetSchema.safeParse({
        amount: "10000",
        currency: "TWD",
        alert_threshold: 105,
      }).success
    ).toBe(false);
  });
});

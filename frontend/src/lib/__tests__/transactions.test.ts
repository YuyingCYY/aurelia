import { describe, expect, it } from "vitest";
import { upsertTransactionSchema } from "../transactions";

describe("upsertTransactionSchema", () => {
  it("accepts valid decimal expense", () => {
    const res = upsertTransactionSchema.safeParse({
      type: "EXPENSE",
      amount: "1250.50",
      currency: "TWD",
      tx_date: "2026-12-06",
      tag_ids: [],
    });
    expect(res.success).toBe(true);
  });

  it("rejects zero or negative amount", () => {
    expect(
      upsertTransactionSchema.safeParse({
        type: "EXPENSE",
        amount: "0",
        currency: "TWD",
        tx_date: "2026-12-06",
      }).success,
    ).toBe(false);

    expect(
      upsertTransactionSchema.safeParse({
        type: "EXPENSE",
        amount: "-100",
        currency: "TWD",
        tx_date: "2026-12-06",
      }).success,
    ).toBe(false);
  });

  it("rejects TRANSFER when source and destination accounts are identical", () => {
    const res = upsertTransactionSchema.safeParse({
      type: "TRANSFER",
      amount: "5000",
      currency: "TWD",
      tx_date: "2026-12-06",
      account_id: "acc-1",
      to_account_id: "acc-1",
    });
    expect(res.success).toBe(false);
  });
});

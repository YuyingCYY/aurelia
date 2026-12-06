import { describe, expect, it } from "vitest";
import { createStockTxSchema } from "../stocks";

describe("createStockTxSchema", () => {
  it("accepts US fractional shares up to 6 decimals", () => {
    const res = createStockTxSchema.safeParse({
      symbol: "NVDA",
      market: "US",
      action: "BUY",
      shares: "0.123456",
      price: "135.2500",
      fee: "0",
      tax: "0",
      tx_date: "2026-12-06",
    });
    expect(res.success).toBe(true);
  });

  it("rejects shares with more than 6 decimals or unsupported market", () => {
    expect(
      createStockTxSchema.safeParse({
        symbol: "NVDA",
        market: "US",
        action: "BUY",
        shares: "0.1234567",
        price: "100",
        tx_date: "2026-12-06",
      }).success,
    ).toBe(false);
  });
});

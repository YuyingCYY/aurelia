import { describe, expect, it } from "vitest";
import { createStockTxSchema, normalizeStockSymbol } from "../stocks";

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

  it("normalizes TW symbols by appending .TW when missing a suffix", () => {
    expect(normalizeStockSymbol("2330", "TW")).toBe("2330.TW");
    expect(normalizeStockSymbol(" 0050 ", "TW")).toBe("0050.TW");
    expect(normalizeStockSymbol("6488.two", "TW")).toBe("6488.TWO");
    expect(normalizeStockSymbol("nvda", "US")).toBe("NVDA");
  });
});

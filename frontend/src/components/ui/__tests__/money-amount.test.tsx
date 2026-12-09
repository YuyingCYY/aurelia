import { describe, expect, it } from "vitest";
import { formatMoneyValue } from "../money-amount";

describe("formatMoneyValue", () => {
  it("formats TWD / JPY as clean integers when fractional part is zero", () => {
    expect(formatMoneyValue("65000.0000", "TWD")).toBe("65,000");
    expect(formatMoneyValue("0.0000", "TWD")).toBe("0");
    expect(formatMoneyValue("-1200.0000", "JPY")).toBe("-1,200");
  });

  it("keeps up to 2 significant decimals for TWD currency amounts and up to 4 for unit prices", () => {
    expect(formatMoneyValue("125.5000", "TWD")).toBe("125.5");
    expect(formatMoneyValue("125.2560", "TWD")).toBe("125.26");
    expect(formatMoneyValue("12.3450", "TWD", "unit")).toBe("12.345");
    expect(formatMoneyValue("1050.0000", "TWD", "unit")).toBe("1,050");
  });

  it("formats USD with 2 decimals by default and up to 4 decimals for sub-cent unit prices", () => {
    expect(formatMoneyValue("188.2500", "USD")).toBe("188.25");
    expect(formatMoneyValue("1200.0000", "USD")).toBe("1,200.00");
    expect(formatMoneyValue("188.2500", "USD", "unit")).toBe("188.25");
    expect(formatMoneyValue("0.1234", "USD", "unit")).toBe("0.1234");
  });

  it("handles rounding carry and avoids negative zero", () => {
    expect(formatMoneyValue("999.9999", "TWD")).toBe("1,000");
    expect(formatMoneyValue("-0.0000", "USD")).toBe("0.00");
  });
});

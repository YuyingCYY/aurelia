import { describe, expect, it } from "vitest";
import { createIncomeProfileSchema, createRecurringSchema } from "../cashflow";

describe("cashflow schemas", () => {
  it("validates recurring rule billing_day 1..31 and decimal amount", () => {
    expect(
      createRecurringSchema.safeParse({
        name: "車貸",
        amount: "15000.00",
        currency: "TWD",
        frequency: "MONTHLY",
        billing_day: 31,
        start_date: "2026-01-01",
        is_loan: true,
        total_installments: 60,
        paid_installments: 12,
      }).success,
    ).toBe(true);

    expect(
      createRecurringSchema.safeParse({
        name: "Invalid Day",
        amount: "100",
        currency: "TWD",
        frequency: "MONTHLY",
        billing_day: 32,
        start_date: "2026-01-01",
      }).success,
    ).toBe(false);
  });

  it("validates monthly and annual income profiles", () => {
    expect(
      createIncomeProfileSchema.safeParse({
        name: "本業年薪",
        pay_type: "ANNUAL",
        base_amount: "1400000",
        annual_months: "14",
        pay_day: 5,
        currency: "TWD",
      }).success,
    ).toBe(true);
  });
});

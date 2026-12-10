import { describe, expect, it } from "vitest";
import { formatLineSettlementSummary, type TripDetail } from "../trips";

describe("formatLineSettlementSummary", () => {
  it("formats a clean LINE-friendly settlement summary", () => {
    const detail: TripDetail = {
      trip: {
        id: "t1",
        title: "東京五天四夜",
        destination: "東京",
        base_currency: "TWD",
        status: "SETTLED",
        note: "",
        participant_count: 2,
        expense_count: 1,
        total_expense: "6000.0000",
        my_share: "3000.0000",
        created_at: "2026-12-01T00:00:00Z",
      },
      participants: [
        { id: "p1", name: "我", is_me: true, sort_order: 0 },
        { id: "p2", name: "小明", is_me: false, sort_order: 1 },
      ],
      expenses: [],
      preview: {
        base_currency: "TWD",
        participant_count: 2,
        expense_count: 1,
        total_expense: "6000.0000",
        my_share: "3000.0000",
        my_paid: "6000.0000",
        my_net_balance: "3000.0000",
        balances: [
          { participant_id: "p1", name: "我", is_me: true, total_paid: "6000.0000", total_owed: "3000.0000", net_balance: "3000.0000" },
          { participant_id: "p2", name: "小明", is_me: false, total_paid: "0.0000", total_owed: "3000.0000", net_balance: "-3000.0000" },
        ],
        transfers: [
          { from_participant_id: "p2", from_participant_name: "小明", to_participant_id: "p1", to_participant_name: "我", amount: "3000.0000", currency: "TWD" },
        ],
      },
      settlements: [
        { id: "s1", from_participant_id: "p2", from_participant_name: "小明", to_participant_id: "p1", to_participant_name: "我", amount: "3000.0000", currency: "TWD", is_paid: true },
      ],
    };

    const text = formatLineSettlementSummary(detail);
    expect(text).toContain("東京五天四夜（東京）");
    expect(text).toContain("總花費：TWD 6,000");
    expect(text).toContain("小明 → 我：TWD 3,000 [已轉帳]");
  });
});

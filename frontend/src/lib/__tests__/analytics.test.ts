import { describe, expect, it } from "vitest";
import { resolveTimePresetRange } from "../analytics";

describe("resolveTimePresetRange", () => {
  it("resolves cross-year last_month and last_3_months from January", () => {
    const jan = new Date(2026, 0, 15); // 2026-01-15
    expect(resolveTimePresetRange("last_month", jan)).toEqual({
      start_date: "2025-12-01",
      end_date: "2025-12-31",
    });
    expect(resolveTimePresetRange("last_3_months", jan)).toEqual({
      start_date: "2025-11-01",
      end_date: "2026-01-31",
    });
  });

  it("handles leap year February in this_month and this_year", () => {
    const leapFeb = new Date(2028, 1, 10); // 2028-02-10
    expect(resolveTimePresetRange("this_month", leapFeb)).toEqual({
      start_date: "2028-02-01",
      end_date: "2028-02-29",
    });
    expect(resolveTimePresetRange("this_year", leapFeb)).toEqual({
      start_date: "2028-01-01",
      end_date: "2028-12-31",
    });
  });
});

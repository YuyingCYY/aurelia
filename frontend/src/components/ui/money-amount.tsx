"use client";

import { usePrivacyBlur } from "@/components/providers/privacy-blur-provider";
import { cn } from "@/lib/utils";

const ZERO_DECIMAL_CURRENCIES = new Set(["TWD", "JPY", "KRW", "VND"]);

export type MoneyPrecision = "currency" | "unit";

function addCommas(intPart: string): string {
  return intPart.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
}

/**
 * Pure string-based decimal rounding (round half up) to avoid IEEE-754 float precision loss.
 */
function roundDecimalString(sign: string, intPart: string, fracPart: string, maxDecimals: number): { intPart: string; fracPart: string; sign: string } {
  if (fracPart.length <= maxDecimals) {
    return { sign, intPart, fracPart };
  }
  const keep = fracPart.slice(0, maxDecimals);
  const nextDigit = Number(fracPart[maxDecimals] ?? "0");
  if (nextDigit < 5) {
    return { sign, intPart, fracPart: keep };
  }

  // Carry +1 across keep + intPart as big integer string
  const combined = (intPart + keep).split("").map((d) => Number(d));
  let carry = 1;
  for (let i = combined.length - 1; i >= 0 && carry > 0; i--) {
    const sum = (combined[i] ?? 0) + carry;
    combined[i] = sum % 10;
    carry = Math.floor(sum / 10);
  }
  let carriedStr = combined.join("");
  if (carry > 0) {
    carriedStr = String(carry) + carriedStr;
  }

  if (maxDecimals === 0) {
    return { sign, intPart: carriedStr, fracPart: "" };
  }
  const splitIdx = carriedStr.length - maxDecimals;
  return {
    sign,
    intPart: carriedStr.slice(0, splitIdx) || "0",
    fracPart: carriedStr.slice(splitIdx),
  };
}

/**
 * Formats a backend NUMERIC decimal string for clean display:
 * - Zero-decimal currencies (TWD, JPY, KRW): show integer when fractional digits are 0 (e.g. 65,000),
 *   otherwise trim trailing zeros up to 2 decimals (or 4 for unit prices).
 * - Other currencies (USD, EUR, HKD, etc.): always show 2 decimals (e.g. 188.25),
 *   and up to 4 significant decimals when precision === "unit" (e.g. 0.1234).
 */
export function formatMoneyValue(
  rawValue: string,
  currency = "TWD",
  precision: MoneyPrecision = "currency",
): string {
  const cleaned = rawValue.trim().replace(/,/g, "");
  const match = /^([+-]?)(\d+)(?:\.(\d+))?$/.exec(cleaned);
  if (!match) {
    return rawValue;
  }

  let sign = match[1] ?? "";
  const rawInt = (match[2] ?? "0").replace(/^0+(?=\d)/, "");
  const rawFrac = match[3] ?? "";

  const isZeroDec = ZERO_DECIMAL_CURRENCIES.has(currency.toUpperCase());
  const maxDecimals = precision === "unit" ? 4 : 2;
  const minDecimals = isZeroDec ? 0 : 2;

  const rounded = roundDecimalString(sign, rawInt, rawFrac, maxDecimals);
  let frac = rounded.fracPart.replace(/0+$/, "");
  if (frac.length < minDecimals) {
    frac = frac.padEnd(minDecimals, "0");
  }

  // Avoid displaying "-0" or "-0.00"
  if (rounded.intPart === "0" && (frac === "" || /^0+$/.test(frac))) {
    sign = "";
  }

  const formattedInt = addCommas(rounded.intPart);
  return frac ? `${sign}${formattedInt}.${frac}` : `${sign}${formattedInt}`;
}

interface MoneyAmountProps {
  value: string;
  currency?: string;
  precision?: MoneyPrecision;
  className?: string;
}

export function MoneyAmount({ value, currency = "TWD", precision = "currency", className }: MoneyAmountProps) {
  const { isBlurred } = usePrivacyBlur();
  const formatted = formatMoneyValue(value, currency, precision);
  const rawTrimmed = value.trim();
  const showAuditTooltip = !isBlurred && formatted !== rawTrimmed;

  return (
    <span
      data-testid="money-amount"
      data-blurred={isBlurred ? "true" : "false"}
      title={showAuditTooltip ? `${currency} ${rawTrimmed}` : undefined}
      className={cn(
        "font-mono tabular-nums transition-[filter] duration-150",
        isBlurred && "select-none blur-sm",
        className,
      )}
    >
      {currency} {formatted}
    </span>
  );
}

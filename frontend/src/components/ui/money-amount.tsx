"use client";

import { usePrivacyBlur } from "@/components/providers/privacy-blur-provider";
import { cn } from "@/lib/utils";

interface MoneyAmountProps {
  value: string;
  currency?: string;
  className?: string;
}

export function MoneyAmount({ value, currency = "TWD", className }: MoneyAmountProps) {
  const { isBlurred } = usePrivacyBlur();

  return (
    <span
      data-testid="money-amount"
      data-blurred={isBlurred ? "true" : "false"}
      className={cn(
        "font-mono tabular-nums transition-[filter] duration-150",
        isBlurred && "select-none blur-sm",
        className,
      )}
    >
      {currency} {value}
    </span>
  );
}

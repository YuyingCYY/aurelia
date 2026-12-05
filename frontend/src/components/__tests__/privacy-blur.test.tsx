import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { PrivacyBlurProvider } from "@/components/providers/privacy-blur-provider";
import { MoneyAmount } from "@/components/ui/money-amount";

describe("PrivacyBlurProvider & MoneyAmount", () => {
  it("toggles blur state when pressing 'p' outside inputs", () => {
    render(
      <PrivacyBlurProvider>
        <MoneyAmount value="12,500.50" />
        <input aria-label="note-input" />
      </PrivacyBlurProvider>,
    );

    const amount = screen.getByTestId("money-amount");
    expect(amount).toHaveAttribute("data-blurred", "false");

    fireEvent.keyDown(window, { key: "p" });
    expect(amount).toHaveAttribute("data-blurred", "true");

    // Typing 'p' inside an input must NOT toggle privacy blur
    const input = screen.getByLabelText("note-input");
    fireEvent.keyDown(input, { key: "p" });
    expect(amount).toHaveAttribute("data-blurred", "true");

    fireEvent.keyDown(window, { key: "P" });
    expect(amount).toHaveAttribute("data-blurred", "false");
  });
});

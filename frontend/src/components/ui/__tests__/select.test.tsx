import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { Select } from "../select";

describe("Select", () => {
  const options = [
    { value: "TWD", label: "新台幣 (TWD)" },
    { value: "USD", label: "美元 (USD)" },
    { value: "JPY", label: "日圓 (JPY)" },
  ];

  it("opens dropdown, selects an option, and closes on selection", () => {
    const onChange = vi.fn();
    render(<Select value="TWD" onChange={onChange} options={options} ariaLabel="幣別選擇" />);

    const trigger = screen.getByRole("button", { name: "幣別選擇" });
    expect(trigger).toHaveAttribute("aria-expanded", "false");
    expect(trigger).toHaveTextContent("新台幣 (TWD)");

    fireEvent.click(trigger);
    expect(trigger).toHaveAttribute("aria-expanded", "true");

    fireEvent.click(screen.getByRole("option", { name: "美元 (USD)" }));
    expect(onChange).toHaveBeenCalledWith("USD");
    expect(trigger).toHaveAttribute("aria-expanded", "false");
  });

  it("closes when Escape is pressed", () => {
    render(<Select value="TWD" onChange={() => {}} options={options} ariaLabel="幣別選擇" />);
    const trigger = screen.getByRole("button", { name: "幣別選擇" });
    fireEvent.click(trigger);
    expect(trigger).toHaveAttribute("aria-expanded", "true");

    fireEvent.keyDown(document, { key: "Escape" });
    expect(trigger).toHaveAttribute("aria-expanded", "false");
  });
});

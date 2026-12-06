import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { TagPicker } from "../tag-picker";

describe("TagPicker", () => {
  it("toggles tag selection and supports quick-creating a new tag", async () => {
    const onChange = vi.fn();
    const onQuickCreate = vi.fn().mockResolvedValue({ id: "t3", name: "日本行", color: "" });

    render(
      <TagPicker
        tags={[
          { id: "t1", name: "出差", color: "" },
          { id: "t2", name: "聚餐", color: "" },
        ]}
        selectedIds={["t1"]}
        onChange={onChange}
        onQuickCreate={onQuickCreate}
      />,
    );

    fireEvent.click(screen.getByText("#聚餐"));
    expect(onChange).toHaveBeenCalledWith(["t1", "t2"]);

    const input = screen.getByLabelText("快速新增標籤");
    fireEvent.change(input, { target: { value: "日本行" } });
    fireEvent.submit(input.closest("form")!);

    await waitFor(() => {
      expect(onQuickCreate).toHaveBeenCalledWith("日本行");
      expect(onChange).toHaveBeenCalledWith(["t1", "t3"]);
    });
  });
});

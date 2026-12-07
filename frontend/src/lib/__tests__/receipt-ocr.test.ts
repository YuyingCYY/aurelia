import { describe, expect, it } from "vitest";
import { MAX_RECEIPT_IMAGE_BYTES, validateReceiptFile } from "../ai-chat";

describe("validateReceiptFile", () => {
  it("accepts valid JPEG, PNG, and WebP files within 5MB", () => {
    expect(validateReceiptFile({ size: 1024, type: "image/jpeg" })).toBeNull();
    expect(validateReceiptFile({ size: 2048, type: "image/png" })).toBeNull();
    expect(validateReceiptFile({ size: MAX_RECEIPT_IMAGE_BYTES, type: "image/webp" })).toBeNull();
  });

  it("rejects empty files and oversized files", () => {
    expect(validateReceiptFile({ size: 0, type: "image/jpeg" })).toContain("為空");
    expect(validateReceiptFile({ size: MAX_RECEIPT_IMAGE_BYTES + 1, type: "image/png" })).toContain("5MB");
  });

  it("rejects unsupported MIME types", () => {
    expect(validateReceiptFile({ size: 512, type: "application/pdf" })).toContain("JPEG");
    expect(validateReceiptFile({ size: 512, type: "image/gif" })).toContain("JPEG");
  });
});

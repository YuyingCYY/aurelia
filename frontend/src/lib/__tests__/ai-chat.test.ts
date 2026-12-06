import { describe, expect, it } from "vitest";
import { consumeAISSEStream, type ChatMessageItem } from "../ai-chat";

function makeStream(chunks: string[]): ReadableStreamDefaultReader<Uint8Array> {
  const encoder = new TextEncoder();
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const c of chunks) {
        controller.enqueue(encoder.encode(c));
      }
      controller.close();
    },
  });
  return stream.getReader();
}

describe("consumeAISSEStream", () => {
  it("dispatches tool_start -> tool_end -> token concatenation -> done cleanly", async () => {
    const events: string[] = [];
    let streamedText = "";
    let finalMsg: ChatMessageItem | null = null;

    const reader = makeStream([
      'event: tool_start\ndata: {"tool":"get_expense_analytics"}\n\n',
      'event: tool_end\ndata: {"tool":"get_expense_analytics","has_error":false}\n\n',
      'event: token\ndata: {"text":"本月總花費為 "}\n\n',
      'event: token\ndata: {"text":"24,000 TWD。"}\n\n',
      'event: done\ndata: {"message":{"id":"m1","role":"ASSISTANT","content":"本月總花費為 24,000 TWD。","created_at":"2026-12-06T00:00:00Z"},"citations":[]}\n\n',
    ]);

    await consumeAISSEStream(reader, {
      onToolStart: (t) => events.push(`start:${t}`),
      onToolEnd: (t, hasErr) => events.push(`end:${t}:${hasErr}`),
      onToken: (d) => {
        streamedText += d;
      },
      onDone: (m) => {
        finalMsg = m;
        events.push("done");
      },
    });

    expect(events).toEqual([
      "start:get_expense_analytics",
      "end:get_expense_analytics:false",
      "done",
    ]);
    expect(streamedText).toBe("本月總花費為 24,000 TWD。");
    expect(finalMsg).not.toBeNull();
  });

  it("propagates SSE error events cleanly", async () => {
    let errCode = "";
    let errMsg = "";
    const reader = makeStream([
      'event: error\ndata: {"code":"AI_KEY_NOT_CONFIGURED","message":"請先設定金鑰"}\n\n',
    ]);

    await consumeAISSEStream(reader, {
      onError: (code, msg) => {
        errCode = code;
        errMsg = msg;
      },
    });

    expect(errCode).toBe("AI_KEY_NOT_CONFIGURED");
    expect(errMsg).toBe("請先設定金鑰");
  });
});

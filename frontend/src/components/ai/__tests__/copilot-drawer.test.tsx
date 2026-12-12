import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { CopilotDrawer } from "../copilot-drawer";
import { aiChatApi } from "@/lib/ai-chat";

vi.mock("@/components/providers/copilot-provider", () => ({
  useCopilot: () => ({
    isOpen: true,
    closeDrawer: vi.fn(),
    pendingPrompt: null,
    clearPendingPrompt: vi.fn(),
  }),
}));

vi.mock("@/lib/ai-chat", () => ({
  aiChatApi: {
    listConversations: vi.fn(),
    createConversation: vi.fn(),
    listMessages: vi.fn(),
    deleteConversation: vi.fn(),
    streamChat: vi.fn(),
  },
}));

function renderDrawer() {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={qc}>
      <CopilotDrawer />
    </QueryClientProvider>
  );
}

describe("CopilotDrawer", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(aiChatApi.listConversations).mockResolvedValue([
      {
        id: "conv-1",
        title: "舊對話紀錄",
        created_at: "2026-12-12T00:00:00Z",
        updated_at: "2026-12-12T00:00:00Z",
      },
    ]);
    vi.mocked(aiChatApi.listMessages).mockResolvedValue([
      {
        id: "msg-1",
        role: "USER",
        content: "先前的提問",
        created_at: "2026-12-12T00:00:00Z",
      },
    ]);
  });

  it("stays in a fresh new conversation after clicking the + button", async () => {
    renderDrawer();

    await waitFor(() => {
      expect(screen.getByText("先前的提問")).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole("button", { name: "開新對話" }));

    await waitFor(() => {
      expect(screen.queryByText("先前的提問")).not.toBeInTheDocument();
      expect(screen.getByText("新對話")).toBeInTheDocument();
    });
  });

  it("shows the AI thinking loading indicator while waiting for streamed tokens", async () => {
    let resolveStream!: () => void;
    vi.mocked(aiChatApi.streamChat).mockImplementation(
      () =>
        new Promise<void>((resolve) => {
          resolveStream = resolve;
        })
    );

    renderDrawer();

    await waitFor(() => {
      expect(screen.getByText("先前的提問")).toBeInTheDocument();
    });

    const input = screen.getByPlaceholderText("輸入您的財務問題...");
    fireEvent.change(input, { target: { value: "幫我分析本月支出" } });
    fireEvent.click(screen.getByRole("button", { name: "送出訊息" }));

    await waitFor(() => {
      expect(screen.getByText("AI 正在思考回覆中")).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "停止生成" })).toBeInTheDocument();
    });

    resolveStream();
  });
});

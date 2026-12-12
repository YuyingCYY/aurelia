"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2, Plus, Send, Sparkles, Square, Trash2, Wrench, X } from "lucide-react";
import { useCopilot } from "@/components/providers/copilot-provider";
import { aiChatApi, type ChatMessageItem, type CitationItem } from "@/lib/ai-chat";

const TOOL_LABELS: Record<string, string> = {
  get_expense_analytics: "月度花費分析",
  get_cashflow_overview: "現金流、貸款與預算",
  get_stock_portfolio: "台美股投資組合",
  get_holding_detail: "個股持倉明細",
  get_trips_overview: "旅遊與分帳紀錄",
};

function renderMarkdownBlocks(text: string) {
  const lines = text.split("\n");
  const blocks: React.ReactNode[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i] ?? "";
    // Markdown table detection
    if (line.includes("|") && i + 1 < lines.length && /^\s*\|?[\s:-]+\|/.test(lines[i + 1] ?? "")) {
      const headerCells = line
        .split("|")
        .map((c) => c.trim())
        .filter(Boolean);
      i += 2; // skip header & separator
      const rows: string[][] = [];
      while (i < lines.length && (lines[i] ?? "").includes("|")) {
        rows.push(
          (lines[i] ?? "")
            .split("|")
            .map((c) => c.trim())
            .filter(Boolean)
        );
        i++;
      }
      blocks.push(
        <div key={`tbl-${i}`} className="my-2 overflow-x-auto rounded-lg border border-slate-700">
          <table className="w-full border-collapse text-left text-xs">
            <thead className="bg-slate-800/80 text-slate-200">
              <tr>
                {headerCells.map((h, idx) => (
                  <th key={idx} className="border-b border-slate-700 px-2.5 py-1.5 font-medium">
                    {h}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800 text-slate-300">
              {rows.map((r, rIdx) => (
                <tr key={rIdx}>
                  {r.map((c, cIdx) => (
                    <td key={cIdx} className="px-2.5 py-1.5 font-mono">
                      {c}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
      continue;
    }

    blocks.push(
      <p key={`ln-${i}`} className="whitespace-pre-wrap leading-relaxed">
        {line}
      </p>
    );
    i++;
  }
  return blocks;
}

export function CopilotDrawer() {
  const qc = useQueryClient();
  const { isOpen, closeDrawer, pendingPrompt, clearPendingPrompt } = useCopilot();

  const [activeConvId, setActiveConvId] = useState<string | null>(null);
  const [isDraftNew, setIsDraftNew] = useState(false);
  const [messages, setMessages] = useState<ChatMessageItem[]>([]);
  const [input, setInput] = useState("");
  const [streamingText, setStreamingText] = useState("");
  const [activeTool, setActiveTool] = useState<string | null>(null);
  const [isStreaming, setIsStreaming] = useState(false);
  const [error, setError] = useState<{ code: string; message: string } | null>(null);

  const abortRef = useRef<AbortController | null>(null);
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const convsQuery = useQuery({
    queryKey: ["ai", "conversations"],
    queryFn: aiChatApi.listConversations,
    enabled: isOpen,
  });

  const loadMessages = useCallback(async (convId: string) => {
    try {
      const list = await aiChatApi.listMessages(convId);
      setMessages(list);
    } catch {
      setMessages([]);
    }
  }, []);

  useEffect(() => {
    if (!isOpen || isDraftNew) return;
    const first = convsQuery.data?.[0];
    if (!activeConvId && first) {
      setActiveConvId(first.id);
      void loadMessages(first.id);
    }
  }, [isOpen, isDraftNew, activeConvId, convsQuery.data, loadMessages]);

  useEffect(() => {
    if (scrollRef.current) {
      scrollRef.current.scrollTop = scrollRef.current.scrollHeight;
    }
  }, [messages, streamingText, activeTool, isStreaming]);

  const deleteConvMut = useMutation({
    mutationFn: aiChatApi.deleteConversation,
    onSuccess: (_, deletedId) => {
      if (activeConvId === deletedId) {
        setActiveConvId(null);
        setMessages([]);
      }
      void qc.invalidateQueries({ queryKey: ["ai", "conversations"] });
    },
  });

  const sendMessage = useCallback(
    async (text: string, enableGoogleSearch = false) => {
      const trimmed = text.trim();
      if (!trimmed || isStreaming) return;

      setError(null);
      setIsStreaming(true);
      setStreamingText("");
      setActiveTool(null);

      let convId = activeConvId;
      try {
        if (!convId) {
          const created = await aiChatApi.createConversation(trimmed.slice(0, 30));
          convId = created.id;
          setActiveConvId(convId);
          setIsDraftNew(false);
          void qc.invalidateQueries({ queryKey: ["ai", "conversations"] });
        }

        const optimisticUserMsg: ChatMessageItem = {
          id: `temp-${Date.now()}`,
          role: "USER",
          content: trimmed,
          created_at: new Date().toISOString(),
        };
        setMessages((prev) => [...prev, optimisticUserMsg]);

        const controller = new AbortController();
        abortRef.current = controller;

        await aiChatApi.streamChat(
          convId,
          trimmed,
          {
            onToolStart: (tool) => setActiveTool(tool),
            onToolEnd: () => setActiveTool(null),
            onToken: (delta) => setStreamingText((prev) => prev + delta),
            onDone: (savedMsg: ChatMessageItem, citations: CitationItem[]) => {
              setMessages((prev) => [...prev, { ...savedMsg, citations }]);
              setStreamingText("");
              setActiveTool(null);
              void qc.invalidateQueries({ queryKey: ["ai", "conversations"] });
            },
            onError: (code, message) => {
              setError({ code, message });
              setStreamingText("");
              setActiveTool(null);
            },
          },
          { enableGoogleSearch, signal: controller.signal }
        );
      } catch (err) {
        if ((err as Error).name !== "AbortError") {
          setError({ code: "NETWORK_ERROR", message: "無法連線至 AI 服務，請稍後再試。" });
        }
      } finally {
        abortRef.current = null;
        setIsStreaming(false);
        setActiveTool(null);
      }
    },
    [activeConvId, isStreaming, qc]
  );

  // Auto-run prompt triggered from Quick Actions
  useEffect(() => {
    if (isOpen && pendingPrompt && !isStreaming) {
      const p = pendingPrompt;
      clearPendingPrompt();
      void sendMessage(p.prompt, p.enableGoogleSearch);
    }
  }, [isOpen, pendingPrompt, isStreaming, clearPendingPrompt, sendMessage]);

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    const val = input;
    setInput("");
    void sendMessage(val);
  };

  const handleAbort = () => {
    abortRef.current?.abort();
    setIsStreaming(false);
    setActiveTool(null);
  };

  const handleNewConversation = () => {
    if (isStreaming) return;
    setIsDraftNew(true);
    setActiveConvId(null);
    setMessages([]);
    setStreamingText("");
    setActiveTool(null);
    setError(null);
    setInput("");
    setTimeout(() => inputRef.current?.focus(), 0);
  };

  if (!isOpen) return null;

  return (
    <div className="fixed inset-0 z-50 flex justify-end bg-black/50 backdrop-blur-[1px]">
      <aside
        aria-label="Aurelia AI Copilot"
        className="flex h-full w-full max-w-md flex-col border-l border-slate-800 bg-[#0f1623] shadow-2xl"
      >
        {/* Header */}
        <header className="flex items-center justify-between border-b border-slate-800 px-4 py-3">
          <div className="flex items-center gap-2">
            <Sparkles className="h-4 w-4 text-amber-400" />
            <h2 className="text-sm font-semibold text-slate-100">Aurelia AI 財務助理</h2>
          </div>
          <div className="flex items-center gap-1.5">
            <button
              type="button"
              onClick={handleNewConversation}
              disabled={isStreaming}
              title="開新對話"
              aria-label="開新對話"
              className="rounded-md p-1.5 text-slate-400 hover:bg-slate-800 hover:text-amber-300 disabled:opacity-40"
            >
              <Plus className="h-4 w-4" />
            </button>
            <button
              type="button"
              onClick={closeDrawer}
              aria-label="關閉 AI 助理"
              className="rounded-md p-1.5 text-slate-400 hover:bg-slate-800 hover:text-slate-100"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        </header>

        {/* Conversation Switcher Bar */}
        {((convsQuery.data && convsQuery.data.length > 0) || isDraftNew) && (
          <div className="flex items-center gap-1.5 overflow-x-auto border-b border-slate-800/80 px-3 py-2 text-xs">
            {isDraftNew && !activeConvId && (
              <span className="inline-flex shrink-0 items-center gap-1 rounded-full border border-amber-500/60 bg-amber-500/15 px-2.5 py-1 text-amber-300">
                <Sparkles className="h-3 w-3" />
                新對話
              </span>
            )}
            {(convsQuery.data ?? []).slice(0, 8).map((conv) => (
              <div
                key={conv.id}
                className={`inline-flex shrink-0 items-center gap-1 rounded-full border px-2.5 py-1 ${
                  activeConvId === conv.id
                    ? "border-amber-500/60 bg-amber-500/15 text-amber-300"
                    : "border-slate-700 bg-slate-900 text-slate-400 hover:text-slate-200"
                }`}
              >
                <button
                  type="button"
                  onClick={() => {
                    setIsDraftNew(false);
                    setActiveConvId(conv.id);
                    setError(null);
                    void loadMessages(conv.id);
                  }}
                  className="max-w-[120px] truncate"
                >
                  {conv.title || "對話"}
                </button>
                <button
                  type="button"
                  onClick={() => deleteConvMut.mutate(conv.id)}
                  aria-label="刪除對話"
                  className="text-slate-500 hover:text-rose-400"
                >
                  <Trash2 className="h-3 w-3" />
                </button>
              </div>
            ))}
          </div>
        )}

        {/* Messages */}
        <div ref={scrollRef} className="flex-1 space-y-3 overflow-y-auto px-4 py-4 text-sm">
          {messages.length === 0 && !streamingText && (
            <div className="rounded-xl border border-slate-800 bg-slate-900/60 p-4 text-xs text-slate-400 space-y-2">
              <p className="font-medium text-slate-200">👋 您好！我是您的個人財務 Copilot</p>
              <p>我可以協助分析您的月度花費、檢視現金流與貸款負擔、或評估台美股投資組合風險。</p>
              <p>
                若尚未綁定金鑰，請先前往{" "}
                <Link href="/settings/ai" onClick={closeDrawer} className="text-amber-300 underline">
                  設定 → AI 助理
                </Link>{" "}
                輸入您的 Gemini API Key。
              </p>
            </div>
          )}

          {messages.map((m) => (
            <div
              key={m.id}
              className={`flex flex-col ${m.role === "USER" ? "items-end" : "items-start"}`}
            >
              <div
                className={`max-w-[90%] rounded-xl px-3.5 py-2.5 text-xs ${
                  m.role === "USER"
                    ? "bg-amber-500 text-slate-950 font-medium"
                    : "border border-slate-800 bg-slate-900/90 text-slate-100"
                }`}
              >
                {m.role === "USER" ? m.content : renderMarkdownBlocks(m.content)}

                {m.citations && m.citations.length > 0 && (
                  <div className="mt-2 border-t border-slate-800 pt-2 space-y-1">
                    <p className="text-[10px] font-medium text-slate-400">參考來源：</p>
                    {m.citations.map((c, idx) => (
                      <a
                        key={idx}
                        href={c.uri}
                        target="_blank"
                        rel="noreferrer"
                        className="block truncate text-[11px] text-sky-400 hover:underline"
                      >
                        • {c.title || c.uri}
                      </a>
                    ))}
                  </div>
                )}

                {m.token_usage && m.token_usage.total_tokens > 0 && (
                  <p className="mt-2 text-[10px] font-mono text-slate-500">
                    Tokens: {m.token_usage.total_tokens} (in {m.token_usage.prompt_tokens} / out{" "}
                    {m.token_usage.candidates_tokens})
                  </p>
                )}
              </div>
            </div>
          ))}

          {activeTool && (
            <div className="inline-flex items-center gap-2 rounded-full border border-sky-500/40 bg-sky-500/10 px-3 py-1 text-xs text-sky-300">
              <Wrench className="h-3.5 w-3.5 animate-spin" />
              <span>正在查詢：{TOOL_LABELS[activeTool] ?? activeTool}…</span>
            </div>
          )}

          {isStreaming && !streamingText && (
            <div role="status" aria-live="polite" className="flex flex-col items-start">
              <div className="inline-flex items-center gap-2.5 rounded-xl border border-amber-500/30 bg-slate-900/90 px-3.5 py-2.5 text-xs text-slate-300">
                <Sparkles className="h-3.5 w-3.5 animate-pulse text-amber-400" />
                <span>{activeTool ? "AI 正在整理查詢結果" : "AI 正在思考回覆中"}</span>
                <span className="inline-flex items-center gap-1" aria-hidden="true">
                  <span className="h-1.5 w-1.5 rounded-full bg-amber-400 animate-bounce [animation-delay:0ms]" />
                  <span className="h-1.5 w-1.5 rounded-full bg-amber-400 animate-bounce [animation-delay:150ms]" />
                  <span className="h-1.5 w-1.5 rounded-full bg-amber-400 animate-bounce [animation-delay:300ms]" />
                </span>
              </div>
            </div>
          )}

          {streamingText && (
            <div className="max-w-[90%] rounded-xl border border-amber-500/30 bg-slate-900/90 px-3.5 py-2.5 text-xs text-slate-100">
              {renderMarkdownBlocks(streamingText)}
              <span className="ml-1 inline-block h-3 w-1.5 animate-pulse bg-amber-400 align-middle" />
            </div>
          )}

          {error && (
            <div role="alert" className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-300 space-y-1">
              <p>{error.message}</p>
              {error.code === "AI_KEY_NOT_CONFIGURED" && (
                <Link href="/settings/ai" onClick={closeDrawer} className="inline-block text-amber-300 underline">
                  前往設定 Gemini API Key →
                </Link>
              )}
            </div>
          )}
        </div>

        {/* Input Form */}
        <form onSubmit={handleSubmit} className="border-t border-slate-800 p-3">
          <div className="flex items-center gap-2">
            <input
              ref={inputRef}
              type="text"
              value={input}
              onChange={(e) => setInput(e.target.value)}
              disabled={isStreaming}
              placeholder="輸入您的財務問題..."
              className="flex-1 rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-slate-100 placeholder:text-slate-500 disabled:opacity-60"
            />
            {isStreaming ? (
              <button
                type="button"
                onClick={handleAbort}
                aria-label="停止生成"
                className="inline-flex items-center gap-1 rounded-lg bg-rose-500 px-3 py-2 text-xs font-semibold text-white hover:bg-rose-400"
              >
                <Square className="h-3.5 w-3.5" />
                停止
              </button>
            ) : (
              <button
                type="submit"
                disabled={!input.trim()}
                aria-label="送出訊息"
                className="inline-flex items-center gap-1 rounded-lg bg-amber-500 px-3 py-2 text-xs font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-40"
              >
                {isStreaming ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Send className="h-3.5 w-3.5" />}
                送出
              </button>
            )}
          </div>
        </form>
      </aside>
    </div>
  );
}

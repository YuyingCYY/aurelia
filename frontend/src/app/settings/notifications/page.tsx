"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Bell, CheckCircle2, Loader2, Send, ShieldCheck, Trash2 } from "lucide-react";
import { ApiClientError } from "@/lib/api-client";
import {
  notificationsApi,
  type NotificationChannelConfig,
  type NotificationChannelType,
  type NotificationEventType,
} from "@/lib/notifications";

const channelTypeLabels: Record<NotificationChannelType, string> = {
  DISCORD_WEBHOOK: "Discord Webhook",
  TELEGRAM_BOT: "Telegram Bot",
  EMAIL: "Email (SMTP)",
};

const eventOptions: Array<{ code: NotificationEventType; label: string }> = [
  { code: "BUDGET_ALERT", label: "預算達 80% / 100% 警示" },
  { code: "LOAN_PAYOFF", label: "貸款最後一期清償通知" },
  { code: "JOB_FAILURE", label: "排程任務失敗告警" },
];

export default function NotificationSettingsPage() {
  const qc = useQueryClient();

  const [channelType, setChannelType] = useState<NotificationChannelType>("DISCORD_WEBHOOK");
  const [name, setName] = useState("");
  const [webhookUrl, setWebhookUrl] = useState("");
  const [botToken, setBotToken] = useState("");
  const [chatId, setChatId] = useState("");
  const [toEmail, setToEmail] = useState("");
  const [smtpHost, setSmtpHost] = useState("");
  const [smtpPort, setSmtpPort] = useState("587");
  const [smtpUser, setSmtpUser] = useState("");
  const [smtpPass, setSmtpPass] = useState("");
  const [selectedEvents, setSelectedEvents] = useState<NotificationEventType[]>([
    "BUDGET_ALERT",
    "LOAN_PAYOFF",
    "JOB_FAILURE",
  ]);
  const [feedback, setFeedback] = useState<{ tone: "ok" | "err"; message: string } | null>(null);
  const [testingId, setTestingId] = useState<string | null>(null);

  const channelsQuery = useQuery({
    queryKey: ["settings", "notifications"],
    queryFn: notificationsApi.list,
  });

  const createMut = useMutation({
    mutationFn: notificationsApi.create,
    onSuccess: () => {
      setName("");
      setWebhookUrl("");
      setBotToken("");
      setChatId("");
      setToEmail("");
      setSmtpHost("");
      setSmtpUser("");
      setSmtpPass("");
      setFeedback({ tone: "ok", message: "通知渠道已加密儲存，可點擊「發送測試通知」驗證連線。" });
      void qc.invalidateQueries({ queryKey: ["settings", "notifications"] });
    },
    onError: (err) =>
      setFeedback({
        tone: "err",
        message: err instanceof ApiClientError ? err.message : "新增通知渠道失敗",
      }),
  });

  const toggleActiveMut = useMutation({
    mutationFn: ({ id, name: chName, events, isActive }: { id: string; name: string; events: NotificationEventType[]; isActive: boolean }) =>
      notificationsApi.update(id, { name: chName, enabled_events: events, is_active: isActive }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["settings", "notifications"] });
    },
  });

  const deleteMut = useMutation({
    mutationFn: notificationsApi.delete,
    onSuccess: () => {
      setFeedback({ tone: "ok", message: "已移除通知渠道。" });
      void qc.invalidateQueries({ queryKey: ["settings", "notifications"] });
    },
  });

  const testMut = useMutation({
    mutationFn: (id: string) => {
      setTestingId(id);
      return notificationsApi.test(id);
    },
    onSuccess: (res) => {
      setTestingId(null);
      setFeedback({ tone: "ok", message: res.message || "測試通知已成功發送。" });
      void qc.invalidateQueries({ queryKey: ["settings", "notifications"] });
    },
    onError: (err) => {
      setTestingId(null);
      setFeedback({
        tone: "err",
        message: err instanceof ApiClientError ? err.message : "發送測試通知失敗",
      });
      void qc.invalidateQueries({ queryKey: ["settings", "notifications"] });
    },
  });

  const toggleEvent = (code: NotificationEventType) => {
    setSelectedEvents((prev) =>
      prev.includes(code) ? prev.filter((item) => item !== code) : [...prev, code],
    );
  };

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    setFeedback(null);

    const config: NotificationChannelConfig = {};
    if (channelType === "DISCORD_WEBHOOK") {
      config.webhook_url = webhookUrl.trim();
    } else if (channelType === "TELEGRAM_BOT") {
      config.bot_token = botToken.trim();
      config.chat_id = chatId.trim();
    } else {
      config.to_email = toEmail.trim();
      config.smtp_host = smtpHost.trim();
      config.smtp_port = smtpPort.trim();
      config.smtp_user = smtpUser.trim();
      config.smtp_pass = smtpPass;
    }

    createMut.mutate({
      channel_type: channelType,
      name: name.trim() || channelTypeLabels[channelType],
      config,
      enabled_events: selectedEvents.length > 0 ? selectedEvents : ["BUDGET_ALERT", "LOAN_PAYOFF", "JOB_FAILURE"],
    });
  };

  return (
    <section className="mx-auto max-w-4xl space-y-6">
      <header className="space-y-2">
        <Link href="/settings" className="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-amber-300">
          <ArrowLeft className="h-3.5 w-3.5" />
          返回系統設定
        </Link>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="flex items-center gap-2 text-2xl font-semibold text-slate-50">
              <Bell className="h-6 w-6 text-amber-400" />
              外部預警與推播通知
            </h1>
            <p className="text-sm text-slate-400">
              透過 Discord Webhook、Telegram Bot 或 Email 非同步接收預算超標、貸款清償與排程異常告警。
            </p>
          </div>
          <span className="inline-flex items-center gap-1.5 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-3 py-1 text-xs text-emerald-300">
            <ShieldCheck className="h-3.5 w-3.5" />
            Webhook / Token 採 AES-256-GCM 加密儲存
          </span>
        </div>
      </header>

      {feedback && (
        <div
          role="status"
          className={
            feedback.tone === "ok"
              ? "rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-300"
              : "rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-300"
          }
        >
          {feedback.message}
        </div>
      )}

      {/* Create Notification Channel Form */}
      <form onSubmit={handleSubmit} className="space-y-4 rounded-xl border border-slate-800 bg-[#111827] p-5">
        <h2 className="text-base font-semibold text-slate-100">新增通知渠道</h2>
        <div className="grid gap-3 sm:grid-cols-2">
          <div>
            <label className="mb-1 block text-xs text-slate-400">渠道類型</label>
            <select
              value={channelType}
              onChange={(e) => setChannelType(e.target.value as NotificationChannelType)}
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            >
              <option value="DISCORD_WEBHOOK">Discord Webhook</option>
              <option value="TELEGRAM_BOT">Telegram Bot</option>
              <option value="EMAIL">Email (SMTP)</option>
            </select>
          </div>
          <div>
            <label className="mb-1 block text-xs text-slate-400">渠道名稱</label>
            <input
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="例：個人財務 Discord 頻道"
              required
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
          </div>
        </div>

        {channelType === "DISCORD_WEBHOOK" && (
          <div>
            <label className="mb-1 block text-xs text-slate-400">Discord Webhook URL</label>
            <input
              type="url"
              value={webhookUrl}
              onChange={(e) => setWebhookUrl(e.target.value)}
              placeholder="https://discord.com/api/webhooks/..."
              required
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
            />
          </div>
        )}

        {channelType === "TELEGRAM_BOT" && (
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs text-slate-400">Telegram Bot Token</label>
              <input
                type="password"
                value={botToken}
                onChange={(e) => setBotToken(e.target.value)}
                placeholder="123456789:AAH..."
                required
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
              />
            </div>
            <div>
              <label className="mb-1 block text-xs text-slate-400">Chat ID</label>
              <input
                type="text"
                value={chatId}
                onChange={(e) => setChatId(e.target.value)}
                placeholder="例：-1001234567890"
                required
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
              />
            </div>
          </div>
        )}

        {channelType === "EMAIL" && (
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs text-slate-400">收件人 Email</label>
              <input
                type="email"
                value={toEmail}
                onChange={(e) => setToEmail(e.target.value)}
                placeholder="you@example.com"
                required
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
              />
            </div>
            <div>
              <label className="mb-1 block text-xs text-slate-400">SMTP 主機（例：smtp.gmail.com）</label>
              <input
                type="text"
                value={smtpHost}
                onChange={(e) => setSmtpHost(e.target.value)}
                placeholder="smtp.gmail.com"
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
              />
            </div>
            <div>
              <label className="mb-1 block text-xs text-slate-400">SMTP 帳號（選填）</label>
              <input
                type="text"
                value={smtpUser}
                onChange={(e) => setSmtpUser(e.target.value)}
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
              />
            </div>
            <div className="grid grid-cols-3 gap-2">
              <div className="col-span-2">
                <label className="mb-1 block text-xs text-slate-400">SMTP 密碼／應用程式密碼</label>
                <input
                  type="password"
                  value={smtpPass}
                  onChange={(e) => setSmtpPass(e.target.value)}
                  className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs text-slate-400">Port</label>
                <input
                  type="text"
                  value={smtpPort}
                  onChange={(e) => setSmtpPort(e.target.value)}
                  className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100"
                />
              </div>
            </div>
          </div>
        )}

        <div>
          <span className="mb-2 block text-xs text-slate-400">訂閱推播事件</span>
          <div className="flex flex-wrap gap-3">
            {eventOptions.map((ev) => (
              <label
                key={ev.code}
                className="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-xs text-slate-200"
              >
                <input
                  type="checkbox"
                  checked={selectedEvents.includes(ev.code)}
                  onChange={() => toggleEvent(ev.code)}
                  className="accent-amber-500"
                />
                {ev.label}
              </label>
            ))}
          </div>
        </div>

        <button
          type="submit"
          disabled={createMut.isPending}
          className="rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
        >
          {createMut.isPending ? "加密儲存中..." : "新增通知渠道"}
        </button>
      </form>

      {/* Configured Channels List */}
      <div className="space-y-3 rounded-xl border border-slate-800 bg-[#111827] p-5">
        <h2 className="text-base font-semibold text-slate-100">已綁定通知渠道</h2>
        {channelsQuery.data?.length ? (
          <ul className="divide-y divide-slate-800">
            {channelsQuery.data.map((ch) => (
              <li key={ch.id} className="flex flex-wrap items-center justify-between gap-3 py-3 text-sm">
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-semibold text-slate-100">{ch.name}</span>
                    <span className="rounded bg-slate-800 px-2 py-0.5 text-[11px] text-amber-300">
                      {channelTypeLabels[ch.channel_type]}
                    </span>
                    <span className="font-mono text-xs text-slate-400">{ch.masked_target}</span>
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
                    {ch.enabled_events.map((ev) => (
                      <span key={ev} className="rounded-full bg-slate-800/80 px-2 py-0.5 text-slate-300">
                        {eventOptions.find((o) => o.code === ev)?.label ?? ev}
                      </span>
                    ))}
                  </div>
                  {ch.last_sent_at && !ch.last_error && (
                    <p className="inline-flex items-center gap-1 text-[11px] text-emerald-400">
                      <CheckCircle2 className="h-3 w-3" />
                      上次發送成功：{new Date(ch.last_sent_at).toLocaleString("zh-TW")}
                    </p>
                  )}
                  {ch.last_error && <p className="text-[11px] text-rose-400">最近發送錯誤：{ch.last_error}</p>}
                </div>

                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={() =>
                      toggleActiveMut.mutate({
                        id: ch.id,
                        name: ch.name,
                        events: ch.enabled_events,
                        isActive: !ch.is_active,
                      })
                    }
                    className={
                      ch.is_active
                        ? "rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-2.5 py-1.5 text-xs text-emerald-300"
                        : "rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-slate-400"
                    }
                  >
                    {ch.is_active ? "已啟用" : "已停用"}
                  </button>
                  <button
                    type="button"
                    disabled={testingId === ch.id}
                    onClick={() => testMut.mutate(ch.id)}
                    className="inline-flex items-center gap-1.5 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-1.5 text-xs font-medium text-amber-300 hover:bg-amber-500/20 disabled:opacity-50"
                  >
                    {testingId === ch.id ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Send className="h-3.5 w-3.5" />}
                    發送測試通知
                  </button>
                  <button
                    type="button"
                    onClick={() => deleteMut.mutate(ch.id)}
                    aria-label="刪除通知渠道"
                    className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-800 hover:text-rose-400"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              </li>
            ))}
          </ul>
        ) : (
          <p className="py-4 text-center text-sm text-slate-400">尚未設定外部推播渠道。</p>
        )}
      </div>
    </section>
  );
}

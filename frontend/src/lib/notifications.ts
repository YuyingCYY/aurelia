import { authFetch } from "./auth";

export type NotificationChannelType = "DISCORD_WEBHOOK" | "TELEGRAM_BOT" | "EMAIL";
export type NotificationEventType = "BUDGET_ALERT" | "LOAN_PAYOFF" | "JOB_FAILURE";

export interface NotificationChannelConfig {
  webhook_url?: string;
  bot_token?: string;
  chat_id?: string;
  to_email?: string;
  smtp_host?: string;
  smtp_port?: string;
  smtp_user?: string;
  smtp_pass?: string;
  from_email?: string;
}

export interface NotificationChannelItem {
  id: string;
  channel_type: NotificationChannelType;
  name: string;
  masked_target: string;
  enabled_events: NotificationEventType[];
  is_active: boolean;
  last_sent_at?: string;
  last_error?: string;
  created_at: string;
}

export const notificationsApi = {
  list: () => authFetch<NotificationChannelItem[]>("/settings/notifications"),
  create: (payload: {
    channel_type: NotificationChannelType;
    name: string;
    config: NotificationChannelConfig;
    enabled_events: NotificationEventType[];
    is_active?: boolean;
  }) =>
    authFetch<NotificationChannelItem>("/settings/notifications", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  update: (
    id: string,
    payload: {
      name: string;
      config?: NotificationChannelConfig;
      enabled_events: NotificationEventType[];
      is_active: boolean;
    },
  ) =>
    authFetch<NotificationChannelItem>(`/settings/notifications/${id}`, {
      method: "PUT",
      body: JSON.stringify(payload),
    }),
  delete: (id: string) =>
    authFetch<{ deleted: boolean }>(`/settings/notifications/${id}`, {
      method: "DELETE",
    }),
  test: (id: string) =>
    authFetch<{ sent: boolean; message: string }>(`/settings/notifications/${id}/test`, {
      method: "POST",
    }),
};

import { authFetch } from "./auth";

export interface JobRunItem {
  id: string;
  job_name: string;
  status: "RUNNING" | "SUCCESS" | "SKIPPED_HOLIDAY" | "FAILED";
  processed_count: number;
  error_message?: string;
  started_at: string;
  finished_at?: string;
}

export const systemJobsApi = {
  listRuns: () => authFetch<JobRunItem[]>("/system/jobs"),
  trigger: (name: "sync_tw_stock_prices" | "sync_us_stock_prices" | "sync_fx_rates") =>
    authFetch<{ status: string; processed_count: number }>(`/system/jobs/${name}/trigger`, {
      method: "POST",
    }),
};

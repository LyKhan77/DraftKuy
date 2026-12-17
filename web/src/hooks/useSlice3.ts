import { useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "../lib/api";
import { Post } from "./useSlice2";

export interface NotificationItem {
  id: string;
  workspace_id: string;
  kind: "publish_failed" | "missed_schedule" | "token_expiring" | "token_reconnect_required";
  title_key: string;
  payload: Record<string, unknown>;
  is_read: boolean;
  created_at: string;
}

export interface NotificationPage {
  items: NotificationItem[];
  unread_count: number;
  next_cursor?: string;
}

export interface WebhookTestInput {
  telegram_bot_token?: string;
  telegram_chat_id?: string;
  discord_webhook_url?: string;
}

export interface WebhookTestResult {
  telegram_ok: boolean;
  telegram_error?: string;
  discord_ok: boolean;
  discord_error?: string;
}

export function useCalendarPosts(fromISO: string, toISO: string) {
  return useQuery({
    queryKey: ["posts-calendar", fromISO, toISO],
    enabled: Boolean(fromISO && toISO),
    refetchInterval: 15_000,
    queryFn: () => {
      const sp = new URLSearchParams({ view: "calendar", from: fromISO, to: toISO });
      return apiFetch<{ items: Post[] }>(`/api/v1/posts?${sp.toString()}`);
    }
  });
}

export function useNotifications() {
  return useQuery({
    queryKey: ["notifications"],
    refetchInterval: 30_000,
    queryFn: () => apiFetch<NotificationPage>("/api/v1/notifications?limit=30")
  });
}

export function useInvalidateNotifications() {
  const qc = useQueryClient();
  return () => qc.invalidateQueries({ queryKey: ["notifications"] });
}

export async function schedulePost(id: string, scheduledAtISO: string, expectedUpdatedAt?: string): Promise<Post> {
  return apiFetch<Post>(`/api/v1/posts/${id}/schedule`, {
    method: "POST",
    body: JSON.stringify({ scheduled_at: scheduledAtISO, expected_updated_at: expectedUpdatedAt })
  });
}

export async function unschedulePost(id: string): Promise<Post> {
  return apiFetch<Post>(`/api/v1/posts/${id}/unschedule`, { method: "POST" });
}

export async function publishNowPost(id: string, expectedUpdatedAt?: string): Promise<Post> {
  return apiFetch<Post>(`/api/v1/posts/${id}/publish-now`, {
    method: "POST",
    body: JSON.stringify(expectedUpdatedAt ? { expected_updated_at: expectedUpdatedAt } : {})
  });
}

export async function retryPost(id: string): Promise<Post> {
  return apiFetch<Post>(`/api/v1/posts/${id}/retry`, { method: "POST" });
}

export async function markAllNotificationsRead(): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>("/api/v1/notifications/read-all", { method: "POST" });
}

export async function testWebhook(input: WebhookTestInput): Promise<WebhookTestResult> {
  return apiFetch<WebhookTestResult>("/api/v1/workspace/test-webhook", {
    method: "POST",
    body: JSON.stringify(input)
  });
}

export function toDateKeyInTz(isoOrDate: string | Date, timeZone: string): string {
  const d = typeof isoOrDate === "string" ? new Date(isoOrDate) : isoOrDate;
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit"
  }).formatToParts(d);
  const y = parts.find((p) => p.type === "year")?.value ?? "1970";
  const m = parts.find((p) => p.type === "month")?.value ?? "01";
  const day = parts.find((p) => p.type === "day")?.value ?? "01";
  return `${y}-${m}-${day}`;
}

export function formatTimeInTz(iso: string, timeZone: string, locale = "id"): string {
  return new Intl.DateTimeFormat(locale === "en" ? "en-US" : "id-ID", {
    timeZone,
    hour: "2-digit",
    minute: "2-digit",
    hour12: false
  }).format(new Date(iso));
}

export function formatDateTimeInTz(iso: string, timeZone: string, locale = "id"): string {
  return new Intl.DateTimeFormat(locale === "en" ? "en-US" : "id-ID", {
    timeZone,
    dateStyle: "medium",
    timeStyle: "short"
  }).format(new Date(iso));
}

export function shiftIsoToDayKey(oldIso: string, targetDayKey: string, timeZone: string): string {
  const fromKey = toDateKeyInTz(oldIso, timeZone);
  const [fy, fm, fd] = fromKey.split("-").map(Number);
  const [ty, tm, td] = targetDayKey.split("-").map(Number);
  const deltaDays = Math.round((Date.UTC(ty, tm - 1, td) - Date.UTC(fy, fm - 1, fd)) / 86_400_000);
  const shifted = new Date(new Date(oldIso).getTime() + deltaDays * 86_400_000);
  return shifted.toISOString();
}

export function toLocalDatetimeInputValue(iso?: string): string {
  const d = iso ? new Date(iso) : new Date(Date.now() + 3_600_000);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

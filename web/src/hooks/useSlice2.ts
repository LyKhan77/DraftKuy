import { useInfiniteQuery, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "../lib/api";

export interface MediaAsset {
  id: string;
  workspace_id: string;
  uploaded_by: string;
  purpose: "library" | "cover";
  storage_driver: "local" | "s3";
  storage_key: string;
  public_url?: string;
  preview_url: string;
  original_filename: string;
  mime_type: string;
  media_kind: "image" | "video";
  size_bytes: number;
  width?: number;
  height?: number;
  duration_ms?: number;
  created_at: string;
}

export interface SocialAccount {
  id: string;
  workspace_id: string;
  platform: "x" | "instagram" | "tiktok";
  external_account_id: string;
  username: string;
  display_name: string;
  avatar_url?: string;
  token_expires_at?: string;
  health_status: "active" | "expiring_soon" | "reconnect_required";
  last_error?: string;
  is_mock: boolean;
  created_at: string;
}

export interface PostMediaItem {
  post_id: string;
  media_id: string;
  position: number;
  alt_text?: string;
  asset: MediaAsset;
}

export interface PostTarget {
  id: string;
  post_id: string;
  workspace_id: string;
  social_account_id: string;
  platform: "x" | "instagram" | "tiktok";
  account_username: string;
  account_display_name: string;
  caption_override?: string | null;
  media_ids_override?: string[] | null;
  platform_options: Record<string, unknown>;
  status: "pending" | "scheduled" | "publishing" | "posted" | "failed" | "missed";
  attempt_count: number;
  next_attempt_at?: string;
  remote_post_id?: string;
  remote_post_url?: string;
  last_error_code?: string;
  last_error_message?: string;
  posted_at?: string;
  updated_at: string;
}

export type PostStatus =
  | "idea"
  | "drafting"
  | "ready"
  | "scheduled"
  | "publishing"
  | "posted"
  | "partial_failed"
  | "failed";

export interface PublishLog {
  id: string;
  post_target_id: string;
  attempt_number: number;
  outcome: "success" | "transient_error" | "permanent_error" | "missed" | "stale_recovered";
  http_status?: number | null;
  error_code?: string | null;
  detail: string;
  created_at: string;
}

export interface Post {
  id: string;
  workspace_id: string;
  author_id: string;
  title: string;
  base_caption: string;
  status: PostStatus;
  scheduled_at?: string;
  published_at?: string;
  board_order: number;
  media: PostMediaItem[];
  targets: PostTarget[];
  publish_logs?: PublishLog[];
  created_at: string;
  updated_at: string;
}

export function useMediaList(kind = "", purpose: "library" | "cover" = "library") {
  return useInfiniteQuery({
    queryKey: ["media", kind, purpose],
    initialPageParam: "",
    queryFn: ({ pageParam }) => {
      const sp = new URLSearchParams({ purpose, limit: "40" });
      if (kind) sp.set("kind", kind);
      if (pageParam) sp.set("cursor", pageParam);
      return apiFetch<{ items: MediaAsset[]; next_cursor?: string }>(`/api/v1/media?${sp.toString()}`);
    },
    getNextPageParam: (last) => last.next_cursor || undefined
  });
}

export function useAccounts() {
  return useQuery({
    queryKey: ["accounts"],
    queryFn: () => apiFetch<{ items: SocialAccount[] }>("/api/v1/accounts")
  });
}

export function useBoardPosts(filters: { platform?: string; q?: string }) {
  return useQuery({
    queryKey: ["posts-board", filters.platform || "", filters.q || ""],
    queryFn: () => {
      const sp = new URLSearchParams({ limit: "100" });
      if (filters.platform) sp.set("platform", filters.platform);
      if (filters.q) sp.set("q", filters.q);
      return apiFetch<{ items: Post[]; next_cursor?: string }>(`/api/v1/posts?${sp.toString()}`);
    }
  });
}

export function usePost(id?: string) {
  return useQuery({
    queryKey: ["post", id],
    enabled: Boolean(id),
    queryFn: () => apiFetch<Post>(`/api/v1/posts/${id}`)
  });
}

export function useInvalidateSlice2() {
  const qc = useQueryClient();
  return {
    invalidateMedia: () => qc.invalidateQueries({ queryKey: ["media"] }),
    invalidateAccounts: () => qc.invalidateQueries({ queryKey: ["accounts"] }),
    invalidatePosts: (id?: string) => {
      qc.invalidateQueries({ queryKey: ["posts-board"] });
      qc.invalidateQueries({ queryKey: ["posts-calendar"] });
      if (id) qc.invalidateQueries({ queryKey: ["post", id] });
    }
  };
}

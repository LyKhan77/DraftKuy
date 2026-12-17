import { useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch, ApiError } from "../lib/api";

export interface User {
  id: string;
  workspace_id: string;
  email: string;
  name: string;
  role: "owner" | "member";
  locale: "id" | "en";
  theme: "dark" | "light" | "system";
  is_active: boolean;
}

export interface Workspace {
  id: string;
  name: string;
  slug: string;
  timezone: string;
  default_locale: "id" | "en";
  has_telegram?: boolean;
  telegram_chat_id?: string | null;
  has_discord?: boolean;
}

export interface SessionData {
  user: User;
  workspace: Workspace;
  publisher_mode?: string;
  storage_driver?: string;
  oauth_providers?: {
    x: boolean;
    instagram: boolean;
    tiktok: boolean;
  };
}

export function useSetupStatus() {
  return useQuery({
    queryKey: ["setup-status"],
    queryFn: () => apiFetch<{ needs_setup: boolean }>("/api/v1/setup/status"),
    staleTime: 30_000
  });
}

export function useSession(enabled = true) {
  return useQuery({
    queryKey: ["me"],
    enabled,
    retry: false,
    queryFn: async () => {
      try {
        return await apiFetch<SessionData>("/api/v1/me");
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) return null;
        throw err;
      }
    }
  });
}

export function useAuthActions() {
  const qc = useQueryClient();
  const invalidateAuth = async () => {
    await qc.invalidateQueries({ queryKey: ["setup-status"] });
    await qc.invalidateQueries({ queryKey: ["me"] });
  };
  return { invalidateAuth };
}

import React, { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch, ApiError } from "../lib/api";
import { SessionData, User, useAuthActions } from "../hooks/useAuth";
import { useAccounts, useInvalidateSlice2 } from "../hooks/useSlice2";
import { PlatformIcon } from "../components/PlatformIcons";
import { useI18n } from "../i18n";

interface InviteItem {
  id: string;
  email?: string;
  expires_at: string;
}

export function SettingsPage({ session }: { session: SessionData }) {
  const { t, translateError } = useI18n();
  const { invalidateAuth } = useAuthActions();
  const { invalidateAccounts } = useInvalidateSlice2();
  const qc = useQueryClient();
  const isOwner = session.user.role === "owner";
  const isMockMode = session.publisher_mode === "mock";

  const [wsName, setWsName] = useState(session.workspace.name);
  const [timezone, setTimezone] = useState(session.workspace.timezone);
  const [inviteEmail, setInviteEmail] = useState("");
  const [latestInviteUrl, setLatestInviteUrl] = useState("");
  const [mockPlatform, setMockPlatform] = useState<"x" | "instagram" | "tiktok">("x");
  const [mockUsername, setMockUsername] = useState("");
  const [mockDisplayName, setMockDisplayName] = useState("");
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");

  const accountsQuery = useAccounts();

  const teamQuery = useQuery({
    queryKey: ["team"],
    enabled: isOwner,
    queryFn: () => apiFetch<{ members: User[]; invitations: InviteItem[] }>("/api/v1/team")
  });

  const saveWorkspace = async (e: React.FormEvent) => {
    e.preventDefault();
    setNotice("");
    setError("");
    try {
      await apiFetch("/api/v1/workspace", {
        method: "PATCH",
        body: JSON.stringify({ name: wsName, timezone })
      });
      await invalidateAuth();
      setNotice(t("settingsSaved"));
    } catch (err) {
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    }
  };

  const createMockAccount = async (e: React.FormEvent) => {
    e.preventDefault();
    setNotice("");
    setError("");
    try {
      await apiFetch("/api/v1/accounts/mock", {
        method: "POST",
        body: JSON.stringify({
          platform: mockPlatform,
          username: mockUsername,
          display_name: mockDisplayName || mockUsername
        })
      });
      setMockUsername("");
      setMockDisplayName("");
      await invalidateAccounts();
      setNotice(t("settingsSaved"));
    } catch (err) {
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    }
  };

  const disconnectAccount = async (id: string) => {
    setError("");
    try {
      await apiFetch(`/api/v1/accounts/${id}`, { method: "DELETE" });
      await invalidateAccounts();
    } catch (err) {
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    }
  };

  const createInvite = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    try {
      const res = await apiFetch<{ invite_url: string }>("/api/v1/team/invites", {
        method: "POST",
        body: JSON.stringify({ email: inviteEmail })
      });
      setLatestInviteUrl(res.invite_url);
      setInviteEmail("");
      await qc.invalidateQueries({ queryKey: ["team"] });
    } catch (err) {
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    }
  };

  const toggleMember = async (m: User) => {
    await apiFetch(`/api/v1/team/members/${m.id}`, {
      method: "PATCH",
      body: JSON.stringify({ is_active: !m.is_active })
    });
    await qc.invalidateQueries({ queryKey: ["team"] });
  };

  const revokeInvite = async (id: string) => {
    await apiFetch(`/api/v1/team/invites/${id}`, { method: "DELETE" });
    await qc.invalidateQueries({ queryKey: ["team"] });
  };

  const healthBadge = (st: string) => {
    if (st === "expiring_soon") return { label: t("accountHealthExpiring"), bg: "var(--color-tag-amber)", color: "var(--color-status-amber)" };
    if (st === "reconnect_required") return { label: t("accountHealthReconnect"), bg: "var(--color-tag-pink)", color: "var(--color-status-pink)" };
    return { label: t("accountHealthActive"), bg: "var(--color-tag-green)", color: "var(--color-status-green)" };
  };

  return (
    <div className="max-w-4xl grid gap-6">
      <div>
        <h1 className="font-serif-display text-4xl m-0">{t("settingsTitle")}</h1>
        <p className="text-sm mt-1.5 mb-0" style={{ color: "var(--color-ink-muted)" }}>{t("settingsSubtitle")}</p>
      </div>

      {notice && <div className="rounded-xl px-4 py-2.5 text-xs font-medium" style={{ background: "var(--color-tag-green)", color: "var(--color-status-green)" }}>{notice}</div>}
      {error && <div className="rounded-xl px-4 py-2.5 text-xs font-medium" style={{ background: "var(--color-tag-pink)", color: "var(--color-status-pink)" }}>{error}</div>}

      <div className="rounded-2xl p-5 grid gap-4" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
        <div>
          <h2 className="text-base font-medium m-0">{t("settingsAccountsSection")}</h2>
          {isMockMode && (
            <p className="text-xs mt-1 mb-0" style={{ color: "var(--color-ink-muted)" }}>{t("settingsAccountsHint")}</p>
          )}
        </div>

        {isOwner && isMockMode && (
          <form onSubmit={createMockAccount} className="grid md:grid-cols-4 gap-2.5">
            <select
              value={mockPlatform}
              onChange={(e) => setMockPlatform(e.target.value as "x" | "instagram" | "tiktok")}
              className="rounded-full px-3.5 h-9 text-xs outline-none"
              style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}
            >
              <option value="x">X (Twitter)</option>
              <option value="instagram">Instagram</option>
              <option value="tiktok">TikTok</option>
            </select>
            <input
              required
              value={mockUsername}
              onChange={(e) => setMockUsername(e.target.value)}
              placeholder={t("mockUsername")}
              className="rounded-full px-3.5 h-9 text-xs outline-none"
              style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}
            />
            <input
              value={mockDisplayName}
              onChange={(e) => setMockDisplayName(e.target.value)}
              placeholder={t("mockDisplayName")}
              className="rounded-full px-3.5 h-9 text-xs outline-none"
              style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}
            />
            <button type="submit" className="h-9 px-4 rounded-full text-xs font-medium cursor-pointer" style={{ background: "var(--color-primary)", color: "var(--color-on-primary)" }}>
              {t("mockAddBtn")}
            </button>
          </form>
        )}

        <div className="grid gap-2">
          {accountsQuery.data?.items.map((acc) => {
            const badge = healthBadge(acc.health_status);
            return (
              <div key={acc.id} className="flex flex-wrap items-center justify-between gap-3 rounded-xl px-3.5 py-2.5" style={{ border: "1px solid var(--color-hairline-soft)" }}>
                <div className="flex items-center gap-3 min-w-0">
                  <div className="w-8 h-8 rounded-full grid place-items-center shrink-0" style={{ background: "var(--color-surface-raised)" }}>
                    <PlatformIcon platform={acc.platform} size={15} />
                  </div>
                  <div className="min-w-0">
                    <div className="text-sm font-medium flex items-center gap-2">
                      <span className="truncate">{acc.display_name}</span>
                      {acc.is_mock && (
                        <span className="font-mono-data text-[10px] px-1.5 py-0.5 rounded" style={{ background: "var(--color-surface-raised)", color: "var(--color-ink-muted)" }}>
                          {t("accountMockBadge")}
                        </span>
                      )}
                    </div>
                    <div className="text-xs font-mono-data" style={{ color: "var(--color-ink-muted)" }}>{acc.username}</div>
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  <span className="h-6 px-2.5 rounded-full text-[11px] font-medium inline-flex items-center" style={{ background: badge.bg, color: badge.color }}>
                    {badge.label}
                  </span>
                  {isOwner && (
                    <button
                      type="button"
                      onClick={() => disconnectAccount(acc.id)}
                      className="h-7 px-3 rounded-full text-xs cursor-pointer"
                      style={{ color: "var(--color-status-pink)", border: "1px solid var(--color-tag-pink)" }}
                    >
                      {t("accountDisconnect")}
                    </button>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      </div>

      <form onSubmit={saveWorkspace} className="rounded-2xl p-5 grid gap-4" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
        <h2 className="text-base font-medium m-0">{t("settingsWorkspaceSection")}</h2>
        <div className="grid md:grid-cols-2 gap-4">
          <label className="grid gap-1.5 text-xs">
            <span>{t("labelWorkspaceName")}</span>
            <input disabled={!isOwner} value={wsName} onChange={(e) => setWsName(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }} />
          </label>
          <label className="grid gap-1.5 text-xs">
            <span>{t("labelTimezone")}</span>
            <select disabled={!isOwner} value={timezone} onChange={(e) => setTimezone(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}>
              <option value="Asia/Jakarta">Asia/Jakarta (WIB)</option>
              <option value="Asia/Makassar">Asia/Makassar (WITA)</option>
              <option value="Asia/Jayapura">Asia/Jayapura (WIT)</option>
              <option value="UTC">UTC</option>
            </select>
          </label>
        </div>
        {isOwner && (
          <div>
            <button type="submit" className="h-9 px-5 rounded-full text-xs font-medium cursor-pointer" style={{ background: "var(--color-primary)", color: "var(--color-on-primary)" }}>
              {t("settingsSave")}
            </button>
          </div>
        )}
      </form>

      {isOwner && (
        <div className="rounded-2xl p-5 grid gap-4" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
          <h2 className="text-base font-medium m-0">{t("settingsTeamSection")}</h2>

          <form onSubmit={createInvite} className="flex flex-wrap gap-2">
            <input
              type="email"
              value={inviteEmail}
              onChange={(e) => setInviteEmail(e.target.value)}
              placeholder={t("inviteEmailPlaceholder")}
              className="flex-1 min-w-[220px] rounded-full px-4 py-2 text-sm outline-none"
              style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}
            />
            <button type="submit" className="h-9 px-4 rounded-full text-xs font-medium cursor-pointer" style={{ background: "var(--color-primary)", color: "var(--color-on-primary)" }}>
              {t("inviteCreateBtn")}
            </button>
          </form>

          {latestInviteUrl && (
            <div className="rounded-xl p-3 text-xs font-mono-data break-all" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}>
              {latestInviteUrl}
            </div>
          )}

          <div className="grid gap-2">
            {teamQuery.data?.members.map((m) => (
              <div key={m.id} className="flex items-center justify-between gap-3 rounded-xl px-3.5 py-2.5" style={{ border: "1px solid var(--color-hairline-soft)" }}>
                <div>
                  <div className="text-sm font-medium">{m.name} <span className="font-mono-data text-[11px] opacity-60">({m.role})</span></div>
                  <div className="text-xs" style={{ color: "var(--color-ink-muted)" }}>{m.email}</div>
                </div>
                {m.role === "member" && (
                  <button onClick={() => toggleMember(m)} className="h-7 px-3 rounded-full text-xs cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
                    {m.is_active ? t("memberDisable") : t("memberEnable")}
                  </button>
                )}
              </div>
            ))}

            {teamQuery.data?.invitations.map((inv) => (
              <div key={inv.id} className="flex items-center justify-between gap-3 rounded-xl px-3.5 py-2" style={{ border: "1px dashed var(--color-hairline)" }}>
                <div className="text-xs" style={{ color: "var(--color-ink-muted)" }}>
                  Invite: {inv.email || "Any email"} · Exp {new Date(inv.expires_at).toLocaleString()}
                </div>
                <button onClick={() => revokeInvite(inv.id)} className="h-7 px-3 rounded-full text-xs cursor-pointer" style={{ color: "var(--color-status-pink)", border: "1px solid var(--color-tag-pink)" }}>
                  {t("inviteRevoke")}
                </button>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

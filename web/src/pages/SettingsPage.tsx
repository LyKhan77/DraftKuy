import React, { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch, ApiError } from "../lib/api";
import { SessionData, User, useAuthActions } from "../hooks/useAuth";
import { useI18n } from "../i18n";

interface InviteItem {
  id: string;
  email?: string;
  expires_at: string;
}

export function SettingsPage({ session }: { session: SessionData }) {
  const { t, translateError } = useI18n();
  const { invalidateAuth } = useAuthActions();
  const qc = useQueryClient();
  const isOwner = session.user.role === "owner";

  const [wsName, setWsName] = useState(session.workspace.name);
  const [timezone, setTimezone] = useState(session.workspace.timezone);
  const [inviteEmail, setInviteEmail] = useState("");
  const [latestInviteUrl, setLatestInviteUrl] = useState("");
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");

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
      setError(err instanceof ApiError ? translateError(err.code, err.message) : t("err_DEFAULT"));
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
      setError(err instanceof ApiError ? translateError(err.code, err.message) : t("err_DEFAULT"));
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

  return (
    <div className="max-w-4xl grid gap-6">
      <div>
        <h1 className="font-serif-display text-4xl m-0">{t("settingsTitle")}</h1>
        <p className="text-sm mt-1.5 mb-0" style={{ color: "var(--color-ink-muted)" }}>{t("settingsSubtitle")}</p>
      </div>

      {notice && <div className="rounded-xl px-4 py-2.5 text-xs font-medium" style={{ background: "var(--color-tag-green)", color: "var(--color-status-green)" }}>{notice}</div>}
      {error && <div className="rounded-xl px-4 py-2.5 text-xs font-medium" style={{ background: "var(--color-tag-pink)", color: "var(--color-status-pink)" }}>{error}</div>}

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

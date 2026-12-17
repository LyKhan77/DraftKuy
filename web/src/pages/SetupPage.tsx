import React, { useState } from "react";
import { useNavigate } from "react-router-dom";
import { motion } from "motion/react";
import { apiFetch, ApiError } from "../lib/api";
import { useI18n } from "../i18n";
import { useAuthActions } from "../hooks/useAuth";

export function SetupPage() {
  const { t, locale, setLocale, translateError } = useI18n();
  const { invalidateAuth } = useAuthActions();
  const navigate = useNavigate();

  const [workspaceName, setWorkspaceName] = useState("");
  const [timezone, setTimezone] = useState("Asia/Jakarta");
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      await apiFetch("/api/v1/setup", {
        method: "POST",
        body: JSON.stringify({
          workspace_name: workspaceName,
          timezone,
          locale,
          name,
          email,
          password
        })
      });
      await invalidateAuth();
      navigate("/board", { replace: true });
    } catch (err) {
      setError(err instanceof ApiError ? translateError(err.code, err.message) : t("err_DEFAULT"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="min-h-screen flex items-center justify-center p-4" style={{ background: "var(--color-canvas)", color: "var(--color-ink)" }}>
      <motion.form
        initial={{ opacity: 0, y: 10 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.2 }}
        onSubmit={onSubmit}
        className="w-full max-w-md rounded-2xl p-7 grid gap-4"
        style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}
      >
        <div className="flex items-center justify-between">
          <span className="font-mono-data text-xs uppercase tracking-wider" style={{ color: "var(--color-ink-muted)" }}>DraftKuy v0.1</span>
          <button type="button" onClick={() => setLocale(locale === "id" ? "en" : "id")} className="rounded-full px-3 py-1 text-xs cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
            {locale.toUpperCase()}
          </button>
        </div>
        <div>
          <h1 className="font-serif-display text-4xl m-0">{t("setupTitle")}</h1>
          <p className="text-sm mt-2 mb-0" style={{ color: "var(--color-ink-muted)" }}>{t("setupSubtitle")}</p>
        </div>

        {error && <div className="rounded-xl px-3 py-2 text-xs font-medium" style={{ background: "var(--color-tag-pink)", color: "var(--color-status-pink)" }}>{error}</div>}

        <label className="grid gap-1.5 text-xs">
          <span>{t("labelWorkspaceName")}</span>
          <input required value={workspaceName} onChange={(e) => setWorkspaceName(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }} />
        </label>
        <label className="grid gap-1.5 text-xs">
          <span>{t("labelTimezone")}</span>
          <select value={timezone} onChange={(e) => setTimezone(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}>
            <option value="Asia/Jakarta">Asia/Jakarta (WIB)</option>
            <option value="Asia/Makassar">Asia/Makassar (WITA)</option>
            <option value="Asia/Jayapura">Asia/Jayapura (WIT)</option>
            <option value="UTC">UTC</option>
          </select>
        </label>
        <label className="grid gap-1.5 text-xs">
          <span>{t("labelName")}</span>
          <input required value={name} onChange={(e) => setName(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }} />
        </label>
        <label className="grid gap-1.5 text-xs">
          <span>{t("labelEmail")}</span>
          <input required type="email" value={email} onChange={(e) => setEmail(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }} />
        </label>
        <label className="grid gap-1.5 text-xs">
          <span>{t("labelPassword")}</span>
          <input required minLength={10} type="password" value={password} onChange={(e) => setPassword(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }} />
        </label>

        <button disabled={loading} type="submit" className="rounded-full h-11 font-medium text-sm cursor-pointer mt-1" style={{ background: "var(--color-primary)", color: "var(--color-on-primary)" }}>
          {t("btnCreateWorkspace")}
        </button>
      </motion.form>
    </div>
  );
}

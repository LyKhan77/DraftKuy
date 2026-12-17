import React, { useEffect, useState } from "react";
import { NavLink, Outlet, useNavigate } from "react-router-dom";
import { Calendar, ChevronLeft, Globe, Image, LayoutGrid, LogOut, Menu, Moon, PenSquare, Plus, Settings, Sun } from "lucide-react";
import { SessionData, useAuthActions } from "../hooks/useAuth";
import { useI18n } from "../i18n";
import { useTheme } from "../theme/ThemeProvider";
import { apiFetch } from "../lib/api";
import { NotificationBell } from "./NotificationBell";

export function AppShell({ session }: { session: SessionData }) {
  const { t, locale, setLocale } = useI18n();
  const { resolved, setTheme } = useTheme();
  const { invalidateAuth } = useAuthActions();
  const navigate = useNavigate();

  const [collapsed, setCollapsed] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);

  useEffect(() => {
    if (session.user.locale !== locale) setLocale(session.user.locale);
    if (session.user.theme !== "system" && session.user.theme !== resolved) setTheme(session.user.theme);
  }, [session.user.id]);

  const toggleLocale = async () => {
    const next = locale === "id" ? "en" : "id";
    setLocale(next);
    await apiFetch("/api/v1/me/preferences", { method: "PATCH", body: JSON.stringify({ locale: next }) });
    await invalidateAuth();
  };

  const toggleTheme = async () => {
    const next = resolved === "dark" ? "light" : "dark";
    setTheme(next);
    await apiFetch("/api/v1/me/preferences", { method: "PATCH", body: JSON.stringify({ theme: next }) });
    await invalidateAuth();
  };

  const handleLogout = async () => {
    await apiFetch("/api/v1/auth/logout", { method: "POST" });
    await invalidateAuth();
    navigate("/login", { replace: true });
  };

  const navItems = [
    { to: "/board", label: t("navBoard"), icon: LayoutGrid },
    { to: "/calendar", label: t("navCalendar"), icon: Calendar },
    { to: "/composer", label: t("navComposer"), icon: PenSquare },
    { to: "/media", label: t("navMedia"), icon: Image },
    { to: "/settings", label: t("navSettings"), icon: Settings }
  ];

  return (
    <div className="flex gap-3 h-screen p-0 md:p-3 overflow-hidden" style={{ background: "var(--color-frame)" }}>
      <aside
        className={`fixed md:static inset-y-0 left-0 z-30 flex flex-col p-3 transition-all duration-200 md:rounded-[20px] ${collapsed ? "md:w-[72px]" : "w-[248px]"} ${mobileOpen ? "translate-x-0" : "-translate-x-full md:translate-x-0"}`}
        style={{ background: "var(--color-canvas)", border: "1px solid var(--color-hairline-soft)" }}
      >
        <div className="flex items-center justify-between px-1.5 pb-4">
          <div className="flex items-center gap-2.5 min-w-0">
            <div className="w-8 h-8 rounded-full grid place-items-center font-serif-display text-lg shrink-0" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-strong)" }}>
              D
            </div>
            {!collapsed && (
              <div className="min-w-0">
                <div className="font-semibold text-sm truncate">DraftKuy</div>
                <div className="text-[11px] truncate" style={{ color: "var(--color-ink-muted)" }}>{t("brandSub")}</div>
              </div>
            )}
          </div>
          <button onClick={() => setCollapsed((c) => !c)} className="hidden md:grid w-8 h-8 rounded-full place-items-center cursor-pointer" style={{ border: "1px solid var(--color-hairline-soft)", color: "var(--color-ink-muted)" }}>
            <ChevronLeft size={15} className={collapsed ? "rotate-180 transition-transform" : "transition-transform"} />
          </button>
        </div>

        <button
          onClick={() => { navigate("/composer"); setMobileOpen(false); }}
          className="btn-create-aura h-11 rounded-full font-semibold text-sm flex items-center justify-center gap-2 mb-4 cursor-pointer"
        >
          <Plus size={16} />
          {!collapsed && <span>{t("newDraft")}</span>}
        </button>

        <nav className="flex flex-col gap-1 flex-1">
          {navItems.map(({ to, label, icon: Icon }) => (
            <NavLink
              key={to}
              to={to}
              onClick={() => setMobileOpen(false)}
              className={`h-11 px-3.5 rounded-full flex items-center gap-3 text-sm font-medium transition-colors ${collapsed ? "justify-center px-0" : ""}`}
              style={({ isActive }) => isActive
                ? { background: "var(--color-primary)", color: "var(--color-on-primary)" }
                : { color: "var(--color-ink-muted)" }}
            >
              <Icon size={17} />
              {!collapsed && <span>{label}</span>}
            </NavLink>
          ))}
        </nav>

        <div className="pt-3 flex items-center gap-2.5" style={{ borderTop: "1px solid var(--color-hairline-soft)" }}>
          <div className="w-8 h-8 rounded-full grid place-items-center text-xs font-semibold shrink-0" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
            {session.user.name.slice(0, 2).toUpperCase()}
          </div>
          {!collapsed && (
            <div className="min-w-0 flex-1">
              <div className="text-xs font-medium truncate">{session.user.name}</div>
              <div className="text-[11px] uppercase font-mono-data" style={{ color: "var(--color-ink-muted)" }}>{session.user.role}</div>
            </div>
          )}
          <button onClick={handleLogout} title={t("logout")} className="w-8 h-8 rounded-full grid place-items-center cursor-pointer" style={{ color: "var(--color-ink-muted)" }}>
            <LogOut size={15} />
          </button>
        </div>
      </aside>

      <main className="flex-1 min-w-0 flex flex-col relative overflow-hidden md:rounded-[20px]" style={{ background: "var(--color-canvas)", border: "1px solid var(--color-hairline-soft)" }}>
        <div
          className="pointer-events-none absolute -top-36 -right-20 w-[520px] h-[320px] blur-3xl"
          style={{
            background: "radial-gradient(circle at 60% 40%, rgba(255,77,141,0.75), rgba(255,122,51,0.55) 45%, transparent 72%)",
            opacity: "var(--aura-opacity)"
          }}
        />

        <header className="h-16 px-4 md:px-6 flex items-center justify-between gap-3 relative z-10 shrink-0" style={{ borderBottom: "1px solid var(--color-hairline-soft)" }}>
          <div className="flex items-center gap-2.5">
            <button onClick={() => setMobileOpen((o) => !o)} className="md:hidden w-9 h-9 rounded-full grid place-items-center cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
              <Menu size={16} />
            </button>
            <div className="h-8 px-3 rounded-full text-xs flex items-center gap-2" style={{ background: "var(--color-surface-raised)", border: "1px solid var(--color-hairline-soft)", color: "var(--color-ink-soft)" }}>
              <span>{session.workspace.name}</span>
              <span className="opacity-40">·</span>
              <span className="font-mono-data">{session.workspace.timezone}</span>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <NotificationBell timeZone={session.workspace.timezone} />
            <button onClick={toggleLocale} className="h-8 px-3 rounded-full text-xs font-medium inline-flex items-center gap-1.5 cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
              <Globe size={13} />
              <span>{locale.toUpperCase()}</span>
            </button>
            <button onClick={toggleTheme} className="h-8 px-3 rounded-full text-xs font-medium inline-flex items-center gap-1.5 cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
              {resolved === "dark" ? <Moon size={13} /> : <Sun size={13} />}
              <span>{resolved === "dark" ? t("themeDark") : t("themeLight")}</span>
            </button>
          </div>
        </header>

        <div className="flex-1 overflow-y-auto p-4 md:p-6 relative z-10">
          <Outlet />
        </div>
      </main>
    </div>
  );
}

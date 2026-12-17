import React, { useEffect, useState } from "react";
import { NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import { AnimatePresence, motion } from "motion/react";
import { Calendar, ChevronLeft, Globe, Image, LayoutGrid, LogOut, Menu, Moon, PenSquare, Plus, Settings, Sun, X } from "lucide-react";
import { SessionData, useAuthActions } from "../hooks/useAuth";
import { useI18n } from "../i18n";
import { useTheme } from "../theme/ThemeProvider";
import { apiFetch } from "../lib/api";
import { NotificationBell } from "./NotificationBell";

const EASE_OUT: [number, number, number, number] = [0.22, 1, 0.36, 1];

export function AppShell({ session }: { session: SessionData }) {
  const { t, locale, setLocale } = useI18n();
  const { resolved, setTheme } = useTheme();
  const { invalidateAuth } = useAuthActions();
  const navigate = useNavigate();
  const location = useLocation();

  const [collapsed, setCollapsed] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [isDesktop, setIsDesktop] = useState(() =>
    typeof window !== "undefined" ? window.matchMedia("(min-width: 768px)").matches : true
  );

  useEffect(() => {
    const mq = window.matchMedia("(min-width: 768px)");
    const onChange = () => setIsDesktop(mq.matches);
    onChange();
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, []);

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

  const desktopCollapsed = isDesktop && collapsed;

  return (
    <div className="flex gap-3 h-screen p-0 md:p-3 overflow-hidden" style={{ background: "var(--color-frame)" }}>
      <AnimatePresence>
        {mobileOpen && !isDesktop && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.18, ease: EASE_OUT }}
            onClick={() => setMobileOpen(false)}
            className="fixed inset-0 z-30 bg-black/55 backdrop-blur-[2px] md:hidden"
          />
        )}
      </AnimatePresence>

      <motion.aside
        initial={false}
        animate={isDesktop ? { width: desktopCollapsed ? 76 : 244, x: 0 } : { width: 248, x: mobileOpen ? 0 : -264 }}
        transition={{ duration: 0.24, ease: EASE_OUT }}
        className="fixed md:static inset-y-0 left-0 z-40 md:z-auto shrink-0 flex flex-col p-3 overflow-hidden md:rounded-[20px]"
        style={{ background: "var(--color-canvas)", border: "1px solid var(--color-hairline-soft)" }}
      >
        <div
          className={
            desktopCollapsed
              ? "flex flex-col items-center gap-2.5 pb-4 shrink-0"
              : "flex items-center justify-between gap-2 px-1.5 pb-4 shrink-0"
          }
        >
          <div className="flex items-center gap-2.5 min-w-0">
            <div
              className="w-8 h-8 rounded-full grid place-items-center font-serif-display text-lg shrink-0"
              style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-strong)" }}
            >
              D
            </div>
            {!desktopCollapsed && (
              <div className="min-w-0">
                <div className="font-semibold text-sm truncate">DraftKuy</div>
                <div className="text-[11px] truncate" style={{ color: "var(--color-ink-muted)" }}>{t("brandSub")}</div>
              </div>
            )}
          </div>
          <button
            type="button"
            aria-label={desktopCollapsed ? "Expand sidebar" : "Collapse sidebar"}
            onClick={() => (isDesktop ? setCollapsed((c) => !c) : setMobileOpen(false))}
            className="w-8 h-8 rounded-full grid place-items-center shrink-0 cursor-pointer transition-colors"
            style={{ border: "1px solid var(--color-hairline-soft)", color: "var(--color-ink-muted)" }}
          >
            {isDesktop ? (
              <ChevronLeft size={15} className={`transition-transform duration-200 ${desktopCollapsed ? "rotate-180" : ""}`} />
            ) : (
              <X size={15} />
            )}
          </button>
        </div>

        <button
          type="button"
          title={desktopCollapsed ? t("newDraft") : undefined}
          onClick={() => {
            navigate("/composer");
            setMobileOpen(false);
          }}
          className={`btn-create-aura h-11 rounded-full font-semibold text-sm flex items-center justify-center gap-2 mb-4 shrink-0 cursor-pointer ${
            desktopCollapsed ? "w-11 mx-auto px-0" : "w-full px-4"
          }`}
        >
          <Plus size={16} className="shrink-0" />
          {!desktopCollapsed && <span className="truncate">{t("newDraft")}</span>}
        </button>

        <nav className="flex flex-col gap-1 flex-1 min-h-0 overflow-y-auto overflow-x-hidden">
          {navItems.map(({ to, label, icon: Icon }) => {
            const active = location.pathname === to || (to !== "/board" && location.pathname.startsWith(to + "/"));
            return (
              <NavLink
                key={to}
                to={to}
                title={desktopCollapsed ? label : undefined}
                onClick={() => setMobileOpen(false)}
                className={`relative h-11 rounded-full flex items-center gap-3 text-sm font-medium shrink-0 transition-colors duration-150 ${
                  desktopCollapsed ? "w-11 mx-auto justify-center px-0" : "px-3.5"
                }`}
                style={{ color: active ? "var(--color-on-primary)" : "var(--color-ink-muted)" }}
              >
                {active && (
                  <motion.span
                    layoutId="sidebar-active-pill"
                    className="absolute inset-0 rounded-full"
                    style={{ background: "var(--color-primary)" }}
                    transition={{ duration: 0.22, ease: EASE_OUT }}
                  />
                )}
                <Icon size={17} className="relative z-10 shrink-0" />
                {!desktopCollapsed && <span className="relative z-10 truncate">{label}</span>}
              </NavLink>
            );
          })}
        </nav>

        <div
          className={`pt-3 shrink-0 ${
            desktopCollapsed ? "flex flex-col items-center gap-2" : "flex items-center gap-2.5 px-1"
          }`}
          style={{ borderTop: "1px solid var(--color-hairline-soft)" }}
        >
          <div
            className="w-8 h-8 rounded-full grid place-items-center text-xs font-semibold shrink-0"
            title={desktopCollapsed ? `${session.user.name} (${session.user.role})` : undefined}
            style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}
          >
            {session.user.name.slice(0, 2).toUpperCase()}
          </div>
          {!desktopCollapsed && (
            <div className="min-w-0 flex-1">
              <div className="text-xs font-medium truncate">{session.user.name}</div>
              <div className="text-[11px] uppercase font-mono-data truncate" style={{ color: "var(--color-ink-muted)" }}>{session.user.role}</div>
            </div>
          )}
          <button
            type="button"
            onClick={handleLogout}
            title={t("logout")}
            aria-label={t("logout")}
            className="w-8 h-8 rounded-full grid place-items-center shrink-0 cursor-pointer transition-colors"
            style={{ color: "var(--color-ink-muted)" }}
          >
            <LogOut size={15} />
          </button>
        </div>
      </motion.aside>

      <main className="flex-1 min-w-0 flex flex-col relative overflow-hidden md:rounded-[20px]" style={{ background: "var(--color-canvas)", border: "1px solid var(--color-hairline-soft)" }}>
        <div
          className="pointer-events-none absolute -top-36 -right-20 w-[520px] h-[320px] blur-3xl"
          style={{
            background: "radial-gradient(circle at 60% 40%, rgba(255,77,141,0.75), rgba(255,122,51,0.55) 45%, transparent 72%)",
            opacity: "var(--aura-opacity)"
          }}
        />

        <header className="h-16 px-4 md:px-6 flex items-center justify-between gap-3 relative z-30 shrink-0" style={{ borderBottom: "1px solid var(--color-hairline-soft)" }}>
          <div className="flex items-center gap-2.5 min-w-0">
            <button
              type="button"
              aria-label="Open menu"
              onClick={() => setMobileOpen((o) => !o)}
              className="md:hidden w-9 h-9 rounded-full grid place-items-center shrink-0 cursor-pointer"
              style={{ border: "1px solid var(--color-hairline)" }}
            >
              <Menu size={16} />
            </button>
            <div className="h-8 px-3 rounded-full text-xs flex items-center gap-2 min-w-0" style={{ background: "var(--color-surface-raised)", border: "1px solid var(--color-hairline-soft)", color: "var(--color-ink-soft)" }}>
              <span className="truncate">{session.workspace.name}</span>
              <span className="opacity-40 shrink-0">·</span>
              <span className="font-mono-data truncate">{session.workspace.timezone}</span>
            </div>
          </div>

          <div className="flex items-center gap-2 shrink-0">
            <NotificationBell timeZone={session.workspace.timezone} />
            <button
              type="button"
              onClick={toggleLocale}
              className="h-8 px-3 rounded-full text-xs font-medium inline-flex items-center gap-1.5 cursor-pointer transition-colors"
              style={{ border: "1px solid var(--color-hairline)" }}
            >
              <Globe size={13} />
              <span>{locale.toUpperCase()}</span>
            </button>
            <button
              type="button"
              onClick={toggleTheme}
              className="h-8 px-3 rounded-full text-xs font-medium inline-flex items-center gap-1.5 cursor-pointer transition-colors"
              style={{ border: "1px solid var(--color-hairline)" }}
            >
              {resolved === "dark" ? <Moon size={13} /> : <Sun size={13} />}
              <span className="hidden sm:inline">{resolved === "dark" ? t("themeDark") : t("themeLight")}</span>
            </button>
          </div>
        </header>

        <div className="flex-1 overflow-y-auto overflow-x-hidden p-4 md:p-6 relative z-10">
          <Outlet />
        </div>
      </main>
    </div>
  );
}

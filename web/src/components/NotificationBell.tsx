import React, { useEffect, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { AnimatePresence, motion } from "motion/react";
import { Bell, CheckCheck } from "lucide-react";
import { formatDateTimeInTz, markAllNotificationsRead, NotificationItem, useInvalidateNotifications, useNotifications } from "../hooks/useSlice3";
import { useI18n } from "../i18n";

export function NotificationBell({ timeZone }: { timeZone: string }) {
  const navigate = useNavigate();
  const { t, locale } = useI18n();
  const notificationsQuery = useNotifications();
  const invalidateNotifs = useInvalidateNotifications();
  const [open, setOpen] = useState(false);
  const [marking, setMarking] = useState(false);
  const wrapRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onMouseDown = (e: MouseEvent) => {
      if (wrapRef.current && !wrapRef.current.contains(e.target as Node)) setOpen(false);
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", onMouseDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onMouseDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  const items = notificationsQuery.data?.items ?? [];
  const unreadCount = notificationsQuery.data?.unread_count ?? 0;

  const handleMarkAll = async () => {
    setMarking(true);
    try {
      await markAllNotificationsRead();
      await invalidateNotifs();
    } finally {
      setMarking(false);
    }
  };

  const handleOpenItem = (item: NotificationItem) => {
    setOpen(false);
    const postID = typeof item.payload?.post_id === "string" ? item.payload.post_id : "";
    navigate(postID ? `/composer/${postID}` : "/settings");
  };

  const renderTitle = (key: string) => {
    const val = t(key as Parameters<typeof t>[0]);
    return val || key;
  };

  return (
    <div ref={wrapRef} className="relative">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-label={t("notifTitle")}
        aria-expanded={open}
        className="relative h-8 w-8 rounded-full grid place-items-center cursor-pointer transition-colors"
        style={{ border: "1px solid var(--color-hairline)" }}
      >
        <Bell size={14} />
        {unreadCount > 0 && (
          <span
            className="absolute -top-1 -right-1 min-w-[16px] h-4 px-1 rounded-full text-[10px] font-mono-data font-semibold grid place-items-center"
            style={{ background: "#FF4D8D", color: "#FFFFFF" }}
          >
            {unreadCount > 99 ? "99+" : unreadCount}
          </span>
        )}
      </button>

      <AnimatePresence>
        {open && (
          <motion.div
            initial={{ opacity: 0, y: -6, scale: 0.98 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, y: -4, scale: 0.98 }}
            transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
            role="dialog"
            aria-label={t("notifTitle")}
            className="fixed left-4 right-4 top-[68px] sm:left-auto sm:top-auto sm:right-0 sm:mt-2 sm:w-[352px] rounded-2xl p-3 grid gap-2.5 z-50 shadow-[0_18px_42px_rgba(0,0,0,0.32)]"
            style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-strong)" }}
          >
            <div className="flex items-center justify-between gap-2 pb-2" style={{ borderBottom: "1px solid var(--color-hairline-soft)" }}>
              <span className="text-xs font-semibold">{t("notifTitle")}</span>
              {unreadCount > 0 && (
                <button
                  type="button"
                  disabled={marking}
                  onClick={() => void handleMarkAll()}
                  className="h-7 px-2.5 rounded-full text-[11px] inline-flex items-center gap-1 cursor-pointer transition-colors"
                  style={{ border: "1px solid var(--color-hairline)" }}
                >
                  <CheckCheck size={12} />
                  <span>{t("notifMarkAllRead")}</span>
                </button>
              )}
            </div>

            <div className="max-h-80 overflow-y-auto grid gap-1.5">
              {items.length === 0 ? (
                <div className="py-6 text-center text-xs" style={{ color: "var(--color-ink-muted)" }}>
                  {t("notifEmpty")}
                </div>
              ) : (
                items.map((item) => {
                  const postTitle = typeof item.payload?.post_title === "string" ? item.payload.post_title : "";
                  const platform = typeof item.payload?.platform === "string" ? item.payload.platform : "";
                  const errorCode = typeof item.payload?.error_code === "string" ? item.payload.error_code : "";
                  return (
                    <button
                      key={item.id}
                      type="button"
                      onClick={() => handleOpenItem(item)}
                      className="text-left rounded-xl px-3 py-2 grid gap-1 cursor-pointer transition-colors"
                      style={{
                        background: item.is_read ? "var(--color-surface-alt)" : "var(--color-surface-raised)",
                        border: "1px solid var(--color-hairline-soft)"
                      }}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="text-xs font-medium">{renderTitle(item.title_key)}</span>
                        {!item.is_read && <span className="w-2 h-2 rounded-full shrink-0" style={{ background: "#FF4D8D" }} />}
                      </div>
                      {(postTitle || platform || errorCode) && (
                        <div className="text-[11px] truncate" style={{ color: "var(--color-ink-muted)" }}>
                          {[platform.toUpperCase(), postTitle, errorCode].filter(Boolean).join(" · ")}
                        </div>
                      )}
                      <div className="text-[10px] font-mono-data" style={{ color: "var(--color-ink-muted)" }}>
                        {formatDateTimeInTz(item.created_at, timeZone, locale)}
                      </div>
                    </button>
                  );
                })
              )}
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}

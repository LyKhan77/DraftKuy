import React, { useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  DndContext,
  DragEndEvent,
  DragOverlay,
  DragStartEvent,
  PointerSensor,
  useDraggable,
  useDroppable,
  useSensor,
  useSensors
} from "@dnd-kit/core";
import { AnimatePresence, motion } from "motion/react";
import { ChevronLeft, ChevronRight, ExternalLink, RotateCcw, Send, X } from "lucide-react";
import { SessionData } from "../hooks/useAuth";
import { Post, PostStatus, useInvalidateSlice2, usePost } from "../hooks/useSlice2";
import {
  formatDateTimeInTz,
  formatTimeInTz,
  publishNowPost,
  retryPost,
  schedulePost,
  shiftIsoToDayKey,
  toDateKeyInTz,
  toLocalDatetimeInputValue,
  unschedulePost,
  useCalendarPosts
} from "../hooks/useSlice3";
import { PlatformIcon } from "../components/PlatformIcons";
import { ApiError } from "../lib/api";
import { useI18n } from "../i18n";

function statusTone(status: string): { bg: string; color: string } {
  if (status === "posted") return { bg: "var(--color-tag-green)", color: "var(--color-status-green)" };
  if (status === "publishing") return { bg: "var(--color-tag-amber)", color: "var(--color-status-amber)" };
  if (status === "failed" || status === "partial_failed" || status === "missed") {
    return { bg: "var(--color-tag-pink)", color: "var(--color-status-pink)" };
  }
  return { bg: "var(--color-surface-raised)", color: "var(--color-ink)" };
}

function addDaysUTC(dayKey: string, delta: number): string {
  const [y, m, d] = dayKey.split("-").map(Number);
  const dt = new Date(Date.UTC(y, m - 1, d + delta));
  return dt.toISOString().slice(0, 10);
}

function startOfWeekMonday(dayKey: string): string {
  const [y, m, d] = dayKey.split("-").map(Number);
  const dt = new Date(Date.UTC(y, m - 1, d));
  const dow = (dt.getUTCDay() + 6) % 7;
  return addDaysUTC(dayKey, -dow);
}

function buildGridDays(anchorKey: string, mode: "month" | "week"): { days: string[]; activeMonthPrefix: string } {
  if (mode === "week") {
    const start = startOfWeekMonday(anchorKey);
    return {
      days: Array.from({ length: 7 }, (_, i) => addDaysUTC(start, i)),
      activeMonthPrefix: anchorKey.slice(0, 7)
    };
  }
  const monthStart = `${anchorKey.slice(0, 7)}-01`;
  const gridStart = startOfWeekMonday(monthStart);
  const [y, m] = anchorKey.split("-").map(Number);
  const daysInMonth = new Date(Date.UTC(y, m, 0)).getUTCDate();
  const monthEnd = `${anchorKey.slice(0, 7)}-${String(daysInMonth).padStart(2, "0")}`;
  const startDow = (new Date(`${monthStart}T00:00:00Z`).getUTCDay() + 6) % 7;
  const totalCells = startDow + daysInMonth > 35 ? 42 : 35;
  const days = Array.from({ length: totalCells }, (_, i) => addDaysUTC(gridStart, i));
  void monthEnd;
  return { days, activeMonthPrefix: anchorKey.slice(0, 7) };
}

function DraggableCalendarPill({
  post,
  timeZone,
  locale,
  onSelect
}: {
  post: Post;
  timeZone: string;
  locale: string;
  onSelect: (post: Post) => void;
}) {
  const draggable = post.status === "scheduled";
  const { attributes, listeners, setNodeRef, isDragging } = useDraggable({
    id: post.id,
    disabled: !draggable,
    data: { post }
  });
  const ts = post.scheduled_at || post.published_at || post.created_at;
  const tone = statusTone(post.status);

  return (
    <button
      ref={setNodeRef}
      type="button"
      onClick={() => onSelect(post)}
      {...(draggable ? attributes : {})}
      {...(draggable ? listeners : {})}
      className={`w-full text-left rounded-xl px-2 py-1.5 text-[11px] grid gap-1 transition-opacity ${draggable ? "cursor-grab active:cursor-grabbing" : "cursor-pointer"} ${isDragging ? "opacity-35" : ""}`}
      style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline-soft)" }}
    >
      <div className="flex items-center justify-between gap-1.5">
        <span className="font-mono-data text-[10px]" style={{ color: "var(--color-ink-muted)" }}>
          {formatTimeInTz(ts, timeZone, locale)}
        </span>
        <span className="px-1.5 py-0.5 rounded-full text-[9px] font-mono-data uppercase" style={{ background: tone.bg, color: tone.color }}>
          {post.status}
        </span>
      </div>
      <div className="font-medium truncate">{post.title || post.base_caption || "Untitled"}</div>
      <div className="flex items-center gap-1">
        {post.targets.slice(0, 4).map((tgt) => (
          <span key={tgt.id} className="inline-flex items-center opacity-80">
            <PlatformIcon platform={tgt.platform} size={11} />
          </span>
        ))}
      </div>
    </button>
  );
}

function CalendarDayCell({
  dayKey,
  isToday,
  outsideMonth,
  isWeek,
  posts,
  timeZone,
  locale,
  onSelect
}: {
  dayKey: string;
  isToday: boolean;
  outsideMonth: boolean;
  isWeek: boolean;
  posts: Post[];
  timeZone: string;
  locale: string;
  onSelect: (post: Post) => void;
}) {
  const { setNodeRef, isOver } = useDroppable({ id: dayKey });
  const dayNum = Number(dayKey.slice(8, 10));

  return (
    <div
      ref={setNodeRef}
      className={`p-2 grid content-start gap-1.5 rounded-xl transition-colors ${isWeek ? "min-h-[340px]" : "min-h-[126px]"} ${outsideMonth ? "opacity-50" : ""}`}
      style={{
        background: isOver ? "var(--color-surface-raised)" : "var(--color-surface)",
        border: isOver ? "1px solid var(--color-primary)" : "1px solid var(--color-hairline-soft)"
      }}
    >
      <div className="flex items-center justify-between">
        <span
          className={`text-xs font-mono-data w-6 h-6 rounded-full grid place-items-center ${isToday ? "font-semibold" : ""}`}
          style={isToday ? { background: "var(--color-primary)", color: "var(--color-on-primary)" } : { color: "var(--color-ink-muted)" }}
        >
          {dayNum}
        </span>
      </div>
      <div className="grid gap-1.5">
        {posts.map((p) => (
          <DraggableCalendarPill key={p.id} post={p} timeZone={timeZone} locale={locale} onSelect={onSelect} />
        ))}
      </div>
    </div>
  );
}

export function CalendarPage({ session }: { session: SessionData }) {
  const navigate = useNavigate();
  const { t, locale, translateError } = useI18n();
  const { invalidatePosts } = useInvalidateSlice2();
  const tz = session.workspace.timezone || "Asia/Jakarta";

  const todayKey = useMemo(() => toDateKeyInTz(new Date(), tz), [tz]);
  const [viewMode, setViewMode] = useState<"month" | "week">("month");
  const [anchorKey, setAnchorKey] = useState<string>(todayKey);
  const [selectedPostID, setSelectedPostID] = useState<string | null>(null);
  const [activeDragPost, setActiveDragPost] = useState<Post | null>(null);
  const [rescheduleInput, setRescheduleInput] = useState("");
  const [busyAction, setBusyAction] = useState(false);
  const [error, setError] = useState("");

  const { days, activeMonthPrefix } = useMemo(() => buildGridDays(anchorKey, viewMode), [anchorKey, viewMode]);
  const fromISO = `${days[0]}T00:00:00.000Z`;
  const toISO = `${addDaysUTC(days[days.length - 1], 1)}T23:59:59.999Z`;

  const calendarQuery = useCalendarPosts(fromISO, toISO);
  const detailQuery = usePost(selectedPostID ?? undefined);

  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 6 } }));

  const groupedByDay = useMemo(() => {
    const map: Record<string, Post[]> = {};
    for (const d of days) map[d] = [];
    for (const p of calendarQuery.data?.items ?? []) {
      const ts = p.scheduled_at || p.published_at || p.created_at;
      const k = toDateKeyInTz(ts, tz);
      if (!map[k]) map[k] = [];
      map[k].push(p);
    }
    return map;
  }, [days, calendarQuery.data?.items, tz]);

  const periodLabel = useMemo(() => {
    const dt = new Date(`${anchorKey}T12:00:00Z`);
    return new Intl.DateTimeFormat(locale === "en" ? "en-US" : "id-ID", {
      month: "long",
      year: "numeric",
      timeZone: "UTC"
    }).format(dt);
  }, [anchorKey, locale]);

  const weekdayLabels = useMemo(() => {
    const monday = startOfWeekMonday(todayKey);
    return Array.from({ length: 7 }, (_, i) => {
      const dt = new Date(`${addDaysUTC(monday, i)}T12:00:00Z`);
      return new Intl.DateTimeFormat(locale === "en" ? "en-US" : "id-ID", { weekday: "short", timeZone: "UTC" }).format(dt);
    });
  }, [todayKey, locale]);

  const stepPeriod = (dir: -1 | 1) => {
    if (viewMode === "week") {
      setAnchorKey((prev) => addDaysUTC(prev, dir * 7));
      return;
    }
    const [y, m] = anchorKey.split("-").map(Number);
    const dt = new Date(Date.UTC(y, m - 1 + dir, 1));
    setAnchorKey(dt.toISOString().slice(0, 10));
  };

  const openDrawer = (p: Post) => {
    setError("");
    setSelectedPostID(p.id);
    setRescheduleInput(toLocalDatetimeInputValue(p.scheduled_at));
  };

  const handleDragStart = (ev: DragStartEvent) => {
    const p = ev.active.data.current?.post as Post | undefined;
    if (p) setActiveDragPost(p);
  };

  const handleDragEnd = async (ev: DragEndEvent) => {
    const dragged = activeDragPost;
    setActiveDragPost(null);
    if (!dragged || !ev.over || !dragged.scheduled_at) return;
    const targetDayKey = String(ev.over.id);
    const oldDayKey = toDateKeyInTz(dragged.scheduled_at, tz);
    if (targetDayKey === oldDayKey) return;

    setError("");
    try {
      const nextISO = shiftIsoToDayKey(dragged.scheduled_at, targetDayKey, tz);
      await schedulePost(dragged.id, nextISO, dragged.updated_at);
      invalidatePosts(dragged.id);
    } catch (err) {
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    }
  };

  const runDrawerAction = async (fn: () => Promise<Post>) => {
    setBusyAction(true);
    setError("");
    try {
      const updated = await fn();
      invalidatePosts(updated.id);
      setRescheduleInput(toLocalDatetimeInputValue(updated.scheduled_at));
    } catch (err) {
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    } finally {
      setBusyAction(false);
    }
  };

  const drawerPost = detailQuery.data;

  return (
    <div className="max-w-6xl grid gap-5">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="font-serif-display text-4xl m-0">{t("calendarTitle")}</h1>
          <p className="text-sm m-0 mt-1" style={{ color: "var(--color-ink-muted)" }}>
            {t("calendarSub")}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="flex items-center gap-1 p-1 rounded-full" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-soft)" }}>
            {(["month", "week"] as const).map((m) => (
              <button
                key={m}
                type="button"
                onClick={() => setViewMode(m)}
                className="h-8 px-3.5 rounded-full text-xs font-medium cursor-pointer"
                style={viewMode === m ? { background: "var(--color-primary)", color: "var(--color-on-primary)" } : { color: "var(--color-ink-muted)" }}
              >
                {m === "month" ? t("calendarMonthView") : t("calendarWeekView")}
              </button>
            ))}
          </div>

          <div className="flex items-center gap-1">
            <button type="button" onClick={() => stepPeriod(-1)} className="w-8 h-8 rounded-full grid place-items-center cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
              <ChevronLeft size={15} />
            </button>
            <button type="button" onClick={() => setAnchorKey(todayKey)} className="h-8 px-3 rounded-full text-xs cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
              {t("calendarToday")}
            </button>
            <button type="button" onClick={() => stepPeriod(1)} className="w-8 h-8 rounded-full grid place-items-center cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
              <ChevronRight size={15} />
            </button>
          </div>
          <span className="h-8 px-3.5 rounded-full text-xs font-medium inline-flex items-center" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-soft)" }}>
            {periodLabel}
          </span>
        </div>
      </div>

      {error && (
        <div className="rounded-xl px-4 py-2.5 text-xs font-medium" style={{ background: "var(--color-tag-pink)", color: "var(--color-status-pink)" }}>
          {error}
        </div>
      )}

      {(calendarQuery.data?.items?.length ?? 0) === 0 && !calendarQuery.isLoading && (
        <div className="rounded-2xl px-4 py-3 text-xs" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-soft)", color: "var(--color-ink-muted)" }}>
          {t("calendarEmpty")}
        </div>
      )}

      <DndContext sensors={sensors} onDragStart={handleDragStart} onDragEnd={handleDragEnd}>
        <div className="overflow-x-auto pb-1">
          <div className="min-w-[720px] grid gap-2">
            <div className="grid grid-cols-7 gap-2 px-1">
              {weekdayLabels.map((lbl) => (
                <div key={lbl} className="text-[11px] font-mono-data uppercase" style={{ color: "var(--color-ink-muted)" }}>
                  {lbl}
                </div>
              ))}
            </div>
            <div className="grid grid-cols-7 gap-2">
              {days.map((dayKey) => (
                <CalendarDayCell
                  key={dayKey}
                  dayKey={dayKey}
                  isToday={dayKey === todayKey}
                  outsideMonth={viewMode === "month" && !dayKey.startsWith(activeMonthPrefix)}
                  isWeek={viewMode === "week"}
                  posts={groupedByDay[dayKey] ?? []}
                  timeZone={tz}
                  locale={locale}
                  onSelect={openDrawer}
                />
              ))}
            </div>
          </div>
        </div>

        <DragOverlay>
          {activeDragPost && (
            <div className="rounded-xl px-2.5 py-1.5 text-xs font-medium w-[160px]" style={{ background: "var(--color-surface-raised)", border: "1px solid var(--color-hairline-strong)" }}>
              {activeDragPost.title || activeDragPost.base_caption || "Post"}
            </div>
          )}
        </DragOverlay>
      </DndContext>

      <AnimatePresence>
        {selectedPostID && (
          <div className="fixed inset-0 z-50 flex justify-end" style={{ background: "rgba(0,0,0,0.55)" }} onClick={() => setSelectedPostID(null)}>
            <motion.aside
              initial={{ x: 360, opacity: 0.5 }}
              animate={{ x: 0, opacity: 1 }}
              exit={{ x: 360, opacity: 0 }}
              transition={{ duration: 0.2 }}
              onClick={(e) => e.stopPropagation()}
              className="w-full max-w-md h-full overflow-y-auto p-5 grid content-start gap-4"
              style={{ background: "var(--color-canvas)", borderLeft: "1px solid var(--color-hairline)" }}
            >
              <div className="flex items-center justify-between gap-2 pb-3" style={{ borderBottom: "1px solid var(--color-hairline-soft)" }}>
                <h2 className="font-serif-display text-2xl m-0">{t("calendarDrawerTitle")}</h2>
                <button type="button" onClick={() => setSelectedPostID(null)} className="w-8 h-8 rounded-full grid place-items-center cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
                  <X size={15} />
                </button>
              </div>

              {drawerPost && (
                <>
                  <div className="grid gap-2">
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-sm font-semibold">{drawerPost.title || "Untitled"}</span>
                      <span className="h-6 px-2.5 rounded-full text-[11px] font-mono-data uppercase inline-flex items-center" style={statusTone(drawerPost.status)}>
                        {drawerPost.status}
                      </span>
                    </div>
                    {drawerPost.scheduled_at && (
                      <div className="text-xs font-mono-data" style={{ color: "var(--color-ink-muted)" }}>
                        {formatDateTimeInTz(drawerPost.scheduled_at, tz, locale)}
                      </div>
                    )}
                    <p className="text-xs m-0 whitespace-pre-wrap" style={{ color: "var(--color-ink-soft)" }}>
                      {drawerPost.base_caption}
                    </p>
                  </div>

                  <div className="flex flex-wrap gap-2">
                    <button
                      type="button"
                      onClick={() => navigate(`/composer/${drawerPost.id}`)}
                      className="h-8 px-3.5 rounded-full text-xs cursor-pointer"
                      style={{ border: "1px solid var(--color-hairline)" }}
                    >
                      {t("calendarOpenComposer")}
                    </button>
                    {drawerPost.status !== "posted" && drawerPost.status !== "publishing" && (
                      <button
                        type="button"
                        disabled={busyAction}
                        onClick={() => void runDrawerAction(() => publishNowPost(drawerPost.id, drawerPost.updated_at))}
                        className="h-8 px-3.5 rounded-full text-xs font-medium inline-flex items-center gap-1.5 cursor-pointer"
                        style={{ background: "var(--color-primary)", color: "var(--color-on-primary)" }}
                      >
                        <Send size={12} />
                        <span>{t("composerPublishNowBtn")}</span>
                      </button>
                    )}
                    {drawerPost.status === "scheduled" && (
                      <button
                        type="button"
                        disabled={busyAction}
                        onClick={() => void runDrawerAction(() => unschedulePost(drawerPost.id))}
                        className="h-8 px-3.5 rounded-full text-xs cursor-pointer"
                        style={{ border: "1px solid var(--color-hairline)" }}
                      >
                        {t("composerUnscheduleBtn")}
                      </button>
                    )}
                    {(drawerPost.status === "failed" || drawerPost.status === "partial_failed") && (
                      <button
                        type="button"
                        disabled={busyAction}
                        onClick={() => void runDrawerAction(() => retryPost(drawerPost.id))}
                        className="h-8 px-3.5 rounded-full text-xs font-medium inline-flex items-center gap-1.5 cursor-pointer"
                        style={{ background: "var(--color-tag-amber)", color: "var(--color-status-amber)" }}
                      >
                        <RotateCcw size={12} />
                        <span>{t("composerRetryBtn")}</span>
                      </button>
                    )}
                  </div>

                  {drawerPost.status !== "posted" && drawerPost.status !== "publishing" && (
                    <div className="rounded-xl p-3 grid gap-2" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-soft)" }}>
                      <input
                        type="datetime-local"
                        value={rescheduleInput}
                        onChange={(e) => setRescheduleInput(e.target.value)}
                        className="rounded-xl px-3 py-2 text-xs font-mono-data outline-none"
                        style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}
                      />
                      <button
                        type="button"
                        disabled={busyAction || !rescheduleInput}
                        onClick={() => void runDrawerAction(() => schedulePost(drawerPost.id, new Date(rescheduleInput).toISOString(), drawerPost.updated_at))}
                        className="h-8 px-3.5 rounded-full text-xs font-medium cursor-pointer w-fit"
                        style={{ border: "1px solid var(--color-hairline)" }}
                      >
                        {t("calendarRescheduleBtn")}
                      </button>
                    </div>
                  )}

                  <div className="grid gap-2">
                    <div className="text-xs font-medium">{t("composerTargetsLogsTitle")}</div>
                    {drawerPost.targets.map((tgt) => {
                      const tt = statusTone(tgt.status as PostStatus);
                      return (
                        <div key={tgt.id} className="rounded-xl p-2.5 text-xs grid gap-1" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-soft)" }}>
                          <div className="flex items-center justify-between gap-2">
                            <span className="inline-flex items-center gap-1.5 font-medium">
                              <PlatformIcon platform={tgt.platform} size={13} />
                              <span>{tgt.account_username}</span>
                            </span>
                            <span className="px-2 py-0.5 rounded-full text-[10px] font-mono-data uppercase" style={{ background: tt.bg, color: tt.color }}>
                              {tgt.status}
                            </span>
                          </div>
                          {tgt.remote_post_url && (
                            <a href={tgt.remote_post_url} target="_blank" rel="noreferrer" className="text-[11px] font-mono-data inline-flex items-center gap-1 underline">
                              <span>{tgt.remote_post_url}</span>
                              <ExternalLink size={11} />
                            </a>
                          )}
                          {tgt.last_error_code && (
                            <div className="text-[11px] font-mono-data" style={{ color: "var(--color-status-pink)" }}>
                              {tgt.last_error_code}: {tgt.last_error_message}
                            </div>
                          )}
                        </div>
                      );
                    })}
                  </div>

                  <div className="grid gap-2">
                    <div className="text-xs font-medium">{t("calendarLogsTitle")}</div>
                    {(drawerPost.publish_logs ?? []).length === 0 ? (
                      <div className="text-xs" style={{ color: "var(--color-ink-muted)" }}>
                        {t("calendarNoLogs")}
                      </div>
                    ) : (
                      (drawerPost.publish_logs ?? []).map((lg) => (
                        <div key={lg.id} className="rounded-xl px-3 py-2 text-[11px] font-mono-data grid gap-0.5" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-soft)" }}>
                          <div className="flex items-center justify-between">
                            <span>#{lg.attempt_number} · {lg.outcome}</span>
                            <span style={{ color: "var(--color-ink-muted)" }}>{formatTimeInTz(lg.created_at, tz, locale)}</span>
                          </div>
                          {lg.detail && <div className="break-all" style={{ color: "var(--color-ink-muted)" }}>{lg.error_code ? `${lg.error_code}: ` : ""}{lg.detail}</div>}
                        </div>
                      ))
                    )}
                  </div>
                </>
              )}
            </motion.aside>
          </div>
        )}
      </AnimatePresence>
    </div>
  );
}

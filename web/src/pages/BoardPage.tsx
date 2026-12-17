import React, { useState } from "react";
import { useNavigate } from "react-router-dom";
import { DndContext, DragEndEvent, PointerSensor, useDraggable, useDroppable, useSensor, useSensors } from "@dnd-kit/core";
import { CSS } from "@dnd-kit/utilities";
import { motion } from "motion/react";
import { Copy, Edit3, Film, Search, Trash2 } from "lucide-react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiFetch } from "../lib/api";
import { Post, PostStatus, useBoardPosts, useInvalidateSlice2 } from "../hooks/useSlice2";
import { PlatformIcon } from "../components/PlatformIcons";
import { useI18n } from "../i18n";

type ColumnKey = "idea" | "drafting" | "ready" | "scheduled" | "issues";

function statusTone(status: PostStatus) {
  if (status === "posted") return { bg: "var(--color-tag-green)", color: "var(--color-status-green)" };
  if (status === "failed" || status === "partial_failed") return { bg: "var(--color-tag-pink)", color: "var(--color-status-pink)" };
  if (status === "scheduled" || status === "publishing") return { bg: "var(--color-tag-amber)", color: "var(--color-status-amber)" };
  return { bg: "var(--color-surface-raised)", color: "var(--color-ink-soft)" };
}

function KanbanCard({
  post,
  onEdit,
  onDuplicate,
  onDeleteRequest
}: {
  post: Post;
  onEdit: () => void;
  onDuplicate: () => void;
  onDeleteRequest: () => void;
}) {
  const draggable = post.status === "idea" || post.status === "drafting" || post.status === "ready";
  const { attributes, listeners, setNodeRef, transform, isDragging } = useDraggable({
    id: post.id,
    disabled: !draggable
  });
  const thumb = post.media[0]?.asset;
  const tone = statusTone(post.status);

  return (
    <div
      ref={setNodeRef}
      {...(draggable ? listeners : {})}
      {...(draggable ? attributes : {})}
      style={{
        transform: CSS.Translate.toString(transform),
        opacity: isDragging ? 0.55 : 1,
        background: "var(--color-surface)",
        border: "1px solid var(--color-hairline)"
      }}
      className="rounded-2xl overflow-hidden flex flex-col gap-2.5 p-3 cursor-grab active:cursor-grabbing"
    >
      {thumb && (
        <div className="relative aspect-[16/10] rounded-xl overflow-hidden bg-black/30">
          {thumb.media_kind === "video" ? (
            <video src={thumb.preview_url} muted preload="metadata" className="w-full h-full object-cover" />
          ) : (
            <img src={thumb.preview_url} alt={post.title || "media"} className="w-full h-full object-cover" />
          )}
          {thumb.media_kind === "video" && (
            <span className="absolute bottom-2 left-2 h-5 px-2 rounded-full text-[10px] font-mono-data inline-flex items-center gap-1" style={{ background: "var(--color-surface-glass)" }}>
              <Film size={10} /> VIDEO
            </span>
          )}
        </div>
      )}

      <div className="flex items-start justify-between gap-2">
        <div className="text-sm font-medium leading-snug line-clamp-1">{post.title || post.base_caption.slice(0, 42) || "Untitled"}</div>
        <span className="h-5 px-2 rounded-full text-[10px] font-mono-data uppercase shrink-0 inline-flex items-center" style={{ background: tone.bg, color: tone.color }}>
          {post.status}
        </span>
      </div>

      {post.base_caption && (
        <p className="text-xs m-0 line-clamp-2" style={{ color: "var(--color-ink-muted)" }}>{post.base_caption}</p>
      )}

      <div className="flex items-center justify-between pt-1" style={{ borderTop: "1px solid var(--color-hairline-soft)" }}>
        <div className="flex items-center gap-1.5">
          {post.targets.map((tgt) => (
            <span key={tgt.id} title={`${tgt.platform} ${tgt.account_username}`} className="w-6 h-6 rounded-full grid place-items-center" style={{ background: "var(--color-surface-raised)" }}>
              <PlatformIcon platform={tgt.platform} size={12} />
            </span>
          ))}
        </div>
        <div className="flex items-center gap-1" onPointerDown={(e) => e.stopPropagation()}>
          <button type="button" onClick={onEdit} className="w-7 h-7 rounded-full grid place-items-center cursor-pointer" style={{ color: "var(--color-ink-soft)" }}>
            <Edit3 size={13} />
          </button>
          <button type="button" onClick={onDuplicate} className="w-7 h-7 rounded-full grid place-items-center cursor-pointer" style={{ color: "var(--color-ink-soft)" }}>
            <Copy size={13} />
          </button>
          {post.status !== "publishing" && (
            <button type="button" onClick={onDeleteRequest} className="w-7 h-7 rounded-full grid place-items-center cursor-pointer" style={{ color: "var(--color-status-pink)" }}>
              <Trash2 size={13} />
            </button>
          )}
        </div>
      </div>
    </div>
  );
}

function KanbanColumn({
  colKey,
  label,
  posts,
  children
}: {
  colKey: ColumnKey;
  label: string;
  posts: Post[];
  children: React.ReactNode;
}) {
  const { setNodeRef, isOver } = useDroppable({ id: colKey });
  return (
    <div
      ref={setNodeRef}
      className="min-w-[260px] flex-1 rounded-2xl p-3 flex flex-col gap-3 transition-colors"
      style={{
        background: isOver ? "var(--color-surface-raised)" : "var(--color-surface-alt)",
        border: `1px solid ${isOver ? "var(--color-primary)" : "var(--color-hairline-soft)"}`
      }}
    >
      <div className="flex items-center justify-between px-1">
        <span className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--color-ink-soft)" }}>{label}</span>
        <span className="font-mono-data text-xs px-2 py-0.5 rounded-full" style={{ background: "var(--color-surface-raised)", color: "var(--color-ink-muted)" }}>
          {posts.length}
        </span>
      </div>
      <div className="grid gap-2.5">{children}</div>
    </div>
  );
}

export function BoardPage() {
  const { t, translateError } = useI18n();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const { invalidatePosts } = useInvalidateSlice2();

  const [view, setView] = useState<"kanban" | "list">("kanban");
  const [platform, setPlatform] = useState("");
  const [q, setQ] = useState("");
  const [error, setError] = useState("");
  const [deleteTarget, setDeleteTarget] = useState<Post | null>(null);

  const boardQuery = useBoardPosts({ platform, q });
  const posts = boardQuery.data?.items ?? [];
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 6 } }));

  const grouped: Record<ColumnKey, Post[]> = {
    idea: [],
    drafting: [],
    ready: [],
    scheduled: [],
    issues: []
  };
  for (const p of posts) {
    if (p.status === "idea" || p.status === "drafting" || p.status === "ready" || p.status === "scheduled") {
      grouped[p.status].push(p);
    } else {
      grouped.issues.push(p);
    }
  }

  const moveStatus = async (post: Post, nextStatus: "idea" | "drafting" | "ready") => {
    if (post.status === nextStatus) return;
    setError("");
    const queryKey = ["posts-board", platform, q];
    const prev = qc.getQueryData<{ items: Post[] }>(queryKey);
    qc.setQueryData<{ items: Post[] }>(queryKey, (old) =>
      old ? { ...old, items: old.items.map((it) => (it.id === post.id ? { ...it, status: nextStatus } : it)) } : old
    );
    try {
      await apiFetch(`/api/v1/posts/${post.id}`, {
        method: "PATCH",
        body: JSON.stringify({ expected_updated_at: post.updated_at, status: nextStatus })
      });
      invalidatePosts(post.id);
    } catch (err) {
      qc.setQueryData(queryKey, prev);
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    }
  };

  const handleDragEnd = (event: DragEndEvent) => {
    const overCol = event.over?.id as ColumnKey | undefined;
    if (!overCol) return;
    const post = posts.find((p) => p.id === String(event.active.id));
    if (!post) return;
    if (overCol === "scheduled") {
      navigate(`/composer/${post.id}`);
      return;
    }
    if (overCol === "idea" || overCol === "drafting" || overCol === "ready") {
      void moveStatus(post, overCol);
    }
  };

  const handleDuplicate = async (post: Post) => {
    setError("");
    try {
      await apiFetch(`/api/v1/posts/${post.id}/duplicate`, { method: "POST" });
      invalidatePosts();
    } catch (err) {
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    }
  };

  const confirmDelete = async () => {
    if (!deleteTarget) return;
    setError("");
    try {
      await apiFetch(`/api/v1/posts/${deleteTarget.id}`, { method: "DELETE" });
      setDeleteTarget(null);
      invalidatePosts();
    } catch (err) {
      setDeleteTarget(null);
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    }
  };

  const colDefs: { key: ColumnKey; label: string }[] = [
    { key: "idea", label: t("boardColIdea") },
    { key: "drafting", label: t("boardColDrafting") },
    { key: "ready", label: t("boardColReady") },
    { key: "scheduled", label: t("boardColScheduled") },
    { key: "issues", label: t("boardColIssues") }
  ];

  return (
    <div className="grid gap-5">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="font-serif-display text-4xl m-0">{t("boardTitle")}</h1>
          <p className="text-sm mt-1.5 mb-0" style={{ color: "var(--color-ink-muted)" }}>{t("boardSubtitle")}</p>
        </div>

        <div className="hidden md:flex items-center gap-1 p-1 rounded-full" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-soft)" }}>
          {(["kanban", "list"] as const).map((v) => (
            <button
              key={v}
              onClick={() => setView(v)}
              className="relative h-8 px-4 rounded-full text-xs font-medium cursor-pointer"
              style={{ color: view === v ? "var(--color-on-primary)" : "var(--color-ink-muted)" }}
            >
              {view === v && (
                <motion.span
                  layoutId="board-view-pill"
                  className="absolute inset-0 rounded-full"
                  style={{ background: "var(--color-primary)" }}
                  transition={{ duration: 0.16 }}
                />
              )}
              <span className="relative z-10">{v === "kanban" ? t("boardViewKanban") : t("boardViewList")}</span>
            </button>
          ))}
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-1.5">
          {[
            { k: "", label: t("boardFilterAll") },
            { k: "x", label: "X" },
            { k: "instagram", label: "Instagram" },
            { k: "tiktok", label: "TikTok" }
          ].map((chip) => (
            <button
              key={chip.k}
              onClick={() => setPlatform(chip.k)}
              className="h-8 px-3.5 rounded-full text-xs font-medium inline-flex items-center gap-1.5 cursor-pointer"
              style={
                platform === chip.k
                  ? { background: "var(--color-primary)", color: "var(--color-on-primary)" }
                  : { background: "var(--color-surface)", border: "1px solid var(--color-hairline-soft)", color: "var(--color-ink-soft)" }
              }
            >
              {chip.k && <PlatformIcon platform={chip.k as "x" | "instagram" | "tiktok"} size={12} />}
              <span>{chip.label}</span>
            </button>
          ))}
        </div>

        <div className="relative min-w-[230px]">
          <Search size={14} className="absolute left-3.5 top-1/2 -translate-y-1/2" style={{ color: "var(--color-ink-muted)" }} />
          <input
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder={t("boardSearchPlaceholder")}
            className="w-full h-9 pl-9 pr-4 rounded-full text-xs outline-none"
            style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}
          />
        </div>
      </div>

      {error && (
        <div className="rounded-xl px-4 py-2.5 text-xs font-medium" style={{ background: "var(--color-tag-pink)", color: "var(--color-status-pink)" }}>
          {error}
        </div>
      )}

      {posts.length === 0 && !boardQuery.isLoading ? (
        <div className="rounded-2xl p-10 text-center text-sm" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-soft)", color: "var(--color-ink-muted)" }}>
          {t("boardEmpty")}
        </div>
      ) : (
        <>
          {view === "kanban" && (
            <div className="hidden md:block overflow-x-auto pb-2">
              <DndContext sensors={sensors} onDragEnd={handleDragEnd}>
                <div className="flex gap-3 min-w-[1120px]">
                  {colDefs.map((col) => (
                    <KanbanColumn key={col.key} colKey={col.key} label={col.label} posts={grouped[col.key]}>
                      {grouped[col.key].map((post) => (
                        <KanbanCard
                          key={post.id}
                          post={post}
                          onEdit={() => navigate(`/composer/${post.id}`)}
                          onDuplicate={() => void handleDuplicate(post)}
                          onDeleteRequest={() => setDeleteTarget(post)}
                        />
                      ))}
                    </KanbanColumn>
                  ))}
                </div>
              </DndContext>
            </div>
          )}

          <div className={view === "list" ? "grid gap-2" : "grid gap-2 md:hidden"}>
            {posts.map((post) => {
              const tone = statusTone(post.status);
              const editableStatus = post.status === "idea" || post.status === "drafting" || post.status === "ready";
              return (
                <div
                  key={post.id}
                  className="rounded-2xl p-3.5 flex flex-wrap items-center justify-between gap-3"
                  style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <span className="text-sm font-medium truncate">{post.title || post.base_caption.slice(0, 50) || "Untitled"}</span>
                      <span className="h-5 px-2 rounded-full text-[10px] font-mono-data uppercase inline-flex items-center" style={{ background: tone.bg, color: tone.color }}>
                        {post.status}
                      </span>
                    </div>
                    <div className="text-xs mt-1 truncate" style={{ color: "var(--color-ink-muted)" }}>{post.base_caption}</div>
                  </div>

                  <div className="flex items-center gap-2">
                    {editableStatus && (
                      <select
                        aria-label={t("boardStatusChange")}
                        value={post.status}
                        onChange={(e) => void moveStatus(post, e.target.value as "idea" | "drafting" | "ready")}
                        className="h-8 px-3 rounded-full text-xs outline-none"
                        style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}
                      >
                        <option value="idea">Idea</option>
                        <option value="drafting">Drafting</option>
                        <option value="ready">Ready</option>
                      </select>
                    )}
                    <button onClick={() => navigate(`/composer/${post.id}`)} className="h-8 px-3 rounded-full text-xs cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
                      {t("edit")}
                    </button>
                    <button onClick={() => void handleDuplicate(post)} className="h-8 px-3 rounded-full text-xs cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
                      {t("duplicate")}
                    </button>
                    {post.status !== "publishing" && (
                      <button onClick={() => setDeleteTarget(post)} className="h-8 px-3 rounded-full text-xs cursor-pointer" style={{ color: "var(--color-status-pink)", border: "1px solid var(--color-tag-pink)" }}>
                        {t("delete")}
                      </button>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        </>
      )}

      {deleteTarget && (
        <div className="fixed inset-0 z-50 grid place-items-center p-4" style={{ background: "rgba(0,0,0,0.65)", backdropFilter: "blur(8px)" }}>
          <div className="w-full max-w-md rounded-2xl p-6 grid gap-4" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
            <h2 className="text-base font-medium m-0">{t("deleteConfirmTitle")}</h2>
            <p className="text-xs m-0" style={{ color: deleteTarget.status === "posted" ? "var(--color-status-amber)" : "var(--color-ink-muted)" }}>
              {deleteTarget.status === "posted" ? t("deleteLocalArchiveWarn") : t("deleteConfirmDesc")}
            </p>
            <div className="flex justify-end gap-2">
              <button onClick={() => setDeleteTarget(null)} className="h-9 px-4 rounded-full text-xs cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
                {t("cancel")}
              </button>
              <button onClick={() => void confirmDelete()} className="h-9 px-5 rounded-full text-xs font-medium cursor-pointer" style={{ background: "var(--color-tag-pink)", color: "var(--color-status-pink)" }}>
                {t("delete")}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

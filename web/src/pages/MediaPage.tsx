import React, { useRef, useState } from "react";
import { Film, Image as ImageIcon, Trash2, UploadCloud, X } from "lucide-react";
import { ApiError, apiFetch, probeVideoMetadata, uploadMediaWithProgress } from "../lib/api";
import { MediaAsset, useInvalidateSlice2, useMediaList } from "../hooks/useSlice2";
import { useI18n } from "../i18n";

interface BlockingPost {
  id: string;
  title: string;
  status: string;
  scheduled_at?: string;
}

function formatBytes(bytes: number): string {
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function formatDuration(ms?: number): string {
  if (!ms || ms <= 0) return "";
  const sec = Math.round(ms / 1000);
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return `${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
}

export function MediaPage() {
  const { t, translateError } = useI18n();
  const [kind, setKind] = useState<string>("");
  const [dragOver, setDragOver] = useState(false);
  const [uploadPct, setUploadPct] = useState<number | null>(null);
  const [uploadFileName, setUploadFileName] = useState("");
  const [error, setError] = useState("");
  const [blockedPosts, setBlockedPosts] = useState<BlockingPost[] | null>(null);
  const abortRef = useRef<(() => void) | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const mediaQuery = useMediaList(kind, "library");
  const { invalidateMedia } = useInvalidateSlice2();
  const items: MediaAsset[] = mediaQuery.data?.pages.flatMap((p) => p.items) ?? [];

  const handleFiles = async (files: FileList | null) => {
    if (!files || files.length === 0) return;
    setError("");
    for (const file of Array.from(files)) {
      setUploadFileName(file.name);
      setUploadPct(0);
      try {
        const meta = await probeVideoMetadata(file);
        const { promise, abort } = uploadMediaWithProgress<MediaAsset>(
          file,
          { purpose: "library", ...meta },
          (pct) => setUploadPct(pct)
        );
        abortRef.current = abort;
        await promise;
        await invalidateMedia();
      } catch (err) {
        if (err instanceof ApiError && err.code !== "UPLOAD_ABORTED") {
          setError(translateError(err.code, err.message, err.meta));
        } else if (!(err instanceof ApiError)) {
          setError(t("err_DEFAULT"));
        }
      } finally {
        abortRef.current = null;
        setUploadPct(null);
        setUploadFileName("");
      }
    }
  };

  const handleDelete = async (asset: MediaAsset) => {
    setError("");
    try {
      await apiFetch(`/api/v1/media/${asset.id}`, { method: "DELETE" });
      await invalidateMedia();
    } catch (err) {
      if (err instanceof ApiError && err.code === "MEDIA_IN_USE") {
        const posts = (err.meta?.posts as BlockingPost[]) || [];
        setBlockedPosts(posts);
        return;
      }
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    }
  };

  return (
    <div className="max-w-6xl grid gap-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="font-serif-display text-4xl m-0">{t("mediaTitle")}</h1>
          <p className="text-sm mt-1.5 mb-0" style={{ color: "var(--color-ink-muted)" }}>{t("mediaSubtitle")}</p>
        </div>

        <div className="flex items-center gap-1.5 p-1 rounded-full" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-soft)" }}>
          {[
            { k: "", label: t("mediaFilterAll") },
            { k: "image", label: t("mediaFilterImage") },
            { k: "video", label: t("mediaFilterVideo") }
          ].map((opt) => (
            <button
              key={opt.k}
              onClick={() => setKind(opt.k)}
              className="h-8 px-4 rounded-full text-xs font-medium cursor-pointer transition-colors"
              style={
                kind === opt.k
                  ? { background: "var(--color-primary)", color: "var(--color-on-primary)" }
                  : { color: "var(--color-ink-muted)" }
              }
            >
              {opt.label}
            </button>
          ))}
        </div>
      </div>

      {error && (
        <div className="rounded-xl px-4 py-2.5 text-xs font-medium" style={{ background: "var(--color-tag-pink)", color: "var(--color-status-pink)" }}>
          {error}
        </div>
      )}

      <div
        onDragOver={(e) => { e.preventDefault(); setDragOver(true); }}
        onDragLeave={() => setDragOver(false)}
        onDrop={(e) => { e.preventDefault(); setDragOver(false); void handleFiles(e.dataTransfer.files); }}
        onClick={() => uploadPct === null && fileInputRef.current?.click()}
        className="rounded-2xl p-6 text-center cursor-pointer transition-colors"
        style={{
          background: dragOver ? "var(--color-surface-raised)" : "var(--color-surface)",
          border: `1px dashed ${dragOver ? "var(--color-primary)" : "var(--color-hairline)"}`
        }}
      >
        <input
          ref={fileInputRef}
          type="file"
          multiple
          accept="image/jpeg,image/png,image/webp,video/mp4,video/quicktime"
          className="hidden"
          onChange={(e) => { void handleFiles(e.target.files); e.target.value = ""; }}
        />

        {uploadPct !== null ? (
          <div className="max-w-md mx-auto grid gap-3" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between text-xs">
              <span className="truncate font-medium">{uploadFileName}</span>
              <span className="font-mono-data">{uploadPct}%</span>
            </div>
            <div className="h-2 rounded-full overflow-hidden" style={{ background: "var(--color-surface-raised)" }}>
              <div className="h-full transition-all" style={{ width: `${uploadPct}%`, background: "var(--color-primary)" }} />
            </div>
            <div>
              <button
                type="button"
                onClick={() => abortRef.current?.()}
                className="h-8 px-4 rounded-full text-xs font-medium inline-flex items-center gap-1.5 cursor-pointer"
                style={{ color: "var(--color-status-pink)", border: "1px solid var(--color-tag-pink)" }}
              >
                <X size={13} />
                {t("mediaAbort")}
              </button>
            </div>
          </div>
        ) : (
          <div className="grid gap-1.5 justify-items-center">
            <UploadCloud size={24} style={{ color: "var(--color-ink-muted)" }} />
            <div className="text-sm font-medium">{t("mediaDropPrompt")}</div>
            <div className="text-xs font-mono-data" style={{ color: "var(--color-ink-muted)" }}>{t("mediaUploadLimit")}</div>
          </div>
        )}
      </div>

      {items.length === 0 && !mediaQuery.isLoading ? (
        <div className="rounded-2xl p-10 text-center text-sm" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-soft)", color: "var(--color-ink-muted)" }}>
          {t("mediaEmpty")}
        </div>
      ) : (
        <div className="grid grid-cols-2 md:grid-cols-3 lg:grid-cols-4 gap-4">
          {items.map((asset) => (
            <div key={asset.id} className="rounded-2xl overflow-hidden flex flex-col" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
              <div className="relative aspect-[4/3] bg-black/30 overflow-hidden">
                {asset.media_kind === "video" ? (
                  <video src={asset.preview_url} muted preload="metadata" className="w-full h-full object-cover" />
                ) : (
                  <img src={asset.preview_url} alt={asset.original_filename} loading="lazy" className="w-full h-full object-cover" />
                )}
                <div className="absolute top-2.5 left-2.5 h-6 px-2 rounded-full text-[11px] font-mono-data inline-flex items-center gap-1" style={{ background: "var(--color-surface-glass)", border: "1px solid var(--color-hairline-soft)" }}>
                  {asset.media_kind === "video" ? <Film size={11} /> : <ImageIcon size={11} />}
                  <span>{asset.media_kind === "video" ? (formatDuration(asset.duration_ms) || "VIDEO") : "IMG"}</span>
                </div>
              </div>
              <div className="p-3 flex items-center justify-between gap-2">
                <div className="min-w-0">
                  <div className="text-xs font-medium truncate">{asset.original_filename}</div>
                  <div className="text-[11px] font-mono-data" style={{ color: "var(--color-ink-muted)" }}>
                    {formatBytes(asset.size_bytes)}{asset.width && asset.height ? ` · ${asset.width}x${asset.height}` : ""}
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => handleDelete(asset)}
                  title={t("mediaDelete")}
                  className="w-8 h-8 rounded-full grid place-items-center shrink-0 cursor-pointer"
                  style={{ color: "var(--color-ink-muted)", border: "1px solid var(--color-hairline-soft)" }}
                >
                  <Trash2 size={14} />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      {mediaQuery.hasNextPage && (
        <div className="flex justify-center">
          <button
            type="button"
            onClick={() => mediaQuery.fetchNextPage()}
            disabled={mediaQuery.isFetchingNextPage}
            className="h-9 px-5 rounded-full text-xs font-medium cursor-pointer"
            style={{ border: "1px solid var(--color-hairline)" }}
          >
            {t("mediaLoadMore")}
          </button>
        </div>
      )}

      {blockedPosts && (
        <div className="fixed inset-0 z-50 grid place-items-center p-4" style={{ background: "rgba(0,0,0,0.65)", backdropFilter: "blur(8px)" }}>
          <div className="w-full max-w-md rounded-2xl p-6 grid gap-4" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
            <h2 className="text-base font-medium m-0">{t("mediaBlockedTitle")}</h2>
            <p className="text-xs m-0" style={{ color: "var(--color-ink-muted)" }}>{t("mediaBlockedDesc")}</p>
            <div className="grid gap-2 max-h-56 overflow-y-auto">
              {blockedPosts.map((bp) => (
                <div key={bp.id} className="rounded-xl px-3 py-2 text-xs flex items-center justify-between" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline-soft)" }}>
                  <span className="font-medium truncate">{bp.title || bp.id.slice(0, 8)}</span>
                  <span className="font-mono-data uppercase text-[11px]" style={{ color: "var(--color-status-amber)" }}>{bp.status}</span>
                </div>
              ))}
            </div>
            <div className="flex justify-end">
              <button onClick={() => setBlockedPosts(null)} className="h-9 px-5 rounded-full text-xs font-medium cursor-pointer" style={{ background: "var(--color-primary)", color: "var(--color-on-primary)" }}>
                {t("close")}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

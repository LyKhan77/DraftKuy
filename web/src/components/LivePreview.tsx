import React, { useState } from "react";
import { AlertCircle, CheckCircle2 } from "lucide-react";
import { MediaAsset, SocialAccount } from "../hooks/useSlice2";
import { PlatformIcon } from "./PlatformIcons";
import { useI18n } from "../i18n";

type AspectRatio = "1:1" | "4:5" | "9:16" | "16:9";

const ASPECT_CLASS: Record<AspectRatio, string> = {
  "1:1": "aspect-square",
  "4:5": "aspect-[4/5]",
  "9:16": "aspect-[9/16] max-w-[240px] mx-auto",
  "16:9": "aspect-video"
};

function weightedXLength(caption: string): number {
  const urls = caption.match(/https?:\/\/[^\s]+/g) || [];
  let total = Array.from(caption).length;
  for (const u of urls) {
    total = total - Array.from(u).length + 23;
  }
  return total;
}

export interface PreviewIssue {
  code: string;
  meta?: Record<string, unknown>;
}

export function validatePreviewTarget(
  platform: "x" | "instagram" | "tiktok",
  caption: string,
  media: MediaAsset[],
  opts: Record<string, unknown>
): PreviewIssue[] {
  const issues: PreviewIssue[] = [];
  const imgs = media.filter((m) => m.media_kind === "image");
  const vids = media.filter((m) => m.media_kind === "video");

  if (platform === "x") {
    const len = weightedXLength(caption);
    if (len > 280) issues.push({ code: "VALIDATION_CAPTION_TOO_LONG", meta: { max: 280, actual: len } });
    if (imgs.length > 0 && vids.length > 0) issues.push({ code: "VALIDATION_MEDIA_MIX_UNSUPPORTED" });
    if (imgs.length > 4 || vids.length > 1) issues.push({ code: "VALIDATION_MEDIA_COUNT_EXCEEDED", meta: { max: 4 } });
    if (imgs.some((m) => m.size_bytes > 5 << 20)) issues.push({ code: "VALIDATION_MEDIA_TOO_LARGE" });
    if (vids.some((m) => m.mime_type !== "video/mp4")) issues.push({ code: "VALIDATION_MEDIA_TYPE_UNSUPPORTED" });
  } else if (platform === "instagram") {
    const len = Array.from(caption).length;
    if (len > 2200) issues.push({ code: "VALIDATION_CAPTION_TOO_LONG", meta: { max: 2200, actual: len } });
    if (media.length === 0) issues.push({ code: "VALIDATION_MEDIA_REQUIRED" });
    if (media.length > 10) issues.push({ code: "VALIDATION_MEDIA_COUNT_EXCEEDED", meta: { max: 10 } });
    if (imgs.some((m) => m.size_bytes > 8 << 20)) issues.push({ code: "VALIDATION_MEDIA_TOO_LARGE" });
    const maxVid = media.length >= 2 ? (100 << 20) : (300 << 20);
    if (vids.some((m) => m.size_bytes > maxVid)) issues.push({ code: "VALIDATION_MEDIA_TOO_LARGE" });
    if (media.length === 1 && vids.length === 1 && opts.cover_mode === "custom" && !opts.cover_media_id) {
      issues.push({ code: "VALIDATION_INVALID_OPTION" });
    }
  } else if (platform === "tiktok") {
    const len = Array.from(caption).length;
    if (len > 2200) issues.push({ code: "VALIDATION_CAPTION_TOO_LONG", meta: { max: 2200, actual: len } });
    if (media.length === 0) issues.push({ code: "VALIDATION_MEDIA_REQUIRED" });
    else if (media.length > 1) issues.push({ code: "VALIDATION_MEDIA_COUNT_EXCEEDED", meta: { max: 1 } });
    else if (media[0].media_kind !== "video") issues.push({ code: "VALIDATION_MEDIA_TYPE_UNSUPPORTED" });
  }
  return issues;
}

export function LivePreview({
  account,
  caption,
  media,
  options,
  customCoverAsset
}: {
  account?: SocialAccount;
  caption: string;
  media: MediaAsset[];
  options: Record<string, unknown>;
  customCoverAsset?: MediaAsset | null;
}) {
  const { t, translateError } = useI18n();
  const [ratio, setRatio] = useState<AspectRatio>(account?.platform === "tiktok" ? "9:16" : "4:5");
  const platform = account?.platform || "x";
  const maxChars = platform === "x" ? 280 : 2200;
  const charCount = platform === "x" ? weightedXLength(caption) : Array.from(caption).length;
  const overLimit = charCount > maxChars;
  const issues = validatePreviewTarget(platform, caption, media, options);
  const first = media[0];
  const coverTimestamp =
    platform === "instagram"
      ? Number(options.thumb_offset_ms || 0)
      : platform === "tiktok"
        ? Number(options.video_cover_timestamp_ms || 0)
        : 0;

  return (
    <div className="rounded-2xl p-5 grid gap-4 sticky top-0" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          {account && (
            <span className="w-7 h-7 rounded-full grid place-items-center" style={{ background: "var(--color-surface-raised)" }}>
              <PlatformIcon platform={account.platform} size={13} />
            </span>
          )}
          <span className="text-xs font-medium">{account ? account.username : t("composerPreviewTab")}</span>
        </div>

        <div className="flex items-center gap-1 p-0.5 rounded-full" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline-soft)" }}>
          {(["1:1", "4:5", "9:16", "16:9"] as AspectRatio[]).map((r) => (
            <button
              key={r}
              type="button"
              onClick={() => setRatio(r)}
              className="h-6 px-2.5 rounded-full text-[11px] font-mono-data cursor-pointer"
              style={
                ratio === r
                  ? { background: "var(--color-primary)", color: "var(--color-on-primary)" }
                  : { color: "var(--color-ink-muted)" }
              }
            >
              {r}
            </button>
          ))}
        </div>
      </div>

      {first && (
        <div className={`relative w-full rounded-xl overflow-hidden bg-black/40 ${ASPECT_CLASS[ratio]}`}>
          {platform === "instagram" && options.cover_mode === "custom" && customCoverAsset ? (
            <img src={customCoverAsset.preview_url} alt="Cover" className="w-full h-full object-cover" />
          ) : first.media_kind === "video" ? (
            <video src={first.preview_url} controls muted preload="metadata" className="w-full h-full object-cover" />
          ) : (
            <img src={first.preview_url} alt={first.original_filename} className="w-full h-full object-cover" />
          )}
          {first.media_kind === "video" && (
            <span className="absolute top-2.5 left-2.5 h-6 px-2.5 rounded-full text-[11px] font-mono-data inline-flex items-center" style={{ background: "var(--color-surface-glass)", border: "1px solid var(--color-hairline-soft)" }}>
              Cover { (coverTimestamp / 1000).toFixed(1) }s
            </span>
          )}
          {media.length > 1 && (
            <span className="absolute top-2.5 right-2.5 h-6 px-2.5 rounded-full text-[11px] font-mono-data inline-flex items-center" style={{ background: "var(--color-surface-glass)", border: "1px solid var(--color-hairline-soft)" }}>
              1 / {media.length}
            </span>
          )}
        </div>
      )}

      <div className="rounded-xl p-3.5 grid gap-2" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline-soft)" }}>
        <div className="text-sm whitespace-pre-wrap break-words leading-relaxed">
          {caption.length > 140 && platform !== "x" ? (
            <>
              <span>{caption.slice(0, 140)}</span>
              <span className="text-xs ml-1" style={{ color: "var(--color-ink-muted)" }}>{t("composerSeeMore")}</span>
            </>
          ) : (
            caption || <span style={{ color: "var(--color-ink-muted)" }}>{t("composerCaptionPlaceholder")}</span>
          )}
        </div>
        <div className="flex justify-end">
          <span className="font-mono-data text-xs" style={{ color: overLimit ? "var(--color-status-pink)" : "var(--color-ink-muted)" }}>
            {charCount} / {maxChars}
          </span>
        </div>
      </div>

      <div className="grid gap-1.5">
        <div className="text-[11px] uppercase font-mono-data" style={{ color: "var(--color-ink-muted)" }}>{t("composerValidationTitle")}</div>
        {issues.length === 0 ? (
          <div className="rounded-xl px-3 py-2 text-xs inline-flex items-center gap-2" style={{ background: "var(--color-tag-green)", color: "var(--color-status-green)" }}>
            <CheckCircle2 size={14} />
            <span>{t("composerValidationOk")}</span>
          </div>
        ) : (
          issues.map((is, idx) => (
            <div key={idx} className="rounded-xl px-3 py-2 text-xs inline-flex items-center gap-2" style={{ background: "var(--color-tag-pink)", color: "var(--color-status-pink)" }}>
              <AlertCircle size={14} className="shrink-0" />
              <span>{translateError(is.code, is.code, is.meta)}</span>
            </div>
          ))
        )}
      </div>
    </div>
  );
}

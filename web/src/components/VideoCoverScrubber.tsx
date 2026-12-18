import React, { useRef, useState } from "react";
import { UploadCloud } from "lucide-react";
import { ApiError, uploadMediaWithProgress } from "../lib/api";
import { MediaAsset } from "../hooks/useSlice2";
import { useI18n } from "../i18n";

function formatMS(ms: number): string {
  const totalSec = ms / 1000;
  const m = Math.floor(totalSec / 60);
  const s = (totalSec % 60).toFixed(1).padStart(4, "0");
  return `${String(m).padStart(2, "0")}:${s}`;
}

export function VideoCoverScrubber({
  videoAsset,
  timestampMs,
  onChangeTimestamp,
  allowCustomCover = false,
  coverMode = "frame",
  onChangeCoverMode,
  customCoverAsset,
  onUploadedCustomCover,
  disabled = false
}: {
  videoAsset: MediaAsset;
  timestampMs: number;
  onChangeTimestamp: (ms: number) => void;
  allowCustomCover?: boolean;
  coverMode?: "frame" | "custom";
  onChangeCoverMode?: (mode: "frame" | "custom") => void;
  customCoverAsset?: MediaAsset | null;
  onUploadedCustomCover?: (asset: MediaAsset) => void;
  disabled?: boolean;
}) {
  const { t, translateError } = useI18n();
  const videoRef = useRef<HTMLVideoElement>(null);
  const coverInputRef = useRef<HTMLInputElement>(null);
  const [durationMs, setDurationMs] = useState<number>(videoAsset.duration_ms || 15000);
  const [uploadPct, setUploadPct] = useState<number | null>(null);
  const [coverErr, setCoverErr] = useState("");

  const handleScrub = (ms: number) => {
    onChangeTimestamp(ms);
    if (videoRef.current && Number.isFinite(videoRef.current.duration)) {
      videoRef.current.currentTime = ms / 1000;
    }
  };

  const handleUploadCustomCover = async (file: File | null | undefined) => {
    if (!file || !onUploadedCustomCover) return;
    setCoverErr("");
    setUploadPct(0);
    try {
      const { promise } = uploadMediaWithProgress<MediaAsset>(file, { purpose: "cover" }, setUploadPct);
      const uploaded = await promise;
      onUploadedCustomCover(uploaded);
    } catch (err) {
      setCoverErr(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    } finally {
      setUploadPct(null);
    }
  };

  return (
    <div className="rounded-2xl p-4 grid gap-3" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline-soft)" }}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-xs font-medium">{t("composerCoverScrubberLabel")}</span>
        {allowCustomCover && onChangeCoverMode && (
          <div className="flex items-center gap-1 p-0.5 rounded-full" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-soft)" }}>
            {(["frame", "custom"] as const).map((mode) => (
              <button
                key={mode}
                type="button"
                disabled={disabled}
                onClick={() => onChangeCoverMode(mode)}
                className="h-7 px-3 rounded-full text-[11px] font-medium cursor-pointer"
                style={
                  coverMode === mode
                    ? { background: "var(--color-primary)", color: "var(--color-on-primary)" }
                    : { color: "var(--color-ink-muted)" }
                }
              >
                {mode === "frame" ? t("composerCoverModeFrame") : t("composerCoverModeCustom")}
              </button>
            ))}
          </div>
        )}
      </div>

      {(!allowCustomCover || coverMode === "frame") ? (
        <div className="grid gap-2.5">
          <video
            ref={videoRef}
            src={videoAsset.preview_url}
            muted
            playsInline
            preload="metadata"
            onLoadedMetadata={() => {
              const d = videoRef.current?.duration;
              if (d && Number.isFinite(d) && d > 0) setDurationMs(Math.round(d * 1000));
              if (videoRef.current && timestampMs > 0) videoRef.current.currentTime = timestampMs / 1000;
            }}
            className="w-full max-h-48 rounded-xl bg-black object-contain"
          />
          <div className="flex items-center gap-3">
            <input
              type="range"
              min={0}
              max={Math.max(1000, durationMs)}
              step={100}
              disabled={disabled}
              value={Math.min(timestampMs, Math.max(1000, durationMs))}
              onChange={(e) => handleScrub(Number(e.target.value))}
              className="flex-1 accent-[var(--color-primary)] cursor-pointer"
            />
            <span className="font-mono-data text-xs shrink-0" style={{ color: "var(--color-ink-soft)" }}>
              {formatMS(timestampMs)}
            </span>
          </div>
        </div>
      ) : (
        <div className="grid gap-2.5">
          {coverErr && (
            <div className="rounded-xl px-3 py-2 text-xs" style={{ background: "var(--color-tag-pink)", color: "var(--color-status-pink)" }}>
              {coverErr}
            </div>
          )}
          <input
            ref={coverInputRef}
            type="file"
            accept="image/jpeg,image/png,image/webp"
            className="hidden"
            onChange={(e) => {
              const file = e.target.files?.[0];
              e.target.value = "";
              void handleUploadCustomCover(file);
            }}
          />
          {customCoverAsset && (
            <img src={customCoverAsset.preview_url} alt="Reels Cover" className="w-32 aspect-[9/16] rounded-xl object-cover" style={{ border: "1px solid var(--color-hairline)" }} />
          )}
          <div>
            <button
              type="button"
              disabled={disabled || uploadPct !== null}
              onClick={() => coverInputRef.current?.click()}
              className="h-9 px-4 rounded-full text-xs font-medium inline-flex items-center gap-2 cursor-pointer"
              style={{ border: "1px solid var(--color-hairline)" }}
            >
              <UploadCloud size={14} />
              <span>{uploadPct !== null ? `${uploadPct}%` : t("composerCoverUploadBtn")}</span>
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

import React, { useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { Calendar, Copy, ExternalLink, FolderOpen, Plus, RotateCcw, Send, Trash2, UploadCloud, X } from "lucide-react";
import { ApiError, apiFetch, probeVideoMetadata, uploadMediaWithProgress } from "../lib/api";
import { MediaAsset, Post, SocialAccount, useAccounts, useInvalidateSlice2, useMediaList, usePost } from "../hooks/useSlice2";
import { publishNowPost, retryPost, schedulePost, toLocalDatetimeInputValue, unschedulePost } from "../hooks/useSlice3";
import { PlatformIcon } from "../components/PlatformIcons";
import { VideoCoverScrubber } from "../components/VideoCoverScrubber";
import { LivePreview } from "../components/LivePreview";
import { useI18n } from "../i18n";

interface TargetDraftState {
  socialAccountID: string;
  captionOverride: string | null;
  mediaIDsOverride: string[] | null;
  options: Record<string, unknown>;
}

function defaultOptions(platform: "x" | "instagram" | "tiktok"): Record<string, unknown> {
  if (platform === "instagram") {
    return { share_to_feed: true, cover_mode: "frame", thumb_offset_ms: 0, cover_media_id: null, alt_texts: {} };
  }
  if (platform === "tiktok") {
    return {
      publish_mode: "inbox_draft",
      video_cover_timestamp_ms: 0,
      privacy_level: "SELF_ONLY",
      allow_comment: true,
      allow_duet: true,
      allow_stitch: true
    };
  }
  return {};
}

export function ComposerPage() {
  const { id } = useParams();
  const isEdit = Boolean(id);
  const navigate = useNavigate();
  const { t, translateError } = useI18n();
  const { invalidatePosts, invalidateMedia } = useInvalidateSlice2();

  const accountsQuery = useAccounts();
  const postQuery = usePost(id);
  const mediaLibraryQuery = useMediaList("", "library");
  const coverLibraryQuery = useMediaList("image", "cover");

  const accounts = accountsQuery.data?.items ?? [];
  const libraryItems = mediaLibraryQuery.data?.pages.flatMap((p) => p.items) ?? [];
  const coverItems = coverLibraryQuery.data?.pages.flatMap((p) => p.items) ?? [];

  const [title, setTitle] = useState("");
  const [baseCaption, setBaseCaption] = useState("");
  const [draftStatus, setDraftStatus] = useState<"idea" | "drafting" | "ready">("drafting");
  const [baseMediaIDs, setBaseMediaIDs] = useState<string[]>([]);
  const [targetMap, setTargetMap] = useState<Record<string, TargetDraftState>>({});
  const [activeTab, setActiveTab] = useState<string>("base");
  const [mobilePane, setMobilePane] = useState<"editor" | "preview">("editor");
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const [busyAction, setBusyAction] = useState(false);
  const [scheduleInput, setScheduleInput] = useState(() => toLocalDatetimeInputValue());
  const [validationIssues, setValidationIssues] = useState<Array<{ platform?: string; code: string; meta?: Record<string, unknown> }>>([]);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const [conflict, setConflict] = useState(false);
  const [pickerOpenFor, setPickerOpenFor] = useState<"base" | string | null>(null);
  const [discardModal, setDiscardModal] = useState(false);
  const [deleteModal, setDeleteModal] = useState(false);
  const [uploadPct, setUploadPct] = useState<number | null>(null);
  const [uploadedAssets, setUploadedAssets] = useState<Record<string, MediaAsset>>({});
  const fileInputRef = useRef<HTMLInputElement>(null);

  const assetIndex = useMemo(() => {
    const map: Record<string, MediaAsset> = { ...uploadedAssets };
    for (const a of libraryItems) map[a.id] = a;
    for (const a of coverItems) map[a.id] = a;
    for (const pm of postQuery.data?.media ?? []) map[pm.media_id] = pm.asset;
    return map;
  }, [uploadedAssets, libraryItems, coverItems, postQuery.data]);

  const hydrateFromPost = (p: Post) => {
    setTitle(p.title);
    setBaseCaption(p.base_caption);
    if (p.status === "idea" || p.status === "drafting" || p.status === "ready") {
      setDraftStatus(p.status);
    }
    setBaseMediaIDs(p.media.map((m) => m.media_id));
    const nextTargets: Record<string, TargetDraftState> = {};
    for (const tgt of p.targets) {
      nextTargets[tgt.social_account_id] = {
        socialAccountID: tgt.social_account_id,
        captionOverride: tgt.caption_override ?? null,
        mediaIDsOverride: tgt.media_ids_override ?? null,
        options: Object.keys(tgt.platform_options || {}).length > 0 ? tgt.platform_options : defaultOptions(tgt.platform)
      };
    }
    setTargetMap(nextTargets);
    setScheduleInput(toLocalDatetimeInputValue(p.scheduled_at));
    setValidationIssues([]);
    setDirty(false);
    setConflict(false);
  };

  useEffect(() => {
    if (postQuery.data) hydrateFromPost(postQuery.data);
  }, [postQuery.data?.id, postQuery.data?.updated_at]);

  const existingStatus = postQuery.data?.status;
  const isPublishingLocked = existingStatus === "publishing";
  const isPostedReadOnly = existingStatus === "posted";
  const readOnly = isPublishingLocked || isPostedReadOnly;

  const selectedTargets = Object.values(targetMap);
  const activeAccount: SocialAccount | undefined =
    activeTab !== "base"
      ? accounts.find((a) => a.id === activeTab)
      : accounts.find((a) => Boolean(targetMap[a.id])) || accounts[0];

  const previewAccount = activeAccount;
  const activeTarget = previewAccount ? targetMap[previewAccount.id] : undefined;
  const previewCaption = activeTarget?.captionOverride ?? baseCaption;
  const previewMediaIDs = activeTarget?.mediaIDsOverride ?? baseMediaIDs;
  const previewMedia = previewMediaIDs.map((mid) => assetIndex[mid]).filter(Boolean);
  const previewOptions = activeTarget?.options || (previewAccount ? defaultOptions(previewAccount.platform) : {});
  const previewCustomCover =
    typeof previewOptions.cover_media_id === "string" ? assetIndex[previewOptions.cover_media_id] : null;

  const toggleAccount = (acc: SocialAccount) => {
    if (readOnly) return;
    setDirty(true);
    setTargetMap((prev) => {
      const next = { ...prev };
      if (next[acc.id]) {
        delete next[acc.id];
        if (activeTab === acc.id) setActiveTab("base");
      } else {
        next[acc.id] = {
          socialAccountID: acc.id,
          captionOverride: null,
          mediaIDsOverride: null,
          options: defaultOptions(acc.platform)
        };
      }
      return next;
    });
  };

  const resetTarget = (acc: SocialAccount) => {
    setDirty(true);
    setTargetMap((prev) => ({
      ...prev,
      [acc.id]: {
        socialAccountID: acc.id,
        captionOverride: null,
        mediaIDsOverride: null,
        options: defaultOptions(acc.platform)
      }
    }));
  };

  const isTargetCustomized = (acc: SocialAccount, state?: TargetDraftState) => {
    if (!state) return false;
    if (state.captionOverride !== null && state.captionOverride !== "") return true;
    if (state.mediaIDsOverride !== null) return true;
    return JSON.stringify(state.options) !== JSON.stringify(defaultOptions(acc.platform));
  };

  const handleUploadNew = async (file: File | null | undefined) => {
    if (!file) return;
    setError("");
    setUploadPct(0);
    try {
      const meta = await probeVideoMetadata(file);
      const { promise } = uploadMediaWithProgress<MediaAsset>(file, { purpose: "library", ...meta }, setUploadPct);
      const asset = await promise;
      setUploadedAssets((prev) => ({ ...prev, [asset.id]: asset }));
      setBaseMediaIDs((prev) => [...prev, asset.id]);
      setDirty(true);
      await invalidateMedia();
    } catch (err) {
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    } finally {
      setUploadPct(null);
    }
  };

  const handleSave = async (): Promise<Post | null> => {
    setError("");
    setValidationIssues([]);
    setNotice("");
    setConflict(false);
    setSaving(true);
    const targetsPayload = selectedTargets.map((st) => ({
      social_account_id: st.socialAccountID,
      caption_override: st.captionOverride && st.captionOverride.length > 0 ? st.captionOverride : null,
      media_ids_override: st.mediaIDsOverride,
      platform_options: st.options
    }));

    try {
      if (!isEdit) {
        const created = await apiFetch<Post>("/api/v1/posts", {
          method: "POST",
          body: JSON.stringify({
            title,
            base_caption: baseCaption,
            status: draftStatus,
            media_ids: baseMediaIDs,
            targets: targetsPayload
          })
        });
        invalidatePosts(created.id);
        setDirty(false);
        setNotice(t("composerSaved"));
        navigate(`/composer/${created.id}`, { replace: true });
        return created;
      }

      const isRetryRecovery = existingStatus === "partial_failed" || existingStatus === "failed";
      const retryableIds = new Set(
        (postQuery.data?.targets ?? [])
          .filter((tgt) => tgt.status === "failed" || tgt.status === "missed")
          .map((tgt) => tgt.social_account_id)
      );
      const patchTargets = isRetryRecovery
        ? targetsPayload.filter((tItem) => retryableIds.has(tItem.social_account_id))
        : targetsPayload;

      const updated = await apiFetch<Post>(`/api/v1/posts/${id}`, {
        method: "PATCH",
        body: JSON.stringify({
          expected_updated_at: postQuery.data?.updated_at,
          title,
          base_caption: baseCaption,
          status: existingStatus === "idea" || existingStatus === "drafting" || existingStatus === "ready" ? draftStatus : undefined,
          media_ids: isRetryRecovery ? undefined : baseMediaIDs,
          targets: isRetryRecovery && patchTargets.length === 0 ? undefined : patchTargets,
          patch_targets_only: isRetryRecovery
        })
      });
      invalidatePosts(updated.id);
      setDirty(false);
      setNotice(t("composerSaved"));
      return updated;
    } catch (err) {
      if (err instanceof ApiError && err.code === "POST_CONFLICT") {
        setConflict(true);
      }
      if (err instanceof ApiError && Array.isArray(err.issues)) {
        setValidationIssues(err.issues as Array<{ platform?: string; code: string; meta?: Record<string, unknown> }>);
      }
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
      return null;
    } finally {
      setSaving(false);
    }
  };

  const ensureSavedPost = async (): Promise<Post | null> => {
    if (!isEdit || dirty || !postQuery.data) {
      return handleSave();
    }
    return postQuery.data;
  };

  const handleScheduleAction = async () => {
    if (!scheduleInput) return;
    setBusyAction(true);
    setError("");
    setValidationIssues([]);
    try {
      const saved = await ensureSavedPost();
      if (!saved) return;
      const updated = await schedulePost(saved.id, new Date(scheduleInput).toISOString(), saved.updated_at);
      invalidatePosts(updated.id);
      setNotice(t("composerScheduledSuccess"));
    } catch (err) {
      if (err instanceof ApiError && Array.isArray(err.issues)) {
        setValidationIssues(err.issues as Array<{ platform?: string; code: string; meta?: Record<string, unknown> }>);
      }
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    } finally {
      setBusyAction(false);
    }
  };

  const handlePublishNowAction = async () => {
    setBusyAction(true);
    setError("");
    setValidationIssues([]);
    try {
      const saved = await ensureSavedPost();
      if (!saved) return;
      const updated = await publishNowPost(saved.id, saved.updated_at);
      invalidatePosts(updated.id);
      setNotice(t("composerQueuedNow"));
    } catch (err) {
      if (err instanceof ApiError && Array.isArray(err.issues)) {
        setValidationIssues(err.issues as Array<{ platform?: string; code: string; meta?: Record<string, unknown> }>);
      }
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    } finally {
      setBusyAction(false);
    }
  };

  const handleUnscheduleAction = async () => {
    if (!id) return;
    setBusyAction(true);
    setError("");
    try {
      const updated = await unschedulePost(id);
      invalidatePosts(updated.id);
      setNotice(t("composerUnscheduled"));
    } catch (err) {
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    } finally {
      setBusyAction(false);
    }
  };

  const handleRetryAction = async () => {
    if (!id) return;
    setBusyAction(true);
    setError("");
    setValidationIssues([]);
    try {
      const saved = await ensureSavedPost();
      if (!saved) return;
      const updated = await retryPost(saved.id);
      invalidatePosts(updated.id);
      setNotice(t("composerRetryQueued"));
    } catch (err) {
      if (err instanceof ApiError && Array.isArray(err.issues)) {
        setValidationIssues(err.issues as Array<{ platform?: string; code: string; meta?: Record<string, unknown> }>);
      }
      setError(err instanceof ApiError ? translateError(err.code, err.message, err.meta) : t("err_DEFAULT"));
    } finally {
      setBusyAction(false);
    }
  };

  const handleDuplicate = async () => {
    if (!id) return;
    const dup = await apiFetch<Post>(`/api/v1/posts/${id}/duplicate`, { method: "POST" });
    invalidatePosts();
    navigate(`/composer/${dup.id}`);
  };

  const handleDelete = async () => {
    if (!id) return;
    await apiFetch(`/api/v1/posts/${id}`, { method: "DELETE" });
    invalidatePosts();
    navigate("/board", { replace: true });
  };

  const toggleMediaSelection = (mediaID: string) => {
    setDirty(true);
    if (pickerOpenFor === "base") {
      setBaseMediaIDs((prev) => (prev.includes(mediaID) ? prev.filter((x) => x !== mediaID) : [...prev, mediaID]));
      return;
    }
    if (pickerOpenFor) {
      setTargetMap((prev) => {
        const tgt = prev[pickerOpenFor];
        if (!tgt) return prev;
        const curr = tgt.mediaIDsOverride ?? baseMediaIDs;
        const nextList = curr.includes(mediaID) ? curr.filter((x) => x !== mediaID) : [...curr, mediaID];
        return { ...prev, [pickerOpenFor]: { ...tgt, mediaIDsOverride: nextList } };
      });
    }
  };

  const currentTabAccount = activeTab !== "base" ? accounts.find((a) => a.id === activeTab) : undefined;
  const currentTabState = currentTabAccount ? targetMap[currentTabAccount.id] : undefined;
  const currentTabMediaIDs = currentTabState?.mediaIDsOverride ?? baseMediaIDs;
  const currentTabMedia = currentTabMediaIDs.map((mid) => assetIndex[mid]).filter(Boolean);

  return (
    <div className="max-w-6xl grid gap-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <h1 className="font-serif-display text-4xl m-0">{isEdit ? t("composerTitleEdit") : t("composerTitleNew")}</h1>
          {existingStatus && (
            <span className="h-6 px-3 rounded-full text-[11px] font-mono-data uppercase inline-flex items-center" style={{ background: "var(--color-surface-raised)", border: "1px solid var(--color-hairline-soft)" }}>
              {existingStatus}
            </span>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => (dirty ? setDiscardModal(true) : navigate("/board"))}
            className="h-9 px-4 rounded-full text-xs cursor-pointer"
            style={{ border: "1px solid var(--color-hairline)" }}
          >
            {t("composerDiscard")}
          </button>
          {isEdit && (
            <button
              type="button"
              onClick={() => void handleDuplicate()}
              className="h-9 px-4 rounded-full text-xs inline-flex items-center gap-1.5 cursor-pointer"
              style={{ border: "1px solid var(--color-hairline)" }}
            >
              <Copy size={13} />
              <span>{t("duplicate")}</span>
            </button>
          )}
          {isEdit && !isPublishingLocked && (
            <button
              type="button"
              onClick={() => setDeleteModal(true)}
              className="h-9 px-4 rounded-full text-xs inline-flex items-center gap-1.5 cursor-pointer"
              style={{ color: "var(--color-status-pink)", border: "1px solid var(--color-tag-pink)" }}
            >
              <Trash2 size={13} />
              <span>{t("delete")}</span>
            </button>
          )}
          {!readOnly && (
            <button
              type="button"
              disabled={saving}
              onClick={() => void handleSave()}
              className="h-9 px-5 rounded-full text-xs font-medium cursor-pointer"
              style={{ background: "var(--color-primary)", color: "var(--color-on-primary)" }}
            >
              {saving ? t("composerSaving") : t("composerSaveDraft")}
            </button>
          )}
        </div>
      </div>

      {isPostedReadOnly && (
        <div className="rounded-xl px-4 py-2.5 text-xs font-medium" style={{ background: "var(--color-tag-green)", color: "var(--color-status-green)" }}>
          {t("composerReadOnlyPosted")}
        </div>
      )}
      {isPublishingLocked && (
        <div className="rounded-xl px-4 py-2.5 text-xs font-medium" style={{ background: "var(--color-tag-amber)", color: "var(--color-status-amber)" }}>
          {t("composerReadOnlyPublishing")}
        </div>
      )}
      {notice && (
        <div className="rounded-xl px-4 py-2.5 text-xs font-medium" style={{ background: "var(--color-tag-green)", color: "var(--color-status-green)" }}>
          {notice}
        </div>
      )}
      {error && (
        <div className="rounded-xl px-4 py-2.5 text-xs font-medium grid gap-2" style={{ background: "var(--color-tag-pink)", color: "var(--color-status-pink)" }}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span>{conflict ? t("composerReloadConflict") : error}</span>
            {conflict && (
              <button
                type="button"
                onClick={() => void postQuery.refetch()}
                className="h-7 px-3 rounded-full text-xs font-medium cursor-pointer"
                style={{ background: "var(--color-surface)", color: "var(--color-ink)" }}
              >
                {t("composerReloadBtn")}
              </button>
            )}
          </div>
          {validationIssues.length > 0 && (
            <ul className="m-0 pl-4 grid gap-0.5 text-[11px]">
              {validationIssues.map((iss, idx) => (
                <li key={`${iss.code}-${idx}`}>
                  {iss.platform ? `[${iss.platform.toUpperCase()}] ` : ""}
                  {translateError(iss.code, iss.code, iss.meta)}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}

      {!readOnly && (
        <div className="rounded-2xl px-4 py-3 flex flex-wrap items-center justify-between gap-3" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-soft)" }}>
          <div className="flex flex-wrap items-center gap-2">
            <Calendar size={15} style={{ color: "var(--color-ink-muted)" }} />
            <input
              type="datetime-local"
              value={scheduleInput}
              onChange={(e) => setScheduleInput(e.target.value)}
              className="rounded-xl px-3 py-1.5 text-xs font-mono-data outline-none"
              style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}
            />
            <button
              type="button"
              disabled={busyAction || saving || !scheduleInput}
              onClick={() => void handleScheduleAction()}
              className="h-8 px-3.5 rounded-full text-xs font-medium cursor-pointer"
              style={{ border: "1px solid var(--color-hairline)" }}
            >
              {t("composerScheduleBtn")}
            </button>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {existingStatus === "scheduled" && (
              <button
                type="button"
                disabled={busyAction}
                onClick={() => void handleUnscheduleAction()}
                className="h-8 px-3.5 rounded-full text-xs cursor-pointer"
                style={{ border: "1px solid var(--color-hairline)" }}
              >
                {t("composerUnscheduleBtn")}
              </button>
            )}
            {(existingStatus === "failed" || existingStatus === "partial_failed") && (
              <button
                type="button"
                disabled={busyAction || saving}
                onClick={() => void handleRetryAction()}
                className="h-8 px-3.5 rounded-full text-xs font-medium inline-flex items-center gap-1.5 cursor-pointer"
                style={{ background: "var(--color-tag-amber)", color: "var(--color-status-amber)" }}
              >
                <RotateCcw size={12} />
                <span>{t("composerRetryBtn")}</span>
              </button>
            )}
            <button
              type="button"
              disabled={busyAction || saving}
              onClick={() => void handlePublishNowAction()}
              className="h-8 px-4 rounded-full text-xs font-medium inline-flex items-center gap-1.5 cursor-pointer"
              style={{ background: "var(--color-primary)", color: "var(--color-on-primary)" }}
            >
              <Send size={12} />
              <span>{t("composerPublishNowBtn")}</span>
            </button>
          </div>
        </div>
      )}

      <div className="flex xl:hidden items-center gap-1 p-1 rounded-full w-fit" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-soft)" }}>
        {(["editor", "preview"] as const).map((pane) => (
          <button
            key={pane}
            type="button"
            onClick={() => setMobilePane(pane)}
            className="h-8 px-4 rounded-full text-xs font-medium cursor-pointer"
            style={
              mobilePane === pane
                ? { background: "var(--color-primary)", color: "var(--color-on-primary)" }
                : { color: "var(--color-ink-muted)" }
            }
          >
            {pane === "editor" ? t("composerEditorTab") : t("composerPreviewTab")}
          </button>
        ))}
      </div>

      <div className="grid grid-cols-1 xl:grid-cols-[1.25fr_0.9fr] gap-5 items-start">
        <div className={`rounded-2xl p-5 grid gap-5 ${mobilePane === "preview" ? "hidden xl:grid" : "grid"}`} style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
          <div className="flex flex-wrap items-center gap-1.5 pb-3" style={{ borderBottom: "1px solid var(--color-hairline-soft)" }}>
            <button
              type="button"
              onClick={() => setActiveTab("base")}
              className="h-8 px-3.5 rounded-full text-xs font-medium cursor-pointer"
              style={
                activeTab === "base"
                  ? { background: "var(--color-primary)", color: "var(--color-on-primary)" }
                  : { background: "var(--color-surface-raised)", color: "var(--color-ink-soft)" }
              }
            >
              {t("composerBaseTab")}
            </button>

            {accounts.filter((a) => Boolean(targetMap[a.id])).map((acc) => {
              const customized = isTargetCustomized(acc, targetMap[acc.id]);
              return (
                <button
                  key={acc.id}
                  type="button"
                  onClick={() => setActiveTab(acc.id)}
                  className="h-8 px-3.5 rounded-full text-xs font-medium inline-flex items-center gap-1.5 cursor-pointer"
                  style={
                    activeTab === acc.id
                      ? { background: "var(--color-primary)", color: "var(--color-on-primary)" }
                      : { background: "var(--color-surface-raised)", color: "var(--color-ink-soft)" }
                  }
                >
                  <PlatformIcon platform={acc.platform} size={12} />
                  <span>{acc.username}</span>
                  {customized && <span className="w-1.5 h-1.5 rounded-full" style={{ background: "var(--aura-orange)" }} title={t("composerCustomized")} />}
                </button>
              );
            })}
          </div>

          {activeTab === "base" ? (
            <div className="grid gap-4">
              <div className="grid md:grid-cols-[1fr_140px] gap-3">
                <label className="grid gap-1.5 text-xs">
                  <span>{t("composerTitleLabel")}</span>
                  <input
                    disabled={readOnly}
                    value={title}
                    onChange={(e) => { setTitle(e.target.value); setDirty(true); }}
                    placeholder={t("composerTitlePlaceholder")}
                    className="rounded-xl px-3 py-2.5 text-sm outline-none"
                    style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}
                  />
                </label>
                {(!existingStatus || existingStatus === "idea" || existingStatus === "drafting" || existingStatus === "ready") && (
                  <label className="grid gap-1.5 text-xs">
                    <span>{t("boardStatusChange")}</span>
                    <select
                      disabled={readOnly}
                      value={draftStatus}
                      onChange={(e) => { setDraftStatus(e.target.value as "idea" | "drafting" | "ready"); setDirty(true); }}
                      className="rounded-xl px-3 py-2.5 text-sm outline-none"
                      style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}
                    >
                      <option value="idea">Idea</option>
                      <option value="drafting">Drafting</option>
                      <option value="ready">Ready</option>
                    </select>
                  </label>
                )}
              </div>

              <label className="grid gap-1.5 text-xs">
                <span>{t("composerCaptionLabel")}</span>
                <textarea
                  rows={5}
                  disabled={readOnly}
                  value={baseCaption}
                  onChange={(e) => { setBaseCaption(e.target.value); setDirty(true); }}
                  placeholder={t("composerCaptionPlaceholder")}
                  className="rounded-xl p-3 text-sm outline-none resize-y"
                  style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}
                />
              </label>

              <div className="grid gap-2">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="text-xs font-medium">{t("composerMediaLabel")}</span>
                  {!readOnly && (
                    <div className="flex items-center gap-2">
                      <input
                        ref={fileInputRef}
                        type="file"
                        accept="image/jpeg,image/png,image/webp,video/mp4,video/quicktime"
                        className="hidden"
                        onChange={(e) => {
                          const file = e.target.files?.[0];
                          e.target.value = "";
                          void handleUploadNew(file);
                        }}
                      />
                      <button type="button" onClick={() => setPickerOpenFor("base")} className="h-8 px-3.5 rounded-full text-xs inline-flex items-center gap-1.5 cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
                        <FolderOpen size={13} />
                        <span>{t("composerPickMedia")}</span>
                      </button>
                      <button type="button" disabled={uploadPct !== null} onClick={() => fileInputRef.current?.click()} className="h-8 px-3.5 rounded-full text-xs inline-flex items-center gap-1.5 cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
                        <UploadCloud size={13} />
                        <span>{uploadPct !== null ? `${uploadPct}%` : t("composerUploadMedia")}</span>
                      </button>
                    </div>
                  )}
                </div>

                {baseMediaIDs.length > 0 && (
                  <div className="flex flex-wrap gap-2.5">
                    {baseMediaIDs.map((mid) => {
                      const asset = assetIndex[mid];
                      if (!asset) return null;
                      return (
                        <div key={mid} className="relative w-20 h-20 rounded-xl overflow-hidden" style={{ border: "1px solid var(--color-hairline)" }}>
                          {asset.media_kind === "video" ? (
                            <video src={asset.preview_url} muted preload="metadata" className="w-full h-full object-cover" />
                          ) : (
                            <img src={asset.preview_url} alt={asset.original_filename} className="w-full h-full object-cover" />
                          )}
                          {!readOnly && (
                            <button
                              type="button"
                              onClick={() => { setBaseMediaIDs((p) => p.filter((x) => x !== mid)); setDirty(true); }}
                              className="absolute top-1 right-1 w-5 h-5 rounded-full grid place-items-center cursor-pointer"
                              style={{ background: "rgba(0,0,0,0.75)", color: "#fff" }}
                            >
                              <X size={11} />
                            </button>
                          )}
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>

              <div className="grid gap-2">
                <span className="text-xs font-medium">{t("composerTargetsLabel")}</span>
                {accounts.length === 0 ? (
                  <div className="text-xs" style={{ color: "var(--color-ink-muted)" }}>{t("composerNoAccounts")}</div>
                ) : (
                  <div className="flex flex-wrap gap-2">
                    {accounts.map((acc) => {
                      const active = Boolean(targetMap[acc.id]);
                      return (
                        <button
                          key={acc.id}
                          type="button"
                          disabled={readOnly}
                          onClick={() => toggleAccount(acc)}
                          className="h-9 px-4 rounded-full text-xs font-medium inline-flex items-center gap-2 cursor-pointer"
                          style={
                            active
                              ? { background: "var(--color-primary)", color: "var(--color-on-primary)" }
                              : { background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)", color: "var(--color-ink-soft)" }
                          }
                        >
                          <PlatformIcon platform={acc.platform} size={13} />
                          <span>{acc.username}</span>
                          {!active && <Plus size={12} />}
                        </button>
                      );
                    })}
                  </div>
                )}
              </div>
            </div>
          ) : currentTabAccount && currentTabState ? (
            <div className="grid gap-4">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2 text-xs font-medium">
                  <PlatformIcon platform={currentTabAccount.platform} size={14} />
                  <span>{currentTabAccount.display_name} ({currentTabAccount.username})</span>
                </div>
                {!readOnly && (
                  <button
                    type="button"
                    onClick={() => resetTarget(currentTabAccount)}
                    className="h-8 px-3.5 rounded-full text-xs inline-flex items-center gap-1.5 cursor-pointer"
                    style={{ border: "1px solid var(--color-hairline)" }}
                  >
                    <RotateCcw size={12} />
                    <span>{t("composerResetBase")}</span>
                  </button>
                )}
              </div>

              <label className="grid gap-1.5 text-xs">
                <span>{t("composerOverrideCaption")}</span>
                <textarea
                  rows={4}
                  disabled={readOnly}
                  value={currentTabState.captionOverride ?? ""}
                  onChange={(e) => {
                    const val = e.target.value;
                    setDirty(true);
                    setTargetMap((prev) => ({
                      ...prev,
                      [currentTabAccount.id]: { ...prev[currentTabAccount.id], captionOverride: val === "" ? null : val }
                    }));
                  }}
                  placeholder={baseCaption || t("composerCaptionPlaceholder")}
                  className="rounded-xl p-3 text-sm outline-none resize-y"
                  style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}
                />
              </label>

              <div className="flex flex-wrap items-center justify-between gap-2">
                <label className="inline-flex items-center gap-2 text-xs cursor-pointer">
                  <input
                    type="checkbox"
                    disabled={readOnly}
                    checked={currentTabState.mediaIDsOverride === null}
                    onChange={(e) => {
                      setDirty(true);
                      setTargetMap((prev) => ({
                        ...prev,
                        [currentTabAccount.id]: {
                          ...prev[currentTabAccount.id],
                          mediaIDsOverride: e.target.checked ? null : [...baseMediaIDs]
                        }
                      }));
                    }}
                  />
                  <span>{t("composerUseBaseMedia")}</span>
                </label>

                {!readOnly && currentTabState.mediaIDsOverride !== null && (
                  <button type="button" onClick={() => setPickerOpenFor(currentTabAccount.id)} className="h-8 px-3.5 rounded-full text-xs inline-flex items-center gap-1.5 cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
                    <FolderOpen size={13} />
                    <span>{t("composerOverrideMedia")}</span>
                  </button>
                )}
              </div>

              {currentTabAccount.platform === "x" && (
                <div className="rounded-xl px-3.5 py-2.5 text-xs" style={{ background: "var(--color-surface-alt)", color: "var(--color-ink-muted)" }}>
                  {t("composerXAutoCover")}
                </div>
              )}

              {currentTabAccount.platform === "instagram" && (
                <div className="grid gap-3 rounded-2xl p-4" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline-soft)" }}>
                  <div className="text-xs font-mono-data" style={{ color: "var(--color-ink-soft)" }}>
                    {t("composerIGFormatLabel")}:{" "}
                    {currentTabMedia.length === 1 && currentTabMedia[0]?.media_kind === "video"
                      ? "Reels"
                      : currentTabMedia.length >= 2
                        ? `Carousel (${currentTabMedia.length})`
                        : currentTabMedia.length === 1
                          ? "Single Image"
                          : "—"}
                  </div>

                  {currentTabMedia.length === 1 && currentTabMedia[0]?.media_kind === "video" && (
                    <>
                      <label className="inline-flex items-center gap-2 text-xs cursor-pointer">
                        <input
                          type="checkbox"
                          disabled={readOnly}
                          checked={currentTabState.options.share_to_feed !== false}
                          onChange={(e) => {
                            setDirty(true);
                            setTargetMap((prev) => ({
                              ...prev,
                              [currentTabAccount.id]: {
                                ...prev[currentTabAccount.id],
                                options: { ...prev[currentTabAccount.id].options, share_to_feed: e.target.checked }
                              }
                            }));
                          }}
                        />
                        <span>{t("composerIGShareFeed")}</span>
                      </label>

                      <VideoCoverScrubber
                        videoAsset={currentTabMedia[0]}
                        disabled={readOnly}
                        timestampMs={Number(currentTabState.options.thumb_offset_ms || 0)}
                        onChangeTimestamp={(ms) => {
                          setDirty(true);
                          setTargetMap((prev) => ({
                            ...prev,
                            [currentTabAccount.id]: {
                              ...prev[currentTabAccount.id],
                              options: { ...prev[currentTabAccount.id].options, thumb_offset_ms: ms }
                            }
                          }));
                        }}
                        allowCustomCover
                        coverMode={currentTabState.options.cover_mode === "custom" ? "custom" : "frame"}
                        onChangeCoverMode={(mode) => {
                          setDirty(true);
                          setTargetMap((prev) => ({
                            ...prev,
                            [currentTabAccount.id]: {
                              ...prev[currentTabAccount.id],
                              options: { ...prev[currentTabAccount.id].options, cover_mode: mode }
                            }
                          }));
                        }}
                        customCoverAsset={
                          typeof currentTabState.options.cover_media_id === "string"
                            ? assetIndex[currentTabState.options.cover_media_id]
                            : null
                        }
                        onUploadedCustomCover={(cov) => {
                          setUploadedAssets((p) => ({ ...p, [cov.id]: cov }));
                          setDirty(true);
                          setTargetMap((prev) => ({
                            ...prev,
                            [currentTabAccount.id]: {
                              ...prev[currentTabAccount.id],
                              options: { ...prev[currentTabAccount.id].options, cover_mode: "custom", cover_media_id: cov.id }
                            }
                          }));
                        }}
                      />
                    </>
                  )}
                </div>
              )}

              {currentTabAccount.platform === "tiktok" && (
                <div className="grid gap-3 rounded-2xl p-4" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline-soft)" }}>
                  <div className="grid md:grid-cols-2 gap-3">
                    <label className="grid gap-1 text-xs">
                      <span>{t("composerTTPublishMode")}</span>
                      <select
                        disabled={readOnly}
                        value={String(currentTabState.options.publish_mode || "inbox_draft")}
                        onChange={(e) => {
                          setDirty(true);
                          setTargetMap((prev) => ({
                            ...prev,
                            [currentTabAccount.id]: {
                              ...prev[currentTabAccount.id],
                              options: { ...prev[currentTabAccount.id].options, publish_mode: e.target.value }
                            }
                          }));
                        }}
                        className="rounded-xl px-3 py-2 text-xs outline-none"
                        style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}
                      >
                        <option value="inbox_draft">{t("composerTTInbox")}</option>
                        <option value="direct_post">{t("composerTTDirect")}</option>
                      </select>
                    </label>

                    {currentTabState.options.publish_mode === "direct_post" && (
                      <label className="grid gap-1 text-xs">
                        <span>{t("composerTTPrivacy")}</span>
                        <select
                          disabled={readOnly}
                          value={String(currentTabState.options.privacy_level || "SELF_ONLY")}
                          onChange={(e) => {
                            setDirty(true);
                            setTargetMap((prev) => ({
                              ...prev,
                              [currentTabAccount.id]: {
                                ...prev[currentTabAccount.id],
                                options: { ...prev[currentTabAccount.id].options, privacy_level: e.target.value }
                              }
                            }));
                          }}
                          className="rounded-xl px-3 py-2 text-xs outline-none"
                          style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}
                        >
                          <option value="SELF_ONLY">SELF_ONLY</option>
                          <option value="MUTUAL_FOLLOW_FRIENDS">MUTUAL_FOLLOW_FRIENDS</option>
                          <option value="PUBLIC_TO_EVERYONE">PUBLIC_TO_EVERYONE</option>
                        </select>
                      </label>
                    )}
                  </div>

                  <div className="flex flex-wrap gap-4 text-xs">
                    {[
                      { k: "allow_comment", label: t("composerTTAllowComment") },
                      { k: "allow_duet", label: t("composerTTAllowDuet") },
                      { k: "allow_stitch", label: t("composerTTAllowStitch") }
                    ].map((perm) => (
                      <label key={perm.k} className="inline-flex items-center gap-1.5 cursor-pointer">
                        <input
                          type="checkbox"
                          disabled={readOnly}
                          checked={currentTabState.options[perm.k] !== false}
                          onChange={(e) => {
                            setDirty(true);
                            setTargetMap((prev) => ({
                              ...prev,
                              [currentTabAccount.id]: {
                                ...prev[currentTabAccount.id],
                                options: { ...prev[currentTabAccount.id].options, [perm.k]: e.target.checked }
                              }
                            }));
                          }}
                        />
                        <span>{perm.label}</span>
                      </label>
                    ))}
                  </div>

                  {currentTabMedia[0]?.media_kind === "video" && (
                    <VideoCoverScrubber
                      videoAsset={currentTabMedia[0]}
                      disabled={readOnly}
                      timestampMs={Number(currentTabState.options.video_cover_timestamp_ms || 0)}
                      onChangeTimestamp={(ms) => {
                        setDirty(true);
                        setTargetMap((prev) => ({
                          ...prev,
                          [currentTabAccount.id]: {
                            ...prev[currentTabAccount.id],
                            options: { ...prev[currentTabAccount.id].options, video_cover_timestamp_ms: ms }
                          }
                        }));
                      }}
                    />
                  )}
                </div>
              )}
            </div>
          ) : null}
        </div>

        <div className={mobilePane === "editor" ? "hidden xl:block" : "block"}>
          <LivePreview
            account={previewAccount}
            caption={previewCaption}
            media={previewMedia}
            options={previewOptions}
            customCoverAsset={previewCustomCover}
          />
        </div>
      </div>

      {postQuery.data && (postQuery.data.targets.some((tgt) => tgt.status !== "pending") || (postQuery.data.publish_logs?.length ?? 0) > 0) && (
        <div className="rounded-2xl p-5 grid gap-3" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
          <h2 className="text-sm font-medium m-0">{t("composerTargetsLogsTitle")}</h2>
          <div className="grid md:grid-cols-2 gap-2.5">
            {postQuery.data.targets.map((tgt) => (
              <div key={tgt.id} className="rounded-xl px-3.5 py-2.5 text-xs grid gap-1" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline-soft)" }}>
                <div className="flex items-center justify-between gap-2">
                  <span className="inline-flex items-center gap-1.5 font-medium">
                    <PlatformIcon platform={tgt.platform} size={13} />
                    <span>{tgt.account_username}</span>
                  </span>
                  <span className="px-2 py-0.5 rounded-full text-[10px] font-mono-data uppercase" style={{ background: "var(--color-surface-raised)" }}>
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
            ))}
          </div>
          {(postQuery.data.publish_logs?.length ?? 0) > 0 && (
            <div className="grid gap-1.5">
              {postQuery.data.publish_logs?.map((lg) => (
                <div key={lg.id} className="rounded-xl px-3 py-2 text-[11px] font-mono-data flex flex-wrap items-center justify-between gap-2" style={{ border: "1px solid var(--color-hairline-soft)" }}>
                  <span>#{lg.attempt_number} · {lg.outcome} {lg.error_code ? `(${lg.error_code})` : ""} — {lg.detail}</span>
                  <span style={{ color: "var(--color-ink-muted)" }}>{new Date(lg.created_at).toLocaleString()}</span>
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {pickerOpenFor && (
        <div className="fixed inset-0 z-50 grid place-items-center p-4" style={{ background: "rgba(0,0,0,0.65)", backdropFilter: "blur(8px)" }}>
          <div className="w-full max-w-2xl rounded-2xl p-6 grid gap-4" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
            <div className="flex items-center justify-between">
              <h2 className="text-base font-medium m-0">{t("composerPickMedia")}</h2>
              <button onClick={() => setPickerOpenFor(null)} className="h-8 px-4 rounded-full text-xs cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
                {t("close")}
              </button>
            </div>
            <div className="grid grid-cols-3 sm:grid-cols-4 gap-3 max-h-80 overflow-y-auto">
              {libraryItems.map((asset) => {
                const selectedList =
                  pickerOpenFor === "base" ? baseMediaIDs : (targetMap[pickerOpenFor]?.mediaIDsOverride ?? baseMediaIDs);
                const selected = selectedList.includes(asset.id);
                return (
                  <button
                    key={asset.id}
                    type="button"
                    onClick={() => toggleMediaSelection(asset.id)}
                    className="relative aspect-square rounded-xl overflow-hidden cursor-pointer"
                    style={{ border: `2px solid ${selected ? "var(--color-primary)" : "var(--color-hairline-soft)"}` }}
                  >
                    {asset.media_kind === "video" ? (
                      <video src={asset.preview_url} muted preload="metadata" className="w-full h-full object-cover" />
                    ) : (
                      <img src={asset.preview_url} alt={asset.original_filename} className="w-full h-full object-cover" />
                    )}
                  </button>
                );
              })}
            </div>
          </div>
        </div>
      )}

      {discardModal && (
        <div className="fixed inset-0 z-50 grid place-items-center p-4" style={{ background: "rgba(0,0,0,0.65)", backdropFilter: "blur(8px)" }}>
          <div className="w-full max-w-md rounded-2xl p-6 grid gap-4" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
            <h2 className="text-base font-medium m-0">{t("composerDiscard")}</h2>
            <p className="text-xs m-0" style={{ color: "var(--color-ink-muted)" }}>{t("composerDiscardConfirm")}</p>
            <div className="flex justify-end gap-2">
              <button onClick={() => setDiscardModal(false)} className="h-9 px-4 rounded-full text-xs cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
                {t("cancel")}
              </button>
              <button onClick={() => navigate("/board")} className="h-9 px-5 rounded-full text-xs font-medium cursor-pointer" style={{ background: "var(--color-primary)", color: "var(--color-on-primary)" }}>
                {t("confirm")}
              </button>
            </div>
          </div>
        </div>
      )}

      {deleteModal && (
        <div className="fixed inset-0 z-50 grid place-items-center p-4" style={{ background: "rgba(0,0,0,0.65)", backdropFilter: "blur(8px)" }}>
          <div className="w-full max-w-md rounded-2xl p-6 grid gap-4" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
            <h2 className="text-base font-medium m-0">{t("deleteConfirmTitle")}</h2>
            <p className="text-xs m-0" style={{ color: isPostedReadOnly ? "var(--color-status-amber)" : "var(--color-ink-muted)" }}>
              {isPostedReadOnly ? t("deleteLocalArchiveWarn") : t("deleteConfirmDesc")}
            </p>
            <div className="flex justify-end gap-2">
              <button onClick={() => setDeleteModal(false)} className="h-9 px-4 rounded-full text-xs cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
                {t("cancel")}
              </button>
              <button onClick={() => void handleDelete()} className="h-9 px-5 rounded-full text-xs font-medium cursor-pointer" style={{ background: "var(--color-tag-pink)", color: "var(--color-status-pink)" }}>
                {t("delete")}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

export class ApiError extends Error {
  code: string;
  status: number;
  meta?: Record<string, unknown>;
  issues?: unknown[];
  constructor(status: number, code: string, message: string, meta?: Record<string, unknown>, issues?: unknown[]) {
    super(message);
    this.status = status;
    this.code = code;
    this.meta = meta;
    this.issues = issues;
  }
}

export async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: "include",
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers || {})
    },
    ...init
  });
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new ApiError(
      res.status,
      data?.error?.code || "INTERNAL_ERROR",
      data?.error?.message || res.statusText,
      data?.error?.meta,
      data?.error?.issues
    );
  }
  return data as T;
}

export interface VideoProbeMeta {
  width?: number;
  height?: number;
  durationMs?: number;
}

export function probeVideoMetadata(file: File): Promise<VideoProbeMeta> {
  return new Promise((resolve) => {
    if (!file.type.startsWith("video/")) {
      resolve({});
      return;
    }
    const url = URL.createObjectURL(file);
    const vid = document.createElement("video");
    vid.preload = "metadata";
    const done = (res: VideoProbeMeta) => {
      URL.revokeObjectURL(url);
      vid.removeAttribute("src");
      resolve(res);
    };
    const timer = window.setTimeout(() => done({}), 4000);
    vid.onloadedmetadata = () => {
      window.clearTimeout(timer);
      const durationMs = Number.isFinite(vid.duration) && vid.duration > 0 ? Math.round(vid.duration * 1000) : undefined;
      done({
        width: vid.videoWidth > 0 ? vid.videoWidth : undefined,
        height: vid.videoHeight > 0 ? vid.videoHeight : undefined,
        durationMs
      });
    };
    vid.onerror = () => {
      window.clearTimeout(timer);
      done({});
    };
    vid.src = url;
  });
}

export interface UploadOptions extends VideoProbeMeta {
  purpose?: "library" | "cover";
}

export function uploadMediaWithProgress<T = unknown>(
  file: File,
  opts: UploadOptions,
  onProgress: (percent: number) => void
): { promise: Promise<T>; abort: () => void } {
  const xhr = new XMLHttpRequest();
  const promise = new Promise<T>((resolve, reject) => {
    if (!(file instanceof Blob)) {
      reject(new ApiError(400, "UNSUPPORTED_MEDIA", "No file selected"));
      return;
    }
    const fd = new FormData();
    fd.append("purpose", opts.purpose || "library");
    if (opts.width) fd.append("width", String(opts.width));
    if (opts.height) fd.append("height", String(opts.height));
    if (opts.durationMs !== undefined) fd.append("duration_ms", String(opts.durationMs));
    fd.append("file", file);

    xhr.open("POST", "/api/v1/media/upload", true);
    xhr.withCredentials = true;
    xhr.upload.onprogress = (ev) => {
      if (ev.lengthComputable && ev.total > 0) {
        onProgress(Math.min(100, Math.round((ev.loaded / ev.total) * 100)));
      }
    };
    xhr.onload = () => {
      let body: Record<string, unknown> = {};
      try {
        body = JSON.parse(xhr.responseText || "{}");
      } catch {
        body = {};
      }
      if (xhr.status >= 200 && xhr.status < 300) {
        onProgress(100);
        resolve(body as T);
        return;
      }
      const errObj = (body.error || {}) as { code?: string; message?: string; meta?: Record<string, unknown>; issues?: unknown[] };
      reject(new ApiError(xhr.status, errObj.code || "INTERNAL_ERROR", errObj.message || xhr.statusText, errObj.meta, errObj.issues));
    };
    xhr.onerror = () => reject(new ApiError(0, "INTERNAL_ERROR", "Network error during upload"));
    xhr.onabort = () => reject(new ApiError(0, "UPLOAD_ABORTED", "Upload aborted"));
    xhr.send(fd);
  });

  return { promise, abort: () => xhr.abort() };
}

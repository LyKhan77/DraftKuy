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

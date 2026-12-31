import { getLocale, t } from "../i18n";
import { queryClient } from "./query-client";

let onUnauthorized = () => {};

export function setUnauthorizedHandler(fn: () => void) {
  onUnauthorized = fn;
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

// 数据时效：接口报数据生成时刻（响应体 generated_at 或 X-Generated-At 头），
// 页头显示「数据截至 HH:mm」，让看的人知道数据是不是最新。
type GeneratedAtWatcher = (at: string | null) => void;
const watchers = new Set<GeneratedAtWatcher>();
let lastGeneratedAt: string | null = null;

export function watchGeneratedAt(fn: GeneratedAtWatcher) {
  watchers.add(fn);
  fn(lastGeneratedAt);
  return () => {
    watchers.delete(fn);
  };
}

function noteGeneratedAt(at: string | null | undefined) {
  if (!at) return;
  lastGeneratedAt = at;
  for (const fn of watchers) fn(at);
}

export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const method = (init?.method ?? "GET").toUpperCase();
  const headers = new Headers(init?.headers);
  if (!headers.has("Accept-Language")) headers.set("Accept-Language", getLocale());
  const res = await fetch(path, { credentials: "same-origin", ...init, headers });
  if (res.status === 401) {
    onUnauthorized();
    throw new ApiError(401, t("需要登录"));
  }
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new ApiError(res.status, (body as { error?: string }).error || res.statusText);
  }
  // 写操作成功后让查询缓存失效，触发活跃查询后台刷新并避免旧数据残留。
  if (method !== "GET") void queryClient.invalidateQueries();
  const body = (await res.json()) as T;
  const header = res.headers.get("X-Generated-At");
  const inBody = body && typeof body === "object" ? (body as { generated_at?: string }).generated_at : undefined;
  noteGeneratedAt(inBody || header);
  return body;
}

export function sendJSON<T>(path: string, method: string, body?: unknown) {
  return api<T>(path, {
    method,
    headers: body === undefined ? undefined : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
}

export type Query = { days?: number; refresh?: boolean; q?: string; project_id?: string; squad_id?: string; workspace_id?: string; signal?: AbortSignal };

// withQuery 拼窗口与刷新参数；refresh 让服务端绕过 60 秒缓存重算。
export function withQuery(path: string, q: Query = {}) {
  const params = new URLSearchParams();
  if (q.days != null) params.set("days", String(q.days));
  if (q.refresh) params.set("refresh", "1");
  if (q.q) params.set("q", q.q);
  if (q.project_id) params.set("project_id", q.project_id);
  if (q.squad_id) params.set("squad_id", q.squad_id);
  if (q.workspace_id) params.set("workspace_id", q.workspace_id);
  const qs = params.toString();
  if (!qs) return path;
  return `${path}${path.includes("?") ? "&" : "?"}${qs}`;
}

export function getJSON<T>(path: string, q: Query = {}) {
  return api<T>(withQuery(path, q), q.signal ? { signal: q.signal } : undefined);
}

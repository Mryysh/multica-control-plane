import { t } from "../i18n";
import { fmtTime } from "./format";
import type { RuntimeRateLimitWindow, RuntimeRateLimits } from "./types";

// 运行时订阅额度（对齐上游 packages/core/runtimes/rate-limits.ts）：
// 主服务只保存 CLI 上次上报的快照，这里按「当前时刻」推导进度、超速与重置时间。

/** 会上报订阅额度的 provider（CLI 账号有套餐窗口；API Key 账号不产生）。 */
const RATE_LIMIT_PROVIDERS = new Set(["claude", "codex"]);

export function runtimeReportsRateLimits(provider: string): boolean {
  return RATE_LIMIT_PROVIDERS.has((provider || "").toLowerCase());
}

export const RATE_LIMIT_WARNING_PERCENT = 70;
export const RATE_LIMIT_CRITICAL_PERCENT = 90;
/** 用量比时间进度领先多少个百分点算超速。 */
export const RATE_LIMIT_PACE_TOLERANCE = 5;
/** 窗口刚开始不久时的进度判断是噪音。 */
const MIN_ELAPSED_FOR_PACE = 0.03;

export type RateLimitTone = "normal" | "warning" | "critical";

export interface RateLimitWindowView {
  window: RuntimeRateLimitWindow;
  /** 已用百分比 0-100；CLI 未上报时为 undefined。 */
  used?: number;
  /** 窗口在记录之后已经重置：旧用量属于上一周期。 */
  hasReset: boolean;
  limited: boolean;
  tone: RateLimitTone;
  /** 记录时刻窗口已过去的时间占比 0-100。 */
  elapsedPercent?: number;
  /** 用量领先时间进度多少个百分点（只在不落后时给）。 */
  aheadOfPace?: number;
  /** 按记录时刻的消耗速度预计多久用完（分钟，只在超速时给）。 */
  runsOutInMinutes?: number;
  /** 距重置还有多少分钟。 */
  resetsInMinutes?: number;
}

function parseTime(value: string | undefined): number | undefined {
  if (!value) return undefined;
  const ms = Date.parse(value);
  return Number.isFinite(ms) ? ms : undefined;
}

export function describeRateLimitWindow(
  window: RuntimeRateLimitWindow,
  observedAt: string,
  now: number,
): RateLimitWindowView {
  const resetMs = parseTime(window.resets_at);
  const observedMs = parseTime(observedAt) ?? now;
  const hasReset = resetMs !== undefined && resetMs <= now;
  const used = hasReset ? undefined : window.used_percent;
  const limited = !hasReset && (window.status === "rejected" || (used !== undefined && used >= 100));

  let tone: RateLimitTone = "normal";
  if (limited || (used !== undefined && used >= RATE_LIMIT_CRITICAL_PERCENT)) {
    tone = "critical";
  } else if (
    !hasReset &&
    (window.status === "warning" || (used !== undefined && used >= RATE_LIMIT_WARNING_PERCENT))
  ) {
    tone = "warning";
  }

  const view: RateLimitWindowView = { window, used, hasReset, limited, tone };
  if (resetMs !== undefined && !hasReset) {
    view.resetsInMinutes = Math.max(0, Math.round((resetMs - now) / 60_000));
  }

  const windowMs = window.window_minutes * 60_000;
  if (hasReset || resetMs === undefined || windowMs <= 0) return view;
  const startMs = resetMs - windowMs;
  const elapsed = Math.min(1, Math.max(0, (observedMs - startMs) / windowMs));
  view.elapsedPercent = elapsed * 100;
  if (used === undefined || limited || elapsed < MIN_ELAPSED_FOR_PACE) return view;

  const ahead = used - view.elapsedPercent;
  if (ahead < RATE_LIMIT_PACE_TOLERANCE) return view;
  view.aheadOfPace = Math.round(ahead);
  const usedPerMs = used / (observedMs - startMs);
  const runsOutAt = observedMs + (100 - used) / usedPerMs;
  view.runsOutInMinutes = Math.max(0, Math.round((runsOutAt - now) / 60_000));
  return view;
}

/** 最接近上限的窗口：已触顶优先，其次已用百分比最高，未上报用量的排最后。 */
export function tightestRateLimitWindow(
  views: readonly RateLimitWindowView[],
): RateLimitWindowView | undefined {
  let best: RateLimitWindowView | undefined;
  const rank = (v: RateLimitWindowView) => (v.limited ? 1000 : (v.used ?? -1));
  for (const view of views) {
    if (!best || rank(view) > rank(best)) best = view;
  }
  return best;
}

export function rateLimitNow(): number {
  return Date.now();
}

export function describeRateLimits(rateLimits: RuntimeRateLimits | null | undefined, now: number): RateLimitWindowView[] {
  if (!rateLimits) return [];
  return (rateLimits.windows || []).map((w) => describeRateLimitWindow(w, rateLimits.observed_at, now));
}

export function rateLimitWindowLabel(window: RuntimeRateLimitWindow): string {
  switch (window.kind) {
    case "session":
      return window.window_minutes > 0 && window.window_minutes % 60 === 0
        ? t("会话 · {hours} 小时", { hours: window.window_minutes / 60 })
        : t("会话");
    case "weekly":
      return t("本周");
    case "weekly_opus":
      return t("本周 · Opus");
    case "weekly_sonnet":
      return t("本周 · Sonnet");
    default:
      return t("其他额度");
  }
}

export function rateLimitShortLabel(window: RuntimeRateLimitWindow): string {
  switch (window.kind) {
    case "session":
      return t("会话");
    case "weekly":
      return t("本周");
    case "weekly_opus":
      return "Opus";
    case "weekly_sonnet":
      return "Sonnet";
    default:
      return t("其他");
  }
}

export function formatRateLimitDuration(minutes: number): string {
  const m = Math.max(1, Math.round(minutes));
  if (m < 60) return t("{n} 分钟", { n: m });
  if (m < 24 * 60) {
    const hours = Math.floor(m / 60);
    const rest = m % 60;
    return rest > 0
      ? t("{hours} 小时 {rest} 分", { hours, rest })
      : t("{hours} 小时", { hours });
  }
  const days = Math.floor(m / (24 * 60));
  const hours = Math.floor((m % (24 * 60)) / 60);
  return hours > 0
    ? t("{days} 天 {hours} 小时", { days, hours })
    : t("{days} 天", { days });
}

export function rateLimitUsageText(view: RateLimitWindowView): string | null {
  if (view.limited) return t("已触顶");
  if (view.used === undefined) return null;
  return t("已用 {percent}%", { percent: Math.round(view.used) });
}

export function rateLimitResetText(view: RateLimitWindowView): string | null {
  if (view.hasReset) return t("上次记录后已重置");
  if (view.resetsInMinutes === undefined || !view.window.resets_at) return null;
  if (view.resetsInMinutes < 24 * 60) {
    return t("{duration}后重置", { duration: formatRateLimitDuration(view.resetsInMinutes) });
  }
  return t("{time} 重置", { time: fmtTime(view.window.resets_at) });
}

export function rateLimitVerdict(view: RateLimitWindowView): string | null {
  if (view.hasReset) return null;
  if (view.limited) return t("重置后恢复");
  if (view.aheadOfPace !== undefined && view.runsOutInMinutes !== undefined) {
    return t("超出节奏 {ahead}% · 约 {duration}后用完", {
      ahead: view.aheadOfPace,
      duration: formatRateLimitDuration(view.runsOutInMinutes),
    });
  }
  if (view.used !== undefined && view.elapsedPercent !== undefined) return t("按当前节奏可撑到重置");
  return null;
}

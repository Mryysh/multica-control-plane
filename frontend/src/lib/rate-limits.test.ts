import { describe, expect, it } from "vitest";
import {
  describeRateLimitWindow,
  formatRateLimitDuration,
  rateLimitShortLabel,
  rateLimitUsageText,
  rateLimitVerdict,
  rateLimitWindowLabel,
  tightestRateLimitWindow,
  runtimeReportsRateLimits,
} from "./rate-limits";
import type { RuntimeRateLimitWindow } from "./types";

const NOW = Date.parse("2026-12-17T10:00:00Z");

function windowOf(patch: Partial<RuntimeRateLimitWindow> = {}): RuntimeRateLimitWindow {
  return { kind: "session", used_percent: 46, window_minutes: 300, resets_at: "2026-12-17T12:00:00Z", status: "allowed", ...patch };
}

describe("运行时订阅额度", () => {
  it("只有 claude 与 codex 上报额度", () => {
    expect(runtimeReportsRateLimits("claude")).toBe(true);
    expect(runtimeReportsRateLimits("codex")).toBe(true);
    expect(runtimeReportsRateLimits("cursor")).toBe(false);
    expect(runtimeReportsRateLimits("")).toBe(false);
  });

  it("按用量分档：正常、关注、严重，用满或 rejected 视为受限", () => {
    const observed = new Date(NOW).toISOString();
    expect(describeRateLimitWindow(windowOf(), observed, NOW)).toMatchObject({ used: 46, tone: "normal", limited: false });
    expect(describeRateLimitWindow(windowOf({ used_percent: 72 }), observed, NOW)).toMatchObject({ tone: "warning" });
    expect(describeRateLimitWindow(windowOf({ used_percent: 92 }), observed, NOW)).toMatchObject({ tone: "critical" });
    expect(describeRateLimitWindow(windowOf({ used_percent: 100 }), observed, NOW)).toMatchObject({ tone: "critical", limited: true });
    expect(describeRateLimitWindow(windowOf({ used_percent: 20, status: "warning" }), observed, NOW)).toMatchObject({ tone: "warning" });
    expect(describeRateLimitWindow(windowOf({ used_percent: 20, status: "rejected" }), observed, NOW)).toMatchObject({ tone: "critical", limited: true });
  });

  it("窗口已过重置时间：旧用量不再展示，状态回到正常", () => {
    const view = describeRateLimitWindow(
      windowOf({ resets_at: "2026-12-17T09:00:00Z", used_percent: 95 }),
      new Date(NOW - 2 * 3600_000).toISOString(),
      NOW,
    );
    expect(view.hasReset).toBe(true);
    expect(view.used).toBeUndefined();
    expect(view.limited).toBe(false);
    expect(view.tone).toBe("normal");
    expect(rateLimitUsageText(view)).toBeNull();
    expect(rateLimitVerdict(view)).toBeNull();
  });

  it("用量超出时间进度 5 个百分点以上时给出超速与预计用完时间", () => {
    // 300 分钟窗口，现在距重置 120 分钟、记录于 60 分钟前：已过 40%，已用 60% → 超速 20 点，约 20 分钟后用完。
    const reset = new Date(NOW + 120 * 60_000).toISOString();
    const observed = new Date(NOW - 60 * 60_000).toISOString();
    const view = describeRateLimitWindow(windowOf({ used_percent: 60, resets_at: reset }), observed, NOW);
    expect(view.elapsedPercent).toBeCloseTo(40);
    expect(view.aheadOfPace).toBe(20);
    expect(view.runsOutInMinutes).toBe(20);
    expect(rateLimitVerdict(view)).toContain("超出节奏 20%");
    expect(view.resetsInMinutes).toBe(120);
  });

  it("按节奏使用不出超速提示", () => {
    const reset = new Date(NOW + 120 * 60_000).toISOString();
    const observed = new Date(NOW - 60 * 60_000).toISOString();
    const view = describeRateLimitWindow(windowOf({ used_percent: 42, resets_at: reset }), observed, NOW);
    expect(view.aheadOfPace).toBeUndefined();
    expect(rateLimitVerdict(view)).toBe("按当前节奏可撑到重置");
  });

  it("最紧窗口优先受限，其次用量最高，缺少用量的排最后", () => {
    const observed = new Date(NOW).toISOString();
    const views = [
      describeRateLimitWindow(windowOf({ used_percent: 20 }), observed, NOW),
      describeRateLimitWindow(windowOf({ used_percent: 80 }), observed, NOW),
      describeRateLimitWindow(windowOf({ kind: "weekly", window_minutes: 10080, resets_at: "2026-12-20T10:00:00Z", used_percent: undefined }), observed, NOW),
    ];
    expect(tightestRateLimitWindow(views)?.window.used_percent).toBe(80);
    const limited = describeRateLimitWindow(windowOf({ used_percent: 30, status: "rejected" }), observed, NOW);
    expect(tightestRateLimitWindow([...views, limited])?.limited).toBe(true);
  });

  it("窗口与时长文案", () => {
    expect(rateLimitWindowLabel(windowOf())).toBe("会话 · 5 小时");
    expect(rateLimitWindowLabel(windowOf({ kind: "weekly", window_minutes: 10080 }))).toBe("本周");
    expect(rateLimitWindowLabel(windowOf({ kind: "weekly_opus", window_minutes: 10080 }))).toBe("本周 · Opus");
    expect(rateLimitShortLabel(windowOf())).toBe("会话");
    expect(rateLimitShortLabel(windowOf({ kind: "weekly" }))).toBe("本周");
    expect(formatRateLimitDuration(20)).toBe("20 分钟");
    expect(formatRateLimitDuration(120)).toBe("2 小时");
    expect(formatRateLimitDuration(90)).toBe("1 小时 30 分");
    expect(formatRateLimitDuration(3 * 24 * 60 + 4 * 60)).toBe("3 天 4 小时");
  });
});

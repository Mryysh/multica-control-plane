import { describe, expect, it } from "vitest";
import type { TaskRun } from "./types";
import { buildRunTimeline } from "./run-timeline";

function makeRun(overrides: Partial<TaskRun> & { run_id: string }): TaskRun {
  return {
    agent: "智能体甲",
    status: "completed",
    started_at: "2026-12-10T08:00:00Z",
    completed_at: "2026-12-10T08:10:00Z",
    run_seconds: 600,
    has_usage: true,
    input_tokens: 0,
    output_tokens: 0,
    cache_read_tokens: 0,
    cache_write_tokens: 0,
    total_tokens: 0,
    cost_usd: 0,
    cost_breakdown: { input: 0, output: 0, cache_read: 0, cache_write: 0, total: 0 },
    cache_savings_usd: 0,
    cache_hit_rate: 0,
    models: [],
    ...overrides,
  };
}

describe("运行时间线", () => {
  it("按智能体分泳道并按开始时间排序，条宽与运行时长成比例", () => {
    const timeline = buildRunTimeline([
      makeRun({
        run_id: "b",
        agent_id: "a2",
        agent: "智能体乙",
        started_at: "2026-12-10T08:20:00Z",
        completed_at: "2026-12-10T08:30:00Z",
        run_seconds: 600,
      }),
      makeRun({
        run_id: "a",
        agent_id: "a1",
        agent: "智能体甲",
        started_at: "2026-12-10T08:00:00Z",
        completed_at: "2026-12-10T08:10:00Z",
        run_seconds: 600,
      }),
      makeRun({
        run_id: "c",
        agent_id: "a1",
        agent: "智能体甲",
        started_at: "2026-12-10T08:30:00Z",
        completed_at: "2026-12-10T09:00:00Z",
        run_seconds: 1800,
      }),
    ]);
    expect(timeline.totalRuns).toBe(3);
    expect(timeline.lanes.map((l) => l.agentName)).toEqual(["智能体甲", "智能体乙"]);
    expect(timeline.lanes[0].bars.map((b) => b.runId)).toEqual(["a", "c"]);
    const c = timeline.lanes[0].bars[1];
    expect(c.widthPct).toBeGreaterThan(0);
    expect(timeline.lanes[0].bars[0].leftPct).toBeLessThan(c.leftPct);
    const short = timeline.lanes[0].bars[0];
    expect(c.widthPct / Math.max(short.widthPct, 1e-9)).toBeGreaterThan(2.5);
    expect(timeline.ticks.length).toBeGreaterThan(0);
    expect(timeline.ticks.every((t) => t.leftPct >= 0 && t.leftPct <= 100)).toBe(true);
  });

  it("零时长运行仍落在时间轴上，并给出最小时间跨度", () => {
    const timeline = buildRunTimeline([
      makeRun({
        run_id: "instant",
        started_at: "2026-12-10T08:00:00Z",
        completed_at: "2026-12-10T08:00:00Z",
        run_seconds: 0,
      }),
    ]);
    expect(timeline.totalRuns).toBe(1);
    expect(timeline.endMs - timeline.startMs).toBeGreaterThanOrEqual(60_000);
    const bar = timeline.lanes[0].bars[0];
    expect(bar.widthPct).toBe(0);
    expect(bar.leftPct).toBeGreaterThan(0);
    expect(bar.leftPct).toBeLessThan(100);
    expect(timeline.ticks.length).toBeGreaterThan(0);
  });

  it("缺少结束时间时按 run_seconds 补全，非法时间不进入时间线", () => {
    const timeline = buildRunTimeline([
      makeRun({
        run_id: "fallback",
        started_at: "2026-12-10T08:00:00Z",
        completed_at: "",
        run_seconds: 300,
      }),
      makeRun({ run_id: "bad", started_at: "", completed_at: "", run_seconds: 0 }),
    ]);
    expect(timeline.totalRuns).toBe(1);
    expect(timeline.lanes[0].bars[0].durationSeconds).toBe(300);
  });

  it("长跨度按天生成刻度并带日期", () => {
    const timeline = buildRunTimeline([
      makeRun({
        run_id: "long",
        started_at: "2026-12-01T01:00:00Z",
        completed_at: "2026-12-10T01:00:00Z",
        run_seconds: 9 * 86400,
      }),
    ]);
    expect(timeline.ticks.length).toBeGreaterThan(1);
    expect(timeline.ticks.some((t) => t.label.includes("/"))).toBe(true);
  });
});

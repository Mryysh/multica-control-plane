import { describe, expect, it } from "vitest";
import type { TaskRun } from "./types";
import { buildRunCostSeries, buildRunCumulativeRows, buildRunSeriesView } from "./run-chart";

function makeRun(overrides: Partial<TaskRun> & { run_id: string }): TaskRun {
  return {
    agent: "agent",
    status: "completed",
    started_at: "2026-12-10T07:00:00Z",
    completed_at: "2026-12-10T07:01:00Z",
    run_seconds: 60,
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

describe("运行费用走势", () => {
  it("按开始时间升序并逐次累加费用", () => {
    const points = buildRunCostSeries([
      makeRun({
        run_id: "later",
        started_at: "2026-12-10T09:00:00Z",
        completed_at: "2026-12-10T09:02:00Z",
        cost_usd: 2.5,
        cost_breakdown: { input: 1, output: 0.5, cache_read: 1, cache_write: 0, total: 2.5 },
      }),
      makeRun({
        run_id: "first",
        started_at: "2026-12-10T08:00:00Z",
        completed_at: "2026-12-10T08:01:00Z",
        cost_usd: 1,
        cost_breakdown: { input: 0.6, output: 0.2, cache_read: 0.2, cache_write: 0, total: 1 },
      }),
    ]);
    expect(points.map((p) => p.id)).toEqual(["first", "later"]);
    expect(points.map((p) => p.cumulative)).toEqual([1, 3.5]);
    expect(points[0].input).toBe(0.6);
    expect(points[1].cache_read).toBe(1);
    expect(points[0].label).toMatch(/^\d+\/\d+ \d{2}:\d{2}$/);
  });

  it("同一分钟的多次运行在轴标签上追加序号", () => {
    const started = "2026-12-10T08:00:00Z";
    const points = buildRunCostSeries([
      makeRun({ run_id: "a", started_at: started, completed_at: "2026-12-10T08:00:20Z", cost_usd: 0.2 }),
      makeRun({ run_id: "b", started_at: started, completed_at: "2026-12-10T08:00:40Z", cost_usd: 0.3 }),
    ]);
    expect(points).toHaveLength(2);
    expect(points[0].label).not.toBe(points[1].label);
    expect(points[1].label.endsWith(" #2")).toBe(true);
    expect(points[1].cumulative).toBeCloseTo(0.5);
  });

  it("未上报用量的运行按 0 计且不产生 NaN", () => {
    const points = buildRunCostSeries([
      makeRun({ run_id: "no-usage", has_usage: false, cost_usd: 0 }),
      makeRun({ run_id: "priced", started_at: "2026-12-10T10:00:00Z", cost_usd: 0.12 }),
    ]);
    expect(points[0].total).toBe(0);
    expect(points[1].cumulative).toBeCloseTo(0.12);
    expect(points.every((p) => Number.isFinite(p.cumulative))).toBe(true);
  });

  it("费用拆分与总费用不一致时按拆分合计保持一致", () => {
    const points = buildRunCostSeries([
      makeRun({
        run_id: "diverged",
        cost_usd: 9,
        cost_breakdown: { input: 0.5, output: 0.5, cache_read: 0, cache_write: 0, total: 1 },
      }),
    ]);
    expect(points[0].total).toBe(1);
    expect(points[0].cumulative).toBe(1);
  });

  it("费用拆分为 0 时回退到总费用", () => {
    const points = buildRunCostSeries([
      makeRun({
        run_id: "fallback",
        cost_usd: 0.12,
        cost_breakdown: { input: 0, output: 0, cache_read: 0, cache_write: 0, total: 0 },
      }),
    ]);
    expect(points[0].total).toBeCloseTo(0.12);
    expect(points[0].cumulative).toBeCloseTo(0.12);
  });

  it("按类型、模型、智能体拆分运行费用", () => {
    const model = (name: string, cost_usd: number) => ({
      provider: "cursor",
      model: name,
      input_tokens: 0,
      output_tokens: 0,
      cache_read_tokens: 0,
      cache_write_tokens: 0,
      total_tokens: 0,
      cost_usd,
    });
    const points = buildRunCostSeries([
      makeRun({
        run_id: "a",
        agent: "智能体甲",
        started_at: "2026-12-10T08:00:00Z",
        completed_at: "2026-12-10T08:01:00Z",
        cost_usd: 1,
        cost_breakdown: { input: 0.5, output: 0.5, cache_read: 0, cache_write: 0, total: 1 },
        models: [model("m1", 0.6), model("m2", 0.4)],
      }),
      makeRun({
        run_id: "b",
        agent: "智能体乙",
        started_at: "2026-12-10T09:00:00Z",
        completed_at: "2026-12-10T09:01:00Z",
        cost_usd: 2,
        cost_breakdown: { input: 1, output: 1, cache_read: 0, cache_write: 0, total: 2 },
        models: [model("m2", 2)],
      }),
    ]);
    const byType = buildRunSeriesView(points, "type");
    expect(byType.labels).toEqual(["输入", "输出", "缓存读取", "缓存写入"]);
    expect(byType.rows[0].s0).toBeCloseTo(0.5);
    expect(byType.rows[0].s1).toBeCloseTo(0.5);

    const byModel = buildRunSeriesView(points, "model");
    expect(byModel.labels).toEqual(["m2", "m1"]);
    expect(byModel.rows[0].s0).toBeCloseTo(0.4);
    expect(byModel.rows[0].s1).toBeCloseTo(0.6);
    expect(byModel.rows[1].s0).toBeCloseTo(2);

    const byAgent = buildRunSeriesView(points, "agent");
    expect(byAgent.labels).toEqual(["智能体乙", "智能体甲"]);
    expect(byAgent.rows[0].s1).toBeCloseTo(1);
    expect(byAgent.rows[1].s0).toBeCloseTo(2);
  });

  it("模型超过 4 个时合并为其他", () => {
    const model = (name: string, cost_usd: number) => ({
      provider: "cursor",
      model: name,
      input_tokens: 0,
      output_tokens: 0,
      cache_read_tokens: 0,
      cache_write_tokens: 0,
      total_tokens: 0,
      cost_usd,
    });
    const points = buildRunCostSeries([
      makeRun({
        run_id: "many",
        cost_usd: 3,
        cost_breakdown: { input: 1.5, output: 1.5, cache_read: 0, cache_write: 0, total: 3 },
        models: [model("m1", 0.5), model("m2", 0.5), model("m3", 0.5), model("m4", 0.5), model("m5", 1)],
      }),
    ]);
    const view = buildRunSeriesView(points, "model");
    expect(view.labels).toHaveLength(5);
    expect(view.labels[4]).toBe("其他");
    expect(view.rows[0].s0).toBeCloseTo(1);
    expect(view.rows[0].s4).toBeCloseTo(0.5);
  });

  it("累计视图行数据包含累计费用字段", () => {
    const points = buildRunCostSeries([
      makeRun({ run_id: "a", started_at: "2026-12-10T08:00:00Z", completed_at: "2026-12-10T08:01:00Z", cost_usd: 1 }),
      makeRun({ run_id: "b", started_at: "2026-12-10T09:00:00Z", completed_at: "2026-12-10T09:01:00Z", cost_usd: 2 }),
    ]);
    const rows = buildRunCumulativeRows(points);
    expect(rows.map((row) => row.cumulative)).toEqual([1, 3]);
    expect(rows[0].label).toBe(points[0].label);
  });
});

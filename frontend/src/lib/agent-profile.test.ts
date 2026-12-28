import { describe, expect, it } from "vitest";
import {
  agentTotals,
  filterAgents,
  fmtAgentCost,
  fmtAgentTokens,
  fmtSingleSuccessCost,
  fmtShortTime,
  fmtSuccessRate,
  successRate,
} from "./agent-profile";
import type { AgentRow } from "./types";

function agent(overrides: Partial<AgentRow> = {}): AgentRow {
  return {
    id: "a-1",
    name: "示例智能体",
    workspace_id: "ws-1",
    workspace: "示例空间",
    runtime_name: "示例运行时",
    runtime_provider: "demo",
    runtime_mode: "local",
    runtime_status: "online",
    tasks: 10,
    completed_tasks: 8,
    failed_tasks: 2,
    cancelled_tasks: 0,
    tasks_without_usage: 0,
    run_seconds: 600,
    total_tokens: 1000,
    cost_usd: 4,
    active: true,
    labels: [],
    ...overrides,
  };
}

describe("智能体档案口径", () => {
  it("成功率只算完成 + 失败，不含主动取消", () => {
    expect(successRate(agent({ completed_tasks: 8, failed_tasks: 2 }))).toBe(0.8);
    expect(fmtSuccessRate(agent({ completed_tasks: 8, failed_tasks: 2 }))).toBe("80%");
    expect(fmtSuccessRate(agent({ completed_tasks: 0, failed_tasks: 3 }))).toBe("0%");
    expect(fmtSuccessRate(agent({ completed_tasks: 0, failed_tasks: 0, cancelled_tasks: 4 }))).toBe("—");
  });

  it("单次成功成本 = 费用 ÷ 完成数，无完成运行给「—」", () => {
    expect(fmtSingleSuccessCost(agent({ cost_usd: 18.42, completed_tasks: 32 }))).toBe("$0.58");
    expect(fmtSingleSuccessCost(agent({ cost_usd: 18.42, completed_tasks: 0 }))).toBe("—");
  });

  it("列表心跳去掉秒，空值保持「—」", () => {
    const short = fmtShortTime("2026-12-18T11:05:21+08:00");
    expect(short.match(/:/g)?.length).toBe(1);
    expect(short.endsWith("—")).toBe(false);
    expect(fmtShortTime(null)).toBe("—");
  });

  it("有运行未上报用量时 Token / 费用 / 单次成本带 ≥；完全没用量显示「—」", () => {
    const withUsage = agent({ total_tokens: 1_100_000, cost_usd: 0.5, completed_tasks: 1, tasks_without_usage: 2 });
    expect(fmtAgentTokens(withUsage)).toBe("≥1.1M");
    expect(fmtAgentCost(withUsage)).toBe("≥$0.50");
    expect(fmtSingleSuccessCost(withUsage)).toBe("≥$0.50");
    const noUsage = agent({ total_tokens: 0, cost_usd: 0, tasks_without_usage: 3 });
    expect(fmtAgentTokens(noUsage)).toBe("—");
    expect(fmtAgentCost(noUsage)).toBe("—");
    expect(fmtSingleSuccessCost(noUsage)).toBe("—");
  });
});

describe("智能体列表筛选与汇总", () => {
  const rows = [
    agent({ id: "a-1", name: "审查助手", labels: ["production"], skills: ["代码审查"], squads: ["平台小队"], failed_tasks: 1, active: true }),
    agent({ id: "a-2", name: "研报助手", labels: ["research"], model: "demo-model", failed_tasks: 0, active: false, tasks: 0, completed_tasks: 0, total_tokens: 0, cost_usd: 0 }),
    agent({ id: "a-3", name: "空闲助手", labels: ["production"], failed_tasks: 0, active: false, tasks: 0, completed_tasks: 0, total_tokens: 0, cost_usd: 0 }),
  ];

  it("视图筛选：有运行 / 有失败 / 无运行", () => {
    expect(filterAgents(rows, { view: "active" }).map((a) => a.id)).toEqual(["a-1"]);
    expect(filterAgents(rows, { view: "failed" }).map((a) => a.id)).toEqual(["a-1"]);
    expect(filterAgents(rows, { view: "idle" }).map((a) => a.id)).toEqual(["a-2", "a-3"]);
  });

  it("标签与搜索可叠加，搜索覆盖模型、小队、Skill 与 MCP", () => {
    expect(filterAgents(rows, { label: "production" }).map((a) => a.id)).toEqual(["a-1", "a-3"]);
    expect(filterAgents(rows, { q: "demo-model" }).map((a) => a.id)).toEqual(["a-2"]);
    expect(filterAgents(rows, { q: "平台小队" }).map((a) => a.id)).toEqual(["a-1"]);
    expect(filterAgents(rows, { q: "代码审查" }).map((a) => a.id)).toEqual(["a-1"]);
    expect(filterAgents(rows, { q: "审查", label: "research" })).toEqual([]);
  });

  it("顶部 KPI 按全量汇总", () => {
    const totals = agentTotals([
      agent({ runtime_status: "online", active: true, failed_tasks: 2, tasks: 10, cost_usd: 1.5, total_tokens: 2000, tasks_without_usage: 1 }),
      agent({ runtime_status: "offline", active: false, failed_tasks: 0, tasks: 0, cost_usd: 0, total_tokens: 0, tasks_without_usage: 0 }),
    ]);
    expect(totals).toEqual({
      total: 2,
      online: 1,
      offline: 1,
      active: 1,
      failedAgents: 1,
      tasks: 10,
      failed: 2,
      cost: 1.5,
      tokens: 2000,
      withoutUsage: 1,
    });
  });
});

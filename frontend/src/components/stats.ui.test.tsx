// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AttentionNote, StatsKpis, StatsRank } from "./stats";
import type { UsageReport } from "../lib/types";

afterEach(cleanup);

function rankReport(): UsageReport {
  return {
    active_window_days: 30,
    by_user: [{ id: "u-1", name: "成员甲", total_tokens: 100, cost_usd: 1, run_seconds: 10, tasks: 2 }],
    by_workspace: [{ id: "ws-1", name: "工作区甲", total_tokens: 80, cost_usd: 0.8, run_seconds: 8, tasks: 1 }],
    squad_members: [],
  } as unknown as UsageReport;
}

describe("KPI 环比语义", () => {
  it("费用上升标红：费用与耗时一样按 inverse 着色", () => {
    const report = {
      active_window_days: 30,
      totals: { cost_usd: 10, total_tokens: 100, run_seconds: 5, tasks: 2, cost_usd_ticks: 0 },
      previous: { cost_usd: 5 },
      daily: [],
    } as unknown as UsageReport;
    render(<StatsKpis u={report} />);
    const delta = screen.getByTitle("较上一周期");
    expect(delta.textContent).toBe("↑100%");
    expect(delta.className).toContain("text-destructive");
  });
});

describe("需要关注告警跳转", () => {
  it("告警分别跳运行时离线筛选、统计错误页签与价目未映射清单", () => {
    const onNavigate = vi.fn();
    const report = {
      totals: { failed_tasks: 3, total_tokens: 1000 },
      runtime: { offline: 5 },
      tasks_without_usage: 0,
      // unpricedLabel 读 unmapped_models 中未忽略的模型与 Token 数。
      unmapped_models: [{ key: "model-x", tokens: 200, ignored: false }],
    } as unknown as UsageReport;
    render(<AttentionNote u={report} onNavigate={onNavigate} />);
    fireEvent.click(screen.getByRole("button", { name: "5 台运行时离线" }));
    expect(onNavigate).toHaveBeenCalledWith("runtimes", undefined, undefined, { status: "offline" });
    fireEvent.click(screen.getByRole("button", { name: "3 次运行失败" }));
    expect(onNavigate).toHaveBeenCalledWith("stats", undefined, "errors", undefined);
    fireEvent.click(screen.getByRole("button", { name: /个模型没有维护价格/ }));
    expect(onNavigate).toHaveBeenCalledWith("prices", undefined, undefined, { focus: "unmapped" });
  });
});

describe("排行榜行跳转统计页", () => {
  it("按当前分类切到统计页对应维度并搜索该行名称", () => {
    const onNavigate = vi.fn();
    render(<StatsRank u={rankReport()} onNavigate={onNavigate} />);
    fireEvent.click(screen.getByRole("button", { name: /成员甲/ }));
    expect(onNavigate).toHaveBeenLastCalledWith("stats", "成员甲", "usage", { dim: "user" });

    fireEvent.click(screen.getByRole("button", { name: "排行榜分类" }));
    fireEvent.click(screen.getByRole("option", { name: /工作区/ }));
    fireEvent.click(screen.getByRole("button", { name: /工作区甲/ }));
    expect(onNavigate).toHaveBeenLastCalledWith("stats", "工作区甲", "usage", { dim: "workspace" });
  });
});

// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { RuntimeAnalysisCard } from "./runtime-versions";
import type { DaemonVersionTimeline, RuntimeList, RuntimeRow } from "../lib/types";

class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}
(globalThis as unknown as { ResizeObserver: typeof ResizeObserverStub }).ResizeObserver = ResizeObserverStub;

afterEach(cleanup);

const RECENT = new Date(Date.now() - 86400_000).toISOString();

function runtime(version: string, extra: Partial<RuntimeRow> = {}): RuntimeRow {
  return {
    id: "rt-1",
    name: "机器",
    workspace_id: "ws-1",
    workspace: "空间",
    provider: "codebuddy",
    mode: "local",
    status: "online",
    version,
    tool_version: "2.138.0",
    created_at: "2026-11-01T00:00:00Z",
    last_seen_at: RECENT,
    agent_count: 1,
    total_tokens: 0,
    cost_usd: 0,
    run_seconds: 0,
    tasks: 0,
    failed_tasks: 0,
    tasks_without_usage: 0,
    ...extra,
  };
}

const list: RuntimeList = {
  active_window_days: 30,
  summary: { total: 1, registrations: 1, online: 1, offline: 0, local: 1, cloud_service: 0, cloud: 0, active: 0 },
  items: [runtime("0.12.0-custom.0.1.4")],
};

const timeline: DaemonVersionTimeline = {
  days: [
    {
      date: "2026-12-15",
      total: 1,
      versions: [{ date: "2026-12-15", version: "0.12.0-custom.0.1.4", count: 1 }],
    },
  ],
  versions: ["0.12.0-custom.0.1.4"],
  snapshot_days: 1,
  current: [],
};

describe("版本分布卡交互", () => {
  it("切换工具版本走受控回调，重新渲染后展示工具列表并可展开版本明细", () => {
    const onViewChange = vi.fn();
    const { rerender } = render(
      <RuntimeAnalysisCard
        list={list}
        versions={null}
        usage={null}
        days={30}
        analysis="version"
        onAnalysisChange={() => {}}
        view="daemon"
        onViewChange={onViewChange}
        win="30"
        onWinChange={() => {}}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "工具版本" }));
    expect(onViewChange).toHaveBeenCalledWith("tool");

    rerender(
      <RuntimeAnalysisCard
        list={list}
        versions={null}
        usage={null}
        days={30}
        analysis="version"
        onAnalysisChange={() => {}}
        view="tool"
        onViewChange={onViewChange}
        win="30"
        onWinChange={() => {}}
      />,
    );
    const provider = screen.getByRole("button", { name: /codebuddy/ });
    expect(provider.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(provider);
    expect(provider.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getAllByText("2.138.0").length).toBeGreaterThanOrEqual(2);
    expect(screen.getByText("在用 1 / 共 1 台")).toBeTruthy();
    // 工具版本不画每日记录图，时间窗口 Seg 不出现。
    expect(screen.queryByRole("button", { name: "近 30 天" })).toBeNull();
    expect(screen.getByText("1 个工具 · 1 个版本 · 近 30 天")).toBeTruthy();
  });

  it("图表窗口通过受控回调切换，默认高亮由页面传入", () => {
    const onWinChange = vi.fn();
    render(
      <RuntimeAnalysisCard
        list={list}
        versions={timeline}
        usage={null}
        days={30}
        analysis="version"
        onAnalysisChange={() => {}}
        view="daemon"
        onViewChange={() => {}}
        win="30"
        onWinChange={onWinChange}
      />,
    );
    expect(screen.getByRole("button", { name: "近 30 天" }).getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(screen.getByRole("button", { name: "近 7 天" }));
    expect(onWinChange).toHaveBeenCalledWith("7");
  });

  it("分析卡含当前版本情况行、无卡中卡，卡头显示版本数与当前窗口且与窗口切换一致", () => {
    const { container } = render(
      <RuntimeAnalysisCard
        list={list}
        versions={timeline}
        usage={null}
        days={30}
        analysis="version"
        onAnalysisChange={() => {}}
        view="daemon"
        onViewChange={() => {}}
        win="30"
        onWinChange={() => {}}
      />,
    );
    expect(screen.getByText("当前版本情况")).toBeTruthy();
    expect(container.querySelector(".rounded-xl")).toBeNull();
    expect(screen.getByText("1 个版本 · 近 30 天")).toBeTruthy();
    // 窗口 Seg 只在视图工具栏出现一次，卡头不再重复「近 30 天」。
    expect(screen.getAllByText("近 30 天")).toHaveLength(1);
    expect(screen.getByRole("button", { name: "运行时分布" })).toBeTruthy();
  });

  it("图表窗口 Seg 跟随所选窗口且只出现一次", () => {
    render(
      <RuntimeAnalysisCard
        list={list}
        versions={timeline}
        usage={null}
        days={30}
        analysis="version"
        onAnalysisChange={() => {}}
        view="daemon"
        onViewChange={() => {}}
        win="7"
        onWinChange={() => {}}
      />,
    );
    expect(screen.getAllByText("近 7 天")).toHaveLength(1);
    expect(screen.getByRole("button", { name: "近 7 天" }).getAttribute("aria-pressed")).toBe("true");
  });
});

// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { RuntimesPage } from "./runtimes";

class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}
(globalThis as unknown as { ResizeObserver: typeof ResizeObserverStub }).ResizeObserver = ResizeObserverStub;

const fixtures = vi.hoisted(() => {
  const runtime = {
    id: "rt-1",
    name: "机器A",
    workspace_id: "ws-1",
    workspace: "空间A",
    owner: "ownerA",
    provider: "codebuddy",
    mode: "local",
    status: "online",
    version: "0.12.0-custom.0.1.4",
    tool_version: "2.138.0",
    device: "host-a",
    created_at: "2026-11-01T00:00:00Z",
    last_seen_at: "2026-12-22T00:00:00Z",
    agent_count: 1,
    total_tokens: 0,
    cost_usd: 0,
    run_seconds: 0,
    tasks: 0,
    failed_tasks: 0,
    tasks_without_usage: 0,
  };
  return {
    list: {
      active_window_days: 30,
      summary: { total: 1, registrations: 1, online: 1, offline: 0, local: 1, cloud_service: 0, cloud: 0, active: 0 },
      items: [runtime],
    },
    timeline: {
      days: [
        {
          date: "2026-12-15",
          total: 1,
          versions: [{ date: "2026-12-15", version: "0.12.0-custom.0.1.4", count: 1 }],
        },
      ],
      versions: ["0.12.0-custom.0.1.4"],
      snapshot_days: 1,
      current: [{ version: "0.12.0-custom.0.1.4", count: 1, active: 1 }],
    },
  };
});

vi.mock("../lib/useLoad", () => ({
  useLoad: (key: string) => {
    if (key.startsWith("rt-fleet:")) return { data: {}, error: "", loading: false, retry: () => {} };
    if (key.startsWith("rt-versions:")) return { data: fixtures.timeline, error: "", loading: false, retry: () => {} };
    return { data: fixtures.list, error: "", loading: false, retry: () => {} };
  },
}));

vi.mock("../components/stats", () => ({
  RuntimeFleetKpis: () => <div data-testid="fleet-kpis" />,
  RuntimeFleetPanels: () => <div data-testid="fleet-panels" />,
}));

const scrollIntoView = vi.fn();
beforeEach(() => {
  window.history.replaceState({}, "", "/?p=runtimes");
  scrollIntoView.mockClear();
  Element.prototype.scrollIntoView = scrollIntoView;
});
afterEach(cleanup);

function renderPage() {
  return render(<RuntimesPage days={30} reload={0} noCache={false} query="" onQuery={() => {}} onNavigate={() => {}} />);
}

describe("运行时页结构与 URL 状态", () => {
  it("按统一母版排布：KPI → 版本与运行分布卡 → 运行时主表（标题 + 卡内工具栏）", () => {
    const { container } = renderPage();
    const html = container.innerHTML;
    const iKpi = html.indexOf('data-testid="fleet-kpis"');
    const iAnalysis = html.indexOf("版本与运行分布");
    const iSnapshot = html.indexOf("当前版本情况");
    const iTableTitle = html.indexOf("运行时列表");
    const iSearch = html.indexOf('placeholder="搜索运行时');
    const iTable = html.indexOf("<table");
    expect(iKpi).toBeGreaterThanOrEqual(0);
    expect(iAnalysis).toBeGreaterThan(iKpi);
    expect(iSnapshot).toBeGreaterThan(iAnalysis);
    expect(iTable).toBeGreaterThan(iSnapshot);
    expect(iTableTitle).toBeGreaterThan(iAnalysis);
    expect(iSearch).toBeGreaterThan(iTableTitle);
    expect(iTable).toBeGreaterThan(iSearch);
    // 当前版本情况只在分析卡内出现一次，卡片不再有卡中卡。
    expect(screen.getAllByText("当前版本情况")).toHaveLength(1);
    expect(container.querySelector(".rounded-2xl .rounded-2xl")).toBeNull();
    expect(screen.queryByRole("button", { name: "查看版本趋势" })).toBeNull();
    // 分析卡内可切到运行时分布，仍在主表之前
    fireEvent.click(screen.getByRole("button", { name: "运行时分布" }));
    expect(window.location.search).toContain("rv_tab=runtime");
    expect(container.innerHTML.indexOf('data-testid="fleet-panels"')).toBeLessThan(
      container.innerHTML.indexOf("<table"),
    );
    fireEvent.click(screen.getByRole("button", { name: "版本分布" }));
    expect(window.location.search).not.toContain("rv_tab");
  });

  it("分析页签、版本视图与窗口写入 URL，恢复默认值时移除参数", () => {
    renderPage();
    expect(window.location.search).not.toContain("rv_view");
    expect(window.location.search).not.toContain("rv_win");
    expect(window.location.search).not.toContain("rv_tab");

    fireEvent.click(screen.getByRole("button", { name: "运行时分布" }));
    expect(window.location.search).toContain("rv_tab=runtime");
    fireEvent.click(screen.getByRole("button", { name: "版本分布" }));
    expect(window.location.search).not.toContain("rv_tab");

    fireEvent.click(screen.getByRole("button", { name: "工具版本" }));
    expect(window.location.search).toContain("rv_view=tool");
    expect(window.location.search).not.toContain("rv_win");
    fireEvent.click(screen.getByRole("button", { name: "守护进程版本" }));
    expect(window.location.search).not.toContain("rv_view");

    fireEvent.click(screen.getByRole("button", { name: "近 7 天" }));
    expect(window.location.search).toContain("rv_win=7");
    fireEvent.click(screen.getByRole("button", { name: "近 30 天" }));
    expect(window.location.search).not.toContain("rv_win");
  });

  it("从 URL 恢复版本视图", () => {
    window.history.replaceState({}, "", "/?p=runtimes&rv_view=tool");
    renderPage();
    expect(screen.getByRole("button", { name: "工具版本" }).getAttribute("aria-pressed")).toBe("true");
  });

  it("从 URL 恢复版本图表窗口与分析页签", () => {
    window.history.replaceState({}, "", "/?p=runtimes&rv_win=7");
    renderPage();
    expect(screen.getByRole("button", { name: "近 7 天" }).getAttribute("aria-pressed")).toBe("true");
  });

  it("从 URL 恢复运行时分布分析页签", () => {
    window.history.replaceState({}, "", "/?p=runtimes&rv_tab=runtime");
    renderPage();
    expect(screen.getByRole("button", { name: "运行时分布" }).getAttribute("aria-pressed")).toBe("true");
    expect(screen.getByTestId("fleet-panels")).toBeTruthy();
  });
});

// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ClientsPage } from "./clients";

class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}
(globalThis as unknown as { ResizeObserver: typeof ResizeObserverStub }).ResizeObserver = ResizeObserverStub;

const report = vi.hoisted(() => ({
  active_window_days: 30,
  totals: {
    active_users: 2,
    active_installs: 3,
    web_users: 2,
    desktop_users: 1,
    web_only_users: 1,
    both_users: 1,
    desktop_only_users: 0,
    rows: 4,
  },
  daily: [
    {
      date: "2026-12-15",
      users: 2,
      web_users: 2,
      desktop_users: 1,
      web_only: 1,
      both: 1,
      desktop_only: 0,
      installs: 3,
    },
  ],
  by_os: [{ name: "windows", users: 2, rows: 3 }],
  by_version: [
    { client_type: "web", version: "0.13.0", users: 2, rows: 3, status: "latest" },
    { client_type: "desktop", version: "0.13.0", users: 1, rows: 1, status: "latest" },
  ],
  latest_versions: { web: "0.13.0", desktop: "0.13.0" },
  by_user: [
    {
      user_id: "u1",
      name: "成员甲",
      active_days: 2,
      installs: 1,
      web_days: 2,
      desktop_days: 0,
      web_version: "0.13.0",
      desktop_version: "",
      workspaces: ["工作区甲"],
      probe_attempts: 2,
      probe_errors: 0,
    },
    {
      user_id: "u2",
      name: "成员乙",
      active_days: 2,
      installs: 2,
      web_days: 2,
      desktop_days: 1,
      web_version: "0.13.0",
      desktop_version: "0.13.0",
      workspaces: ["工作区甲"],
      probe_attempts: 2,
      probe_errors: 0,
    },
  ],
  probe: { attempts: 4, success: 4, error: 0, success_rate: 1 },
}));

vi.mock("../lib/useLoad", () => ({
  useLoad: () => ({ data: report, error: "", loading: false, retry: () => {} }),
}));

beforeEach(() => {
  window.history.replaceState({}, "", "/?p=clients");
  window.scrollTo = vi.fn();
});
afterEach(cleanup);

function renderPage() {
  return render(<ClientsPage days={30} reload={0} noCache={false} query="" onQuery={() => {}} onNavigate={() => {}} />);
}

describe("客户端页母版结构", () => {
  it("分析区只有一张卡，Seg 在卡内切换三视图，主表与版本明细依次在后", () => {
    const { container } = renderPage();
    const html = container.innerHTML;
    const iKpi = html.indexOf("运行时连接检测");
    const iAnalysis = html.indexOf("客户端分析");
    const iTable = html.indexOf("成员活跃");
    const iVersion = html.indexOf("版本明细");
    expect(iKpi).toBeGreaterThanOrEqual(0);
    expect(iAnalysis).toBeGreaterThan(iKpi);
    expect(iTable).toBeGreaterThan(iAnalysis);
    expect(iVersion).toBeGreaterThan(iTable);
    expect(screen.queryByText("活跃客户端")).toBeNull();
    expect(screen.queryByText("每个浏览器或桌面端算 1 个")).toBeNull();
    expect(screen.queryByText("客户端安装")).toBeNull();
    // 客户端分析卡 1 张 + 成员活跃主表 + 版本明细次级表。
    expect(container.querySelectorAll("section.rounded-2xl")).toHaveLength(3);
    expect(container.querySelector('[aria-label="每日活跃成员构成堆叠柱"]')).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "客户端构成" }));
    expect(screen.getByRole("heading", { name: "客户端构成" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "操作系统" })).toBeTruthy();
    expect(screen.getAllByText("活跃记录").length).toBeGreaterThan(0);
    expect(container.querySelector('[aria-label="每日活跃成员构成堆叠柱"]')).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "版本分布" }));
    expect(window.location.search).toContain("cview=version");
    expect(screen.getByText(/各端把所选时间范围内出现过的最高版本视为最新版本/)).toBeTruthy();
    // 版本分布图例与版本明细表同一口径：各端最新版本标出「最新」。
    for (const label of ["Web版本构成占比", "桌面端版本构成占比"]) {
      const bar = container.querySelector(`[aria-label="${label}"]`);
      expect(bar?.parentElement?.textContent).toContain("最新");
    }
    expect(screen.getByText(/客户端活跃按 UTC 日期统计（即每天北京时间 8:00 换日）/)).toBeTruthy();
    expect(container.querySelectorAll("select")).toHaveLength(0);
  });

  it("旧版本提醒把查看旧版本成员做成右侧主按钮，弹窗底部按钮统一 h-8", () => {
    const origVersions = report.by_version;
    const origLatest = report.latest_versions;
    const origUsers = report.by_user;
    report.by_version = [
      { client_type: "web", version: "0.12.0", users: 1, rows: 2, status: "outdated" },
      { client_type: "desktop", version: "0.13.0", users: 1, rows: 1, status: "latest" },
    ];
    report.latest_versions = { web: "0.13.0", desktop: "0.13.0" };
    report.by_user = report.by_user.map((u, i) => (i === 0 ? { ...u, web_version: "0.12.0", web_outdated: true } : u));
    try {
      const { container } = renderPage();
      fireEvent.click(screen.getByRole("button", { name: "版本分布" }));
      const btn = screen.getByRole("button", { name: "查看旧版本成员" });
      expect(btn.className).toContain("bg-foreground");
      expect(btn.className).toContain("h-8");
      expect(btn.className).toContain("rounded-md");
      expect(container.querySelector("button.font-medium.text-primary")).toBeNull();
      fireEvent.click(btn);
      expect(screen.getByText("旧版本客户端成员")).toBeTruthy();
      const dialog = screen.getByText("旧版本客户端成员").closest("[role=dialog]");
      const footerButtons = [...(dialog?.querySelectorAll("footer button") || [])];
      expect(footerButtons.length).toBeGreaterThan(0);
      expect(footerButtons.every((b) => b.className.includes("h-8"))).toBe(true);
    } finally {
      report.by_version = origVersions;
      report.latest_versions = origLatest;
      report.by_user = origUsers;
    }
  });

  it("客户端分析视图从 URL 的 cview 恢复，刷新与分享链接可复现", () => {
    window.history.replaceState({}, "", "/?p=clients&cview=version");
    renderPage();
    expect(screen.getByRole("button", { name: "版本分布" }).getAttribute("aria-pressed")).toBe("true");
    expect(screen.getByText(/各端把所选时间范围内出现过的最高版本视为最新版本/)).toBeTruthy();
    expect(window.location.search).toContain("cview=version");
  });
});

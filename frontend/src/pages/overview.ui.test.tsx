// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { OverviewPage } from "./overview";

const fixtures = vi.hoisted(() => ({
  overview: {
    active_window_days: 30,
    workspaces: { total: 2, active: 1 },
    projects: { total: 3, active: 2 },
    agents: { total: 4, active: 1 },
    members: { total: 5, active: 2 },
    progress: { scope: 10, completed: 6, started: 2, unstarted: 2, cancelled: 0, percent: 60 },
  },
  usage: {
    active_window_days: 30,
    totals: {
      input_tokens: 1,
      output_tokens: 1,
      cache_read_tokens: 0,
      cache_write_tokens: 0,
      total_tokens: 2,
      cost_usd: 0.01,
      cost_usd_ticks: 0,
      cache_savings_usd: 0,
      uncosted_tokens: 0,
      tasks_without_usage: 0,
      tasks: 1,
      cancelled_tasks: 0,
      run_seconds: 10,
      failed_tasks: 0,
    },
    daily: [],
    daily_models: [],
    by_workspace: [],
    by_agent: [],
    by_user: [
      {
        id: "u-1",
        name: "成员甲",
        workspace: "工作区甲",
        total_tokens: 2,
        cost_usd: 0.01,
        run_seconds: 10,
        tasks: 1,
        failed_tasks: 0,
        cancelled_tasks: 0,
        tasks_without_usage: 0,
      },
    ],
    by_model: [],
    by_provider: [],
    by_project: [],
    by_squad: [],
    by_runtime: [],
    by_task: [],
    issues: { total: 12, created: 3, done: 2, daily: [] },
    tasks_without_usage: 0,
    runtime: {
      total: 2,
      registrations: 3,
      online: 1,
      offline: 1,
      local: 1,
      cloud_service: 1,
      cloud: 0,
      cache_hit_rate: 50,
      by_provider: [],
    },
    duration_buckets: [],
  },
}));

vi.mock("../lib/useLoad", () => ({
  useLoad: () => ({ data: { d: fixtures.overview, u: fixtures.usage }, error: "", loading: false, retry: () => {} }),
}));

afterEach(cleanup);

function renderPage() {
  return render(<OverviewPage days={30} reload={0} noCache={false} onNavigate={() => {}} />);
}

describe("总览页母版结构", () => {
  it("按母版排布：需要关注 → 单条 KPI 带 → 两卡分析区 → 排行榜主表卡", () => {
    const { container } = renderPage();
    const html = container.innerHTML;
    const iAlert = html.indexOf("需要关注");
    const iKpi = html.indexOf("费用 · 近 30 天");
    const iProgress = html.indexOf("任务进度");
    const iRuntime = html.indexOf("查看运行时");
    const iRank = html.indexOf("排行榜");
    expect(iAlert).toBeGreaterThanOrEqual(0);
    expect(iKpi).toBeGreaterThan(iAlert);
    expect(iProgress).toBeGreaterThan(iKpi);
    expect(iRuntime).toBeGreaterThan(iProgress);
    expect(iRank).toBeGreaterThan(iRuntime);
    // 页面级 KPI 带只有一条（StatsKpis 五格）；资源数量与运行时概览不再各占 KpiStrip。
    const strips = Array.from(container.querySelectorAll("div[style]")).filter((el) =>
      (el.getAttribute("style") || "").includes("minmax(120px"),
    );
    expect(strips).toHaveLength(1);
    // 排行榜为统一主表卡：分类是可搜索下拉，指标表头点按切换升降序，工具栏在卡内，页面无原生 select。
    const dimButton = screen.getByRole("button", { name: "排行榜分类" });
    expect(dimButton.getAttribute("aria-haspopup")).toBe("listbox");
    expect(screen.getByRole("button", { name: "Token" })).toBeTruthy();
    expect(screen.queryByText("排序指标")).toBeNull();
    expect(container.querySelectorAll("select")).toHaveLength(0);
    // 分析区为一行两卡，且共用同一摘要母版：各 2 个大号数字、1 条占比条、4 个浅灰内嵌指标格。
    const cards = Array.from(container.querySelectorAll("section.rounded-2xl"));
    const analysisCards = cards.filter((card) => card.textContent?.includes("按模块查看") || card.textContent?.includes("查看运行时"));
    expect(analysisCards).toHaveLength(2);
    expect(Array.from(container.querySelectorAll("h2")).every((h) => !h.querySelector("svg"))).toBe(true);
    const tileCount = (card: Element) =>
      Array.from(card.querySelectorAll("div")).filter((el) => el.className.includes("rounded-xl bg-muted/60")).length;
    for (const card of analysisCards) {
      expect(card.querySelectorAll(".text-kpi")).toHaveLength(2);
      expect(card.querySelectorAll("[role='img']")).toHaveLength(1);
    }
    // 任务进度卡：左「计入进度」总量、右「完成率」，底部 4 格资源数量带完整口径悬停说明。
    const taskCard = analysisCards.find((card) => card.textContent?.includes("按模块查看"))!;
    expect(taskCard.querySelector("h2 svg")).toBeNull();
    expect(taskCard.textContent).toContain("计入进度");
    expect(taskCard.textContent).toContain("完成率");
    expect(taskCard.textContent).toContain("60%");
    expect(taskCard.textContent).toContain("工作区");
    expect(taskCard.textContent).toContain("模块");
    expect(taskCard.textContent).toContain("智能体");
    expect(taskCard.textContent).toContain("成员");
    expect(taskCard.textContent).toContain("1 有运行");
    expect(taskCard.textContent).toContain("2 有任务/运行");
    expect(taskCard.textContent).toContain("全部工作区");
    expect(taskCard.innerHTML).toContain("1 个在时间范围内有运行");
    expect(taskCard.innerHTML).toContain("2 人在时间范围内有任务或运行");
    expect(tileCount(taskCard)).toBe(4);
    // 运行时摘要卡：同一结构，底部 3 格为本地 / 云服务 / 缓存命中。
    const runtimeCard = analysisCards.find((card) => card.textContent?.includes("查看运行时"))!;
    expect(runtimeCard.querySelector("h2 svg")).toBeNull();
    expect(runtimeCard.querySelector(".lucide-hard-drive")).toBeTruthy();
    expect(runtimeCard.querySelector(".lucide-cloud")).toBeTruthy();
    expect(runtimeCard.querySelector(".lucide-gauge")).toBeTruthy();
    expect(runtimeCard.querySelector(".lucide-globe")).toBeNull();
    expect(runtimeCard.querySelector('[role="img"][aria-label="在线 1 台，离线 1 台"]')).toBeTruthy();
    expect(runtimeCard.textContent).toContain("运行时总数");
    expect(runtimeCard.textContent).toContain("在线率");
    expect(runtimeCard.textContent).toContain("本地");
    expect(runtimeCard.textContent).toContain("云服务");
    expect(runtimeCard.textContent).not.toContain("云端");
    expect(runtimeCard.textContent).toContain("缓存命中");
    expect(tileCount(runtimeCard)).toBe(3);
    expect(runtimeCard.textContent).toContain("全部工作区 · 已合并登记");
    expect(runtimeCard.textContent).toContain("占 50%");
    expect(runtimeCard.textContent).toContain("近 30 天");
  });
});

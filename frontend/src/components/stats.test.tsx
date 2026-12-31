import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { RuntimeFleetCard, StatsKpis } from "./stats";
import type { UsageReport } from "../lib/types";

describe("统计 KPI 带", () => {
  const report = {
    active_window_days: 30,
    totals: {
      total_tokens: 1000,
      input_tokens: 600,
      output_tokens: 400,
      cost_usd: 1.25,
      cost_usd_ticks: 0,
      cache_savings_usd: 0.05,
      tasks: 4,
      failed_tasks: 1,
      cancelled_tasks: 0,
      run_seconds: 120,
    },
    by_squad: [{ id: "sq-1", name: "小队甲", cost_usd: 0.5 }],
  } as unknown as UsageReport;

  it("与 Multica 官方统计页一致：四格 KPI、官方标签与提示，不带上涨箭头或 sparkline", () => {
    const html = renderToStaticMarkup(<StatsKpis u={report} />);
    expect(html).toContain("费用 · 30天");
    expect(html).toContain("Token · 30天");
    expect(html).toContain("耗时 · 30天");
    expect(html).toContain("运行数 · 30天");
    expect(html).not.toContain("任务总数");
    expect(html).not.toContain("↑");
    expect(html).not.toContain("↓");
    expect(html).not.toContain("text-success");
    expect(html).not.toContain("text-destructive");
    expect(html).toContain("输入 600 · 输出 400");
    expect(html).toContain("共 4 次运行");
    expect(html).toContain("失败 1 次");
    expect(html).toContain("其中小队触发");
  });

  it("筛选具体小队时费用提示说明整队口径", () => {
    const html = renderToStaticMarkup(<StatsKpis u={report} squadId="sq-1" squadName="小队甲" />);
    expect(html).toContain("小队甲 整体（含委派成员）");
    expect(html).not.toContain("其中小队触发");
  });
});

function fleetReport(patch: Partial<UsageReport["runtime"]> = {}, days = 30): UsageReport {
  return {
    active_window_days: days,
    runtime: {
      total: 4,
      registrations: 4,
      online: 4,
      offline: 0,
      local: 3,
      cloud_service: 1,
      cloud: 0,
      cache_hit_rate: 68,
      by_provider: [],
      ...patch,
    },
  } as UsageReport;
}

describe("总览运行时摘要卡", () => {
  it("卡片标题纯文字；全部在线时在线率用 success，底部三格类别图标与占比、缓存口径", () => {
    const html = renderToStaticMarkup(<RuntimeFleetCard u={fleetReport()} />);
    expect(html).not.toContain("lucide-server");
    expect(html).toContain("lucide-hard-drive");
    expect(html).toContain("lucide-cloud");
    expect(html).not.toContain("lucide-globe");
    expect(html).toContain("lucide-gauge");
    expect(html).toContain("text-brand");
    expect(html).toContain("全部工作区");
    expect(html).toContain('aria-label="在线 4 台，离线 0 台"');
    expect(html).toContain("text-success");
    expect(html).toContain("100%");
    expect(html).not.toContain("text-destructive");
    expect(html).toContain("占 75%");
    expect(html).toContain("占 25%");
    expect(html).not.toContain("占 0%");
    expect(html).toContain("云端");
    expect(html).toContain("近 30 天");
    expect(html).not.toContain("已合并登记");
    expect(html.match(/rounded-xl bg-muted\/60/g)).toHaveLength(3);
  });

  it("部分离线用 warning，展示合并登记并展示云端占比", () => {
    const html = renderToStaticMarkup(
      <RuntimeFleetCard u={fleetReport({ total: 4, registrations: 6, online: 2, offline: 2, local: 2, cloud_service: 1, cloud: 1 })} />,
    );
    expect(html).toContain("text-warning-strong");
    expect(html).toContain("50%");
    expect(html).toContain("云端");
    expect(html).toContain("全部工作区 · 已合并登记");
    expect(html).toContain("width:50%");
  });

  it("全部离线用 destructive，进度条不再画在线段", () => {
    const html = renderToStaticMarkup(
      <RuntimeFleetCard u={fleetReport({ total: 3, registrations: 3, online: 0, offline: 3, local: 2, cloud_service: 1 })} />,
    );
    expect(html).toContain("text-destructive");
    expect(html).toContain('aria-label="在线 0 台，离线 3 台"');
    expect(html).not.toContain("bg-success transition");
  });

  it("缓存命中缺失（-1）显示 —，说明仍是所选时间范围", () => {
    const html = renderToStaticMarkup(<RuntimeFleetCard u={fleetReport({ cache_hit_rate: -1 }, 7)} />);
    expect(html).toContain("缓存命中");
    expect(html).toContain("—");
    expect(html).toContain("近 7 天");
  });

  it("没有运行时不画空进度条，只给一行说明与占位", () => {
    const html = renderToStaticMarkup(
      <RuntimeFleetCard
        u={fleetReport({ total: 0, registrations: 0, online: 0, offline: 0, local: 0, cloud_service: 0, cloud: 0, cache_hit_rate: 0 })}
      />,
    );
    expect(html).toContain("尚无运行时登记");
    expect(html).not.toContain('role="img"');
    expect(html).toContain("—");
  });
});

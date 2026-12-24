import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { RankRow, RuntimeFleetCard } from "./stats";
import type { NamedUsage, UsageReport } from "../lib/types";

const row: NamedUsage = {
  id: "a-1",
  name: "示例智能体",
  workspace: "示例工作区 A",
  total_tokens: 1_800_000_000,
  cost_usd: 107.64,
  run_seconds: 3960,
  tasks: 85,
  cancelled_tasks: 2,
  failed_tasks: 9,
};

describe("排行榜行", () => {
  const html = renderToStaticMarkup(<RankRow row={row} metric="tokens" max={1_800_000_000} />);

  it("列宽照 Multica 统计榜：名称 1.6fr / 条 1fr，四个数值列定宽，不用 auto", () => {
    expect(html).not.toContain("auto]");
    const style = html.match(/grid-template-columns:[^"]+/)?.[0] ?? "";
    expect(style).toContain("minmax(10rem, 1.6fr)");
    expect(style).toContain("minmax(6rem, 1fr)");
    expect(style).toContain("5rem 5rem 5rem 4rem");
  });

  it("条在条列里（紧挨名称列），高 2px 轨道 + chart-1 填充", () => {
    expect(html).toContain("h-2 overflow-hidden rounded-full bg-muted");
    expect(html).toContain("bg-chart-1");
  });

  it("填充按占最大值的比例，当前排序的列高亮", () => {
    expect(html).toContain("width:100%");
    expect(html).toContain("text-body font-medium text-foreground");
    const zero = renderToStaticMarkup(<RankRow row={{ ...row, total_tokens: 0 }} metric="tokens" max={1_800_000_000} />);
    expect(zero).toContain("width:0%");
  });

  it("名称下方只标未上报用量，不再标失败", () => {
    expect(html).toContain("示例工作区 A");
    expect(html).not.toContain("次运行失败");
    const partial = renderToStaticMarkup(<RankRow row={{ ...row, tasks_without_usage: 3 }} metric="tokens" max={1_800_000_000} />);
    expect(partial).toContain("3 次运行未上报用量");
  });

  it("有运行没上报用量时 Token / 费用加 ≥，完全没用量写 —", () => {
    const partial = renderToStaticMarkup(<RankRow row={{ ...row, tasks_without_usage: 3 }} metric="tokens" max={1_800_000_000} />);
    expect(partial).toContain("≥1.8B");
    expect(partial).toContain("≥$107.64");
    const empty = renderToStaticMarkup(
      <RankRow row={{ ...row, total_tokens: 0, cost_usd: 0, tasks_without_usage: 2 }} metric="cost" max={1} />,
    );
    expect(empty).toContain("—");
    expect(empty).not.toContain("≥");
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
    expect(html).not.toContain("云端");
    expect(html).toContain("近 30 天");
    expect(html).not.toContain("已合并登记");
    expect(html.match(/rounded-xl bg-muted\/60/g)).toHaveLength(3);
  });

  it("部分离线用 warning，展示合并登记且不再出现云端格", () => {
    const html = renderToStaticMarkup(
      <RuntimeFleetCard u={fleetReport({ total: 4, registrations: 6, online: 2, offline: 2, local: 2, cloud_service: 1, cloud: 1 })} />,
    );
    expect(html).toContain("text-warning-strong");
    expect(html).toContain("50%");
    expect(html).not.toContain("云端");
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

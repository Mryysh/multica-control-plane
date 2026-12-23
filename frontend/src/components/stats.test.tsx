import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { RankRow } from "./stats";
import type { NamedUsage } from "../lib/types";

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

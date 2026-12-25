import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import {
  RuntimeAnalysisCard,
  compareVersions,
  daemonChartSeries,
  daemonVersionRows,
  shortToolVersion,
  snapshotDifferenceNote,
  toolVersionGroups,
  versionRows,
  versionSnapshotSummary,
} from "./runtime-versions";
import type { DaemonVersionTimeline, RuntimeList, RuntimeRow } from "../lib/types";

function runtime(version: string, status: "online" | "offline", lastSeen = "2026-12-03T00:00:00Z"): RuntimeRow {
  return {
    id: `r-${version}-${status}-${lastSeen}`,
    name: "机器",
    workspace_id: "ws-1",
    workspace: "空间",
    provider: "cursor",
    mode: "local",
    status,
    version,
    created_at: "2026-11-01T00:00:00Z",
    last_seen_at: lastSeen,
    agent_count: 1,
    total_tokens: 0,
    cost_usd: 0,
    run_seconds: 0,
    tasks: 0,
    failed_tasks: 0,
    tasks_without_usage: 0,
  };
}

// 工具版本按 provider 分组：版本号跨 provider 不可比（cursor 用日期加哈希、
// codebuddy 用 semver），混在一张表里排不出先后。
function tool(provider: string, version: string, lastSeen: string): RuntimeRow {
  return {
    ...runtime("", "offline", lastSeen),
    id: `${provider}-${version}-${lastSeen}`,
    provider,
    tool_version: version,
    created_at: "2026-08-01T00:00:00Z",
    last_seen_at: lastSeen,
  };
}

const NOW = new Date("2026-12-04T00:00:00Z").getTime();

describe("运行时版本分布", () => {
  it("空版本归到「未上报」，按台数倒序，并区分在线数", () => {
    const rows = versionRows([
      runtime("0.7.2", "online"),
      runtime("0.7.2", "offline"),
      runtime("", "online"),
      runtime("0.6.0", "online"),
    ]);
    expect(rows.map((r) => r.version)).toEqual(["0.7.2", "0.6.0", "未上报"]);
    expect(rows[0]).toEqual({ version: "0.7.2", count: 2, online: 1 });
    expect(rows[2]).toEqual({ version: "未上报", count: 1, online: 1 });
  });

  it("没有运行时就没有分布行", () => {
    expect(versionRows([])).toEqual([]);
  });
});

describe("守护进程版本", () => {
  it("按版本号从旧到新排，不按台数", () => {
    const rows = daemonVersionRows(
      [
        tool("codebuddy", "2.138.0", "2026-12-03T00:00:00Z"),
        tool("cursor", "2026.11.13", "2026-12-02T00:00:00Z"),
        tool("claude", "2.1.312", "2026-09-28T00:00:00Z"),
      ].map((r, i) => ({ ...r, version: ["0.9.0-custom.0.1.0", "0.9.0-custom.0.1.0", "0.4.15"][i] })),
      NOW,
    );
    // 0.4.15 台数少但版本旧，排前面：升级进度要落在版本轴上才看得懂。
    expect(rows.map((r) => r.version)).toEqual(["0.4.15", "0.9.0-custom.0.1.0"]);
    expect(rows[0]).toMatchObject({ count: 1, active: 0 });
    expect(rows[1]).toMatchObject({ count: 2, active: 2 });
  });

  it("版本号按数值比，不按字典序", () => {
    const rows = daemonVersionRows(
      ["0.9.0", "0.13.0", "0.5.0"].map((v, i) => ({
        ...tool("codebuddy", "2.138.0", "2026-12-03T00:00:00Z"),
        id: `v-${i}`,
        version: v,
      })),
      NOW,
    );
    // 字典序会把 0.13.0 排到 0.5.0 后面。
    expect(rows.map((r) => r.version)).toEqual(["0.5.0", "0.9.0", "0.13.0"]);
  });

  it("没上报版本的运行时归到「未上报」，排最前", () => {
    const rows = daemonVersionRows(
      [
        { ...runtime("", "online"), id: "no-version", version: "" },
        { ...runtime("0.7.2", "online"), id: "with-version" },
      ],
      NOW,
    );
    expect(rows.map((r) => r.version)).toEqual(["未上报", "0.7.2"]);
  });

  it("同一守护进程的同一供应商跨工作区登记只算一台，自定义运行时配置另算", () => {
    const shared = { ...runtime("0.13.0", "online"), daemon_id: "d-1", provider: "cursor", last_seen_at: "2026-12-03T00:00:00Z" };
    const rows = daemonVersionRows(
      [
        { ...shared, id: "ws1" },
        { ...shared, id: "ws2" },
        { ...shared, id: "ws3", provider: "claude" },
        { ...shared, id: "ws4", profile_id: "p-1" },
        { ...shared, id: "ws5", daemon_id: "d-2" },
      ],
      NOW,
    );
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ version: "0.13.0", count: 4, active: 4 });
  });

  it("重复登记版本不一致时以最近心跳的上报为准", () => {
    const rows = daemonVersionRows(
      [
        { ...runtime("0.12.0", "offline"), id: "old", daemon_id: "d-1", last_seen_at: "2026-11-01T00:00:00Z" },
        { ...runtime("0.13.0", "online"), id: "new", daemon_id: "d-1", last_seen_at: "2026-12-03T00:00:00Z" },
      ],
      NOW,
    );
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ version: "0.13.0", count: 1, active: 1 });
  });

  it("同一版本的两种上报写法（带不带 v 前缀）合并成一行", () => {
    const rows = daemonVersionRows(
      [
        { ...runtime("0.9.1-custom.0.1.0-Beta-V2", "online"), id: "a", last_seen_at: "2026-12-03T00:00:00Z" },
        { ...runtime("v0.9.1-custom.0.1.0-Beta-V2", "offline"), id: "b", last_seen_at: "2026-09-28T00:00:00Z" },
      ],
      NOW,
    );
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ count: 2, active: 1 });
  });
});

describe("版本号比较", () => {
  it("逐段按数值比，段数不同时缺的按 0 算", () => {
    expect(compareVersions("0.9.0", "0.13.0")).toBeLessThan(0);
    expect(compareVersions("0.5", "0.5.0")).toBe(0);
    expect(compareVersions("1.2.3", "1.2")).toBeGreaterThan(0);
  });

  it("custom 后缀与预发布标签按段参与比较，正式版新于预发布版", () => {
    expect(compareVersions("0.12.0-custom.0.1.0", "0.12.0-custom.0.1.1")).toBeLessThan(0);
    expect(compareVersions("0.9.1-custom.0.1.0-beta-V2", "0.9.1-custom.0.1.0")).toBeLessThan(0);
    expect(compareVersions("0.4.43-rc.2", "0.4.43-rc.10")).toBeLessThan(0);
  });

  it("custom 定制段只和 custom 段比，同上游版本下定制版更新", () => {
    expect(compareVersions("0.7.2", "0.9.0-custom.0.1.0")).toBeLessThan(0);
    expect(compareVersions("0.9.0-custom.0.1.0", "0.12.0-custom.0.1.1")).toBeLessThan(0);
    expect(compareVersions("0.9.0-custom.0.1.0", "0.9.0-custom.0.10.0")).toBeLessThan(0);
  });

  it("带提交哈希的 custom 后缀也算定制版，v 前缀不影响比较", () => {
    // 实测数据里 custom 后有接哈希的写法，没有可比数字段，但仍要排在同上游版本之后。
    expect(compareVersions("0.4.30", "0.4.30-custom-demo0000")).toBeLessThan(0);
    expect(compareVersions("0.4.15-custom-2319ec49", "0.4.26")).toBeLessThan(0);
    expect(compareVersions("0.4.30-custom-demo0000", "0.12.0-custom.0.1.4")).toBeLessThan(0);
    expect(compareVersions("v0.6.0-custom.0.2.4", "0.9.0-custom.0.1.0")).toBeLessThan(0);
    expect(compareVersions("v0.9.0", "0.9.0")).toBe(0);
  });

  it("无法解析的版本排最旧", () => {
    expect(compareVersions("未上报", "0.1.0")).toBeLessThan(0);
    expect(compareVersions("未上报", "未上报")).toBe(0);
  });
});

describe("工具版本分组", () => {
  it("按 provider 分组，近 30 天有心跳才算在用", () => {
    const groups = toolVersionGroups(
      [
        tool("codebuddy", "2.138.0", "2026-12-03T00:00:00Z"),
        tool("codebuddy", "2.138.0", "2026-12-02T00:00:00Z"),
        tool("codebuddy", "2.156.0", "2026-09-28T00:00:00Z"),
        tool("cursor", "2026.11.13-eacade1", "2026-11-21T00:00:00Z"),
      ],
      NOW,
    );
    expect(groups.map((g) => g.provider)).toEqual(["codebuddy", "cursor"]);
    const cb = groups[0];
    // 在用的版本排前面：2.138.0 两台都在用，2.156.0 已停用。
    expect(cb.versions.map((v) => v.version)).toEqual(["2.138.0", "2.156.0"]);
    expect(cb.versions[0]).toMatchObject({ count: 2, active: 2 });
    expect(cb.versions[1]).toMatchObject({ count: 1, active: 0 });
    expect(cb).toMatchObject({ total: 3, active: 2 });
  });

  it("不跨 provider 混排版本，台数多的 provider 在前", () => {
    const groups = toolVersionGroups(
      [
        tool("cursor", "2026.11.13-eacade1", "2026-12-03T00:00:00Z"),
        tool("codebuddy", "2.138.0", "2026-12-03T00:00:00Z"),
        tool("codebuddy", "2.138.0", "2026-12-03T00:00:00Z"),
      ],
      NOW,
    );
    expect(groups.map((g) => g.provider)).toEqual(["codebuddy", "cursor"]);
    expect(groups[0].versions).toHaveLength(1);
  });

  it("同一实例的重复工作区登记只计一台，工具版本取最近心跳的上报", () => {
    const groups = toolVersionGroups(
      [
        { ...tool("codebuddy", "2.156.0", "2026-11-01T00:00:00Z"), id: "a", daemon_id: "d-1" },
        { ...tool("codebuddy", "2.138.0", "2026-12-03T00:00:00Z"), id: "b", daemon_id: "d-1" },
        { ...tool("codebuddy", "2.156.0", "2026-11-01T00:00:00Z"), id: "c", daemon_id: "d-1", profile_id: "p-1" },
      ],
      NOW,
    );
    expect(groups).toHaveLength(1);
    expect(groups[0].versions).toHaveLength(2);
    expect(groups[0]).toMatchObject({ total: 2, active: 1 });
    expect(groups[0].versions[0]).toMatchObject({ version: "2.138.0", count: 1, active: 1 });
    expect(groups[0].versions[1]).toMatchObject({ version: "2.156.0", count: 1, active: 0 });
  });

  it("没上报工具版本的运行时不进任何分组", () => {
    expect(toolVersionGroups([runtime("0.7.2", "online")], NOW)).toEqual([]);
  });
});

describe("守护进程版本每日记录序列", () => {
  const timeline: DaemonVersionTimeline = {
    days: [
      {
        date: "2026-12-14",
        total: 100,
        versions: [
          { date: "2026-12-14", version: "0.12.0-custom.0.1.4", count: 5 },
          { date: "2026-12-14", version: "0.12.0-custom.0.1.3", count: 20 },
          { date: "2026-12-14", version: "0.12.0-custom.0.1.2", count: 15 },
          { date: "2026-12-14", version: "0.9.0-custom.0.1.0", count: 40 },
          { date: "2026-12-14", version: "0.4.30-custom-demo0000", count: 5 },
          { date: "2026-12-14", version: "0.17.1", count: 8 },
          { date: "2026-12-14", version: "0.14.0", count: 2 },
          { date: "2026-12-14", version: "raq-ral-1", count: 4 },
          { date: "2026-12-14", version: "未上报", count: 1 },
        ],
      },
      {
        date: "2026-12-15",
        total: 100,
        versions: [
          { date: "2026-12-15", version: "0.12.0-custom.0.1.4", count: 7 },
          { date: "2026-12-15", version: "v0.12.0-custom.0.1.4", count: 5 },
          { date: "2026-12-15", version: "0.12.0-custom.0.1.3", count: 13 },
          { date: "2026-12-15", version: "0.12.0-custom.0.1.2", count: 10 },
          { date: "2026-12-15", version: "0.9.0-custom.0.1.0", count: 35 },
          { date: "2026-12-15", version: "0.4.30-custom-demo0000", count: 5 },
          { date: "2026-12-15", version: "0.17.1", count: 10 },
          { date: "2026-12-15", version: "0.14.0", count: 5 },
          { date: "2026-12-15", version: "raq-ral-1", count: 9 },
          { date: "2026-12-15", version: "未上报", count: 1 },
        ],
      },
    ],
    versions: [],
    snapshot_days: 2,
    current: [],
  };

  it("取最新三个可比较版本，其余归入其他版本", () => {
    const series = daemonChartSeries(timeline, 7);
    expect(series.segments.map((s) => s.version)).toEqual([
      "0.17.1",
      "0.14.0",
      "0.12.0-custom.0.1.4",
      "其他版本",
    ]);
    expect(series.segments[3].color).toBe("var(--dv-cat-other)");
    // 其余 6 个：0.12.0-custom.0.1.3、0.12.0-custom.0.1.2、0.9.0-custom、0.4.30-custom-hash、raq-ral-1、未上报
    expect(series.others).toBe(6);
    expect(series.coveredDays).toBe(2);
    expect(series.firstSnapshotDate).toBe("2026-12-14");
    const last = series.rows[series.rows.length - 1];
    expect(last.date).toBe("2026-12-15");
    expect(last.total).toBe(100);
    // v 前缀写法合并到同一行。
    expect(last.v0).toBeCloseTo(10);
    expect(last.v1).toBeCloseTo(5);
    expect(last.v2).toBeCloseTo(12);
    expect(last.other).toBeCloseTo(73);
    expect(last["other_count"]).toBe(73);
    expect(last.otherVersions).toBe(6);
    // 灰色「其他版本」拆开：其余可比较版本 / 自定义·未上报
    expect(last.otherComparableCount).toBe(63);
    expect(last.otherCustomCount).toBe(10);
    expect(last.otherComparableCount + last.otherCustomCount).toBe(last["other_count"]);
  });

  it("没有定制版本时同样按最新可比较版本取前三，自定义与未上报不进图例", () => {
    const noCustom: DaemonVersionTimeline = {
      days: [
        {
          date: "2026-12-15",
          total: 100,
          versions: [
            { date: "2026-12-15", version: "0.17.1", count: 10 },
            { date: "2026-12-15", version: "0.14.3", count: 20 },
            { date: "2026-12-15", version: "0.13.0", count: 30 },
            { date: "2026-12-15", version: "0.4.8", count: 20 },
            { date: "2026-12-15", version: "raq-ral-1", count: 15 },
            { date: "2026-12-15", version: "未上报", count: 5 },
          ],
        },
      ],
      versions: [],
      snapshot_days: 1,
      current: [],
    };
    const series = daemonChartSeries(noCustom, 7);
    expect(series.segments.map((s) => s.version)).toEqual(["0.17.1", "0.14.3", "0.13.0", "其他版本"]);
    expect(series.others).toBe(3);
    const row = series.rows[series.rows.length - 1];
    expect(row.v0).toBeCloseTo(10);
    expect(row.v1).toBeCloseTo(20);
    expect(row.v2).toBeCloseTo(30);
    expect(row["other_count"]).toBe(40);
    expect(row.otherVersions).toBe(3);
    expect(row.otherComparableCount).toBe(20);
    expect(row.otherCustomCount).toBe(20);
  });

  it("只有自定义与未上报版本时全部归入灰色其他版本", () => {
    const custom: DaemonVersionTimeline = {
      days: [
        {
          date: "2026-12-15",
          total: 10,
          versions: [
            { date: "2026-12-15", version: "raq-ral-1", count: 9 },
            { date: "2026-12-15", version: "raq-author-1", count: 1 },
          ],
        },
      ],
      versions: [],
      snapshot_days: 1,
      current: [],
    };
    const series = daemonChartSeries(custom, 7);
    expect(series.segments).toHaveLength(1);
    expect(series.segments[0]).toMatchObject({ key: "other", version: "其他版本", other: true });
    expect(series.others).toBe(2);
    const row = series.rows[series.rows.length - 1];
    expect(row.other).toBeCloseTo(100);
    expect(row["other_count"]).toBe(10);
    expect(row.otherCustomCount).toBe(10);
    expect(row.otherComparableCount).toBe(0);
    expect(row.otherVersions).toBe(2);
  });

  it("只有一个可比较版本时仍保留其他版本分段", () => {
    const one: DaemonVersionTimeline = {
      days: [
        {
          date: "2026-12-15",
          total: 10,
          versions: [
            { date: "2026-12-15", version: "0.12.0-custom.0.1.4", count: 2 },
            { date: "2026-12-15", version: "raq-ral-1", count: 8 },
          ],
        },
      ],
      versions: [],
      snapshot_days: 1,
      current: [],
    };
    const series = daemonChartSeries(one, 7);
    expect(series.segments.map((s) => s.version)).toEqual(["0.12.0-custom.0.1.4", "其他版本"]);
    expect(series.others).toBe(1);
    const row = series.rows[series.rows.length - 1];
    expect(row.v0).toBeCloseTo(20);
    expect(row["other_count"]).toBe(8);
    expect(row.otherComparableCount).toBe(0);
    expect(row.otherCustomCount).toBe(8);
  });

  it("窗口不足的日期补空槽，横轴保持连续七天", () => {
    const series = daemonChartSeries(timeline, 7);
    expect(series.rows).toHaveLength(7);
    expect(series.rows[0].date).toBe("2026-12-09");
    expect(series.rows[0].total).toBe(0);
    expect(series.rows[4].date).toBe("2026-12-13");
    expect(series.rows[5].date).toBe("2026-12-14");
    expect(series.rows[6].date).toBe("2026-12-15");
    expect(daemonChartSeries(timeline, 30).rows).toHaveLength(30);
  });

  it("没有快照时返回空序列", () => {
    const empty = daemonChartSeries({ ...timeline, days: [] }, 7);
    expect(empty.rows).toEqual([]);
    expect(empty.segments).toEqual([]);
  });

  it("窗口内只有部分快照天时，覆盖天数与起始日只算窗口内实际快照", () => {
    const sparse: DaemonVersionTimeline = {
      days: [
        { date: "2026-12-01", total: 10, versions: [{ date: "2026-12-01", version: "0.12.0-custom.0.1.4", count: 10 }] },
        { date: "2026-12-14", total: 10, versions: [{ date: "2026-12-14", version: "0.12.0-custom.0.1.4", count: 10 }] },
        { date: "2026-12-15", total: 10, versions: [{ date: "2026-12-15", version: "0.12.0-custom.0.1.4", count: 10 }] },
      ],
      versions: [],
      snapshot_days: 3,
      current: [],
    };
    const s7 = daemonChartSeries(sparse, 7);
    expect(s7.rows).toHaveLength(7);
    expect(s7.coveredDays).toBe(2);
    expect(s7.firstSnapshotDate).toBe("2026-12-14");
    const s30 = daemonChartSeries(sparse, 30);
    expect(s30.rows).toHaveLength(30);
    expect(s30.coveredDays).toBe(3);
    expect(s30.firstSnapshotDate).toBe("2026-12-01");
  });
});

describe("当前版本情况摘要", () => {
  it("按版本号选最新可比较版本，其余分类台数加起来等于总数", () => {
    const summary = versionSnapshotSummary([
      { version: "0.17.1", count: 7 },
      { version: "v0.17.1", count: 3 },
      { version: "0.17.0", count: 18 },
      { version: "0.14.3", count: 42 },
      { version: "0.12.0-custom.0.1.4", count: 18 },
      { version: "raq-ral-1", count: 9 },
      { version: "未上报", count: 1 },
    ]);
    expect(summary.total).toBe(98);
    expect(summary.latestVersion).toEqual({ version: "0.17.1", count: 10, percent: 10 });
    expect(summary.otherVersions).toBe(78);
    expect(summary.custom).toBe(10);
    expect(summary.latestVersion!.count + summary.otherVersions + summary.custom).toBe(summary.total);
  });

  it("区分最新版本、其余可比较版本与自定义 / 未上报", () => {
    const summary = versionSnapshotSummary([
      { version: "0.17.1", count: 10 },
      { version: "0.14.3", count: 20 },
      { version: "raq-ral-1", count: 5 },
      { version: "未上报", count: 5 },
    ]);
    expect(summary.total).toBe(40);
    expect(summary.latestVersion).toEqual({ version: "0.17.1", count: 10, percent: 25 });
    expect(summary.otherVersions).toBe(20);
    expect(summary.custom).toBe(10);
  });

  it("全部是自定义或未上报时不虚构最新版本", () => {
    const summary = versionSnapshotSummary([
      { version: "raq-ral-1", count: 9 },
      { version: "未上报", count: 1 },
    ]);
    expect(summary.total).toBe(10);
    expect(summary.latestVersion).toBeNull();
    expect(summary.otherVersions).toBe(0);
    expect(summary.custom).toBe(10);
  });

  it("空快照返回全 0", () => {
    expect(versionSnapshotSummary([])).toEqual({
      total: 0,
      latestVersion: null,
      otherVersions: 0,
      custom: 0,
    });
  });

  it("current 为空时可退回按运行时列表归并（仍按实例去重）", () => {
    const shared = { ...runtime("0.12.0-custom.0.1.4", "online"), daemon_id: "d-1", provider: "cursor" };
    const rows = daemonVersionRows(
      [
        { ...shared, id: "ws1", workspace_id: "ws-1" },
        { ...shared, id: "ws2", workspace_id: "ws-2" },
        { ...runtime("0.9.0-custom.0.1.0", "online"), id: "ws3", daemon_id: "d-2" },
        { ...runtime("0.17.1", "online"), id: "ws4", daemon_id: "d-3" },
      ],
      NOW,
    );
    const summary = versionSnapshotSummary(rows);
    expect(summary.total).toBe(3);
    expect(summary.latestVersion).toEqual({ version: "0.17.1", count: 1, percent: 33 });
    expect(summary.otherVersions).toBe(2);
    expect(summary.custom).toBe(0);
  });
});

describe("版本与运行分布卡：当前版本情况与加载/降级态", () => {
  const list: RuntimeList = {
    active_window_days: 30,
    summary: { total: 1, registrations: 1, online: 1, offline: 0, local: 1, cloud_service: 0, cloud: 0, active: 0 },
    items: [{ ...runtime("0.12.0-custom.0.1.4", "online"), id: "rt-1", daemon_id: "d-1" }],
  };
  const cardProps = {
    list,
    usage: null,
    days: 30,
    analysis: "version" as const,
    onAnalysisChange: () => {},
    view: "daemon" as const,
    onViewChange: () => {},
    win: "30" as const,
    onWinChange: () => {},
  };

  it("当前版本情况压进分析卡；历史未取到且加载中只让版本面板显示加载提示", () => {
    const html = renderToStaticMarkup(<RuntimeAnalysisCard {...cardProps} versions={null} loading />);
    expect(html).toContain("版本与运行分布");
    expect(html).toContain("当前版本情况");
    expect(html).toContain("最新版本");
    expect(html).toContain("正在读取版本历史…");
    expect(html).not.toContain("暂时无法读取版本历史");
    expect(html).not.toContain("查看版本趋势");
  });

  it("历史接口失败且不在加载中时保留当前版本情况并只降级版本面板", () => {
    const html = renderToStaticMarkup(<RuntimeAnalysisCard {...cardProps} versions={null} loading={false} />);
    expect(html).toContain("当前版本情况");
    expect(html).toContain("最新版本");
    expect(html).toContain("暂时无法读取版本历史，当前版本情况仍可查看。");
    expect(html).not.toContain("正在读取版本历史");
  });

  it("分析卡提供版本分布/运行时分布切换，卡片内不再出现卡中卡边框", () => {
    const html = renderToStaticMarkup(<RuntimeAnalysisCard {...cardProps} versions={null} />);
    expect(html).toContain("版本分布");
    expect(html).toContain("运行时分布");
    expect(html).toContain("rounded-2xl");
    expect(html).not.toContain("rounded-xl");
  });

  it("没有当前版本情况数据时不虚构当前版本情况行，直接显示守护进程版本空态", () => {
    const empty: RuntimeList = {
      active_window_days: 30,
      summary: { total: 0, online: 0, offline: 0, local: 0, cloud_service: 0, cloud: 0, active: 0 },
      items: [],
    };
    const html = renderToStaticMarkup(
      <RuntimeAnalysisCard {...cardProps} list={empty} versions={null} analysis="version" />,
    );
    expect(html).not.toContain("当前版本情况");
    expect(html).toContain("还没有运行时上报守护进程版本");
  });
});

describe("当前版本情况与每日记录差异说明", () => {
  const timeline: DaemonVersionTimeline = {
    days: [
      { date: "2026-12-14", total: 98, versions: [{ date: "2026-12-14", version: "0.12.0-custom.0.1.4", count: 98 }] },
      { date: "2026-12-15", total: 99, versions: [{ date: "2026-12-15", version: "0.12.0-custom.0.1.4", count: 99 }] },
    ],
    versions: [],
    snapshot_days: 2,
    current: [],
  };

  it("台数一致或没有快照时不显示差异说明", () => {
    expect(snapshotDifferenceNote(timeline, 99)).toBe("");
    expect(snapshotDifferenceNote({ ...timeline, days: [] }, 99)).toBe("");
  });

  it("台数不同时说明两个来源的统计时间不同", () => {
    const note = snapshotDifferenceNote(timeline, 100);
    expect(note).toContain("当前版本情况 100 台");
    expect(note).toContain("最近记录日 12/15 共 99 台");
    expect(note).toContain("统计时间不同");
  });
});

describe("工具版本展示清洗", () => {
  it("去掉品牌前后缀与换行，保留版本号本身", () => {
    expect(shortToolVersion("2.1.221 (Claude Code)")).toBe("2.1.221");
    expect(shortToolVersion("codex-cli 0.154.0")).toBe("0.154.0");
    expect(shortToolVersion("Hermes Agent v0.18.0 (2026.7.1) · upstream demo0000")).toBe("v0.18.0");
    expect(shortToolVersion("\n  QwenPaw, version 2.2.2 \n")).toBe("QwenPaw, version 2.2.2");
  });

  it("CLI banner 的框线装饰不会原样显示成版本号", () => {
    const banner = "╭─────────────────────── Hermes Agent v0.7.0 (2026.4.3) ───────────────────────╮";
    expect(shortToolVersion(banner)).toBe("v0.7.0");
  });
});

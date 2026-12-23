import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import {
  StatusTag,
  compareVersions,
  daemonChartSeries,
  daemonVersionRows,
  runtimeDeployHint,
  shortToolVersion,
  toolVersionGroups,
  versionRows,
} from "./ops";
import type { DaemonVersionTimeline, RuntimeRow } from "../lib/types";

function runtime(version: string, status: "online" | "offline"): RuntimeRow {
  return {
    id: `r-${version}-${status}`,
    name: "机器",
    workspace_id: "ws-1",
    workspace: "空间",
    provider: "cursor",
    mode: "local",
    status,
    version,
    created_at: "2026-11-01T00:00:00Z",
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
    ...runtime("", "offline"),
    id: `${provider}-${version}-${lastSeen}`,
    provider,
    tool_version: version,
    created_at: "2026-08-01T00:00:00Z",
    last_seen_at: lastSeen,
  };
}

const NOW = new Date("2026-12-04T00:00:00Z").getTime();

describe("运维状态标签", () => {
  it("四档都有中文文案，不用英文状态词", () => {
    const html = ["ok", "warn", "bad", "unknown"]
      .map((s) => renderToStaticMarkup(<StatusTag status={s} />))
      .join("");
    for (const label of ["正常", "关注", "异常", "未知"]) {
      expect(html).toContain(label);
    }
    expect(html).not.toContain(">ok<");
  });

  it("异常用 destructive，未知用 muted，不和正常同色", () => {
    expect(renderToStaticMarkup(<StatusTag status="bad" />)).toContain("text-destructive");
    expect(renderToStaticMarkup(<StatusTag status="unknown" />)).toContain("bg-muted");
    expect(renderToStaticMarkup(<StatusTag status="ok" />)).toContain("text-success");
  });
});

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

  it("custom 定制段只和 custom 段比，同上游版本下定制构建更新", () => {
    expect(compareVersions("0.7.2", "0.9.0-custom.0.1.0")).toBeLessThan(0);
    expect(compareVersions("0.9.0-custom.0.1.0", "0.12.0-custom.0.1.1")).toBeLessThan(0);
    expect(compareVersions("0.9.0-custom.0.1.0", "0.9.0-custom.0.10.0")).toBeLessThan(0);
  });

  it("带提交哈希的 custom 后缀也算定制构建，v 前缀不影响比较", () => {
    // custom 后有接哈希的写法没有可比数字段，但仍要排在同上游版本之后。
    expect(compareVersions("0.4.30", "0.4.30-custom-demo0000")).toBeLessThan(0);
    expect(compareVersions("0.4.15-custom-2319ec49", "0.4.26")).toBeLessThan(0);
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

describe("守护进程版本堆叠序列", () => {
  const timeline: DaemonVersionTimeline = {
    days: [
      {
        date: "2026-12-14",
        total: 100,
        versions: [
          { date: "2026-12-14", version: "0.9.0-custom.0.1.0", count: 50 },
          { date: "2026-12-14", version: "0.9.1-custom.0.1.0-Beta-V2", count: 30 },
          { date: "2026-12-14", version: "0.12.0-custom.0.1.2", count: 15 },
          { date: "2026-12-14", version: "0.14.0", count: 5 },
        ],
      },
      {
        date: "2026-12-15",
        total: 100,
        versions: [
          { date: "2026-12-15", version: "0.9.0-custom.0.1.0", count: 60 },
          { date: "2026-12-15", version: "0.9.1-custom.0.1.0-Beta-V2", count: 25 },
          { date: "2026-12-15", version: "0.12.0-custom.0.1.2", count: 10 },
          { date: "2026-12-15", version: "0.14.0", count: 5 },
        ],
      },
    ],
    versions: ["0.9.0-custom.0.1.0", "0.9.1-custom.0.1.0-Beta-V2", "0.12.0-custom.0.1.2", "0.14.0"],
    snapshot_days: 2,
    current: [],
  };

  it("按版本号新旧取最新三版，其余归入灰色更早版本", () => {
    const series = daemonChartSeries(timeline, 7);
    expect(series.segments.map((s) => s.version)).toEqual([
      "0.14.0",
      "0.12.0-custom.0.1.2",
      "0.9.0-custom.0.1.0",
      "更早版本",
    ]);
    expect(series.segments[3].color).toBe("var(--dv-cat-other)");
    expect(series.others).toBe(1);
    expect(series.coveredDays).toBe(2);
    expect(series.firstSnapshotDate).toBe("2026-12-14");
    const last = series.rows[series.rows.length - 1];
    expect(last.date).toBe("2026-12-15");
    expect(last.total).toBe(100);
    // 最新版哪怕只有 5 台也单独占一色（不按台数藏进其他）。
    expect(last.v0).toBeCloseTo(5);
    expect(last.v1).toBeCloseTo(10);
    expect(last.v2).toBeCloseTo(60);
    expect(last.other).toBeCloseTo(25);
    expect(last["other_count"]).toBe(25);
    expect(last.otherVersions).toBe(1);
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

describe("运行时部署构成文案", () => {
  it("云服务单独统计，不能漏掉只写本地与云端", () => {
    expect(runtimeDeployHint({ local: 588, cloud_service: 248, cloud: 0 })).toBe("588 本地 · 248 云服务");
    expect(runtimeDeployHint({ local: 588, cloud_service: 0, cloud: 12 })).toBe("588 本地 · 12 云端");
  });
});

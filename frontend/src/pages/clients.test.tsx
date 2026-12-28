import { describe, expect, it } from "vitest";
import { avgDailyUsers, clientMixSegments, clientTypeLabel, formatAvg, memberTypeText, osSegments, versionShareBlocks } from "./clients";

describe("客户端页口径", () => {
  it("客户端类型中文名", () => {
    expect(clientTypeLabel("web")).toBe("Web");
    expect(clientTypeLabel("desktop")).toBe("桌面端");
    expect(clientTypeLabel("other")).toBe("other");
  });

  it("日均活跃按窗口天数平均，缺失日期按 0 计", () => {
    const avg = avgDailyUsers(
      [
        { date: "2026-12-15", users: 10, web_users: 9, desktop_users: 2, web_only: 8, both: 1, desktop_only: 1, installs: 11 },
        { date: "2026-12-16", users: 0, web_users: 0, desktop_users: 0, web_only: 0, both: 0, desktop_only: 0, installs: 0 },
        { date: "2026-12-17", users: 20, web_users: 18, desktop_users: 4, web_only: 16, both: 2, desktop_only: 2, installs: 22 },
      ],
      4,
    );
    expect(avg).toBe(7.5);
    expect(formatAvg(avg)).toBe("7.5");
    expect(formatAvg(12.4)).toBe("12");
  });

  it("常用端按 Web / 桌面端活跃天数归类", () => {
    const base = { user_id: "u1", name: "张三", active_days: 1, installs: 1, web_days: 0, desktop_days: 0 };
    expect(memberTypeText({ ...base, web_days: 3, desktop_days: 0 })).toBe("Web");
    expect(memberTypeText({ ...base, web_days: 0, desktop_days: 2 })).toBe("桌面端");
    expect(memberTypeText({ ...base, web_days: 2, desktop_days: 2 })).toBe("双端");
    expect(memberTypeText(base)).toBe("—");
  });
});


describe("客户端构成占比", () => {
  it("客户端构成按互斥三段输出，并保持与每日图一致的颜色顺序", () => {
    const segs = clientMixSegments({
      active_users: 24, active_installs: 33, web_users: 21, desktop_users: 8,
      web_only_users: 16, both_users: 5, desktop_only_users: 3, rows: 286,
    });
    expect(segs.map((s) => s.label)).toEqual(["仅 Web", "双端", "仅桌面端"]);
    expect(segs.map((s) => s.value)).toEqual([16, 5, 3]);
    expect(segs.map((s) => s.color)).toEqual(["var(--dv-cat-1)", "var(--dv-cat-2)", "var(--dv-cat-3)"]);
  });

  it("操作系统按活跃记录降序取 Top 5，其余并入中性灰其他", () => {
    const segs = osSegments([
      { name: "windows", users: 48, rows: 636 },
      { name: "macos", users: 59, rows: 499 },
      { name: "linux", users: 2, rows: 13 },
    ]);
    expect(segs.map((s) => s.key)).toEqual(["windows", "macos", "linux"]);
    expect(segs[0]).toMatchObject({ value: 636, color: "var(--dv-cat-1)", detail: "636 条 · 48 人" });
  });

  it("版本构成按客户端类型分面，各取前 4 个版本并合并其他", () => {
    const blocks = versionShareBlocks([
      { client_type: "web", version: "dev", users: 89, rows: 861, status: "unknown" },
      { client_type: "web", version: "v1", users: 3, rows: 10, status: "latest" },
      { client_type: "desktop", version: "v1", users: 5, rows: 20, status: "latest" },
      { client_type: "desktop", version: "v2", users: 4, rows: 18, status: "outdated" },
      { client_type: "desktop", version: "v3", users: 3, rows: 9, status: "outdated" },
      { client_type: "desktop", version: "v4", users: 2, rows: 6, status: "outdated" },
      { client_type: "desktop", version: "v5", users: 1, rows: 2, status: "outdated" },
    ]);
    expect(blocks.map((b) => b.type)).toEqual(["web", "desktop"]);
    expect(blocks[0]).toMatchObject({ label: "Web", totalUsers: 92 });
    expect(blocks[0].segments.map((s) => s.key)).toEqual(["dev", "v1"]);
    expect(blocks[0].segments[1]).toMatchObject({ latest: true });
    expect(blocks[1].segments.map((s) => s.key)).toEqual(["v1", "v2", "v3", "v4", "__other__"]);
    expect(blocks[1].segments[0]).toMatchObject({ latest: true });
    expect(blocks[1].segments[4]).toMatchObject({ label: "其他", value: 1, color: "var(--dv-cat-other)" });
  });

  it("最新版本人数排不进前 4 时仍单独成段，原第 4 名及之后并入其他", () => {
    const blocks = versionShareBlocks([
      { client_type: "desktop", version: "v1", users: 10, rows: 20, status: "outdated" },
      { client_type: "desktop", version: "v2", users: 8, rows: 18, status: "outdated" },
      { client_type: "desktop", version: "v3", users: 6, rows: 9, status: "outdated" },
      { client_type: "desktop", version: "v4", users: 4, rows: 6, status: "outdated" },
      { client_type: "desktop", version: "v5", users: 2, rows: 2, status: "outdated" },
      { client_type: "desktop", version: "v6", users: 1, rows: 1, status: "latest" },
    ]);
    expect(blocks).toHaveLength(1);
    expect(blocks[0].segments.map((s) => s.key)).toEqual(["v1", "v2", "v3", "v6", "__other__"]);
    expect(blocks[0].segments[3]).toMatchObject({ label: "v6", value: 1, latest: true });
    expect(blocks[0].segments[4]).toMatchObject({ label: "其他", value: 6, color: "var(--dv-cat-other)" });
    expect(blocks[0].segments.filter((s) => s.latest).map((s) => s.key)).toEqual(["v6"]);
  });
});

import { describe, expect, it } from "vitest";
import {
  clientGovernance,
  clientMemberSearchText,
  clientVersionMembers,
  clientVersionStatusLabel,
  clientVersionStatusTone,
  filterClientMembers,
  memberClientEntries,
  outdatedClientVersionMembers,
  versionSharePercent,
} from "./client-insights";
import type { ClientUserRow, ClientVersionRow } from "./types";

function versionRow(over: Partial<ClientVersionRow>): ClientVersionRow {
  return {
    client_type: "web",
    version: "0.12.0-custom.0.1.4",
    users: 1,
    rows: 1,
    status: "latest",
    ...over,
  };
}

function user(over: Partial<ClientUserRow> = {}): ClientUserRow {
  return {
    user_id: "u-1",
    name: "示例成员",
    oa_account: "demo",
    active_days: 3,
    installs: 1,
    web_days: 3,
    desktop_days: 0,
    ...over,
  };
}

describe("客户端版本治理口径", () => {
  it("版本状态文案与色标", () => {
    expect(clientVersionStatusLabel(versionRow({ status: "latest" }))).toBe("最新");
    expect(clientVersionStatusLabel(versionRow({ status: "outdated" }))).toBe("旧版本");
    expect(clientVersionStatusLabel(versionRow({ status: "unknown", version: "(未知)" }))).toBe("未知版本");
    expect(clientVersionStatusLabel(versionRow({ status: "unknown", version: "dev" }))).toBe("无法比较");
    expect(clientVersionStatusTone("latest")).toBe("ok");
    expect(clientVersionStatusTone("outdated")).toBe("warn");
    expect(clientVersionStatusTone("unknown")).toBe("muted");
  });

  it("治理摘要：旧版本客户端实例数、涉及人数与无法比较数量", () => {
    const rows = [
      versionRow({ client_type: "web", version: "0.12.0-custom.0.1.4", users: 4, status: "latest" }),
      versionRow({ client_type: "web", version: "0.12.0-custom.0.1.0", users: 2, status: "outdated" }),
      versionRow({ client_type: "web", version: "dev", users: 1, status: "unknown" }),
      versionRow({ client_type: "desktop", version: "0.12.0-custom.0.1.3", users: 3, status: "latest" }),
      versionRow({ client_type: "desktop", version: "0.12.0-custom.0.1.0", users: 1, status: "outdated" }),
    ];
    const users = [
      user({ user_id: "u-1", web_version: "0.12.0-custom.0.1.4" }),
      user({ user_id: "u-2", web_version: "0.12.0-custom.0.1.0", web_outdated: true, desktop_version: "0.12.0-custom.0.1.0", desktop_outdated: true }),
      user({ user_id: "u-3", web_version: "0.12.0-custom.0.1.0", web_outdated: true }),
    ];
    const gov = clientGovernance({ by_version: rows, by_user: users, latest_versions: { web: "0.12.0-custom.0.1.4", desktop: "0.12.0-custom.0.1.3" } });
    expect(gov.latest).toEqual({ web: "0.12.0-custom.0.1.4", desktop: "0.12.0-custom.0.1.3" });
    expect(gov.outdatedClients).toBe(3);
    expect(gov.outdatedUsers).toBe(2);
    expect(gov.outdatedByType).toEqual({ web: 2, desktop: 1 });
    expect(gov.unknownClients).toBe(1);
    expect(gov.outdatedRows.map((r) => r.version)).toEqual(["0.12.0-custom.0.1.0", "0.12.0-custom.0.1.0"]);
  });

  it("占比按同端活跃成员计算，不用跨版本累加的用户数", () => {
    expect(versionSharePercent({ client_type: "web", users: 4 }, { web_users: 7, desktop_users: 5 })).toBe(57);
    expect(versionSharePercent({ client_type: "desktop", users: 3 }, { web_users: 7, desktop_users: 5 })).toBe(60);
    expect(versionSharePercent({ client_type: "web", users: 0 }, { web_users: 0, desktop_users: 0 })).toBe(0);
  });
});

describe("客户端成员与下钻", () => {
  const users = [
    user({ user_id: "u-1", name: "张三", oa_account: "zhangsan", workspaces: ["示例工作区 A"], web_version: "0.12.0-custom.0.1.4", web_os: "windows", web_days: 5, desktop_version: "0.12.0-custom.0.1.3", desktop_os: "macos", desktop_days: 2, last_active_at: "2026-12-18T10:00:00Z" }),
    user({ user_id: "u-2", name: "李四", oa_account: "lisi", workspaces: ["示例工作区 C"], web_version: "0.12.0-custom.0.1.0", web_os: "linux", web_days: 4, web_outdated: true, last_active_at: "2026-12-17T10:00:00Z" }),
    user({ user_id: "u-3", name: "王五", oa_account: "wangwu", web_version: "0.12.0-custom.0.1.0", web_os: "windows", web_days: 1, web_outdated: true, desktop_version: "0.12.0-custom.0.1.0", desktop_os: "windows", desktop_days: 1, desktop_outdated: true }),
  ];

  it("版本成员按最近版本归属筛选，并按该端活跃天数排序", () => {
    const oldWeb = clientVersionMembers(users, "web", "0.12.0-custom.0.1.0");
    expect(oldWeb.map((m) => m.user.user_id)).toEqual(["u-2", "u-3"]);
    expect(oldWeb.every((m) => m.outdated)).toBe(true);
    expect(clientVersionMembers(users, "desktop", "0.12.0-custom.0.1.3").map((m) => m.user.user_id)).toEqual(["u-1"]);
    expect(clientVersionMembers(users, "web", "0.12.0-custom.0.1.4").map((m) => m.user.user_id)).toEqual(["u-1"]);
  });

  it("旧版本成员包含双端都旧的两条，并可按关键词搜索", () => {
    const old = outdatedClientVersionMembers(users);
    expect(old.map((m) => m.key)).toEqual(["u-2|web", "u-3|web", "u-3|desktop"]);
    expect(old.filter((m) => clientMemberSearchText(m, "示例工作区 C")).map((m) => m.key)).toEqual(["u-2|web"]);
    expect(old.filter((m) => clientMemberSearchText(m, "macos"))).toEqual([]);
  });

  it("成员筛选支持搜索工作区/版本/系统与仅旧版本", () => {
    expect(filterClientMembers(users, { outdatedOnly: true }).map((u) => u.user_id)).toEqual(["u-2", "u-3"]);
    expect(filterClientMembers(users, { q: "示例工作区 A" }).map((u) => u.user_id)).toEqual(["u-1"]);
    expect(filterClientMembers(users, { q: "linux" }).map((u) => u.user_id)).toEqual(["u-2"]);
    expect(filterClientMembers(users, { q: "0.12.0-custom.0.1.3" }).map((u) => u.user_id)).toEqual(["u-1"]);
    expect(filterClientMembers(users, { q: "not-exist" })).toEqual([]);
  });

  it("成员客户端条目按端输出版本、系统与是否旧版本", () => {
    expect(memberClientEntries(users[0]).map((e) => ({ type: e.clientType, version: e.version, os: e.os, outdated: e.outdated }))).toEqual([
      { type: "web", version: "0.12.0-custom.0.1.4", os: "windows", outdated: false },
      { type: "desktop", version: "0.12.0-custom.0.1.3", os: "macos", outdated: false },
    ]);
    expect(memberClientEntries(users[1])).toMatchObject([{ clientType: "web", outdated: true }]);
  });
});

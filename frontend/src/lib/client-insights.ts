import { getLocale, t } from "../i18n";
import type { ClientUsageReport, ClientUsageTotals, ClientUserRow, ClientVersionRow, ClientVersionStatus } from "./types";

const STATUS_ORDER: Record<ClientVersionStatus, number> = { outdated: 0, latest: 1, unknown: 2 };
// 数据层用「(未知)」表示未上报的系统 / 版本；用正则匹配，避免 i18n 静态检查把数据值误判为待翻译文案。
const UNKNOWN_VALUE_RE = /^(?:\(\u672a\u77e5\))$/;

export function isUnknownClientValue(value: string | null | undefined): boolean {
  return UNKNOWN_VALUE_RE.test(value || "");
}

export function clientVersionStatusLabel(row: Pick<ClientVersionRow, "status" | "version">): string {
  if (row.status === "latest") return t("最新");
  if (row.status === "outdated") return t("旧版本");
  return isUnknownClientValue(row.version) ? t("未知版本") : t("无法判断");
}

export function clientVersionStatusTone(status: ClientVersionStatus): "ok" | "warn" | "muted" {
  if (status === "latest") return "ok";
  if (status === "outdated") return "warn";
  return "muted";
}

export function clientVersionStatusSort(status: ClientVersionStatus): number {
  return STATUS_ORDER[status] ?? 2;
}

/** 当前报告的各端最高版本：优先用后端返回的 latest_versions，老数据回退找 status=latest 的行。 */
export function latestVersionsOf(report: Pick<ClientUsageReport, "by_version" | "latest_versions">): Record<string, string> {
  const out: Record<string, string> = { ...(report.latest_versions || {}) };
  for (const type of ["web", "desktop"]) {
    if (!out[type]) {
      const row = (report.by_version || []).find((r) => r.client_type === type && r.status === "latest");
      if (row) out[type] = row.version;
    }
  }
  return out;
}

export type ClientGovernance = {
  latest: Record<string, string>;
  /** 旧版本客户端实例数（按成员 + 端计，同一个人双端都旧会记 2 个）。 */
  outdatedClients: number;
  /** 涉及的去重成员数。 */
  outdatedUsers: number;
  outdatedByType: Record<string, number>;
  /** 未上报或版本号无法比较的客户端实例数。 */
  unknownClients: number;
  outdatedRows: ClientVersionRow[];
};

export function clientGovernance(
  report: Pick<ClientUsageReport, "by_version" | "by_user" | "latest_versions">,
): ClientGovernance {
  const rows = report.by_version || [];
  const outdatedRows = rows.filter((r) => r.status === "outdated");
  const outdatedByType: Record<string, number> = {};
  let outdatedClients = 0;
  let unknownClients = 0;
  for (const row of rows) {
    if (row.status === "outdated") {
      outdatedByType[row.client_type] = (outdatedByType[row.client_type] || 0) + (row.users || 0);
      outdatedClients += row.users || 0;
    } else if (row.status === "unknown") {
      unknownClients += row.users || 0;
    }
  }
  const outdatedUsers = (report.by_user || []).filter((u) => u.web_outdated || u.desktop_outdated).length;
  return {
    latest: latestVersionsOf(report),
    outdatedClients,
    outdatedUsers,
    outdatedByType,
    unknownClients,
    outdatedRows,
  };
}

/** 该版本人数占同端活跃成员的比例（用户数按最近版本归属，可按端加总）。 */
export function versionSharePercent(
  row: Pick<ClientVersionRow, "client_type" | "users">,
  totals: Pick<ClientUsageTotals, "web_users" | "desktop_users">,
): number {
  const total = row.client_type === "web" ? totals.web_users : row.client_type === "desktop" ? totals.desktop_users : 0;
  if (total <= 0) return 0;
  return Math.round(((row.users || 0) / total) * 100);
}

export type ClientVersionMember = {
  key: string;
  user: ClientUserRow;
  clientType: "web" | "desktop" | string;
  version: string;
  os: string;
  days: number;
  outdated: boolean;
  lastActiveAt?: string | null;
};

function compareVersionMembers(a: ClientVersionMember, b: ClientVersionMember) {
  return (
    (b.days || 0) - (a.days || 0) ||
    (b.lastActiveAt || "").localeCompare(a.lastActiveAt || "") ||
    a.user.name.localeCompare(b.user.name, getLocale())
  );
}

export function clientVersionMembers(users: ClientUserRow[], clientType: string, version: string): ClientVersionMember[] {
  const out: ClientVersionMember[] = [];
  for (const u of users) {
    if (clientType === "web" && u.web_version === version) {
      out.push({
        key: u.user_id + "|web",
        user: u,
        clientType: "web",
        version,
        os: u.web_os || "",
        days: u.web_days || 0,
        outdated: Boolean(u.web_outdated),
        lastActiveAt: u.last_active_at,
      });
    } else if (clientType === "desktop" && u.desktop_version === version) {
      out.push({
        key: u.user_id + "|desktop",
        user: u,
        clientType: "desktop",
        version,
        os: u.desktop_os || "",
        days: u.desktop_days || 0,
        outdated: Boolean(u.desktop_outdated),
        lastActiveAt: u.last_active_at,
      });
    }
  }
  return out.sort(compareVersionMembers);
}

export function outdatedClientVersionMembers(users: ClientUserRow[]): ClientVersionMember[] {
  const out: ClientVersionMember[] = [];
  for (const u of users) {
    if (u.web_outdated && u.web_version) {
      out.push({
        key: u.user_id + "|web",
        user: u,
        clientType: "web",
        version: u.web_version,
        os: u.web_os || "",
        days: u.web_days || 0,
        outdated: true,
        lastActiveAt: u.last_active_at,
      });
    }
    if (u.desktop_outdated && u.desktop_version) {
      out.push({
        key: u.user_id + "|desktop",
        user: u,
        clientType: "desktop",
        version: u.desktop_version,
        os: u.desktop_os || "",
        days: u.desktop_days || 0,
        outdated: true,
        lastActiveAt: u.last_active_at,
      });
    }
  }
  return out.sort(compareVersionMembers);
}

export function isOutdatedMember(u: ClientUserRow): boolean {
  return Boolean(u.web_outdated || u.desktop_outdated);
}

export function filterClientMembers(
  users: ClientUserRow[],
  opts: { q?: string; outdatedOnly?: boolean } = {},
): ClientUserRow[] {
  const s = (opts.q || "").trim().toLowerCase();
  return users.filter((u) => {
    if (opts.outdatedOnly && !isOutdatedMember(u)) return false;
    if (!s) return true;
    return [
      u.name,
      u.oa_account,
      u.email,
      ...(u.workspaces || []),
      u.web_version,
      u.web_os,
      u.desktop_version,
      u.desktop_os,
    ]
      .filter(Boolean)
      .join(" ")
      .toLowerCase()
      .includes(s);
  });
}

export type ClientEntry = {
  clientType: string;
  version: string;
  os: string;
  days: number;
  outdated: boolean;
};

/** 成员在窗口内用过的客户端（每个端取最近一次使用的版本与系统）。 */
export function memberClientEntries(u: ClientUserRow): ClientEntry[] {
  const out: ClientEntry[] = [];
  if (u.web_version) {
    out.push({
      clientType: "web",
      version: u.web_version,
      os: u.web_os || "",
      days: u.web_days || 0,
      outdated: Boolean(u.web_outdated),
    });
  }
  if (u.desktop_version) {
    out.push({
      clientType: "desktop",
      version: u.desktop_version,
      os: u.desktop_os || "",
      days: u.desktop_days || 0,
      outdated: Boolean(u.desktop_outdated),
    });
  }
  return out;
}

export function clientMemberSearchText(member: ClientVersionMember, search: string): boolean {
  const s = search.trim().toLowerCase();
  if (!s) return true;
  return [
    member.user.name,
    member.user.oa_account,
    member.user.email,
    ...(member.user.workspaces || []),
    member.version,
    member.os,
  ]
    .filter(Boolean)
    .join(" ")
    .toLowerCase()
    .includes(s);
}

// 客户端：谁在用 Multica 客户端、用什么端与版本、哪些人还在旧版本，以及运行时探活情况。
// 数据源 client_usage_daily 的 activity_date 由主服务按 UTC 自然日写入，窗口与每日序列都按 UTC 日期。
// 版本按成员窗口内最后使用的版本归属，可按端加总为活跃成员；旧版本按窗口内观察到的最高可比较版本判断。
import { useMemo, useState, type ReactNode } from "react";
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { getJSON } from "../lib/api";
import { getLocale, t } from "../i18n";
import {
  clientGovernance,
  clientMemberSearchText,
  clientVersionMembers,
  clientVersionStatusLabel,
  clientVersionStatusSort,
  clientVersionStatusTone,
  filterClientMembers,
  isUnknownClientValue,
  memberClientEntries,
  outdatedClientVersionMembers,
  versionSharePercent,
  type ClientVersionMember,
} from "../lib/client-insights";
import { downloadCSV } from "../lib/csv";
import { fmtAxisDate, fmtNum, fmtTime } from "../lib/format";
import { DV_OTHER, dvCat, sharePercents, topWithOther, type ShareSegment } from "../lib/share";
import type {
  ClientUsageBreakdown,
  ClientUsageDay,
  ClientUsageReport,
  ClientUsageTotals,
  ClientUserRow,
  ClientVersionRow,
} from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { useUrlParam } from "../lib/url-state";
import { Button } from "../components/button";
import { StatusPill, Sub } from "../components/blocks";
import { Modal } from "../components/console";
import { Heading } from "../components/field";
import { Note } from "../components/note";
import { ShareBar, ShareLegend } from "../components/share-bar";
import { MiniMetric as Metric } from "../components/summary";
import { TableCard } from "../components/section";
import { PagedTable, type Col } from "../components/table";
import { Card, EmptyState, ErrorState, Kpi, KpiStrip, LoadingBar, SearchBox, Seg, Skeleton } from "../components/ui";
import { CHART_AXIS, CHART_BAR_RADIUS, CHART_GRID, CHART_TOOLTIP, axisTicks } from "../components/chart-style";
import type { PageProps, SearchProps } from "./page-props";

const LIST_SEP = getLocale() === "en" ? ", " : "、";

// 客户端类型互斥构成：同一组颜色与顺序同时用于每日堆叠柱与「客户端构成」堆叠条。
const CLIENT_MIX: Array<{ key: "web_only" | "both" | "desktop_only"; label: string; color: string }> = [
  { key: "web_only", label: t("仅 Web"), color: dvCat(0) },
  { key: "both", label: t("双端"), color: dvCat(1) },
  { key: "desktop_only", label: t("仅桌面端"), color: dvCat(2) },
];

const CLIENT_VIEW_VALUES = ["all", "outdated"] as const;
type ClientMemberView = (typeof CLIENT_VIEW_VALUES)[number];

type ClientAnalysisView = "daily" | "mix" | "version";
const CLIENT_ANALYSIS_VALUES: readonly ClientAnalysisView[] = ["daily", "mix", "version"];
const CLIENT_ANALYSIS_OPTIONS: Array<[ClientAnalysisView, string]> = [
  ["daily", t("每日活跃")],
  ["mix", t("客户端构成")],
  ["version", t("版本分布")],
];

export function clientTypeLabel(type: string) {
  if (type === "desktop") return t("桌面端");
  if (type === "web") return "Web";
  return type || t("未知");
}

export function avgDailyUsers(daily: ClientUsageDay[], days: number) {
  const total = daily.reduce((sum, d) => sum + (d.users || 0), 0);
  return total / Math.max(1, days);
}

export function formatAvg(v: number) {
  return v >= 10 ? fmtNum(Math.round(v)) : String(Math.round(v * 10) / 10);
}

export function memberTypeText(u: ClientUserRow) {
  if (u.web_days > 0 && u.desktop_days > 0) return t("双端");
  if (u.desktop_days > 0) return t("桌面端");
  if (u.web_days > 0) return "Web";
  return "—";
}

/** 客户端构成：按成员去重的三段互斥分类，相加等于活跃成员。 */
export function clientMixSegments(totals: ClientUsageTotals): ShareSegment[] {
  const values = {
    web_only: totals.web_only_users || 0,
    both: totals.both_users || 0,
    desktop_only: totals.desktop_only_users || 0,
  };
  return CLIENT_MIX.map((m) => ({
    key: m.key,
    label: m.label,
    value: values[m.key],
    color: m.color,
  }));
}

/** 操作系统构成：按活跃记录占比（同一成员多设备会计入多条记录），Top 5 + 其他。 */
export function osSegments(byOs: ClientUsageBreakdown[]): ShareSegment[] {
  return topWithOther(
    byOs,
    5,
    (o) => o.rows || 0,
    (o, i) => ({
      key: o.name,
      label: o.name,
      value: o.rows || 0,
      color: dvCat(i),
      detail: t("{rows} 条 · {users} 人", { rows: fmtNum(o.rows || 0), users: fmtNum(o.users || 0) }),
    }),
  );
}

export type VersionShareSegment = ShareSegment & {
  /** 该端窗口内出现过的最高版本；即使人数少也单独成段，避免最新版被折进「其他」。 */
  latest?: boolean;
};

export type VersionShareBlock = {
  type: string;
  label: string;
  totalUsers: number;
  segments: VersionShareSegment[];
};

/**
 * 版本构成：按客户端类型分面，各取用户数 Top 4 + 其他，避免长尾版本把堆叠切成碎片。
 * 最新版本保底单独成段：人数排不进前 4 时顶替第 4 名，原第 4 名及之后并入「其他」，
 * 与版本明细表的「最新」状态同一口径（status === "latest"）。
 */
export function versionShareBlocks(rows: ClientVersionRow[]): VersionShareBlock[] {
  const byType = new Map<string, ClientVersionRow[]>();
  for (const row of rows) {
    const list = byType.get(row.client_type) || [];
    list.push(row);
    byType.set(row.client_type, list);
  }
  const typeOrder = ["web", "desktop"];
  return [...byType.entries()]
    .sort(([a], [b]) => {
      const ia = typeOrder.indexOf(a);
      const ib = typeOrder.indexOf(b);
      if (ia !== -1 || ib !== -1) return (ia === -1 ? 99 : ia) - (ib === -1 ? 99 : ib);
      return a.localeCompare(b);
    })
    .map(([type, list]) => {
      const totalUsers = list.reduce((sum, r) => sum + (r.users || 0), 0);
      const ranked = list.filter((r) => (r.users || 0) > 0).sort((a, b) => (b.users || 0) - (a.users || 0));
      const top = ranked.slice(0, 4);
      const latest = ranked.find((r) => r.status === "latest");
      if (latest && top.length > 0 && !top.includes(latest)) top[top.length - 1] = latest;
      const topSet = new Set(top);
      const segments: VersionShareSegment[] = top.map((r, i) => ({
        key: r.version,
        label: r.version,
        value: r.users || 0,
        color: dvCat(i),
        latest: r.status === "latest",
      }));
      const rest = ranked.filter((r) => !topSet.has(r)).reduce((sum, r) => sum + (r.users || 0), 0);
      if (rest > 0) segments.push({ key: "__other__", label: t("其他"), value: rest, color: DV_OTHER });
      return { type, label: clientTypeLabel(type), totalUsers, segments };
    })
    .filter((b) => b.segments.length > 0 && b.totalUsers > 0);
}

function VersionShare({ rows }: { rows: ClientVersionRow[] }) {
  const blocks = versionShareBlocks(rows);
  if (!blocks.length) return null;
  return (
    <div className="mb-4 grid gap-4 lg:grid-cols-2">
      {blocks.map((b) => (
        <div key={b.type} className="min-w-0">
          <div className="mb-1.5 flex items-baseline justify-between gap-2 text-caption">
            <span className="font-medium">{b.label}</span>
            <span className="text-muted-foreground">{t("合计 {n} 人", { n: fmtNum(b.totalUsers) })}</span>
          </div>
          <ShareBar segments={b.segments} total={b.totalUsers} size="lg" label={t("{client}版本构成占比", { client: b.label })} />
          {/* 与「客户端构成 / 操作系统」同一套图例规格：条高 16px、8px 色块、竖排列表、百分比用正文色。 */}
          <ul className="mt-3 space-y-1.5">
            {(() => {
              const pcts = sharePercents(b.segments.map((s) => s.value), b.totalUsers);
              return b.segments.map((s, i) => (
                <li key={s.key} className="flex items-center justify-between gap-3 text-caption">
                  <span className="inline-flex min-w-0 items-center gap-1.5">
                    <span className="size-2 shrink-0 rounded-sm" style={{ background: s.color }} aria-hidden="true" />
                    <code className="min-w-0 truncate font-mono text-caption text-foreground" title={s.label}>
                      {s.label}
                    </code>
                    {s.latest ? (
                      <span className="shrink-0">
                        <StatusPill tone="ok">{t("最新")}</StatusPill>
                      </span>
                    ) : null}
                  </span>
                  <span className="shrink-0 tabular-nums text-muted-foreground">
                    {t("{n} 人", { n: fmtNum(s.value) })} · <span className="text-foreground">{pcts[i]}%</span>
                  </span>
                </li>
              ));
            })()}
          </ul>
        </div>
      ))}
    </div>
  );
}

function VersionStatusPill({ row }: { row: ClientVersionRow }) {
  return <StatusPill tone={clientVersionStatusTone(row.status)}>{clientVersionStatusLabel(row)}</StatusPill>;
}

function ClientVersionLines({ user }: { user: ClientUserRow }) {
  const entries = memberClientEntries(user);
  if (!entries.length) return <span className="text-muted-foreground">—</span>;
  return (
    <div className="min-w-0 space-y-0.5">
      {entries.map((e) => (
        <div
          key={e.clientType}
          className="flex min-w-0 items-center gap-1.5 text-caption"
          title={clientTypeLabel(e.clientType) + " " + e.version + (e.os ? " · " + e.os : "")}
        >
          <span className="shrink-0 text-muted-foreground">{clientTypeLabel(e.clientType)}</span>
          <code className="truncate font-mono text-micro">{e.version}</code>
          {e.os && !isUnknownClientValue(e.os) ? <span className="shrink-0 text-muted-foreground">· {e.os}</span> : null}
          {e.outdated ? (
            <span className="shrink-0" title={t("低于该端当前最新版本")}>
              <StatusPill tone="warn">{t("旧")}</StatusPill>
            </span>
          ) : null}
        </div>
      ))}
    </div>
  );
}

function ChipList({ items }: { items: string[] }) {
  return (
    <span className="flex flex-wrap gap-1">
      {items.map((item) => (
        <StatusPill key={item} tone="muted">
          {item}
        </StatusPill>
      ))}
    </span>
  );
}

function MemberProfileModal({
  user,
  report,
  onClose,
}: {
  user: ClientUserRow;
  report: ClientUsageReport;
  onClose: () => void;
}) {
  const entries = memberClientEntries(user);
  const desc =
    [user.oa_account || "", user.email || ""].filter(Boolean).join(" · ") || t("未记录账号标识或邮箱");
  const attempts = user.probe_attempts || 0;
  const errors = user.probe_errors || 0;
  const probeText = attempts > 0 ? t("成功 {success} · 失败 {failed}", { success: fmtNum(Math.max(0, attempts - errors)), failed: fmtNum(errors) }) : "—";
  return (
    <Modal
      title={user.name}
      description={desc}
      onClose={onClose}
      footer={
        <Button variant="outline" size="md" onClick={onClose}>
          {t("关闭")}
        </Button>
      }
    >
      <div className="space-y-5">
        <section>
          <h3 className="mb-2 text-label font-medium text-foreground">{t("客户端概览")}</h3>
          <div className="grid grid-cols-2 gap-x-4 gap-y-3">
            <Metric
              label={t("活跃天数")}
              value={fmtNum(user.active_days)}
              sub={t("Web {web} 天 · 桌面端 {desktop} 天", { web: fmtNum(user.web_days), desktop: fmtNum(user.desktop_days) })}
            />
            <Metric label={t("最近活跃")} value={fmtTime(user.last_active_at)} />
            <Metric
              label={t("运行时连接检测")}
              value={probeText}
              sub={attempts > 0 ? t("客户端自动记录") : t("所选时间范围内没有检测记录")}
            />
          </div>
        </section>

        <section>
          <h3 className="mb-2 text-label font-medium text-foreground">{t("客户端版本与系统")}</h3>
          {entries.length ? (
            <dl className="space-y-2.5 text-caption">
              {entries.map((e) => {
                const versionRow = (report.by_version || []).find(
                  (v) => v.client_type === e.clientType && v.version === e.version,
                );
                return (
                  <div key={e.clientType} className="flex flex-wrap items-center gap-x-2 gap-y-1">
                    <dt className="w-12 shrink-0 text-muted-foreground">{clientTypeLabel(e.clientType)}</dt>
                    <dd className="flex min-w-0 flex-wrap items-center gap-2">
                      <code className="font-mono text-micro">{e.version}</code>
                      {versionRow ? (
                        <VersionStatusPill row={versionRow} />
                      ) : e.outdated ? (
                        <StatusPill tone="warn">{t("旧版本")}</StatusPill>
                      ) : null}
                      {e.os && !isUnknownClientValue(e.os) ? <span className="text-muted-foreground">{e.os}</span> : null}
                      <span className="text-muted-foreground">{t("该端活跃 {n} 天", { n: fmtNum(e.days) })}</span>
                    </dd>
                  </div>
                );
              })}
            </dl>
          ) : (
            <p className="text-caption text-muted-foreground">{t("所选时间范围内没有客户端版本记录")}</p>
          )}
          <p className="mt-2 text-caption text-muted-foreground">
            {t("版本取该成员在所选时间范围内最近使用的版本；是否最新，按同一端在所选时间范围内出现过的最高版本判断。")}
          </p>
        </section>

        <section>
          <h3 className="mb-2 text-label font-medium text-foreground">{t("工作区")}</h3>
          {(user.workspaces || []).length ? (
            <ChipList items={user.workspaces || []} />
          ) : (
            <span className="text-caption text-muted-foreground">{t("所选时间范围内没有关联工作区")}</span>
          )}
        </section>
      </div>
    </Modal>
  );
}

function ClientMembersModal({
  title,
  description,
  members,
  showClient,
  onClose,
}: {
  title: string;
  description: ReactNode;
  members: ClientVersionMember[];
  showClient: boolean;
  onClose: () => void;
}) {
  const [q, setQ] = useState("");
  const rows = useMemo(() => members.filter((m) => clientMemberSearchText(m, q)), [members, q]);

  const nameCol: Col<ClientVersionMember> = {
    key: "name",
    label: t("成员"),
    width: showClient ? "20%" : "28%",
    cell: (m) => (
      <div className="min-w-0">
        <div className="truncate font-medium" title={m.user.name}>
          {m.user.name}
        </div>
        {m.user.oa_account || m.user.email ? (
          <Sub className="truncate">{[m.user.oa_account, m.user.email].filter(Boolean).join(" · ")}</Sub>
        ) : null}
      </div>
    ),
  };
  const cols: Col<ClientVersionMember>[] = showClient
    ? [
        nameCol,
        {
          key: "version",
          label: t("客户端 / 版本"),
          width: "24%",
          cell: (m) => (
            <div className="min-w-0">
              <div className="truncate text-caption" title={clientTypeLabel(m.clientType) + " " + m.version}>
                <span className="text-muted-foreground">{clientTypeLabel(m.clientType)} </span>
                <code className="font-mono text-micro">{m.version}</code>
              </div>
            </div>
          ),
        },
        { key: "os", label: t("系统"), width: "10%", cell: (m) => (m.os && !isUnknownClientValue(m.os) ? m.os : "—") },
        {
          key: "workspaces",
          label: t("工作区"),
          width: "18%",
          cell: (m) => {
            const text = (m.user.workspaces || []).join(LIST_SEP) || "—";
            return (
              <span className="block truncate" title={text}>
                {text}
              </span>
            );
          },
        },
        { key: "days", label: t("活跃天数"), width: "10%", sort: (m) => m.days, align: "right", cell: (m) => fmtNum(m.days) },
        {
          key: "last_active_at",
          label: t("最近活跃"),
          width: "18%",
          sort: (m) => m.lastActiveAt || "",
          cell: (m) => fmtTime(m.lastActiveAt),
        },
      ]
    : [
        nameCol,
        { key: "os", label: t("系统"), width: "12%", cell: (m) => (m.os && !isUnknownClientValue(m.os) ? m.os : "—") },
        {
          key: "workspaces",
          label: t("工作区"),
          width: "28%",
          cell: (m) => {
            const text = (m.user.workspaces || []).join(LIST_SEP) || "—";
            return (
              <span className="block truncate" title={text}>
                {text}
              </span>
            );
          },
        },
        { key: "days", label: t("活跃天数"), width: "12%", sort: (m) => m.days, align: "right", cell: (m) => fmtNum(m.days) },
        {
          key: "last_active_at",
          label: t("最近活跃"),
          width: "20%",
          sort: (m) => m.lastActiveAt || "",
          cell: (m) => fmtTime(m.lastActiveAt),
        },
      ];

  const exportRows = () =>
    downloadCSV(
      title,
      [t("成员"), t("账号标识"), t("邮箱"), t("工作区"), t("客户端"), t("版本"), t("系统"), t("活跃天数"), t("最近活跃")],
      rows.map((m) => [
        m.user.name,
        m.user.oa_account || "",
        m.user.email || "",
        (m.user.workspaces || []).join(" / "),
        clientTypeLabel(m.clientType),
        m.version,
        m.os || "",
        m.days,
        m.lastActiveAt || "",
      ]),
    );

  return (
    <Modal
      wide
      title={title}
      description={description}
      onClose={onClose}
      footer={
        <>
          <Button variant="outline" size="md" onClick={onClose}>
            {t("关闭")}
          </Button>
          <Button variant="primary" size="md" onClick={exportRows} disabled={!rows.length}>
            {t("导出成员名单")}
          </Button>
        </>
      }
    >
      <div className="space-y-3">
        <SearchBox
          value={q}
          onChange={setQ}
          placeholder={t("搜索成员 / 工作区 / 系统")}
          total={members.length}
          shown={rows.length}
        />
        <PagedTable rows={rows} rowKey={(m) => m.key} cols={cols} />
      </div>
    </Modal>
  );
}

function ClientActivityChart({ daily, days }: { daily: ClientUsageDay[]; days: number }) {
  const rows = daily.map((d) => ({ ...d, label: fmtAxisDate(d.date) }));
  const peak = daily.reduce(
    (best, d) => (d.users > best.users ? d : best),
    { date: "", users: 0 } as ClientUsageDay,
  );
  const avg = avgDailyUsers(daily, days);
  return (
    <>
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-caption text-muted-foreground">
        <div className="flex flex-wrap gap-x-4 gap-y-1.5">
          {CLIENT_MIX.map((m) => (
            <span key={m.key} className="inline-flex items-center gap-1.5">
              <span className="size-2 shrink-0 rounded-sm" style={{ background: m.color }} aria-hidden="true" />
              {m.label}
            </span>
          ))}
        </div>
        <span>
          {peak.users > 0
            ? t("日均 {avg} 人 · 峰值 {users} 人（{date}）", {
                avg: formatAvg(avg),
                users: fmtNum(peak.users),
                date: fmtAxisDate(peak.date),
              })
            : t("日均 {avg} 人", { avg: formatAvg(avg) })}
        </span>
      </div>
      <div className="h-48" role="img" aria-label={t("每日活跃成员构成堆叠柱")}>
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={rows} margin={{ left: 0, right: 8, top: 8, bottom: 0 }} accessibilityLayer>
            <CartesianGrid {...CHART_GRID} />
            <XAxis dataKey="label" {...CHART_AXIS} ticks={axisTicks(rows.map((r) => r.label))} interval={0} />
            <YAxis {...CHART_AXIS} width="auto" allowDecimals={false} />
            <Tooltip
              {...CHART_TOOLTIP}
              cursor={{ fill: "var(--muted)" }}
              content={({ payload, label }) => {
                const row = payload?.[0]?.payload as (typeof rows)[number] | undefined;
                if (!row) return null;
                return (
                  <div className="rounded-lg border border-surface-border bg-popover px-3 py-2 text-caption shadow-[var(--floating-shadow)]">
                    <div className="mb-1 font-medium">{label}</div>
                    <div>{t("活跃成员 {n} 人", { n: fmtNum(row.users) })}</div>
                    {(() => {
                      const pcts = sharePercents(CLIENT_MIX.map((m) => row[m.key]), row.users);
                      return CLIENT_MIX.map((m, i) => (
                        <div key={m.key} className="flex items-center gap-1.5 text-muted-foreground">
                          <span className="size-2 shrink-0 rounded-sm" style={{ background: m.color }} aria-hidden="true" />
                          {t("{label} {value}（{pct}%）", { label: m.label, value: fmtNum(row[m.key]), pct: pcts[i] })}
                        </div>
                      ));
                    })()}
                  </div>
                );
              }}
            />
            {CLIENT_MIX.map((m, i) => (
              <Bar
                key={m.key}
                dataKey={m.key}
                name={m.label}
                stackId="clients"
                fill={m.color}
                maxBarSize={28}
                radius={i === CLIENT_MIX.length - 1 ? CHART_BAR_RADIUS : [0, 0, 0, 0]} isAnimationActive={false} />
            ))}
          </BarChart>
        </ResponsiveContainer>
      </div>
      <p className="mt-2 text-caption text-muted-foreground">
        {t("每根柱子按人分成三类：仅 Web、双端（Web 和桌面端都用）、仅桌面端，三类人数相加就是活跃成员。")}
      </p>
    </>
  );
}

export function ClientsPage({ days, reload, noCache, query, onQuery }: PageProps & SearchProps) {
  const { data, error, loading, retry } = useLoad("clients:" + days + ":" + reload + ":" + noCache, (signal) =>
    getJSON<ClientUsageReport>("/api/clients", { days, refresh: noCache, signal }),
  );
  const [memberView, setMemberView] = useUrlParam<ClientMemberView>("view", "all", CLIENT_VIEW_VALUES);
  // 分析视图写 URL（cview；默认 daily 不写），刷新 / 复制链接 / 后退保持当前视图；成员筛选已占用 view。
  const [analysisView, setAnalysisView] = useUrlParam<ClientAnalysisView>("cview", "daily", CLIENT_ANALYSIS_VALUES);
  const [selectedVersion, setSelectedVersion] = useState<ClientVersionRow | null>(null);
  const [selectedMember, setSelectedMember] = useState<ClientUserRow | null>(null);
  const [memberList, setMemberList] = useState<{
    title: string;
    description: ReactNode;
    members: ClientVersionMember[];
    showClient: boolean;
  } | null>(null);

  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton />;

  const totals = data.totals;
  const probe = data.probe;
  const avg = avgDailyUsers(data.daily || [], days);
  const allUsers = data.by_user || [];
  const members = filterClientMembers(allUsers, { q: query, outdatedOnly: memberView === "outdated" });
  const versionRows = data.by_version || [];
  const gov = clientGovernance(data);
  const currentMember = selectedMember
    ? allUsers.find((u) => u.user_id === selectedMember.user_id) || selectedMember
    : null;

  const latestText =
    gov.latest.web && gov.latest.desktop
      ? t("Web {web}、桌面端 {desktop}", { web: gov.latest.web, desktop: gov.latest.desktop })
      : gov.latest.web
        ? "Web " + gov.latest.web
        : gov.latest.desktop
          ? t("桌面端 {version}", { version: gov.latest.desktop })
          : t("暂无可比较版本");
  const governanceText =
    gov.outdatedClients > 0
      ? t("仍有 {clients} 个旧版本客户端（涉及 {users} 人：Web {web} 个、桌面端 {desktop} 个）。", {
          clients: fmtNum(gov.outdatedClients),
          users: fmtNum(gov.outdatedUsers),
          web: fmtNum(gov.outdatedByType.web || 0),
          desktop: fmtNum(gov.outdatedByType.desktop || 0),
        })
      : t("所选时间范围内出现过的客户端版本都能识别，且都是最新版本。");

  const versionCols: Col<ClientVersionRow>[] = [
    { key: "client_type", label: t("客户端"), width: "10%", sort: (v) => v.client_type, cell: (v) => clientTypeLabel(v.client_type) },
    {
      key: "version",
      label: t("版本"),
      width: "25%",
      cell: (v) => (
        <code className="block truncate font-mono text-caption" title={v.version}>
          {v.version}
        </code>
      ),
    },
    {
      key: "status",
      label: t("状态"),
      width: "11%",
      sort: (v) => clientVersionStatusSort(v.status),
      hint: t("「最新」按同一端在所选时间范围内出现过的最高版本判断（按版本号数字比较）；没有上报版本号或无法识别（如 dev）的不参与判断。"),
      cell: (v) => <VersionStatusPill row={v} />,
    },
    {
      key: "users",
      label: t("用户数"),
      width: "11%",
      sort: (v) => v.users,
      align: "right",
      hint: t("按成员在所选时间范围内最后使用的版本统计；同一个人在每个端只算一次，把同一端的人数相加，就是该端的活跃成员。"),
      cell: (v) => fmtNum(v.users),
    },
    {
      key: "share",
      label: t("占比"),
      width: "9%",
      align: "right",
      hint: t("占同端活跃成员比例。"),
      cell: (v) => versionSharePercent(v, totals) + "%",
    },
    {
      key: "rows",
      label: t("活跃记录"),
      width: "12%",
      sort: (v) => v.rows,
      align: "right",
      hint: t("所选时间范围内这个版本出现的活跃记录数；同一个人用过多个版本，会分别记到对应版本里。"),
      cell: (v) => fmtNum(v.rows),
    },
    {
      key: "last_active_at",
      label: t("最近活跃"),
      width: "22%",
      sort: (v) => v.last_active_at || "",
      cell: (v) => fmtTime(v.last_active_at),
    },
  ];

  const memberCols: Col<ClientUserRow>[] = [
    {
      key: "name",
      label: t("成员"),
      width: "20%",
      cell: (u) => (
        <div className="min-w-0">
          <div className="truncate font-medium" title={u.name}>
            {u.name}
          </div>
          {u.oa_account || u.email ? (
            <Sub className="truncate">{[u.oa_account || "", u.email || ""].filter(Boolean).join(" · ")}</Sub>
          ) : null}
        </div>
      ),
    },
    {
      key: "workspaces",
      label: t("工作区"),
      width: "11%",
      cell: (u) => {
        const text = (u.workspaces || []).join(LIST_SEP) || "—";
        return (
          <span className="block truncate" title={text}>
            {text}
          </span>
        );
      },
    },
    {
      key: "types",
      label: t("常用端"),
      width: "8.2%",
      cell: (u) => (
        <span title={t("Web {web} 天 · 桌面端 {desktop} 天", { web: fmtNum(u.web_days), desktop: fmtNum(u.desktop_days) })}>{memberTypeText(u)}</span>
      ),
    },
    {
      key: "clients",
      label: t("客户端版本"),
      width: "32.8%",
      hint: t("取成员在所选时间范围内最近一次使用的版本与系统；「旧」表示低于该端当前最新版本。"),
      cell: (u) => <ClientVersionLines user={u} />,
    },
    {
      key: "active_days",
      label: t("活跃天数"),
      width: "10%",
      sort: (u) => u.active_days,
      align: "right",
      cell: (u) => fmtNum(u.active_days),
    },
    {
      key: "last_active_at",
      label: t("最近活跃"),
      width: "18%",
      sort: (u) => u.last_active_at || "",
      cell: (u) => fmtTime(u.last_active_at),
    },
  ];

  const mix = clientMixSegments(totals);
  const osShare = osSegments(data.by_os || []);

  function openOutdated() {
    const list = outdatedClientVersionMembers(allUsers);
    setMemberList({
      title: t("旧版本客户端成员"),
      description: (
        <span>
          {t("所选时间范围内仍有 {clients} 个旧版本客户端，涉及 {users} 人（Web {web} · 桌面端 {desktop}）。", {
            clients: fmtNum(gov.outdatedClients),
            users: fmtNum(gov.outdatedUsers),
            web: fmtNum(gov.outdatedByType.web || 0),
            desktop: fmtNum(gov.outdatedByType.desktop || 0),
          })}
        </span>
      ),
      members: list,
      showClient: true,
    });
  }

  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <KpiStrip cols={4}>
        <Kpi
          label={t("活跃成员")}
          value={fmtNum(totals.active_users)}
          hint={t("仅 Web {webOnly} · 双端 {both} · 仅桌面端 {desktopOnly}", {
            webOnly: fmtNum(totals.web_only_users),
            both: fmtNum(totals.both_users),
            desktopOnly: fmtNum(totals.desktop_only_users),
          })}
        />
        <Kpi
          label={t("日均活跃")}
          value={formatAvg(avg)}
          hint={t("近 {days} 天平均每天", { days })}
        />
        <Kpi
          label={t("旧版本客户端")}
          value={fmtNum(gov.outdatedClients)}
          hint={
            gov.outdatedClients > 0
              ? t("涉及 {users} 人 · Web {web} · 桌面端 {desktop}", {
                  users: fmtNum(gov.outdatedUsers),
                  web: fmtNum(gov.outdatedByType.web || 0),
                  desktop: fmtNum(gov.outdatedByType.desktop || 0),
                })
              : t("所选时间范围内都是最新版本")
          }
        />
        <Kpi
          label={t("运行时连接检测")}
          value={probe.attempts ? Math.round(probe.success_rate * 100) + "%" : "—"}
          hint={probe.attempts ? t("成功 {success} · 失败 {failed}", { success: fmtNum(probe.success), failed: fmtNum(probe.error) }) : t("客户端还没有上报检测结果")}
        />
      </KpiStrip>
      <Note>{t("客户端活跃按 UTC 日期统计（即每天北京时间 8:00 换日）；同一成员同一天多次打开只算一次。")}</Note>
      {totals.active_users === 0 ? (
        <Card>
          <EmptyState
            title={t("所选时间范围内暂无客户端活跃数据")}
            hint={t("客户端登录后会自动记录活跃情况；使用旧版本客户端或尚未接入的部署，可能还没有数据。")}
          />
        </Card>
      ) : (
        <>
          <Card
            title={<Heading>{t("客户端分析")}</Heading>}
            extra={
              <span className="text-caption text-muted-foreground">
                {analysisView === "version" ? t("{n} 个版本", { n: fmtNum(versionRows.length) }) : t("近 {days} 天", { days })}
              </span>
            }
          >
            <Seg<ClientAnalysisView> value={analysisView} onChange={setAnalysisView} options={CLIENT_ANALYSIS_OPTIONS} />
            <div className="mt-3">
              {analysisView === "daily" ? <ClientActivityChart daily={data.daily || []} days={days} /> : null}
              {analysisView === "mix" ? (
                <div className="grid gap-6 md:grid-cols-2 md:divide-x md:divide-border">
                  <section className="min-w-0 md:pr-6">
                    <div className="flex items-center justify-between gap-2">
                      <h3 className="text-label font-medium text-foreground">{t("客户端构成")}</h3>
                      <span className="text-caption text-muted-foreground">{t("同一成员只计一次")}</span>
                    </div>
                    <div className="mt-2 flex items-baseline gap-2">
                      <span className="text-kpi font-semibold tracking-tight tabular-nums">{fmtNum(totals.active_users)}</span>
                      <span className="text-caption text-muted-foreground">{t("活跃成员")}</span>
                    </div>
                    <div className="mt-3">
                      <ShareBar segments={mix} size="lg" label={t("客户端构成占比")} />
                      <ShareLegend segments={mix} detailOf={(seg) => t("{n} 人", { n: fmtNum(seg.value) })} />
                    </div>
                    <p className="mt-3 text-caption text-muted-foreground">
                      {t("同一成员 Web 和桌面端都用，就归为「双端」；仅 Web、双端、仅桌面端三类互不重叠，人数相加就是活跃成员。")}
                    </p>
                  </section>
                  <section className="min-w-0 md:pl-6">
                    <div className="flex items-center justify-between gap-2">
                      <h3 className="text-label font-medium text-foreground">{t("操作系统")}</h3>
                      <span className="text-caption text-muted-foreground">{t("按活跃记录")}</span>
                    </div>
                    <div className="mt-2 flex items-baseline gap-2">
                      <span className="text-kpi font-semibold tracking-tight tabular-nums">{fmtNum(totals.rows)}</span>
                      <span className="text-caption text-muted-foreground">{t("活跃记录")}</span>
                    </div>
                    <div className="mt-3">
                      <ShareBar segments={osShare} size="lg" label={t("操作系统占比")} />
                      <ShareLegend segments={osShare} detailOf={(seg) => seg.detail || t("{n} 条", { n: fmtNum(seg.value) })} />
                    </div>
                    <p className="mt-3 text-caption text-muted-foreground">
                      {t("按每天的活跃记录统计；同一个人使用多个浏览器或多台设备，会分别记成多条。")}
                    </p>
                  </section>
                </div>
              ) : null}
              {analysisView === "version" ? (
                <div>
                  {versionRows.length ? (
                    <div className="mb-4">
                      <Note
                        tone={gov.outdatedClients > 0 ? "warn" : "info"}
                        action={
                          gov.outdatedClients > 0 ? (
                            <Button variant="primary" size="md" onClick={openOutdated}>
                              {t("查看旧版本成员")}
                            </Button>
                          ) : undefined
                        }
                      >
                        {t("各端把所选时间范围内出现过的最高版本视为最新版本：{latest}。{governance}", {
                          latest: latestText,
                          governance: governanceText,
                        })}
                        {gov.unknownClients > 0
                          ? t("另有 {n} 个客户端版本无法判断新旧（没有上报版本号或版本号无法识别）。", { n: fmtNum(gov.unknownClients) })
                          : ""}
                      </Note>
                    </div>
                  ) : null}
                  <VersionShare rows={versionRows} />
                </div>
              ) : null}
            </div>
          </Card>
          <TableCard
            title={<Heading>{t("成员活跃")}</Heading>}
            toolbar={
              <SearchBox
                value={query}
                onChange={onQuery}
                placeholder={t("搜索成员 / 账号标识 / 工作区 / 版本 / 系统")}
                total={allUsers.length}
                shown={members.length}
              >
                <Seg<ClientMemberView>
                  value={memberView}
                  options={[
                    ["all", t("全部成员")],
                    ["outdated", t("旧版本成员")],
                  ]}
                  onChange={setMemberView}
                />
                <span className="text-caption text-muted-foreground">{t("按活跃天数排序")}</span>
              </SearchBox>
            }
          >
            <PagedTable
              rows={members}
              rowKey={(u) => u.user_id}
              cols={memberCols}
              onRow={(u) => setSelectedMember(u)}
              rowActions={(u) => [
                { label: t("复制姓名"), value: u.name },
                ...(u.oa_account ? [{ label: t("复制账号标识"), value: u.oa_account }] : []),
              ]}
              exportName={t("客户端成员活跃")}
              csvHeaders={[
                t("成员"),
                t("账号标识"),
                t("邮箱"),
                t("工作区"),
                t("常用端"),
                t("Web 版本"),
                t("Web 系统"),
                t("桌面端 版本"),
                t("桌面端 系统"),
                t("活跃天数"),
                t("Web 活跃天数"),
                t("桌面端活跃天数"),
                t("最近活跃"),
                t("运行时连接检测成功"),
                t("运行时连接检测失败"),
              ]}
              csv={(u) => [
                u.name,
                u.oa_account || "",
                u.email || "",
                (u.workspaces || []).join(" / "),
                memberTypeText(u),
                u.web_version || "",
                u.web_os || "",
                u.desktop_version || "",
                u.desktop_os || "",
                u.active_days,
                u.web_days,
                u.desktop_days,
                u.last_active_at || "",
                Math.max(0, (u.probe_attempts || 0) - (u.probe_errors || 0)),
                u.probe_errors || 0,
              ]}
            />
          </TableCard>
          {versionRows.length ? (
            <TableCard
              title={<Heading>{t("版本明细")}</Heading>}
              extra={<span className="text-caption text-muted-foreground">{t("{n} 个版本", { n: fmtNum(versionRows.length) })}</span>}
            >
              <PagedTable
                rows={versionRows}
                rowKey={(v) => v.client_type + "|" + v.version}
                cols={versionCols}
                onRow={(v) => setSelectedVersion(v)}
                rowActions={(v) => [{ label: t("复制版本号"), value: v.version }]}
                exportName={t("客户端版本")}
                csvHeaders={[t("客户端"), t("版本"), t("状态"), t("用户数"), t("占比"), t("活跃记录"), t("最近活跃")]}
                csv={(v) => [
                  clientTypeLabel(v.client_type),
                  v.version,
                  clientVersionStatusLabel(v),
                  v.users,
                  versionSharePercent(v, totals) + "%",
                  v.rows,
                  v.last_active_at || "",
                ]}
              />
            </TableCard>
          ) : null}
        </>
      )}
      {selectedVersion ? (
        <ClientMembersModal
          title={clientTypeLabel(selectedVersion.client_type) + " · " + selectedVersion.version}
          description={
            <span className="inline-flex flex-wrap items-center gap-2">
              <VersionStatusPill row={selectedVersion} />
              <span>
                {t("{users} 人 · 占 {client} 活跃成员 {pct}%", {
                  users: fmtNum(selectedVersion.users),
                  client: clientTypeLabel(selectedVersion.client_type),
                  pct: versionSharePercent(selectedVersion, totals),
                })}
              </span>
            </span>
          }
          members={clientVersionMembers(allUsers, selectedVersion.client_type, selectedVersion.version)}
          showClient={false}
          onClose={() => setSelectedVersion(null)}
        />
      ) : null}
      {memberList ? (
        <ClientMembersModal
          title={memberList.title}
          description={memberList.description}
          members={memberList.members}
          showClient={memberList.showClient}
          onClose={() => setMemberList(null)}
        />
      ) : null}
      {currentMember ? (
        <MemberProfileModal user={currentMember} report={data} onClose={() => setSelectedMember(null)} />
      ) : null}
    </div>
  );
}

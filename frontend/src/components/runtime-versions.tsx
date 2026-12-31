// 运行时版本分布：守护进程版本看升级进度，工具版本看各 Agent CLI 的碎片化。
// 当前快照与按天快照分开呈现：当前快照来自 /api/daemon-versions 的 current（实时读库），
// 按天快照来自 daemon_version_snapshot（看板按天采样），两者台数可能不同。
import { useState } from "react";
import { ChevronDown, ChevronRight } from "lucide-react";
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { t } from "../i18n";
import { fmtAxisDate, fmtNum } from "../lib/format";
import type { DaemonVersionCurrent, DaemonVersionTimeline, RuntimeList, RuntimeRow, UsageReport } from "../lib/types";
import { CHART_AXIS, CHART_BAR_RADIUS, CHART_GRID, CHART_TOOLTIP, axisTicks } from "./chart-style";
import { Heading } from "./field";
import { RuntimeFleetPanels } from "./stats";
import { Card, EmptyState, Seg } from "./ui";

export type RuntimeVersionsView = "daemon" | "tool";
export type RuntimeVersionsWindow = "7" | "30";

// 工具版本列表默认只列前 N 个工具（其余折叠），点开某个工具才看它的版本明细。
const TOOL_PROVIDER_LIMIT = 6;

// 工具版本号里混有品牌前后缀、换行与 CLI banner 装饰（真实数据里 Hermes 有整行框线
// 被当成版本上报）。展示前压成单行、去掉框线装饰和重复的品牌前后缀；title 保留原值。
export function shortToolVersion(v: string) {
  let s = v.replace(/\s+/g, " ").trim();
  s = s.replace(/[╭╮╰╯─│]+/g, " ").replace(/\s+/g, " ").trim();
  const hermes = /Hermes Agent v[\d.]+(?:\s*\([^)]*\))?/i.exec(s);
  if (hermes) s = hermes[0];
  s = s.replace(/^Hermes Agent\s+/i, "");
  s = s.replace(/\s*\([^)]*\)\s*$/, "").replace(/^[a-z-]+\s+/i, "").trim();
  return s || v.trim();
}

export type RuntimeAnalysisTab = "version" | "runtime";

// 统一版本与运行分布卡：放 KPI 之后、主表之前；版本分布与运行时分布都在主表之前，
// 用卡内 Seg 切换，避免「两图夹表」和页面过长。当前快照压成一行，不再单独占卡。
export function RuntimeAnalysisCard({
  list,
  versions,
  loading = false,
  usage,
  days,
  analysis,
  onAnalysisChange,
  view,
  onViewChange,
  win,
  onWinChange,
}: {
  list: RuntimeList;
  versions: DaemonVersionTimeline | null;
  loading?: boolean;
  usage: UsageReport | null;
  days: number;
  analysis: RuntimeAnalysisTab;
  onAnalysisChange: (tab: RuntimeAnalysisTab) => void;
  view: RuntimeVersionsView;
  onViewChange: (view: RuntimeVersionsView) => void;
  win: RuntimeVersionsWindow;
  onWinChange: (win: RuntimeVersionsWindow) => void;
}) {
  // 两个版本维度回答不同的问题：守护进程版本看升级进度（还有多少台没升），
  // 工具版本看各 Agent CLI（Codex、Claude Code、Cursor 等）的版本碎片化。
  const [showAllTools, setShowAllTools] = useState(false);
  const [openTool, setOpenTool] = useState("");
  // 换视图时收回展开态，避免新视图一上来就是全展开。
  // 浏览器前进/后退导致视图变化时由页面用 key={view} 重新挂载组件兜底。
  const switchView = (next: RuntimeVersionsView) => {
    setShowAllTools(false);
    setOpenTool("");
    onViewChange(next);
  };
  const items = list.items || [];
  const currentRows = currentDaemonVersions(list, versions);
  const summary = versionSnapshotSummary(currentRows);
  const allGroups = toolVersionGroups(items);
  const toolVersionCount = allGroups.reduce((n, g) => n + g.versions.length, 0);
  const shownGroups = showAllTools ? allGroups : allGroups.slice(0, TOOL_PROVIDER_LIMIT);
  return (
    <Card
      title={<Heading>{t("版本与运行分布")}</Heading>}
      extra={
        <span className="text-caption text-muted-foreground">
          {analysis === "version"
            ? view === "daemon"
              ? t("{n} 个版本", { n: fmtNum(currentRows.length) })
              : t("{tools} 个工具 · {versions} 个版本", {
                  tools: fmtNum(allGroups.length),
                  versions: fmtNum(toolVersionCount),
                })
            : t("近 {days} 天", { days })}
        </span>
      }
    >
      <Seg
        value={analysis}
        onChange={onAnalysisChange}
        options={[
          ["version", t("版本分布")],
          ["runtime", t("运行时分布")],
        ]}
      />
      {analysis === "version" ? (
        <div className="mt-3 space-y-2">
          {summary.total > 0 ? (
            <div className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5 text-caption">
              <span className="font-medium text-foreground">{t("当前版本情况")}</span>
              <span className="text-muted-foreground">{t("共 {n} 台", { n: fmtNum(summary.total) })}</span>
              {summary.latestVersion ? (
                <span>
                  {t("最新版本 {version} · {count} 台（{percent}%）", {
                    version: summary.latestVersion.version,
                    count: fmtNum(summary.latestVersion.count),
                    percent: summary.latestVersion.percent,
                  })}
                </span>
              ) : (
                <span className="text-muted-foreground">{t("暂无可比较版本")}</span>
              )}
              {summary.otherVersions > 0 ? (
                <span className="text-muted-foreground">
                  {t("· 其他版本 {n} 台", { n: fmtNum(summary.otherVersions) })}
                </span>
              ) : null}
              {summary.custom > 0 ? (
                <span className="text-muted-foreground">
                  {t("· 自定义 / 未上报 {n} 台", { n: fmtNum(summary.custom) })}
                </span>
              ) : null}
            </div>
          ) : null}
          {/* 视图与图表窗口统一收在同一行：卡头只显示当前视图数量，不再重复标注窗口。 */}
          <div className="flex flex-wrap items-center justify-between gap-2">
            <Seg
              value={view}
              onChange={switchView}
              options={[
                ["daemon", t("守护进程版本")],
                ["tool", t("工具版本")],
              ]}
            />
            {view === "daemon" && versions && versions.days.length > 0 ? (
              <Seg
                value={win}
                onChange={onWinChange}
                options={[
                  ["7", t("近 7 天")],
                  ["30", t("近 30 天")],
                ]}
              />
            ) : null}
          </div>
          {view === "daemon" ? (
            currentRows.length === 0 && !(versions && versions.days.length) ? (
              <EmptyState title={t("还没有运行时上报守护进程版本")} />
            ) : versions ? (
              <DaemonVersionChart timeline={versions} win={win} currentTotal={summary.total} />
            ) : loading ? (
              <p className="mt-3 text-caption text-muted-foreground">{t("正在读取版本历史…")}</p>
            ) : (
              <p className="mt-3 text-caption text-muted-foreground">{t("暂时无法读取版本历史，当前版本情况仍可查看。")}</p>
            )
          ) : allGroups.length === 0 ? (
            <EmptyState title={t("还没有运行时上报工具版本")} />
          ) : (
            <>
              {allGroups.length > TOOL_PROVIDER_LIMIT ? (
                <div className="mt-2 flex justify-end">
                  <button
                    type="button"
                    aria-expanded={showAllTools}
                    onClick={() => setShowAllTools((v) => !v)}
                    className="text-caption text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
                  >
                    {showAllTools
                      ? t("只看前 {n} 个工具", { n: TOOL_PROVIDER_LIMIT })
                      : t("展开全部 {n} 个工具", { n: fmtNum(allGroups.length) })}
                  </button>
                </div>
              ) : null}
              {/* 每个工具默认只占一行（台数、版本数、主力版本占比），点开才看版本明细：
                  24 个工具 × 各 6 行会把整页拉成几屏，先给概览再按需展开。 */}
              <ul className="mt-1 divide-y divide-border/70">
                {shownGroups.map((g) => {
                  const open = openTool === g.provider;
                  const max = Math.max(...g.versions.map((v) => v.count), 1);
                  const main = g.versions[0];
                  const total = Math.max(g.total, 1);
                  return (
                    <li key={g.provider}>
                      <button
                        type="button"
                        aria-expanded={open}
                        onClick={() => setOpenTool(open ? "" : g.provider)}
                        className="flex w-full flex-wrap items-center gap-x-3 gap-y-1 rounded-md px-1 py-2.5 text-left hover:bg-muted/60"
                      >
                        {open ? (
                          <ChevronDown className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
                        ) : (
                          <ChevronRight className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
                        )}
                        <span className="w-28 shrink-0 truncate text-body font-medium" title={g.provider}>
                          {g.provider}
                        </span>
                        <span
                          className="text-caption text-muted-foreground"
                          title={t("在用：近 30 天有上报记录；已停用：近 30 天没有上报记录")}
                        >
                          {g.active > 0
                            ? t("在用 {active} / 共 {total} 台", { active: fmtNum(g.active), total: fmtNum(g.total) })
                            : t("共 {total} 台，已停用", { total: fmtNum(g.total) })}
                        </span>
                        <span className="text-caption text-muted-foreground">
                          {t("{n} 个版本", { n: fmtNum(g.versions.length) })}
                        </span>
                        {main ? (
                          <span className="ml-auto text-caption text-muted-foreground">
                            {t("主力")}{" "}
                            <span className="font-mono text-foreground">{shortToolVersion(main.version)}</span> ·{" "}
                            {Math.round((main.count / total) * 100)}%
                          </span>
                        ) : null}
                      </button>
                      {open ? (
                        <ul className="mt-1 mb-2 ml-6 space-y-1">
                          {g.versions.map((v) => (
                            <li key={v.version} className="flex items-center gap-2 text-caption">
                              <code className="w-44 shrink-0 break-all font-mono text-micro leading-4" title={v.version}>
                                {shortToolVersion(v.version)}
                              </code>
                              <div
                                className="flex h-1.5 min-w-0 flex-1 overflow-hidden rounded-full bg-muted"
                                title={t(
                                  "{version}：在用 {active} 台 / 共 {count} 台，首次出现 {first}，最后活跃 {last}",
                                  {
                                    version: v.version,
                                    active: v.active,
                                    count: v.count,
                                    first: v.firstSeen || "—",
                                    last: v.lastSeen || "—",
                                  },
                                )}
                              >
                                <div className="h-full bg-chart-1" style={{ width: (v.active / max) * 100 + "%" }} />
                                <div className="h-full bg-chart-1/30" style={{ width: ((v.count - v.active) / max) * 100 + "%" }} />
                              </div>
                              <span className="w-10 shrink-0 text-right tabular-nums">{fmtNum(v.count)}</span>
                            </li>
                          ))}
                        </ul>
                      ) : null}
                    </li>
                  );
                })}
              </ul>
            </>
          )}
          {/* 工具视图的图例：色块直接对应条上的颜色。守护进程视图的图例由图表自带。 */}
          {view === "tool" && allGroups.length > 0 ? (
            <ul className="mt-3 flex flex-wrap items-center justify-center gap-4 text-caption text-muted-foreground">
              <li className="inline-flex items-center gap-2">
                <span className="size-2 shrink-0 rounded-sm" style={{ background: "var(--chart-1)" }} aria-hidden="true" />
                {t("在用")}
              </li>
              <li className="inline-flex items-center gap-2">
                <span className="size-2 shrink-0 rounded-sm" style={{ background: "var(--chart-1)", opacity: 0.3 }} aria-hidden="true" />
                {t("已停用")}
              </li>
            </ul>
          ) : null}
        </div>
      ) : usage ? (
        <div className="mt-3">
          <RuntimeFleetPanels u={usage} />
        </div>
      ) : (
        <p className="mt-3 text-caption text-muted-foreground">{t("暂时无法读取运行时分布，请稍后重试。")}</p>
      )}
    </Card>
  );
}

// ── 当前快照摘要 ─────────────────────────────────────────────────────────
// 与按天快照分开：current 是实时读库的结果，图表是历史采样，两者台数可能差一台。
// 摘要只回答「现在最新版本覆盖了多少台、其余落在哪类」，不画趋势。
export type SnapshotVersionShare = { version: string; count: number; percent: number };

export type VersionSnapshotSummary = {
  total: number;
  /** 版本号最新的可比较版本；没有则为 null。 */
  latestVersion: SnapshotVersionShare | null;
  /** 除最新版本外的其余可比较版本台数。 */
  otherVersions: number;
  /** 解析不出的版本（自定义构建等）与未上报台数。 */
  custom: number;
};

export function versionSnapshotSummary(current: Array<Pick<DaemonVersionCurrent, "version" | "count">>): VersionSnapshotSummary {
  const byVersion = new Map<string, number>();
  for (const row of current) {
    const key = versionKey(row.version);
    byVersion.set(key, (byVersion.get(key) || 0) + Math.max(0, row.count || 0));
  }
  let total = 0;
  const comparable: Array<{ version: string; count: number }> = [];
  let custom = 0;
  for (const [version, count] of byVersion) {
    total += count;
    if (parseVersion(version)) comparable.push({ version, count });
    else custom += count;
  }
  comparable.sort((a, b) => compareVersions(b.version, a.version));
  const share = (x: { version: string; count: number }): SnapshotVersionShare => ({
    ...x,
    percent: total ? Math.round((x.count / total) * 100) : 0,
  });
  const latestVersion = comparable.length ? share(comparable[0]) : null;
  const otherVersions = comparable.slice(latestVersion ? 1 : 0).reduce((n, v) => n + v.count, 0);
  return { total, latestVersion, otherVersions, custom };
}

// currentDaemonVersions 统一当前快照的数据来源：接口的 current（实时读主库）优先；
// 接口未给或失败时退回按运行时列表归并，口径与舰队汇总一致（按实例去重、去掉 v 前缀）。
export function currentDaemonVersions(list: RuntimeList, versions: DaemonVersionTimeline | null) {
  return versions && versions.current.length ? versions.current : daemonVersionRows(list.items || []);
}

// ── 按天快照图表 ─────────────────────────────────────────────────────────
// 可比较版本里最新的三个各占一色，其余归入灰色「其他版本」：
// 按版本轴而不是按台数分桶，新版哪怕只有几台也留在图例里，「谁还没升」仍然看得到；
// 自定义 / 未上报版本全部落进其他版本。
const DAEMON_TOP = 3;
const DAEMON_COLORS = ["var(--dv-cat-1)", "var(--dv-cat-2)", "var(--dv-cat-3)"];
const DAEMON_OTHER_COLOR = "var(--dv-cat-other)";

export type DaemonChartRow = {
  date: string;
  label: string;
  total: number;
  otherVersions: number;
  otherComparableCount: number;
  otherCustomCount: number;
  [key: string]: number | string;
};

export type DaemonChartSeries = {
  rows: DaemonChartRow[];
  segments: { key: string; version: string; color: string; other: boolean }[];
  others: number;
  firstSnapshotDate: string | null;
  coveredDays: number;
};

function addDays(date: string, delta: number) {
  const [y, m, d] = date.split("-").map(Number);
  if (!y || !m || !d) return date;
  return new Date(Date.UTC(y, m - 1, d + delta)).toISOString().slice(0, 10);
}

// daemonChartSeries 把快照时间线整理成连续日期的「最新三版 + 其他版本」堆叠序列。
// 缺快照的日期保留空槽（不画柱也不补 0），横轴节奏才稳定；没有快照不等于「没人用」。
export function daemonChartSeries(timeline: DaemonVersionTimeline, windowDays: number): DaemonChartSeries {
  const days = [...timeline.days].sort((a, b) => (a.date < b.date ? -1 : a.date > b.date ? 1 : 0));
  if (!days.length) {
    return { rows: [], segments: [], others: 0, firstSnapshotDate: null, coveredDays: 0 };
  }
  const dates: string[] = [];
  for (let i = windowDays - 1; i >= 0; i--) dates.push(addDays(days[days.length - 1].date, -i));
  const byDate = new Map(days.map((d) => [d.date, d]));
  const inWindow = new Set<string>();
  const dayCounts = new Map<string, Map<string, number>>();
  const coveredDates: string[] = [];
  for (const date of dates) {
    const day = byDate.get(date);
    if (!day) continue;
    coveredDates.push(date);
    const counts = new Map<string, number>();
    for (const p of day.versions) {
      const version = versionKey(p.version);
      counts.set(version, (counts.get(version) || 0) + p.count);
      inWindow.add(version);
    }
    dayCounts.set(date, counts);
  }
  const all = [...inWindow];
  const comparable = all.filter((v) => parseVersion(v) !== null);
  const top = [...comparable].sort((a, b) => compareVersions(b, a)).slice(0, DAEMON_TOP);
  const topSet = new Set(top);
  const others = all.filter((v) => !topSet.has(v)).length;
  const segments: DaemonChartSeries["segments"] = top.map((version, i) => ({
    key: "v" + i,
    version,
    color: DAEMON_COLORS[i] || DAEMON_OTHER_COLOR,
    other: false,
  }));
  if (others > 0) {
    segments.push({ key: "other", version: t("其他版本"), color: DAEMON_OTHER_COLOR, other: true });
  }
  const rows: DaemonChartRow[] = dates.map((date) => {
    const day = byDate.get(date);
    const row: DaemonChartRow = {
      date,
      label: fmtAxisDate(date),
      total: day?.total || 0,
      otherVersions: 0,
      otherComparableCount: 0,
      otherCustomCount: 0,
    };
    for (const s of segments) {
      row[s.key] = 0;
      row[s.key + "_count"] = 0;
    }
    const counts = dayCounts.get(date);
    if (!counts) return row;
    const otherSet = new Set<string>();
    for (const [version, count] of counts) {
      const seg = segments.find((s) => !s.other && s.version === version);
      const key = seg ? seg.key : "other";
      if (!seg) {
        otherSet.add(version);
        if (parseVersion(version)) row.otherComparableCount += count;
        else row.otherCustomCount += count;
      }
      row[key + "_count"] = Number(row[key + "_count"] || 0) + count;
      if (row.total > 0) row[key] = Number(row[key] || 0) + (count / row.total) * 100;
    }
    row.otherVersions = otherSet.size;
    return row;
  });
  return { rows, segments, others, firstSnapshotDate: coveredDates[0] || null, coveredDays: coveredDates.length };
}

// snapshotDifferenceNote 说明当前快照与最近一天按天快照的台数差异：
// 两条链路采样时点不同，出现差值时直接写明，避免用户把两个「共 N 台」当成数据错。
export function snapshotDifferenceNote(timeline: DaemonVersionTimeline, currentTotal: number): string {
  const days = [...timeline.days].sort((a, b) => (a.date < b.date ? -1 : a.date > b.date ? 1 : 0));
  const last = days[days.length - 1];
  if (!last || !last.total || last.total === currentTotal) return "";
  return t("当前版本情况 {current} 台，最近记录日 {date} 共 {last} 台（统计时间不同）", {
    current: fmtNum(currentTotal),
    date: fmtAxisDate(last.date),
    last: fmtNum(last.total),
  });
}

function DaemonVersionChart({
  timeline,
  win,
  currentTotal,
}: {
  timeline: DaemonVersionTimeline;
  win: RuntimeVersionsWindow;
  currentTotal: number;
}) {
  const series = daemonChartSeries(timeline, Number(win));
  const differenceNote = snapshotDifferenceNote(timeline, currentTotal);
  if (series.rows.length === 0) {
    return (
      <p className="text-caption text-muted-foreground">
        {t("版本数据从今天开始记录，后续将显示占比变化。")}
      </p>
    );
  }
  const { rows, segments, others } = series;
  // 柱子自下而上：其他版本贴基线 → 较新 → 最新在最上面（与 Cursor / Grok 一致），
  // 图例按最新在前排列；颜色承载版本新旧，读者一眼看出是没升还是升了。
  const stack = [...segments].reverse();
  return (
    <div className="space-y-2">
      <div className="h-48">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={rows} margin={{ left: 0, right: 8, top: 8, bottom: 0 }} barCategoryGap="25%" maxBarSize={56} accessibilityLayer>
            <CartesianGrid {...CHART_GRID} />
            <XAxis dataKey="label" {...CHART_AXIS} ticks={axisTicks(rows.map((r) => r.label))} interval={0} />
            <YAxis
              {...CHART_AXIS}
              width="auto"
              domain={[0, 100]}
              ticks={[0, 25, 50, 75, 100]}
              tickFormatter={(v: number) => v + "%"}
            />
            <Tooltip
              {...CHART_TOOLTIP}
              content={({ payload }) => {
                const row = payload?.[0]?.payload as DaemonChartRow | undefined;
                if (!row) return null;
                if (!row.total) {
                  return (
                    <div className="rounded-lg border border-surface-border bg-popover px-3 py-2 text-caption shadow-[var(--floating-shadow)]">
                      <div className="mb-1 font-medium">{row.date}</div>
                      <div className="text-muted-foreground">{t("当天暂无数据")}</div>
                    </div>
                  );
                }
                return (
                  <div className="rounded-lg border border-surface-border bg-popover px-3 py-2 text-caption shadow-[var(--floating-shadow)]">
                    <div className="mb-1 font-medium">
                      {t("{date} · 共 {total} 台", { date: row.date, total: fmtNum(row.total) })}
                    </div>
                    {segments.map((s) => {
                      const count = Number(row[s.key + "_count"] || 0);
                      if (count === 0) return null;
                      const size = (
                        <span className="ml-auto pl-3 tabular-nums">
                          {fmtNum(count)} · {Math.round((count / Math.max(1, row.total)) * 100)}%
                        </span>
                      );
                      if (s.other) {
                        return (
                          <div key={s.key}>
                            <div className="flex items-center gap-1.5">
                              <span className="size-2 shrink-0 rounded-sm" style={{ background: s.color }} />
                              <span className="truncate">{t("其他版本（{n} 个版本）", { n: row.otherVersions })}</span>
                              {size}
                            </div>
                            <div className="mt-0.5 ml-3.5 space-y-0.5 text-micro text-muted-foreground">
                              {row.otherComparableCount > 0 ? <div>{t("其余版本 {n} 台", { n: fmtNum(row.otherComparableCount) })}</div> : null}
                              {row.otherCustomCount > 0 ? <div>{t("自定义 / 未上报 {n} 台", { n: fmtNum(row.otherCustomCount) })}</div> : null}
                            </div>
                          </div>
                        );
                      }
                      return (
                        <div key={s.key} className="flex items-center gap-1.5">
                          <span className="size-2 shrink-0 rounded-sm" style={{ background: s.color }} />
                          <span className="truncate">{s.version}</span>
                          {size}
                        </div>
                      );
                    })}
                  </div>
                );
              }}
            />
            {stack.map((s, i) => (
              <Bar
                key={s.key}
                dataKey={s.key}
                name={s.version}
                stackId="daemon"
                fill={s.color}
                radius={i === stack.length - 1 ? CHART_BAR_RADIUS : undefined} isAnimationActive={false} />
            ))}
          </BarChart>
        </ResponsiveContainer>
      </div>
      {/* 图例按最新在前排列，和柱子自上而下的顺序一致。 */}
      <ul className="flex flex-wrap items-center justify-center gap-x-4 gap-y-1.5 text-caption text-muted-foreground">
        {segments.map((s) => (
          <li key={s.key} className="inline-flex items-center gap-1.5">
            <span className="size-2 shrink-0 rounded-sm" style={{ background: s.color }} aria-hidden="true" />
            <span>{s.other ? t("其他版本（{n} 个）", { n: others }) : s.version}</span>
          </li>
        ))}
      </ul>
      {series.coveredDays < Number(win) ? (
        <p className="text-center text-caption text-muted-foreground">
          {t("自 {date} 起，共 {days} 天", {
            date: series.firstSnapshotDate ? fmtAxisDate(series.firstSnapshotDate) : "—",
            days: series.coveredDays,
          })}
        </p>
      ) : null}
      {differenceNote ? <p className="text-center text-caption text-muted-foreground">{differenceNote}</p> : null}
    </div>
  );
}

// versionRows 把运行时按上报版本归并：空版本统一记「未上报」，
// 按台数从多到少排；界面只用它画分布，不对版本新旧做判断。
export function versionRows(items: RuntimeRow[]) {
  const byVersion = new Map<string, { version: string; count: number; online: number }>();
  for (const r of items) {
    const version = (r.version || "").trim() || t("未上报");
    const cur = byVersion.get(version) || { version, count: 0, online: 0 };
    cur.count += 1;
    if (r.status === "online") cur.online += 1;
    byVersion.set(version, cur);
  }
  return [...byVersion.values()].sort((a, b) => b.count - a.count || (a.version < b.version ? -1 : a.version > b.version ? 1 : 0));
}

/** 一个工具版本在当前快照里的台数与时间跨度。 */
export type ToolVersionRow = {
  version: string;
  count: number;
  /** 近 30 天还有心跳的台数：区分「在用」与「已停用」。 */
  active: number;
  /** 最早出现的日期与最后活跃的日期。 */
  firstSeen: string;
  lastSeen: string;
};

export type ProviderVersions = {
  provider: string;
  total: number;
  active: number;
  versions: ToolVersionRow[];
};

const ACTIVE_DAYS = 30;

function dayOf(iso?: string | null) {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return `${d.getMonth() + 1}/${d.getDate()}`;
}

/** 守护进程（Multica CLI）版本的升级进度：运维最关心的是「还有多少台没升」。 */
export type DaemonVersionRow = {
  version: string;
  count: number;
  active: number;
  lastSeen: string;
};

/** 快照里的版本键：去前导 v 后归并，空版本记「未上报」。 */
function versionKey(v?: string | null) {
  return normalizeVersion(v || "") || t("未上报");
}

/**
 * normalizeVersion 把版本号归一成同一个写法，用于归并同一版本的多种上报形式。
 *
 * 同一个版本可能带或不带 v 前缀（如 `0.9.1-custom.0.1.0-Beta-V2` 与
 * `v0.9.1-custom.0.1.0-Beta-V2`）。不归一会被当成两个版本各占一行，
 * 台数被拆开，升级进度也就读不准。
 *
 * 只去掉前导 v，不改其他内容：显示仍用原始写法，排序与归并用归一后的。
 */
function normalizeVersion(v: string) {
  return v.trim().replace(/^v(?=\d)/i, "");
}

// 运行时舰队实例键，与后端 RuntimeInstanceKey 同口径：同一守护进程的同一供应商
// 算一个实例；自定义运行时配置（profile_id）另算一个；缺少 daemon_id 时按行 id。
function fleetInstanceKey(r: RuntimeRow) {
  if (!r.daemon_id) return r.id;
  return r.daemon_id + "|" + (r.provider || "") + "|" + (r.profile_id || "");
}

function runtimeSeenMs(r: RuntimeRow) {
  if (!r.last_seen_at) return 0;
  const t = new Date(r.last_seen_at).getTime();
  return Number.isNaN(t) ? 0 : t;
}

// fleetInstanceRows 按舰队实例归并运行时登记，每个实例取最近心跳的一条代表：
// 同一守护进程在多个工作区各登记一行时，版本分布只算一台，版本以最新上报为准。
function fleetInstanceRows(items: RuntimeRow[]): RuntimeRow[] {
  const out: RuntimeRow[] = [];
  const at = new Map<string, number>();
  for (const r of items) {
    const key = fleetInstanceKey(r);
    if (!key) continue;
    const i = at.get(key);
    if (i === undefined) {
      at.set(key, out.length);
      out.push(r);
      continue;
    }
    const seen = runtimeSeenMs(r);
    const curSeen = runtimeSeenMs(out[i]);
    if (seen > curSeen || (seen === curSeen && r.id > out[i].id)) out[i] = r;
  }
  return out;
}

/**
 * daemonVersionRows 统计 Multica 守护进程版本。
 * 与工具版本分开：守护进程版本同机所有运行时相同，反映升级进度；
 * 工具版本每个 provider 不同，反映工具碎片化。两者混排会互相干扰。
 *
 * 排序按版本号从旧到新（见 compareVersions），不按台数：
 * 升级进度只有排在版本轴上才看得出「还有多少台停在旧版本」。
 */
export function daemonVersionRows(items: RuntimeRow[], now = Date.now()): DaemonVersionRow[] {
  const cutoff = now - ACTIVE_DAYS * 86400_000;
  const byVersion = new Map<string, DaemonVersionRow & { last: number }>();
  // 与舰队汇总同口径：跨工作区的重复登记按实例去重，避免版本图把 73 台显示成 101 台。
  for (const r of fleetInstanceRows(items)) {
    const reported = (r.version || "").trim();
    // 归一后做 key：v 前缀不同的同一版本合并成一行，显示用首次见到的原始写法。
    const key = reported ? normalizeVersion(reported) : t("未上报");
    const seen = r.last_seen_at ? new Date(r.last_seen_at).getTime() : 0;
    const cur = byVersion.get(key) || { version: reported || t("未上报"), count: 0, active: 0, lastSeen: "", last: 0 };
    cur.count += 1;
    if (seen >= cutoff) cur.active += 1;
    if (seen > cur.last) cur.last = seen;
    byVersion.set(key, cur);
  }
  return [...byVersion.values()]
    .map(({ last, ...rest }) => ({ ...rest, lastSeen: last ? dayOf(new Date(last).toISOString()) : "" }))
    .sort((a, b) => compareVersions(a.version, b.version));
}

/**
 * compareVersions 按语义化版本比较两个版本号，返回负数表示 a 更旧。
 *
 * 版本号不能按字典序排：「0.9.0」会排到「0.13.0」前面。这里逐段按数值比，
 * 段数不同时缺的那段按 0 算（0.5 与 0.5.0 等价）。
 *
 * 预发布后缀（-beta、-rc.1）按 semver 规则排在同版本正式版之前，
 * 数字段仍按数值比（「rc.2」< 「rc.10」）。
 * 无法解析或未上报的版本不算版本号，统一排到最旧，界面才能把「未上报」和
 * 真正的旧版本一起当作待升级对象。
 */
export function compareVersions(a: string, b: string): number {
  const pa = parseVersion(a);
  const pb = parseVersion(b);
  if (!pa && !pb) return a < b ? -1 : a > b ? 1 : 0;
  // 解析不出来的（未上报、非标准格式）一律排最前。
  if (!pa) return -1;
  if (!pb) return 1;
  // 上游版本与定制构建是两条并行的版本线（0.7.2 与 0.9.0-custom.0.1.0）：
  // custom 段只能和 custom 段比，混进 core 会让「0.7.2」与「0.9.0-custom.0.1.0」比出无意义的先后。
  const core = compareSegments(pa.core, pb.core);
  if (core !== 0) return core;
  // 用 hasCustom 而不是 custom 段是否为空：`-custom-<hash>` 形式没有可比数字段，但仍是定制构建。
  if (!pa.hasCustom && !pb.hasCustom) return comparePre(pa.pre, pb.pre);
  if (!pa.hasCustom) return -1; // 同一上游版本下，定制构建更新
  if (!pb.hasCustom) return 1;
  const custom = compareSegments(pa.custom, pb.custom);
  if (custom !== 0) return custom;
  return comparePre(pa.pre, pb.pre);
}

type ParsedVersion = { core: number[]; custom: number[]; hasCustom: boolean; pre: string[] };

/**
 * parseVersion 解析「上游版本[-custom.定制段][-预发布]」形式的版本号。
 *
 * 守护进程版本有三种写法：
 * - `0.12.0-custom.0.1.1`：custom 后带点分数字段，是定制构建版本线，单独存成 custom 段；
 * - `0.4.30-custom-demo0000`：custom 后带提交哈希，没有可比的大小，只算「带定制构建」；
 * - `0.9.0` / `0.4.44`：纯上游版本。
 *
 * custom 段只能和 custom 段比，混进 core 会让「0.7.2」与「0.9.0-custom.0.1.0」比出无意义的先后。
 * 核心之后的 `-<标识>`（beta / rc.1 / Beta-V2）才是预发布标签，排在同版本正式版之前。
 */
function parseVersion(v: string): ParsedVersion | null {
  const s = normalizeVersion(v);
  const m = /^(\d+(?:\.\d+)*)(?:-custom((?:\.\d+)*))?(?:[-+](.+))?$/i.exec(s);
  if (!m) return null;
  const nums = (t: string) => t.split(".").filter(Boolean).map(Number);
  // custom 后不是点分数字（哈希）时 m[2] 为空，但仍是定制构建：用 hasCustom 记下来。
  return {
    core: nums(m[1]),
    custom: nums(m[2] || ""),
    hasCustom: /-custom(?:[-.]|$)/i.test(s),
    pre: (m[3] || "").split(/[.-]/).filter(Boolean),
  };
}

/** 逐段按数值比，缺的那段按 0 算（0.5 与 0.5.0 等价）。 */
function compareSegments(a: number[], b: number[]): number {
  for (let i = 0; i < Math.max(a.length, b.length); i++) {
    const d = (a[i] || 0) - (b[i] || 0);
    if (d !== 0) return d;
  }
  return 0;
}

/**
 * 预发布标识逐段比：数字段按数值，字母段按字典序，数字段小于字母段（semver）。
 * 没有预发布标识的（正式版）新于有标识的。
 */
function comparePre(a: string[], b: string[]): number {
  if (!a.length && !b.length) return 0;
  if (!a.length) return 1;
  if (!b.length) return -1;
  for (let i = 0; i < Math.max(a.length, b.length); i++) {
    const x = a[i];
    const y = b[i];
    if (x === undefined) return -1;
    if (y === undefined) return 1;
    const nx = /^\d+$/.test(x);
    const ny = /^\d+$/.test(y);
    if (nx && ny) {
      const d = Number(x) - Number(y);
      if (d !== 0) return d;
      continue;
    }
    if (nx !== ny) return nx ? -1 : 1;
    if (x !== y) return x < y ? -1 : 1;
  }
  return 0;
}

// toolVersionGroups 按 provider 分组统计 agent 自己的 CLI 工具版本。
// 版本号不能跨 provider 比较（cursor 用日期加哈希，codebuddy 用 semver），
// 混在一张表里既排不出先后，也看不出哪个 provider 在用什么。
// 注意：agent_runtime.metadata 每次注册被整体覆盖，库里没有版本变更历史，
// 所以这里只能给「当前快照 + 时间跨度」，做不出版本采用率随时间的变化。
export function toolVersionGroups(items: RuntimeRow[], now = Date.now()): ProviderVersions[] {
  const cutoff = now - ACTIVE_DAYS * 86400_000;
  const byProvider = new Map<string, Map<string, ToolVersionRow & { first: number; last: number }>>();
  // 工具版本同样按实例去重，版本取该实例最近心跳那条登记的上报值。
  for (const r of fleetInstanceRows(items)) {
    const version = (r.tool_version || "").trim();
    if (!version) continue;
    const provider = (r.provider || "unknown").toLowerCase();
    const versions = byProvider.get(provider) || new Map();
    const seen = r.last_seen_at ? new Date(r.last_seen_at).getTime() : 0;
    const created = r.created_at ? new Date(r.created_at).getTime() : 0;
    const cur = versions.get(version) || { version, count: 0, active: 0, firstSeen: "", lastSeen: "", first: Infinity, last: 0 };
    cur.count += 1;
    if (seen >= cutoff) cur.active += 1;
    if (created && created < cur.first) cur.first = created;
    if (seen && seen > cur.last) cur.last = seen;
    versions.set(version, cur);
    byProvider.set(provider, versions);
  }
  return [...byProvider.entries()]
    .map(([provider, versions]) => {
      const rows = [...versions.values()]
        .map(({ first, last, ...rest }) => ({
          ...rest,
          firstSeen: Number.isFinite(first) ? dayOf(new Date(first).toISOString()) : "",
          lastSeen: last ? dayOf(new Date(last).toISOString()) : "",
        }))
        // 在用的排前面，再按台数；同样台数时按最后活跃时间新的在前。
        .sort((a, b) => b.active - a.active || b.count - a.count || (a.version < b.version ? 1 : -1));
      return { provider, total: rows.reduce((n, v) => n + v.count, 0), active: rows.reduce((n, v) => n + v.active, 0), versions: rows };
    })
    .sort((a, b) => b.active - a.active || b.total - a.total || (a.provider < b.provider ? -1 : 1));
}

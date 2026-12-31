// 错误：失败运行有多少、什么时候发生、坏在哪一类、影响谁。
// 口径：只数完成 + 失败的运行；主动取消不是错误，不进失败数也不进失败率分母。
import { useState, type CSSProperties } from "react";
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { t } from "../i18n";
import { getJSON } from "../lib/api";
import { downloadCSV } from "../lib/csv";
import { fmtAxisDate, fmtFailRate, fmtNum, foldFailureWeekly } from "../lib/format";
import { classColor, classLabel, usedClasses, CLASS_ORDER } from "../lib/failure-class";
import type { AgentFailure, ErrorReport, FailureDay, SquadFailure } from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { useUrlParam } from "../lib/url-state";
import { Collapsible } from "../components/blocks";
import { FailureBreakdown } from "../components/failure-breakdown";
import { Heading } from "../components/field";
import { DEFAULT_PAGE_SIZE, Pager } from "../components/pager";
import { Button } from "../components/button";
import { Note } from "../components/note";
import { Card, EmptyState, ErrorState, Kpi, KpiStrip, LoadingBar, Seg, Skeleton, rangeOf } from "../components/ui";
import { CHART_AXIS, CHART_BAR_RADIUS, CHART_GRID, CHART_TOOLTIP, axisTicks } from "../components/chart-style";
import { ChartLegend, ChartWindow } from "../components/chart-legend";
import type { PageProps, ReportFilterProps } from "./page-props";

// 失败分类的名称与配色在 lib/failure-class.ts，运行监控页共用同一份。
// 失败率排序的最小样本量：运行不足 10 次时失败率没有参考价值
// （1 次运行失败就是 100%），排到前面会误导。与上游 MIN_RATE_SAMPLE 一致。
const MIN_RATE_SAMPLE = 10;

function hasRateSample(row: { total: number }) {
  return row.total >= MIN_RATE_SAMPLE;
}

export function ErrorsPage({ days, reload, noCache, projectId = "", squadId = "", workspaceId = "", onNavigate }: PageProps & ReportFilterProps) {
  const { data, error, loading, retry } = useLoad(
    "errors:" + days + ":" + projectId + ":" + squadId + ":" + workspaceId + ":" + reload + ":" + noCache,
    (signal) => getJSON<ErrorReport>("/api/errors", { days, refresh: noCache, project_id: projectId, squad_id: squadId, workspace_id: workspaceId, signal }),
  );
  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton cards={3} />;
  const totals = data.totals;
  const agents = data.by_agent || [];
  const squads = data.by_squad || [];
  const worst = agents[0];
  const lowSample = totals.total > 0 && totals.total < MIN_RATE_SAMPLE;
  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <KpiStrip cols={3}>
        <Kpi
          label={t("失败运行 · {days}天", { days })}
          value={fmtNum(totals.failed)}
          hint={t("共 {n} 次运行", { n: fmtNum(totals.total) })}
        />
        <Kpi
          label={t("失败率 · {days}天", { days })}
          value={fmtFailRate(totals.failed, totals.total)}
          hint={t("{total} 次运行中有 {failed} 次失败 · {rate}", {
            total: fmtNum(totals.total),
            failed: fmtNum(totals.failed),
            rate: fmtFailRate(totals.failed, totals.total),
          })}
        />
        <Kpi
          label={t("受影响智能体 · {days}天", { days })}
          value={fmtNum(agents.length)}
          hint={worst ? t("最多 {name} · {n} 次", { name: worst.agent_name, n: fmtNum(worst.failed) }) : t("没有智能体失败")}
        />
      </KpiStrip>
      {/* 失败率口径全站只在这里说明一次；小样本提示合并进同一条 Note，保持每页最多一条。 */}
      <Note tone={lowSample ? "warn" : undefined}>
        {t("失败率不含已取消的运行；失败次数包含还没开始执行就失败的运行（如排队超时），所以会比用量页的失败次数多。")}
        {lowSample ? " " + t("所选时间范围内运行不足 {n} 次，失败率参考价值有限。", { n: MIN_RATE_SAMPLE }) : ""}
      </Note>
      {totals.failed === 0 ? (
        <Card>
          <EmptyState title={projectId || squadId || workspaceId ? t("当前筛选条件下没有失败的运行") : t("所选时间范围内没有失败的运行")} />
        </Card>
      ) : (
        <>
          <ErrorTrend daily={data.daily || []} days={days} />
          <FailureMix report={data} />
          {/* 工作区作用域下运行记录无法按工作区过滤，失败智能体行不提供跨作用域跳转。 */}
          <Offenders rows={agents} squads={squads} squadId={squadId} onNavigate={workspaceId ? undefined : onNavigate} />
        </>
      )}
    </div>
  );
}

const ERROR_GRAIN_VALUES: readonly ("daily" | "weekly")[] = ["daily", "weekly"];

function ErrorTrend({ daily, days }: { daily: FailureDay[]; days: number }) {
  const range = rangeOf(days);
  const weeklyOnly = range.daily === false;
  // 天/周粒度是页级视图，写入 URL，刷新/复制链接可复现。
  const [dim, setDim] = useUrlParam<"daily" | "weekly">("errGrain", "daily", ERROR_GRAIN_VALUES);
  const grain = weeklyOnly ? "weekly" : dim;
  const series = grain === "weekly" ? foldFailureWeekly(daily) : daily;
  const classes = usedClasses(series.map((d) => d.classes || {}));
  // Recharts 的堆叠按 dataKey 取数，这里把分类摊平成固定列名（c_<class>），
  // 不用函数 dataKey——函数取数在堆叠柱上算不出段高。
  type TrendRow = { label: string; raw: FailureDay; [key: string]: string | number | FailureDay };
  const rows: TrendRow[] = series.map((d) => {
    const row: TrendRow = { label: fmtAxisDate(d.date), raw: d };
    for (const c of classes) row[`c_${c}`] = d.classes?.[c] || 0;
    return row;
  });
  return (
    <Card
      title={<Heading>{grain === "weekly" ? t("每周错误") : t("每日错误")}</Heading>}
      extra={
        <div className="flex flex-wrap items-center gap-2">
          <ChartWindow>{t("近 {days} 天", { days })}</ChartWindow>
          {range.weekly && !weeklyOnly ? (
            <Seg value={dim} onChange={setDim} options={[["daily", t("按天")], ["weekly", t("按周")]]} />
          ) : null}
        </div>
      }
    >
      <div className="h-64">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={rows} margin={{ left: 0, right: 8, top: 8, bottom: 0 }}>
            <CartesianGrid {...CHART_GRID} />
            <XAxis dataKey="label" {...CHART_AXIS} ticks={axisTicks(rows.map((r) => r.label))} interval={0} />
            <YAxis {...CHART_AXIS} width="auto" allowDecimals={false} />
            <Tooltip
              {...CHART_TOOLTIP}
              content={({ payload, label }) => {
                const row = (payload?.[0]?.payload as { raw?: FailureDay } | undefined)?.raw;
                if (!row) return null;
                return (
                  <div className="rounded-lg border border-surface-border bg-popover px-3 py-2 text-caption shadow-[var(--floating-shadow)]">
                    <div className="mb-1 font-medium">{label}</div>
                    {classes.map((c) => (
                      <div key={c} className="flex items-center gap-1.5">
                        <span className="size-2 rounded-sm" style={{ background: classColor(c) }} />
                        {classLabel(c)} {fmtNum(row.classes?.[c] || 0)}
                      </div>
                    ))}
                    <div className="mt-1 font-medium">{t("失败 {failed} · 错误率 {rate}", { failed: fmtNum(row.failed), rate: fmtFailRate(row.failed, row.total) })}</div>
                  </div>
                );
              }}
            />
            {classes.map((c, i) => (
              <Bar
                key={c}
                dataKey={`c_${c}`}
                name={classLabel(c)}
                stackId="errors"
                fill={classColor(c)}
                // 与 Multica 一致：堆叠只有顶段上圆角。
                radius={i === classes.length - 1 ? CHART_BAR_RADIUS : [0, 0, 0, 0]}
              />
            ))}
          </BarChart>
        </ResponsiveContainer>
      </div>
      <ChartLegend items={classes.map((c) => ({ key: c, label: classLabel(c), color: classColor(c) }))} />
    </Card>
  );
}

// 失败构成：一条 100% 堆叠条看占比，图例给绝对次数；展开后是原始错误码。
function FailureMix({ report }: { report: ErrorReport }) {
  const [showReasons, setShowReasons] = useState(false);
  const classes = report.classes || [];
  const total = classes.reduce((sum, c) => sum + c.count, 0);
  if (!total) return null;
  return (
    <Card
      title={<Heading>{t("失败构成 · {n}", { n: fmtNum(total) })}</Heading>}
      extra={
        <Button variant="outline" size="md" aria-expanded={showReasons} onClick={() => setShowReasons(!showReasons)}>
          {showReasons ? t("收起错误码") : t("展开错误码")}
        </Button>
      }
    >
      {showReasons ? (
        <div className="space-y-2">
          <Collapsible items={report.reasons || []}>
            {(shown) => (
              <ul className="grid grid-cols-1 gap-x-6 gap-y-1.5 sm:grid-cols-2">
                {shown.map((r) => (
                  <li key={r.name} className="flex items-center justify-between gap-2">
                    <span className="flex min-w-0 items-center gap-2">
                      <span className="size-2 shrink-0 rounded-sm" style={{ background: classColor(r.class) }} />
                      <code className="truncate text-caption text-muted-foreground" title={r.name}>
                        {r.name}
                      </code>
                    </span>
                    <span className="shrink-0 text-caption tabular-nums">{fmtNum(r.count)}</span>
                  </li>
                ))}
              </ul>
            )}
          </Collapsible>
        </div>
      ) : (
        <FailureBreakdown classes={classes} />
      )}
    </Card>
  );
}

type SortBy = "failed" | "rate";
type OffenderGroup = "agent" | "squad";
type OffenderRow = {
  id: string;
  name: string;
  workspace: string;
  failed: number;
  total: number;
  classes: Record<string, number>;
};
const ERROR_SORTS: readonly SortBy[] = ["failed", "rate"];
const ERROR_GROUPS: readonly OffenderGroup[] = ["agent", "squad"];

const OFFENDER_GRID = "grid items-center gap-3";
// 名称列 1.4fr、条列 1fr、三个数值列定宽，和排行榜同一套几何。
const OFFENDER_COLS: CSSProperties = {
  minWidth: "fit-content",
  gridTemplateColumns: "minmax(10rem, 1.4fr) minmax(6rem, 1fr) 5rem 5rem 5rem",
};

function offenderRows(rows: AgentFailure[], squads: SquadFailure[], group: OffenderGroup): OffenderRow[] {
  if (group === "squad") {
    return squads.map((r) => ({
      id: r.squad_id,
      name: r.squad_name,
      workspace: r.workspace,
      failed: r.failed,
      total: r.total,
      classes: r.classes,
    }));
  }
  return rows.map((r) => ({
    id: r.agent_id,
    name: r.agent_name,
    workspace: r.workspace,
    failed: r.failed,
    total: r.total,
    classes: r.classes,
  }));
}

// 问题最多的智能体 / 小队：条高按当前排序的指标，条内按失败原因分段。
function Offenders({ rows, squads, squadId = "", onNavigate }: { rows: AgentFailure[]; squads: SquadFailure[]; squadId?: string; onNavigate?: PageProps["onNavigate"] }) {
  const [group, setGroup] = useUrlParam<OffenderGroup>("errGroup", "agent", ERROR_GROUPS);
  const [sortBy, setSortBy] = useUrlParam<SortBy>("errSort", "failed", ERROR_SORTS);
  const [pageParam, setPageParam] = useUrlParam<string>("errPage", "1");
  const [sizeParam, setSizeParam] = useUrlParam<string>("errSize", String(DEFAULT_PAGE_SIZE));
  const page = Math.max(1, Math.floor(Number(pageParam)) || 1);
  const pageSize = Math.min(200, Math.max(1, Math.floor(Number(sizeParam)) || DEFAULT_PAGE_SIZE));
  const setPage = (n: number) => setPageParam(n > 1 ? String(n) : "1");
  const setPageSize = (n: number) => setSizeParam(String(n));
  // 已经筛选了具体小队时，智能体/小队分组切换没有意义（与 Multica 一致隐藏）。
  const canGroup = squads.length > 0 && !(squadId && squadId !== "__standalone__");
  const effectiveGroup: OffenderGroup = canGroup ? group : "agent";
  const items = offenderRows(rows, squads, effectiveGroup);
  const label = effectiveGroup === "squad" ? t("小队") : t("智能体");
  const cardTitle = effectiveGroup === "squad" ? t("问题最多的小队") : t("问题最多的智能体");
  const sorted = sortFailures(items, sortBy);
  // 最大值按全量算，翻页后条的占比不变。
  const max = sortBy === "rate" ? Math.max(...sorted.map(rateOf), 0) : Math.max(...sorted.map((r) => r.failed), 0);
  const pages = Math.max(1, Math.ceil(sorted.length / pageSize));
  const cur = Math.min(page, pages);
  const visible = sorted.slice((cur - 1) * pageSize, cur * pageSize);
  const colClass = (k: SortBy) => "text-right " + (k === sortBy ? "font-medium text-foreground" : "text-muted-foreground");
  return (
    <Card
      title={<Heading>{cardTitle}</Heading>}
      extra={
        <div className="flex flex-wrap items-center gap-2">
          {canGroup ? (
            <Seg
              value={group}
              onChange={(v) => {
                setGroup(v);
                setPage(1);
              }}
              options={[["agent", t("智能体")], ["squad", t("小队")]]}
            />
          ) : null}
          <Seg
            value={sortBy}
            onChange={(v) => {
              setSortBy(v);
              setPage(1);
            }}
            options={[["failed", t("失败数")], ["rate", t("失败率")]]}
          />
        </div>
      }
    >
      <div className={OFFENDER_GRID + " border-b border-table-row-border px-1 py-2 text-caption font-medium text-muted-foreground"} style={OFFENDER_COLS}>
        <span>{label}</span>
        <span />
        <span className={colClass("failed")}>{t("失败数")}</span>
        <span className="text-right">{t("运行数")}</span>
        <span className={colClass("rate")}>{t("失败率")}</span>
      </div>
      <ul className="divide-y divide-table-row-border">
        {visible.map((row) => {
          const pct = max > 0 ? Math.min(100, ((sortBy === "rate" ? rateOf(row) : row.failed) / max) * 100) : 0;
          const segments = CLASS_ORDER.filter((c) => (row.classes?.[c] || 0) > 0);
          return (
            <li key={row.id} className={OFFENDER_GRID + " px-1 py-2"} style={OFFENDER_COLS}>
              <div className="min-w-0">
                {effectiveGroup === "agent" && onNavigate ? (
                  <button
                    type="button"
                    className="block max-w-full truncate text-left text-body font-medium underline-offset-2 hover:text-primary hover:underline"
                    title={t("在运行记录中查看 {name}", { name: row.name })}
                    onClick={() => onNavigate("runs", row.name)}
                  >
                    {row.name}
                  </button>
                ) : (
                  <span className="block truncate text-body font-medium">{row.name}</span>
                )}
                <span className="block truncate text-caption text-muted-foreground">{row.workspace}</span>
              </div>
              <div className="h-2 overflow-hidden rounded-full bg-muted">
                <div
                  className="flex h-full overflow-hidden rounded-full"
                  title={segments.map((c) => classLabel(c) + " " + row.classes[c]).join(" · ")}
                  style={{ width: pct + "%" }}
                >
                  {segments.map((c) => (
                    <div
                      key={c}
                      className="h-full"
                      style={{
                        width: (row.classes[c] / Math.max(1, row.failed)) * 100 + "%",
                        background: classColor(c),
                      }}
                    />
                  ))}
                </div>
              </div>
              <span className={"text-right tabular-nums " + (sortBy === "failed" ? "text-body font-medium" : "text-caption text-muted-foreground")}>
                {fmtNum(row.failed)}
              </span>
              <span className="text-right text-caption tabular-nums text-muted-foreground">{fmtNum(row.total)}</span>
              <span
                title={row.total < MIN_RATE_SAMPLE ? t("运行不足 {n} 次，失败率参考价值有限", { n: MIN_RATE_SAMPLE }) : undefined}
                className={"text-right tabular-nums " + (sortBy === "rate" ? "text-body font-medium" : "text-caption text-muted-foreground")}
              >
                {fmtFailRate(row.failed, row.total)}
              </span>
            </li>
          );
        })}
      </ul>
      <Pager
        total={sorted.length}
        page={cur}
        pageSize={pageSize}
        onPage={setPage}
        onPageSize={(n) => {
          setPageSize(n);
          setPage(1);
        }}
        onExport={() =>
          downloadCSV(
            cardTitle,
            [label, t("工作区"), t("失败数"), t("运行数"), t("失败率")],
            sorted.map((r) => [r.name, r.workspace, r.failed, r.total, fmtFailRate(r.failed, r.total)]),
          )
        }
      />
    </Card>
  );
}

function rateOf(row: OffenderRow) {
  return row.total > 0 ? row.failed / row.total : 0;
}

/**
 * 按所选指标重排，并列时用另一指标打破，保证顺序稳定有意义——
 * 否则等值的行每次渲染都可能换位置。
 *
 * 按失败率排序时小样本沉到末尾（不隐藏：只跑过两次且都失败的智能体
 * 仍是运维想看的事实，只是失败率不该让它排第一）。
 */
function sortFailures(rows: OffenderRow[], sortBy: SortBy): OffenderRow[] {
  if (sortBy === "failed") {
    return [...rows].sort((a, b) => b.failed - a.failed || rateOf(b) - rateOf(a));
  }
  const sample = (r: OffenderRow) => (hasRateSample(r) ? 0 : 1);
  return [...rows].sort((a, b) => sample(a) - sample(b) || rateOf(b) - rateOf(a) || b.failed - a.failed);
}

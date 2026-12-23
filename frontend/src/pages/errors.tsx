// 错误：失败运行有多少、什么时候发生、坏在哪一类、影响谁。
// 口径：只数完成 + 失败的运行；主动取消不是错误，不进失败数也不进失败率分母。
import { useState, type CSSProperties } from "react";
import { AlertTriangle, BarChart3, CircleAlert, Layers, Users } from "lucide-react";
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { getJSON } from "../lib/api";
import { downloadCSV } from "../lib/csv";
import { fmtAxisDate, fmtFailRate, fmtNum, foldFailureWeekly } from "../lib/format";
import { classColor, classLabel, usedClasses, CLASS_ORDER } from "../lib/failure-class";
import type { AgentFailure, ErrorReport, FailureDay, SquadFailure } from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { useUrlParam } from "../lib/url-state";
import { Collapsible } from "../components/blocks";
import { Heading } from "../components/field";
import { DEFAULT_PAGE_SIZE, Pager } from "../components/pager";
import { Button } from "../components/button";
import { Note } from "../components/note";
import { Card, EmptyState, ErrorState, Kpi, KpiStrip, LoadingBar, Seg, Skeleton, rangeOf } from "../components/ui";
import { CHART_AXIS, CHART_BAR_RADIUS, CHART_GRID, CHART_TOOLTIP, axisTicks } from "../components/chart-style";
import type { PageProps, ReportFilterProps } from "./page-props";

// 失败分类的名称与配色在 lib/failure-class.ts，运行监控页共用同一份。
// 失败率排序的最小样本量：运行不足 10 次时失败率没有参考价值
// （1 次运行失败就是 100%），排到前面会误导。与上游 MIN_RATE_SAMPLE 一致。
const MIN_RATE_SAMPLE = 10;

function hasRateSample(row: { total: number }) {
  return row.total >= MIN_RATE_SAMPLE;
}

export function ErrorsPage({ days, reload, noCache, projectId = "", squadId = "" }: PageProps & ReportFilterProps) {
  const { data, error, loading, retry } = useLoad("errors:" + days + ":" + projectId + ":" + squadId + ":" + reload + ":" + noCache, (signal) =>
    getJSON<ErrorReport>("/api/errors", { days, refresh: noCache, project_id: projectId, squad_id: squadId, signal }),
  );
  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton cards={3} />;
  const t = data.totals;
  const agents = data.by_agent || [];
  const squads = data.by_squad || [];
  const worst = agents[0];
  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <KpiStrip cols={3}>
        <Kpi
          label={`失败运行 · ${days}天`}
          value={fmtNum(t.failed)}
          icon={<AlertTriangle className="size-3.5" />}
          hint={`完成 + 失败共 ${fmtNum(t.total)} 次`}
        />
        <Kpi
          label={`失败率 · ${days}天`}
          value={fmtFailRate(t.failed, t.total)}
          icon={<CircleAlert className="size-3.5" />}
          hint={`${fmtNum(t.total)} 次中失败 ${fmtNum(t.failed)} 次`}
        />
        <Kpi
          label={`受影响智能体 · ${days}天`}
          value={fmtNum(agents.length)}
          icon={<Users className="size-3.5" />}
          hint={worst ? `最多 ${worst.agent_name} · ${fmtNum(worst.failed)} 次` : "没有智能体失败"}
        />
      </KpiStrip>
      {/* 失败率口径全站只在这里说明一次：失败 ÷（完成 + 失败），取消不进分母。 */}
      <Note>失败率不含已取消的运行；失败数包含未启动即失败的运行（如排队超时），因此会多于用量页的失败运行数。</Note>
      {t.total > 0 && t.total < MIN_RATE_SAMPLE ? (
        <Note tone="warn">所选时间范围内运行不足 {MIN_RATE_SAMPLE} 次，失败率参考价值有限。</Note>
      ) : null}
      {t.failed === 0 ? (
        <Card>
          <EmptyState title={projectId || squadId ? "当前筛选条件下没有失败的运行" : "所选时间范围内没有失败的运行"} />
        </Card>
      ) : (
        <>
          <ErrorTrend daily={data.daily || []} days={days} />
          <FailureMix report={data} />
          <Offenders rows={agents} squads={squads} />
        </>
      )}
    </div>
  );
}

function ErrorTrend({ daily, days }: { daily: FailureDay[]; days: number }) {
  const range = rangeOf(days);
  const weeklyOnly = range.daily === false;
  const [dim, setDim] = useState<"daily" | "weekly">(weeklyOnly ? "weekly" : "daily");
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
      title={<Heading icon={BarChart3}>{grain === "weekly" ? "每周错误" : "每日错误"}</Heading>}
      extra={
        range.weekly && !weeklyOnly ? (
          <Seg value={dim} onChange={setDim} options={[["daily", "按天"], ["weekly", "按周"]]} />
        ) : null
      }
    >
      <div className="mb-2 flex flex-wrap gap-3 text-caption text-muted-foreground">
        {classes.map((c) => (
          <span key={c} className="inline-flex items-center gap-1.5">
            <span className="size-2 rounded-sm" style={{ background: classColor(c) }} />
            {classLabel(c)}
          </span>
        ))}
      </div>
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
                    <div className="mt-1 font-medium">失败 {fmtNum(row.failed)} · 错误率 {fmtFailRate(row.failed, row.total)}</div>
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
      title={<Heading icon={Layers}>失败构成 · {fmtNum(total)}</Heading>}
      extra={
        <Button variant="outline" size="sm" onClick={() => setShowReasons(!showReasons)}>
          {showReasons ? "收起错误码" : "展开错误码"}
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
        <div className="space-y-2.5">
          <div className="flex h-2 w-full overflow-hidden rounded-full bg-muted">
            {classes.map((c) => (
              <div
                key={c.name}
                className="h-full"
                title={`${classLabel(c.name)} ${fmtNum(c.count)}`}
                style={{ width: `${(c.count / total) * 100}%`, backgroundColor: classColor(c.name) }}
              />
            ))}
          </div>
          <ul className="flex flex-wrap items-center gap-x-4 gap-y-1.5">
            {classes.map((c) => (
              <li key={c.name} className="flex items-center gap-1.5">
                <span className="size-2 shrink-0 rounded-sm" style={{ background: classColor(c.name) }} />
                <span className="text-caption">{classLabel(c.name)}</span>
                <span className="text-caption tabular-nums text-muted-foreground">{fmtNum(c.count)}</span>
              </li>
            ))}
          </ul>
        </div>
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
function Offenders({ rows, squads }: { rows: AgentFailure[]; squads: SquadFailure[] }) {
  const [group, setGroup] = useUrlParam<OffenderGroup>("errGroup", "agent", ERROR_GROUPS);
  const [sortBy, setSortBy] = useUrlParam<SortBy>("errSort", "failed", ERROR_SORTS);
  const [pageParam, setPageParam] = useUrlParam<string>("errPage", "1");
  const [sizeParam, setSizeParam] = useUrlParam<string>("errSize", String(DEFAULT_PAGE_SIZE));
  const page = Math.max(1, Math.floor(Number(pageParam)) || 1);
  const pageSize = Math.min(200, Math.max(1, Math.floor(Number(sizeParam)) || DEFAULT_PAGE_SIZE));
  const setPage = (n: number) => setPageParam(n > 1 ? String(n) : "1");
  const setPageSize = (n: number) => setSizeParam(String(n));
  const canGroup = squads.length > 0;
  const effectiveGroup: OffenderGroup = canGroup ? group : "agent";
  const items = offenderRows(rows, squads, effectiveGroup);
  const label = effectiveGroup === "squad" ? "小队" : "智能体";
  const sorted = sortFailures(items, sortBy);
  // 最大值按全量算，翻页后条的占比不变。
  const max = sortBy === "rate" ? Math.max(...sorted.map(rateOf), 0) : Math.max(...sorted.map((r) => r.failed), 0);
  const pages = Math.max(1, Math.ceil(sorted.length / pageSize));
  const cur = Math.min(page, pages);
  const visible = sorted.slice((cur - 1) * pageSize, cur * pageSize);
  const colClass = (k: SortBy) => "text-right " + (k === sortBy ? "font-medium text-foreground" : "text-muted-foreground");
  return (
    <Card
      title={<Heading icon={Users}>{"问题最多的" + label}</Heading>}
      extra={
        <div className="flex flex-wrap items-center gap-2">
          {canGroup ? (
            <Seg
              value={group}
              onChange={(v) => {
                setGroup(v);
                setPage(1);
              }}
              options={[["agent", "智能体"], ["squad", "小队"]]}
            />
          ) : null}
          <Seg
            value={sortBy}
            onChange={(v) => {
              setSortBy(v);
              setPage(1);
            }}
            options={[["failed", "失败数"], ["rate", "失败率"]]}
          />
        </div>
      }
    >
      <div className={OFFENDER_GRID + " border-b border-table-row-border px-1 py-2 text-caption font-medium text-muted-foreground"} style={OFFENDER_COLS}>
        <span>{label}</span>
        <span />
        <span className={colClass("failed")}>失败数</span>
        <span className="text-right">运行数</span>
        <span className={colClass("rate")}>失败率</span>
      </div>
      <ul className="divide-y divide-table-row-border">
        {visible.map((row) => {
          const pct = max > 0 ? Math.min(100, ((sortBy === "rate" ? rateOf(row) : row.failed) / max) * 100) : 0;
          const segments = CLASS_ORDER.filter((c) => (row.classes?.[c] || 0) > 0);
          return (
            <li key={row.id} className={OFFENDER_GRID + " px-1 py-2"} style={OFFENDER_COLS}>
              <div className="min-w-0">
                <span className="block truncate text-body font-medium">{row.name}</span>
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
                title={row.total < MIN_RATE_SAMPLE ? "运行不足 " + MIN_RATE_SAMPLE + " 次，失败率参考价值有限" : undefined}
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
            "问题最多的" + label,
            [label, "工作区", "失败数", "运行数", "失败率"],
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

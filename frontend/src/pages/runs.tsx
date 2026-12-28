// 运行记录：按任务查看每次运行的时间、智能体、模型、耗时、Token 与费用明细。
import { useState } from "react";
import { ChevronDown, ChevronRight } from "lucide-react";
import { Bar, BarChart, CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { getJSON } from "../lib/api";
import { fmtHitRate, fmtNum, fmtPct, fmtTime, fmtUsd } from "../lib/format";
import { buildRunCostSeries, buildRunCumulativeRows, buildRunSeriesView, type RunChartRow, type RunCostPoint, type RunGroupBy } from "../lib/run-chart";
import type { IssueRunDetail, RunIssueRow, RunList, TaskRun } from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { StatusPill } from "../components/blocks";
import { Button } from "../components/button";
import { CHART_AXIS, CHART_BAR_RADIUS, CHART_GRID, axisTicks } from "../components/chart-style";
import { Heading } from "../components/field";
import { RunTimeline } from "../components/run-timeline";
import { Modal } from "../components/console";
import { TableCard } from "../components/section";
import { PagedTable, type Col } from "../components/table";
import { ErrorState, Kpi, KpiStrip, LoadingBar, SearchBox, Seg, Skeleton } from "../components/ui";
import { getLocale, t } from "../i18n";
import type { PageProps, SearchProps } from "./page-props";

const STATUS_LABEL: Record<string, string> = {
  completed: t("完成"),
  failed: t("失败"),
  cancelled: t("取消"),
};

function fmtSeconds(seconds: number) {
  const v = Math.max(0, Math.round(seconds || 0));
  if (v < 60) return v + "s";
  if (v < 3600) return Math.floor(v / 60) + "m " + (v % 60) + "s";
  const h = Math.floor(v / 3600);
  const m = Math.floor((v % 3600) / 60);
  return h + "h " + m + "m";
}

function fmtHour(value?: string) {
  if (!value) return "—";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return "—";
  return d.toLocaleTimeString(getLocale(), { hour12: false, hour: "2-digit", minute: "2-digit" });
}

function dayKey(value: string) {
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return "";
  return [d.getFullYear(), String(d.getMonth() + 1).padStart(2, "0"), String(d.getDate()).padStart(2, "0")].join("-");
}

function dayLabel(value: string) {
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return t("未知日期");
  const now = new Date();
  const key = dayKey(value);
  if (key === dayKey(now.toISOString())) return t("今天");
  if (key === dayKey(new Date(now.getTime() - 86400000).toISOString())) return t("昨天");
  return d.toLocaleDateString(getLocale(), { month: "short", day: "numeric" });
}

function fmtTimeRange(run: TaskRun) {
  const start = fmtHour(run.started_at);
  const end = fmtHour(run.completed_at);
  return start === end ? start : start + "–" + end;
}

function RunDetail({ run }: { run: TaskRun }) {
  const parts = [
    { key: "input", label: t("输入"), tokens: run.input_tokens, cost: run.cost_breakdown.input },
    { key: "output", label: t("输出"), tokens: run.output_tokens, cost: run.cost_breakdown.output },
    { key: "cache_read", label: t("缓存读取"), tokens: run.cache_read_tokens, cost: run.cost_breakdown.cache_read },
    { key: "cache_write", label: t("缓存写入"), tokens: run.cache_write_tokens, cost: run.cost_breakdown.cache_write },
  ];
  const maxCost = Math.max(...parts.map((p) => p.cost), 0);
  return (
    <div className="border-t border-border bg-muted/20 px-3 py-3">
      <div className="grid gap-4 md:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)]">
        <div>
          <p className="text-caption font-medium text-muted-foreground">{t("费用明细")}</p>
          {run.has_usage ? (
            <div className="mt-2 space-y-1.5">
              {parts.map((item) => (
                <div key={item.key} className="flex items-center gap-2 text-caption">
                  <span className="w-16 shrink-0 text-muted-foreground">{item.label}</span>
                  <div className="h-1.5 min-w-12 flex-1 overflow-hidden rounded-full bg-muted">
                    <div
                      className="h-full rounded-full bg-primary/70"
                      style={{ width: maxCost > 0 ? Math.round((item.cost / maxCost) * 100) + "%" : "0%" }}
                    />
                  </div>
                  <span className="w-16 shrink-0 text-right tabular-nums text-muted-foreground">{fmtNum(item.tokens)}</span>
                  <span className="w-16 shrink-0 text-right tabular-nums">{fmtUsd(item.cost)}</span>
                </div>
              ))}
              <div className="flex items-center justify-between border-t border-border pt-1.5 text-caption">
                <span className="font-medium">{t("合计")}</span>
                <span className="tabular-nums">
                  {fmtNum(run.total_tokens)} Token · {fmtUsd(run.cost_usd)}
                </span>
              </div>
            </div>
          ) : (
            <p className="mt-2 text-caption text-muted-foreground">{t("本次运行未上报用量。")}</p>
          )}
        </div>
        <dl className="space-y-1.5 text-caption">
          <div className="flex gap-2">
            <dt className="w-16 shrink-0 text-muted-foreground">{t("状态")}</dt>
            <dd>
              {STATUS_LABEL[run.status] || run.status || "—"}
              {run.failure_reason ? <span className="text-muted-foreground"> · {run.failure_reason}</span> : null}
            </dd>
          </div>
          <div className="flex gap-2">
            <dt className="w-16 shrink-0 text-muted-foreground">{t("智能体")}</dt>
            <dd className="min-w-0 break-words">{run.agent || "—"}</dd>
          </div>
          <div className="flex gap-2">
            <dt className="w-16 shrink-0 text-muted-foreground">{t("模型")}</dt>
            <dd className="min-w-0 break-words">
              {run.models.length
                ? run.models
                    .map((m) =>
                      t("{model}{unpriced} {tokens} · {cost}", {
                        model: m.model || t("未上报"),
                        unpriced: m.unpriced ? t("（未维护价格）") : "",
                        tokens: fmtNum(m.total_tokens),
                        cost: fmtUsd(m.cost_usd),
                      }),
                    )
                    .join(t("；"))
                : "—"}
            </dd>
          </div>
          <div className="flex gap-2">
            <dt className="w-16 shrink-0 text-muted-foreground">{t("缓存")}</dt>
            <dd>
              {t("命中率 {rate}", { rate: fmtHitRate(run.cache_hit_rate) })}
              {run.cache_savings_usd > 0 ? t(" · 节省 {cost}", { cost: fmtUsd(run.cache_savings_usd) }) : ""}
            </dd>
          </div>
          <div className="flex gap-2">
            <dt className="w-16 shrink-0 text-muted-foreground">{t("时间")}</dt>
            <dd>{fmtTimeRange(run)}</dd>
          </div>
        </dl>
      </div>
      {(run.unpriced_models || []).length ? (
        <p className="mt-3 text-caption text-muted-foreground">
          {t("没有维护价格的模型：{models}；Token 已计入，费用未计入。", { models: (run.unpriced_models || []).join(t("、")) })}
        </p>
      ) : null}
    </div>
  );
}

function RunRow({ run, open, onToggle }: { run: TaskRun; open: boolean; onToggle: () => void }) {
  const primaryModel = run.models[0]?.model || "—";
  const modelTitle = run.models.map((m) => m.model).filter(Boolean).join(t("、"));
  const status = STATUS_LABEL[run.status] || run.status;
  return (
    <div className="overflow-hidden rounded-xl border border-surface-border">
      <button
        type="button"
        onClick={onToggle}
        className="grid w-full grid-cols-[3rem_minmax(0,1fr)_7rem_7rem_3.5rem_4rem_4.5rem_5rem] items-center gap-2 px-3 py-2 text-left hover:bg-muted/40"
      >
        <span className="text-caption tabular-nums text-muted-foreground">{fmtHour(run.started_at)}</span>
        <span className="min-w-0 truncate text-label" title={run.trigger}>
          {run.trigger || t("运行")}
        </span>
        <span className="min-w-0 truncate text-caption text-muted-foreground" title={run.agent}>
          {run.agent || "—"}
        </span>
        <span className="min-w-0 truncate font-mono text-caption text-muted-foreground" title={modelTitle}>
          {primaryModel}
        </span>
        <span className="text-right text-caption tabular-nums">{fmtSeconds(run.run_seconds)}</span>
        {run.has_usage ? (
          <>
            <span className="text-right text-caption tabular-nums">{fmtNum(run.total_tokens)}</span>
            <span className="text-right text-label font-medium tabular-nums">{fmtUsd(run.cost_usd)}</span>
          </>
        ) : (
          <span className="col-span-2 text-right text-caption text-muted-foreground">{t("未上报用量")}</span>
        )}
        <span className="flex items-center justify-end gap-1">
          {run.status !== "completed" ? (
            <span title={status}>
              <StatusPill tone={run.status === "failed" ? "danger" : "muted"}>{status}</StatusPill>
            </span>
          ) : null}
          {open ? <ChevronDown className="size-3.5 shrink-0 text-muted-foreground" /> : <ChevronRight className="size-3.5 shrink-0 text-muted-foreground" />}
        </span>
      </button>
      {open ? <RunDetail run={run} /> : null}
    </div>
  );
}

function RunHistory({ data, openRun, setOpenRun }: { data: IssueRunDetail; openRun: string; setOpenRun: (id: string) => void }) {
  const groups: { key: string; label: string; runs: TaskRun[] }[] = [];
  for (const run of data.runs || []) {
    const key = dayKey(run.started_at);
    const last = groups[groups.length - 1];
    if (last && last.key === key) last.runs.push(run);
    else groups.push({ key, label: dayLabel(run.started_at), runs: [run] });
  }
  if (!groups.length) return <p className="py-6 text-center text-caption text-muted-foreground">{t("当前时间范围内没有运行记录。")}</p>;
  return (
    <div className="space-y-4">
      {groups.map((g) => {
        const tokens = g.runs.reduce((n, r) => n + r.total_tokens, 0);
        const cost = g.runs.reduce((n, r) => n + r.cost_usd, 0);
        const seconds = g.runs.reduce((n, r) => n + r.run_seconds, 0);
        return (
          <section key={g.key}>
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border pb-1.5">
              <span className="text-label font-medium">{g.label}</span>
              <span className="text-caption tabular-nums text-muted-foreground">
                {t("{runs} 次运行 · {duration} · {tokens} Token · {cost}", { runs: g.runs.length, duration: fmtSeconds(seconds), tokens: fmtNum(tokens), cost: fmtUsd(cost) })}
              </span>
            </div>
            <div className="mt-2 space-y-1.5">
              {g.runs.map((run) => (
                <RunRow key={run.run_id} run={run} open={openRun === run.run_id} onToggle={() => setOpenRun(openRun === run.run_id ? "" : run.run_id)} />
              ))}
            </div>
          </section>
        );
      })}
    </div>
  );
}

type CostView = "runs" | "cumulative";
const RUN_GROUP_OPTIONS: Array<[RunGroupBy, string]> = [
  ["type", t("按类型")],
  ["model", t("按模型")],
  ["agent", t("按智能体")],
];
const RUN_PALETTE = ["var(--chart-1)", "var(--chart-2)", "var(--chart-4)", "var(--chart-3)"];

function runSegmentColor(groupBy: RunGroupBy, label: string, index: number) {
  if (groupBy === "type") {
    if (label === t("输入")) return "var(--chart-1)";
    if (label === t("输出")) return "var(--chart-2)";
    if (label === t("缓存读取")) return "var(--chart-4)";
    if (label === t("缓存写入")) return "var(--chart-3)";
    return "var(--muted-foreground)";
  }
  if (label === t("其他")) return "var(--muted-foreground)";
  return RUN_PALETTE[index % RUN_PALETTE.length];
}

function RunCostTooltip({
  point,
  row,
  view,
  labels,
  colors,
  groupBy,
}: {
  point: RunCostPoint;
  row?: RunChartRow;
  view: CostView;
  labels: string[];
  colors: string[];
  groupBy: RunGroupBy;
}) {
  return (
    <div className="rounded-lg border border-surface-border bg-popover px-3 py-2 text-caption shadow-[var(--floating-shadow)]">
      <div className="mb-1 font-medium">
        {fmtTime(point.started_at)}
        {point.status ? " · " + (STATUS_LABEL[point.status] || point.status) : ""}
      </div>
      {view === "runs" ? (
        <>
          {labels.map((label, index) => {
            const value = Number(row?.["s" + index] || 0);
            if (value === 0 && groupBy !== "type" && labels.length > 1) return null;
            return (
              <div key={label} className="flex items-center gap-1.5">
                <span className="size-2 rounded-sm" style={{ background: colors[index] }} />
                {label} {fmtUsd(value)}
              </div>
            );
          })}
          <div className="mt-1 font-medium">{t("本次 {cost}", { cost: fmtUsd(point.total) })}</div>
        </>
      ) : (
        <>
          <div>{t("本次 {cost}", { cost: fmtUsd(point.total) })}</div>
          <div className="mt-1 font-medium">{t("累计 {cost}", { cost: fmtUsd(point.cumulative) })}</div>
        </>
      )}
    </div>
  );
}

function RunCostChart({ runs }: { runs: TaskRun[] }) {
  const [view, setView] = useState<CostView>("runs");
  const [groupBy, setGroupBy] = useState<RunGroupBy>("type");
  const points = buildRunCostSeries(runs);
  if (!points.length) return null;
  const hasCost = points.some((point) => point.total > 0);
  const ticks = axisTicks(points.map((point) => point.label), 6);
  const series = buildRunSeriesView(points, groupBy);
  const colors = series.labels.map((label, index) => runSegmentColor(groupBy, label, index));
  const barRows = series.rows;
  const cumulativeRows = buildRunCumulativeRows(points);
  return (
    <section className="rounded-xl border border-surface-border p-4" aria-label={t("费用走势")}>
      <div className="mb-2 flex flex-wrap items-start justify-between gap-2">
        <div>
          <h3 className="text-label font-medium">{t("费用走势")}</h3>
          <p className="text-caption text-muted-foreground">{t("按运行开始顺序汇总，未上报用量的运行按 0 计。")}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {view === "runs" ? <Seg value={groupBy} onChange={setGroupBy} options={RUN_GROUP_OPTIONS} /> : null}
          <Seg value={view} onChange={setView} options={[["runs", t("按次")], ["cumulative", t("累计")]]} />
        </div>
      </div>
      {hasCost ? (
        <>
          <div className="mb-2 flex flex-wrap items-center gap-3 text-caption text-muted-foreground">
            {view === "runs" ? (
              series.labels.map((label, index) => (
                <span key={label} className="inline-flex items-center gap-1.5">
                  <span className="size-2 rounded-sm" style={{ background: colors[index] }} />
                  {label}
                </span>
              ))
            ) : (
              <span className="inline-flex items-center gap-1.5">
                <span className="size-2 rounded-sm" style={{ background: "var(--chart-1)" }} />
                {t("累计费用")}
              </span>
            )}
            <span className="ml-auto">{t("共 {n} 次运行", { n: points.length })}</span>
          </div>
          <div className="h-52 min-w-0" role="img" aria-label={view === "runs" ? t("每次运行费用柱状图") : t("累计费用趋势图")}>
            <ResponsiveContainer width="100%" height="100%">
              {view === "runs" ? (
                <BarChart data={barRows} margin={{ left: 0, right: 32, top: 8, bottom: 0 }} accessibilityLayer>
                  <CartesianGrid {...CHART_GRID} />
                  <XAxis dataKey="label" {...CHART_AXIS} ticks={ticks} interval={0} />
                  <YAxis {...CHART_AXIS} width="auto" tickFormatter={(value: number) => fmtUsd(value)} />
                  <Tooltip
                    cursor={{ fill: "var(--muted)" }}
                    content={({ payload }) => {
                      const row = payload?.[0]?.payload as RunChartRow | undefined;
                      const point = row ? points[row.idx] : undefined;
                      return point ? (
                        <RunCostTooltip point={point} row={row} view="runs" labels={series.labels} colors={colors} groupBy={groupBy} />
                      ) : null;
                    }}
                  />
                  {series.labels.map((label, index) => (
                    <Bar
                      key={label}
                      dataKey={"s" + index}
                      stackId="run-cost"
                      fill={colors[index]}
                      isAnimationActive={false}
                      radius={index === series.labels.length - 1 ? CHART_BAR_RADIUS : [0, 0, 0, 0]}
                    />
                  ))}
                </BarChart>
              ) : (
                <LineChart data={cumulativeRows} margin={{ left: 0, right: 32, top: 8, bottom: 0 }} accessibilityLayer>
                  <CartesianGrid {...CHART_GRID} />
                  <XAxis dataKey="label" {...CHART_AXIS} ticks={ticks} interval={0} />
                  <YAxis {...CHART_AXIS} width="auto" tickFormatter={(value: number) => fmtUsd(value)} />
                  <Tooltip
                    cursor={{ stroke: "var(--border)" }}
                    content={({ payload }) => {
                      const row = payload?.[0]?.payload as RunChartRow | undefined;
                      const point = row ? points[row.idx] : undefined;
                      return point ? (
                        <RunCostTooltip point={point} row={row} view="cumulative" labels={[]} colors={[]} groupBy={groupBy} />
                      ) : null;
                    }}
                  />
                  <Line
                    type="stepAfter"
                    dataKey="cumulative"
                    stroke="var(--chart-1)"
                    strokeWidth={2}
                    dot={{ r: 2.5, fill: "var(--chart-1)", strokeWidth: 0 }}
                    activeDot={{ r: 4 }}
                    isAnimationActive={false}
                  />
                </LineChart>
              )}
            </ResponsiveContainer>
          </div>
        </>
      ) : (
        <p className="py-8 text-center text-caption text-muted-foreground">{t("当前运行尚未产生费用数据。")}</p>
      )}
    </section>
  );
}

function RunDetailModal({ issue, days, onClose }: { issue: RunIssueRow; days: number; onClose: () => void }) {
  const [openRun, setOpenRun] = useState("");
  const { data, error, loading, retry } = useLoad<IssueRunDetail>("run:" + issue.issue_id + ":" + days, (signal) =>
    getJSON<IssueRunDetail>("/api/runs/" + issue.issue_id, { days, signal }),
  );
  const description = data ? data.identifier + " · " + data.title : issue.identifier + " · " + issue.title;
  return (
    <Modal
      title={t("运行记录")}
      description={description}
      onClose={onClose}
      wide
      footer={
        <Button variant="outline" size="md" onClick={onClose}>
          {t("关闭")}
        </Button>
      }
    >
      <div className="space-y-4">
        <LoadingBar active={loading} />
        {error ? (
          <ErrorState message={error} onRetry={retry} />
        ) : !data ? (
          <Skeleton />
        ) : (
          <>
            <KpiStrip cols={5} radius="xl">
              <Kpi
                label={t("已花费")}
                value={fmtUsd(data.totals.cost_usd)}
                hint={data.totals.unpriced_models?.length ? t("含未维护价格的模型") : t("含供应商报价与估算")}
              />
              <Kpi
                label="Token"
                value={fmtNum(data.totals.total_tokens)}
                hint={data.totals.total_tokens > 0 ? t("{pct} 来自缓存", { pct: fmtPct(data.totals.cache_read_tokens / data.totals.total_tokens) }) : t("暂无用量")}
              />
              <Kpi label={t("输出")} value={fmtNum(data.totals.output_tokens)} hint={t("输入 {n}", { n: fmtNum(data.totals.input_tokens) })} />
              <Kpi label={t("智能体工作")} value={fmtSeconds(data.totals.run_seconds)} hint={t("历时 {duration}", { duration: fmtSeconds(data.totals.elapsed_seconds) })} />
              <Kpi
                label={t("运行数")}
                value={fmtNum(data.totals.runs)}
                hint={
                  data.totals.failed || data.totals.cancelled
                    ? [
                        data.totals.failed ? t("失败 {n}", { n: fmtNum(data.totals.failed) }) : "",
                        data.totals.cancelled ? t("取消 {n}", { n: fmtNum(data.totals.cancelled) }) : "",
                      ]
                        .filter(Boolean)
                        .join(" · ")
                    : t("全部完成")
                }
              />
            </KpiStrip>
            {data.totals.unpriced_models?.length ? (
              <p className="text-caption text-muted-foreground">
                {t("没有维护价格的模型：{models}；Token 已计入，费用未计入。", { models: data.totals.unpriced_models.join(t("、")) })}
              </p>
            ) : null}
            <RunCostChart runs={data.runs || []} />
            <RunTimeline runs={data.runs || []} onSelect={(id) => setOpenRun(id)} />
            <RunHistory data={data} openRun={openRun} setOpenRun={setOpenRun} />
          </>
        )}
      </div>
    </Modal>
  );
}

export function RunsPage({ days, reload, noCache, query, onQuery }: PageProps & SearchProps) {
  const { data, error, loading, retry } = useLoad<RunList>("runs:" + days + ":" + reload + ":" + noCache, (signal) =>
    getJSON<RunList>("/api/runs", { days, refresh: noCache, signal }),
  );
  const [selected, setSelected] = useState<RunIssueRow | null>(null);
  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton />;

  const all = data.items || [];
  const q = query.trim().toLowerCase();
  const rows = all.filter((x) =>
    !q ? true : [x.identifier, x.title, x.workspace, x.project, x.agent].join(" ").toLowerCase().includes(q),
  );
  const summary = data.summary;
  const totalRuns = summary ? summary.runs : all.reduce((n, x) => n + x.runs, 0);
  const totalFailed = summary ? summary.failed : all.reduce((n, x) => n + x.failed, 0);
  const totalSeconds = summary ? summary.run_seconds : all.reduce((n, x) => n + x.run_seconds, 0);
  const cleanTasks = summary ? summary.clean_tasks : all.filter((x) => !x.failed && !x.cancelled).length;
  const cols: Col<RunIssueRow>[] = [
    {
      key: "title",
      label: t("任务"),
      width: "21.6%",
      sort: (x) => x.title,
      cell: (x) => (
        <div className="min-w-0 max-w-[26rem]">
          <div className="flex items-center gap-2">
            <span className="font-mono text-caption text-muted-foreground">{x.identifier}</span>
            {x.failed ? <StatusPill tone="danger">{t("失败 {n}", { n: fmtNum(x.failed) })}</StatusPill> : null}
            {x.cancelled ? <StatusPill tone="muted">{t("取消 {n}", { n: fmtNum(x.cancelled) })}</StatusPill> : null}
          </div>
          <div className="truncate font-medium" title={x.title}>
            {x.title || t("（无标题）")}
          </div>
        </div>
      ),
    },
    { key: "workspace", label: t("工作区"), width: "15.4%", sort: (x) => x.workspace, cell: (x) => <span className="whitespace-nowrap">{x.workspace || "—"}</span> },
    { key: "project", label: t("项目"), width: "12%", sort: (x) => x.project || "", cell: (x) => <span className="block max-w-40 truncate" title={x.project}>{x.project || "—"}</span> },
    { key: "agent", label: t("智能体"), width: "15.1%", sort: (x) => x.agent || "", cell: (x) => <span className="block max-w-40 truncate" title={x.agent}>{x.agent || "—"}</span> },
    { key: "runs", label: t("运行数"), width: "9%", align: "right", sort: (x) => x.runs, cell: (x) => fmtNum(x.runs) },
    { key: "run_seconds", label: t("耗时"), width: "8.9%", align: "right", sort: (x) => x.run_seconds, cell: (x) => fmtSeconds(x.run_seconds) },
    { key: "last_run_at", label: t("最近运行"), width: "18%", sort: (x) => x.last_run_at || "", cell: (x) => <span className="whitespace-nowrap">{fmtTime(x.last_run_at)}</span> },
  ];

  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <KpiStrip cols={4}>
        <Kpi label={t("任务数")} value={fmtNum(data.total ?? all.length)} hint={t("近 {days} 天有运行记录", { days })} />
        <Kpi label={t("运行数")} value={fmtNum(totalRuns)} hint={t("失败 {n} 次", { n: fmtNum(totalFailed) })} />
        <Kpi label={t("智能体工作")} value={fmtSeconds(totalSeconds)} hint={t("已结束运行的执行时长合计")} />
        <Kpi label={t("正常任务")} value={fmtNum(cleanTasks)} hint={t("无失败或取消记录")} />
      </KpiStrip>
      <TableCard
        title={<Heading>{t("任务列表")}</Heading>}
        extra={
          (data.total ?? all.length) > all.length ? (
            <span className="text-caption text-muted-foreground">{t("显示最近 {n} 个", { n: fmtNum(all.length) })}</span>
          ) : undefined
        }
        toolbar={
          <SearchBox
            value={query}
            onChange={onQuery}
            placeholder={t("搜索任务 / 工作区 / 项目 / 智能体")}
            total={data.total ?? all.length}
            shown={rows.length}
          />
        }
      >
        <PagedTable
          rows={rows}
          rowKey={(x) => x.issue_id}
          cols={cols}
          onRow={(x) => setSelected(x)}
          exportName={t("运行记录")}
          rowActions={(x) => [{ label: t("复制任务编号"), value: x.issue_id }]}
          csv={(x) => [x.identifier, x.title, x.workspace, x.project || "", x.agent || "", x.runs, x.failed, x.cancelled, x.run_seconds, x.last_run_at]}
        />
      </TableCard>
      {selected ? <RunDetailModal issue={selected} days={days} onClose={() => setSelected(null)} /> : null}
    </div>
  );
}

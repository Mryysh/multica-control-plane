import { Fragment, useState, type CSSProperties, type ReactNode } from "react";
import { ArrowDown, ArrowUp, ArrowUpDown, ChevronDown, ChevronRight, Cloud, Gauge, HardDrive } from "lucide-react";
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { t } from "../i18n";
import { fmtAxisDate, fmtDur, fmtHitRate, fmtNum, fmtPct, fmtUsd, foldWeekly, unpricedLabel, weekdays } from "../lib/format";
import type { NamedUsage, Page, SquadMemberUsage, StatsTab, UsageReport, UsageTotals } from "../lib/types";
import { downloadCSV } from "../lib/csv";
import { dvCat, sharePercent, topWithOther } from "../lib/share";
import { BarList, BarTitle, type BarItem } from "./bars";
import { Button } from "./button";
import { CHART_AXIS, CHART_BAR_RADIUS, CHART_GRID, CHART_TOOLTIP, axisTicks } from "./chart-style";
import { ShareBar, ShareLegend } from "./share-bar";
import { DEFAULT_PAGE_SIZE, Pager } from "./pager";
import { Heading } from "./field";
import { Note } from "./note";
import { Delta, EmptyState, Kpi, KpiStrip, Seg, rangeOf } from "./ui";
import { Card } from "./ui";
import { SearchSelect, type SearchSelectOption } from "./search-select";
import { TableCard, ToolbarRow } from "./section";
import { SquadMemberBreakdown } from "./squad-members";
import { SummaryBar, SummaryHero, SummaryLegend, SummaryTile, SummaryTiles, type SummaryTone } from "./summary";

type Metric = "tokens" | "cost" | "run" | "tasks";
type Dim = "member" | "agent" | "workspace" | "model" | "provider" | "project" | "squad" | "runtime";

// 供应商维度只有用量侧：一个任务可能跨多个供应商，补运行数与耗时会重复计数，
// 所以这两列留空，切到该维度时排序落回 Token 降序。
const COST_ONLY_DIMS: Dim[] = ["provider"];

const METRIC_LABEL: Record<Metric, string> = { tokens: "Token", cost: t("费用"), run: t("耗时"), tasks: t("运行数") };

// 运行的三种状态。完成 = 总数 - 取消 - 失败，三者相加等于运行数。
function runBreakdown(totals?: UsageTotals) {
  if (!totals) return "";
  const completed = Math.max(0, (totals.tasks || 0) - (totals.failed_tasks || 0) - (totals.cancelled_tasks || 0));
  const parts = [t("完成 {n}", { n: fmtNum(completed) })];
  if (totals.cancelled_tasks) parts.push(t("取消 {n}", { n: fmtNum(totals.cancelled_tasks) }));
  if (totals.failed_tasks) parts.push(t("失败 {n}", { n: fmtNum(totals.failed_tasks) }));
  return parts.join(" · ");
}

function metricOf(x: NamedUsage, metric: Metric) {
  if (metric === "tokens") return x.total_tokens || 0;
  if (metric === "cost") return x.cost_usd || 0;
  if (metric === "run") return x.run_seconds || 0;
  return x.tasks || 0;
}

// Token / 费用是计量值：一次都没上报过用量时写「—」，
// 有部分运行没上报时加 ≥（与 Multica 排行榜同一写法）。
function fmtMetric(x: NamedUsage, metric: Metric) {
  if (metric === "run") return fmtDur(x.run_seconds);
  if (metric === "tasks") return fmtNum(x.tasks);
  if (!x.total_tokens && !x.cost_usd) return "—";
  const prefix = x.tasks_without_usage ? "≥" : "";
  return metric === "cost" ? `${prefix}${fmtUsd(x.cost_usd)}` : `${prefix}${fmtNum(x.total_tokens)}`;
}

function fmtByMetric(v: number, metric: Metric) {
  if (metric === "cost") return fmtUsd(v);
  if (metric === "run") return fmtDur(v);
  return fmtNum(v);
}

// 跨页跳转：与 App 的 goto 同签名，可带统计页签与页内筛选参数（如 dim / status）。
type Navigate = (page: Page, q?: string, tab?: StatsTab, extra?: Record<string, string>) => void;

// 需要关注：只列能直接数出来的异常，每项跳到对应页；没有异常就不显示。
type AlertItem = { key: string; label: string; page: Page; q?: string; tab?: StatsTab; extra?: Record<string, string> };

function alertsOf(u: UsageReport): AlertItem[] {
  const items: AlertItem[] = [];
  const totals = u.totals;
  if (totals?.failed_tasks) items.push({ key: "failed", label: t("{n} 次运行失败", { n: fmtNum(totals.failed_tasks) }), page: "stats", tab: "errors" });
  // 离线运行时去运行时页的「离线」筛选；智能体页没有离线筛选，搜 "offline" 命中不了任何记录。
  if (u.runtime?.offline) items.push({ key: "offline", label: t("{n} 台运行时离线", { n: fmtNum(u.runtime.offline) }), page: "runtimes", extra: { status: "offline" } });
  if (u.tasks_without_usage) items.push({ key: "no-usage", label: t("{n} 次运行未上报用量", { n: fmtNum(u.tasks_without_usage) }), page: "stats" });
  const unpriced = unpricedLabel(u);
  // 价目页用 focus=unmapped 滚到待补价 / 未映射清单，而不是只落到页面顶部。
  if (unpriced) items.push({ key: "unpriced", label: unpriced, page: "prices", extra: { focus: "unmapped" } });
  return items;
}

// 需要关注：与页面说明同一套提示条（Note warn），异常项直接点进对应页。
// 总览与用量共用，位置固定在页面统计带之前，不再一处在运行时下面、一处在 KPI 上面。
export function AttentionNote({ u, onNavigate }: { u: UsageReport; onNavigate?: Navigate }) {
  const alerts = alertsOf(u);
  if (!alerts.length) return null;
  return (
    <Note tone="warn">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
        <span className="font-medium text-warning-strong">{t("需要关注")}</span>
        <span className="hidden h-3.5 w-px bg-warning/40 sm:inline-block" aria-hidden="true" />
        {alerts.map((a) => (
          <button
            key={a.key}
            type="button"
            onClick={() => onNavigate?.(a.page, a.q, a.tab, a.extra)}
            className="inline-flex items-center gap-0.5 rounded-sm text-label text-foreground underline decoration-warning/60 underline-offset-4 transition-colors hover:decoration-foreground"
          >
            {a.label}
            <ChevronRight className="size-3.5 text-muted-foreground" aria-hidden="true" />
          </button>
        ))}
      </div>
    </Note>
  );
}

// 五个核心指标。总览与用量页共用同一组数字，但版式不同：总览是速览，
// 用量页是完整卡片带环比与构成说明，所以拆成独立块而不是整块复制。
export function StatsKpis({ u, squadId = "", squadName = "" }: { u: UsageReport; squadId?: string; squadName?: string }) {
  const totals = u.totals;
  const prev = u.previous;
  const days = u.active_window_days;
  // 费用可信度：供应商报价来自 cost_usd_ticks，其余是按公开价目估的。
  // 供应商一条都没报价时（离线部署常见）不写「报价 $0.00」，只说明是估算。
  const vendor = (totals?.cost_usd_ticks || 0) / 1e10;
  const estimated = Math.max(0, (totals?.cost_usd || 0) - vendor);
  // 副文案最多两段：三段（「供应商报价 X · 按价目估算 Y · 缓存节省 Z」）在
  // 5 列布局里会折成两行，把整条 KPI 带撑高。金额本身已说明是估算，不加前缀。
  const costHint = [
    vendor > 0 ? t("报价 {amount}", { amount: fmtUsd(vendor) }) : t("估算"),
    // 估算不足 1 分钱时不展示：会显示成 $0.0000，还把小字挤成两行。
    vendor > 0 && estimated >= 0.01 ? t("估算 {amount}", { amount: fmtUsd(estimated) }) : "",
    totals?.cache_savings_usd ? t("缓存节省 {amount}", { amount: fmtUsd(totals.cache_savings_usd) }) : "",
  ]
    .filter(Boolean)
    .slice(0, 2)
    .join(" · ");
  // 费用副文案的对齐项（上游 cost_squad_share_hint / cost_squad_hint）：
  // 未筛小队时说明 Squad 触发的费用占比；筛了具体小队时说明这一行是整队口径（含委派成员）。
  let squadHint = "";
  const totalCost = totals?.cost_usd || 0;
  if (totalCost > 0) {
    if (squadId) {
      if (squadId !== "__standalone__") {
        const name = squadName || (u.by_squad || []).find((r) => r.id === squadId)?.name || "";
        if (name) squadHint = t("{name} 整体（含委派成员）", { name });
      }
    } else {
      const squadCost = (u.by_squad || [])
        .filter((r) => r.id !== "(none)" && r.id !== "__standalone__")
        .reduce((sum, r) => sum + (r.cost_usd || 0), 0);
      if (squadCost > 0) {
        const pct = Math.min(100, Math.round((squadCost / totalCost) * 100));
        // 去掉「其中」：12px 副文案在 5 列 KPI 带里只有约 147px 宽，原句会被省略号截断。
        squadHint = t("小队触发 {amount}（{pct}%）", { amount: fmtUsd(squadCost), pct });
      }
    }
  }
  // 迷你趋势线：把每日序列压成形状，让 KPI 从「一个数」变成「一个数 + 走势」。
  const daily = u.daily || [];
  return (
    <KpiStrip cols={5}>
      <Kpi
        label={t("费用 · 近 {days} 天", { days })}
        value={fmtUsd(totals?.cost_usd)}
        // 费用越高越差：与耗时一样按 inverse 着色（上升标红、下降标绿）。
        delta={<Delta now={totals?.cost_usd || 0} prev={prev?.cost_usd} inverse />}
        spark={daily.map((d) => d.cost_usd)}
        hint={
          squadHint ? (
            <>
              <span className="block truncate" title={squadHint}>{squadHint}</span>
              {costHint ? <span className="block truncate" title={costHint}>{costHint}</span> : null}
            </>
          ) : (
            costHint
          )
        }
      />
      <Kpi
        label={t("Token · 近 {days} 天", { days })}
        value={fmtNum(totals?.total_tokens)}
        delta={<Delta now={totals?.total_tokens || 0} prev={prev?.total_tokens} />}
        spark={daily.map((d) => d.total_tokens)}
        hint={t("输入 {input} · 输出 {output}", { input: fmtNum(totals?.input_tokens), output: fmtNum(totals?.output_tokens) })}
      />
      <Kpi
        label={t("耗时 · 近 {days} 天", { days })}
        value={fmtDur(totals?.run_seconds)}
        // 耗时越高越差：上升标红、下降标绿。
        delta={<Delta now={totals?.run_seconds || 0} prev={prev?.run_seconds} inverse />}
        spark={daily.map((d) => d.run_seconds)}
        hint={t("共 {n} 次运行", { n: fmtNum(totals?.tasks) })}
      />
      <Kpi
        label={t("运行数 · 近 {days} 天", { days })}
        value={fmtNum(totals?.tasks)}
        delta={<Delta now={totals?.tasks || 0} prev={prev?.tasks} />}
        spark={daily.map((d) => d.tasks)}
        hint={runBreakdown(totals)}
      />
      <Kpi
        label={t("任务总数")}
        value={fmtNum(u.issues?.total)}
        // 每天新建的任务数：存量没有时间维度，不能拿 daily.tasks（那是智能体运行次数）冒充。
        spark={(u.issues?.daily || []).map((d) => d.created)}
        hint={t("近 {days} 天新建 {created} · 完成 {done}", { days, created: fmtNum(u.issues?.created), done: fmtNum(u.issues?.done) })}
      />
    </KpiStrip>
  );
}

/** 每日趋势：只在用量页出现，总览用速览数字代替，避免两页各画一遍。 */
export function StatsTrend({ u }: { u: UsageReport }) {
  return <DailyChart daily={u.daily || []} days={u.active_window_days} />;
}

/** 排行榜：放在总览作为「谁消耗最多」的入口，用量页用维度浏览器代替。 */
export function StatsRank({ u, onNavigate }: { u: UsageReport; onNavigate?: Navigate }) {
  return <Rank u={u} onNavigate={onNavigate} />;
}

// 每根柱的分段：Token / 费用四段，运行数分成功、失败。顺序即自下而上的堆叠顺序。
type Series = { key: string; label: string; color: string };

function seriesOf(metric: Metric): Series[] {
  if (metric === "tokens") {
    return [
      { key: "input_tokens", label: t("输入"), color: "var(--chart-1)" },
      { key: "output_tokens", label: t("输出"), color: "var(--chart-2)" },
      { key: "cache_read_tokens", label: t("缓存读取"), color: "var(--chart-4)" },
      { key: "cache_write_tokens", label: t("缓存写入"), color: "var(--chart-3)" },
    ];
  }
  if (metric === "cost") {
    return [
      { key: "cost_input_usd", label: t("输入"), color: "var(--chart-1)" },
      { key: "cost_output_usd", label: t("输出"), color: "var(--chart-2)" },
      { key: "cost_cache_read_usd", label: t("缓存读取"), color: "var(--chart-4)" },
      { key: "cost_cache_write_usd", label: t("缓存写入"), color: "var(--chart-3)" },
    ];
  }
  if (metric === "run") return [{ key: "run_seconds", label: t("耗时"), color: "var(--chart-1)" }];
  return [
    { key: "completed", label: t("完成"), color: "var(--chart-1)" },
    { key: "cancelled_tasks", label: t("取消"), color: "var(--chart-3)" },
    { key: "failed_tasks", label: t("失败"), color: "var(--chart-fail)" },
  ];
}

function DailyChart({ daily, days }: { daily: UsageReport["daily"]; days: number }) {
  const [metric, setMetric] = useState<Metric>("tokens");
  const range = rangeOf(days);
  const weeklyOnly = range.daily === false;
  const [dim, setDim] = useState<"daily" | "weekly">(weeklyOnly ? "weekly" : "daily");
  const grain = weeklyOnly ? "weekly" : dim;
  const series = grain === "weekly" ? foldWeekly(daily) : daily;
  const rows = series.map((d) => ({
    ...d,
    label: fmtAxisDate(d.date),
    // 完成 = 总数 - 取消 - 失败；三段都进柱，避免取消被算成失败。
    completed: Math.max(0, (d.tasks || 0) - (d.failed_tasks || 0) - (d.cancelled_tasks || 0)),
  }));
  const segments = seriesOf(metric);
  const title = grain === "weekly" ? t("每周 {metric}", { metric: METRIC_LABEL[metric] }) : t("每日 {metric}", { metric: METRIC_LABEL[metric] });
  const hasData = rows.some((row) => segments.some((segment) => Number((row as Record<string, unknown>)[segment.key] || 0) > 0));
  const metricTotals = rows.map((row) => segments.reduce((sum, segment) => sum + Number((row as Record<string, unknown>)[segment.key] || 0), 0));
  const average = metricTotals.length ? metricTotals.reduce((sum, value) => sum + value, 0) / metricTotals.length : 0;
  const peak = metricTotals.length ? Math.max(...metricTotals) : 0;
  const averageLabel = grain === "weekly" ? t("周均") : t("日均");
  return (
    <Card
      title={<Heading>{title}</Heading>}
      extra={
        <div className="flex flex-wrap gap-2">
          <Seg label={t("指标")} value={metric} onChange={setMetric} options={[["tokens", "Token"], ["cost", t("费用")], ["run", t("耗时")], ["tasks", t("运行数")]]} />
          {range.weekly && !weeklyOnly ? (
            <Seg label={t("粒度")} value={dim} onChange={setDim} options={[["daily", t("按天")], ["weekly", t("按周")]]} />
          ) : null}
        </div>
      }
    >
      {!hasData ? (
        <EmptyState title={t("当前范围没有用量数据")} />
      ) : (
        <>
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-caption text-muted-foreground">
        <div className="flex flex-wrap gap-x-4 gap-y-1.5">
          {segments.map((s) => (
            <span key={s.key} className="inline-flex items-center gap-1.5">
              <span className="size-2 shrink-0 rounded-sm" style={{ background: s.color }} aria-hidden="true" />
              {s.label}
            </span>
          ))}
        </div>
        <span>{t("{label} {value} · 峰值 {peak}", { label: averageLabel, value: fmtByMetric(average, metric), peak: fmtByMetric(peak, metric) })}</span>
      </div>
      <div className="h-64" role="img" aria-label={t("{title}趋势图", { title })}>
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={rows} margin={{ left: 0, right: 8, top: 8, bottom: 0 }} accessibilityLayer>
            <CartesianGrid {...CHART_GRID} />
            <XAxis dataKey="label" {...CHART_AXIS} ticks={axisTicks(rows.map((r) => r.label))} interval={0} />
            <YAxis {...CHART_AXIS} width="auto" allowDecimals={metric !== "tasks"} tickFormatter={(v: number) => fmtByMetric(v, metric)} />
            <Tooltip
              cursor={{ fill: "var(--muted)" }}
              content={({ payload, label }) => {
                const row = payload?.[0]?.payload as (typeof rows)[number] | undefined;
                if (!row) return null;
                const total = segments.reduce((sum, s) => sum + Number((row as Record<string, unknown>)[s.key] || 0), 0);
                return (
                  <div className="rounded-lg border border-surface-border bg-popover px-3 py-2 text-caption shadow-[var(--floating-shadow)]">
                    <div className="mb-1 font-medium">{label}</div>
                    {segments.map((s) => (
                      <div key={s.key} className="flex items-center gap-1.5">
                        <span className="size-2 shrink-0 rounded-sm" style={{ background: s.color }} aria-hidden="true" />
                        {s.label} {fmtByMetric(Number((row as Record<string, unknown>)[s.key] || 0), metric)}
                      </div>
                    ))}
                    {segments.length > 1 ? <div className="mt-1 font-medium">{t("总计 {value}", { value: fmtByMetric(total, metric) })}</div> : null}
                  </div>
                );
              }}
            />
            {segments.map((s, i) => (
              <Bar
                key={s.key}
                dataKey={s.key}
                stackId="usage"
                fill={s.color}
                isAnimationActive={false}
                // 与 Multica 一致：堆叠只有顶段上圆角，其余直角。
                radius={i === segments.length - 1 ? CHART_BAR_RADIUS : [0, 0, 0, 0]}
              />
            ))}
          </BarChart>
        </ResponsiveContainer>
      </div>
        </>
      )}
    </Card>
  );
}

// 排行榜几何照自托管 Multica 的统计榜：名称列 1.6fr、条列 1fr（最小 6rem）、
// 四个数值列定宽 5/5/5/4rem。条只在条列里，紧挨着名称列，不会推到老远。
const RANK_GRID = "grid items-center gap-3";
const RANK_COLS: CSSProperties = {
  minWidth: "fit-content",
  gridTemplateColumns: "minmax(10rem, 1.6fr) minmax(6rem, 1fr) 5rem 5rem 5rem 4rem",
};
// 维度顺序与侧栏、用量页分组表一致：人 → 智能体 → 工作区 → 模型 → 模型供应商 → 项目 → 小队 → 运行时。
const DIM_LABEL: Record<Dim, string> = {
  member: t("成员"),
  agent: t("智能体"),
  workspace: t("工作区"),
  model: t("模型"),
  provider: t("模型供应商"),
  project: t("项目"),
  squad: t("小队"),
  runtime: t("运行时"),
};
const DIM_OPTIONS: Array<[Dim, string]> = [
  ["member", t("成员")],
  ["agent", t("智能体")],
  ["workspace", t("工作区")],
  ["model", t("模型")],
  ["provider", t("模型供应商")],
  ["project", t("项目")],
  ["squad", t("小队")],
  ["runtime", t("运行时")],
];
const DIM_SELECT_OPTIONS: SearchSelectOption[] = DIM_OPTIONS.map(([value, label]) => ({ value, label }));

// 每个维度对应的后端分组结果；后端已按同一套口径聚合，前端只做排序与展示。
const DIM_ROWS: Record<Dim, (u: UsageReport) => NamedUsage[] | undefined> = {
  member: (u) => u.by_user,
  agent: (u) => u.by_agent,
  workspace: (u) => u.by_workspace,
  model: (u) => u.by_model,
  provider: (u) => u.by_provider,
  project: (u) => u.by_project,
  squad: (u) => u.by_squad,
  runtime: (u) => u.by_runtime,
};

function Rank({ u, onNavigate }: { u: UsageReport; onNavigate?: Navigate }) {
  const [dim, setDim] = useState<Dim>("member");
  const [metric, setMetric] = useState<Metric>("tokens");
  const [dir, setDir] = useState<"asc" | "desc">("desc");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE);
  const [openSquad, setOpenSquad] = useState("");
  const items = DIM_ROWS[dim](u);
  const membersBySquad = new Map<string, SquadMemberUsage[]>();
  if (dim === "squad") {
    for (const member of u.squad_members || []) {
      const list = membersBySquad.get(member.squad_id) || [];
      list.push(member);
      membersBySquad.set(member.squad_id, list);
    }
  }
  const costOnly = COST_ONLY_DIMS.includes(dim);
  const sorted = [...(items || [])].sort((a, b) => (metricOf(a, metric) - metricOf(b, metric)) * (dir === "asc" ? 1 : -1));
  // 最大值按全量算：展开前后条的占比一致，不会一展开就重新缩放。
  const max = Math.max(...sorted.map((x) => metricOf(x, metric)), 0);
  const pages = Math.max(1, Math.ceil(sorted.length / pageSize));
  const cur = Math.min(page, pages);
  const visible = sorted.slice((cur - 1) * pageSize, cur * pageSize);
  // 切维度 / 切指标都回到第一页，避免停在空的末页
  const changeDim = (v: Dim) => {
    setDim(v);
    // 供应商维度没有运行数与耗时，排序落回 Token 降序，避免按全 0 排序
    if (COST_ONLY_DIMS.includes(v) && (metric === "run" || metric === "tasks")) {
      setMetric("tokens");
      setDir("desc");
    }
    setPage(1);
    setOpenSquad("");
  };
  // 点表头切换排序：同列再点一次反转方向，换列默认降序；供应商维度不支持耗时 / 运行数。
  const changeMetric = (k: Metric) => {
    if (COST_ONLY_DIMS.includes(dim) && (k === "run" || k === "tasks")) return;
    if (k === metric) setDir(dir === "asc" ? "desc" : "asc");
    else {
      setMetric(k);
      setDir("desc");
    }
    setPage(1);
  };
  const headerBtnClass = (k: Metric) => {
    const disabled = costOnly && (k === "run" || k === "tasks");
    return `flex w-full items-center justify-end gap-1 whitespace-nowrap ${k === metric ? "font-medium text-foreground" : "text-muted-foreground"} ${disabled ? "cursor-default opacity-40" : "hover:text-foreground"}`;
  };
  return (
    <TableCard
      title={<Heading>{t("排行榜")}</Heading>}
      toolbar={
        <ToolbarRow>
          {/* 分类固定 8 项，用普通下拉（不显示搜索框）。 */}
          <SearchSelect
            ariaLabel={t("排行榜分类")}
            value={dim}
            valueLabel={DIM_LABEL[dim]}
            options={DIM_SELECT_OPTIONS}
            onChange={(value) => changeDim(value as Dim)}
          />
        </ToolbarRow>
      }
    >
      {!sorted.length ? (
        <div className="py-4 text-center text-caption text-muted-foreground">{t("暂无数据")}</div>
      ) : (
        <div>
          <div
            className={`${RANK_GRID} border-b border-table-row-border px-1 py-2 text-caption font-medium text-muted-foreground`}
            style={RANK_COLS}
          >
            <span>{DIM_LABEL[dim]}</span>
            <span />
            {(["tokens", "cost", "run", "tasks"] as Metric[]).map((k) => {
              const disabled = costOnly && (k === "run" || k === "tasks");
              return (
                <button
                  key={k}
                  type="button"
                  disabled={disabled}
                  title={
                    disabled
                      ? t("模型供应商分类不统计耗时与运行数")
                      : k === metric
                        ? t("当前按{metric}{dir}，点击切换", {
                            metric: METRIC_LABEL[k],
                            dir: dir === "asc" ? t("升序") : t("降序"),
                          })
                        : t("按{metric}降序", { metric: METRIC_LABEL[k] })
                  }
                  onClick={() => changeMetric(k)}
                  className={headerBtnClass(k)}
                >
                  {METRIC_LABEL[k]}
                  {k === metric ? (
                    dir === "asc" ? (
                      <ArrowUp className="size-3.5 shrink-0" aria-hidden="true" />
                    ) : (
                      <ArrowDown className="size-3.5 shrink-0" aria-hidden="true" />
                    )
                  ) : (
                    <ArrowUpDown className="size-3.5 shrink-0 opacity-35" aria-hidden="true" />
                  )}
                </button>
              );
            })}
          </div>
          <ul className="divide-y divide-table-row-border">
            {visible.map((x) => {
              const memberKey = x.id || x.name;
              const members = dim === "squad" ? membersBySquad.get(x.id || "") || [] : [];
              const expandable = dim === "squad" && x.id !== "(none)" && members.length > 0;
              const expanded = expandable && openSquad === memberKey;
              return (
                <Fragment key={memberKey}>
                  <RankRow
                    row={x}
                    metric={metric}
                    max={max}
                    costOnly={costOnly}
                    // 带上排行榜当前分类；统计页的「按成员」维度值是 user，其余维度名一致。
                    onOpen={() => onNavigate?.("stats", x.name, "usage", { dim: dim === "member" ? "user" : dim })}
                    expandable={expandable}
                    expanded={expanded}
                    onToggle={() => setOpenSquad(expanded ? "" : memberKey)}
                  />
                  {expanded ? (
                    <li className="px-2 pb-3 pt-1">
                      <SquadMemberBreakdown members={members} metric={metric} />
                    </li>
                  ) : null}
                </Fragment>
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
                t("排行榜-{dim}", { dim: DIM_LABEL[dim] }),
                [t("名称"), t("工作区"), t("未上报用量的运行数"), "Token", t("费用"), t("耗时"), t("运行数")],
                sorted.map((x) => [x.name, x.workspace || "", x.tasks_without_usage || 0, x.total_tokens, x.cost_usd, x.run_seconds, x.tasks]),
              )
            }
          />
        </div>
      )}
    </TableCard>
  );
}

// 排行榜一行：名称列占 1.6 份、条列占 1 份、四个数值列定宽（与表头同一套列宽）。
export function RankRow({
  row,
  metric,
  max,
  costOnly = false,
  onOpen,
  expandable = false,
  expanded = false,
  onToggle,
}: {
  row: NamedUsage;
  metric: Metric;
  max: number;
  /** 供应商维度只有用量侧，耗时与运行数留空，不写 0。 */
  costOnly?: boolean;
  onOpen?: () => void;
  expandable?: boolean;
  expanded?: boolean;
  onToggle?: () => void;
}) {
  const value = metricOf(row, metric);
  const pct = max > 0 ? (value / max) * 100 : 0;
  return (
    <li className={`${RANK_GRID} px-1 py-2`} style={RANK_COLS}>
      <div className="flex min-w-0 items-start gap-1">
        {expandable ? (
          <button
            type="button"
            aria-label={expanded ? t("收起成员消耗构成") : t("展开成员消耗构成")}
            aria-expanded={expanded}
            onClick={onToggle}
            className="mt-0.5 rounded-md p-0.5 text-muted-foreground hover:bg-muted hover:text-foreground"
          >
            {expanded ? <ChevronDown className="size-3.5" /> : <ChevronRight className="size-3.5" />}
          </button>
        ) : null}
        <button type="button" className="group min-w-0 flex-1 text-left" title={t("在用量页查看「{name}」", { name: row.name })} onClick={onOpen}>
          <span className="block truncate text-body font-medium underline-offset-2 group-hover:text-primary group-hover:underline">{row.name}</span>
        {row.workspace || row.tasks_without_usage ? (
          <span className="block truncate text-caption text-muted-foreground">
            {[row.workspace, row.tasks_without_usage ? t("{n} 次运行未上报用量", { n: fmtNum(row.tasks_without_usage) }) : ""]
              .filter(Boolean)
              .join(" · ")}
          </span>
        ) : null}
        </button>
      </div>
      <div className="h-2 overflow-hidden rounded-full bg-muted">
        <div
          className="h-full rounded-full bg-chart-1 transition-[width] duration-300 ease-out"
          style={{ width: `${pct}%` }}
        />
      </div>
      {(["tokens", "cost", "run", "tasks"] as Metric[]).map((k) => (
        <span
          key={k}
          className={`text-right tabular-nums ${k === metric ? "text-body font-medium text-foreground" : "text-caption text-muted-foreground"}`}
        >
          {costOnly && (k === "run" || k === "tasks") ? "—" : fmtMetric(row, k)}
        </span>
      ))}
    </li>
  );
}

// 总览的运行时摘要：与任务进度卡共用摘要母版（总数 / 在线率 + 进度条 + 三格内嵌指标：本地 / 云端 / 缓存命中）；
// 分布与趋势在「运行时」页，同一份数据不铺两遍。
/**
 * 运行时舰队的四项基础指标。总览和运行时页共用同一份渲染，
 * 否则同一个数字在两处会长得不一样（色标、hint 口径都会漂）。
 */
export function RuntimeFleetKpis({
  total,
  registrations,
  online,
  offline,
  local,
  cloud,
  tail,
}: {
  total: number;
  registrations?: number;
  online: number;
  offline: number;
  local: number;
  cloud: number;
  /** 第五格：运行时页放时间范围内运行数。 */
  tail?: ReactNode;
}) {
  return (
    <KpiStrip cols={5}>
      <Kpi
        label={t("运行时")}
        value={fmtNum(total)}
        hint={
          total ? (
            <span title={registrations && registrations > total ? t("同一台机器在多个工作区的登记已合并计数") : undefined}>
              {registrations && registrations > total
                ? t("离线 {n} 台 · 已合并", { n: fmtNum(offline) })
                : t("离线 {n} 台", { n: fmtNum(offline) })}
            </span>
          ) : (
            t("尚无运行时")
          )
        }
      />
      {/* 色点只给「状态」（在线是 success），类别（本地 / 云端）靠图标区分：
          对齐 Multica 官方——彩色预算留给状态，类别用图形识别。
          否则一排四个色点读不出含义，只是装饰。 */}
      <Kpi label={t("在线")} tone="ok" value={fmtNum(online)} hint={total ? t("在线率 {rate}", { rate: fmtPct(online / total) }) : ""} />
      <Kpi label={t("本地")} value={fmtNum(local)} />
      <Kpi label={t("云端")} value={fmtNum(cloud)} hint={total ? t("占 {pct}", { pct: fmtPct(cloud / total) }) : undefined} />
      {tail}
    </KpiStrip>
  );
}

// 运行时摘要卡：与总览左侧「任务进度」共用 components/summary.tsx 的同一套摘要母版
// （双大号数字 → 占比条 → 图例 + 右侧口径 → 分隔线 → 3 格浅灰内嵌指标：本地 / 云端 / 缓存命中），不再各写一套样式。
export function RuntimeFleetCard({ u, onNavigate }: { u: UsageReport; onNavigate?: (page: Page) => void }) {
  const rt = u.runtime || {
    total: 0,
    online: 0,
    offline: 0,
    local: 0,
    cloud_service: 0,
    cloud: 0,
    cache_hit_rate: 0,
    by_provider: [],
  };
  const total = rt.total || 0;
  const online = rt.online || 0;
  const offline = rt.offline || 0;
  const merged = !!(rt.registrations && rt.registrations > total);
  const cloud = (rt.cloud || 0) + (rt.cloud_service || 0);
  const days = u.active_window_days || 0;
  // 在线率定调：全部在线 success、部分离线 warning-strong、全部离线 destructive；没有运行时保持中性。
  const tone: SummaryTone = !total ? "muted" : offline === 0 ? "ok" : online === 0 ? "danger" : "warn";
  return (
    <Card
      title={<Heading>{t("运行时")}</Heading>}
      extra={
        onNavigate ? (
          <Button variant="outline" size="md" onClick={() => onNavigate("runtimes")}>
            {t("查看运行时")}
          </Button>
        ) : null
      }
    >
      <div className="flex flex-col gap-2.5">
        <div>
          <SummaryHero
            total={{ label: t("运行时总数"), value: fmtNum(total), unit: t("台") }}
            rate={{ label: t("在线率"), value: total ? fmtPct(online / total) : "—", tone }}
          />
          {total > 0 ? (
            <>
              <SummaryBar
                label={t("在线 {online} 台，离线 {offline} 台", { online: fmtNum(online), offline: fmtNum(offline) })}
                segments={[
                  { key: "online", value: online, total, className: "bg-success" },
                  { key: "offline", value: offline, total, className: "bg-muted-foreground/30" },
                ]}
              />
              <SummaryLegend
                items={[
                  { key: "online", label: t("在线"), value: fmtNum(online), swatch: "bg-success" },
                  { key: "offline", label: t("离线"), value: fmtNum(offline), swatch: "bg-muted-foreground/30" },
                ]}
                meta={
                  merged
                    ? { text: t("全部工作区 · 已合并登记"), title: t("同一台机器在多个工作区的登记已合并计数") }
                    : { text: t("全部工作区") }
                }
              />
            </>
          ) : (
            <p className="mt-2 text-caption text-muted-foreground">{t("尚无运行时登记")}</p>
          )}
        </div>
        <SummaryTiles cols={3}>
          <SummaryTile
            icon={<HardDrive className="size-3.5" />}
            label={t("本地")}
            value={fmtNum(rt.local)}
            hint={total ? t("占 {pct}", { pct: fmtPct(rt.local / total) }) : undefined}
          />
          <SummaryTile
            icon={<Cloud className="size-3.5" />}
            label={t("云端")}
            value={fmtNum(cloud)}
            hint={total ? t("占 {pct}", { pct: fmtPct(cloud / total) }) : undefined}
          />
          <SummaryTile
            icon={<Gauge className="size-3.5" />}
            label={t("缓存命中")}
            value={fmtHitRate(rt.cache_hit_rate)}
            hint={days ? t("近 {days} 天", { days }) : t("所选时间范围")}
            valueClass="text-brand"
          />
        </SummaryTiles>
      </div>
    </Card>
  );
}

// 运行时分布：供应商台数、缓存命中率、耗时区间与按星期。
// 总览只留一行数字，这些明细归运行时页，避免同一份数据在两处重复铺开。
export function RuntimeFleetPanels({ u }: { u: UsageReport }) {
  const rt = u.runtime || {
    total: 0,
    online: 0,
    offline: 0,
    local: 0,
    cloud_service: 0,
    cloud: 0,
    cache_hit_rate: 0,
    by_provider: [],
  };
  const providers = [...(rt.by_provider || [])].filter((p) => p.name).sort((a, b) => b.count - a.count);
  // 构成用堆叠占比（Top 5 + 其他），排名用横条列表，有序分布用柱状图。
  const providerShare = topWithOther(
    providers,
    5,
    (p) => p.count,
    (p, i) => ({ key: p.name, label: p.name, value: p.count, color: dvCat(i) }),
  );
  // 无输入侧用量的 provider 命中率是 -1（后端口径），排序时沉到末尾，
  // 条长按 0 画——「没有数据」不该和「命中率低」混在一起比。
  const ranks = [...(rt.by_provider || [])]
    .filter((p) => p.name)
    .sort((a, b) => (b.cache_hit_rate ?? -1) - (a.cache_hit_rate ?? -1));
  const hitItems: BarItem[] = ranks.map((p, i) => ({
    key: p.name,
    label: p.name,
    value: Math.max(0, p.cache_hit_rate ?? 0),
    text: fmtHitRate(p.cache_hit_rate),
    rank: i + 1,
    color: "var(--chart-2)",
  }));
  const buckets = u.duration_buckets || [];
  const bucketTotal = buckets.reduce((n, b) => n + (b.count || 0), 0);
  const bucketRows = buckets.map((b) => ({ label: b.label, count: b.count || 0, seconds: b.seconds || 0 }));
  const week = weekdays(u.daily || []);
  const weekTotal = week.reduce((n, w) => n + (w.seconds || 0), 0);
  return (
    <div className="space-y-5">
      {/* 左右分栏用一条竖线分开：两块内容行结构相同，不会看串行 */}
      <div className="grid gap-6 lg:grid-cols-2 lg:divide-x lg:divide-border">
        <div className="min-w-0 lg:pr-6">
          <BarTitle extra={t("共 {items} 项 · {total} 台", { items: fmtNum(providers.length), total: fmtNum(rt.total) })}>{t("按供应商")}</BarTitle>
          {providerShare.length ? (
            <>
              <ShareBar segments={providerShare} size="lg" label={t("运行时供应商构成")} />
              <ShareLegend
                segments={providerShare}
                detailOf={(s) => t("{n} 台", { n: fmtNum(s.value) })}
                columns={2}
              />
            </>
          ) : (
            <p className="text-caption text-muted-foreground">{t("暂无运行时")}</p>
          )}
        </div>
        <div className="min-w-0 lg:pl-6">
          <BarTitle extra={t("共 {n} 项", { n: fmtNum(ranks.length) })}>{t("缓存命中率排行")}</BarTitle>
          <BarList items={hitItems} top={10} empty={t("暂无缓存命中数据")} />
        </div>
      </div>
      <div className="grid gap-6 lg:grid-cols-2 lg:divide-x lg:divide-border">
        <div className="min-w-0 lg:pr-6">
          <BarTitle extra={bucketTotal ? t("共 {n} 次运行", { n: fmtNum(bucketTotal) }) : t("时间范围内运行")}>{t("耗时分布")}</BarTitle>
          {bucketRows.some((b) => b.count > 0) ? (
            <div className="h-44" role="img" aria-label={t("运行时耗时区间分布")}>
              <ResponsiveContainer width="100%" height="100%">
                <BarChart data={bucketRows} margin={{ left: 0, right: 8, top: 8, bottom: 0 }} accessibilityLayer>
                  <CartesianGrid {...CHART_GRID} />
                  <XAxis dataKey="label" {...CHART_AXIS} interval={0} />
                  <YAxis {...CHART_AXIS} width="auto" allowDecimals={false} />
                  <Tooltip
                    {...CHART_TOOLTIP}
                    content={({ payload, label }) => {
                      const row = payload?.[0]?.payload as (typeof bucketRows)[number] | undefined;
                      if (!row) return null;
                      return (
                        <div className="rounded-lg border border-surface-border bg-popover px-3 py-2 text-caption shadow-[var(--floating-shadow)]">
                          <div className="mb-1 font-medium">{label}</div>
                          <div>
                            {t("运行数 {count}（{share}%）", { count: fmtNum(row.count), share: sharePercent(row.count, bucketTotal) })}
                          </div>
                          <div className="text-muted-foreground">{t("累计耗时 {duration}", { duration: fmtDur(row.seconds) })}</div>
                        </div>
                      );
                    }}
                  />
                  <Bar dataKey="count" name={t("运行数")} fill="var(--chart-1)" maxBarSize={40} radius={CHART_BAR_RADIUS} isAnimationActive={false} />
                </BarChart>
              </ResponsiveContainer>
            </div>
          ) : (
            <p className="text-caption text-muted-foreground">{t("时间范围内没有已结束的运行")}</p>
          )}
        </div>
        <div className="min-w-0 lg:pl-6">
          <BarTitle extra={weekTotal ? t("共 {duration}", { duration: fmtDur(weekTotal) }) : t("时间范围内运行时长")}>{t("按星期")}</BarTitle>
          {weekTotal > 0 ? (
            <div className="h-44" role="img" aria-label={t("运行时长按星期分布")}>
              <ResponsiveContainer width="100%" height="100%">
                <BarChart data={week} margin={{ left: 0, right: 8, top: 8, bottom: 0 }} accessibilityLayer>
                  <CartesianGrid {...CHART_GRID} />
                  <XAxis dataKey="name" {...CHART_AXIS} interval={0} />
                  <YAxis {...CHART_AXIS} width={54} tickFormatter={(v: number) => fmtDur(v)} />
                  <Tooltip
                    {...CHART_TOOLTIP}
                    content={({ payload, label }) => {
                      const row = payload?.[0]?.payload as (typeof week)[number] | undefined;
                      if (!row) return null;
                      return (
                        <div className="rounded-lg border border-surface-border bg-popover px-3 py-2 text-caption shadow-[var(--floating-shadow)]">
                          <div className="mb-1 font-medium">{label}</div>
                          <div>
                            {t("运行时长 {duration}（{share}%）", { duration: fmtDur(row.seconds), share: sharePercent(row.seconds, weekTotal) })}
                          </div>
                        </div>
                      );
                    }}
                  />
                  <Bar dataKey="seconds" name={t("运行时长")} fill="var(--chart-1)" maxBarSize={28} radius={CHART_BAR_RADIUS} isAnimationActive={false} />
                </BarChart>
              </ResponsiveContainer>
            </div>
          ) : (
            <p className="text-caption text-muted-foreground">{t("时间范围内没有运行时长")}</p>
          )}
        </div>
      </div>
    </div>
  );
}

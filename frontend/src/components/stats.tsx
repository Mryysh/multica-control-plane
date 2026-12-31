import { useState, type ReactNode } from "react";
import { Cloud, Gauge, HardDrive } from "lucide-react";
import { Bar, BarChart, CartesianGrid, Cell, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { t } from "../i18n";
import { fmtAxisDate, fmtDur, fmtHitRate, fmtNum, fmtPct, fmtUsd, foldWeekly, unpricedLabel, weekdays } from "../lib/format";
import type { Page, StatsTab, UsageReport } from "../lib/types";
import { dvCat, sharePercent, topWithOther } from "../lib/share";
import { BarList, BarTitle, type BarItem } from "./bars";
import { Button } from "./button";
import { CHART_AXIS, CHART_BAR_RADIUS, CHART_GRID, CHART_TOOLTIP, axisTicks } from "./chart-style";
import { ChartLegend, ChartMeta, ChartWindow } from "./chart-legend";
import { ShareBar, ShareLegend } from "./share-bar";
import { Heading } from "./field";
import { Note } from "./note";
import { EmptyState, Kpi, KpiStrip, Seg, rangeOf } from "./ui";
import { Card } from "./ui";
import { SummaryBar, SummaryHero, SummaryLegend, SummaryTile, SummaryTiles, type SummaryTone } from "./summary";

type Metric = "tokens" | "cost" | "run" | "tasks";

const METRIC_LABEL: Record<Metric, string> = { tokens: "Token", cost: t("费用"), run: t("耗时"), tasks: t("运行数") };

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
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-medium">{t("需要关注")}</span>
        {alerts.map((a) => (
          <Button key={a.key} variant="outline" size="md" onClick={() => onNavigate?.(a.page, a.q, a.tab, a.extra)}>
            {a.label}
          </Button>
        ))}
      </div>
    </Note>
  );
}

// 四个核心指标与 Multica 官方统计页一致（费用 / Token / 耗时 / 运行数），
// 不带环比箭头与迷你趋势线；总览与用量页共用同一组数字，后续分析区各自区分。
export function StatsKpis({ u, squadId = "", squadName = "" }: { u: UsageReport; squadId?: string; squadName?: string }) {
  const totals = u.totals;
  const days = u.active_window_days;
  // 费用可信度：供应商报价来自 cost_usd_ticks，其余是按公开价目估的。
  // 供应商一条都没报价时（离线部署常见）不写「报价 $0.00」，只说明是估算。
  const vendor = (totals?.cost_usd_ticks || 0) / 1e10;
  const estimated = Math.max(0, (totals?.cost_usd || 0) - vendor);
  const costHint = [
    vendor > 0 ? t("报价 {amount}", { amount: fmtUsd(vendor) }) : t("估算"),
    vendor > 0 && estimated >= 0.01 ? t("估算 {amount}", { amount: fmtUsd(estimated) }) : "",
    totals?.cache_savings_usd ? t("缓存节省 {amount}", { amount: fmtUsd(totals.cache_savings_usd) }) : "",
  ]
    .filter(Boolean)
    .join(" · ");
  // 费用副文案对齐上游 cost_squad_share_hint / cost_squad_hint：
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
        squadHint = t("其中小队触发 {amount}（{pct}%）", { amount: fmtUsd(squadCost), pct });
      }
    }
  }
  return (
    <KpiStrip cols={4}>
      <Kpi
        label={t("费用 · {days}天", { days })}
        value={fmtUsd(totals?.cost_usd)}
        hint={
          <>
            {squadHint ? <span className="block truncate" title={squadHint}>{squadHint}</span> : null}
            {costHint ? <span className="block truncate" title={costHint}>{costHint}</span> : null}
          </>
        }
      />
      <Kpi
        label={t("Token · {days}天", { days })}
        value={fmtNum(totals?.total_tokens)}
        hint={t("输入 {input} · 输出 {output}", { input: fmtNum(totals?.input_tokens), output: fmtNum(totals?.output_tokens) })}
      />
      <Kpi
        label={t("耗时 · {days}天", { days })}
        value={fmtDur(totals?.run_seconds)}
        hint={t("共 {n} 次运行", { n: fmtNum(totals?.tasks) })}
      />
      <Kpi
        label={t("运行数 · {days}天", { days })}
        value={fmtNum(totals?.tasks)}
        hint={t("失败 {n} 次", { n: fmtNum(totals?.failed_tasks) })}
      />
    </KpiStrip>
  );
}

/** 每日趋势：只在用量页出现；单次运行明细统一去运行记录页查看。 */
export function StatsTrend({ u, onOpenRuns }: { u: UsageReport; onOpenRuns?: () => void }) {
  return <DailyChart daily={u.daily || []} days={u.active_window_days} onOpenRuns={onOpenRuns} />;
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

function DailyChart({ daily, days, onOpenRuns }: { daily: UsageReport["daily"]; days: number; onOpenRuns?: () => void }) {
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
  const legendItems = segments.map((s) => ({ key: s.key, label: s.label, color: s.color }));
  return (
    <Card
      title={<Heading>{title}</Heading>}
      extra={
        <div className="flex flex-wrap items-center gap-2">
          <ChartWindow>{t("近 {days} 天", { days })}</ChartWindow>
          <Seg value={metric} onChange={setMetric} options={[["tokens", "Token"], ["cost", t("费用")], ["run", t("耗时")], ["tasks", t("运行数")]]} />
          {range.weekly && !weeklyOnly ? (
            <Seg value={dim} onChange={setDim} options={[["daily", t("按天")], ["weekly", t("按周")]]} />
          ) : null}
          {onOpenRuns ? (
            <Button variant="outline" size="md" onClick={onOpenRuns}>
              {t("查看运行记录")}
            </Button>
          ) : null}
        </div>
      }
    >
      {!hasData ? (
        <EmptyState title={t("所选时间范围内暂无用量数据")} />
      ) : (
        <>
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
                        <div className="mb-1 font-medium">
                          {label}
                          {row.days_covered && row.days_covered < 7 ? t("（未满 · 已过 {days} / 7 天）", { days: row.days_covered }) : ""}
                        </div>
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
                  >
                    {/* 未满周半透明并在 tooltip 标注，避免只统计了几天的一周和满周直接比高度。 */}
                    {rows.map((r) => (
                      <Cell key={r.date} fill={s.color} fillOpacity={r.days_covered && r.days_covered < 7 ? 0.5 : 1} />
                    ))}
                  </Bar>
                ))}
              </BarChart>
            </ResponsiveContainer>
          </div>
          {segments.length > 1 ? <ChartLegend items={legendItems} /> : null}
          <ChartMeta>
            {t("{label} {value} · 峰值 {peak}", { label: averageLabel, value: fmtByMetric(average, metric), peak: fmtByMetric(peak, metric) })}
          </ChartMeta>
        </>
      )}
    </Card>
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
          <Button variant="primary" size="md" onClick={() => onNavigate("runtimes")}>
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
          <BarTitle extra={t("共 {items} 项 · {total} 台", { items: fmtNum(providers.length), total: fmtNum(rt.total) })}>{t("运行时供应商")}</BarTitle>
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
          <BarTitle extra={bucketTotal ? t("共 {n} 次运行", { n: fmtNum(bucketTotal) }) : t("时间范围内运行")}>{t("全站耗时分布")}</BarTitle>
          {bucketRows.some((b) => b.count > 0) ? (
            <div className="h-44" role="img" aria-label={t("运行时耗时区间分布")}>
              <ResponsiveContainer width="100%" height="100%">
                <BarChart data={bucketRows} margin={{ left: 0, right: 8, top: 8, bottom: 0 }}>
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
                  <Bar dataKey="count" name={t("运行数")} fill="var(--chart-1)" maxBarSize={40} radius={CHART_BAR_RADIUS} />
                </BarChart>
              </ResponsiveContainer>
            </div>
          ) : (
            <p className="text-caption text-muted-foreground">{t("时间范围内没有已结束的运行")}</p>
          )}
        </div>
        <div className="min-w-0 lg:pl-6">
          <BarTitle extra={weekTotal ? t("共 {duration}", { duration: fmtDur(weekTotal) }) : t("时间范围内运行时长")}>{t("全站按星期")}</BarTitle>
          {weekTotal > 0 ? (
            <div className="h-44" role="img" aria-label={t("运行时长按星期分布")}>
              <ResponsiveContainer width="100%" height="100%">
                <BarChart data={week} margin={{ left: 0, right: 8, top: 8, bottom: 0 }}>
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
                  <Bar dataKey="seconds" name={t("运行时长")} fill="var(--chart-1)" maxBarSize={28} radius={CHART_BAR_RADIUS} />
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

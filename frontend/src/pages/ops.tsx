// 运行监控：现在有没有问题。只读，不提供重试、取消、升级。
// 实例健康与队列/数据更新来自 /api/ops；运行趋势来自 /api/monitor；
// 失败运行复用统计接口，不重画图表。
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { t } from "../i18n";
import { getJSON } from "../lib/api";
import { fmtAxisDate, fmtClock, fmtDur, fmtFailRate, fmtNum, fmtTime, lagText } from "../lib/format";
import { FailureBreakdown } from "../components/failure-breakdown";
import type {
  ErrorReport,
  OpsConsistency,
  OpsCrossDimension,
  OpsFreshness,
  OpsInstance,
  OpsStatus,
  OpsView,
  Page,
  RunMonitor,
  StatsTab,
} from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { Heading } from "../components/field";
import { DisclosureSummary, StatusPill } from "../components/blocks";
import { Button } from "../components/button";
import { Card, Kpi, KpiStrip, LoadingBar, Skeleton, ErrorState } from "../components/ui";
import { CHART_AXIS, CHART_BAR_RADIUS, CHART_GRID, CHART_TOOLTIP, axisTicks } from "../components/chart-style";

const STATUS_LABEL: Record<string, string> = { ok: t("正常"), warn: t("关注"), bad: t("异常"), unknown: t("未知") };

function checkTone(status: string) {
  switch (status) {
    case "ok":
      return "text-success";
    case "bad":
      return "text-destructive";
    case "warn":
      return "text-warning-strong";
    default:
      return "text-muted-foreground";
  }
}

export function StatusTag({ status }: { status: OpsStatus | string }) {
  const tone = status === "ok" ? "ok" : status === "warn" ? "warn" : status === "bad" ? "danger" : "muted";
  return (
    <StatusPill tone={tone} dot>
      {STATUS_LABEL[status] || t("未知")}
    </StatusPill>
  );
}

type OpsData = {
  ops: OpsView;
  errors: ErrorReport | null;
  monitor: RunMonitor | null;
};

export function OpsPage({
  days,
  reload,
  noCache,
  onNavigate,
}: {
  days: number;
  reload: number;
  noCache: boolean;
  onNavigate: (page: Page, q?: string, tab?: StatsTab) => void;
}) {
  const { data, error, loading, retry } = useLoad<OpsData>(`ops:${days}:${reload}:${noCache}`, async (signal) => {
    // 运行监控先保证自己出得来：实例健康是 /api/ops 的核心，
    // 失败运行只用于补充；它取不到也不该把整页换成错误。
    const ops = await getJSON<OpsView>("/api/ops", { signal });
    const [errors, monitor] = await Promise.all([
      // 失败卡片看近 7 天：只取 1 天时走势只剩一根柱，看不出是否一直干净。
      getJSON<ErrorReport>("/api/errors", { days: 7, signal }).catch(() => null),
      getJSON<RunMonitor>("/api/monitor", { days, signal }).catch(() => null),
    ]);
    return { ops, errors, monitor };
  });

  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton cards={4} />;
  const { ops, errors, monitor } = data;

  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <RunMonitorKpis report={monitor} />
      <div className="grid gap-4 lg:grid-cols-2">
        <Instances items={ops.instances.items} status={ops.instances.status} />
        <Queue ops={ops} />
      </div>
      <RunMonitorCard report={monitor} />
      <Failures report={errors} onNavigate={onNavigate} />
      <Freshness items={ops.freshness.items} status={ops.freshness.status} consistency={ops.consistency} crossDimension={ops.cross_dimension} />
    </div>
  );
}

// 页面级监控 KPI：所有页面统一先给一行 KpiStrip，再进入状态与分析卡。
function RunMonitorKpis({ report }: { report: RunMonitor | null }) {
  if (!report) return null;
  const totals = report.totals;
  const rows = (report.daily || []).map((d) => ({ ...d }));
  // 天数多、运行少时整数会显示成“日均 0 次”，保留一位小数更诚实。
  const perDay = totals.runs / Math.max(1, report.active_window_days);
  const perDayText = perDay >= 10 ? fmtNum(Math.round(perDay)) : String(Math.round(perDay * 10) / 10);
  return (
    <KpiStrip cols={4}>
      <Kpi
        label={t("运行数 · 近 {days} 天", { days: report.active_window_days })}
        value={fmtNum(totals.runs)}
        spark={rows.map((d) => d.runs)}
        hint={t("日均 {n} 次", { n: perDayText })}
      />
      <Kpi
        label={t("失败率 · 近 {days} 天", { days: report.active_window_days })}
        value={fmtFailRate(totals.failed, totals.runs)}
        spark={rows.map((d) => d.failed)}
        tone="danger"
        hint={t("失败 {n} 次", { n: fmtNum(totals.failed) })}
      />
      <Kpi
        label={t("P50 耗时 · 近 {days} 天", { days: report.active_window_days })}
        value={fmtDur(Math.round(totals.p50_seconds))}
        spark={rows.map((d) => d.p50_seconds)}
        hint={t("中位数")}
      />
      <Kpi
        label={t("P95 耗时 · 近 {days} 天", { days: report.active_window_days })}
        value={fmtDur(Math.round(totals.p95_seconds))}
        spark={rows.map((d) => d.p95_seconds)}
        hint={t("95% 的运行快于此")}
      />
    </KpiStrip>
  );
}

// 运行监控：近 N 天运行量与失败柱（KPI 已提升为页面级 KpiStrip）。
function RunMonitorCard({ report }: { report: RunMonitor | null }) {
  const extra = (
    <span className="text-caption text-muted-foreground">
      {report ? t("近 {days} 天", { days: report.active_window_days }) : ""}
    </span>
  );
  if (!report) {
    return (
      <Card title={<Heading>{t("运行概况")}</Heading>} extra={extra}>
        <p className="py-6 text-center text-caption text-muted-foreground">{t("暂时读不到运行监控，稍后刷新再试。")}</p>
      </Card>
    );
  }
  const totals = report.totals;
  const rows = (report.daily || []).map((d) => ({
    ...d,
    label: fmtAxisDate(d.date),
    completed: Math.max(0, d.runs - d.failed),
  }));
  return (
    <Card title={<Heading>{t("运行概况")}</Heading>} extra={extra}>
      <div className="flex flex-wrap gap-x-5 gap-y-1 text-caption text-muted-foreground">
        <span>{t("活跃智能体 {n} 个", { n: fmtNum(totals.agents) })}</span>
        <span>{t("活跃工作区 {n} 个", { n: fmtNum(totals.workspaces) })}</span>
        <span>{t("平均耗时 {duration}", { duration: fmtDur(Math.round(totals.avg_seconds)) })}</span>
      </div>
      <div className="mt-3 h-44">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={rows} margin={{ left: 0, right: 8, top: 8, bottom: 0 }} accessibilityLayer>
            <CartesianGrid {...CHART_GRID} />
            <XAxis dataKey="label" {...CHART_AXIS} ticks={axisTicks(rows.map((r) => r.label))} interval={0} />
            <YAxis {...CHART_AXIS} width="auto" allowDecimals={false} />
            <Tooltip
              {...CHART_TOOLTIP}
              content={({ payload, label }) => {
                const row = payload?.[0]?.payload as (typeof rows)[number] | undefined;
                if (!row) return null;
                return (
                  <div className="rounded-lg border border-surface-border bg-popover px-3 py-2 text-caption shadow-[var(--floating-shadow)]">
                    <div className="mb-1 font-medium">{label}</div>
                    <div>{t("完成 {completed} · 失败 {failed}", { completed: fmtNum(row.completed), failed: fmtNum(row.failed) })}</div>
                    <div className="text-muted-foreground">
                      P50 {fmtDur(Math.round(row.p50_seconds))} · P95 {fmtDur(Math.round(row.p95_seconds))}
                    </div>
                  </div>
                );
              }}
            />
            <Bar dataKey="completed" stackId="runs" fill="var(--chart-1)" isAnimationActive={false} />
            <Bar dataKey="failed" stackId="runs" fill="var(--chart-fail)" radius={CHART_BAR_RADIUS} isAnimationActive={false} />
          </BarChart>
        </ResponsiveContainer>
      </div>
      <div className="mt-2 flex flex-wrap items-center gap-3 text-caption text-muted-foreground">
        <span className="inline-flex items-center gap-1.5">
          <span className="size-2 rounded-sm" style={{ background: "var(--chart-1)" }} />
          {t("完成")}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="size-2 rounded-sm" style={{ background: "var(--chart-fail)" }} />
          {t("失败")}
        </span>
      </div>
    </Card>
  );
}

function Instances({ items, status }: { items: OpsInstance[]; status: OpsStatus }) {
  const latest = items.reduce((m, it) => (it.checked_at && it.checked_at > m ? it.checked_at : m), "");
  return (
    <Card
      title={<Heading>{t("服务状态")}</Heading>}
      extra={
        <span className="flex items-center gap-2">
          <span className="text-caption text-muted-foreground">{t("更新于 {time}", { time: latest ? fmtClock(latest) : "—" })}</span>
          <StatusTag status={status} />
        </span>
      }
    >
      {items.length === 0 ? (
        <p className="mt-3 text-caption text-muted-foreground">{t("暂无可检查的服务。")}</p>
      ) : (
        <ul className="mt-3 divide-y divide-border/70">
          {items.map((it) => (
            <li key={it.role} className="py-2.5 first:pt-0 last:pb-0">
              <div className="flex flex-wrap items-center gap-2">
                <span className="inline-flex items-center gap-1.5 text-body font-medium">{it.name}</span>
                <StatusTag status={it.status} />
                <span className="text-caption text-muted-foreground">
                  {it.latency_ms > 0 ? t("检查耗时 {ms} ms", { ms: it.latency_ms }) : t("检查于 {time}", { time: fmtClock(it.checked_at) })}
                </span>
              </div>
              {it.status === "unknown" ? <p className="mt-1 text-caption text-muted-foreground">{t("暂时无法确认该服务状态。")}</p> : null}
              <details className="mt-1 text-caption text-muted-foreground">
                <DisclosureSummary>{t("查看检查项")}</DisclosureSummary>
                <p className="mt-1">{it.summary}</p>
                <ul className="mt-2 grid gap-1 sm:grid-cols-2">
                  {it.checks.map((c) => (
                    <li key={c.key} className="flex flex-wrap items-baseline gap-1.5 text-caption">
                      <span className={checkTone(c.status)}>{STATUS_LABEL[c.status] || t("未知")}</span>
                      <span className="text-foreground">{c.label}</span>
                      <span className="text-muted-foreground">{c.detail}</span>
                    </li>
                  ))}
                </ul>
              </details>
            </li>
          ))}
        </ul>
      )}
      {status === "bad" || status === "warn" ? (
        <p className="mt-3 border-t border-border pt-3 text-caption text-muted-foreground">
          {t("请稍后重试，或联系管理员检查服务状态。")}
        </p>
      ) : null}
    </Card>
  );
}

function Queue({ ops }: { ops: OpsView }) {
  const q = ops.queue;
  // 阈值与后端一致：5 分钟内正常、15 分钟内关注、超过 15 分钟异常。
  // 不写死「超过 5 分钟需关注」——实际等了 2 小时还提示 5 分钟会让人以为阈值失效。
  const wait = q.oldest_wait_seconds || 0;
  const stale = q.stale || 0;
  const waitHint =
    q.queued === 0
      ? t("当前无排队")
      : wait > 900
        ? t("已超 15 分钟")
        : wait > 300
          ? t("已超 5 分钟")
          : t("5 分钟内正常");
  return (
    <Card
      title={<Heading>{t("任务队列")}</Heading>}
      extra={
        <span className="flex items-center gap-2">
          <span className="text-caption text-muted-foreground">{t("更新于 {time}", { time: fmtClock(q.observed_at) || "—" })}</span>
          <StatusTag status={q.status} />
        </span>
      }
    >
      <KpiStrip cols={4} exact flush dense>
        <Kpi
          compact
          label={t("排队中")}
          value={fmtNum(q.queued)}
          hint={q.dispatched > 0 ? t("含已派发 {n}", { n: fmtNum(q.dispatched) }) : t("等待领取")}
        />
        <Kpi compact label={t("最长等待")} value={q.queued > 0 ? lagText(q.oldest_wait_seconds) : "—"} hint={waitHint} />
        <Kpi compact label={t("运行中")} value={fmtNum(q.running)} hint={t("正在执行")} />
        <Kpi
          compact
          label={t("等待超时")}
          value={fmtNum(stale)}
          hint={stale > 0 ? t("已超 15 分钟") : t("无等待超时")}
        />
      </KpiStrip>
      <p className="mt-3 text-body">{q.summary}</p>
      {q.hint ? <p className="mt-2 text-caption text-muted-foreground">{q.hint}</p> : null}
      {q.oldest_task && q.queued > 0 ? (
        <div className="mt-3 flex flex-wrap items-baseline gap-x-2 gap-y-1 border-t border-border pt-3 text-caption">
          <span className="text-muted-foreground">{t("最久排队")}</span>
          <span className="font-medium text-foreground">{q.oldest_task.agent_name || t("未知智能体")}</span>
          {q.oldest_task.workspace_name ? <span className="text-muted-foreground">· {q.oldest_task.workspace_name}</span> : null}
          {q.oldest_task.issue_title ? (
            <span className="max-w-full truncate text-muted-foreground" title={q.oldest_task.issue_title}>
              · {q.oldest_task.issue_title}
            </span>
          ) : null}
          <span className="text-muted-foreground">{t("· 创建于 {time}", { time: fmtTime(q.oldest_task.created_at) })}</span>
        </div>
      ) : null}
    </Card>
  );
}

function Failures({ report, onNavigate }: { report: ErrorReport | null; onNavigate: (page: Page, q?: string, tab?: StatsTab) => void }) {
  const extra = (
    <Button variant="outline" size="md" onClick={() => onNavigate("stats", undefined, "errors")}>
      {t("查看错误页")}
    </Button>
  );
  if (!report) {
    return (
      <Card title={<Heading>{t("失败运行（近 7 天）")}</Heading>} extra={extra}>
        <p className="py-6 text-center text-caption text-muted-foreground">{t("暂时无法读取失败运行数据，请稍后重试。")}</p>
      </Card>
    );
  }
  const totals = report.totals;
  const top = [...(report.by_agent || [])].sort((a, b) => b.failed - a.failed).slice(0, 3);
  // 除三格 KPI 外补上接口已经给的每日失败与失败构成：
  // 只放数字看不出这几天是否一直干净，也看不出失败主要卡在哪一类。
  const daily = report.daily || [];
  const classTotal = (report.classes || []).reduce((sum, c) => sum + c.count, 0);
  // 失败为 0 时不画趋势与构成：空坐标系（只剩刻度和一个日期）比留白更像出错，
  // 而且与下面的空态块语义重复。
  const hasFailure = totals.failed > 0;
  return (
    <Card title={<Heading>{t("失败运行（近 7 天）")}</Heading>} extra={extra}>
      <div className="flex min-h-0 flex-col">
      <KpiStrip cols={3} exact flush>
        <Kpi label={t("失败")} value={fmtNum(totals.failed)} hint={t("完成 + 失败共 {n} 次", { n: fmtNum(totals.total) })} />
        <Kpi label={t("失败率")} value={fmtFailRate(totals.failed, totals.total)} />
        <Kpi label={t("涉及智能体")} value={fmtNum((report.by_agent || []).length)} />
      </KpiStrip>
      {/* 没有失败时不留空态块：改成一行状态说明 + 失败走势。
          空态块既占地方又只重复「没有失败」这一件事，走势还能看出这几天是否一直干净。 */}
      {hasFailure && classTotal > 0 ? (
        <div className="mt-3">
          <p className="text-caption font-medium text-muted-foreground">{t("失败构成")}</p>
          <FailureBreakdown classes={report.classes || []} />
        </div>
      ) : null}
      {top.length ? (
        <>
          <p className="mt-3 text-caption font-medium text-muted-foreground">{t("失败最多的智能体")}</p>
          <ul className="mt-1.5 space-y-1">
            {top.map((row) => (
              <li key={row.agent_id} className="flex items-baseline justify-between gap-3 text-caption">
                <span className="truncate">{row.agent_name}</span>
                <span className="shrink-0 tabular-nums text-muted-foreground">
                  {t("失败 {failed} · 共 {total} 次", { failed: fmtNum(row.failed), total: fmtNum(row.total) })}
                </span>
              </li>
            ))}
          </ul>
        </>
      ) : null}
      {!hasFailure ? (
        <p className="mt-3 text-caption text-muted-foreground">
          {totals.total > 0
            ? t("近 7 天没有失败的运行，{n} 次运行全部完成。", { n: fmtNum(totals.total) })
            : t("近 7 天没有失败的运行。")}
        </p>
      ) : null}
      {/* 走势始终画：零失败时画每日运行数（有真实数据，不是空坐标系），
          有失败时画每日失败数。 */}
      {daily.length ? (
        <div className="mt-3">
          <p className="text-caption font-medium text-muted-foreground">
            {hasFailure
              ? t("近 {days} 天失败走势", { days: daily.length })
              : t("近 {days} 天运行走势", { days: daily.length })}
          </p>
          <div className="mt-1.5 h-28">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart
                accessibilityLayer
                data={daily.map((d) => ({ label: fmtAxisDate(d.date), failed: d.failed, runs: d.total }))}
                margin={{ left: 0, right: 8, top: 8, bottom: 0 }}
              >
                <CartesianGrid {...CHART_GRID} />
                <XAxis dataKey="label" {...CHART_AXIS} ticks={axisTicks(daily.map((d) => fmtAxisDate(d.date)))} interval={0} />
                <YAxis {...CHART_AXIS} width="auto" allowDecimals={false} />
                <Tooltip {...CHART_TOOLTIP} />
                {hasFailure ? (
                  <Bar dataKey="failed" name={t("失败")} fill="var(--chart-fail)" radius={CHART_BAR_RADIUS} isAnimationActive={false} />
                ) : (
                  <Bar dataKey="runs" name={t("运行数")} fill="var(--chart-1)" radius={CHART_BAR_RADIUS} isAnimationActive={false} />
                )}
              </BarChart>
            </ResponsiveContainer>
          </div>
        </div>
      ) : null}
      </div>
    </Card>
  );
}

const FRESHNESS_LABEL: Record<string, string> = {
  usage: t("用量数据"),
  runs: t("运行数据"),
  runtimes: t("运行时状态"),
};

function Freshness({
  items,
  status,
  consistency,
  crossDimension,
}: {
  items: OpsFreshness[];
  status: OpsStatus;
  consistency?: OpsConsistency;
  crossDimension?: OpsCrossDimension;
}) {
  const issueCount = items.filter((item) => item.status !== "ok").length;
  const summary =
    status === "ok"
      ? t("全部数据已更新")
      : issueCount > 0
        ? t("{n} 项数据需要关注", { n: issueCount })
        : t("暂时无法确认更新时间");
  return (
    <Card title={<Heading>{t("数据更新")}</Heading>} extra={<StatusTag status={status} />}>
      <p className="text-caption text-muted-foreground">{summary}</p>
      {items.length === 0 ? (
        <p className="mt-3 text-caption text-muted-foreground">{t("暂时无法读取更新状态，请稍后重试。")}</p>
      ) : (
        <ul className="mt-2 divide-y divide-border/70">
          {items.map((it) => (
            <li key={it.key} className="py-2.5">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-body font-medium">{FRESHNESS_LABEL[it.key] || it.label}</span>
                <StatusTag status={it.status} />
                {it.feeds ? <span className="text-caption text-muted-foreground">{t("用于 {feeds}", { feeds: it.feeds })}</span> : null}
              </div>
              <div className="mt-1 flex flex-wrap gap-x-5 gap-y-0.5 text-caption text-muted-foreground">
                <span>{t("更新至 {time}", { time: it.watermark ? fmtTime(it.watermark) : "—" })}</span>
                {it.lag_seconds > 0 ? <span>{t("延迟 {duration}", { duration: lagText(it.lag_seconds) })}</span> : null}
              </div>
              {it.status !== "ok" && it.detail ? <p className="mt-1 text-caption">{it.detail}</p> : null}
              {it.error ? (
                <details className="mt-1 text-caption text-muted-foreground">
                  <DisclosureSummary>{t("查看错误")}</DisclosureSummary>
                  <code className="mt-1 block break-all rounded-md bg-muted px-2 py-1 font-mono text-micro">{it.error}</code>
                </details>
              ) : null}
            </li>
          ))}
        </ul>
      )}
      {consistency ? (
        <div className="mt-3 border-t border-border pt-3">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-body font-medium">{t("用量数据核对")}</span>
            <StatusTag status={consistency.status} />
            <span className="text-caption text-muted-foreground">
              {consistency.hours >= 24
                ? t("近 {days} 天，汇总值与明细值比对", { days: Math.round(consistency.hours / 24) })
                : t("近 {hours} 小时，汇总值与明细值比对", { hours: consistency.hours })}
            </span>
          </div>
          <div className="mt-1 flex flex-wrap gap-x-5 gap-y-0.5 text-caption text-muted-foreground">
            <span>{t("汇总值 {n}", { n: fmtNum(consistency.hourly_tokens) })}</span>
            <span>{t("明细值 {n}", { n: fmtNum(consistency.raw_tokens) })}</span>
            <span>{t("差异 {value}%", { value: consistency.deviation })}</span>
          </div>
          {consistency.status !== "ok" ? <p className="mt-1 text-caption">{consistency.detail}</p> : null}
        </div>
      ) : null}
      {crossDimension ? (
        <div className="mt-3 border-t border-border pt-3">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-body font-medium">{t("各分类汇总核对")}</span>
            <StatusTag status={crossDimension.status} />
            <span className="text-caption text-muted-foreground">
              {crossDimension.hours >= 24
                ? t("近 {days} 天，按智能体、工作区、模型、模型供应商、成员分别汇总后与明细总量比对", {
                    days: Math.round(crossDimension.hours / 24),
                  })
                : t("近 {hours} 小时，按智能体、工作区、模型、模型供应商、成员分别汇总后与明细总量比对", {
                    hours: crossDimension.hours,
                  })}
            </span>
          </div>
          <div className="mt-1 flex flex-wrap gap-x-5 gap-y-0.5 text-caption text-muted-foreground">
            <span>{t("明细总量 {n}", { n: fmtNum(crossDimension.total_tokens) })}</span>
            {(crossDimension.dimensions || []).map((d) => (
              <span key={d.key} className={d.diff !== 0 ? "text-destructive" : undefined}>
                {d.label} {fmtNum(d.tokens)}
                {d.diff !== 0
                  ? d.diff > 0
                    ? t("（多计 {n}）", { n: fmtNum(Math.abs(d.diff)) })
                    : t("（少计 {n}）", { n: fmtNum(Math.abs(d.diff)) })
                  : ""}
              </span>
            ))}
          </div>
          {crossDimension.status !== "ok" && crossDimension.detail ? <p className="mt-1 text-caption">{crossDimension.detail}</p> : null}
        </div>
      ) : null}
    </Card>
  );
}

// 运行监控：现在有没有问题。只读，不提供重试、取消、升级。
// 实例健康与队列/数据更新来自 /api/ops；运行趋势来自 /api/monitor；
// 失败运行与运行时分布复用统计接口，不重画图表。
import { useState } from "react";
import { Activity, AlertTriangle, ChevronDown, ChevronRight, CircleAlert, Database, Gauge, HeartPulse, Server, Users } from "lucide-react";
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { getJSON } from "../lib/api";
import { fmtAxisDate, fmtClock, fmtDur, fmtFailRate, fmtNum, fmtTime, lagText } from "../lib/format";
import { classColor, classLabel } from "../lib/failure-class";
import type {
  DaemonVersionTimeline,
  ErrorReport,
  OpsConsistency,
  OpsCrossDimension,
  OpsFreshness,
  OpsInstance,
  OpsStatus,
  OpsView,
  Page,
  RunMonitor,
  RuntimeList,
  RuntimeRow,
  StatsTab,
} from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { Heading } from "../components/field";
import { Button } from "../components/button";
import { Card, EmptyState, Kpi, KpiStrip, LoadingBar, Seg, Skeleton, ErrorState } from "../components/ui";
import { CHART_AXIS, CHART_BAR_RADIUS, CHART_GRID, CHART_TOOLTIP, axisTicks } from "../components/chart-style";

const STATUS_LABEL: Record<string, string> = { ok: "正常", warn: "关注", bad: "异常", unknown: "未知" };

const STATUS_TONE: Record<string, string> = {
  ok: "bg-success/15 text-success",
  warn: "bg-warning/15 text-warning",
  bad: "bg-destructive/15 text-destructive",
  unknown: "bg-muted text-muted-foreground",
};

function checkTone(status: string) {
  switch (status) {
    case "ok":
      return "text-success";
    case "bad":
      return "text-destructive";
    case "warn":
      return "text-warning";
    default:
      return "text-muted-foreground";
  }
}

export function StatusTag({ status }: { status: OpsStatus | string }) {
  return (
    <span className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-caption whitespace-nowrap ${STATUS_TONE[status] || STATUS_TONE.unknown}`}>
      <span className={`size-1.5 rounded-full ${status === "ok" ? "bg-success" : status === "warn" ? "bg-warning" : status === "bad" ? "bg-destructive" : "bg-muted-foreground"}`} />
      {STATUS_LABEL[status] || "未知"}
    </span>
  );
}

type OpsData = {
  ops: OpsView;
  errors: ErrorReport | null;
  runtimes: RuntimeList | null;
  monitor: RunMonitor | null;
  daemonVersions: DaemonVersionTimeline | null;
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
    // 运维页先保证自己出得来：实例健康是 /api/ops 的核心，
    // 失败与运行时只用于补充；后者取不到也不该把整页换成错误。
    const ops = await getJSON<OpsView>("/api/ops", { signal });
    const [errors, runtimes, monitor, daemonVersions] = await Promise.all([
      // 失败卡片看近 7 天：只取 1 天时走势只剩一根柱，看不出是否一直干净。
      getJSON<ErrorReport>("/api/errors", { days: 7, signal }).catch(() => null),
      getJSON<RuntimeList>("/api/runtimes", { days: 1, signal }).catch(() => null),
      getJSON<RunMonitor>("/api/monitor", { days, signal }).catch(() => null),
      // 版本时间线固定看 30 天：升级进度要跨版本周期才看得出，
      // 跟着页面时间范围变会让「趋势」忽长忽短。
      getJSON<DaemonVersionTimeline>("/api/daemon-versions", { days: 30, signal }).catch(() => null),
    ]);
    return { ops, errors, runtimes, monitor, daemonVersions };
  });

  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton cards={4} />;
  const { ops, errors, runtimes, monitor, daemonVersions } = data;

  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <RunMonitorCard report={monitor} />
      <Instances items={ops.instances.items} status={ops.instances.status} />
      <Queue ops={ops} />
      {/* 两张卡不再并排：版本分布有 7 个 provider、39 个版本行，
          与只有三格 KPI 的失败运行卡并排必然一边高一边低。
          各自独占一行后不存在高度差。 */}
      <Failures report={errors} onNavigate={onNavigate} />
      <Runtimes list={runtimes} versions={daemonVersions} onNavigate={onNavigate} />
      <Freshness items={ops.freshness.items} status={ops.freshness.status} consistency={ops.consistency} crossDimension={ops.cross_dimension} />
    </div>
  );
}

// 运行监控：近 7 天运行量与失败柱，加上整窗的失败率与耗时分位。
// 分位只回答「多数运行有多快」，不替代运行时的单次耗时。
function RunMonitorCard({ report }: { report: RunMonitor | null }) {
  const extra = (
    <span className="text-caption text-muted-foreground">
      {report ? `最近 ${report.active_window_days} 天` : ""}
    </span>
  );
  if (!report) {
    return (
      <Card title={<Heading icon={Gauge}>运行概况</Heading>} extra={extra}>
        <p className="py-6 text-center text-caption text-muted-foreground">暂时读不到运行监控，稍后刷新再试。</p>
      </Card>
    );
  }
  const t = report.totals;
  const rows = (report.daily || []).map((d) => ({
    ...d,
    label: fmtAxisDate(d.date),
    completed: Math.max(0, d.runs - d.failed),
  }));
  // 天数多、运行少时整数会显示成“日均 0 次”，保留一位小数更诚实。
  const perDay = t.runs / Math.max(1, report.active_window_days);
  const perDayText = perDay >= 10 ? fmtNum(Math.round(perDay)) : String(Math.round(perDay * 10) / 10);
  return (
    <Card title={<Heading icon={Gauge}>运行概况</Heading>} extra={extra}>
      <KpiStrip cols={4} flush>
        <Kpi label="运行数" value={fmtNum(t.runs)} spark={rows.map((d) => d.runs)} hint={`日均 ${perDayText} 次`} />
        <Kpi label="失败率" value={fmtFailRate(t.failed, t.runs)} icon={<CircleAlert className="size-3.5" />} spark={rows.map((d) => d.failed)} tone="danger" hint={`失败 ${fmtNum(t.failed)} 次`} />
        <Kpi label="P50 耗时" value={fmtDur(Math.round(t.p50_seconds))} spark={rows.map((d) => d.p50_seconds)} hint="中位数" />
        <Kpi label="P95 耗时" value={fmtDur(Math.round(t.p95_seconds))} spark={rows.map((d) => d.p95_seconds)} hint="95% 的运行快于此" />
      </KpiStrip>
      <div className="mt-3 flex flex-wrap gap-x-5 gap-y-1 text-caption text-muted-foreground">
        <span>活跃智能体 {fmtNum(t.agents)} 个</span>
        <span>活跃工作区 {fmtNum(t.workspaces)} 个</span>
        <span>平均耗时 {fmtDur(Math.round(t.avg_seconds))}</span>
      </div>
      <div className="mt-3 h-44">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={rows} margin={{ left: 0, right: 8, top: 8, bottom: 0 }}>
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
                    <div>完成 {fmtNum(row.completed)} · 失败 {fmtNum(row.failed)}</div>
                    <div className="text-muted-foreground">
                      P50 {fmtDur(Math.round(row.p50_seconds))} · P95 {fmtDur(Math.round(row.p95_seconds))}
                    </div>
                  </div>
                );
              }}
            />
            <Bar dataKey="completed" stackId="runs" fill="var(--chart-1)" />
            <Bar dataKey="failed" stackId="runs" fill="var(--chart-fail)" radius={CHART_BAR_RADIUS} />
          </BarChart>
        </ResponsiveContainer>
      </div>
      <div className="mt-2 flex flex-wrap items-center gap-3 text-caption text-muted-foreground">
        <span className="inline-flex items-center gap-1.5">
          <span className="size-2 rounded-sm" style={{ background: "var(--chart-1)" }} />
          完成
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="size-2 rounded-sm" style={{ background: "var(--chart-fail)" }} />
          失败
        </span>
      </div>
    </Card>
  );
}

function Instances({ items, status }: { items: OpsInstance[]; status: OpsStatus }) {
  return (
    <Card title={<Heading icon={HeartPulse}>服务状态</Heading>} extra={<StatusTag status={status} />}>
      {items.length === 0 ? (
        <p className="mt-3 text-caption text-muted-foreground">没有可检查的实例。</p>
      ) : (
        <ul className="mt-3 divide-y divide-border/70">
          {items.map((it) => (
            <li key={it.role} className="py-3 first:pt-0 last:pb-0">
              <div className="flex flex-wrap items-center gap-2">
                <span className="inline-flex items-center gap-1.5 text-body font-medium">
                  <Server className="size-3.5 text-muted-foreground" aria-hidden="true" />
                  {it.name}
                </span>
                <StatusTag status={it.status} />
                <span className="text-caption text-muted-foreground">
                  {it.latency_ms > 0 ? `检查耗时 ${it.latency_ms} ms` : `检查于 ${fmtClock(it.checked_at)}`}
                </span>
              </div>
              {it.status === "unknown" ? <p className="mt-1 text-caption text-muted-foreground">暂时无法确认该服务状态。</p> : null}
              <details className="mt-1 text-caption text-muted-foreground">
                <summary className="cursor-pointer">查看检查项</summary>
                <p className="mt-1">{it.summary}</p>
                <ul className="mt-2 grid gap-1 sm:grid-cols-2">
                  {it.checks.map((c) => (
                    <li key={c.key} className="flex flex-wrap items-baseline gap-1.5 text-caption">
                      <span className={checkTone(c.status)}>{STATUS_LABEL[c.status] || "未知"}</span>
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
          请稍后重试，或联系管理员检查服务状态。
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
  const waitHint = q.queued === 0 ? "当前没有排队任务" : wait > 900 ? "已超过异常阈值" : wait > 300 ? "已超过关注阈值" : "5 分钟内正常";
  return (
    <Card
      title={<Heading icon={Activity}>任务队列</Heading>}
      extra={
        <span className="flex items-center gap-2">
          <span className="text-caption text-muted-foreground">更新于 {fmtClock(q.observed_at) || "—"}</span>
          <StatusTag status={q.status} />
        </span>
      }
    >
      <KpiStrip cols={4} flush>
        <Kpi label="排队中" value={fmtNum(q.queued)} hint={q.dispatched > 0 ? `另有已派发 ${fmtNum(q.dispatched)}` : "等待运行时领取"} />
        <Kpi label="最长等待" value={q.queued > 0 ? lagText(q.oldest_wait_seconds) : "—"} hint={waitHint} />
        <Kpi label="运行中" value={fmtNum(q.running)} hint="正在执行的任务" />
        <Kpi
          label="滞留任务"
          value={fmtNum(stale)}
          hint={stale > 0 ? "等待超过 15 分钟未被领取" : "没有超过 15 分钟的等待"}
        />
      </KpiStrip>
      <p className="mt-3 text-body">{q.summary}</p>
      {q.hint ? <p className="mt-2 text-caption text-muted-foreground">{q.hint}</p> : null}
      {q.oldest_task && q.queued > 0 ? (
        <div className="mt-3 flex flex-wrap items-baseline gap-x-2 gap-y-1 border-t border-border pt-3 text-caption">
          <span className="text-muted-foreground">最久排队</span>
          <span className="font-medium text-foreground">{q.oldest_task.agent_name || "未知智能体"}</span>
          {q.oldest_task.workspace_name ? <span className="text-muted-foreground">· {q.oldest_task.workspace_name}</span> : null}
          {q.oldest_task.issue_title ? (
            <span className="max-w-full truncate text-muted-foreground" title={q.oldest_task.issue_title}>
              · {q.oldest_task.issue_title}
            </span>
          ) : null}
          <span className="text-muted-foreground">· 创建于 {fmtTime(q.oldest_task.created_at)}</span>
        </div>
      ) : null}
    </Card>
  );
}

function Failures({ report, onNavigate }: { report: ErrorReport | null; onNavigate: (page: Page, q?: string, tab?: StatsTab) => void }) {
  const extra = (
    <Button variant="outline" size="sm" onClick={() => onNavigate("stats", undefined, "errors")}>
      查看错误页
    </Button>
  );
  if (!report) {
    return (
      <Card title={<Heading icon={AlertTriangle}>失败运行（近 7 天）</Heading>} extra={extra}>
        <p className="py-6 text-center text-caption text-muted-foreground">暂时无法读取失败运行数据，请稍后重试。</p>
      </Card>
    );
  }
  const t = report.totals;
  const top = [...(report.by_agent || [])].sort((a, b) => b.failed - a.failed).slice(0, 3);
  // 与右侧「运行时状态」并排时两卡等高：只放三格 KPI 和三行文字会空出大半张卡，
  // 所以这里补上接口已经给的每日失败与失败构成，让密度与右侧的版本分布相当。
  const daily = report.daily || [];
  const classTotal = (report.classes || []).reduce((sum, c) => sum + c.count, 0);
  // 失败为 0 时不画趋势与构成：空坐标系（只剩刻度和一个日期）比留白更像出错，
  // 而且与下面的空态块语义重复。
  const hasFailure = t.failed > 0;
  return (
    <Card title={<Heading icon={AlertTriangle}>失败运行（近 7 天）</Heading>} extra={extra}>
      <div className="flex min-h-0 flex-col">
      <KpiStrip cols={3} exact flush>
        <Kpi label="失败" value={fmtNum(t.failed)} hint={`完成 + 失败共 ${fmtNum(t.total)} 次`} />
        <Kpi label="失败率" value={fmtFailRate(t.failed, t.total)} icon={<CircleAlert className="size-3.5" />} />
        <Kpi label="涉及智能体" value={fmtNum((report.by_agent || []).length)} icon={<Users className="size-3.5" />} />
      </KpiStrip>
      {/* 没有失败时不留空态块：改成一行状态说明 + 失败走势。
          空态块既占地方又只重复「没有失败」这一件事，走势还能看出这几天是否一直干净。 */}
      {hasFailure && classTotal > 0 ? (
        <div className="mt-3">
          <p className="text-caption font-medium text-muted-foreground">失败构成</p>
          <div className="mt-1.5 flex h-2 overflow-hidden rounded-full bg-muted">
            {(report.classes || []).map((c) => (
              <div
                key={c.name}
                title={`${classLabel(c.name)} ${fmtNum(c.count)}`}
                style={{ width: `${(c.count / classTotal) * 100}%`, backgroundColor: classColor(c.name) }}
              />
            ))}
          </div>
          <div className="mt-1.5 flex flex-wrap gap-x-3 gap-y-1 text-micro text-muted-foreground">
            {(report.classes || []).map((c) => (
              <span key={c.name} className="inline-flex items-center gap-1">
                <span className="size-2 shrink-0 rounded-sm" style={{ background: classColor(c.name) }} />
                {classLabel(c.name)} {fmtNum(c.count)}
              </span>
            ))}
          </div>
        </div>
      ) : null}
      {top.length ? (
        <>
          <p className="mt-3 text-caption font-medium text-muted-foreground">失败最多的智能体</p>
          <ul className="mt-1.5 space-y-1">
            {top.map((row) => (
              <li key={row.agent_id} className="flex items-baseline justify-between gap-3 text-caption">
                <span className="truncate">{row.agent_name}</span>
                <span className="shrink-0 tabular-nums text-muted-foreground">
                  失败 {fmtNum(row.failed)} · 共 {fmtNum(row.total)} 次
                </span>
              </li>
            ))}
          </ul>
        </>
      ) : null}
      {!hasFailure ? (
        <p className="mt-3 text-caption text-muted-foreground">
          近 7 天没有失败的运行{t.total > 0 ? `，${fmtNum(t.total)} 次运行全部完成` : ""}。
        </p>
      ) : null}
      {/* 走势始终画：零失败时画每日运行数（有真实数据，不是空坐标系），
          有失败时画每日失败数。这样卡片在任何状态下都有等量的信息，
          与右侧并排时不会一边高一边低。 */}
      {daily.length ? (
        <div className="mt-3">
          <p className="text-caption font-medium text-muted-foreground">
            近 {daily.length} 天{hasFailure ? "失败走势" : "运行走势"}
          </p>
          <div className="mt-1.5 h-28">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart
                data={daily.map((d) => ({ label: fmtAxisDate(d.date), failed: d.failed, runs: d.total }))}
                margin={{ left: 0, right: 8, top: 8, bottom: 0 }}
              >
                <CartesianGrid {...CHART_GRID} />
                <XAxis dataKey="label" {...CHART_AXIS} ticks={axisTicks(daily.map((d) => fmtAxisDate(d.date)))} interval={0} />
                <YAxis {...CHART_AXIS} width="auto" allowDecimals={false} />
                <Tooltip {...CHART_TOOLTIP} />
                {hasFailure ? (
                  <Bar dataKey="failed" name="失败" fill="var(--chart-fail)" radius={CHART_BAR_RADIUS} />
                ) : (
                  <Bar dataKey="runs" name="运行数" fill="var(--chart-1)" radius={CHART_BAR_RADIUS} />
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

// 运行时部署构成：除 local / cloud 外，托管运行时（runtime_mode=cloud_service）
// 单独统计；只写 local / cloud 会让两项加起来对不上总数。
export function runtimeDeployHint(sum: { local: number; cloud_service: number; cloud: number }) {
  const parts = [fmtNum(sum.local) + " 本地"];
  if (sum.cloud_service > 0) parts.push(fmtNum(sum.cloud_service) + " 云服务");
  if (sum.cloud > 0) parts.push(fmtNum(sum.cloud) + " 云端");
  return parts.join(" · ");
}

function Runtimes({
  list,
  versions,
  onNavigate,
}: {
  list: RuntimeList | null;
  versions: DaemonVersionTimeline | null;
  onNavigate: (page: Page, q?: string, tab?: StatsTab) => void;
}) {
  // 两个版本维度回答不同的问题：守护进程版本看升级进度（还有多少台没升），
  // 工具版本看各 Agent CLI（Codex、Claude Code、Cursor 等）的版本碎片化。
  const [view, setView] = useState<"daemon" | "tool">("daemon");
  const [showAllTools, setShowAllTools] = useState(false);
  const [openTool, setOpenTool] = useState("");
  const extra = (
    <Button variant="outline" size="sm" onClick={() => onNavigate("runtimes")}>
      查看运行时
    </Button>
  );
  if (!list) {
    return (
      <Card title={<Heading icon={Server}>运行时状态</Heading>} extra={extra}>
        <p className="py-6 text-center text-caption text-muted-foreground">暂时无法读取运行时数据，请稍后重试。</p>
      </Card>
    );
  }
  const sum = list.summary;
  const items = list.items || [];
  const daemons = daemonVersionRows(items);
  const allGroups = toolVersionGroups(items);
  const toolVersionCount = allGroups.reduce((n, g) => n + g.versions.length, 0);
  // 换视图时收回展开态，避免新视图一上来就是全展开。
  const switchView = (next: "daemon" | "tool") => {
    setShowAllTools(false);
    setOpenTool("");
    setView(next);
  };
  const shownGroups = showAllTools ? allGroups : allGroups.slice(0, TOOL_PROVIDER_LIMIT);
  return (
    <Card title={<Heading icon={Server}>运行时状态</Heading>} extra={extra}>
      <KpiStrip cols={3} exact flush>
        <Kpi label="运行时" value={fmtNum(sum.total)} hint={runtimeDeployHint(sum)} />
        <Kpi label="在线" value={fmtNum(sum.online)} hint={sum.total ? "在线率 " + fmtNum(Math.round((sum.online / sum.total) * 100)) + "%" : "尚无运行时"} />
        <Kpi label="离线" value={fmtNum(sum.offline)} hint={sum.offline > 0 ? "不会接到新任务" : "没有离线运行时"} />
      </KpiStrip>
      {sum.registrations && sum.registrations > sum.total ? (
        <p className="mt-2 text-caption text-muted-foreground">
          运行时按守护进程 + 供应商去重（自定义运行时按配置区分，共 {fmtNum(sum.registrations)} 条工作区登记）。
        </p>
      ) : null}
      <div className="mt-3 flex flex-wrap items-center justify-between gap-2">
        <Seg
          value={view}
          onChange={switchView}
          options={[
            ["daemon", "守护进程版本"],
            ["tool", "工具版本"],
          ]}
        />
        <span className="text-caption text-muted-foreground">
          {view === "daemon"
            ? fmtNum(daemons.length) + " 个版本"
            : fmtNum(allGroups.length) + " 个工具 · " + fmtNum(toolVersionCount) + " 个版本"}
        </span>
      </div>
      {view === "daemon" ? (
        daemons.length === 0 ? (
          <EmptyState title="还没有运行时上报守护进程版本" />
        ) : versions ? (
          <DaemonVersionChart timeline={versions} />
        ) : (
          <p className="mt-3 text-caption text-muted-foreground">暂时无法读取版本信息，请稍后重试。</p>
        )
      ) : allGroups.length === 0 ? (
        <EmptyState title="还没有运行时上报工具版本" />
      ) : (
        <>
          {allGroups.length > TOOL_PROVIDER_LIMIT ? (
            <div className="mt-2 flex justify-end">
              <button
                type="button"
                onClick={() => setShowAllTools((v) => !v)}
                className="text-caption text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
              >
                {showAllTools ? "只看前 " + TOOL_PROVIDER_LIMIT + " 个工具" : "展开全部 " + fmtNum(allGroups.length) + " 个工具"}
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
                    <span className="text-caption text-muted-foreground">
                      {g.active > 0 ? "在用 " + fmtNum(g.active) + " / 共 " + fmtNum(g.total) + " 台" : "共 " + fmtNum(g.total) + " 台，已停用"}
                    </span>
                    <span className="text-caption text-muted-foreground">{fmtNum(g.versions.length)} 个版本</span>
                    {main ? (
                      <span className="ml-auto text-caption text-muted-foreground">
                        主力 <span className="font-mono text-foreground">{shortToolVersion(main.version)}</span> ·{" "}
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
                            title={
                              v.version +
                              "：在用 " +
                              v.active +
                              " 台 / 共 " +
                              v.count +
                              " 台，首次出现 " +
                              (v.firstSeen || "—") +
                              "，最后活跃 " +
                              (v.lastSeen || "—")
                            }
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
        <ul className="mt-3 flex items-center gap-4 text-micro text-muted-foreground">
          <li className="inline-flex items-center gap-2">
            <span className="size-2 shrink-0 rounded-sm" style={{ background: "var(--chart-1)" }} aria-hidden="true" />
            在用
          </li>
          <li className="inline-flex items-center gap-2">
            <span className="size-2 shrink-0 rounded-sm" style={{ background: "var(--chart-1)", opacity: 0.3 }} aria-hidden="true" />
            已停用
          </li>
        </ul>
      ) : null}
    </Card>
  );
}

// ── 守护进程版本分布（对齐 Client Versions 的呈现）────────────
// 运行时代理多时版本可能很多：全量上色 + tooltip 列出全部版本既看不清也读不完。
// 改为版本号最新的三个版本各占一色，更早的版本归入灰色「更早版本」：
// 按版本新旧而不是按台数分桶，新版哪怕只有几台也留在图例里，「谁还没升」仍然看得到。
const DAEMON_TOP = 3;
const DAEMON_COLORS = ["var(--dv-cat-1)", "var(--dv-cat-2)", "var(--dv-cat-3)"];
const DAEMON_OTHER_COLOR = "var(--dv-cat-other)";

export type DaemonChartRow = {
  date: string;
  label: string;
  total: number;
  otherVersions: number;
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

// daemonChartSeries 把快照时间线整理成连续日期的「最新三版 + 更早版本」堆叠序列。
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
  for (const date of dates) {
    const day = byDate.get(date);
    if (!day) continue;
    for (const p of day.versions) inWindow.add(p.version || "未上报");
  }
  // 按版本号新旧取最新三版；解析不出的版本号（raq-* 等）排最旧，自然落进更早版本。
  const top = [...inWindow].sort((a, b) => compareVersions(b, a)).slice(0, DAEMON_TOP);
  const others = Math.max(0, inWindow.size - top.length);
  const segments: DaemonChartSeries["segments"] = top.map((version, i) => ({
    key: "v" + i,
    version,
    color: DAEMON_COLORS[i] || DAEMON_OTHER_COLOR,
    other: false,
  }));
  if (others > 0) {
    segments.push({ key: "other", version: "更早版本", color: DAEMON_OTHER_COLOR, other: true });
  }
  const rows: DaemonChartRow[] = dates.map((date) => {
    const day = byDate.get(date);
    const row: DaemonChartRow = { date, label: fmtAxisDate(date), total: day?.total || 0, otherVersions: 0 };
    for (const s of segments) {
      row[s.key] = 0;
      row[s.key + "_count"] = 0;
    }
    if (!day) return row;
    const otherSet = new Set<string>();
    for (const p of day.versions) {
      const version = p.version || "未上报";
      const seg = segments.find((s) => !s.other && s.version === version);
      const key = seg ? seg.key : "other";
      if (!seg) otherSet.add(version);
      row[key + "_count"] = Number(row[key + "_count"] || 0) + p.count;
      if (row.total > 0) row[key] = Number(row[key] || 0) + (p.count / row.total) * 100;
    }
    row.otherVersions = otherSet.size;
    return row;
  });
  return { rows, segments, others, firstSnapshotDate: days[0].date, coveredDays: days.length };
}

function DaemonVersionChart({ timeline }: { timeline: DaemonVersionTimeline }) {
  const [win, setWin] = useState<"7" | "30">("7");
  const series = daemonChartSeries(timeline, Number(win));
  if (series.rows.length === 0) {
    return (
      <p className="mt-3 text-caption text-muted-foreground">
        版本数据从今天开始记录，后续将显示占比变化。
      </p>
    );
  }
  const { rows, segments, others } = series;
  // 柱子自下而上：更早版本贴基线 → 较新 → 最新在最上面（与 Cursor / Grok 一致），
  // 图例按最新在前排列；颜色承载版本新旧，读者一眼看出是没升还是升了。
  const stack = [...segments].reverse();
  return (
    <>
      <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
        <span className="text-caption text-muted-foreground">按天展示版本占比</span>
        <Seg
          value={win}
          onChange={setWin}
          options={[
            ["7", "近 7 天"],
            ["30", "近 30 天"],
          ]}
        />
      </div>
      <div className="mt-1.5 h-64">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={rows} margin={{ left: 0, right: 8, top: 8, bottom: 0 }} barCategoryGap="25%" maxBarSize={56}>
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
                      <div className="text-muted-foreground">当天暂无数据</div>
                    </div>
                  );
                }
                return (
                  <div className="rounded-lg border border-surface-border bg-popover px-3 py-2 text-caption shadow-[var(--floating-shadow)]">
                    <div className="mb-1 font-medium">
                      {row.date} · 共 {fmtNum(row.total)} 台
                    </div>
                    {segments.map((s) => {
                      const count = Number(row[s.key + "_count"] || 0);
                      if (count === 0) return null;
                      return (
                        <div key={s.key} className="flex items-center gap-1.5">
                          <span className="size-2 shrink-0 rounded-sm" style={{ background: s.color }} />
                          <span className="truncate">{s.other ? "更早版本（" + row.otherVersions + " 个版本）" : s.version}</span>
                          <span className="ml-auto pl-3 tabular-nums">
                            {fmtNum(count)} · {Math.round((count / Math.max(1, row.total)) * 100)}%
                          </span>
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
                radius={i === stack.length - 1 ? CHART_BAR_RADIUS : undefined}
              />
            ))}
          </BarChart>
        </ResponsiveContainer>
      </div>
      {/* 图例按最新在前排列，和柱子自上而下的顺序一致。 */}
      <ul className="mt-3 flex flex-wrap items-center justify-center gap-x-4 gap-y-1.5 text-micro text-muted-foreground">
        {segments.map((s) => (
          <li key={s.key} className="inline-flex items-center gap-2">
            <span className="size-2 shrink-0 rounded-full" style={{ background: s.color }} aria-hidden="true" />
            <span>{s.other ? "更早版本（" + others + " 个）" : s.version}</span>
          </li>
        ))}
      </ul>
      {series.coveredDays < Number(win) ? (
        <p className="mt-2 text-center text-micro text-muted-foreground">
          自 {series.firstSnapshotDate ? fmtAxisDate(series.firstSnapshotDate) : "—"} 起，共 {series.coveredDays} 天
        </p>
      ) : null}
    </>
  );
}

const FRESHNESS_LABEL: Record<string, string> = {
  usage: "用量数据",
  runs: "运行数据",
  runtimes: "运行时状态",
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
      ? "全部数据已更新"
      : issueCount > 0
        ? `${issueCount} 项数据需要关注`
        : "暂时无法确认更新时间";
  return (
    <Card title={<Heading icon={Database}>数据更新</Heading>} extra={<StatusTag status={status} />}>
      <p className="text-caption text-muted-foreground">{summary}</p>
      {items.length === 0 ? (
        <p className="mt-3 text-caption text-muted-foreground">暂时无法读取更新状态，请稍后重试。</p>
      ) : (
        <ul className="mt-2 divide-y divide-border/70">
          {items.map((it) => (
            <li key={it.key} className="py-2.5">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-body font-medium">{FRESHNESS_LABEL[it.key] || it.label}</span>
                <StatusTag status={it.status} />
                {it.feeds ? <span className="text-caption text-muted-foreground">用于 {it.feeds}</span> : null}
              </div>
              <div className="mt-1 flex flex-wrap gap-x-5 gap-y-0.5 text-caption text-muted-foreground">
                <span>更新至 {it.watermark ? fmtTime(it.watermark) : "—"}</span>
                {it.lag_seconds > 0 ? <span>延迟 {lagText(it.lag_seconds)}</span> : null}
              </div>
              {it.status !== "ok" && it.detail ? <p className="mt-1 text-caption">{it.detail}</p> : null}
              {it.error ? (
                <details className="mt-1 text-caption text-muted-foreground">
                  <summary className="cursor-pointer">查看错误</summary>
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
            <span className="text-body font-medium">用量数据核对</span>
            <StatusTag status={consistency.status} />
            <span className="text-caption text-muted-foreground">
              近 {consistency.hours >= 24 ? `${Math.round(consistency.hours / 24)} 天` : `${consistency.hours} 小时`}，汇总值与明细值比对
            </span>
          </div>
          <div className="mt-1 flex flex-wrap gap-x-5 gap-y-0.5 text-caption text-muted-foreground">
            <span>汇总值 {fmtNum(consistency.hourly_tokens)}</span>
            <span>明细值 {fmtNum(consistency.raw_tokens)}</span>
            <span>差异 {consistency.deviation}%</span>
          </div>
          {consistency.status !== "ok" ? <p className="mt-1 text-caption">{consistency.detail}</p> : null}
        </div>
      ) : null}
      {crossDimension ? (
        <div className="mt-3 border-t border-border pt-3">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-body font-medium">跨维度合计核对</span>
            <StatusTag status={crossDimension.status} />
            <span className="text-caption text-muted-foreground">
              近 {crossDimension.hours >= 24 ? Math.round(crossDimension.hours / 24) + " 天" : crossDimension.hours + " 小时"}，五个维度分组后与明细总量比对
            </span>
          </div>
          <div className="mt-1 flex flex-wrap gap-x-5 gap-y-0.5 text-caption text-muted-foreground">
            <span>明细合计 {fmtNum(crossDimension.total_tokens)}</span>
            {(crossDimension.dimensions || []).map((d) => (
              <span key={d.key} className={d.diff !== 0 ? "text-destructive" : undefined}>
                {d.label} {fmtNum(d.tokens)}
                {d.diff !== 0 ? "（" + (d.diff > 0 ? "多计" : "少计") + " " + fmtNum(Math.abs(d.diff)) + "）" : ""}
              </span>
            ))}
          </div>
          {crossDimension.status !== "ok" && crossDimension.detail ? <p className="mt-1 text-caption">{crossDimension.detail}</p> : null}
        </div>
      ) : null}
    </Card>
  );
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

// versionRows 把运行时按上报版本归并：空版本统一记「未上报」，
// 按台数从多到少排；界面只用它画分布，不对版本新旧做判断。
export function versionRows(items: RuntimeRow[]) {
  const byVersion = new Map<string, { version: string; count: number; online: number }>();
  for (const r of items) {
    const version = (r.version || "").trim() || "未上报";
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

/**
 * normalizeVersion 把版本号归一成同一个写法，用于归并同一版本的多种上报形式。
 *
 * 真实数据里同一个版本有两种上报：`0.9.1-custom.0.1.0-Beta-V2` 与
 * `v0.9.1-custom.0.1.0-Beta-V2`（带不带 v 前缀）。不归一会被当成两个版本各占一行，
 * 台数被拆开，升级进度也就读不准。
 *
 * 只去掉前导 v，不改其他内容：显示仍用原始写法，排序与归并用归一后的。
 */
function normalizeVersion(v: string) {
  return v.trim().replace(/^v(?=\d)/i, "");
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
    const key = reported ? normalizeVersion(reported) : "未上报";
    const seen = r.last_seen_at ? new Date(r.last_seen_at).getTime() : 0;
    const cur = byVersion.get(key) || { version: reported || "未上报", count: 0, active: 0, lastSeen: "", last: 0 };
    cur.count += 1;
    if (seen >= cutoff) cur.active += 1;
    if (seen > cur.last) cur.last = seen;
    byVersion.set(key, cur);
  }
  return [...byVersion.values()]
    .map(({ last, ...rest }) => ({ ...rest, lastSeen: dayOf(new Date(last).toISOString()) }))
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
        .map(({ first, last, ...rest }) => ({ ...rest, firstSeen: dayOf(new Date(first).toISOString()), lastSeen: dayOf(new Date(last).toISOString()) }))
        // 在用的排前面，再按台数；同样台数时按最后活跃时间新的在前。
        .sort((a, b) => b.active - a.active || b.count - a.count || (a.version < b.version ? 1 : -1));
      return { provider, total: rows.reduce((n, v) => n + v.count, 0), active: rows.reduce((n, v) => n + v.active, 0), versions: rows };
    })
    .sort((a, b) => b.active - a.active || b.total - a.total || (a.provider < b.provider ? -1 : 1));
}

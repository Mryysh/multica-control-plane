// 模块进度详情，视觉与口径对齐 multica 官方 project-progress-section：
// 大号百分比 + 两段堆叠条 + 图例，SVG 面积带趋势图（已完成 / 进行中 / 总量三层），
// 预测虚线、今天与截止日的分界线，分布按负责人在成员 / 智能体 / 小队之间区分。
// 看板只读：不提供新建、指派等操作，行也不跳转到事项列表。
import { useEffect, useState } from "react";
import { User } from "lucide-react";
import { t } from "../i18n";
import { getJSON } from "../lib/api";
import { fmtNum } from "../lib/format";
import type {
  IssueProgress,
  Page,
  ProjectProgressAssignee,
  ProjectProgressForecast,
  ProjectProgressLabel,
  ProjectProgressPoint,
  ProjectProgressReport,
  StatsTab,
} from "../lib/types";
import { Note } from "./note";
import { Button } from "./button";
import { ErrorState, Seg } from "./ui";

const DAY_MS = 24 * 60 * 60 * 1000;

// 历史采样按 UTC 自然日，和接口口径一致；只用于解析与比较，不参与本地时区换算。
function dayValue(date: string) {
  return Date.parse(`${date}T00:00:00Z`);
}

function daysBetween(from: string, to: string) {
  return Math.round((dayValue(to) - dayValue(from)) / DAY_MS);
}

function formatDay(date: string) {
  const d = new Date(dayValue(date));
  return t("{m}月{d}日", { m: d.getUTCMonth() + 1, d: d.getUTCDate() });
}

/** 进度摘要：百分比、两段条与图例。总览与模块页共用。 */
export function ProgressSummary({ progress }: { progress: IssueProgress }) {
  const share = (n: number) => (progress.scope > 0 ? `${(n / progress.scope) * 100}%` : "0%");
  const legend = [
    { key: "completed", label: t("已完成"), count: progress.completed, swatch: "bg-info" },
    { key: "started", label: t("进行中"), count: progress.started, swatch: "bg-warning" },
    { key: "unstarted", label: t("未开始"), count: progress.unstarted, swatch: "bg-muted-foreground/40" },
  ];
  return (
    <div className="space-y-2">
      <div className="flex items-baseline gap-2">
        <span className="text-kpi font-semibold tracking-tight tabular-nums">{progress.percent}%</span>
        <span className="text-caption text-muted-foreground">
          {t("{scope} 个任务中已完成 {completed} 个", { scope: fmtNum(progress.scope), completed: fmtNum(progress.completed) })}
        </span>
      </div>
      <div className="flex h-2 overflow-hidden rounded-full bg-muted">
        <div className="h-full bg-info transition-[width] duration-200" style={{ width: share(progress.completed) }} />
        <div className="h-full bg-warning transition-[width] duration-200" style={{ width: share(progress.started) }} />
      </div>
      <div className="flex flex-wrap gap-x-3 gap-y-1 text-caption text-muted-foreground">
        {legend.map((item) => (
          <span key={item.key} className="inline-flex items-center gap-1.5">
            <span className={`size-2 shrink-0 rounded-sm ${item.swatch}`} aria-hidden="true" />
            {item.label}
            <span className="tabular-nums text-foreground">{fmtNum(item.count)}</span>
          </span>
        ))}
        {/* 已取消进图例而不是单独一行说明：图例已经有三段，第四段同排更省地方，
            也免得再写一句「不计入进度」——条本身不含它已经表达了。 */}
        {progress.cancelled > 0 ? (
          <span className="inline-flex items-center gap-1.5">
            <span className="size-2 shrink-0 rounded-sm bg-muted-foreground/20" aria-hidden="true" />
            {t("已取消")}
            <span className="tabular-nums text-foreground">{fmtNum(progress.cancelled)}</span>
          </span>
        ) : null}
      </div>
    </div>
  );
}

const CHART_W = 280;
const CHART_H = 96;
const CHART_TOP = 6;

/** 趋势图：按要求与官方一致用 SVG 手绘，保证面积带、预测虚线与分界线能精确叠加。 */
export function ProgressTrend({
  history,
  forecast,
  dueDate,
}: {
  history: ProjectProgressPoint[];
  forecast: ProjectProgressForecast | null;
  dueDate?: string | null;
}) {
  const first = history[0];
  const today = history[history.length - 1];
  if (!first || !today) return null;

  const due = dueDate && dayValue(dueDate) >= dayValue(first.date) ? dueDate : null;
  const end = [today.date, due, forecast?.completion_date]
    .filter((d): d is string => !!d)
    .reduce((a, b) => (dayValue(b) > dayValue(a) ? b : a));
  const span = Math.max(daysBetween(first.date, end), 1);
  const max = Math.max(...history.map((p) => p.scope), 1);

  const x = (date: string) => (daysBetween(first.date, date) / span) * CHART_W;
  const y = (n: number) => CHART_H - (n / max) * (CHART_H - CHART_TOP);
  const line = (value: (p: ProjectProgressPoint) => number) =>
    history.map((p) => `${x(p.date).toFixed(1)},${y(value(p)).toFixed(1)}`).join(" ");
  const band = (upper: (p: ProjectProgressPoint) => number, lower: (p: ProjectProgressPoint) => number) =>
    `${line(upper)} ${[...history]
      .reverse()
      .map((p) => `${x(p.date).toFixed(1)},${y(lower(p)).toFixed(1)}`)
      .join(" ")}`;

  return (
    <figure className="space-y-1">
      <svg viewBox={`0 0 ${CHART_W} ${CHART_H}`} preserveAspectRatio="none" className="h-24 w-full overflow-visible" aria-hidden="true">
        <line x1={0} y1={CHART_H} x2={CHART_W} y2={CHART_H} stroke="var(--border)" vectorEffect="non-scaling-stroke" />
        <polygon points={band((p) => p.completed + p.started, (p) => p.completed)} fill="var(--warning)" fillOpacity={0.22} />
        <polygon points={band((p) => p.completed, () => 0)} fill="var(--info)" fillOpacity={0.22} />
        <polyline points={line((p) => p.scope)} fill="none" stroke="var(--muted-foreground)" strokeWidth={1.5} vectorEffect="non-scaling-stroke" />
        <polyline points={line((p) => p.completed + p.started)} fill="none" stroke="var(--warning)" strokeWidth={1.5} vectorEffect="non-scaling-stroke" />
        <polyline points={line((p) => p.completed)} fill="none" stroke="var(--info)" strokeWidth={2} vectorEffect="non-scaling-stroke" />
        {forecast ? (
          <>
            <line
              x1={x(today.date)}
              y1={y(today.completed)}
              x2={x(forecast.completion_date)}
              y2={y(today.scope)}
              stroke="var(--info)"
              strokeWidth={1.5}
              strokeDasharray="3 3"
              vectorEffect="non-scaling-stroke"
            />
            <line
              x1={x(forecast.completion_date)}
              y1={CHART_TOP}
              x2={x(forecast.completion_date)}
              y2={CHART_H}
              stroke="var(--info)"
              strokeOpacity={0.5}
              strokeDasharray="2 2"
              vectorEffect="non-scaling-stroke"
            />
          </>
        ) : null}
        {due ? (
          <line
            x1={x(due)}
            y1={CHART_TOP}
            x2={x(due)}
            y2={CHART_H}
            stroke="var(--destructive)"
            strokeOpacity={0.7}
            strokeDasharray="2 2"
            vectorEffect="non-scaling-stroke"
          />
        ) : null}
      </svg>
      <div className="relative h-4 whitespace-nowrap text-micro text-muted-foreground">
        <span className="absolute left-0">{formatDay(first.date)}</span>
        {x(today.date) > CHART_W * 0.2 && (!due || Math.abs(x(due) - x(today.date)) > CHART_W * 0.2) ? (
          <AxisLabel at={x(today.date)}>{t("今天")}</AxisLabel>
        ) : null}
        {due ? (
          <AxisLabel at={x(due)} className="text-destructive">
            {formatDay(due)}
          </AxisLabel>
        ) : null}
      </div>
    </figure>
  );
}

function AxisLabel({ at, className, children }: { at: number; className?: string; children: React.ReactNode }) {
  if (at >= CHART_W * 0.85) {
    return <span className={`absolute right-0 ${className || ""}`}>{children}</span>;
  }
  return (
    <span className={`absolute -translate-x-1/2 ${className || ""}`} style={{ left: `${(at / CHART_W) * 100}%` }}>
      {children}
    </span>
  );
}

/** 预测说明：有截止日时给出提前 / 落后天数，逾期的加红点。 */
function ForecastNote({
  progress,
  history,
  forecast,
  dueDate,
}: {
  progress: IssueProgress;
  history: ProjectProgressPoint[];
  forecast: ProjectProgressForecast | null;
  dueDate?: string | null;
}) {
  if (progress.completed >= progress.scope) return null;
  if (!forecast) {
    if (history.length < 2) return null;
    return <p className="text-caption text-muted-foreground">{t("近 4 周没有完成增量，暂无法预测完成日期。")}</p>;
  }
  const date = formatDay(forecast.completion_date);
  let text = t("按近期的完成速度，预计 {date} 完成", { date });
  if (dueDate) {
    const slack = daysBetween(forecast.completion_date, dueDate);
    if (slack > 0) text = t("按近期的完成速度，预计 {date} 完成，比截止日早 {days} 天", { date, days: slack });
    else if (slack < 0) text = t("按近期的完成速度，预计 {date} 完成，比截止日晚 {days} 天", { date, days: -slack });
    else text = t("按近期的完成速度，预计 {date} 完成，正好赶上截止日", { date });
  }
  const slips = !!dueDate && daysBetween(forecast.completion_date, dueDate) < 0;
  return (
    <p className="flex gap-1.5 text-caption text-muted-foreground">
      {slips ? <span className="mt-1.5 size-1.5 shrink-0 rounded-full bg-destructive" aria-hidden="true" /> : null}
      <span>{text}</span>
    </p>
  );
}

/** 负责人圆标：用名字首字代替头像，避免为读取头像再拉一轮资源。 */
function ActorDot({ type, name }: { type: string; name: string }) {
  if (!type) {
    return (
      <span className="flex size-5 shrink-0 items-center justify-center rounded-full bg-muted text-muted-foreground">
        <User className="size-3" aria-hidden="true" />
      </span>
    );
  }
  const ch = (name || "?").trim().charAt(0).toUpperCase();
  const cls = type === "agent" ? "bg-chart-2" : type === "squad" ? "bg-chart-3" : "bg-muted-foreground";
  return (
    <span className={`flex size-5 shrink-0 items-center justify-center rounded-full text-micro font-medium text-white ${cls}`}>
      {ch}
    </span>
  );
}

function BreakdownRow({
  icon,
  name,
  tag,
  completed,
  scope,
}: {
  icon: React.ReactNode;
  name: string;
  tag?: React.ReactNode;
  completed: number;
  scope: number;
}) {
  return (
    <li className="flex items-center gap-2 py-0.5 text-caption">
      {icon}
      <span className="min-w-0 flex-1 truncate text-left" title={name}>
        {name}
        {tag}
      </span>
      <span className="h-1.5 w-16 shrink-0 overflow-hidden rounded-full bg-muted">
        <span
          className="block h-full rounded-full bg-info"
          style={{ width: `${scope > 0 ? (completed / scope) * 100 : 0}%` }}
        />
      </span>
      <span className="w-10 shrink-0 text-right tabular-nums text-muted-foreground">
        {completed}/{scope}
      </span>
    </li>
  );
}

const TYPE_TAG: Record<string, string> = { member: t("成员"), agent: t("智能体"), squad: t("小队") };

function AssigneeList({ rows }: { rows: ProjectProgressAssignee[] }) {
  return (
    <ul className="space-y-1">
      {rows.map((row) => (
        <BreakdownRow
          key={`${row.assignee_type}:${row.assignee_id}`}
          icon={<ActorDot type={row.assignee_type} name={row.name} />}
          name={row.name || t("未指派")}
          tag={
            row.assignee_type ? (
              <span className="ml-1.5 rounded-sm border px-1 text-micro text-muted-foreground">
                {TYPE_TAG[row.assignee_type] || row.assignee_type}
              </span>
            ) : undefined
          }
          completed={row.completed}
          scope={row.scope}
        />
      ))}
    </ul>
  );
}

function LabelList({ rows }: { rows: ProjectProgressLabel[] }) {
  return (
    <ul className="space-y-1">
      {rows.map((row) => (
        <BreakdownRow
          key={row.label_id || "none"}
          icon={
            <span
              className="size-3 shrink-0 rounded-sm"
              style={{ background: row.color || "var(--muted-foreground)" }}
              aria-hidden="true"
            />
          }
          name={row.name || t("未打标签")}
          completed={row.completed}
          scope={row.scope}
        />
      ))}
    </ul>
  );
}

/** 模块页展开的完整进度面板。 */
export function ProjectProgressPanel({
  id,
  title,
  dueDate,
  onNavigate,
}: {
  id: string;
  title: string;
  dueDate?: string;
  onNavigate?: (page: Page, q?: string, tab?: StatsTab, extra?: Record<string, string>) => void;
}) {
  const [data, setData] = useState<ProjectProgressReport | null>(null);
  const [error, setError] = useState("");
  const [axis, setAxis] = useState<"assignee" | "label">("assignee");

  useEffect(() => {
    let live = true;
    getJSON<ProjectProgressReport>(`/api/projects/${encodeURIComponent(id)}/progress`)
      .then((d) => {
        if (live) {
          setData(d);
          setError("");
        }
      })
      .catch((err: Error) => {
        if (live) setError(err.message || t("加载失败"));
      });
    return () => {
      live = false;
    };
  }, [id]);

  if (error) return <ErrorState message={error} />;
  if (!data) return <p className="text-caption text-muted-foreground">{t("加载这个模块的进度…")}</p>;

  const p = data.progress;
  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <div className="space-y-3">
        <div className="text-label font-medium text-foreground">{t("进度")}</div>
        <ProgressSummary progress={p} />
        {data.history.length >= 2 ? <ProgressTrend history={data.history} forecast={data.forecast} dueDate={dueDate} /> : null}
        <ForecastNote progress={p} history={data.history} forecast={data.forecast} dueDate={dueDate} />
      </div>
      <div className="space-y-2">
        <div className="flex items-center justify-between">
          <span className="text-label font-medium text-foreground">{t("分布")}</span>
          <Seg
            value={axis}
            onChange={setAxis}
            options={[
              ["assignee", t("负责人")],
              ["label", t("标签")],
            ]}
          />
        </div>
        {axis === "assignee" ? <AssigneeList rows={data.by_assignee} /> : <LabelList rows={data.by_label} />}
        {axis === "label" ? <Note>{t("任务可同时属于多个标签，标签合计可能大于任务总数。")}</Note> : null}
        {onNavigate ? (
          // 统计页默认按成员分类；切到「按模块」并按名称搜索，同时带 project_id 让 KPI / 趋势也按该模块过滤。
          <Button
            variant="primary"
            size="md"
            onClick={() => onNavigate("stats", title, "usage", { dim: "project", project_id: id })}
          >
            {t("查看这个模块的用量")}
          </Button>
        ) : null}
      </div>
    </div>
  );
}

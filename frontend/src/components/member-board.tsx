import { axisTicks } from "./chart-style";
import { useEffect, useState } from "react";
import { Bar, CartesianGrid, ComposedChart, Line, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { getJSON } from "../lib/api";
import { t } from "../i18n";
import { fmtAxisDate, fmtNum, fmtPct, isoWeekStart } from "../lib/format";
import type { MemberAgent, MemberBoard, MemberDay, MemberDoneBy } from "../lib/types";
import { Heading } from "./field";
import { SummaryTile } from "./summary";
import { Card, ErrorState, Kpi, KpiStrip } from "./ui";

const STATUS_LABEL: Record<string, string> = {
  todo: t("待处理"),
  in_progress: t("进行中"),
  in_review: t("评审中"),
  blocked: t("阻塞"),
  done: t("已完成"),
  cancelled: t("已取消"),
  backlog: t("待办"),
};

const PRIORITY_LABEL: Record<string, string> = {
  urgent: t("紧急"),
  high: t("高"),
  medium: t("中"),
  low: t("低"),
  none: t("未设优先级"),
};

const STATUS_COLOR: Record<string, string> = {
  todo: "var(--chart-3)",
  backlog: "var(--chart-4)",
  in_progress: "var(--chart-1)",
  in_review: "var(--chart-4)",
  blocked: "var(--chart-fail)",
  done: "var(--chart-2)",
  cancelled: "var(--chart-4)",
};

const PRIORITY_COLOR: Record<string, string> = {
  urgent: "var(--chart-fail)",
  high: "var(--chart-2)",
  medium: "var(--chart-1)",
  low: "var(--chart-4)",
  none: "var(--chart-3)",
};

const AGENT_COLORS = ["var(--chart-1)", "var(--chart-2)", "var(--chart-3)", "var(--chart-4)", "var(--chart-fail)"];

function labelOf(map: Record<string, string>, name: string) {
  return map[name] || name || "—";
}

export function MemberDash({ id, days }: { id: string; days: number }) {
  const [data, setData] = useState<MemberBoard | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    let live = true;
    getJSON<MemberBoard>(`/api/members/${encodeURIComponent(id)}`, { days })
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
  }, [id, days]);
  if (error) return <ErrorState message={error} />;
  if (!data) return <p className="text-caption text-muted-foreground">{t("加载这个成员的任务…")}</p>;
  const rate = data.total > 0 ? data.done / data.total : null;
  const daily = data.daily || [];
  const weekly = daily.length > 16;
  const trend = (weekly ? foldWeeks(daily) : daily).map((d) => ({ ...d, label: fmtAxisDate(d.date) }));
  const createdSum = daily.reduce((s, d) => s + (d.created || 0), 0);
  const doneSum = daily.reduce((s, d) => s + (d.done || 0), 0);
  return (
    <div className="space-y-4">
      <KpiStrip cols={5}>
        <Kpi label={t("范围内创建")} value={fmtNum(data.total)} />
        <Kpi label={t("范围内完成")} value={fmtNum(data.done)} />
        <Kpi label={t("当前未完成")} value={fmtNum(data.open)} />
        <Kpi label={t("当前逾期")} value={fmtNum(data.overdue)} />
        <Kpi label={t("完成率")} value={rate == null ? "—" : fmtPct(rate)} />
      </KpiStrip>
      <div className="grid gap-4 lg:grid-cols-2">
        <Card
          title={<Heading>{weekly ? t("完成趋势（按周）") : t("完成趋势")}</Heading>}
          extra={<span className="text-caption text-muted-foreground">{t("新建 {created} · 完成 {done}", { created: fmtNum(createdSum), done: fmtNum(doneSum) })}</span>}
        >
          <Trend rows={trend} empty={createdSum + doneSum === 0} />
        </Card>
        <Card title={<Heading>{t("范围内完成")}</Heading>} extra={<span className="text-caption text-muted-foreground">{t("共 {n} 个 · 按执行者拆分", { n: fmtNum(data.done) })}</span>}>
          <Split done={data.done} doneBy={data.done_by} />
        </Card>
        <Card title={<Heading>{t("状态分布")}</Heading>}>
          <Mix
            rows={(data.by_status || []).map((x) => ({
              key: x.name,
              label: labelOf(STATUS_LABEL, x.name),
              count: x.count,
              color: STATUS_COLOR[x.name] || "var(--chart-2)",
            }))}
          />
        </Card>
        <Card title={<Heading>{t("优先级")}</Heading>} extra={<span className="text-caption text-muted-foreground">{t("范围内创建")}</span>}>
          <Mix
            rows={(data.by_priority || []).map((x) => ({
              key: x.name,
              label: labelOf(PRIORITY_LABEL, x.name),
              count: x.count,
              color: PRIORITY_COLOR[x.name] || "var(--chart-3)",
            }))}
          />
        </Card>
        <Card
          title={<Heading>{t("智能体")}</Heading>}
          extra={
            <span className="text-caption text-muted-foreground">
              {t("名下 {n} 个 · 公共 {m} 个", {
                n: fmtNum((data.by_agent || []).filter((a) => a.scope !== "public").length),
                m: fmtNum((data.by_agent || []).filter((a) => a.scope === "public").length),
              })}
            </span>
          }
        >
          <AgentRuns rows={data.by_agent || []} />
        </Card>
        <Card title={<Heading>{t("逾期与 7 天内到期")}</Heading>}>
          <div className="grid grid-cols-2 gap-2">
            <SummaryTile label={t("逾期")} value={fmtNum(data.overdue)} />
            <SummaryTile label={t("7 天内到期")} value={fmtNum((data.due_soon || []).length)} />
          </div>
          {(data.due_soon || []).length ? (
            <ul className="mt-3 divide-y divide-border/70 text-caption">
              {data.due_soon.map((item) => (
                <li key={item.title + item.due_date} className="flex items-center justify-between gap-3 py-2">
                  <span className="truncate">{item.title}</span>
                  <span className="shrink-0 text-muted-foreground">
                    {item.due_date} · {labelOf(STATUS_LABEL, item.status)}
                  </span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="mt-3 text-caption text-muted-foreground">{t("没有 7 天内到期的任务")}</p>
          )}
        </Card>
      </div>
    </div>
  );
}

function foldWeeks(days: MemberDay[]) {
  const order: string[] = [];
  const map = new Map<string, MemberDay>();
  for (const d of days) {
    const key = isoWeekStart(d.date);
    let row = map.get(key);
    if (!row) {
      row = { date: key, created: 0, done: 0 };
      map.set(key, row);
      order.push(key);
    }
    row.created += d.created || 0;
    row.done += d.done || 0;
  }
  return order.map((key) => map.get(key)!);
}

function Trend({ rows, empty }: { rows: { label: string; created: number; done: number }[]; empty: boolean }) {
  if (empty || !rows.length) return <div className="py-6 text-caption text-muted-foreground">{t("所选时间范围内没有新建或完成")}</div>;
  const points = rows.map((r) => ({ ...r, total: (r.created || 0) + (r.done || 0) }));
  return (
    <div>
      <div className="mb-2 flex flex-wrap gap-x-4 gap-y-1.5 text-caption text-muted-foreground">
        <span className="inline-flex items-center gap-1.5">
          <span className="size-2 shrink-0 rounded-sm bg-chart-4" aria-hidden="true" />
          {t("新建")}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="size-2 shrink-0 rounded-sm bg-chart-1" aria-hidden="true" />
          {t("已完成")}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="h-0.5 w-3 shrink-0 bg-chart-2" aria-hidden="true" />
          {t("合计")}
        </span>
      </div>
      <div className="h-44">
        <ResponsiveContainer width="100%" height="100%">
          <ComposedChart data={points} barCategoryGap="28%" margin={{ left: 0, right: 8, top: 8, bottom: 0 }}>
            <CartesianGrid vertical={false} stroke="var(--border)" />
            <XAxis dataKey="label" tickLine={false} axisLine={false} tickMargin={8} ticks={axisTicks(points.map((p) => p.label))} interval={0} />
            <YAxis allowDecimals={false} width={28} tickLine={false} axisLine={false} />
            <Tooltip
              cursor={{ fill: "var(--muted)" }}
              content={({ payload, label }) => {
                const row = payload?.[0]?.payload as { created?: number; done?: number; total?: number } | undefined;
                if (!row) return null;
                return (
                  <div className="rounded-lg border border-surface-border bg-popover px-3 py-2 text-caption shadow-[var(--floating-shadow)]">
                    <div className="mb-1 font-medium">{label}</div>
                    <div>{t("新建 {n}", { n: fmtNum(row.created) })}</div>
                    <div>{t("已完成 {n}", { n: fmtNum(row.done) })}</div>
                    <div>{t("合计 {n}", { n: fmtNum(row.total) })}</div>
                  </div>
                );
              }}
            />
            <Bar dataKey="created" name={t("新建")} fill="var(--chart-4)" maxBarSize={22} radius={[3, 3, 0, 0]} isAnimationActive={false} />
            <Bar dataKey="done" name={t("已完成")} fill="var(--chart-1)" maxBarSize={22} radius={[3, 3, 0, 0]} isAnimationActive={false} />
            <Line type="monotone" dataKey="total" name={t("合计")} stroke="var(--chart-2)" strokeWidth={2} dot={{ r: 3 }} activeDot={{ r: 4 }} isAnimationActive={false} />
          </ComposedChart>
        </ResponsiveContainer>
      </div>
    </div>
  );
}

function Split({ done, doneBy }: { done: number; doneBy?: MemberDoneBy }) {
  if (!done) return <div className="py-6 text-caption text-muted-foreground">{t("所选时间范围内没有完成的任务")}</div>;
  const by = doneBy || { self: 0, other: 0, unassigned: 0 };
  // 与「状态分布 / 优先级 / 智能体」同一套占比条 + 图例行；拆不出来时只给一行说明，不画全 0 假条形。
  return (
    <Mix
      rows={[
        { key: "self", label: t("本人或名下智能体"), count: by.self, color: "var(--chart-1)" },
        { key: "other", label: t("他人"), count: by.other, color: "var(--chart-2)" },
        { key: "unassigned", label: t("未指派"), count: by.unassigned, color: "var(--chart-3)" },
      ]}
      emptyText={t("暂无可按执行者统计的任务。")}
    />
  );
}

function AgentRuns({ rows }: { rows: MemberAgent[] }) {
  const [expanded, setExpanded] = useState(false);
  const items = rows.filter((r) => r.count > 0);
  if (!items.length) return <div className="py-4 text-caption text-muted-foreground">{t("所选时间范围内没有智能体运行")}</div>;
  const LIMIT = 6;
  const shown = expanded ? items : items.slice(0, LIMIT);
  const total = items.reduce((s, r) => s + r.count, 0) || 1;
  return (
    <div>
      <div className="flex h-2 overflow-hidden rounded-full bg-muted">
        {items.map((r, i) => (
          <div
            key={r.id || r.name}
            title={`${r.name} ${r.count}`}
            style={{ width: `${(r.count / total) * 100}%`, background: AGENT_COLORS[i % AGENT_COLORS.length] }}
          />
        ))}
      </div>
      <div className="mt-3 space-y-1.5">
        {shown.map((r) => (
          <div key={r.id || r.name} className="flex items-center justify-between gap-3 text-caption">
            <span className="inline-flex min-w-0 items-center gap-1.5">
              <span
                className="size-2 shrink-0 rounded-sm"
                style={{ background: AGENT_COLORS[items.indexOf(r) % AGENT_COLORS.length] }}
              />
              <span className="truncate" title={r.name}>
                {r.name}
              </span>
              {r.scope === "public" ? <span className="shrink-0 rounded-md bg-muted px-1 text-micro">{t("公共")}</span> : null}
            </span>
            <span className="shrink-0 tabular-nums">
              <span className="text-foreground">{fmtNum(r.count)}</span>
              <span className="text-muted-foreground"> · {fmtPct(r.count / total)}</span>
            </span>
          </div>
        ))}
      </div>
      {items.length > LIMIT ? (
        <button
          type="button"
          aria-expanded={expanded}
          className="mt-2 inline-flex items-center gap-1 text-caption text-muted-foreground hover:text-foreground"
          onClick={() => setExpanded((v) => !v)}
        >
          {expanded ? t("只看前 {n} 个", { n: LIMIT }) : t("展开全部 {n} 个", { n: items.length })}
        </button>
      ) : null}
    </div>
  );
}

function Mix({
  rows,
  emptyText = t("暂无数据"),
}: {
  rows: { key: string; label: string; count: number; color: string }[];
  emptyText?: string;
}) {
  const shown = rows.filter((r) => r.count > 0);
  if (!shown.length) return <div className="py-3 text-caption text-muted-foreground">{emptyText}</div>;
  const total = shown.reduce((s, r) => s + r.count, 0) || 1;
  return (
    <div>
      <div className="flex h-2 overflow-hidden rounded-full bg-muted">
        {shown.map((r) => (
          <div key={r.key} title={`${r.label} ${r.count}`} style={{ width: `${(r.count / total) * 100}%`, background: r.color }} />
        ))}
      </div>
      <div className="mt-3 space-y-1.5">
        {shown.map((r) => (
          <div key={r.key} className="flex items-center justify-between gap-3 text-caption">
            <span className="inline-flex min-w-0 items-center gap-1.5">
              <span className="size-2 shrink-0 rounded-sm" style={{ background: r.color }} />
              <span className="truncate" title={r.label}>
                {r.label}
              </span>
            </span>
            <span className="shrink-0 tabular-nums">
              <span className="text-foreground">{fmtNum(r.count)}</span>
              <span className="text-muted-foreground"> · {fmtPct(r.count / total)}</span>
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}

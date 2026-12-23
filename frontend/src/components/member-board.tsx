import { axisTicks } from "./chart-style";
import { useEffect, useState, type ReactNode } from "react";
import { AlertTriangle, BarChart3, Bot, CircleCheck, CircleDashed, Flag, ListTodo, Percent } from "lucide-react";
import { Bar, CartesianGrid, ComposedChart, Line, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { getJSON } from "../lib/api";
import { fmtAxisDate, fmtNum, fmtPct, isoWeekStart } from "../lib/format";
import type { MemberAgent, MemberBoard, MemberDay, MemberDoneBy } from "../lib/types";
import { Heading } from "./field";
import { DEFAULT_PAGE_SIZE, Pager } from "./pager";
import { Card, ErrorState } from "./ui";

const STATUS_LABEL: Record<string, string> = {
  todo: "待处理",
  in_progress: "进行中",
  in_review: "评审中",
  blocked: "阻塞",
  done: "已完成",
  cancelled: "已取消",
  backlog: "待办",
};

const PRIORITY_LABEL: Record<string, string> = {
  urgent: "紧急",
  high: "高",
  medium: "中",
  low: "低",
  none: "未设优先级",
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
        if (live) setError(err.message || "加载失败");
      });
    return () => {
      live = false;
    };
  }, [id, days]);
  if (error) return <ErrorState message={error} />;
  if (!data) return <p className="text-caption text-muted-foreground">加载这个成员的任务…</p>;
  const rate = data.total > 0 ? data.done / data.total : null;
  const daily = data.daily || [];
  const weekly = daily.length > 16;
  const trend = (weekly ? foldWeeks(daily) : daily).map((d) => ({ ...d, label: fmtAxisDate(d.date) }));
  const createdSum = daily.reduce((s, d) => s + (d.created || 0), 0);
  const doneSum = daily.reduce((s, d) => s + (d.done || 0), 0);
  return (
    <div className="space-y-3">
      <div className="grid grid-cols-2 gap-2 lg:grid-cols-5">
        <Mini icon={<ListTodo size={16} />} label="本期创建" value={fmtNum(data.total)} />
        <Mini icon={<CircleCheck size={16} />} label="本期完成" value={fmtNum(data.done)} />
        <Mini icon={<CircleDashed size={16} />} label="当前未完成" value={fmtNum(data.open)} />
        <Mini icon={<AlertTriangle size={16} />} label="当前逾期" value={fmtNum(data.overdue)} />
        <Mini icon={<Percent size={16} />} label="完成 / 新建" value={rate == null ? "—" : fmtPct(rate)} />
      </div>
      <div className="grid items-start gap-3 lg:grid-cols-2">
        <Card
          title={<Heading icon={BarChart3}>{weekly ? "完成趋势（按周）" : "完成趋势"}</Heading>}
          extra={<span className="text-caption text-muted-foreground">新建 {fmtNum(createdSum)} · 完成 {fmtNum(doneSum)}</span>}
        >
          <Trend rows={trend} empty={createdSum + doneSum === 0} />
        </Card>
        <Card title={<Heading icon={CircleCheck}>本期完成</Heading>} extra={<span className="text-caption text-muted-foreground">按执行者拆分</span>}>
          <Split done={data.done} doneBy={data.done_by} />
        </Card>
        <Card title={<Heading icon={ListTodo}>状态分布</Heading>}>
          <Mix
            rows={(data.by_status || []).map((x) => ({
              key: x.name,
              label: labelOf(STATUS_LABEL, x.name),
              count: x.count,
              color: STATUS_COLOR[x.name] || "var(--chart-2)",
            }))}
          />
        </Card>
        <Card title={<Heading icon={Flag}>优先级</Heading>} extra={<span className="text-caption text-muted-foreground">本期创建</span>}>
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
          title={<Heading icon={Bot}>智能体</Heading>}
          extra={
            <span className="text-caption text-muted-foreground">
              名下 {fmtNum((data.by_agent || []).filter((a) => a.scope !== "public").length)} 个 · 公共{" "}
              {fmtNum((data.by_agent || []).filter((a) => a.scope === "public").length)} 个
            </span>
          }
        >
          <AgentRuns rows={data.by_agent || []} />
        </Card>
        <Card title={<Heading icon={AlertTriangle}>逾期与 7 天内到期</Heading>}>
          <div className="mb-3 flex gap-6 text-label">
            <span>
              逾期 <span className="font-semibold tabular-nums">{fmtNum(data.overdue)}</span>
            </span>
            <span>
              7 天内到期 <span className="font-semibold tabular-nums">{fmtNum((data.due_soon || []).length)}</span>
            </span>
          </div>
          {(data.due_soon || []).length ? (
            <div className="space-y-2 text-label">
              {data.due_soon.map((item) => (
                <div key={item.title + item.due_date} className="flex items-center justify-between gap-3 border-b border-border/70 py-1">
                  <span className="truncate">{item.title}</span>
                  <span className="shrink-0 text-caption text-muted-foreground">
                    {item.due_date} · {labelOf(STATUS_LABEL, item.status)}
                  </span>
                </div>
              ))}
            </div>
          ) : (
            <div className="text-caption text-muted-foreground">没有 7 天内到期的任务</div>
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

function Mini({ icon, label, value }: { icon: ReactNode; label: string; value: string }) {
  return (
    <div className="flex items-center justify-between rounded-lg border border-surface-border bg-card px-3 py-2">
      <div>
        <div className="text-micro text-muted-foreground">{label}</div>
        <div className="text-title-sm font-semibold tabular-nums">{value}</div>
      </div>
      <div className="text-muted-foreground">{icon}</div>
    </div>
  );
}

function Trend({ rows, empty }: { rows: { label: string; created: number; done: number }[]; empty: boolean }) {
  if (empty || !rows.length) return <div className="py-6 text-caption text-muted-foreground">本期没有新建或完成</div>;
  const points = rows.map((r) => ({ ...r, total: (r.created || 0) + (r.done || 0) }));
  return (
    <div>
      <div className="mb-2 flex gap-3 text-caption text-muted-foreground">
        <span className="inline-flex items-center gap-1.5">
          <span className="size-2 rounded-sm bg-chart-4" />
          新建
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="size-2 rounded-sm bg-chart-1" />
          已完成
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="h-0.5 w-3 bg-chart-2" />
          合计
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
                    <div>新建 {fmtNum(row.created)}</div>
                    <div>已完成 {fmtNum(row.done)}</div>
                    <div>合计 {fmtNum(row.total)}</div>
                  </div>
                );
              }}
            />
            <Bar dataKey="created" name="新建" fill="var(--chart-4)" maxBarSize={22} radius={[3, 3, 0, 0]} />
            <Bar dataKey="done" name="已完成" fill="var(--chart-1)" maxBarSize={22} radius={[3, 3, 0, 0]} />
            <Line type="monotone" dataKey="total" name="合计" stroke="var(--chart-2)" strokeWidth={2} dot={{ r: 3 }} activeDot={{ r: 4 }} />
          </ComposedChart>
        </ResponsiveContainer>
      </div>
    </div>
  );
}

function Split({ done, doneBy }: { done: number; doneBy?: MemberDoneBy }) {
  if (!done) return <div className="py-6 text-caption text-muted-foreground">本期没有完成的任务</div>;
  const by = doneBy || { self: 0, other: 0, unassigned: 0 };
  // 算不出拆分（老库没有 assignee 列）时不给全 0 的假条形，只留总数。
  const segments = [
    { key: "self", label: "本人或名下智能体", count: by.self, color: "var(--chart-1)" },
    { key: "other", label: "他人", count: by.other, color: "var(--chart-2)" },
    { key: "unassigned", label: "未指派", count: by.unassigned, color: "var(--chart-3)" },
  ].filter((s) => s.count > 0);
  return (
    <div className="flex items-center gap-4">
      <div className="w-16 shrink-0 text-center">
        <div className="text-2xl font-semibold tabular-nums">{fmtNum(done)}</div>
        <div className="text-micro text-muted-foreground">已完成</div>
      </div>
      <div className="min-w-0 flex-1">
        {segments.length ? (
          <>
            <div className="flex h-3 overflow-hidden rounded-full bg-muted">
              {segments.map((seg) => (
                <div
                  key={seg.key}
                  className="h-full"
                  style={{ width: `${(seg.count / done) * 100}%`, background: seg.color }}
                />
              ))}
            </div>
            <div className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-caption text-muted-foreground">
              {segments.map((seg) => (
                <span key={seg.key} className="inline-flex items-center gap-1.5">
                  <span className="size-2 rounded-sm" style={{ background: seg.color }} />
                  {seg.label} <span className="tabular-nums text-foreground">{fmtNum(seg.count)}</span>
                </span>
              ))}
            </div>
          </>
        ) : (
          <p className="text-caption text-muted-foreground">暂无可按执行者统计的任务。</p>
        )}
      </div>
    </div>
  );
}

function AgentRuns({ rows }: { rows: MemberAgent[] }) {
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE);
  const items = rows.filter((r) => r.count > 0);
  if (!items.length) return <div className="py-4 text-caption text-muted-foreground">本期没有智能体运行</div>;
  const pages = Math.max(1, Math.ceil(items.length / pageSize));
  const cur = Math.min(page, pages);
  const shown = items.slice((cur - 1) * pageSize, cur * pageSize);
  const total = items.reduce((s, r) => s + r.count, 0) || 1;
  return (
    <div>
      <div className="flex h-3 overflow-hidden rounded-full bg-muted">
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
              <span className="size-2.5 shrink-0 rounded-sm" style={{ background: AGENT_COLORS[items.indexOf(r) % AGENT_COLORS.length] }} />
              <span className="truncate" title={r.name}>
                {r.name}
              </span>
              {r.scope === "public" ? <span className="shrink-0 rounded bg-muted px-1 text-micro">公共</span> : null}
            </span>
            <span className="shrink-0 tabular-nums text-muted-foreground">
              {fmtNum(r.count)} · {fmtPct(r.count / total)}
            </span>
          </div>
        ))}
      </div>
      <Pager
        total={items.length}
        page={cur}
        pageSize={pageSize}
        onPage={setPage}
        onPageSize={(n) => {
          setPageSize(n);
          setPage(1);
        }}
      />
    </div>
  );
}

function Mix({ rows }: { rows: { key: string; label: string; count: number; color: string }[] }) {
  const shown = rows.filter((r) => r.count > 0);
  if (!shown.length) return <div className="py-3 text-caption text-muted-foreground">暂无数据</div>;
  const total = shown.reduce((s, r) => s + r.count, 0) || 1;
  return (
    <div>
      <div className="flex h-3 overflow-hidden rounded-full bg-muted">
        {shown.map((r) => (
          <div key={r.key} title={`${r.label} ${r.count}`} style={{ width: `${(r.count / total) * 100}%`, background: r.color }} />
        ))}
      </div>
      <div className="mt-3 space-y-1.5">
        {shown.map((r) => (
          <div key={r.key} className="flex items-center justify-between gap-3 text-caption">
            <span className="inline-flex min-w-0 items-center gap-1.5">
              <span className="size-2.5 shrink-0 rounded-sm" style={{ background: r.color }} />
              <span className="truncate" title={r.label}>
                {r.label}
              </span>
            </span>
            <span className="shrink-0 tabular-nums text-muted-foreground">
              {fmtNum(r.count)} · {fmtPct(r.count / total)}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}

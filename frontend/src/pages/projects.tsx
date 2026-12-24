// 模块：全部模块与近期更新，按状态汇总一行药丸。
// Multica 把 project 叫「模块」，这里的标签跟它一致；接口字段仍是 project。
import { getJSON } from "../lib/api";
import { fmtNum, fmtTime } from "../lib/format";
import type { ProjectRow } from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { Pill, StatusPill, type StatusTone } from "../components/blocks";
import { Heading } from "../components/field";
import { ProjectProgressPanel } from "../components/project-progress";
import { TableCard } from "../components/section";
import { PagedTable, type Col } from "../components/table";
import { SearchBox, LoadingBar, Skeleton, ErrorState } from "../components/ui";
import type { PageProps, SearchProps } from "./page-props";

// 模块状态的中文名对齐 Multica projects.json。
const STATUS_LABEL: Record<string, string> = {
  planned: "计划中",
  in_progress: "进行中",
  paused: "已暂停",
  completed: "已完成",
  cancelled: "已取消",
};

// 任务状态到语义色的映射；展示统一交给 StatusPill。
const STATUS_TONE: Record<string, StatusTone> = {
  in_progress: "info",
  completed: "ok",
  paused: "warn",
  cancelled: "muted",
  planned: "muted",
};

function statusLabel(status: string) {
  return STATUS_LABEL[status] || status || "—";
}

// 后端窗口是 Asia/Shanghai 自然日，逾期判断也用同一时区，避免浏览器时区错开一天。
function todayShanghai() {
  return new Date(Date.now() + 8 * 3600 * 1000).toISOString().slice(0, 10);
}

// 计划列：起止日 + 逾期。已完成的模块不再标逾期。
function planOf(p: ProjectRow) {
  if (!p.start_date && !p.due_date) return { text: "—", overdue: false };
  const overdue =
    !!p.due_date &&
    p.percent < 100 &&
    p.status !== "completed" &&
    p.status !== "cancelled" &&
    p.due_date < todayShanghai();
  return { text: [p.start_date || "—", p.due_date || "—"].join(" ~ "), overdue };
}

export function ProjectsPage({ days, reload, noCache, onNavigate, query, onQuery }: PageProps & SearchProps) {
  const { data, error, loading, retry } = useLoad(`pj:${days}:${reload}:${noCache}`, (signal) => getJSON<{ items: ProjectRow[] }>("/api/projects", { days, signal }));
  // 搜索词受控：从全局搜索跳过来时，直接按名称过滤。
  const q = query;
  const items = data?.items || [];
  const filtered = items.filter((p) => {
    const s = q.trim().toLowerCase();
    return !s || [p.title, p.workspace, p.status, statusLabel(p.status)].join(" ").toLowerCase().includes(s);
  });
  const cols: Col<ProjectRow>[] = [
    { key: "title", label: "模块", width: "12.3%", cell: (p) => p.title },
    { key: "workspace", label: "工作区", width: "12.7%", cell: (p) => p.workspace },
    {
      key: "status",
      label: "状态",
      width: "10.1%",
      cell: (p) => <StatusPill tone={STATUS_TONE[p.status] || "muted"}>{statusLabel(p.status)}</StatusPill>,
    },
    {
      key: "percent",
      label: "完成度",
      width: "16.5%",
      sort: (p) => p.percent,
      // 口径与 multica 官方进度一致：已取消不进分母（scope），所以这里显示 completed/scope。
      cell: (p) => (
        <div className="flex items-center gap-2" title={`已完成 ${fmtNum(p.completed)} / 计入进度 ${fmtNum(p.scope)}（共 ${fmtNum(p.issue_count)} 个任务）`}>
          <div className="h-1.5 w-16 shrink-0 overflow-hidden rounded-full bg-muted">
            <div className="h-full rounded-full bg-chart-1" style={{ width: `${p.percent}%` }} />
          </div>
          <span className="tabular-nums text-caption text-muted-foreground">
            {fmtNum(p.completed)}/{fmtNum(p.scope)} · {p.percent}%
          </span>
        </div>
      ),
    },
    {
      key: "plan",
      label: "计划",
      width: "21%",
      cell: (p) => {
        const plan = planOf(p);
        return (
          <span className={`tabular-nums ${plan.overdue ? "font-medium text-destructive" : "text-muted-foreground"}`}>
            {plan.text}
            {plan.overdue ? " · 逾期" : ""}
          </span>
        );
      },
    },
    { key: "updated_at", label: "更新时间", width: "18%", sort: (p) => p.updated_at, cell: (p) => fmtTime(p.updated_at) },
    { key: "active", label: "活跃", width: "9.4%",  cell: (p) => <Pill on={p.active} /> },
  ];
  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton />;
  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <TableCard
        title={<Heading>模块列表</Heading>}
        toolbar={
          <SearchBox
            value={q}
            onChange={onQuery}
            placeholder="搜索模块 / 工作区 / 状态"
            total={items.length}
            shown={filtered.length}
          >
            <StatusLine rows={items} />
          </SearchBox>
        }
      >
        <PagedTable
          rows={filtered}
          cols={cols}
          rowKey={(p) => p.id}
          detail={(p) => <ProjectProgressPanel id={p.id} title={p.title} dueDate={p.due_date} onNavigate={onNavigate} />}
          rowActions={(p) => [{ label: "复制模块 ID", value: p.id }, { label: "复制名称", value: p.title }]}
          exportName="模块"
          csv={(p) => [p.title, p.workspace, statusLabel(p.status), p.completed, p.scope, p.percent, p.issue_count, p.start_date, p.due_date, p.updated_at, p.active ? "活跃" : "静默"]}
          csvHeaders={["模块", "工作区", "状态", "已完成", "计入进度", "完成度%", "任务总数", "开始日期", "截止日期", "更新时间", "活跃"]}
        />
      </TableCard>
    </div>
  );
}

function StatusLine({ rows }: { rows: ProjectRow[] }) {
  const counts = new Map<string, number>();
  for (const row of rows) counts.set(row.status || "—", (counts.get(row.status || "—") || 0) + 1);
  const items = [...counts.entries()].sort((a, b) => b[1] - a[1]);
  if (!items.length) return null;
  return (
    <div className="flex flex-wrap gap-2">
      {items.map(([status, n]) => (
        <StatusPill key={status} tone="muted">
          {statusLabel(status)} {fmtNum(n)}
        </StatusPill>
      ))}
    </div>
  );
}

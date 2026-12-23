// 工作区：全部工作区，以及每个工作区的任务存量、窗口内新建与运行情况。
import { getJSON } from "../lib/api";
import { fmtMonthDay, fmtNum, fmtTime } from "../lib/format";
import type { WorkspaceRow } from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { Pill, Sub } from "../components/blocks";
import { PagedTable, type Col } from "../components/table";
import { Card, SearchBox, Kpi, KpiStrip, LoadingBar, Skeleton, ErrorState } from "../components/ui";
import type { PageProps, SearchProps } from "./page-props";

export function WorkspacesPage({ days, reload, noCache, onNavigate, query, onQuery }: PageProps & SearchProps) {
  const { data, error, loading, retry } = useLoad(`ws:${days}:${reload}:${noCache}`, (signal) => getJSON<{ items: WorkspaceRow[] }>("/api/workspaces", { days, signal }));
  // 搜索词受控：从全局搜索跳过来时，直接按名称过滤。
  const q = query;
  const items = data?.items || [];
  const filtered = items.filter((w) => {
    const s = q.trim().toLowerCase();
    return !s || w.name.toLowerCase().includes(s) || (w.slug || "").toLowerCase().includes(s);
  });
  const cols: Col<WorkspaceRow>[] = [
    { key: "name", label: "工作区", width: "22%", cell: (w) => w.name },
    { key: "slug", label: "标识", width: "14%", cell: (w) => <span className="font-mono">{w.slug}</span> },
    {
      key: "issue_count",
      label: "任务",
      width: "14%",
      align: "right",
      cell: (w) => (
        <div>
          {fmtNum(w.issue_count)}
          <Sub>窗口内新建 {fmtNum(w.recent_issues)}</Sub>
        </div>
      ),
    },
    {
      key: "recent_runs",
      label: "运行",
      width: "14%",
      align: "right",
      cell: (w) => (
        <div>
          {fmtNum(w.recent_runs)}
          {/* 「最近」加完整时间会超出这一列的宽度；秒数对「最近一次运行」没有意义，
              完整时间放在悬停提示里。 */}
          {w.last_task_at ? (
            <div title={fmtTime(w.last_task_at)}>
              <Sub className="truncate">{fmtMonthDay(w.last_task_at)}</Sub>
            </div>
          ) : null}
        </div>
      ),
    },
    { key: "project_count", label: "模块", width: "9%", sort: (w) => w.project_count, cell: (w) => w.project_count, align: "right" },
    { key: "agent_count", label: "智能体", width: "9%", sort: (w) => w.agent_count, cell: (w) => w.agent_count, align: "right" },
    { key: "member_count", label: "成员", width: "9%", sort: (w) => w.member_count, cell: (w) => w.member_count, align: "right" },
    { key: "active", label: "状态", width: "9%",  cell: (w) => <Pill on={w.active} /> },
  ];
  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton />;
  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <SearchBox value={q} onChange={onQuery} placeholder="搜索工作区名称 / 标识" total={items.length} shown={filtered.length} />
      <KpiStrip cols={5}>
        <Kpi label="工作区" value={fmtNum(items.length)} />
        <Kpi label="活跃" value={fmtNum(items.filter((w) => w.active).length)} hint="窗口内有运行" />
        <Kpi
          label="任务"
          value={fmtNum(items.reduce((n, w) => n + (w.issue_count || 0), 0))}
          hint={`窗口内新建 ${fmtNum(items.reduce((n, w) => n + (w.recent_issues || 0), 0))}`}
        />
        <Kpi label="模块" value={fmtNum(items.reduce((n, w) => n + (w.project_count || 0), 0))} />
        <Kpi label="智能体" value={fmtNum(items.reduce((n, w) => n + (w.agent_count || 0), 0))} />
      </KpiStrip>
      <Card>
        <PagedTable
          rows={filtered}
          cols={cols}
          onRow={(w) => onNavigate("stats", w.name)}
          rowActions={(w) => [{ label: "复制工作区编号", value: w.id }, { label: "复制工作区标识", value: w.slug }]}
          exportName="工作区"
          csvHeaders={["工作区", "标识", "任务", "窗口内新建", "运行", "模块", "智能体", "成员", "最近运行", "状态"]}
          csv={(w) => [w.name, w.slug, w.issue_count, w.recent_issues, w.recent_runs, w.project_count, w.agent_count, w.member_count, w.last_task_at || "", w.active ? "活跃" : "静默"]}
        />
      </Card>
    </div>
  );
}

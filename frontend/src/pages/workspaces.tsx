// 工作区：全部工作区，以及每个工作区的任务总数、时间范围内新建与运行情况。
import { t } from "../i18n";
import { getJSON } from "../lib/api";
import { fmtMonthDay, fmtNum, fmtTime } from "../lib/format";
import type { WorkspaceRow } from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { Pill, Sub } from "../components/blocks";
import { Heading } from "../components/field";
import { TableCard } from "../components/section";
import { PagedTable, type Col } from "../components/table";
import { SearchBox, Kpi, KpiStrip, LoadingBar, Skeleton, ErrorState } from "../components/ui";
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
    { key: "name", label: t("工作区"), width: "22.7%", cell: (w) => w.name },
    { key: "slug", label: t("标识"), width: "17.7%", cell: (w) => <span className="font-mono">{w.slug}</span> },
    {
      key: "issue_count",
      label: t("任务总数"),
      width: "13%",
      align: "right",
      cell: (w) => (
        <div>
          {fmtNum(w.issue_count)}
          <Sub>{t("近 {days} 天新建 {n}", { days, n: fmtNum(w.recent_issues) })}</Sub>
        </div>
      ),
    },
    {
      key: "recent_runs",
      label: t("近 {days} 天运行", { days }),
      width: "12%",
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
    { key: "project_count", label: t("项目"), width: "8.4%", sort: (w) => w.project_count, cell: (w) => w.project_count, align: "right" },
    { key: "agent_count", label: t("智能体"), width: "8.4%", sort: (w) => w.agent_count, cell: (w) => w.agent_count, align: "right" },
    { key: "member_count", label: t("成员"), width: "8.4%", sort: (w) => w.member_count, cell: (w) => w.member_count, align: "right" },
    { key: "active", label: t("状态"), width: "9.4%",  cell: (w) => <Pill on={w.active} /> },
  ];
  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton />;
  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <KpiStrip cols={5}>
        <Kpi label={t("工作区")} value={fmtNum(items.length)} />
        <Kpi label={t("活跃")} value={fmtNum(items.filter((w) => w.active).length)} hint={t("时间范围内有运行")} />
        <Kpi
          label={t("任务")}
          value={fmtNum(items.reduce((n, w) => n + (w.issue_count || 0), 0))}
          hint={t("时间范围内新建 {n}", { n: fmtNum(items.reduce((n, w) => n + (w.recent_issues || 0), 0)) })}
        />
        <Kpi label={t("项目")} value={fmtNum(items.reduce((n, w) => n + (w.project_count || 0), 0))} />
        <Kpi label={t("智能体")} value={fmtNum(items.reduce((n, w) => n + (w.agent_count || 0), 0))} />
      </KpiStrip>
      <TableCard
        title={<Heading>{t("工作区列表")}</Heading>}
        extra={<span className="text-caption text-muted-foreground">{t("点击工作区查看该工作区的统计")}</span>}
        toolbar={
          <SearchBox
            value={q}
            onChange={onQuery}
            placeholder={t("搜索工作区名称 / 标识")}
            total={items.length}
            shown={filtered.length}
          />
        }
      >
        <PagedTable
          rows={filtered}
          cols={cols}
          // 点击进入该工作区作用域的统计页：KPI、趋势与错误页签都只统计该工作区。
          onRow={(w) => onNavigate("stats", "", "usage", { workspace_id: w.id })}
          rowActions={(w) => [{ label: t("复制工作区编号"), value: w.id }, { label: t("复制工作区标识"), value: w.slug }]}
          exportName={t("工作区")}
          csvHeaders={[t("工作区"), t("标识"), t("任务总数"), t("时间范围内新建"), t("近 {days} 天运行", { days }), t("项目"), t("智能体"), t("成员"), t("最近运行"), t("状态")]}
          csv={(w) => [w.name, w.slug, w.issue_count, w.recent_issues, w.recent_runs, w.project_count, w.agent_count, w.member_count, w.last_task_at || "", w.active ? t("活跃") : t("静默")]}
        />
      </TableCard>
    </div>
  );
}

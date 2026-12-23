// 总览：资源存量 → 全局任务进度 → 运行时舰队 → 需要关注 → 核心指标与排行榜。
// 每日趋势只在用量页出现，这里用排行榜回答「谁消耗最多」，两页不再整块重复。
import { FolderKanban } from "lucide-react";
import { getJSON } from "../lib/api";
import { fmtNum } from "../lib/format";
import type { Overview, UsageReport } from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { ProgressSummary } from "../components/project-progress";
import { AttentionNote, RuntimeFleetCard, StatsKpis, StatsRank } from "../components/stats";
import { Button } from "../components/button";
import { Heading } from "../components/field";
import { Card, Kpi, KpiStrip, LoadingBar, Skeleton, ErrorState } from "../components/ui";
import type { PageProps } from "./page-props";

export function OverviewPage({ days, reload, noCache, onNavigate }: PageProps) {
  const { data, error, loading, retry } = useLoad(`overview:${days}:${reload}:${noCache}`, async (signal) => {
    const [d, u] = await Promise.all([
      getJSON<Overview>("/api/overview", { days, signal }),
      getJSON<UsageReport>("/api/usage", { days, refresh: noCache, signal }),
    ]);
    return { d, u };
  });
  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton />;
  const { d, u } = data;
  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <AttentionNote u={u} onNavigate={onNavigate} />
      <KpiStrip>
        <Kpi label="工作区" value={fmtNum(d.workspaces.total)} hint={`${fmtNum(d.workspaces.active)} 个窗口内有运行`} />
        <Kpi label="模块" value={fmtNum(d.projects.total)} hint={`${fmtNum(d.projects.active)} 个开放或窗口内有更新`} />
        <Kpi label="智能体" value={fmtNum(d.agents.total)} hint={`${fmtNum(d.agents.active)} 个窗口内有运行`} />
        <Kpi label="成员" value={fmtNum(d.members.total)} hint={`${fmtNum(d.members.active)} 个窗口内有产出`} />
      </KpiStrip>
      {d.progress && d.progress.scope > 0 ? (
        <Card
          title={<Heading icon={FolderKanban}>任务进度</Heading>}
          extra={
            <Button variant="outline" size="sm" onClick={() => onNavigate("projects")}>
              按模块查看
            </Button>
          }
        >
          <ProgressSummary progress={d.progress} />
          <p className="mt-2 text-caption text-muted-foreground">全部工作区合计</p>
        </Card>
      ) : null}
      <RuntimeFleetCard u={u} onNavigate={onNavigate} />
      <StatsKpis u={u} />
      <StatsRank u={u} onNavigate={onNavigate} />
    </div>
  );
}

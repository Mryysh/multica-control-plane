// 总览：需要关注 → 核心用量 KPI → 分析区（任务进度与运行时共用同一摘要母版）→ 排行榜。
// 每日趋势只在用量页出现，这里用排行榜回答「谁消耗最多」，两页不再整块重复。
import { Bot, Boxes, FolderKanban, Users } from "lucide-react";
import { getJSON } from "../lib/api";
import { fmtNum } from "../lib/format";
import type { IssueProgress, Overview, UsageReport } from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { AttentionNote, RuntimeFleetCard, StatsKpis, StatsRank } from "../components/stats";
import { Button } from "../components/button";
import { Heading } from "../components/field";
import { SummaryBar, SummaryHero, SummaryLegend, SummaryTile, SummaryTiles, type SummaryLegendItem } from "../components/summary";
import { Card, LoadingBar, Skeleton, ErrorState } from "../components/ui";
import type { PageProps } from "./page-props";

type CountPair = { total: number; active: number };

// 任务进度卡：与运行时卡共用 components/summary.tsx 的同一套摘要母版，
// 结构固定为「左计入进度 / 右完成率 → 进度条 → 图例 + 全部工作区 → 分隔线 → 4 格资源数量」。
function TaskSummary({
  progress,
  workspaces,
  projects,
  agents,
  members,
}: {
  progress: IssueProgress;
  workspaces: CountPair;
  projects: CountPair;
  agents: CountPair;
  members: CountPair;
}) {
  const scope = progress.scope;
  const legend: SummaryLegendItem[] = [
    { key: "completed", label: "已完成", value: fmtNum(progress.completed), swatch: "bg-info" },
    { key: "started", label: "进行中", value: fmtNum(progress.started), swatch: "bg-warning" },
    { key: "unstarted", label: "未开始", value: fmtNum(progress.unstarted), swatch: "bg-muted-foreground/40" },
  ];
  if (progress.cancelled > 0) {
    legend.push({ key: "cancelled", label: "已取消", value: fmtNum(progress.cancelled), swatch: "bg-muted-foreground/20" });
  }
  return (
    <div className="flex flex-col gap-2.5">
      <div>
        <SummaryHero
          total={{ label: "计入进度", value: fmtNum(scope), unit: "个", title: "不含已取消的任务" }}
          rate={{ label: "完成率", value: `${progress.percent}%` }}
        />
        <SummaryBar
          label={`已完成 ${fmtNum(progress.completed)} 个，进行中 ${fmtNum(progress.started)} 个，未开始 ${fmtNum(progress.unstarted)} 个`}
          segments={[
            { key: "completed", value: progress.completed, total: scope, className: "bg-info" },
            { key: "started", value: progress.started, total: scope, className: "bg-warning" },
          ]}
        />
        <SummaryLegend items={legend} meta={{ text: "全部工作区" }} />
      </div>
      <SummaryTiles>
        <SummaryTile
          icon={<Boxes className="size-3.5" />}
          label="工作区"
          value={fmtNum(workspaces.total)}
          hint={`${fmtNum(workspaces.active)} 有运行`}
          hintTitle={`${fmtNum(workspaces.active)} 个在时间范围内有运行`}
        />
        <SummaryTile
          icon={<FolderKanban className="size-3.5" />}
          label="模块"
          value={fmtNum(projects.total)}
          hint={`${fmtNum(projects.active)} 有更新`}
          hintTitle={`${fmtNum(projects.active)} 个开放或在时间范围内有更新`}
        />
        <SummaryTile
          icon={<Bot className="size-3.5" />}
          label="智能体"
          value={fmtNum(agents.total)}
          hint={`${fmtNum(agents.active)} 有运行`}
          hintTitle={`${fmtNum(agents.active)} 个在时间范围内有运行`}
        />
        <SummaryTile
          icon={<Users className="size-3.5" />}
          label="成员"
          value={fmtNum(members.total)}
          hint={`${fmtNum(members.active)} 有任务/运行`}
          hintTitle={`${fmtNum(members.active)} 人在时间范围内有任务或运行`}
        />
      </SummaryTiles>
    </div>
  );
}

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
  const progress = d.progress && d.progress.scope > 0 ? d.progress : null;
  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <AttentionNote u={u} onNavigate={onNavigate} />
      <StatsKpis u={u} />
      <div className={progress ? "grid gap-4 lg:grid-cols-2" : undefined}>
        {progress ? (
          <Card
            title={<Heading>任务进度</Heading>}
            extra={
              <Button variant="primary" size="md" onClick={() => onNavigate("projects")}>
                按模块查看
              </Button>
            }
          >
            <TaskSummary
              progress={progress}
              workspaces={d.workspaces}
              projects={d.projects}
              agents={d.agents}
              members={d.members}
            />
          </Card>
        ) : null}
        <RuntimeFleetCard u={u} onNavigate={onNavigate} />
      </div>
      <StatsRank u={u} onNavigate={onNavigate} />
    </div>
  );
}

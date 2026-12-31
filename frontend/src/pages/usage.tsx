// 用量：一次研究一个维度。
// 顶部是四个核心指标与趋势，下面用一个分类方式选择器驱动同一张表，默认按 Token 降序，
// 点表头可切换指标与升降序；不再把同一批数据铺成 8 张分组表。
// 单次运行明细统一在「运行记录」页查看，本页不重复铺开。
import { useState } from "react";
import { t } from "../i18n";
import { getJSON } from "../lib/api";
import { fmtDur, fmtNum, fmtUsd, sum } from "../lib/format";
import type { NamedUsage, SquadMemberUsage, UsageReport } from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { useUrlParam } from "../lib/url-state";
import { StatusPill, Sub } from "../components/blocks";
import { Heading } from "../components/field";
import { StatsKpis, StatsTrend } from "../components/stats";
import { SquadMemberBreakdown } from "../components/squad-members";
import { SearchSelect, type SearchSelectOption } from "../components/search-select";
import { TableCard } from "../components/section";
import { PagedTable, type Col } from "../components/table";
import { LoadingBar, SearchBox, Skeleton, ErrorState } from "../components/ui";
import type { PageProps, ReportFilterProps, SearchProps } from "./page-props";

type UsageDim = "user" | "agent" | "workspace" | "provider" | "model" | "project" | "squad" | "runtime";
type UsageMetric = "tokens" | "cost" | "run" | "tasks";

const DEFAULT_SORT = { key: "total_tokens", dir: "desc" as const };
// 表头排序列 → 小队成员构成默认高亮的指标（与表头当前排序保持一致）。
const SORT_TO_METRIC: Record<string, UsageMetric> = {
  total_tokens: "tokens",
  cost_usd: "cost",
  run_seconds: "run",
  tasks: "tasks",
};

// 顺序与侧栏一致：人 → 智能体 → 工作区 → 模型 → 供应商 → 项目 → 小队 → 运行时。
const DIM_OPTIONS: Array<[UsageDim, string]> = [
  ["user", t("按成员")],
  ["agent", t("按智能体")],
  ["workspace", t("按工作区")],
  ["model", t("按模型")],
  ["provider", t("按模型供应商")],
  ["project", t("按项目")],
  ["squad", t("按小队")],
  ["runtime", t("按运行时")],
];

// 搜索框占位按维度整句翻译，避免从「按成员」去掉前缀拼出英文错序文案。
const DIM_SEARCH_PLACEHOLDER: Record<UsageDim, string> = {
  user: t("搜索成员名称"),
  agent: t("搜索智能体名称"),
  workspace: t("搜索工作区名称"),
  model: t("搜索模型名称"),
  provider: t("搜索模型供应商名称"),
  project: t("搜索项目名称"),
  squad: t("搜索小队名称"),
  runtime: t("搜索运行时名称"),
};

const DIM_SOURCE: Record<UsageDim, (u: UsageReport) => NamedUsage[]> = {
  user: (u) => u.by_user || [],
  agent: (u) => u.by_agent || [],
  workspace: (u) => u.by_workspace || [],
  model: (u) => u.by_model || [],
  provider: (u) => u.by_provider || [],
  project: (u) => u.by_project || [],
  squad: (u) => u.by_squad || [],
  runtime: (u) => u.by_runtime || [],
};

const USAGE_DIM_VALUES: readonly UsageDim[] = DIM_OPTIONS.map(([key]) => key);
const DIM_SELECT_OPTIONS: SearchSelectOption[] = DIM_OPTIONS.map(([value, label]) => ({ value, label }));

// 供应商维度只有用量侧数据：一次运行可能跨多个供应商，补运行数与耗时会重复计数。
const COST_ONLY_DIMS: UsageDim[] = ["provider"];

function memberCountText(memberCounts: Map<string, number> | undefined, id?: string) {
  if (!memberCounts || !id || id === "(none)") return "";
  const count = memberCounts.get(id) || 0;
  return count ? t("{n} 名成员", { n: count }) : t("暂无成员明细");
}

function namedCols(costOnly: boolean, states?: Record<string, string>, memberCounts?: Map<string, number>): Col<NamedUsage>[] {
  const cols: Col<NamedUsage>[] = [
    {
      key: "name",
      label: t("名称"),
      width: "28%",
      cell: (x) => (
        <div>
          <span className="flex items-center gap-1.5">
            {x.name}
            {states?.[x.name] === "unpriced" ? (
              <span title={t("没有维护价格：Token 仍统计，费用未计入")}>
                <StatusPill tone="warn">{t("未维护价格")}</StatusPill>
              </span>
            ) : null}
            {states?.[x.name] === "free" ? <StatusPill tone="ok">{t("免费")}</StatusPill> : null}
          </span>
          {x.workspace ? <Sub>{x.workspace}</Sub> : null}
          {memberCountText(memberCounts, x.id) ? <Sub>{memberCountText(memberCounts, x.id)}</Sub> : null}
        </div>
      ),
    },
    { key: "total_tokens", label: "Token", width: "18%", sort: (x) => x.total_tokens, cell: (x) => fmtNum(x.total_tokens), align: "right" },
    {
      key: "cost_usd",
      label: t("费用"),
      width: "18%",
      sort: (x) => x.cost_usd,
      cell: (x) => fmtUsd(x.cost_usd),
      align: "right",
      hint: t("有供应商报价的按报价计算，其余按价目估算。"),
    },
  ];
  if (costOnly) return cols;
  cols.push(
    {
      key: "run_seconds",
      label: t("耗时"),
      width: "18%",
      sort: (x) => x.run_seconds,
      cell: (x) => fmtDur(x.run_seconds),
      align: "right",
      hint: t("智能体执行时长合计，不含排队等待。"),
    },
    {
      key: "tasks",
      label: t("运行数"),
      width: "18%",
      sort: (x) => x.tasks,
      align: "right",
      cell: (x) => (
        <div>
          {fmtNum(x.tasks)}
          {x.cancelled_tasks || x.failed_tasks ? (
            <span className="block text-caption text-muted-foreground">
              {/* 同一列里数字用前景色、失败数用红色会让整列读起来不齐；
                  密集表格里统一用弱化色，失败与取消靠文字区分。 */}
              {x.failed_tasks ? t("失败 {n}", { n: fmtNum(x.failed_tasks) }) : null}
              {x.failed_tasks && x.cancelled_tasks ? " · " : null}
              {x.cancelled_tasks ? t("取消 {n}", { n: fmtNum(x.cancelled_tasks) }) : null}
            </span>
          ) : null}
        </div>
      ),
    },
  );
  return cols;
}

function csvNamed(costOnly: boolean) {
  return (x: NamedUsage) =>
    costOnly
      ? [x.name, x.total_tokens, x.cost_usd]
      : [x.name, x.id || "", x.total_tokens, x.cost_usd, x.run_seconds, x.tasks, x.cancelled_tasks, x.failed_tasks];
}

export function UsagePage({ days, reload, noCache, query, onQuery, onNavigate, projectId = "", squadId = "", squadName = "", workspaceId = "" }: PageProps & SearchProps & ReportFilterProps) {
  const { data, error, loading, retry } = useLoad(
    "usage:" + days + ":" + projectId + ":" + squadId + ":" + workspaceId + ":" + reload + ":" + noCache,
    (signal) => getJSON<UsageReport>("/api/usage", { days, refresh: noCache, project_id: projectId, squad_id: squadId, workspace_id: workspaceId, signal }),
  );
  const q = query;
  // 维度写进 URL：刷新/分享/返回后保持当前研究视角；排序由表头实时控制。
  const [dim, setDim] = useUrlParam<UsageDim>("dim", "user", USAGE_DIM_VALUES);
  const [sort, setSort] = useState<{ key: string; dir: "asc" | "desc" }>(DEFAULT_SORT);

  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton />;

  const s = q.trim().toLowerCase();
  const costOnly = COST_ONLY_DIMS.includes(dim);
  // 表头当前排序列决定展开小队时成员构成的默认指标；初始与默认排序都是 Token 降序。
  const sortMetric: UsageMetric = SORT_TO_METRIC[sort.key] || "tokens";
  const squadMembers = data.squad_members || [];
  const membersBySquad = new Map<string, SquadMemberUsage[]>();
  for (const member of squadMembers) {
    const list = membersBySquad.get(member.squad_id) || [];
    list.push(member);
    membersBySquad.set(member.squad_id, list);
  }
  const squadMemberCounts = new Map(Array.from(membersBySquad.entries(), ([id, list]) => [id, list.length] as const));
  // 搜索只作用于主表（当前维度）。默认按 Token 降序，点表头可切换指标与升降序。
  const allRows = DIM_SOURCE[dim](data);
  const rows = allRows.filter(
    (x) => !s || (x.name || "").toLowerCase().includes(s) || (x.id || "").toLowerCase().includes(s),
  );
  const dimLabel = DIM_OPTIONS.find(([key]) => key === dim)?.[1] || t("分类");

  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <StatsKpis u={data} squadId={squadId} squadName={squadName} />
      {/* 运行记录接口暂不支持工作区过滤：工作区作用域下不提供会悄悄跳出作用域的入口。 */}
      <StatsTrend u={data} onOpenRuns={workspaceId ? undefined : () => onNavigate("runs")} />
      <TableCard
        title={<Heading>{t("分类明细")}</Heading>}
        toolbar={
          <SearchBox
            value={q}
            onChange={onQuery}
            placeholder={DIM_SEARCH_PLACEHOLDER[dim]}
            total={allRows.length}
            shown={rows.length}
          >
            {/* 分类方式固定 8 项，选项不多，用普通下拉（不显示搜索框）。 */}
            <SearchSelect
              ariaLabel={t("选择分类方式")}
              value={dim}
              valueLabel={dimLabel}
              options={DIM_SELECT_OPTIONS}
              onChange={(value) => {
                setDim(value as UsageDim);
                setSort(DEFAULT_SORT);
              }}
            />
          </SearchBox>
        }
      >
        <PagedTable
          key={dim}
          rows={rows}
          cols={namedCols(costOnly, dim === "model" ? data.model_price_states : undefined, dim === "squad" ? squadMemberCounts : undefined)}
          initialSort={DEFAULT_SORT}
          onSortChange={setSort}
          // 只有小队行提供就地展开成员构成；其余维度没有行内/跨页详情，不再整行可点。
          detail={
            dim === "squad"
              ? (x) => (
                  <SquadMemberBreakdown
                    members={membersBySquad.get(x.id || "") || []}
                    metric={sortMetric}
                    emptyText={x.id === "(none)" ? t("独立智能体没有归属小队，不展示成员构成。") : t("该小队暂无成员归属明细。")}
                  />
                )
              : undefined
          }
          // 合计按搜索过滤后的行算，与表格可见内容一致；不是当前页合计。
          summary={{
            total_tokens: fmtNum(sum(rows, (x) => x.total_tokens)),
            cost_usd: fmtUsd(sum(rows, (x) => x.cost_usd)),
            run_seconds: costOnly ? "" : fmtDur(sum(rows, (x) => x.run_seconds)),
            tasks: costOnly ? "" : fmtNum(sum(rows, (x) => x.tasks)),
          }}
          rowActions={(x) => [{ label: t("复制名称"), value: x.name }, ...(x.id ? [{ label: t("复制 ID"), value: x.id }] : [])]}
          exportName={dimLabel}
          csv={csvNamed(costOnly)}
          csvHeaders={costOnly ? [t("名称"), "Token", t("费用")] : undefined}
        />
        {costOnly ? (
          <p className="mt-2 text-caption text-muted-foreground">
            {t("模型供应商分类仅统计用量，不重复计算耗时与运行数。")}
          </p>
        ) : null}
      </TableCard>
    </div>
  );
}

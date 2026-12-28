// 用量：一次研究一个维度。
// 顶部是核心指标与趋势，下面用一个分类方式选择器驱动同一张表，默认按 Token 降序，
// 点表头可切换指标与升降序；不再把同一批数据铺成 8 张分组表。
import { useState } from "react";
import { ChevronDown } from "lucide-react";
import { t } from "../i18n";
import { getJSON } from "../lib/api";
import { fmtDur, fmtNum, fmtTime, fmtUsd, sum } from "../lib/format";
import type { DailyModelUsage, NamedUsage, SquadMemberUsage, TaskUsage, UsageReport } from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { useUrlParam } from "../lib/url-state";
import { StatusPill, Sub } from "../components/blocks";
import { Button } from "../components/button";
import { Heading } from "../components/field";
import { AttentionNote, StatsKpis, StatsTrend } from "../components/stats";
import { SquadMemberBreakdown } from "../components/squad-members";
import { SearchSelect, type SearchSelectOption } from "../components/search-select";
import { TableCard } from "../components/section";
import { PagedTable, type Col } from "../components/table";
import { Card, LoadingBar, SearchBox, Skeleton, ErrorState } from "../components/ui";
import type { PageProps, ReportFilterProps, SearchProps } from "./page-props";

// 运行状态与图表同一套叫法，界面里不再出现英文枚举。
const RUN_STATUS: Record<string, string> = {
  completed: t("完成"),
  failed: t("失败"),
  cancelled: t("取消"),
  running: t("进行中"),
  queued: t("排队中"),
};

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

// 顺序与侧栏、排行榜一致：人 → 智能体 → 工作区 → 模型 → 供应商 → 项目 → 小队 → 运行时。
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

function DailyModelTable({ rows }: { rows: DailyModelUsage[] }) {
  const cols: Col<DailyModelUsage>[] = [
    { key: "date", label: t("日期"), sort: (x) => x.date, cell: (x) => x.date },
    { key: "model", label: t("模型"),  cell: (x) => x.model },
    { key: "input_tokens", label: t("输入 Token"), sort: (x) => x.input_tokens, cell: (x) => fmtNum(x.input_tokens), align: "right" },
    { key: "output_tokens", label: t("输出 Token"), sort: (x) => x.output_tokens, cell: (x) => fmtNum(x.output_tokens), align: "right" },
    { key: "cache_read_tokens", label: t("缓存读取 Token"), sort: (x) => x.cache_read_tokens, cell: (x) => fmtNum(x.cache_read_tokens), align: "right" },
    { key: "cache_write_tokens", label: t("缓存写入 Token"), sort: (x) => x.cache_write_tokens, cell: (x) => fmtNum(x.cache_write_tokens), align: "right" },
    { key: "total_tokens", label: "Token", sort: (x) => x.total_tokens, cell: (x) => fmtNum(x.total_tokens), align: "right" },
    { key: "cost_usd", label: t("费用"), sort: (x) => x.cost_usd, cell: (x) => fmtUsd(x.cost_usd), align: "right" },
  ];
  return (
    <PagedTable
      rows={rows}
      cols={cols}
      exportName={t("每日明细")}
      csv={(x) => [x.date, x.model, x.input_tokens, x.output_tokens, x.cache_read_tokens, x.cache_write_tokens, x.total_tokens, x.cost_usd]}
    />
  );
}

export function UsagePage({ days, reload, noCache, query, onQuery, onNavigate, projectId = "", squadId = "", squadName = "" }: PageProps & SearchProps & ReportFilterProps) {
  const { data, error, loading, retry } = useLoad("usage:" + days + ":" + projectId + ":" + squadId + ":" + reload + ":" + noCache, (signal) => getJSON<UsageReport>("/api/usage", { days, refresh: noCache, project_id: projectId, squad_id: squadId, signal }));
  const q = query;
  // 维度与每日明细展开态写进 URL：刷新/分享/返回后保持当前研究视角；排序由表头实时控制。
  const [dim, setDim] = useUrlParam<UsageDim>("dim", "user", USAGE_DIM_VALUES);
  const [sort, setSort] = useState<{ key: string; dir: "asc" | "desc" }>(DEFAULT_SORT);
  const [detailParam, setDetailParam] = useUrlParam<"0" | "1">("detail", "0");
  const detail = detailParam === "1";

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
  // 搜索只作用于主表（当前维度），不再同时过滤次级「按运行」表；
  // 默认按 Token 降序，点表头可切换指标与升降序（排序状态由 PagedTable 管理）。
  const allRows = DIM_SOURCE[dim](data);
  const rows = allRows.filter(
    (x) => !s || (x.name || "").toLowerCase().includes(s) || (x.id || "").toLowerCase().includes(s),
  );
  const tasks = data.by_task || [];
  const taskCols: Col<TaskUsage>[] = [
    { key: "started_at", label: t("时间"), width: "9.5rem", sort: (x) => x.started_at || "", cell: (x) => fmtTime(x.started_at) },
    {
      key: "agent_name",
      label: t("智能体"),
      width: "7rem",
      
      cell: (x) => (
        <div>
          {x.agent_name || "—"}
          {/* UUID 有 36 个字符，8rem 的列放不下会撑破表格。完整值在悬停提示里，
              行内操作菜单有「复制运行 ID」，不需要在这里看全。 */}
          <div title={x.task_id}>
            <Sub className="truncate font-mono">{x.task_id.slice(0, 8)}</Sub>
          </div>
        </div>
      ),
    },
    { key: "workspace", label: t("工作区"), width: "8.5rem",  cell: (x) => x.workspace || "—" },
    { key: "project", label: t("项目"), width: "7rem",  cell: (x) => x.project || "—" },
    { key: "provider", label: t("模型供应商"), width: "6.5rem",  cell: (x) => x.provider || "—" },
    {
      key: "model",
      label: t("模型"),
      width: "7rem",
      cell: (x) => x.model || "—",
      hint: t("同一运行时使用多个模型时，这里显示费用最高的模型。"),
    },
    { key: "total_tokens", label: "Token", width: "5rem", sort: (x) => x.total_tokens, cell: (x) => fmtNum(x.total_tokens), align: "right" },
    { key: "cost_usd", label: t("费用"), width: "4.5rem", sort: (x) => x.cost_usd, cell: (x) => fmtUsd(x.cost_usd), align: "right" },
    { key: "run_seconds", label: t("耗时"), width: "5rem", sort: (x) => x.run_seconds, cell: (x) => fmtDur(x.run_seconds), align: "right" },
    {
      key: "status",
      label: t("状态"),
      width: "4.6rem",
      
      cell: (x) => (
        <StatusPill tone={x.failed ? "danger" : x.status === "completed" ? "ok" : "muted"}>
          {RUN_STATUS[x.status] || x.status || "—"}
        </StatusPill>
      ),
    },
  ];
  const dailyModels = data.daily_models || [];
  const dimLabel = DIM_OPTIONS.find(([key]) => key === dim)?.[1] || t("分类");

  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <AttentionNote u={data} onNavigate={onNavigate} />
      <StatsKpis u={data} squadId={squadId} squadName={squadName} />
      <StatsTrend u={data} />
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
          onRow={dim === "squad" ? undefined : (x) => onQuery(x.name)}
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
      <Card title={<Heading>{t("运行明细")}</Heading>} extra={<span className="text-caption text-muted-foreground">{t("按费用排序，最多 200 条")}</span>}>
        <PagedTable
          rows={tasks}
          cols={taskCols}
          rowActions={(x) => [{ label: t("复制运行 ID"), value: x.task_id }]}
          exportName={t("运行明细")}
          csv={(x) => [
            x.started_at,
            x.task_id,
            x.agent_name,
            x.workspace,
            x.project || "",
            x.provider,
            x.model,
            x.total_tokens,
            x.cost_usd,
            x.run_seconds,
            x.status,
          ]}
        />
      </Card>
      <Card
        title={<Heading>{t("每日明细")}</Heading>}
        extra={
          <div className="flex items-center gap-2">
            <span className="text-caption text-muted-foreground">{t("{n} 行", { n: fmtNum(dailyModels.length) })}</span>
            <Button
              variant="outline"
              size="md"
              aria-expanded={detail}
              onClick={() => setDetailParam(detail ? "0" : "1")}
            >
              {detail ? t("收起明细") : t("展开明细")}
              <ChevronDown className={detail ? "size-3.5 rotate-180 transition-transform" : "size-3.5 transition-transform"} />
            </Button>
          </div>
        }
      >
        {detail ? <DailyModelTable rows={dailyModels} /> : null}
      </Card>
    </div>
  );
}

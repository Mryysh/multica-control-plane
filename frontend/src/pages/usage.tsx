// 用量：一次研究一个维度。
// 顶部是核心指标与趋势，下面用「维度 + 指标」两个选择器驱动同一张表，
// 不再把同一批数据同时铺成 8 张分组表（那样信息在增加，结论没有增加）。
import { ChevronDown, ChevronRight, FileSpreadsheet, Layers } from "lucide-react";
import { getJSON } from "../lib/api";
import { fmtDur, fmtNum, fmtTime, fmtUsd, sum } from "../lib/format";
import type { DailyModelUsage, NamedUsage, SquadMemberUsage, TaskUsage, UsageReport } from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { useUrlParam } from "../lib/url-state";
import { StatusPill, Sub } from "../components/blocks";
import { Heading } from "../components/field";
import { AttentionNote, StatsKpis, StatsTrend } from "../components/stats";
import { SquadMemberBreakdown } from "../components/squad-members";
import { PagedTable, type Col } from "../components/table";
import { Card, LoadingBar, SearchBox, Skeleton, ErrorState } from "../components/ui";
import type { PageProps, ReportFilterProps, SearchProps } from "./page-props";

// 运行状态与图表同一套叫法，界面里不再出现英文枚举。
const RUN_STATUS: Record<string, string> = {
  completed: "完成",
  failed: "失败",
  cancelled: "取消",
  running: "进行中",
  queued: "排队中",
};

type UsageDim = "user" | "agent" | "workspace" | "provider" | "model" | "project" | "squad" | "runtime";
type UsageMetric = "tokens" | "cost" | "run" | "tasks";

// 顺序与侧栏、排行榜一致：人 → 智能体 → 工作区 → 模型 → 供应商 → 模块 → 小队 → 运行时。
const DIM_OPTIONS: Array<[UsageDim, string]> = [
  ["user", "按成员"],
  ["agent", "按智能体"],
  ["workspace", "按工作区"],
  ["model", "按模型"],
  ["provider", "按模型供应商"],
  ["project", "按模块"],
  ["squad", "按小队"],
  ["runtime", "按运行时"],
];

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

const METRIC_OPTIONS: Array<[UsageMetric, string]> = [
  ["tokens", "Token"],
  ["cost", "费用"],
  ["run", "耗时"],
  ["tasks", "运行数"],
];

const USAGE_DIM_VALUES: readonly UsageDim[] = DIM_OPTIONS.map(([key]) => key);
const USAGE_METRIC_VALUES: readonly UsageMetric[] = METRIC_OPTIONS.map(([key]) => key);

function metricOf(x: NamedUsage, metric: UsageMetric) {
  if (metric === "cost") return x.cost_usd || 0;
  if (metric === "run") return x.run_seconds || 0;
  if (metric === "tasks") return x.tasks || 0;
  return x.total_tokens || 0;
}

// 供应商维度只有用量侧数据：一次运行可能跨多个供应商，补运行数与耗时会重复计数。
const COST_ONLY_DIMS: UsageDim[] = ["provider"];

function memberCountText(memberCounts: Map<string, number> | undefined, id?: string) {
  if (!memberCounts || !id || id === "(none)") return "";
  const count = memberCounts.get(id) || 0;
  return count ? count + " 名成员 · 点击展开" : "暂无成员明细";
}

function namedCols(costOnly: boolean, states?: Record<string, string>, memberCounts?: Map<string, number>): Col<NamedUsage>[] {
  const cols: Col<NamedUsage>[] = [
    {
      key: "name",
      label: "名称",
      width: "28%",
      
      cell: (x) => (
        <div>
          <span className="flex items-center gap-1.5">
            {x.name}
            {states?.[x.name] === "unpriced" ? <StatusPill tone="warn">未计价</StatusPill> : null}
            {states?.[x.name] === "free" ? <StatusPill tone="ok">免费</StatusPill> : null}
          </span>
          {x.workspace ? <Sub>{x.workspace}</Sub> : null}
          {memberCountText(memberCounts, x.id) ? <Sub>{memberCountText(memberCounts, x.id)}</Sub> : null}
        </div>
      ),
    },
    { key: "total_tokens", label: "Token", width: "18%", sort: (x) => x.total_tokens, cell: (x) => fmtNum(x.total_tokens), align: "right" },
    {
      key: "cost_usd",
      label: "费用",
      width: "18%",
      sort: (x) => x.cost_usd,
      cell: (x) => fmtUsd(x.cost_usd),
      align: "right",
      hint: "有供应商报价的按报价计算，其余按价目估算。",
    },
  ];
  if (costOnly) return cols;
  cols.push(
    {
      key: "run_seconds",
      label: "耗时",
      width: "18%",
      sort: (x) => x.run_seconds,
      cell: (x) => fmtDur(x.run_seconds),
      align: "right",
      hint: "智能体执行时长合计，不含排队等待。",
    },
    {
      key: "tasks",
      label: "运行数",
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
              {x.failed_tasks ? `失败 ${fmtNum(x.failed_tasks)}` : null}
              {x.failed_tasks && x.cancelled_tasks ? " · " : null}
              {x.cancelled_tasks ? `取消 ${fmtNum(x.cancelled_tasks)}` : null}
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
    { key: "date", label: "日期", sort: (x) => x.date, cell: (x) => x.date },
    { key: "model", label: "模型",  cell: (x) => x.model },
    { key: "input_tokens", label: "输入", sort: (x) => x.input_tokens, cell: (x) => fmtNum(x.input_tokens), align: "right" },
    { key: "output_tokens", label: "输出", sort: (x) => x.output_tokens, cell: (x) => fmtNum(x.output_tokens), align: "right" },
    { key: "cache_read_tokens", label: "缓存读", sort: (x) => x.cache_read_tokens, cell: (x) => fmtNum(x.cache_read_tokens), align: "right" },
    { key: "cache_write_tokens", label: "缓存写", sort: (x) => x.cache_write_tokens, cell: (x) => fmtNum(x.cache_write_tokens), align: "right" },
    { key: "total_tokens", label: "Token", sort: (x) => x.total_tokens, cell: (x) => fmtNum(x.total_tokens), align: "right" },
    { key: "cost_usd", label: "费用", sort: (x) => x.cost_usd, cell: (x) => fmtUsd(x.cost_usd), align: "right" },
  ];
  return (
    <PagedTable
      rows={rows}
      cols={cols}
      exportName="每日明细"
      csv={(x) => [x.date, x.model, x.input_tokens, x.output_tokens, x.cache_read_tokens, x.cache_write_tokens, x.total_tokens, x.cost_usd]}
    />
  );
}

export function UsagePage({ days, reload, noCache, query, onQuery, onNavigate, projectId = "", squadId = "", squadName = "" }: PageProps & SearchProps & ReportFilterProps) {
  const { data, error, loading, retry } = useLoad("usage:" + days + ":" + projectId + ":" + squadId + ":" + reload + ":" + noCache, (signal) => getJSON<UsageReport>("/api/usage", { days, refresh: noCache, project_id: projectId, squad_id: squadId, signal }));
  const q = query;
  // 维度、指标与每日明细展开态写进 URL：刷新/分享/返回后保持当前研究视角。
  const [dim, setDim] = useUrlParam<UsageDim>("dim", "user", USAGE_DIM_VALUES);
  const [metric, setMetric] = useUrlParam<UsageMetric>("metric", "tokens", USAGE_METRIC_VALUES);
  const [detailParam, setDetailParam] = useUrlParam<"0" | "1">("detail", "0");
  const detail = detailParam === "1";

  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton />;

  const s = q.trim().toLowerCase();
  const costOnly = COST_ONLY_DIMS.includes(dim);
  const effectiveMetric: UsageMetric = costOnly && (metric === "run" || metric === "tasks") ? "tokens" : metric;
  const squadMembers = data.squad_members || [];
  const membersBySquad = new Map<string, SquadMemberUsage[]>();
  for (const member of squadMembers) {
    const list = membersBySquad.get(member.squad_id) || [];
    list.push(member);
    membersBySquad.set(member.squad_id, list);
  }
  const squadMemberCounts = new Map(Array.from(membersBySquad.entries(), ([id, list]) => [id, list.length] as const));
  // 搜索只作用于当前维度；默认按所选指标降序，点表头仍可改排序。
  const rows = DIM_SOURCE[dim](data)
    .filter((x) => !s || (x.name || "").toLowerCase().includes(s) || (x.id || "").toLowerCase().includes(s))
    .sort((a, b) => metricOf(b, effectiveMetric) - metricOf(a, effectiveMetric));

  const tasks = (data.by_task || []).filter(
    (x) => !s || [x.agent_name, x.workspace, x.project, x.model, x.provider, x.task_id, x.status, RUN_STATUS[x.status]].join(" ").toLowerCase().includes(s),
  );
  const taskCols: Col<TaskUsage>[] = [
    { key: "started_at", label: "时间", width: "8.5rem", sort: (x) => x.started_at || "", cell: (x) => fmtTime(x.started_at) },
    {
      key: "agent_name",
      label: "智能体",
      width: "8rem",
      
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
    { key: "workspace", label: "工作区", width: "6.5rem",  cell: (x) => x.workspace || "—" },
    { key: "project", label: "模块", width: "7rem",  cell: (x) => x.project || "—" },
    { key: "provider", label: "模型供应商", width: "6rem",  cell: (x) => x.provider || "—" },
    {
      key: "model",
      label: "模型",
      width: "7.5rem",
      cell: (x) => x.model || "—",
      hint: "跨模型运行时显示费用最高的模型。",
    },
    { key: "total_tokens", label: "Token", width: "5rem", sort: (x) => x.total_tokens, cell: (x) => fmtNum(x.total_tokens), align: "right" },
    { key: "cost_usd", label: "费用", width: "4.5rem", sort: (x) => x.cost_usd, cell: (x) => fmtUsd(x.cost_usd), align: "right" },
    { key: "run_seconds", label: "耗时", width: "4rem", sort: (x) => x.run_seconds, cell: (x) => fmtDur(x.run_seconds), align: "right" },
    {
      key: "status",
      label: "状态",
      width: "4rem",
      
      cell: (x) => (
        <StatusPill tone={x.failed ? "danger" : x.status === "completed" ? "ok" : "muted"}>
          {RUN_STATUS[x.status] || x.status || "—"}
        </StatusPill>
      ),
    },
  ];
  const dailyModels = data.daily_models || [];
  const dimLabel = DIM_OPTIONS.find(([key]) => key === dim)?.[1] || "维度";

  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <AttentionNote u={data} onNavigate={onNavigate} />
      <StatsKpis u={data} squadId={squadId} squadName={squadName} />
      <StatsTrend u={data} />
      <Card
        title={<Heading icon={Layers}>按维度明细</Heading>}
        extra={
          <div className="flex flex-wrap items-center gap-2">
            <select
              value={dim}
              onChange={(e) => setDim(e.target.value as UsageDim)}
              className="h-7 rounded-md border border-surface-border bg-card px-2 text-caption"
              aria-label="选择统计维度"
            >
              {DIM_OPTIONS.map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </select>
            <select
              value={effectiveMetric}
              onChange={(e) => setMetric(e.target.value as UsageMetric)}
              className="h-7 rounded-md border border-surface-border bg-card px-2 text-caption"
              aria-label="选择排序指标"
            >
              {METRIC_OPTIONS.filter(([value]) => !costOnly || value === "tokens" || value === "cost").map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </select>
          </div>
        }
      >
        <div className="mb-3">
          <SearchBox value={q} onChange={onQuery} placeholder={`在${dimLabel.replace("按", "")}里搜索名称`} />
        </div>
        <PagedTable
          rows={rows}
          cols={namedCols(costOnly, dim === "model" ? data.model_price_states : undefined, dim === "squad" ? squadMemberCounts : undefined)}
          onRow={dim === "squad" ? undefined : (x) => onQuery(x.name)}
          detail={
            dim === "squad"
              ? (x) => (
                  <SquadMemberBreakdown
                    members={membersBySquad.get(x.id || "") || []}
                    metric={effectiveMetric}
                    emptyText={x.id === "(none)" ? "独立智能体未归属 Squad，不展示成员构成。" : "该小队暂无成员归属明细。"}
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
          rowActions={(x) => [{ label: "复制名称", value: x.name }, ...(x.id ? [{ label: "复制 ID", value: x.id }] : [])]}
          exportName={dimLabel}
          csv={csvNamed(costOnly)}
          csvHeaders={costOnly ? ["名称", "Token", "费用"] : undefined}
        />
        {costOnly ? (
          <p className="mt-2 text-caption text-muted-foreground">
            模型供应商维度仅统计用量，不重复计算耗时与运行数。
          </p>
        ) : null}
      </Card>
      <Card title={<Heading icon={Layers}>按运行</Heading>} extra={<span className="text-caption text-muted-foreground">按费用排序，最多 200 条</span>}>
        <PagedTable
          rows={tasks}
          cols={taskCols}
          rowActions={(x) => [{ label: "复制运行 ID", value: x.task_id }]}
          exportName="按运行"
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
        title={
          <button type="button" className="inline-flex items-center gap-1.5" onClick={() => setDetailParam(detail ? "0" : "1")}>
            {detail ? <ChevronDown className="size-4" /> : <ChevronRight className="size-4" />}
            <Heading icon={FileSpreadsheet}>每日明细</Heading>
          </button>
        }
        extra={<span className="text-caption text-muted-foreground">{fmtNum(dailyModels.length)} 行</span>}
      >
        {detail ? (
          <DailyModelTable rows={dailyModels} />
        ) : (
          <button type="button" className="text-caption text-primary hover:underline" onClick={() => setDetailParam("1")}>
            展开全部
          </button>
        )}
      </Card>
    </div>
  );
}

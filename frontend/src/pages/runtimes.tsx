// 运行时：执行智能体的本地 / 云端进程。列表给出状态与窗口内用量，
// 点开一行看这台机器在何时消耗、花在哪些智能体和模型上（对齐 Multica 运行时详情）。
import { axisTicks } from "../components/chart-style";
import { ChartLegend, ChartWindow } from "../components/chart-legend";
import { useState } from "react";
import { ChevronDown } from "lucide-react";
import { Bar, BarChart, CartesianGrid, Cell, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { t } from "../i18n";
import { getJSON } from "../lib/api";
import { fmtAxisDate, fmtHitRate, fmtNum, fmtTime, fmtUsd, foldWeekly } from "../lib/format";
import type { DaemonVersionTimeline, DailyModelUsage, DailyUsage, RuntimeDetail, RuntimeList, RuntimeRow, UsageReport } from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { useUrlParam } from "../lib/url-state";
import { BarList } from "../components/bars";
import { RateLimitBadge, RateLimitSection } from "../components/rate-limit";
import { Pill, Sub } from "../components/blocks";
import { RuntimeFleetKpis } from "../components/stats";
import {
  RuntimeAnalysisCard,
  type RuntimeAnalysisTab,
  type RuntimeVersionsView,
  type RuntimeVersionsWindow,
} from "../components/runtime-versions";
import { TableCard } from "../components/section";
import { Heading } from "../components/field";
import { Button } from "../components/button";
import { Heatmap } from "../components/heatmap";
import { PagedTable, type Col } from "../components/table";
import { Card, SearchBox, Kpi, KpiStrip, LoadingBar, Seg, Skeleton, ErrorState } from "../components/ui";
import type { PageProps, SearchProps } from "./page-props";

// 部署类型：后端按 runtime_mode 归一为 local / cloud_service / cloud，界面直接展示。
const DEPLOY_LABEL: Record<string, string> = { local: t("本地"), cloud_service: t("云服务"), cloud: t("云端") };
const RUNTIME_STATUS_VALUES: readonly string[] = ["", "online", "offline"];
const RUNTIME_DEPLOY_VALUES: readonly string[] = ["", "local", "cloud_service", "cloud"];
const RUNTIME_VERSION_VIEW_VALUES: readonly RuntimeVersionsView[] = ["daemon", "tool"];
const RUNTIME_VERSION_WINDOW_VALUES: readonly RuntimeVersionsWindow[] = ["7", "30"];
const RUNTIME_ANALYSIS_VALUES: readonly RuntimeAnalysisTab[] = ["version", "runtime"];

function deployOf(x: RuntimeRow) {
  return x.deploy || x.mode || "";
}

// 分摊榜默认只看前 10：一台机器可能挂几十个智能体，全铺开会把详情拉得很长。
const SPLIT_TOP = 10;

// 有运行没上报用量时，Token / 费用只是下限，前面加 ≥（与 Multica 同一写法）。
function floorText(text: string, withoutUsage: number) {
  return withoutUsage > 0 && text !== "—" ? `≥${text}` : text;
}

function runtimeCols(): Col<RuntimeRow>[] {
  return [
    {
      key: "name",
      label: t("运行时"),
      width: "22.1%",
      cell: (x) => (
        <div className="min-w-0">
          <div className="truncate font-medium" title={x.name}>
            {x.name}
          </div>
          {/* 设备、版本、所有者收进副行：单列显示比拆成三列更省宽度，也不影响识别 */}
          <Sub className="truncate">
            {[x.device, x.version ? `v${x.version}` : "", x.owner].filter(Boolean).join(" · ")}
          </Sub>
        </div>
      ),
    },
    {
      key: "workspace",
      label: t("工作区"),
      width: "10%",
      cell: (x) => <span className="whitespace-nowrap">{x.workspace}</span>,
    },
    {
      key: "deploy",
      label: t("部署"),
      width: "7.5%",
      // 只显示部署方式，供应商放 title：两者拼起来会撑宽这一列
      cell: (x) => (
        <span className="whitespace-nowrap" title={x.provider || undefined}>
          {DEPLOY_LABEL[deployOf(x)] || deployOf(x) || "—"}
        </span>
      ),
    },
    {
      key: "status",
      label: t("状态"),
      width: "8%",
      cell: (x) => (
        <div>
          <Pill on={x.status === "online"} onText={t("在线")} offText={t("离线")} />
          <RateLimitBadge rateLimits={x.rate_limits} provider={x.provider} />
        </div>
      ),
    },
    { key: "last_seen_at", label: t("最近上报"), width: "18%", sort: (x) => x.last_seen_at || "", cell: (x) => fmtTime(x.last_seen_at) },
    { key: "agent_count", label: t("智能体"), width: "8%", sort: (x) => x.agent_count, cell: (x) => fmtNum(x.agent_count), align: "right" },
    {
      key: "tasks",
      label: t("运行数"),
      width: "9%",
      sort: (x) => x.tasks,
      align: "right",
      cell: (x) => (
        <div>
          {fmtNum(x.tasks)}
          {x.failed_tasks ? <span className="block text-caption text-destructive">{t("失败 {n}", { n: fmtNum(x.failed_tasks) })}</span> : null}
          {x.tasks_without_usage ? (
            <span className="block text-caption text-muted-foreground">{t("未上报 {n}", { n: fmtNum(x.tasks_without_usage) })}</span>
          ) : null}
        </div>
      ),
    },
    {
      key: "total_tokens",
      label: "Token",
      width: "8.6%",
      sort: (x) => x.total_tokens,
      align: "right",
      cell: (x) => floorText(x.total_tokens ? fmtNum(x.total_tokens) : "—", x.tasks_without_usage),
    },
    {
      key: "cost_usd",
      label: t("费用"),
      width: "8.8%",
      sort: (x) => x.cost_usd,
      align: "right",
      cell: (x) => floorText(x.cost_usd ? fmtUsd(x.cost_usd) : "—", x.tasks_without_usage),
    },
  ];
}

export function RuntimesPage({ days, reload, noCache, query, onQuery }: PageProps & SearchProps) {
  const { data, error, loading, retry } = useLoad(`rt:${days}:${reload}:${noCache}`, (signal) =>
    getJSON<RuntimeList>("/api/runtimes", { days, refresh: noCache, signal }),
  );
  // 舰队分布与统计页同一份口径（供应商台数、缓存命中、耗时与按星期）。
  const usage = useLoad(`rt-fleet:${days}:${reload}:${noCache}`, (signal) =>
    getJSON<UsageReport>("/api/usage", { days, refresh: noCache, signal }),
  );
  // 版本分布固定看 30 天：升级进度要跨版本周期才看得出，跟着页面时间范围变
  // 会让趋势忽长忽短；取不到时只影响版本卡片，不把整页换成错误。
  const versions = useLoad(`rt-versions:${reload}:${noCache}`, (signal) =>
    getJSON<DaemonVersionTimeline>("/api/daemon-versions", { days: 30, refresh: noCache, signal }).catch(() => null),
  );
  // 搜索词受控：从全局搜索跳过来时，直接按名称过滤。
  const q = query;
  const [status, setStatus] = useUrlParam("status", "", RUNTIME_STATUS_VALUES);
  const [deploy, setDeploy] = useUrlParam("deploy", "", RUNTIME_DEPLOY_VALUES);
  // 版本卡的视图与图表窗口写进 URL，刷新和复制链接能复现同一视图；默认值不写进 URL。
  const [rvTab, setRvTab] = useUrlParam<RuntimeAnalysisTab>("rv_tab", "version", RUNTIME_ANALYSIS_VALUES);
  const [rvView, setRvView] = useUrlParam<RuntimeVersionsView>("rv_view", "daemon", RUNTIME_VERSION_VIEW_VALUES);
  const [rvWin, setRvWin] = useUrlParam<RuntimeVersionsWindow>("rv_win", "30", RUNTIME_VERSION_WINDOW_VALUES);
  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton />;

  const s = q.trim().toLowerCase();
  const items = (data.items || []).filter((x) => {
    if (status && x.status !== status) return false;
    if (deploy && deployOf(x) !== deploy) return false;
    return !s || [x.name, x.custom_diy_name, x.workspace, x.owner, x.provider, x.device, x.status, ...(x.shared_with_names || [])].join(" ").toLowerCase().includes(s);
  });
  const STATUS_FILTERS: Array<[string, string]> = [
    ["", t("全部")],
    ["online", t("在线")],
    ["offline", t("离线")],
  ];
  // 只列实际出现过的部署类型，避免自托管的「云端」永远显示 0。
  const DEPLOY_FILTERS: Array<[string, string]> = [
    ["", t("全部")],
    ...Array.from(new Set((data.items || []).map(deployOf)))
      .filter((v) => v)
      .map((v) => [v, DEPLOY_LABEL[v] || v] as [string, string]),
  ];
  const sum = data.summary;
  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <RuntimeFleetKpis
        total={sum.total}
        registrations={sum.registrations}
        online={sum.online}
        offline={sum.offline}
        local={sum.local}
        cloud={(sum.cloud || 0) + (sum.cloud_service || 0)}
        tail={<Kpi label={t("活跃运行时")} value={fmtNum(sum.active)} hint={t("近 {days} 天有运行", { days })} />}
      />
      <RuntimeAnalysisCard
        list={data}
        versions={versions.data}
        loading={versions.loading}
        usage={usage.data}
        days={days}
        analysis={rvTab}
        onAnalysisChange={setRvTab}
        view={rvView}
        onViewChange={setRvView}
        win={rvWin}
        onWinChange={setRvWin}
      />
      <TableCard
        title={<Heading>{t("运行时列表")}</Heading>}
        toolbar={
          <>
            <SearchBox
              value={q}
              onChange={onQuery}
              placeholder={t("搜索运行时 / 工作区 / 所有者 / 供应商 / 设备")}
              total={(data.items || []).length}
              shown={items.length}
            >
              <div className="flex items-center gap-2">
                <span className="text-caption text-muted-foreground">{t("状态")}</span>
                <Seg value={status} onChange={setStatus} options={STATUS_FILTERS} />
              </div>
              <div className="flex items-center gap-2">
                <span className="text-caption text-muted-foreground">{t("部署")}</span>
                <Seg value={deploy} onChange={setDeploy} options={DEPLOY_FILTERS} />
              </div>
            </SearchBox>
            {sum.registrations && sum.registrations > sum.total ? (
              <p className="text-caption text-muted-foreground">
                {t("同一台机器可在多个工作区分别登记：上方按机器合并计算（自定义运行时会按配置分别计算），下方列表仍保留每条登记（共 {n} 条）。", {
                  n: fmtNum(sum.registrations),
                })}
              </p>
            ) : null}
          </>
        }
      >
        <PagedTable
          rows={items}
          rowKey={(x) => x.id}
          cols={runtimeCols()}
          detail={(x) => <RuntimeDetailPanel id={x.id} days={days} />}
          rowActions={(x) => [{ label: t("复制运行时 ID"), value: x.id }, { label: t("复制名称"), value: x.name }]}
          exportName={t("运行时")}
          csv={(x) => [
            x.name,
            x.workspace,
            x.owner || "",
            x.provider,
            DEPLOY_LABEL[deployOf(x)] || deployOf(x),
            x.status,
            x.device || "",
            x.version || "",
            x.last_seen_at || "",
            x.tasks,
            x.failed_tasks,
            x.tasks_without_usage,
            x.total_tokens,
            x.cost_usd,
            x.run_seconds,
            x.custom_diy_name || "",
            x.max_concurrent_tasks || 0,
            (x.shared_with_names || []).join(" / "),
          ]}
        />
      </TableCard>
    </div>
  );
}

// 展开行才请求详情：不展开就不查，列表页的查询量与原来一样。
function RuntimeDetailPanel({ id, days }: { id: string; days: number }) {
  const { data, error, retry } = useLoad(`rtd:${id}:${days}`, (signal) => getJSON<RuntimeDetail>(`/api/runtimes/${id}`, { days, signal }));
  const [byDim, setByDim] = useState<"agent" | "model">("agent");
  const [showDaily, setShowDaily] = useState(false);
  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton cards={0} />;
  const agents = [...(data.by_agent || [])].sort((a, b) => b.cost_usd - a.cost_usd);
  const models = [...(data.by_model || [])].sort((a, b) => b.cost_usd - a.cost_usd);
  // 环比对齐 Multica 运行时详情：无箭头，上涨警示色、下降成功色、持平中性；上一窗口为 0 时不显示。
  const delta = data.prev_cost_usd > 0 ? Math.round(((data.cost_usd - data.prev_cost_usd) / data.prev_cost_usd) * 100) : null;
  const deltaHint =
    delta == null ? null : (
      <span className={delta > 0 ? "text-warning-strong" : delta < 0 ? "text-success" : undefined}>
        {t("{delta}% 对比上期", { delta: (delta > 0 ? "+" : "") + delta })}
      </span>
    );
  const inputTokens = (data.daily || []).reduce((n, d) => n + d.input_tokens, 0);
  const outputTokens = (data.daily || []).reduce((n, d) => n + d.output_tokens, 0);
  const cacheReadTokens = (data.daily || []).reduce((n, d) => n + d.cache_read_tokens, 0);
  const sharedNames = data.shared_with_names || [];
  const visibilityText =
    data.visibility === "public"
      ? t("公开")
      : data.visibility
        ? sharedNames.length > 0
          ? t("私有 · 共享给 {n} 人", { n: sharedNames.length })
          : t("私有")
        : "—";
  const concurrencyText =
    data.max_concurrent_tasks && data.max_concurrent_tasks > 0
      ? t("{max}（当前运行 {running}）", { max: data.max_concurrent_tasks, running: data.running_tasks })
      : t("不限");
  return (
    <div className="space-y-4">
      <KpiStrip cols={3}>
        <Kpi
          label={t("费用 · {days} 天", { days })}
          value={floorText(fmtUsd(data.cost_usd), data.tasks_without_usage)}
          hint={
            data.tasks_without_usage
              ? t("{n} 次运行未上报用量", { n: fmtNum(data.tasks_without_usage) })
              : delta == null
                ? t("按所选时间范围估算")
                : deltaHint
          }
        />
        <Kpi
          label={t("缓存节省 · {days} 天", { days })}
          value={fmtUsd(data.cache_savings_usd)}
          hint={t("命中率 {rate} · 读取 {tokens}", {
            rate: fmtHitRate(data.cache_hit_rate),
            tokens: fmtNum(cacheReadTokens),
          })}
        />
        <Kpi
          label={t("Token · {days} 天", { days })}
          value={floorText(fmtNum(data.total_tokens), data.tasks_without_usage)}
          hint={t("输入 {input} · 输出 {output}", {
            input: fmtNum(inputTokens),
            output: fmtNum(outputTokens),
          })}
        />
      </KpiStrip>
      <div className="flex flex-wrap items-center gap-x-5 gap-y-1 text-caption text-muted-foreground">
        <span title={sharedNames.length ? t("共享给：{names}", { names: sharedNames.join(t("、")) }) : undefined}>
          {t("访问范围：{scope}", { scope: visibilityText })}
        </span>
        <span title={t("运行时级并发上限；当前运行取已派发 / 运行中 / 等待本地目录的任务")}>
          {t("并发上限：{limit}", { limit: concurrencyText })}
        </span>
        {data.custom_diy_name ? (
          <span title={t("自定义名称去掉所有者前缀后的 显示名")}>
            {t("自定义名：{name}", { name: data.custom_diy_name })}
          </span>
        ) : null}
      </div>
      <RateLimitSection rateLimits={data.rate_limits} provider={data.provider} />
      <Card title={<Heading>{t("时间分布")}</Heading>}>
        <RuntimeChart daily={data.daily || []} hours={data.by_hour || []} heat={data.heatmap || []} days={days} />
      </Card>
      {/* 按智能体 / 按模型是同一个问题的两种切法，上游用单卡片 + 切换器；
          铺成两张并列卡片会让「共 N 个」这类计数失去可比性。 */}
      <Card
        title={<Heading>{byDim === "agent" ? t("按智能体统计") : t("按模型统计")}</Heading>}
        extra={
          <div className="flex items-center gap-3">
            <span className="text-caption text-muted-foreground">
              {byDim === "agent"
                ? t("{n} 个智能体使用", { n: fmtNum(agents.length) })
                : t("{n} 个模型", { n: fmtNum(models.length) })}
            </span>
            <Seg
              value={byDim}
              onChange={setByDim}
              options={[
                ["agent", t("按智能体")],
                ["model", t("按模型")],
              ]}
            />
          </div>
        }
      >
        <BarList
          items={(byDim === "agent" ? agents : models).map((x, i) => ({
            key: x.id || x.name,
            label: x.name,
            value: x.cost_usd,
            text: `${fmtNum(x.total_tokens)} · ${fmtUsd(x.cost_usd)}`,
            rank: i + 1,
          }))}
          top={SPLIT_TOP}
        />
      </Card>
      {/* 每日明细表默认收起：8 列 × 每天每模型一行，展开后占满整屏，
          常态下只需要趋势图与分摊榜。上游用折叠 + max-h-64 内滚，这里用折叠 + 分页——
          分页让长表可以跳页，内滚只能一直往下滚。 */}
      {(data.daily_models || []).length ? (
        <Card
          title={<Heading>{t("每日明细表")}</Heading>}
          extra={
            <div className="flex items-center gap-2">
              <span className="text-caption text-muted-foreground">
                {t("{n} 行", { n: fmtNum((data.daily_models || []).length) })}
              </span>
              <Button
                variant="outline"
                size="md"
                aria-expanded={showDaily}
                onClick={() => setShowDaily((v) => !v)}
              >
                {showDaily ? t("收起明细") : t("展开明细")}
                <ChevronDown className={showDaily ? "size-3.5 rotate-180 transition-transform" : "size-3.5 transition-transform"} />
              </Button>
            </div>
          }
        >
          {showDaily ? <DailyModelTable rows={data.daily_models || []} /> : null}
        </Card>
      ) : null}
    </div>
  );
}

// 每日明细表：日期 × 模型。列与上游 DailyBreakdownTable 对齐（6 列），
// 另加 Token 合计与费用两列——上游没有这两列，但同页 KPI 给了费用，
// 明细里看不到单日花费会逼着读者自己去加。
function DailyModelTable({ rows }: { rows: DailyModelUsage[] }) {
  const cols: Col<DailyModelUsage>[] = [
    { key: "date", label: t("日期"), sort: (x) => x.date, cell: (x) => x.date },
    { key: "model", label: t("模型"), cell: (x) => x.model },
    { key: "input_tokens", label: t("输入 Token"), sort: (x) => x.input_tokens, cell: (x) => fmtNum(x.input_tokens), align: "right" },
    { key: "output_tokens", label: t("输出 Token"), sort: (x) => x.output_tokens, cell: (x) => fmtNum(x.output_tokens), align: "right" },
    { key: "cache_read_tokens", label: t("缓存读取 Token"), sort: (x) => x.cache_read_tokens, cell: (x) => fmtNum(x.cache_read_tokens), align: "right" },
    { key: "cache_write_tokens", label: t("缓存写入 Token"), sort: (x) => x.cache_write_tokens, cell: (x) => fmtNum(x.cache_write_tokens), align: "right" },
    { key: "total_tokens", label: "Token", sort: (x) => x.total_tokens, cell: (x) => fmtNum(x.total_tokens), align: "right" },
    { key: "cost_usd", label: t("费用"), sort: (x) => x.cost_usd, cell: (x) => fmtUsd(x.cost_usd), align: "right" },
  ];
  return <PagedTable rows={rows} cols={cols} exportName={t("运行时每日明细")} csv={(x) => [x.date, x.model, x.input_tokens, x.output_tokens, x.cache_read_tokens, x.cache_write_tokens, x.total_tokens, x.cost_usd]} />;
}

type ChartMetric = "cost" | "tokens";

const SEGMENTS: Record<ChartMetric, { key: keyof DailyUsage; label: string; color: string }[]> = {
  tokens: [
    { key: "input_tokens", label: t("输入"), color: "var(--chart-1)" },
    { key: "output_tokens", label: t("输出"), color: "var(--chart-2)" },
    { key: "cache_read_tokens", label: t("缓存读取"), color: "var(--chart-4)" },
    { key: "cache_write_tokens", label: t("缓存写入"), color: "var(--chart-3)" },
  ],
  cost: [
    { key: "cost_input_usd", label: t("输入"), color: "var(--chart-1)" },
    { key: "cost_output_usd", label: t("输出"), color: "var(--chart-2)" },
    { key: "cost_cache_read_usd", label: t("缓存读取"), color: "var(--chart-4)" },
    { key: "cost_cache_write_usd", label: t("缓存写入"), color: "var(--chart-3)" },
  ],
};

function fmtChart(v: number, metric: ChartMetric) {
  return metric === "cost" ? fmtUsd(v) : fmtNum(v);
}

// 粒度合法性：范围决定可用粒度，粒度永不反向改范围（上游 dashboard-shared.tsx
// 的 dimsForDays，注释记录了 MUL-5759 的修复）。7d 只有按天（按周只有一根柱），
// 180d / 365d 只有按周（按天几百根柱挤成一片）。当前范围只允许一个粒度时整个控件不渲染，
// 避免出现无法操作的空切换。
function allowedDims(days: number): ("daily" | "weekly")[] {
  if (days <= 7) return ["daily"];
  if (days >= 180) return ["weekly"];
  return ["daily", "weekly"];
}

function RuntimeChart({ daily, hours, heat, days }: { daily: DailyUsage[]; hours: RuntimeDetail["by_hour"]; heat: RuntimeDetail["heatmap"]; days: number }) {
  // 与上游运行时详情对齐的视图：指标（费用 / Token）、粒度（按小时 / 按天 / 按周）、热力图独立按钮。
  // 热力图打开时前两者隐藏——它固定 26 周、不受时间范围影响，与粒度不是一个维度。
  const dims = allowedDims(days);
  const [dim, setDim] = useState<"hour" | "daily" | "weekly">("daily");
  const [metric, setMetric] = useState<ChartMetric>("cost");
  const [showHeat, setShowHeat] = useState(false);
  // 按小时始终可选；按天 / 按周受时间范围约束，切换范围导致当前粒度不可用时回落到可用项。
  const grainOptions: Array<["hour" | "daily" | "weekly", string]> = [
    ["hour", t("按小时")],
    ...dims.map((d) => [d, d === "daily" ? t("按天") : t("按周")] as ["daily" | "weekly", string]),
  ];
  const effectiveDim = grainOptions.some(([key]) => key === dim) ? dim : dims[0];
  type ChartRow = { date: string; label: string; days_covered?: number; [key: string]: number | string | undefined };
  const hourlyRows: ChartRow[] = [...hours]
    .sort((a, b) => a.hour - b.hour)
    .map((h) => ({
      input_tokens: h.input_tokens,
      output_tokens: h.output_tokens,
      cache_read_tokens: h.cache_read_tokens,
      cache_write_tokens: h.cache_write_tokens,
      cost_input_usd: h.cost_input_usd,
      cost_output_usd: h.cost_output_usd,
      cost_cache_read_usd: h.cost_cache_read_usd,
      cost_cache_write_usd: h.cost_cache_write_usd,
      date: String(h.hour).padStart(2, "0"),
      label: t("{hour}时", { hour: h.hour }),
    }));
  const dailyRows: ChartRow[] = (effectiveDim === "weekly" ? foldWeekly(daily) : daily).map((d) => ({
    input_tokens: d.input_tokens,
    output_tokens: d.output_tokens,
    cache_read_tokens: d.cache_read_tokens,
    cache_write_tokens: d.cache_write_tokens,
    cost_input_usd: d.cost_input_usd,
    cost_output_usd: d.cost_output_usd,
    cost_cache_read_usd: d.cost_cache_read_usd,
    cost_cache_write_usd: d.cost_cache_write_usd,
    date: d.date,
    label: fmtAxisDate(d.date),
    days_covered: d.days_covered,
  }));
  const rows = effectiveDim === "hour" ? hourlyRows : dailyRows;
  const xTicks = effectiveDim === "hour" ? rows.filter((r) => Number(r.date) % 3 === 0).map((r) => r.label) : axisTicks(rows.map((r) => r.label));
  const segments = SEGMENTS[metric];
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        {showHeat ? null : (
          <>
            <Seg
              value={metric}
              onChange={setMetric}
              options={[
                ["cost", t("费用")],
                ["tokens", "Token"],
              ]}
            />
            <Seg
              value={effectiveDim}
              onChange={setDim}
              options={grainOptions}
            />
          </>
        )}
        <Button variant={showHeat ? "primary" : "outline"} size="md" aria-pressed={showHeat} onClick={() => setShowHeat((v) => !v)}>
          {t("热力图")}
        </Button>
        <span className="ml-auto">
          <ChartWindow>{showHeat ? t("固定近 26 周") : t("近 {days} 天", { days })}</ChartWindow>
        </span>
      </div>
      {showHeat ? (
        <>
          <p className="text-caption text-muted-foreground">{t("固定展示近 26 周每日费用，不随页头时间范围变化")}</p>
          <Heatmap cells={heat} />
        </>
      ) : (
        <>
          <div className="h-56">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={rows} margin={{ left: 0, right: 8, top: 8, bottom: 0 }}>
                <CartesianGrid vertical={false} stroke="var(--border)" />
                <XAxis dataKey="label" tickLine={false} axisLine={false} tickMargin={8} ticks={xTicks} interval={0} />
                <YAxis tickLine={false} axisLine={false} width={56} tickFormatter={(v: number) => fmtChart(v, metric)} />
                <Tooltip
                  cursor={{ fill: "var(--muted)" }}
                  content={({ payload, label }) => {
                    const row = payload?.[0]?.payload as (typeof rows)[number] | undefined;
                    if (!row) return null;
                    return (
                      <div className="rounded-lg border border-surface-border bg-popover px-3 py-2 text-caption shadow-[var(--floating-shadow)]">
                        <div className="mb-1 font-medium">
                          {label}
                          {/* 未满周要说明：这一周只统计了 N 天，不能和满周直接比高度。 */}
                          {row.days_covered && row.days_covered < 7 ? t("（未满 · 已过 {days} / 7 天）", { days: row.days_covered }) : ""}
                        </div>
                        {segments.map((s) => (
                          <div key={s.key} className="flex items-center gap-1.5">
                            <span className="size-2 rounded-sm" style={{ background: s.color }} />
                            {s.label} {fmtChart(Number(row[s.key] || 0), metric)}
                          </div>
                        ))}
                      </div>
                    );
                  }}
                />
                {segments.map((s, i) => (
                  <Bar
                    key={s.key}
                    dataKey={s.key}
                    stackId="runtime"
                    fill={s.color}
                    radius={segments.length === 1 ? [4, 4, 4, 4] : i === 0 ? [0, 0, 4, 4] : i === segments.length - 1 ? [4, 4, 0, 0] : [0, 0, 0, 0]}
                  >
                    {/* 未满周画成半透明：这一周只统计了 N 天，高度不能和满周直接比。
                        tooltip 里另有文字标注。 */}
                    {rows.map((r) => (
                      <Cell key={r.date} fill={s.color} fillOpacity={r.days_covered && r.days_covered < 7 ? 0.5 : 1} />
                    ))}
                  </Bar>
                ))}
              </BarChart>
            </ResponsiveContainer>
          </div>
          {segments.length > 1 ? (
            <ChartLegend items={segments.map((s) => ({ key: s.key, label: s.label, color: s.color }))} />
          ) : null}
        </>
      )}
    </div>
  );
}

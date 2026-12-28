// 智能体运营档案：列表看归属、窗口运行/费用与绑定摘要，点击行在弹窗里查看完整档案。
import { useMemo, useState, type ReactNode } from "react";
import { getLocale, t } from "../i18n";
import { getJSON } from "../lib/api";
import { fmtNum, fmtTime, fmtUsd } from "../lib/format";
import {
  AGENT_VIEW_VALUES,
  agentTotals,
  filterAgents,
  fmtAgentCost,
  fmtAgentTokens,
  fmtShortTime,
  fmtSingleSuccessCost,
  fmtSuccessRate,
  type AgentView,
} from "../lib/agent-profile";
import type { AgentRow } from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { useUrlParam } from "../lib/url-state";
import { Button } from "../components/button";
import { Collapsible, Pill, StatusPill, Sub } from "../components/blocks";
import { Modal } from "../components/console";
import { Heading } from "../components/field";
import { MiniMetric as Metric } from "../components/summary";
import { TableCard } from "../components/section";
import { PagedTable, type Col } from "../components/table";
import { ErrorState, Kpi, KpiStrip, LoadingBar, SearchBox, Seg, Skeleton } from "../components/ui";
import type { PageProps, SearchProps } from "./page-props";

// 与运行时页同一套中文部署类型，避免表格副文案里冒出 local / cloud。
const LIST_SEP = getLocale() === "en" ? ", " : "、";
const MODE_LABEL: Record<string, string> = { local: t("本地"), cloud: t("云端") };

const VIEW_OPTIONS: Array<[AgentView, string]> = [
  ["all", t("全部")],
  ["active", t("有运行")],
  ["failed", t("有失败")],
  ["idle", t("无运行")],
];

const CSV_HEADERS = [
  t("名称"),
  t("显示名"),
  t("所有者"),
  t("账号标识"),
  t("工作区"),
  t("模型"),
  t("来源模板"),
  t("所属小队"),
  t("运行时"),
  t("模型供应商"),
  t("部署类型"),
  t("运行时状态"),
  t("最近上报"),
  t("最近运行"),
  t("时间范围内运行"),
  t("完成"),
  t("失败"),
  t("取消"),
  t("成功率"),
  t("未上报用量的运行数"),
  "Token",
  t("费用"),
  t("单次成功成本"),
  t("技能"),
  "MCP",
  t("标签"),
];

function ownerText(a: AgentRow): string {
  return [a.owner_name, a.owner_oa_account].filter(Boolean).join(" · ");
}

function runtimeText(a: AgentRow): string {
  const mode = MODE_LABEL[a.runtime_mode || ""] || a.runtime_mode || "";
  return Array.from(new Set([a.runtime_name || mode || "—", a.runtime_provider, mode].filter(Boolean))).join(" · ");
}

function runSummary(a: AgentRow): string {
  if (a.tasks <= 0) return t("无运行");
  if (a.completed_tasks + a.failed_tasks <= 0) return t("取消 {n}", { n: fmtNum(a.cancelled_tasks) });
  const parts = [t("成功 {rate}", { rate: fmtSuccessRate(a) })];
  if (a.failed_tasks > 0) parts.push(t("失败 {n}", { n: fmtNum(a.failed_tasks) }));
  return parts.join(" · ");
}

function tokenText(a: AgentRow): string {
  const text = fmtAgentTokens(a);
  return text === "—" ? "—" : text + " Token";
}

function statusText(a: AgentRow): string {
  return a.runtime_status === "online" ? t("在线") : t("离线");
}

function BindingSummary({ agent }: { agent: AgentRow }) {
  const skills = agent.skills || [];
  const mcp = agent.mcp_servers || [];
  const squads = agent.squads || [];
  const summary = [skills.length ? t("技能 {n}", { n: skills.length }) : "", mcp.length ? `MCP ${mcp.length}` : ""].filter(Boolean);
  const sub = [
    squads.length ? t("小队 {names}", { names: squads.join(LIST_SEP) }) : "",
    agent.template_name ? t("模板 {name}", { name: agent.template_name }) : "",
  ]
    .filter(Boolean)
    .join(" · ");
  return (
    <div className="min-w-0">
      <div className={summary.length ? "" : "text-muted-foreground"}>{summary.length ? summary.join(" · ") : "—"}</div>
      {sub ? <Sub className="truncate">{sub}</Sub> : null}
    </div>
  );
}

function ChipList({ items }: { items: string[] }) {
  return (
    <span className="flex flex-wrap gap-1">
      {items.map((item) => (
        <StatusPill key={item} tone="muted">
          {item}
        </StatusPill>
      ))}
    </span>
  );
}

function Field({ label, value, muted }: { label: string; value: ReactNode; muted?: boolean }) {
  return (
    <div className="min-w-0">
      <dt className="text-caption text-muted-foreground">{label}</dt>
      <dd className={`mt-0.5 break-words ${muted ? "text-muted-foreground" : "text-foreground"}`}>{value}</dd>
    </div>
  );
}

function AgentProfileModal({
  agent,
  days,
  onClose,
  onNavigate,
}: {
  agent: AgentRow;
  days: number;
  onClose: () => void;
  onNavigate: PageProps["onNavigate"];
}) {
  const owner = ownerText(agent);
  const skills = agent.skills || [];
  const mcp = agent.mcp_servers || [];
  const squads = agent.squads || [];
  const labels = agent.labels || [];
  return (
    <Modal
      wide
      title={agent.name}
      description={
        <span className="inline-flex flex-wrap items-center gap-x-2 gap-y-1">
          <Pill on={agent.runtime_status === "online"} onText={t("在线")} offText={t("离线")} />
          <span>{agent.workspace}</span>
          <span>·</span>
          <span>{owner ? t("所有者 {owner}", { owner }) : t("未设置所有者")}</span>
        </span>
      }
      onClose={onClose}
      footer={
        <>
          <Button variant="outline" size="md" onClick={onClose}>
            {t("关闭")}
          </Button>
          <Button variant="outline" size="md" onClick={() => onNavigate("runs", agent.name)}>
            {t("查看运行记录")}
          </Button>
          <Button variant="primary" size="md" onClick={() => onNavigate("stats", agent.name, "usage", { dim: "agent" })}>
            {t("查看用量明细")}
          </Button>
        </>
      }
    >
      <div className="space-y-5">
        <section>
          <h3 className="mb-2 text-label font-medium text-foreground">{t("概览（近 {days} 天）", { days })}</h3>
          <div className="grid grid-cols-2 gap-x-4 gap-y-3 sm:grid-cols-3">
            <Metric
              label={t("时间范围内运行")}
              value={fmtNum(agent.tasks)}
              sub={t("完成 {completed} · 失败 {failed} · 取消 {cancelled}", {
                completed: fmtNum(agent.completed_tasks),
                failed: fmtNum(agent.failed_tasks),
                cancelled: fmtNum(agent.cancelled_tasks),
              })}
            />
            <Metric label={t("成功率")} value={fmtSuccessRate(agent)} sub={t("完成 ÷（完成 + 失败）")} />
            <Metric label={t("费用")} value={fmtAgentCost(agent)} sub={t("按价目估算")} />
            <Metric label={t("单次成功成本")} value={fmtSingleSuccessCost(agent)} sub={t("费用 ÷ 完成数")} />
            <Metric label="Token" value={fmtAgentTokens(agent)} sub={t("输入 + 输出 + 缓存")} />
            <Metric label={t("最近运行")} value={fmtTime(agent.last_run_at)} />
          </div>
          {agent.tasks_without_usage > 0 ? (
            <p className="mt-3 text-caption text-muted-foreground">
              {t("有 {n} 次已结束运行未上报用量，Token 与费用实际会更高。", { n: fmtNum(agent.tasks_without_usage) })}
            </p>
          ) : null}
        </section>

        <section>
          <h3 className="mb-2 text-label font-medium text-foreground">{t("配置与归属")}</h3>
          <dl className="grid gap-x-6 gap-y-3 text-caption sm:grid-cols-2">
            <Field label={t("所有者")} value={owner || t("未设置")} muted={!owner} />
            <Field label={t("工作区")} value={agent.workspace} />
            <Field label={t("模型")} value={agent.model || t("运行时默认")} muted={!agent.model} />
            <Field label={t("运行时")} value={runtimeText(agent)} />
            <Field label={t("最近上报")} value={fmtTime(agent.last_seen_at)} />
            <Field label={t("来源模板")} value={agent.template_name || "—"} muted={!agent.template_name} />
            <Field
              label={t("所属小队")}
              value={squads.length ? <ChipList items={squads} /> : t("未加入小队")}
              muted={!squads.length}
            />
            <Field label={t("标签")} value={labels.length ? <ChipList items={labels} /> : "—"} muted={!labels.length} />
          </dl>
        </section>

        <section>
          <h3 className="mb-2 text-label font-medium text-foreground">{t("绑定资产")}</h3>
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <div className="mb-1 text-caption text-muted-foreground">{t("技能（{n}）", { n: skills.length })}</div>
              {skills.length ? (
                <ChipList items={skills} />
              ) : (
                <span className="text-caption text-muted-foreground">{t("未绑定技能")}</span>
              )}
            </div>
            <div>
              <div className="mb-1 text-caption text-muted-foreground">{t("MCP（{n}）", { n: mcp.length })}</div>
              {mcp.length ? (
                <ChipList items={mcp} />
              ) : (
                <span className="text-caption text-muted-foreground">{t("未绑定 MCP")}</span>
              )}
            </div>
          </div>
          <p className="mt-2 text-caption text-muted-foreground">{t("仅列出已启用的绑定。")}</p>
        </section>
      </div>
    </Modal>
  );
}

export function AgentsPage({ days, reload, noCache, onNavigate, query, onQuery }: PageProps & SearchProps) {
  const { data, error, loading, retry } = useLoad(`ag:${days}:${reload}:${noCache}`, (signal) =>
    getJSON<{ items: AgentRow[] }>("/api/agents", { days, refresh: noCache, signal }),
  );
  // 搜索词受控：从全局搜索跳过来时，直接按名称过滤。
  const q = query;
  const [label, setLabel] = useUrlParam<string>("label", "");
  const [view, setView] = useUrlParam<AgentView>("view", "all", AGENT_VIEW_VALUES);
  const [selected, setSelected] = useState<AgentRow | null>(null);
  const items = useMemo(() => data?.items || [], [data]);
  const labels = useMemo(() => Array.from(new Set(items.flatMap((a) => a.labels || []))).sort(), [items]);
  const filtered = useMemo(() => filterAgents(items, { q, label, view }), [items, q, label, view]);
  const totals = useMemo(() => agentTotals(items), [items]);
  // 弹窗跟随最新一次加载的数据，避免切换时间窗口后仍显示旧指标。
  const current = selected ? items.find((a) => a.id === selected.id) || selected : null;

  const cols: Col<AgentRow>[] = [
    {
      key: "name",
      label: t("智能体"),
      width: "19%",
      sort: (a) => a.name,
      cell: (a) => {
        const owner = a.owner_name || a.owner_oa_account || "";
        return (
          <div className="min-w-0">
            <div className="truncate font-medium" title={a.diy_name ? t("{name}（显示名：{diy}）", { name: a.name, diy: a.diy_name }) : a.name}>
              {a.name}
            </div>
            <Sub className="truncate">{owner ? t("所有者 {owner}", { owner }) : t("未设置所有者")}</Sub>
          </div>
        );
      },
    },
    {
      key: "workspace",
      label: t("工作区"),
      width: "9%",
      sort: (a) => a.workspace,
      cell: (a) => <span className="block truncate">{a.workspace}</span>,
    },
    {
      key: "model",
      label: t("模型 / 运行时"),
      width: "17%",
      sort: (a) => a.model || a.runtime_name || "",
      hint: t("模型为空时由运行时默认决定，这一列显示运行时名称。"),
      cell: (a) => {
        const runtime = a.runtime_name || MODE_LABEL[a.runtime_mode || ""] || "—";
        return (
          <div className="min-w-0">
            <div className="truncate">{a.model || runtime}</div>
            <Sub className="truncate">
              {a.model ? runtime : t("运行时默认")}
            </Sub>
          </div>
        );
      },
    },
    {
      key: "runtime_status",
      label: t("状态"),
      width: "14%",
      sort: (a) => (a.runtime_status === "online" ? 1 : 0),
      hint: t("在线状态与最近上报时间来自运行时。"),
      cell: (a) => (
        <div>
          <Pill on={a.runtime_status === "online"} onText={t("在线")} offText={t("离线")} />
          <Sub className="truncate">{fmtShortTime(a.last_seen_at)}</Sub>
        </div>
      ),
    },
    {
      key: "tasks",
      label: t("时间范围内运行"),
      width: "17%",
      sort: (a) => a.tasks,
      align: "right",
      hint: t("只统计已开始的运行（完成 / 失败 / 取消）；成功率 = 完成 ÷（完成 + 失败），不含主动取消。已归档智能体不在本页，但仍保留在统计页按智能体明细；错误页失败数含未启动即失败的运行。"),
      cell: (a) => (
        <div>
          <div>{fmtNum(a.tasks)}</div>
          <Sub className="truncate">{runSummary(a)}</Sub>
        </div>
      ),
    },
    {
      key: "cost_usd",
      label: t("费用"),
      width: "12%",
      sort: (a) => a.cost_usd,
      align: "right",
      hint: t("费用按价目估算；有运行未上报用量时，数字前加 ≥，实际会更高。"),
      cell: (a) => (
        <div>
          <div>{fmtAgentCost(a)}</div>
          <Sub>{tokenText(a)}</Sub>
        </div>
      ),
    },
    {
      key: "bindings",
      label: t("绑定"),
      width: "12%",
      sort: (a) => (a.skills?.length || 0) + (a.mcp_servers?.length || 0),
      hint: t("只统计已启用的技能与 MCP 绑定；副文案是所属小队与来源模板。"),
      cell: (a) => <BindingSummary agent={a} />,
    },
  ];

  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton />;

  const hasUsageTotals = totals.tokens > 0 || totals.cost > 0;
  const costValue = !hasUsageTotals ? "—" : (totals.withoutUsage > 0 ? "≥" : "") + fmtUsd(totals.cost);
  const costHint = !hasUsageTotals
    ? totals.withoutUsage > 0
      ? t("{n} 次运行未上报用量", { n: fmtNum(totals.withoutUsage) })
      : t("所选时间范围内没有用量记录")
    : totals.withoutUsage > 0
      ? t("{tokens} Token · {n} 次未上报用量", { tokens: fmtNum(totals.tokens), n: fmtNum(totals.withoutUsage) })
      : `${fmtNum(totals.tokens)} Token`;

  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <KpiStrip>
        <Kpi label={t("智能体")} value={fmtNum(totals.total)} hint={t("在线 {online} · 离线 {offline}", { online: fmtNum(totals.online), offline: fmtNum(totals.offline) })} />
        <Kpi label={t("时间范围内有运行")} value={fmtNum(totals.active)} hint={t("运行 {n} 次", { n: fmtNum(totals.tasks) })} />
        <Kpi label={t("有失败")} value={fmtNum(totals.failedAgents)} hint={t("失败 {n} 次", { n: fmtNum(totals.failed) })} />
        <Kpi label={t("时间范围内费用")} value={costValue} hint={costHint} />
      </KpiStrip>
      <TableCard
        title={<Heading>{t("智能体列表")}</Heading>}
        toolbar={
          <SearchBox
            value={q}
            onChange={onQuery}
            placeholder={t("搜索智能体 / 所有者 / 工作区 / 标签")}
            total={items.length}
            shown={filtered.length}
          >
              <Seg<AgentView> value={view} options={VIEW_OPTIONS} onChange={setView} />
              {labels.length ? (
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-caption text-muted-foreground">{t("标签")}</span>
                  <Collapsible items={labels}>
                    {(shown) => (
                      <>
                        <button
                          type="button"
                          className={`h-8 rounded-md px-3 text-label ${!label ? "bg-primary text-primary-foreground" : "bg-muted text-muted-foreground hover:text-foreground"}`}
                          onClick={() => setLabel("")}
                        >
                          {t("全部")}
                        </button>
                        {shown.map((l) => (
                          <button
                            key={l}
                            type="button"
                            className={`h-8 rounded-md px-3 text-label ${label === l ? "bg-primary text-primary-foreground" : "bg-muted text-muted-foreground hover:text-foreground"}`}
                            onClick={() => setLabel(l)}
                          >
                            {l}
                          </button>
                        ))}
                      </>
                    )}
                  </Collapsible>
                </div>
              ) : null}
          </SearchBox>
        }
      >
        <PagedTable
          rows={filtered}
          cols={cols}
          rowKey={(a) => a.id}
          onRow={(a) => setSelected(a)}
          rowActions={(a) => [
            { label: t("复制智能体 ID"), value: a.id },
            { label: t("复制名称"), value: a.name },
          ]}
          exportName={t("智能体")}
          csvHeaders={CSV_HEADERS}
          csv={(a) => [
            a.name,
            a.diy_name || "",
            a.owner_name || "",
            a.owner_oa_account || "",
            a.workspace,
            a.model || "",
            a.template_name || "",
            (a.squads || []).join(" / "),
            a.runtime_name,
            a.runtime_provider,
            MODE_LABEL[a.runtime_mode || ""] || a.runtime_mode || "",
            statusText(a),
            a.last_seen_at || "",
            a.last_run_at || "",
            a.tasks,
            a.completed_tasks,
            a.failed_tasks,
            a.cancelled_tasks,
            fmtSuccessRate(a),
            a.tasks_without_usage,
            fmtAgentTokens(a),
            fmtAgentCost(a),
            fmtSingleSuccessCost(a),
            (a.skills || []).join(" / "),
            (a.mcp_servers || []).join(" / "),
            (a.labels || []).join(" / "),
          ]}
        />
      </TableCard>
      {current ? (
        <AgentProfileModal agent={current} days={days} onClose={() => setSelected(null)} onNavigate={onNavigate} />
      ) : null}
    </div>
  );
}

import { fmtNum, fmtTime, fmtUsd } from "./format";
import type { AgentRow } from "./types";

/** 列表列宽有限：心跳只到分钟，完整时间留在弹窗里。 */
export function fmtShortTime(v?: string | null): string {
  const full = fmtTime(v);
  if (full === "—") return full;
  return full.replace(/:\d{2}$/, "");
}

/** 智能体列表的快捷视图筛选。 */
export type AgentView = "all" | "active" | "failed" | "idle";
export const AGENT_VIEW_VALUES: readonly AgentView[] = ["all", "active", "failed", "idle"];

/** 成功率分母只算完成 + 失败，不含主动取消（与错误页口径一致）。 */
export function successRate(a: Pick<AgentRow, "completed_tasks" | "failed_tasks">): number | null {
  const denom = a.completed_tasks + a.failed_tasks;
  if (denom <= 0) return null;
  return a.completed_tasks / denom;
}

export function fmtSuccessRate(a: Pick<AgentRow, "completed_tasks" | "failed_tasks">): string {
  const rate = successRate(a);
  if (rate === null) return "—";
  const pct = rate * 100;
  return `${pct >= 10 || pct === 0 ? Math.round(pct) : pct.toFixed(1)}%`;
}

/** 窗口内是否上报过用量：没有 Token 也没有费用时，计量值显示「—」而不是 $0.00。 */
export function hasUsage(a: Pick<AgentRow, "total_tokens" | "cost_usd">): boolean {
  return a.total_tokens > 0 || a.cost_usd > 0;
}

/** 有运行未上报用量时，Token / 费用只是下限，沿用 Multica 的 ≥ 写法。 */
export function usageFloor(a: Pick<AgentRow, "tasks_without_usage">, text: string): string {
  return a.tasks_without_usage > 0 && text !== "—" ? "≥" + text : text;
}

export function fmtAgentTokens(a: Pick<AgentRow, "total_tokens" | "cost_usd" | "tasks_without_usage">): string {
  if (!hasUsage(a)) return "—";
  return usageFloor(a, fmtNum(a.total_tokens));
}

export function fmtAgentCost(a: Pick<AgentRow, "total_tokens" | "cost_usd" | "tasks_without_usage">): string {
  if (!hasUsage(a)) return "—";
  return usageFloor(a, fmtUsd(a.cost_usd));
}

/** 单次成功成本 = 费用 ÷ 完成数；没有完成运行或没有用量时给「—」。 */
export function singleSuccessCost(a: Pick<AgentRow, "cost_usd" | "completed_tasks">): number | null {
  if (a.completed_tasks <= 0) return null;
  return a.cost_usd / a.completed_tasks;
}

export function fmtSingleSuccessCost(
  a: Pick<AgentRow, "cost_usd" | "completed_tasks" | "total_tokens" | "tasks_without_usage">,
): string {
  if (!hasUsage(a)) return "—";
  const cost = singleSuccessCost(a);
  if (cost === null) return "—";
  return usageFloor(a, fmtUsd(cost));
}

/** 搜索匹配：名称、所有者、工作区、模型、运行时、标签、小队与绑定资产。 */
export function matchesAgentQuery(a: AgentRow, raw: string): boolean {
  const s = raw.trim().toLowerCase();
  if (!s) return true;
  return [
    a.name,
    a.diy_name,
    a.owner_name,
    a.owner_oa_account,
    a.workspace,
    a.model,
    a.runtime_name,
    a.runtime_provider,
    a.runtime_status,
    a.template_name,
    ...(a.labels || []),
    ...(a.squads || []),
    ...(a.skills || []),
    ...(a.mcp_servers || []),
  ]
    .filter(Boolean)
    .join(" ")
    .toLowerCase()
    .includes(s);
}

export function filterAgents(items: AgentRow[], opts: { q?: string; label?: string; view?: AgentView }): AgentRow[] {
  const label = opts.label || "";
  const view = opts.view || "all";
  return items.filter((a) => {
    if (label && !(a.labels || []).includes(label)) return false;
    if (view === "active" && !a.active) return false;
    if (view === "failed" && a.failed_tasks <= 0) return false;
    if (view === "idle" && a.active) return false;
    return matchesAgentQuery(a, opts.q || "");
  });
}

/** 列表顶部 KPI：按全量数据汇总，不受搜索与筛选影响。 */
export function agentTotals(items: AgentRow[]) {
  let online = 0;
  let active = 0;
  let failedAgents = 0;
  let tasks = 0;
  let failed = 0;
  let cost = 0;
  let tokens = 0;
  let withoutUsage = 0;
  for (const a of items) {
    if (a.runtime_status === "online") online += 1;
    if (a.active) active += 1;
    if (a.failed_tasks > 0) failedAgents += 1;
    tasks += a.tasks || 0;
    failed += a.failed_tasks || 0;
    cost += a.cost_usd || 0;
    tokens += a.total_tokens || 0;
    withoutUsage += a.tasks_without_usage || 0;
  }
  return {
    total: items.length,
    online,
    offline: items.length - online,
    active,
    failedAgents,
    tasks,
    failed,
    cost,
    tokens,
    withoutUsage,
  };
}

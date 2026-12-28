// 运行记录弹窗的费用走势数据：按开始时间升序排列，累计值逐次累加。
import { getLocale, t } from "../i18n";
import type { TaskRun } from "./types";

export type RunCostModel = { model: string; cost: number };

export type RunCostPoint = {
  id: string;
  label: string;
  started_at: string;
  status: string;
  agent: string;
  input: number;
  output: number;
  cache_read: number;
  cache_write: number;
  total: number;
  cumulative: number;
  models: RunCostModel[];
};

export type RunGroupBy = "type" | "model" | "agent";
export type RunChartRow = { idx: number; label: string; [key: string]: string | number };
export type RunChartView = { labels: string[]; rows: RunChartRow[] };

export const RUN_TYPE_LABELS = [t("输入"), t("输出"), t("缓存读取"), t("缓存写入")] as const;

function chartTimeLabel(value: string): string {
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return t("未知时间");
  const mm = String(d.getMonth() + 1);
  const dd = String(d.getDate());
  const hh = String(d.getHours()).padStart(2, "0");
  const mi = String(d.getMinutes()).padStart(2, "0");
  return mm + "/" + dd + " " + hh + ":" + mi;
}

function modelCosts(run: TaskRun, total: number): RunCostModel[] {
  const costs = new Map<string, number>();
  for (const m of run.models || []) {
    const name = m.model || t("未上报模型");
    costs.set(name, (costs.get(name) || 0) + (Number(m.cost_usd) || 0));
  }
  if (!costs.size) {
    return total > 0 ? [{ model: t("未上报模型"), cost: total }] : [];
  }
  const sum = Array.from(costs.values()).reduce((n, cost) => n + cost, 0);
  if (sum > 0 && Math.abs(total - sum) > 1e-9) {
    const ratio = total / sum;
    for (const [name, cost] of costs) costs.set(name, cost * ratio);
  }
  return Array.from(costs, ([model, cost]) => ({ model, cost })).filter((item) => item.cost > 0);
}

export function buildRunCostSeries(runs: TaskRun[]): RunCostPoint[] {
  const ordered = [...runs].sort((a, b) => {
    const ta = Date.parse(a.started_at || a.completed_at || "");
    const tb = Date.parse(b.started_at || b.completed_at || "");
    if (Number.isNaN(ta) && Number.isNaN(tb)) return 0;
    if (Number.isNaN(ta)) return 1;
    if (Number.isNaN(tb)) return -1;
    return ta - tb;
  });
  const seen = new Map<string, number>();
  let cumulative = 0;
  return ordered.map((run) => {
    const base = chartTimeLabel(run.started_at || run.completed_at);
    const count = (seen.get(base) || 0) + 1;
    seen.set(base, count);
    const input = Number(run.cost_breakdown?.input) || 0;
    const output = Number(run.cost_breakdown?.output) || 0;
    const cacheRead = Number(run.cost_breakdown?.cache_read) || 0;
    const cacheWrite = Number(run.cost_breakdown?.cache_write) || 0;
    const breakdownTotal = input + output + cacheRead + cacheWrite;
    // 与堆叠柱使用同一拆分口径；拆分缺失时退回接口给的总费用。
    const total = breakdownTotal !== 0 ? breakdownTotal : Number(run.cost_usd) || 0;
    cumulative += total;
    return {
      id: run.run_id,
      label: count > 1 ? base + " #" + count : base,
      started_at: run.started_at,
      status: run.status || "",
      agent: run.agent || t("未知智能体"),
      input,
      output,
      cache_read: cacheRead,
      cache_write: cacheWrite,
      total,
      cumulative,
      models: modelCosts(run, total),
    };
  });
}

function pointSegments(point: RunCostPoint, groupBy: RunGroupBy): Array<[string, number]> {
  if (groupBy === "type") {
    return [
      [t("输入"), point.input],
      [t("输出"), point.output],
      [t("缓存读取"), point.cache_read],
      [t("缓存写入"), point.cache_write],
    ];
  }
  if (groupBy === "model") {
    return point.models.map((item) => [item.model, item.cost]);
  }
  return [[point.agent || t("未知智能体"), point.total]];
}

export type RunCumulativeRow = { idx: number; label: string; cumulative: number };

// 累计视图折线数据，确保累计费用字段随行输出。
export function buildRunCumulativeRows(points: RunCostPoint[]): RunCumulativeRow[] {
  return points.map((point, idx) => ({ idx, label: point.label, cumulative: point.cumulative }));
}

export function buildRunSeriesView(points: RunCostPoint[], groupBy: RunGroupBy): RunChartView {
  if (groupBy === "type") {
    return {
      labels: [...RUN_TYPE_LABELS],
      rows: points.map((point, idx) => {
        const row: RunChartRow = { idx, label: point.label };
        pointSegments(point, "type").forEach(([, value], index) => {
          row["s" + index] = value;
        });
        return row;
      }),
    };
  }
  const totals = new Map<string, number>();
  for (const point of points) {
    for (const [name, value] of pointSegments(point, groupBy)) {
      totals.set(name, (totals.get(name) || 0) + value);
    }
  }
  const ordered = Array.from(totals.entries()).sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0], getLocale()));
  const named = ordered.slice(0, 4).map(([name]) => name);
  const hasOther = ordered.length > 4;
  const labels = hasOther ? [...named, t("其他")] : named;
  const rows = points.map((point, idx) => {
    const row: RunChartRow = { idx, label: point.label };
    const values = new Map(pointSegments(point, groupBy));
    named.forEach((name, index) => {
      row["s" + index] = values.get(name) || 0;
    });
    if (hasOther) {
      let other = 0;
      for (const [name, value] of values) {
        if (!named.includes(name)) other += value;
      }
      row["s" + (labels.length - 1)] = other;
    }
    return row;
  });
  return { labels, rows };
}

import { t } from "../i18n";
// 占比/构成图的公共口径：定性类别色板与 Top-N 归并，避免各页自己拼颜色与百分比。

/** 无序类别色：按序取 --dv-cat-1..10，不循环；超过色板范围用中性灰「其他」。 */
export function dvCat(index: number): string {
  return index >= 0 && index < 10 ? "var(--dv-cat-" + (index + 1) + ")" : "var(--dv-cat-other)";
}

export const DV_OTHER = "var(--dv-cat-other)";

/** 占比取整；分母为 0 或非法时返回 0。 */
export function sharePercent(value: number, total: number): number {
  if (!Number.isFinite(value) || !Number.isFinite(total) || total <= 0) return 0;
  return Math.round((value / total) * 100);
}

/**
 * 一组互斥分段的整数百分比（最大余数法）：合计严格为 100，避免 67 + 21 + 13 = 101
 * 这类四舍五入误差让读者怀疑数据。total 与 values 之和不一致时退回普通四舍五入。
 */
export function sharePercents(values: number[], total: number): number[] {
  const safe = values.map((v) => (Number.isFinite(v) && v > 0 ? v : 0));
  if (safe.length === 0) return [];
  const sum = safe.reduce((a, b) => a + b, 0);
  const denom = total > 0 ? total : sum;
  if (denom <= 0) return safe.map(() => 0);
  const raw = safe.map((v) => (v / denom) * 100);
  if (Math.abs(sum - denom) > Math.max(0.0001, denom * 1e-9)) {
    return raw.map((v) => Math.round(v));
  }
  const floors = raw.map(Math.floor);
  let remain = 100 - floors.reduce((a, b) => a + b, 0);
  if (remain <= 0) return floors;
  const order = raw
    .map((value, index) => ({ index, frac: value - Math.floor(value) }))
    .sort((a, b) => b.frac - a.frac || a.index - b.index);
  for (let k = 0; remain > 0; k++, remain--) {
    floors[order[k % order.length].index] += 1;
  }
  return floors;
}

export type ShareSegment = {
  key: string;
  label: string;
  value: number;
  color: string;
  /** 图例里可选的补充说明（如「59 人」「499 条 · 59 人」）；缺省显示数值本身。 */
  detail?: string;
};

/**
 * topWithOther 按数值降序取前 n 项，其余合并成「其他」（中性灰），把堆叠段数控制在
 * 色板与可读性上限内（设计规范：堆叠 3–6 段；超过 6 段优先 Top-N + 其他）。
 */
export function topWithOther<T>(
  rows: T[],
  n: number,
  valueOf: (row: T) => number,
  make: (row: T, index: number) => ShareSegment,
): ShareSegment[] {
  const sorted = [...rows].filter((r) => valueOf(r) > 0).sort((a, b) => valueOf(b) - valueOf(a));
  const top = sorted.slice(0, n).map((row, i) => make(row, i));
  const rest = sorted.slice(n).reduce((sum, row) => sum + valueOf(row), 0);
  if (rest > 0) top.push({ key: "__other__", label: t("其他"), value: rest, color: DV_OTHER });
  return top;
}

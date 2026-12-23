// 图表样式与 Multica 的 ChartContainer 对齐（packages/ui/components/ui/chart.tsx）：
// 只有横向网格、无轴线与刻度线、轴文字 12px 用次要色、柱子顶部 3px 圆角、
// tooltip 用 popover 底色。所有图表引用同一份常量，避免各页各写一套。
export const CHART_GRID = { vertical: false, stroke: "var(--border)", strokeOpacity: 0.5 } as const;

export const CHART_AXIS = {
  tickLine: false,
  axisLine: false,
  tickMargin: 8,
  tick: { fontSize: 12, fill: "var(--muted-foreground)" },
} as const;

export const CHART_BAR_RADIUS: [number, number, number, number] = [3, 3, 0, 0];

export const CHART_TOOLTIP = {
  cursor: { fill: "var(--muted)" },
  contentStyle: {
    fontSize: 12,
    borderRadius: 8,
    border: "1px solid var(--border)",
    background: "var(--popover)",
    color: "var(--popover-foreground)",
  },
} as const;

/**
 * X 轴刻度等距抽稀：返回要显示的**标签值**，配合 `interval={0}` 使用。
 *
 * recharts 的 `interval="preserveStartEnd"` 保留首尾后按剩余宽度均分，
 * 结果前段密、后段疏（30 天在 900px 宽里会排出「11/5 11/6 11/7 11/8 11/9
 * 11/10 11/12 11/14 11/16 …」这种看着像缺数据的刻度）。
 * 这里按固定步长取，间隔处处相等。
 *
 * 注意必须传标签值而不是下标：传下标会让刻度全部消失（recharts 用它匹配
 * dataKey 的值，匹配不上就什么都不画）。
 */
export function axisTicks(labels: readonly string[], maxTicks = 12): string[] {
  const count = labels.length;
  if (count === 0) return [];
  if (count <= maxTicks) return [...labels];
  const step = Math.ceil((count - 1) / (maxTicks - 1));
  const ticks: string[] = [];
  for (let i = 0; i < count - 1; i += step) ticks.push(labels[i]);
  ticks.push(labels[count - 1]);
  return ticks;
}

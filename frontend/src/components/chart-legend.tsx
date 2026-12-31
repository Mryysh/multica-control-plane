import type { CSSProperties, ReactNode } from "react";
import { cn } from "./ui";

export type ChartLegendItem = {
  key: string;
  label: string;
  color: string;
  /** 色块透明度：例如「已停用」类别的浅色块。 */
  opacity?: number;
};

/**
 * 全站图表统一图例：放在绘图区下方居中，图例项横向换行。
 * 占比条等带数值的列表图例仍用 ShareLegend，不在此列。
 */
export function ChartLegend({ items, className }: { items: ChartLegendItem[]; className?: string }) {
  if (!items.length) return null;
  const swatchStyle = (item: ChartLegendItem): CSSProperties => ({
    background: item.color,
    opacity: item.opacity,
  });
  return (
    <ul className={cn("mt-3 flex flex-wrap items-center justify-center gap-x-4 gap-y-1.5 text-caption text-muted-foreground", className)}>
      {items.map((item) => (
        <li key={item.key} className="inline-flex items-center gap-1.5">
          <span className="size-2 shrink-0 rounded-sm" style={swatchStyle(item)} aria-hidden="true" />
          <span>{item.label}</span>
        </li>
      ))}
    </ul>
  );
}

/** 图表下方的居中摘要（日均/峰值、覆盖天数、快照差异等），与图例同一条对齐轴。 */
export function ChartMeta({ children, className }: { children: ReactNode; className?: string }) {
  if (children === null || children === undefined || children === false || children === "") return null;
  return <p className={cn("mt-2 text-center text-caption text-muted-foreground", className)}>{children}</p>;
}

/** 卡片右上角的实际统计窗口标签，与页头时间范围同一套「近 N 天 / 固定近 N 天」表述。 */
export function ChartWindow({ children }: { children: ReactNode }) {
  return <span className="whitespace-nowrap text-caption text-muted-foreground">{children}</span>;
}

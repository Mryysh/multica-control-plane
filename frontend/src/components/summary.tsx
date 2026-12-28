// 总览并排摘要卡共用母版：任务进度与运行时都按同一套解剖组织：
// 左总量 / 右比率两个大号数字 → 占比条 → 图例（右侧口径说明）→ 分隔线 → 4 格浅灰内嵌指标。
// 放在这里而不是各卡各写一份：任一边改了字号、间距或颜色，并排就会马上显得不是同一套语言。
import type { ReactNode } from "react";
import { cn } from "./ui";

export type SummaryTone = "ok" | "warn" | "danger" | "muted";

const TONE_TEXT: Record<SummaryTone, string> = {
  ok: "text-success",
  warn: "text-warning-strong",
  danger: "text-destructive",
  muted: "text-muted-foreground",
};

export function SummaryHero({
  total,
  rate,
}: {
  total: { label: string; value: string; unit?: string; title?: string };
  rate: { label: string; value: string; tone?: SummaryTone; title?: string };
}) {
  return (
    <div className="flex items-start justify-between gap-4">
      <div className="min-w-0">
        <div className="text-caption text-muted-foreground" title={total.title}>
          {total.label}
        </div>
        <div className="mt-0.5 flex items-baseline gap-1">
          <span className="text-kpi font-semibold tracking-tight tabular-nums">{total.value}</span>
          {total.unit ? <span className="text-caption text-muted-foreground">{total.unit}</span> : null}
        </div>
      </div>
      <div className="min-w-0 text-right">
        <div className="text-caption text-muted-foreground" title={rate.title}>
          {rate.label}
        </div>
        <div
          className={cn(
            "mt-0.5 text-kpi font-semibold tracking-tight tabular-nums",
            rate.tone ? TONE_TEXT[rate.tone] : "text-foreground",
          )}
        >
          {rate.value}
        </div>
      </div>
    </div>
  );
}

export type SummarySegment = { key: string; value: number; total: number; className?: string; color?: string };

export function SummaryBar({ label, segments }: { label?: string; segments: SummarySegment[] }) {
  return (
    <div
      className="mt-2.5 flex h-2 overflow-hidden rounded-full bg-muted"
      role={label ? "img" : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : true}
    >
      {segments.map((s) => {
        if (!(s.value > 0) || !(s.total > 0)) return null;
        return (
          <div
            key={s.key}
            className={cn("h-full transition-[width] duration-200", s.className)}
            style={{
              width: `${Math.min(100, (s.value / s.total) * 100)}%`,
              ...(s.color ? { background: s.color } : {}),
            }}
          />
        );
      })}
    </div>
  );
}

export type SummaryLegendItem = { key: string; label: string; value: string; swatch?: string; color?: string };

export function SummaryLegend({ items, meta }: { items: SummaryLegendItem[]; meta?: { text: string; title?: string } }) {
  return (
    <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-caption text-muted-foreground">
      {items.map((it) => (
        <span key={it.key} className="inline-flex items-center gap-1.5 whitespace-nowrap">
          <span
            className={cn("size-2 shrink-0 rounded-sm", it.swatch)}
            style={it.color ? { background: it.color } : undefined}
            aria-hidden="true"
          />
          {it.label} <span className="tabular-nums text-foreground">{it.value}</span>
        </span>
      ))}
      {meta ? (
        <span className="ml-auto whitespace-nowrap" title={meta.title}>
          {meta.text}
        </span>
      ) : null}
    </div>
  );
}

// 宽度自适应：任务进度 4 格用 cols=4，1280 时卡内约 432px 放 2 列（2×2）、宽屏（≥1680）4 列一行；
// 运行时摘要 3 格用 cols=3：1280 下前两格并排、第三格跨两列（与任务进度同为两行，避免卡片底部空 100px），
// 宽屏（≥1680）三格一行。不为了凑满 4 格新增「云端」等统计项。
export function SummaryTiles({ children, cols = 4 }: { children: ReactNode; cols?: 3 | 4 }) {
  return (
    <div
      className={cn(
        "grid gap-2 border-t border-border pt-2.5",
        cols === 3
          ? "grid-cols-2 min-[1680px]:grid-cols-3 [&>*:last-child]:col-span-2 min-[1680px]:[&>*:last-child]:col-span-1"
          : "grid-cols-2 min-[1680px]:grid-cols-4",
      )}
    >
      {children}
    </div>
  );
}

export function SummaryTile({
  icon,
  label,
  value,
  hint,
  hintTitle,
  valueClass,
}: {
  icon?: ReactNode;
  label: string;
  value: string;
  hint?: string;
  hintTitle?: string;
  valueClass?: string;
}) {
  return (
    <div className="min-w-0 rounded-xl bg-muted/60 px-3 py-2.5">
      <div className="flex items-center gap-1.5 text-caption text-muted-foreground">
        {icon ? (
          <span className="flex size-6 shrink-0 items-center justify-center rounded-md bg-card text-muted-foreground">{icon}</span>
        ) : null}
        <span className="truncate">{label}</span>
      </div>
      <div className="mt-1.5 flex items-baseline justify-between gap-1.5">
        <span className={cn("text-title leading-7 font-semibold tracking-tight tabular-nums", valueClass || "text-foreground")}>{value}</span>
        {hint ? (
          <span className="min-w-0 truncate text-micro text-muted-foreground" title={hintTitle || hint}>
            {hint}
          </span>
        ) : null}
      </div>
    </div>
  );
}

// 弹窗 / 详情里的紧凑指标块：标签 + 加粗数值 + 一句说明；agents / clients 弹窗共用，不再各自复制一份。
export function MiniMetric({ label, value, sub }: { label: ReactNode; value: string; sub?: ReactNode }) {
  return (
    <div className="min-w-0">
      <div className="text-caption text-muted-foreground">{label}</div>
      <div className="mt-0.5 text-title-sm font-semibold tabular-nums">{value}</div>
      {sub ? <div className="mt-0.5 text-caption text-muted-foreground">{sub}</div> : null}
    </div>
  );
}

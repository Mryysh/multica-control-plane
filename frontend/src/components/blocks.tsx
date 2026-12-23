import { useState, type ReactNode } from "react";

/**
 * 状态展示的唯一入口。
 * 活跃/静默、任务状态、运行结果、发布状态都走这里，避免每处各写一套胶囊。
 */
export type StatusTone = "ok" | "info" | "warn" | "danger" | "muted";

const TONE_BG: Record<StatusTone, string> = {
  ok: "bg-success/15 text-success",
  info: "bg-info/12 text-info",
  warn: "bg-warning/15 text-warning",
  danger: "bg-destructive/12 text-destructive",
  muted: "bg-muted text-muted-foreground",
};

const TONE_DOT: Record<StatusTone, string> = {
  ok: "bg-success",
  info: "bg-info",
  warn: "bg-warning",
  danger: "bg-destructive",
  muted: "bg-muted-foreground",
};

export function StatusPill({ tone = "muted", dot = false, children }: { tone?: StatusTone; dot?: boolean; children: ReactNode }) {
  return (
    <span className={`inline-flex items-center gap-1 rounded-xs px-2 py-0.5 text-caption whitespace-nowrap ${TONE_BG[tone]}`}>
      {dot ? <span className={`size-1.5 rounded-full ${TONE_DOT[tone]}`} /> : null}
      {children}
    </span>
  );
}

export function Pill({ on, onText = "活跃", offText = "静默" }: { on: boolean; onText?: string; offText?: string }) {
  return (
    <StatusPill tone={on ? "ok" : "muted"} dot>
      {on ? onText : offText}
    </StatusPill>
  );
}

export function Sub({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={`text-caption text-muted-foreground ${className ?? ""}`}>{children}</div>;
}

// 长列表默认只露前 N 条：标签、未匹配型号、错误码这类会随数据无限增长，不折叠会铺满整屏。
// 与 BarList 用同一套说法：「展开全部」/「只看前 N 个」。
export function Collapsible<T>({
  items,
  initial = 12,
  children,
}: {
  items: T[];
  initial?: number;
  children: (shown: T[]) => ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const cropped = items.length > initial;
  return (
    <>
      {children(cropped && !open ? items.slice(0, initial) : items)}
      {cropped ? (
        <button type="button" className="text-caption text-primary hover:underline" onClick={() => setOpen(!open)}>
          {open ? `只看前 ${initial} 个` : "展开全部"}
        </button>
      ) : null}
    </>
  );
}

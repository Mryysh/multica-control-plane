import { t } from "../i18n";
import { useState, type ReactNode } from "react";
import { ChevronRight } from "lucide-react";

/**
 * 状态展示的唯一入口。
 * 活跃/静默、任务状态、运行结果、发布状态都走这里，避免每处各写一套胶囊。
 */
export type StatusTone = "ok" | "info" | "warn" | "danger" | "muted";

const TONE_BG: Record<StatusTone, string> = {
  ok: "bg-success/15 text-success",
  info: "bg-info/12 text-info",
  warn: "bg-warning/15 text-warning-strong",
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
    <span className={`inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-caption whitespace-nowrap ${TONE_BG[tone]}`}>
      {dot ? <span className={`size-1.5 rounded-full ${TONE_DOT[tone]}`} /> : null}
      {children}
    </span>
  );
}

export function Pill({ on, onText = t("活跃"), offText = t("静默") }: { on: boolean; onText?: string; offText?: string }) {
  return (
    <StatusPill tone={on ? "ok" : "muted"} dot>
      {on ? onText : offText}
    </StatusPill>
  );
}

export function Sub({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={`text-caption text-muted-foreground ${className ?? ""}`}>{children}</div>;
}

/** 原生 details 的统一折叠入口：去掉浏览器三角，用与控件一致的按钮感与旋转箭头。 */
export function DisclosureSummary({ children }: { children: ReactNode }) {
  return (
    <summary className="inline-flex h-6 cursor-pointer list-none items-center gap-1 rounded-md px-2 text-caption text-muted-foreground hover:bg-muted hover:text-foreground [&::-webkit-details-marker]:hidden">
      <ChevronRight className="disclosure-arrow size-3.5 shrink-0" aria-hidden="true" />
      {children}
    </summary>
  );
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
        <button
          type="button"
          aria-expanded={open}
          className="text-caption text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
          onClick={() => setOpen(!open)}
        >
          {open ? t("只看前 {n} 个", { n: initial }) : t("展开全部")}
        </button>
      ) : null}
    </>
  );
}

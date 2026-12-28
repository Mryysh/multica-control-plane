import { useState } from "react";
import { buildRunTimeline, type RunTimelineBar } from "../lib/run-timeline";
import { fmtDur, fmtNum, fmtUsd } from "../lib/format";
import type { TaskRun } from "../lib/types";
import { cn } from "./ui";
import { t } from "../i18n";

const STATUS_LABEL: Record<string, string> = {
  completed: t("完成"),
  failed: t("失败"),
  cancelled: t("取消"),
};

function statusLabel(status: string) {
  return STATUS_LABEL[status] || status || t("运行");
}

function barColor(status: string) {
  if (status === "failed") return "var(--chart-fail)";
  if (status === "cancelled") return "var(--muted-foreground)";
  return "var(--chart-1)";
}

export function RunTimeline({ runs, onSelect }: { runs: TaskRun[]; onSelect?: (runId: string) => void }) {
  const [activeId, setActiveId] = useState("");
  const timeline = buildRunTimeline(runs);
  if (!timeline.lanes.length) return null;
  const activeBar: RunTimelineBar | undefined = timeline.lanes
    .flatMap((lane) => lane.bars)
    .find((bar) => bar.runId === activeId);
  return (
    <section className="rounded-xl border border-surface-border p-4" aria-label={t("运行时间线")}>
      <div className="mb-2 flex flex-wrap items-start justify-between gap-2">
        <div>
          <h3 className="text-label font-medium">{t("运行时间线")}</h3>
          <p className="text-caption text-muted-foreground">{t("按智能体分行，横轴为时间，条宽为运行时长；共 {n} 次运行。", { n: timeline.totalRuns })}</p>
        </div>
        <div className="flex flex-wrap items-center gap-3 text-caption text-muted-foreground">
          {[["completed", t("完成")], ["failed", t("失败")], ["cancelled", t("取消")]].map(([status, label]) => (
            <span key={status} className="inline-flex items-center gap-1.5">
              <span className="size-2 rounded-sm" style={{ background: barColor(status) }} />
              {label}
            </span>
          ))}
        </div>
      </div>
      <div className="overflow-x-auto">
        <div className="min-w-[30rem]">
          <div className="flex">
            <div className="w-28 shrink-0" />
            <div className="relative h-4 min-w-0 flex-1">
              {timeline.ticks.map((tick) => (
                <span
                  key={tick.label}
                  className="absolute -translate-x-1/2 whitespace-nowrap text-micro tabular-nums text-muted-foreground"
                  style={{ left: tick.leftPct + "%" }}
                >
                  {tick.label}
                </span>
              ))}
            </div>
          </div>
          <div className="mt-1 space-y-1">
            {timeline.lanes.map((lane) => (
              <div key={lane.agentKey} className="flex items-center">
                <div className="w-28 shrink-0 truncate pr-2 text-caption text-muted-foreground" title={lane.agentName}>
                  {lane.agentName}
                </div>
                <div className="relative h-8 min-w-0 flex-1 rounded-md bg-muted/40">
                  {timeline.ticks.map((tick) => (
                    <span
                      key={"line-" + tick.label}
                      className="pointer-events-none absolute inset-y-0 border-l border-border/70"
                      style={{ left: tick.leftPct + "%" }}
                    />
                  ))}
                  {lane.bars.map((bar) => (
                    <button
                      key={bar.runId}
                      type="button"
                      aria-label={t("{agent} · {status} · {start} 至 {end}，耗时 {dur}", {
                        agent: bar.agentName,
                        status: statusLabel(bar.status),
                        start: bar.startLabel,
                        end: bar.endLabel,
                        dur: fmtDur(bar.durationSeconds),
                      })}
                      title={bar.agentName + " · " + statusLabel(bar.status) + " · " + bar.startLabel + "–" + bar.endLabel + " · " + fmtDur(bar.durationSeconds)}
                      className={cn(
                        "absolute top-1/2 h-4 -translate-y-1/2 cursor-pointer rounded-sm opacity-90 transition-opacity hover:opacity-100 focus-visible:ring-2 focus-visible:ring-foreground/60 focus-visible:outline-none",
                        activeId === bar.runId && "ring-2 ring-foreground/50",
                      )}
                      style={{
                        left: bar.leftPct + "%",
                        width: bar.widthPct + "%",
                        minWidth: "4px",
                        background: barColor(bar.status),
                      }}
                      onMouseEnter={() => setActiveId(bar.runId)}
                      onMouseLeave={() => setActiveId((prev) => (prev === bar.runId ? "" : prev))}
                      onFocus={() => setActiveId(bar.runId)}
                      onBlur={() => setActiveId((prev) => (prev === bar.runId ? "" : prev))}
                      onClick={() => onSelect?.(bar.runId)}
                    />
                  ))}
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>
      <p className="mt-2 min-h-4 text-caption tabular-nums text-muted-foreground" aria-live="polite">
        {activeBar ? (
          <>
            {t("{agent} · {status} · {start}–{end} · 耗时 {dur}", {
              agent: activeBar.agentName,
              status: statusLabel(activeBar.status),
              start: activeBar.startLabel,
              end: activeBar.endLabel,
              dur: fmtDur(activeBar.durationSeconds),
            })}
            {activeBar.run.has_usage
              ? " · " + fmtNum(activeBar.run.total_tokens) + " Token · " + fmtUsd(activeBar.run.cost_usd)
              : t(" · 未上报用量")}
          </>
        ) : null}
      </p>
    </section>
  );
}

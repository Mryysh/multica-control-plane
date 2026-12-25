// 小队成员消耗构成：在排行榜与用量维度明细中展开某个小队时显示。
import { getLocale, t } from "../i18n";
import { fmtDur, fmtNum, fmtUsd } from "../lib/format";
import type { SquadMemberUsage } from "../lib/types";

export type SquadMetric = "tokens" | "cost" | "run" | "tasks";

function metricOf(row: SquadMemberUsage, metric: SquadMetric) {
  if (metric === "cost") return row.cost_usd || 0;
  if (metric === "run") return row.run_seconds || 0;
  if (metric === "tasks") return row.tasks || 0;
  return row.total_tokens || 0;
}

export function SquadMemberBreakdown({
  members,
  metric = "tokens",
  emptyText = t("暂无成员归属明细"),
}: {
  members: SquadMemberUsage[];
  metric?: SquadMetric;
  emptyText?: string;
}) {
  if (!members.length) {
    return <p className="py-2 text-caption text-muted-foreground">{emptyText}</p>;
  }
  const sorted = [...members].sort(
    (a, b) =>
      metricOf(b, metric) - metricOf(a, metric) ||
      b.total_tokens - a.total_tokens ||
      (a.agent_name || "").localeCompare(b.agent_name || "", getLocale()),
  );
  const withoutUsage = sorted.reduce((n, m) => n + (m.tasks_without_usage || 0), 0);
  return (
    <div>
      <div className="mb-1.5 flex items-center justify-between text-caption text-muted-foreground">
        <span>{t("成员消耗构成")}</span>
        <span>{t("共 {n} 名成员", { n: sorted.length })}</span>
      </div>
      <div className="overflow-x-auto rounded-lg border border-surface-border">
        <table className="w-full text-caption">
          <thead>
            <tr className="border-b border-table-row-border bg-muted/50 text-muted-foreground">
              <th className="px-3 py-1.5 text-left font-normal">{t("成员")}</th>
              <th className="px-3 py-1.5 text-right font-normal">Token</th>
              <th className="px-3 py-1.5 text-right font-normal">{t("费用")}</th>
              <th className="px-3 py-1.5 text-right font-normal">{t("耗时")}</th>
              <th className="px-3 py-1.5 text-right font-normal">{t("运行数")}</th>
            </tr>
          </thead>
          <tbody>
            {sorted.map((m) => {
              const tails = [
                m.failed_tasks ? t("失败 {n}", { n: fmtNum(m.failed_tasks) }) : "",
                m.cancelled_tasks ? t("取消 {n}", { n: fmtNum(m.cancelled_tasks) }) : "",
              ].filter(Boolean);
              return (
                <tr key={m.agent_id || m.agent_name} className="border-b border-table-row-border last:border-b-0">
                  <td className="px-3 py-1.5">
                    <span className="font-medium">{m.agent_name || t("未知成员")}</span>
                    {m.is_leader ? (
                      <span className="ml-1.5 inline-flex shrink-0 rounded-md bg-warning/15 px-1 py-0.5 text-micro font-medium text-warning-strong">
                        {t("队长")}
                      </span>
                    ) : null}
                    {m.workspace ? <span className="ml-2 text-muted-foreground">{m.workspace}</span> : null}
                  </td>
                  <td className="px-3 py-1.5 text-right tabular-nums">{fmtNum(m.total_tokens)}</td>
                  <td className="px-3 py-1.5 text-right tabular-nums">{fmtUsd(m.cost_usd)}</td>
                  <td className="px-3 py-1.5 text-right tabular-nums">{fmtDur(m.run_seconds)}</td>
                  <td className="px-3 py-1.5 text-right tabular-nums">
                    {fmtNum(m.tasks)}
                    {tails.length ? <span className="ml-1 text-muted-foreground">({tails.join(" · ")})</span> : null}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {withoutUsage > 0 ? (
        <p className="mt-1.5 text-caption text-muted-foreground">{t("{n} 次运行未上报用量", { n: fmtNum(withoutUsage) })}</p>
      ) : null}
    </div>
  );
}

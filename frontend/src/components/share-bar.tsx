import { t } from "../i18n";
import { fmtNum } from "../lib/format";
import { sharePercents, type ShareSegment } from "../lib/share";

const HEIGHT: Record<"sm" | "md" | "lg", string> = { sm: "h-2", md: "h-3", lg: "h-4" };

/** 100% 堆叠构成条：分段互斥、宽度按占比，配合下方图例展示人数 / 条数与百分比。 */
export function ShareBar({
  segments,
  total,
  label,
  size = "md",
}: {
  segments: ShareSegment[];
  total?: number;
  label?: string;
  size?: "sm" | "md" | "lg";
}) {
  const sum = segments.reduce((n, s) => n + Math.max(0, s.value), 0);
  const denom = total ?? sum;
  const visibleIndexes = segments.map((s, i) => ({ s, i })).filter(({ s }) => s.value > 0);
  if (!visibleIndexes.length || denom <= 0) return <div className={HEIGHT[size] + " w-full rounded-full bg-muted"} />;
  const pcts = sharePercents(segments.map((s) => s.value), denom);
  return (
    <div className={HEIGHT[size] + " flex w-full overflow-hidden rounded-full bg-muted"} role="img" aria-label={label || t("占比构成")}>
      {visibleIndexes.map(({ s, i }) => (
        <div
          key={s.key}
          title={t("{label} {value}（{pct}%）", { label: s.label, value: fmtNum(s.value), pct: pcts[i] })}
          style={{ width: (s.value / denom) * 100 + "%", background: s.color }}
        />
      ))}
    </div>
  );
}

/** 构成图例：顺序与堆叠顺序一致，每行给色块、名称、绝对值与百分比。 */
export function ShareLegend({
  segments,
  total,
  detailOf,
  columns = 1,
  className = "",
}: {
  segments: ShareSegment[];
  total?: number;
  detailOf?: (segment: ShareSegment) => string;
  columns?: 1 | 2;
  className?: string;
}) {
  const sum = segments.reduce((n, s) => n + Math.max(0, s.value), 0);
  const denom = total ?? sum;
  if (!segments.length) return null;
  const pcts = sharePercents(segments.map((s) => s.value), denom);
  return (
    <ul className={(columns === 2 ? "mt-3 grid grid-cols-1 gap-x-6 gap-y-1.5 sm:grid-cols-2" : "mt-3 space-y-1.5") + " " + className}>
      {segments.map((s, i) => (
        <li key={s.key} className="flex items-center justify-between gap-3 text-caption">
          <span className="inline-flex min-w-0 items-center gap-1.5">
            <span className="size-2 shrink-0 rounded-sm" style={{ background: s.color }} aria-hidden="true" />
            <span className="truncate" title={s.label}>
              {s.label}
            </span>
          </span>
          <span className="shrink-0 tabular-nums text-muted-foreground">
            {detailOf ? detailOf(s) : s.detail || fmtNum(s.value)} ·{" "}
            <span className="text-foreground">{pcts[i]}%</span>
          </span>
        </li>
      ))}
    </ul>
  );
}

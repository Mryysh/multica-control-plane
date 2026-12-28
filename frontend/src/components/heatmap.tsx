// 运行时热力图：最近 26 周每天的费用深浅。布局与 Multica 运行时详情页一致，
// 日期全都按 Asia/Shanghai 自然日算，避免浏览器时区把格子挪一天。
import { useMemo } from "react";
import { getLocale, t } from "../i18n";
import { fmtUsd } from "../lib/format";
import type { HeatCell } from "../lib/types";

const WEEKS = 26;
const CELL = 14;
const GAP = 3;
const LABEL_W = 26;
const WEEKDAYS = [t("周一"), t("周二"), t("周三"), t("周四"), t("周五"), t("周六"), t("周日")];
// 费用分四档；0 固定用中性色，和「有一点花费」区分开。
const OPACITY = [20, 45, 70, 100];

function shanghaiToday() {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Shanghai",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(new Date());
}

function addDays(iso: string, n: number) {
  const [y, m, d] = iso.split("-").map(Number);
  const dt = new Date(Date.UTC(y, m - 1, d));
  dt.setUTCDate(dt.getUTCDate() + n);
  return dt.toISOString().slice(0, 10);
}

// 0 = 周一 … 6 = 周日
function weekdayOf(iso: string) {
  const [y, m, d] = iso.split("-").map(Number);
  return (new Date(Date.UTC(y, m - 1, d)).getUTCDay() + 6) % 7;
}

function monthOf(iso: string) {
  return Number(iso.slice(5, 7));
}

function heatColor(level: number) {
  if (level <= 0) return "var(--muted)";
  return `color-mix(in srgb, var(--chart-1) ${OPACITY[level - 1]}%, transparent)`;
}

type Cell = { date: string; dow: number; week: number; cost: number; tokens: number; level: number };

export function Heatmap({ cells }: { cells: HeatCell[] }) {
  const { grid, months, insights, width, height } = useMemo(() => {
    const byDate = new Map(cells.map((c) => [c.date, c]));
    const today = shanghaiToday();
    const lastMonday = addDays(today, -weekdayOf(today));
    const start = addDays(lastMonday, -(WEEKS - 1) * 7);
    const count = 1 + 7 * (WEEKS - 1) + weekdayOf(today);
    const costs = cells
      .map((c) => c.cost_usd)
      .filter((v) => v > 0)
      .sort((a, b) => a - b);
    const levelOf = (cost: number) => {
      if (cost <= 0) return 0;
      if (costs.length <= 1) return 4;
      const below = costs.filter((v) => v < cost).length;
      const p = below / (costs.length - 1);
      return p <= 0.25 ? 1 : p <= 0.5 ? 2 : p <= 0.75 ? 3 : 4;
    };
    const rows: Cell[] = Array.from({ length: count }, (_, i) => {
      const date = addDays(start, i);
      const cost = byDate.get(date)?.cost_usd || 0;
      return { date, dow: i % 7, week: Math.floor(i / 7), cost, tokens: byDate.get(date)?.total_tokens || 0, level: levelOf(cost) };
    });

    // 月份只在每月第一次出现的周一上标一格，避免标签挤在一起。
    const months: { label: string; week: number }[] = [];
    let lastMonth = -1;
    for (const c of rows) {
      const m = monthOf(c.date);
      if (m !== lastMonth && c.dow === 0) {
        months.push({ label: new Date(Date.UTC(2000, m - 1, 1)).toLocaleString(getLocale(), { month: "short", timeZone: "UTC" }), week: c.week });
        lastMonth = m;
      }
    }

    const weekdayAvg = WEEKDAYS.map((_, i) => {
      const days = rows.filter((c) => c.dow === i);
      return days.length ? days.reduce((s, c) => s + c.cost, 0) / days.length : 0;
    });
    let busy = 0;
    let quiet = 0;
    weekdayAvg.forEach((v, i) => {
      if (v > weekdayAvg[busy]) busy = i;
      if (v < weekdayAvg[quiet]) quiet = i;
    });
    const busiest = rows.reduce<Cell | null>((best, c) => (c.cost > 0 && (!best || c.cost > best.cost) ? c : best), null);
    return {
      grid: rows,
      months,
      insights: {
        busiestDay: busiest,
        busyWeekday: busiest ? WEEKDAYS[busy] : "—",
        quietWeekday: busiest ? WEEKDAYS[quiet] : "—",
        totalCost: rows.reduce((s, c) => s + c.cost, 0),
        days: rows.length,
      },
      width: LABEL_W + WEEKS * (CELL + GAP),
      height: 14 + 7 * (CELL + GAP),
    };
  }, [cells]);

  return (
    <div className="space-y-4">
      <div className="overflow-x-auto">
        <svg width={width} height={height} className="mx-auto block" role="img" aria-label={t("最近 26 周每日费用热力图")}>
          {months.map((m) => (
            <text key={`${m.label}-${m.week}`} x={LABEL_W + m.week * (CELL + GAP)} y={10} fontSize={9} className="fill-muted-foreground">
              {m.label}
            </text>
          ))}
          {[0, 2, 4].map((i) => (
            <text
              key={WEEKDAYS[i]}
              x={0}
              y={14 + i * (CELL + GAP) + CELL - 2}
              fontSize={9}
              className="fill-muted-foreground"
            >
              {WEEKDAYS[i]}
            </text>
          ))}
          {grid.map((c) => (
            <rect
              key={c.date}
              x={LABEL_W + c.week * (CELL + GAP)}
              y={14 + c.dow * (CELL + GAP)}
              width={CELL}
              height={CELL}
              rx={3}
              fill={heatColor(c.level)}
            >
              <title>
                {c.date}: {c.cost > 0 ? fmtUsd(c.cost) : t("无活动")}
              </title>
            </rect>
          ))}
        </svg>
      </div>
      <div className="flex items-center gap-1 text-micro text-muted-foreground">
        <span>{t("少")}</span>
        {[0, 1, 2, 3, 4].map((level) => (
          <span key={level} className="size-2 rounded-sm" style={{ background: heatColor(level) }} />
        ))}
        <span>{t("多")}</span>
      </div>
      <dl className="grid grid-cols-2 gap-x-4 gap-y-3 border-t border-border pt-3 sm:grid-cols-4">
        <Insight label={t("最活跃日期")} value={insights.busiestDay?.date || "—"} sub={insights.busiestDay ? fmtUsd(insights.busiestDay.cost) : null} />
        <Insight label={t("最活跃星期")} value={insights.busyWeekday} />
        <Insight label={t("最不活跃星期")} value={insights.quietWeekday} />
        <Insight label={t("{days} 天总计", { days: insights.days })} value={fmtUsd(insights.totalCost)} />
      </dl>
    </div>
  );
}

function Insight({ label, value, sub }: { label: string; value: string; sub?: string | null }) {
  return (
    <div className="min-w-0">
      <dt className="truncate text-caption text-muted-foreground">{label}</dt>
      <dd className="mt-0.5 truncate text-title-sm font-semibold tabular-nums">
        {value}
        {sub ? <span className="ml-1.5 text-caption font-normal text-muted-foreground">{sub}</span> : null}
      </dd>
    </div>
  );
}

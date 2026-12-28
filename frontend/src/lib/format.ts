import { getLocale, t } from "../i18n";
import type { DailyUsage, FailureDay, UsageReport } from "./types";

export function fmtNum(n: number | null | undefined) {
  const v = Number(n || 0);
  if (v >= 1e9) return (v / 1e9).toFixed(1) + "B";
  if (v >= 1e6) return (v / 1e6).toFixed(1) + "M";
  if (v >= 1e3) return (v / 1e3).toFixed(1) + "K";
  return String(Math.round(v));
}

export function fmtUsd(n: number | null | undefined) {
  const v = Number(n || 0);
  if (v === 0) return "$0.00";
  if (v < 0.01) return "$" + v.toFixed(4);
  return "$" + v.toFixed(2);
}

// fmtRate 给价目输入框用：去掉二进制小数尾巴，保留最多 6 位有效数字。
export function fmtRate(n: number | null | undefined) {
  const v = Number(n);
  if (!Number.isFinite(v)) return "";
  if (v === 0) return "0";
  return String(Number(v.toPrecision(6)));
}

// fmtUnitPrice 是单价（USD / 百万 Token），不把 0.036 收成 $0.04。
export function fmtUnitPrice(n: number | null | undefined) {
  const s = fmtRate(n);
  if (s === "" || s === "0") return "$0";
  return "$" + s;
}

export function fmtPct(n: number | null | undefined) {
  const v = Number(n || 0) * 100;
  if (!Number.isFinite(v) || v <= 0) return "0%";
  return v.toFixed(v >= 10 ? 0 : 1).replace(/\.0$/, "") + "%";
}

/**
 * 缓存命中率专用：后端已按上游口径算成 0–100 的百分数（分母含 cacheWrite），
 * 无输入侧用量时返回 -1。此处把 -1 显示为「—」——「没有数据」与「命中率为零」
 * 是两件事，显示成 0% 会让人以为缓存完全没命中。
 */
export function fmtHitRate(n: number | null | undefined) {
  const v = Number(n);
  if (!Number.isFinite(v) || v < 0) return "—";
  return `${Math.round(v)}%`;
}

export function fmtDur(s: number | null | undefined) {
  const v = Number(s || 0);
  if (v >= 86400) return (v / 86400).toFixed(1) + "d";
  if (v >= 3600) return (v / 3600).toFixed(1) + "h";
  if (v >= 60) return Math.round(v / 60) + "m";
  return Math.round(v) + "s";
}

export function fmtTime(v?: string | null) {
  if (!v) return "—";
  const d = new Date(v);
  if (Number.isNaN(d.getTime())) return "—";
  return d.toLocaleString(getLocale(), { hour12: false });
}

// 只到分钟，用在页头「数据截至 HH:mm」。
export function fmtClock(v?: string | null) {
  if (!v) return "";
  const d = new Date(v);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleTimeString(getLocale(), { hour12: false, hour: "2-digit", minute: "2-digit" });
}

export function fmtDate(v?: string | null) {
  if (!v) return "—";
  const d = new Date(v);
  if (Number.isNaN(d.getTime())) return "—";
  return d.toLocaleDateString(getLocale());
}

export function fmtAxisDate(dateStr: string) {
  const [y, m, d] = dateStr.split("-").map(Number);
  if (!y || !m || !d) return dateStr;
  return `${m}/${d}`;
}

// 月/日：给表格副文案用。完整时间戳在窄列里放不下，秒数也没有意义。
export function fmtMonthDay(iso: string) {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return `${d.getMonth() + 1}/${d.getDate()}`;
}

export function isoWeekStart(dateStr: string) {
  const [y, m, d] = dateStr.split("-").map(Number);
  const utc = new Date(Date.UTC(y, m - 1, d));
  const dow = (utc.getUTCDay() + 6) % 7;
  utc.setUTCDate(utc.getUTCDate() - dow);
  const mm = String(utc.getUTCMonth() + 1).padStart(2, "0");
  const dd = String(utc.getUTCDate()).padStart(2, "0");
  return `${utc.getUTCFullYear()}-${mm}-${dd}`;
}

// 趋势图按周折叠：把自然日并到 ISO 周一，口径与「按自然日」一致。
export function foldWeekly(daily: DailyUsage[]): DailyUsage[] {
  const map = new Map<string, DailyUsage>();
  for (const d of daily) {
    const key = isoWeekStart(d.date);
    const b = map.get(key) || {
      date: key,
      input_tokens: 0,
      output_tokens: 0,
      cache_read_tokens: 0,
      cache_write_tokens: 0,
      total_tokens: 0,
      cost_usd: 0,
      cost_input_usd: 0,
      cost_output_usd: 0,
      cost_cache_read_usd: 0,
      cost_cache_write_usd: 0,
      cache_savings_usd: 0,
      tasks: 0,
      cancelled_tasks: 0,
      run_seconds: 0,
      failed_tasks: 0,
    };
    b.input_tokens += d.input_tokens || 0;
    b.output_tokens += d.output_tokens || 0;
    b.cache_read_tokens += d.cache_read_tokens || 0;
    b.cache_write_tokens += d.cache_write_tokens || 0;
    b.total_tokens += d.total_tokens || 0;
    b.cost_usd += d.cost_usd || 0;
    b.cost_input_usd += d.cost_input_usd || 0;
    b.cost_output_usd += d.cost_output_usd || 0;
    b.cost_cache_read_usd += d.cost_cache_read_usd || 0;
    b.cost_cache_write_usd += d.cost_cache_write_usd || 0;
    b.cache_savings_usd += d.cache_savings_usd || 0;
    b.run_seconds += d.run_seconds || 0;
    b.tasks += d.tasks || 0;
    b.cancelled_tasks += d.cancelled_tasks || 0;
    b.failed_tasks += d.failed_tasks || 0;
    // 这一周实际覆盖了几天。窗口起点不在周一时首周不足 7 天，末周同理
    // （窗口终点是今天）。图表据此把未满周画成半透明并在 tooltip 标注，
    // 否则读者会把「只统计了 3 天」的一周和满周直接比高度。
    b.days_covered = (b.days_covered || 0) + 1;
    map.set(key, b);
  }
  return [...map.values()];
}

// 失败率：失败 ÷（完成 + 失败）。分母为 0 时给「—」，不写 0% 以免读成「一切正常」。
// 低于 10% 保留一位小数：这一档的波动最容易被四舍五入抹掉。
export function fmtFailRate(failed: number | null | undefined, total: number | null | undefined) {
  const f = Number(failed || 0);
  const t = Number(total || 0);
  if (t <= 0) return "—";
  const pct = (f / t) * 100;
  return `${pct >= 10 || pct === 0 ? Math.round(pct) : pct.toFixed(1)}%`;
}

// 错误趋势按周折叠：与用量图同一套 ISO 周口径，切「按周」时两张图对齐。
export function foldFailureWeekly(daily: FailureDay[]): FailureDay[] {
  const map = new Map<string, FailureDay>();
  for (const d of daily) {
    const key = isoWeekStart(d.date);
    const b = map.get(key) || { date: key, failed: 0, total: 0, classes: {} };
    b.failed += d.failed || 0;
    b.total += d.total || 0;
    for (const [k, v] of Object.entries(d.classes || {})) {
      b.classes[k] = (b.classes[k] || 0) + v;
    }
    map.set(key, b);
  }
  return [...map.values()];
}

// 运行时长按星期汇总（周一到周日固定顺序）。
export function weekdays(daily: DailyUsage[]) {
  const names = [t("周一"), t("周二"), t("周三"), t("周四"), t("周五"), t("周六"), t("周日")];
  const buckets = names.map((name) => ({ name, seconds: 0 }));
  for (const d of daily) {
    const dt = new Date(`${d.date}T00:00:00`);
    if (Number.isNaN(dt.getTime())) continue;
    buckets[(dt.getDay() + 6) % 7].seconds += d.run_seconds || 0;
  }
  return buckets;
}

// 待处理时长文案：默认取当前时间，测试可传入固定的 now。
export function waitedText(createdAt: string, now = Date.now()) {
  const ms = now - new Date(createdAt).getTime();
  if (!Number.isFinite(ms) || ms <= 0) return "";
  const hours = ms / 3_600_000;
  return hours < 24
    ? t("{n} 小时", { n: Math.max(1, Math.round(hours)) })
    : t("{n} 天", { n: Math.round(hours / 24) });
}

// 数据落后时长：运维视图用它说明「数据比现在晚多久」，与 waitedText 分开——
// 这里保留分钟粒度，且不把 0 秒说成「1 小时」。
export function lagText(seconds: number | null | undefined) {
  const s = Math.max(0, Math.round(Number(seconds || 0)));
  if (s < 60) return t("{n} 秒", { n: s });
  if (s < 3600) return t("{n} 分钟", { n: Math.round(s / 60) });
  if (s < 86400) return t("{n} 小时", { n: (s / 3600).toFixed(1) });
  return t("{n} 天", { n: Math.round(s / 86400) });
}

// 未维护价格提示：个数 + 未计入费用的 Token + 占窗口比例。
// 只说个数时，13 个型号和 13 亿 Token 在总览上长得一样，看不出该不该先处理。
export function unpricedLabel(u: UsageReport) {
	// 已标记「不计价」的用量不参与未维护价格提醒，避免处理过的型号一直提示。
	const unmapped = (u.unmapped_models || []).filter((m) => !m.ignored);
	if (!unmapped.length) return "";
	const tokens = unmapped.reduce((n, m) => n + (m.tokens || 0), 0);
	const total = u.totals?.total_tokens || 0;
	if (total > 0) {
		return t("{count} 个模型没有维护价格 · {tokens} Token 未计入费用（{share}）", {
			count: fmtNum(unmapped.length),
			tokens: fmtNum(tokens),
			share: fmtPct(tokens / total),
		});
	}
	return t("{count} 个模型没有维护价格 · {tokens} Token 未计入费用", {
		count: fmtNum(unmapped.length),
		tokens: fmtNum(tokens),
	});
}

// 表格合计行：按传进来的行求和。传什么行就得到什么合计——
// 传过滤后的行得到「过滤后合计」，传全量得到「全量合计」。
// 不要传当前页：分页表格里当前页合计会被误读成总量。
export function sum<T>(rows: readonly T[], pick: (row: T) => number | null | undefined) {
  return rows.reduce((n, r) => n + (Number(pick(r)) || 0), 0);
}

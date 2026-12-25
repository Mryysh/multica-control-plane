import type { TaskRun } from "./types";
import { t } from "../i18n";

// 运行时间线：按开始/结束时间把每次运行画成宽度与运行时长成比例的条，
// 同一智能体归入同一泳道。纯数据函数单独测试，渲染层只负责定位与颜色。

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;
const MIN_SPAN_MS = MINUTE;
const MAX_TICKS = 6;
const TICK_STEPS = [MINUTE, 2 * MINUTE, 5 * MINUTE, 10 * MINUTE, 15 * MINUTE, 30 * MINUTE, HOUR, 2 * HOUR, 3 * HOUR, 6 * HOUR, 12 * HOUR, DAY, 2 * DAY, 7 * DAY];

export type RunTimelineTick = {
  leftPct: number;
  label: string;
};

export type RunTimelineBar = {
  runId: string;
  run: TaskRun;
  agentKey: string;
  agentName: string;
  status: string;
  startMs: number;
  endMs: number;
  durationSeconds: number;
  leftPct: number;
  widthPct: number;
  startLabel: string;
  endLabel: string;
};

export type RunTimelineLane = {
  agentKey: string;
  agentName: string;
  bars: RunTimelineBar[];
};

export type RunTimeline = {
  startMs: number;
  endMs: number;
  lanes: RunTimelineLane[];
  ticks: RunTimelineTick[];
  totalRuns: number;
};

function parseMs(value?: string | null): number | null {
  if (!value) return null;
  const ms = Date.parse(value);
  return Number.isFinite(ms) ? ms : null;
}

function runWindow(run: TaskRun): { startMs: number; endMs: number } | null {
  const completed = parseMs(run.completed_at);
  let start = parseMs(run.started_at);
  const extra = Math.max(0, Number(run.run_seconds) || 0) * 1000;
  if (start == null && completed == null) return null;
  if (start == null) start = (completed as number) - extra;
  let end = completed == null ? start + extra : completed;
  if (end <= start && extra > 0) end = start + extra;
  if (end < start) end = start;
  return { startMs: start, endMs: end };
}

function pad2(n: number) {
  return String(n).padStart(2, "0");
}

function labelFor(ms: number, span: number): string {
  const d = new Date(ms);
  const md = d.getMonth() + 1 + "/" + d.getDate();
  const hm = pad2(d.getHours()) + ":" + pad2(d.getMinutes());
  if (span > 7 * DAY) return md;
  if (span > DAY) return md + " " + hm;
  return hm;
}

function tickTimes(start: number, end: number): number[] {
  const span = end - start;
  const step = TICK_STEPS.find((s) => span / s <= MAX_TICKS) ?? 14 * DAY;
  const out: number[] = [];
  if (step >= DAY) {
    const d = new Date(start);
    d.setHours(0, 0, 0, 0);
    if (d.getTime() <= start) d.setDate(d.getDate() + 1);
    const days = Math.max(1, Math.round(step / DAY));
    while (d.getTime() < end) {
      out.push(d.getTime());
      d.setDate(d.getDate() + days);
    }
    return out;
  }
  const d = new Date(start);
  d.setSeconds(0, 0);
  if (step >= HOUR) {
    d.setMinutes(0, 0, 0);
  } else {
    const unit = step / MINUTE;
    d.setMinutes(Math.floor(d.getMinutes() / unit) * unit, 0, 0);
  }
  if (d.getTime() <= start) d.setTime(d.getTime() + step);
  while (d.getTime() < end) {
    out.push(d.getTime());
    d.setTime(d.getTime() + step);
  }
  return out;
}

export function buildRunTimeline(runs: TaskRun[]): RunTimeline {
  const items: Array<{ run: TaskRun; startMs: number; endMs: number }> = [];
  for (const run of runs) {
    const w = runWindow(run);
    if (w) items.push({ run, ...w });
  }
  if (!items.length) {
    return { startMs: 0, endMs: 0, lanes: [], ticks: [], totalRuns: 0 };
  }
  items.sort((a, b) => a.startMs - b.startMs || a.endMs - b.endMs);
  let start = Math.min(...items.map((x) => x.startMs));
  let end = Math.max(...items.map((x) => x.endMs));
  if (end - start < MIN_SPAN_MS) {
    const extra = (MIN_SPAN_MS - (end - start)) / 2;
    start -= extra;
    end += extra;
  }
  const pad = (end - start) * 0.02;
  start -= pad;
  end += pad;
  const span = end - start;
  const lanesByKey = new Map<string, RunTimelineLane>();
  const laneOrder: string[] = [];
  const bars: RunTimelineBar[] = [];
  for (const item of items) {
    const { run, startMs, endMs } = item;
    const agentKey = run.agent_id || run.agent || "__unknown__";
    const agentName = run.agent || t("未知智能体");
    let lane = lanesByKey.get(agentKey);
    if (!lane) {
      lane = { agentKey, agentName, bars: [] };
      lanesByKey.set(agentKey, lane);
      laneOrder.push(agentKey);
    }
    const durationSeconds = Math.max(0, Math.round((endMs - startMs) / 1000));
    const bar: RunTimelineBar = {
      runId: run.run_id,
      run,
      agentKey,
      agentName,
      status: run.status || "",
      startMs,
      endMs,
      durationSeconds,
      leftPct: Math.max(0, Math.min(100, ((startMs - start) / span) * 100)),
      widthPct: Math.max(0, ((endMs - startMs) / span) * 100),
      startLabel: labelFor(startMs, span),
      endLabel: labelFor(endMs, span),
    };
    lane.bars.push(bar);
    bars.push(bar);
  }
  const times = tickTimes(start, end);
  const ticks = (times.length ? times : [start + span / 2]).map((t) => ({
    leftPct: Math.max(0, Math.min(100, ((t - start) / span) * 100)),
    label: labelFor(t, span),
  }));
  return {
    startMs: start,
    endMs: end,
    lanes: laneOrder.map((key) => lanesByKey.get(key) as RunTimelineLane),
    ticks,
    totalRuns: bars.length,
  };
}

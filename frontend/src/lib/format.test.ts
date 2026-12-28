import { describe, expect, it } from "vitest";
import { fmtDur, fmtFailRate, fmtNum, fmtPct, fmtRate, fmtUnitPrice, fmtUsd, foldFailureWeekly, foldWeekly, isoWeekStart, lagText, unpricedLabel, waitedText, weekdays } from "./format";
import type { DailyUsage, FailureDay, UsageReport } from "./types";

function day(date: string, patch: Partial<DailyUsage> = {}): DailyUsage {
  return {
    date,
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
    ...patch,
  };
}

describe("数字格式", () => {
  it("Token 用 K / M / B", () => {
    expect(fmtNum(999)).toBe("999");
    expect(fmtNum(1500)).toBe("1.5K");
    expect(fmtNum(2_500_000)).toBe("2.5M");
    expect(fmtNum(2_900_000_000)).toBe("2.9B");
    expect(fmtNum(null)).toBe("0");
  });

  it("金额小于一分钱时给 4 位小数", () => {
    expect(fmtUsd(0)).toBe("$0.00");
    expect(fmtUsd(0.0032)).toBe("$0.0032");
    expect(fmtUsd(280.356)).toBe("$280.36");
  });

  it("单价去掉二进制尾巴，不按两位小数抹平", () => {
    expect(fmtRate(0.8599999999999999)).toBe("0.86");
    expect(fmtRate(0.7999999999999999)).toBe("0.8");
    expect(fmtRate(0.036)).toBe("0.036");
    expect(fmtRate(0.01125)).toBe("0.01125");
    expect(fmtRate(0)).toBe("0");
    expect(fmtUnitPrice(0.036)).toBe("$0.036");
  });

  it("比例不带多余的小数点 0", () => {
    expect(fmtPct(0)).toBe("0%");
    expect(fmtPct(0.719)).toBe("72%");
    expect(fmtPct(0.042)).toBe("4.2%");
  });

  it("时长按 s / m / h / d 取整", () => {
    expect(fmtDur(42)).toBe("42s");
    expect(fmtDur(90)).toBe("2m");
    expect(fmtDur(15.5 * 3600)).toBe("15.5h");
    expect(fmtDur(2 * 86400)).toBe("2.0d");
  });
});

describe("周口径", () => {
  it("isoWeekStart 取当周周一（周日算上一周）", () => {
    expect(isoWeekStart("2026-10-14")).toBe("2026-10-12"); // 周三
    expect(isoWeekStart("2026-10-12")).toBe("2026-10-12"); // 周一
    expect(isoWeekStart("2026-10-18")).toBe("2026-10-12"); // 周日
  });

  it("foldWeekly 把同一周的日合起来，字段逐项相加", () => {
    const daily: DailyUsage[] = [
      day("2026-10-12", { total_tokens: 100, input_tokens: 40, cost_usd: 1.5, tasks: 2, cancelled_tasks: 1, run_seconds: 60, failed_tasks: 1 }),
      day("2026-10-13", { total_tokens: 300, input_tokens: 60, cost_usd: 2.5, tasks: 3, run_seconds: 120, failed_tasks: 0 }),
      day("2026-10-19", { total_tokens: 500, tasks: 1 }),
    ];
    const weeks = foldWeekly(daily);
    expect(weeks).toHaveLength(2);
    const first = weeks.find((w) => w.date === "2026-10-12")!;
    expect(first.total_tokens).toBe(400);
    expect(first.input_tokens).toBe(100);
    expect(first.cost_usd).toBe(4);
    expect(first.tasks).toBe(5);
    expect(first.run_seconds).toBe(180);
    expect(first.failed_tasks).toBe(1);
    expect(first.cancelled_tasks).toBe(1);
    expect(weeks.find((w) => w.date === "2026-10-19")!.total_tokens).toBe(500);
  });

  it("weekdays 按周一到周日固定顺序汇总运行时长", () => {
    const buckets = weekdays([day("2026-10-12", { run_seconds: 60 }), day("2026-10-18", { run_seconds: 30 })]);
    expect(buckets.map((b) => b.name)).toEqual(["周一", "周二", "周三", "周四", "周五", "周六", "周日"]);
    expect(buckets[0].seconds).toBe(60); // 周一
    expect(buckets[6].seconds).toBe(30); // 周日
    expect(buckets.slice(1, 6).every((b) => b.seconds === 0)).toBe(true);
  });
});

describe("错误口径", () => {
  it("失败率的分母只有完成 + 失败，分母为 0 时给「—」", () => {
    expect(fmtFailRate(7, 19)).toBe("37%");
    expect(fmtFailRate(1, 300)).toBe("0.3%"); // 低于 10% 保留一位小数
    expect(fmtFailRate(0, 0)).toBe("—"); // 没跑过不等于 0% 健康
    expect(fmtFailRate(0, 12)).toBe("0%");
  });

  it("按周折叠失败数、分母与分类，同周相加", () => {
    const daily: FailureDay[] = [
      { date: "2026-10-12", failed: 2, total: 10, classes: { runtime: 2 } },
      { date: "2026-10-13", failed: 1, total: 5, classes: { auth: 1 } },
      { date: "2026-10-19", failed: 3, total: 4, classes: { runtime: 3 } },
    ];
    const weeks = foldFailureWeekly(daily);
    expect(weeks).toHaveLength(2);
    const first = weeks[0];
    expect(first.date).toBe("2026-10-12");
    expect(first.failed).toBe(3);
    expect(first.total).toBe(15);
    expect(first.classes).toEqual({ runtime: 2, auth: 1 });
  });
});

describe("待处理时长", () => {
  it("按小时 / 天给出文案，now 可注入", () => {
    const now = Date.parse("2026-10-14T12:00:00Z");
    expect(waitedText("2026-10-14T07:00:00Z", now)).toBe("5 小时");
    expect(waitedText("2026-10-12T12:00:00Z", now)).toBe("2 天");
    expect(waitedText("2026-10-14T13:00:00Z", now)).toBe(""); // 未来时间不出文案
  });
});

describe("数据落后时长", () => {
  it("按秒 / 分钟 / 小时 / 天给粒度，负数按 0 处理", () => {
    expect(lagText(0)).toBe("0 秒");
    expect(lagText(45)).toBe("45 秒");
    expect(lagText(90)).toBe("2 分钟");
    expect(lagText(3600)).toBe("1.0 小时");
    expect(lagText(86400 * 2)).toBe("2 天");
    expect(lagText(-10)).toBe("0 秒");
  });
});

describe("未维护价格提示", () => {
  const report = (unmapped: { key: string; tokens: number; ignored?: boolean }[], total: number) =>
    ({ unmapped_models: unmapped, totals: { total_tokens: total } }) as unknown as UsageReport;

  it("模型都有价格时不给提示", () => {
    expect(unpricedLabel(report([], 1_000))).toBe("");
  });

  it("带个数、未计入费用的 Token 与占窗口比例", () => {
    const u = report([{ key: "a/x", tokens: 600_000_000 }, { key: "b/y", tokens: 276_000_000 }], 10_000_000_000);
    expect(unpricedLabel(u)).toBe("2 个模型没有维护价格 · 876.0M Token 未计入费用（8.8%）");
  });

  it("窗口总量为 0 时不写占比", () => {
    expect(unpricedLabel(report([{ key: "a/x", tokens: 1_000 }], 0))).toBe("1 个模型没有维护价格 · 1.0K Token 未计入费用");
  });

  it("已标记不计价的模型不计入提醒", () => {
    const u = report(
      [
        { key: "a/x", tokens: 600_000_000 },
        { key: "b/y", tokens: 276_000_000, ignored: true },
      ],
      10_000_000_000,
    );
    expect(unpricedLabel(u)).toBe("1 个模型没有维护价格 · 600.0M Token 未计入费用（6%）");
  });

  it("全部标记不计价后不再提示", () => {
    expect(unpricedLabel(report([{ key: "b/y", tokens: 100, ignored: true }], 1_000))).toBe("");
  });
});

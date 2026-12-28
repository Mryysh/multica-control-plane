import { describe, expect, it } from "vitest";
import { DV_OTHER, dvCat, sharePercent, sharePercents, topWithOther } from "./share";

describe("占比与构成工具", () => {
  it("占比按四舍五入取整，分母为 0 返回 0", () => {
    expect(sharePercent(1, 3)).toBe(33);
    expect(sharePercent(2, 3)).toBe(67);
    expect(sharePercent(5, 0)).toBe(0);
    expect(sharePercent(5, -1)).toBe(0);
  });

  it("互斥分段整数百分比合计严格为 100（最大余数法）", () => {
    expect(sharePercents([16, 5, 3], 24)).toEqual([67, 21, 12]);
    expect(sharePercents([154, 118, 14], 286)).toEqual([54, 41, 5]);
    expect(sharePercents([0, 0], 0)).toEqual([0, 0]);
    expect(sharePercents([1, 1], 5)).toEqual([20, 20]);
  });

  it("定性色板按序取色，超出 10 项回落到中性灰", () => {
    expect(dvCat(0)).toBe("var(--dv-cat-1)");
    expect(dvCat(9)).toBe("var(--dv-cat-10)");
    expect(dvCat(10)).toBe("var(--dv-cat-other)");
    expect(dvCat(-1)).toBe("var(--dv-cat-other)");
  });

  it("Top-N + 其他：按值降序保留前 N 项，其余聚合为中性灰其他", () => {
    const rows = [
      { name: "a", n: 5 },
      { name: "b", n: 3 },
      { name: "c", n: 1 },
      { name: "zero", n: 0 },
    ];
    const segs = topWithOther(rows, 2, (r) => r.n, (r, i) => ({ key: r.name, label: r.name, value: r.n, color: dvCat(i) }));
    expect(segs.map((s) => s.key)).toEqual(["a", "b", "__other__"]);
    expect(segs[2]).toMatchObject({ label: "其他", value: 1, color: DV_OTHER });
    // 不超过 N 项时不产生「其他」
    expect(topWithOther(rows, 4, (r) => r.n, (r, i) => ({ key: r.name, label: r.name, value: r.n, color: dvCat(i) }))).toHaveLength(3);
  });
});

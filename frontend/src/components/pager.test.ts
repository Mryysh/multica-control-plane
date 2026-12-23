import { describe, expect, it } from "vitest";
import { pageItems } from "./pager";

describe("分页页码", () => {
  it("页数不多时全部列出", () => {
    expect(pageItems(1, 5)).toEqual([1, 2, 3, 4, 5]);
  });

  it("第一页：1 2 3 4 … 最后", () => {
    expect(pageItems(1, 46)).toEqual([1, 2, 3, 4, "…", 46]);
  });

  it("中间页：首 … 前后各一页 … 尾", () => {
    expect(pageItems(23, 46)).toEqual([1, "…", 22, 23, 24, "…", 46]);
  });

  it("末页：首 … 最后几页", () => {
    expect(pageItems(46, 46)).toEqual([1, "…", 43, 44, 45, 46]);
  });

  it("只有一页时不出现省略号", () => {
    expect(pageItems(1, 1)).toEqual([1]);
  });
});

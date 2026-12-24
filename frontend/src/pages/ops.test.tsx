import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { StatusTag } from "./ops";

describe("运维状态标签", () => {
  it("四档都有中文文案，不用英文状态词", () => {
    const html = ["ok", "warn", "bad", "unknown"]
      .map((s) => renderToStaticMarkup(<StatusTag status={s} />))
      .join("");
    for (const label of ["正常", "关注", "异常", "未知"]) {
      expect(html).toContain(label);
    }
    expect(html).not.toContain(">ok<");
  });

  it("异常用 destructive，未知用 muted，不和正常同色", () => {
    expect(renderToStaticMarkup(<StatusTag status="bad" />)).toContain("text-destructive");
    expect(renderToStaticMarkup(<StatusTag status="unknown" />)).toContain("bg-muted");
    expect(renderToStaticMarkup(<StatusTag status="ok" />)).toContain("text-success");
  });
});

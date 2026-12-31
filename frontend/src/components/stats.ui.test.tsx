// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AttentionNote } from "./stats";
import type { UsageReport } from "../lib/types";

afterEach(cleanup);

describe("需要关注告警跳转", () => {
  it("告警分别跳运行时离线筛选、统计错误页签与价目未映射清单", () => {
    const onNavigate = vi.fn();
    const report = {
      totals: { failed_tasks: 3, total_tokens: 1000 },
      runtime: { offline: 5 },
      tasks_without_usage: 0,
      // unpricedLabel 读 unmapped_models 中未忽略的模型与 Token 数。
      unmapped_models: [{ key: "model-x", tokens: 200, ignored: false }],
    } as unknown as UsageReport;
    render(<AttentionNote u={report} onNavigate={onNavigate} />);
    fireEvent.click(screen.getByRole("button", { name: "5 台运行时离线" }));
    expect(onNavigate).toHaveBeenCalledWith("runtimes", undefined, undefined, { status: "offline" });
    fireEvent.click(screen.getByRole("button", { name: "3 次运行失败" }));
    expect(onNavigate).toHaveBeenCalledWith("stats", undefined, "errors", undefined);
    fireEvent.click(screen.getByRole("button", { name: /个模型没有维护价格/ }));
    expect(onNavigate).toHaveBeenCalledWith("prices", undefined, undefined, { focus: "unmapped" });
  });

  it("不展示没有对应筛选落点的未上报用量告警", () => {
    const report = {
      totals: { failed_tasks: 0, total_tokens: 1000 },
      runtime: { offline: 0 },
      tasks_without_usage: 3,
      unmapped_models: [],
    } as unknown as UsageReport;
    const { container } = render(<AttentionNote u={report} onNavigate={() => {}} />);
    expect(container.textContent).not.toContain("未上报用量");
  });
});

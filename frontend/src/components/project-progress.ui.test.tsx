// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ProjectProgressPanel } from "./project-progress";

vi.mock("../lib/api", () => ({
  getJSON: vi.fn(async () => ({
    progress: { scope: 8, completed: 7, started: 1, unstarted: 0, cancelled: 0, percent: 87, unit: "个任务" },
    by_assignee: [{ assignee_type: "agent", assignee_id: "a-1", name: "智能体甲", scope: 5, completed: 5, started: 0 }],
    by_label: [],
    history: [],
    forecast: null,
  })),
}));

afterEach(cleanup);

describe("项目进度面板跳转", () => {
  it("查看项目用量跳到统计页并按项目分类搜索项目名", async () => {
    const onNavigate = vi.fn();
    render(<ProjectProgressPanel id="p-1" title="项目甲" onNavigate={onNavigate} />);
    const btn = await screen.findByRole("button", { name: "查看这个项目的用量" });
    fireEvent.click(btn);
    expect(onNavigate).toHaveBeenCalledWith("stats", "项目甲", "usage", { dim: "project", project_id: "p-1" });
  });
});

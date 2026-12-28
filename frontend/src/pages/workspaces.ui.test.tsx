// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { WorkspacesPage } from "./workspaces";

class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}
(globalThis as unknown as { ResizeObserver: typeof ResizeObserverStub }).ResizeObserver = ResizeObserverStub;

const data = vi.hoisted(() => ({
  items: [
    {
      id: "ws-1",
      name: "工作区甲",
      slug: "ws-a",
      project_count: 2,
      agent_count: 3,
      member_count: 4,
      issue_count: 5,
      recent_issues: 1,
      recent_runs: 6,
      last_task_at: "2026-12-20T10:00:00Z",
      active: true,
    },
  ],
}));

vi.mock("../lib/useLoad", () => ({
  useLoad: () => ({ data, error: "", loading: false, retry: () => {} }),
}));

beforeEach(() => {
  window.scrollTo = vi.fn();
});
afterEach(cleanup);

describe("工作区行跳转", () => {
  it("点击行跳到统计页并切到按工作区分类", () => {
    const onNavigate = vi.fn();
    render(<WorkspacesPage days={30} reload={0} noCache={false} query="" onQuery={() => {}} onNavigate={onNavigate} />);
    fireEvent.click(screen.getByText("工作区甲"));
    expect(onNavigate).toHaveBeenCalledWith("stats", "工作区甲", "usage", { dim: "workspace" });
  });
});

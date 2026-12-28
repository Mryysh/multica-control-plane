// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AuditPage } from "./audit";

class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}
(globalThis as unknown as { ResizeObserver: typeof ResizeObserverStub }).ResizeObserver = ResizeObserverStub;

const fixture = vi.hoisted(() => ({
  items: [
    {
      id: 1,
      created_at: "2026-12-24T06:30:12Z",
      actor: "admin",
      entry: "password",
      action: "login",
      object: "管理后台",
      reason: "",
      result: "success",
      detail: "",
      request_id: "req-1",
      remote_ip: "127.0.0.1",
    },
  ],
  total: 1,
  limit: 10,
  offset: 0,
  counts: { success: 1, failed: 0, denied: 0, pending: 0 },
  actions: [{ code: "login", label: "登录" }],
}));

vi.mock("../lib/useLoad", () => ({
  useLoad: () => ({ data: fixture, error: "", loading: false, retry: () => {} }),
}));

beforeEach(() => window.history.replaceState({}, "", "/?p=audit"));
afterEach(cleanup);

describe("操作日志筛选工具栏", () => {
  it("顺序为搜索 → 操作类型 → 结果 → 时间范围，时间范围下拉不带搜索框，默认 10 条/页", () => {
    render(<AuditPage tick={0} />);
    expect(screen.getByRole("button", { name: "10 条/页" })).toBeTruthy();
    const search = screen.getByPlaceholderText("搜索操作人 / 对象 / 请求编号");
    const action = screen.getByRole("button", { name: "操作类型" });
    const resultAll = screen.getByRole("button", { name: "全部" });
    const range = screen.getByRole("button", { name: "时间范围" });
    const follows = (a: Element, b: Element) =>
      Boolean(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING);
    expect(follows(search, action)).toBe(true);
    expect(follows(action, resultAll)).toBe(true);
    expect(follows(resultAll, range)).toBe(true);

    fireEvent.click(range);
    const listbox = screen.getByRole("listbox", { name: "时间范围" });
    expect(listbox.parentElement?.querySelector("input")).toBeNull();
    expect(screen.getAllByRole("option")).toHaveLength(4);
    fireEvent.click(screen.getByRole("option", { name: "近 30 天" }));
    expect(screen.getByRole("button", { name: "时间范围" }).textContent).toContain("近 30 天");
  });
});

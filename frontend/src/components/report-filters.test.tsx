// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { FilterOptions } from "../lib/types";
import { ReportFilterControls } from "./report-filters";

const options: FilterOptions = {
  projects: [
    { id: "10000000-0000-0000-0000-000000000001", name: "Alpha 模块", workspace_id: "ws-a", workspace: "工作区甲" },
    { id: "10000000-0000-0000-0000-000000000002", name: "Beta 模块", workspace_id: "ws-b", workspace: "工作区乙" },
    { id: "10000000-0000-0000-0000-000000000003", name: "Gamma 模块", workspace_id: "ws-c", workspace: "工作区丙" },
  ],
  squads: [
    { id: "20000000-0000-0000-0000-000000000001", name: "Alpha Squad", workspace_id: "ws-a", workspace: "工作区甲" },
    { id: "20000000-0000-0000-0000-000000000002", name: "Beta Squad", workspace_id: "ws-b", workspace: "工作区乙", archived: true },
    { id: "20000000-0000-0000-0000-000000000003", name: "Gamma Squad", workspace_id: "ws-c", workspace: "工作区丙" },
  ],
};

afterEach(cleanup);

describe("统计页筛选下拉", () => {
  it("支持按模块名称或工作区搜索，固定项保留，无匹配时给出提示", () => {
    const onProjectChange = vi.fn();
    render(
      <ReportFilterControls
        options={options}
        projectId=""
        squadId=""
        onProjectChange={onProjectChange}
        onSquadChange={() => {}}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "按模块筛选" }));
    const input = screen.getByLabelText("搜索模块或工作区");
    fireEvent.change(input, { target: { value: "工作区乙" } });
    expect(screen.queryByRole("option", { name: /Alpha 模块/ })).toBeNull();
    expect(screen.getByRole("option", { name: /全部模块/ })).toBeTruthy();
    const beta = screen.getByRole("option", { name: /Beta 模块/ });
    fireEvent.click(beta);
    expect(onProjectChange).toHaveBeenCalledWith("10000000-0000-0000-0000-000000000002");

    fireEvent.click(screen.getByRole("button", { name: "按模块筛选" }));
    fireEvent.change(screen.getByLabelText("搜索模块或工作区"), { target: { value: "不存在" } });
    expect(screen.getByText("没有匹配的模块")).toBeTruthy();
  });

  it("归属下拉支持搜索 Squad、回车选择、Escape 关闭，并显示归档与说明", () => {
    const onSquadChange = vi.fn();
    render(
      <ReportFilterControls
        options={options}
        projectId=""
        squadId=""
        onProjectChange={() => {}}
        onSquadChange={onSquadChange}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "按归属筛选" }));
    expect(screen.getByRole("option", { name: /仅独立智能体/ }).textContent).toContain("未归属 Squad 的运行");
    expect(screen.getByText("Squad")).toBeTruthy();
    const input = screen.getByLabelText("搜索 Squad 或工作区");
    fireEvent.change(input, { target: { value: "工作区乙" } });
    expect(screen.getByRole("option", { name: /Beta Squad/ }).textContent).toContain("已归档");
    expect(screen.getByRole("option", { name: /全部归属/ })).toBeTruthy();
    fireEvent.keyDown(input, { key: "Enter" });
    expect(onSquadChange).toHaveBeenCalledWith("20000000-0000-0000-0000-000000000002");

    fireEvent.click(screen.getByRole("button", { name: "按归属筛选" }));
    fireEvent.keyDown(screen.getByLabelText("搜索 Squad 或工作区"), { key: "Escape" });
    expect(screen.queryByRole("listbox", { name: "按归属筛选" })).toBeNull();
  });

  it("键盘上下键在候选中移动并支持回退", () => {
    const onProjectChange = vi.fn();
    render(
      <ReportFilterControls
        options={options}
        projectId=""
        squadId=""
        onProjectChange={onProjectChange}
        onSquadChange={() => {}}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "按模块筛选" }));
    const input = screen.getByLabelText("搜索模块或工作区");
    fireEvent.change(input, { target: { value: "模块" } });
    fireEvent.keyDown(input, { key: "ArrowDown" });
    fireEvent.keyDown(input, { key: "ArrowUp" });
    fireEvent.keyDown(input, { key: "Enter" });
    expect(onProjectChange).toHaveBeenCalledWith("10000000-0000-0000-0000-000000000001");
  });

  it("模块与归属按工作区联动，仅独立智能体不限制模块", () => {
    const common = { options, onProjectChange: () => {}, onSquadChange: () => {} };
    const { rerender } = render(<ReportFilterControls {...common} projectId="" squadId="20000000-0000-0000-0000-000000000002" />);
    fireEvent.click(screen.getByRole("button", { name: "按模块筛选" }));
    expect(screen.getByRole("option", { name: /Beta 模块/ })).toBeTruthy();
    expect(screen.queryByRole("option", { name: /Alpha 模块/ })).toBeNull();
    expect(screen.queryByRole("option", { name: /Gamma 模块/ })).toBeNull();
    fireEvent.keyDown(screen.getByLabelText("搜索模块或工作区"), { key: "Escape" });

    rerender(<ReportFilterControls {...common} projectId="10000000-0000-0000-0000-000000000001" squadId="" />);
    fireEvent.click(screen.getByRole("button", { name: "按归属筛选" }));
    expect(screen.getByRole("option", { name: /Alpha Squad/ })).toBeTruthy();
    expect(screen.queryByRole("option", { name: /Beta Squad/ })).toBeNull();
    expect(screen.getByRole("option", { name: /仅独立智能体/ })).toBeTruthy();
    fireEvent.keyDown(screen.getByLabelText("搜索 Squad 或工作区"), { key: "Escape" });

    rerender(<ReportFilterControls {...common} projectId="" squadId="__standalone__" />);
    fireEvent.click(screen.getByRole("button", { name: "按模块筛选" }));
    expect(screen.getByRole("option", { name: /Alpha 模块/ })).toBeTruthy();
    expect(screen.getByRole("option", { name: /Beta 模块/ })).toBeTruthy();
    expect(screen.getByRole("option", { name: /Gamma 模块/ })).toBeTruthy();
  });
});

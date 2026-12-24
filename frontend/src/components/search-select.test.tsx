// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SearchSelect, type SearchSelectOption } from "./search-select";

afterEach(cleanup);

const options: SearchSelectOption[] = Array.from({ length: 12 }, (_, i) => ({
  value: "v" + i,
  label: "分类" + (i + 1),
}));

describe("可搜索下拉", () => {
  it("打开后可按关键词过滤并选择，按钮显示当前值", () => {
    const onChange = vi.fn();
    render(
      <SearchSelect
        ariaLabel="选择分类"
        value="v0"
        valueLabel="分类1"
        searchPlaceholder="搜索分类"
        emptyText="没有匹配"
        options={options}
        onChange={onChange}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "选择分类" }));
    expect(screen.getByRole("listbox", { name: "选择分类" })).toBeTruthy();
    fireEvent.change(screen.getByLabelText("搜索分类"), { target: { value: "分类8" } });
    expect(screen.queryByRole("option", { name: /分类1/ })).toBeNull();
    fireEvent.click(screen.getByRole("option", { name: /分类8/ }));
    expect(onChange).toHaveBeenCalledWith("v7");
  });

  it("有置顶项与搜索无结果时显示空态", () => {
    render(
      <SearchSelect
        ariaLabel="选择分类"
        value="all"
        valueLabel="全部分类"
        searchPlaceholder="搜索分类"
        emptyText="没有匹配"
        pinnedOptions={[{ value: "all", label: "全部分类" }]}
        options={options}
        onChange={() => {}}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "选择分类" }));
    expect(screen.getByRole("option", { name: /全部分类/ })).toBeTruthy();
    fireEvent.change(screen.getByLabelText("搜索分类"), { target: { value: "不存在" } });
    expect(screen.getByText("没有匹配")).toBeTruthy();
  });

  it("短列表（≤8 项）不显示搜索框，方向键与回车仍可选择，Escape 关闭", () => {
    const onChange = vi.fn();
    render(
      <SearchSelect
        ariaLabel="选择时间范围"
        value="v0"
        valueLabel="分类1"
        options={options.slice(0, 4)}
        onChange={onChange}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "选择时间范围" }));
    const listbox = screen.getByRole("listbox", { name: "选择时间范围" });
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(screen.getAllByRole("option")).toHaveLength(4);
    fireEvent.keyDown(listbox, { key: "ArrowDown" });
    fireEvent.keyDown(listbox, { key: "Enter" });
    expect(onChange).toHaveBeenCalledWith("v1");

    fireEvent.click(screen.getByRole("button", { name: "选择时间范围" }));
    fireEvent.keyDown(screen.getByRole("listbox", { name: "选择时间范围" }), { key: "Escape" });
    expect(screen.queryByRole("listbox", { name: "选择时间范围" })).toBeNull();
  });
});

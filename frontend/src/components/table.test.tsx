// @vitest-environment jsdom
import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeAll, describe, expect, it, vi } from "vitest";
import { PagedTable, type Col } from "./table";

// jsdom 不实现 ResizeObserver，这里补一个空实现给单元格溢出检测用。
beforeAll(() => {
  if (!("ResizeObserver" in globalThis)) {
    class ResizeObserverStub {
      observe() {}
      unobserve() {}
      disconnect() {}
    }
    Object.defineProperty(globalThis, "ResizeObserver", { value: ResizeObserverStub });
  }
});

type Row = { id: string; name: string; count: number };
const cols: Col<Row>[] = [
  { key: "name", label: "名称", cell: (x) => x.name },
  { key: "count", label: "数量", sort: (x) => x.count, align: "right", cell: (x) => String(x.count) },
];
const rows: Row[] = [
  { id: "1", name: "a", count: 2 },
  { id: "2", name: "b", count: 1 },
];

describe("PagedTable 可访问排序", () => {
  it("排序后在表头写入 aria-sort", () => {
    render(<PagedTable rows={rows} rowKey={(x) => x.id} cols={cols} />);
    const button = screen.getByRole("button", { name: /数量/ });
    fireEvent.click(button);
    const th = button.closest("th");
    expect(th?.getAttribute("aria-sort")).toBe("descending");
    fireEvent.click(button);
    expect(th?.getAttribute("aria-sort")).toBe("ascending");
  });

  it("可指定初始排序并回调排序变化，表头箭头与默认行序一致", () => {
    const onSortChange = vi.fn();
    const { container } = render(
      <PagedTable
        rows={rows}
        rowKey={(x) => x.id}
        cols={cols}
        initialSort={{ key: "count", dir: "asc" }}
        onSortChange={onSortChange}
      />,
    );
    const button = within(container).getByRole("button", { name: /数量/ });
    expect(button.closest("th")?.getAttribute("aria-sort")).toBe("ascending");
    const names = () => [...container.querySelectorAll("tbody tr td:first-child")].map((td) => td.textContent);
    expect(names()).toEqual(["b", "a"]);
    fireEvent.click(button);
    expect(button.closest("th")?.getAttribute("aria-sort")).toBe("descending");
    expect(names()).toEqual(["a", "b"]);
    expect(onSortChange).toHaveBeenLastCalledWith({ key: "count", dir: "desc" });
  });

  it("表头与单元格使用饱满排版：13px/500 表头、14px 表体、16px 横向留白", () => {
    const { container } = render(<PagedTable rows={rows} rowKey={(x) => x.id} cols={cols} />);
    expect(container.querySelector("table")?.className).toContain("text-body");
    const th = container.querySelector("thead th");
    expect(th?.className).toContain("px-4");
    expect(th?.className).toContain("py-3");
    expect(th?.className).toContain("font-medium");
    const td = container.querySelector("tbody td");
    expect(td?.className).toContain("px-4");
    expect(td?.className).toContain("py-3.5");
  });

  it("表格使用圆角细边框容器、问号说明图标与有标题的操作列", () => {
    const hinted: Col<Row>[] = [{ key: "name", label: "名称", hint: "名称口径", cell: (x) => x.name }, ...cols];
    const { container } = render(
      <PagedTable
        rows={rows}
        rowKey={(x) => x.id}
        cols={hinted}
        rowActions={(x) => [{ label: "复制名称", value: x.name }]}
      />,
    );
    const wrap = container.querySelector(".overflow-x-auto");
    expect(wrap?.className).toContain("rounded-xl");
    expect(wrap?.className).toContain("border");
    expect(wrap?.className).not.toContain("max-h-");
    expect(wrap?.className).not.toContain("overflow-auto");
    expect(wrap?.className).not.toContain("overflow-y-");
    const firstTh = container.querySelector("thead th");
    expect(firstTh?.className).not.toContain("sticky");
    expect(firstTh?.firstElementChild?.className).toContain("items-center");
    const tip = firstTh?.querySelector("[data-focus-ring]");
    expect(tip?.getAttribute("aria-label")).toBe("名称口径");
    const tipIcon = tip?.querySelector("svg");
    expect(tipIcon?.getAttribute("aria-hidden")).toBe("true");
    expect(tipIcon?.getAttribute("class")).toMatch(/circle-(help|question)/);
    expect(screen.getByRole("columnheader", { name: "操作" })).toBeTruthy();
    expect(screen.getAllByRole("button", { name: "更多操作" }).length).toBeGreaterThan(0);
    expect(screen.queryByText("···")).toBeNull();
  });

  it("空数据支持自定义空态，可点行支持键盘 Enter 触发", () => {
    render(<PagedTable rows={[]} cols={cols} empty={<div>自定义空态</div>} />);
    expect(screen.getByText("自定义空态")).toBeTruthy();
    const onRow = vi.fn();
    const { container } = render(<PagedTable rows={rows} cols={cols} rowKey={(x) => x.id} onRow={onRow} />);
    const tr = container.querySelector("tbody tr") as HTMLElement;
    expect(tr.getAttribute("tabindex")).toBe("0");
    fireEvent.keyDown(tr, { key: "Enter" });
    expect(onRow).toHaveBeenCalledWith(rows[0]);
  });

  it("行操作菜单挂在 body 上，不撑出表格容器滚动", () => {
    const { container } = render(
      <PagedTable
        rows={rows}
        rowKey={(x) => x.id}
        cols={cols}
        rowActions={(x) => [{ label: "复制名称", value: x.name }]}
      />,
    );
    const wrap = container.querySelector(".overflow-x-auto");
    fireEvent.click(within(container).getAllByRole("button", { name: "更多操作" })[0]);
    const menu = screen.getByRole("menu");
    expect(document.body.contains(menu)).toBe(true);
    expect(wrap?.contains(menu)).toBe(false);
    expect(screen.getByRole("menuitem", { name: "复制名称" })).toBeTruthy();
  });

  it("按分页条数完整展开，不做容器内纵向滚动", () => {
    const many: Row[] = Array.from({ length: 12 }, (_, i) => ({
      id: String(i + 1),
      name: "成员 " + (i + 1),
      count: i,
    }));
    const { container } = render(
      <PagedTable rows={many} rowKey={(x) => x.id} cols={cols} exportName="成员" csv={(x) => [x.name]} />,
    );
    expect(container.querySelectorAll("tbody tr")).toHaveLength(10);
    const q = within(container);
    const nav = q.getByRole("navigation", { name: "分页" });
    expect(nav.className).toContain("mt-4");
    expect(nav.className).not.toContain("border-t");
    expect(q.getByRole("button", { name: /导出 CSV/ }).className).toContain("h-8");
    // 导出是次要动作：每屏只留一个主操作，次操作使用描边按钮。
    expect(q.getByRole("button", { name: /导出 CSV/ }).className).toContain("bg-card");
    expect(q.getByRole("button", { name: /导出 CSV/ }).className).not.toContain("bg-foreground");
    expect(q.getByRole("button", { name: /10 条\/页/ }).className).toContain("h-8");
    expect(q.getByRole("button", { name: "下一页" }).className).toContain("h-8");
    fireEvent.click(q.getByRole("button", { name: "下一页" }));
    expect(container.querySelectorAll("tbody tr")).toHaveLength(2);
    expect(q.getByText("共 12 条数据")).toBeTruthy();
  });
});

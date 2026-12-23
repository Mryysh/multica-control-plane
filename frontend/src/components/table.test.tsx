// @vitest-environment jsdom
import { fireEvent, render, screen } from "@testing-library/react";
import { beforeAll, describe, expect, it } from "vitest";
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
});

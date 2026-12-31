// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Tabs } from "./tabs";

afterEach(cleanup);

describe("Tabs 键盘导航", () => {
  it("←/→/Home/End 在页签间切换并更新焦点", () => {
    const onChange = vi.fn();
    render(<Tabs label="视图" value="usage" options={[["usage", "用量"], ["errors", "错误"], ["runs", "运行"]]} onChange={onChange} />);
    const usage = screen.getByRole("tab", { name: "用量" });
    const errors = screen.getByRole("tab", { name: "错误" });
    expect(usage.getAttribute("tabindex")).toBe("0");
    expect(errors.getAttribute("tabindex")).toBe("-1");
    usage.focus();
    fireEvent.keyDown(usage, { key: "ArrowRight" });
    expect(onChange).toHaveBeenLastCalledWith("errors");
    fireEvent.keyDown(usage, { key: "End" });
    expect(onChange).toHaveBeenLastCalledWith("runs");
    fireEvent.keyDown(usage, { key: "Home" });
    expect(onChange).toHaveBeenLastCalledWith("usage");
  });
});

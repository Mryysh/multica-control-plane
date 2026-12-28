// @vitest-environment jsdom
import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { Modal } from "./console";

describe("Modal（Radix Dialog）", () => {
  it("渲染标题、描述与内容，关闭按钮与 Esc 都会触发 onClose", () => {
    const onClose = vi.fn();
    render(
      <Modal title="编辑权限" description="说明文字" onClose={onClose}>
        <p>弹窗内容</p>
      </Modal>,
    );
    expect(screen.getByRole("dialog")).toBeTruthy();
    expect(screen.getByText("编辑权限")).toBeTruthy();
    expect(screen.getByText("说明文字")).toBeTruthy();
    expect(screen.getByText("弹窗内容")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "关闭" }));
    expect(onClose).toHaveBeenCalledTimes(1);

    fireEvent.keyDown(document.body, { key: "Escape" });
    expect(onClose).toHaveBeenCalledTimes(2);
  });
});

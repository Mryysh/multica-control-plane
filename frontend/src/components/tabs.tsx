import { useRef, type KeyboardEvent } from "react";
import { cn } from "./ui";

// 页面级页签：改整页内容，形状与卡片内的药丸切换区分开（药丸只改一张卡）。
// 与 Multica 统计页同一套：文字页签 + 当前项下划线，不放按钮底色。
// 键盘：←/→/Home/End 在页签间移动，只有当前项进入 Tab 顺序（roving tabindex）。
export function Tabs<T extends string>({
  value,
  options,
  onChange,
  label,
}: {
  value: T;
  options: Array<[T, string]>;
  onChange: (v: T) => void;
  label: string;
}) {
  const listRef = useRef<HTMLDivElement>(null);
  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(e.key)) return;
    const tabs = Array.from(listRef.current?.querySelectorAll<HTMLButtonElement>('[role="tab"]') || []);
    const cur = tabs.findIndex((tab) => tab === document.activeElement);
    if (cur < 0) return;
    e.preventDefault();
    let next = cur;
    if (e.key === "ArrowLeft") next = (cur - 1 + tabs.length) % tabs.length;
    if (e.key === "ArrowRight") next = (cur + 1) % tabs.length;
    if (e.key === "Home") next = 0;
    if (e.key === "End") next = tabs.length - 1;
    onChange(options[next][0]);
    tabs[next].focus();
  }
  return (
    <div ref={listRef} role="tablist" aria-label={label} className="flex gap-5 border-b border-border" onKeyDown={onKeyDown}>
      {options.map(([k, text]) => {
        const active = k === value;
        return (
          <button
            key={k}
            type="button"
            role="tab"
            aria-selected={active}
            tabIndex={active ? 0 : -1}
            className={cn(
              "-mb-px border-b-2 px-0.5 pb-2 text-body transition-colors",
              active
                ? "border-brand font-medium text-foreground"
                : "border-transparent text-muted-foreground hover:text-foreground",
            )}
            onClick={() => onChange(k)}
          >
            {text}
          </button>
        );
      })}
    </div>
  );
}

import { cn } from "./ui";

// 页面级页签：改整页内容，形状与卡片内的药丸切换区分开（药丸只改一张卡）。
// 与 Multica 统计页同一套：文字页签 + 当前项下划线，不放按钮底色。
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
  return (
    <div role="tablist" aria-label={label} className="flex gap-5 border-b border-border">
      {options.map(([k, text]) => {
        const active = k === value;
        return (
          <button
            key={k}
            type="button"
            role="tab"
            aria-selected={active}
            className={cn(
              "-mb-px border-b-2 px-0.5 pb-2 text-body",
              active
                ? "border-primary font-medium text-foreground"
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

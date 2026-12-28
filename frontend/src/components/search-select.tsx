import { t } from "../i18n";
import { Fragment, useEffect, useRef, useState, type ReactNode } from "react";
import { Check, ChevronDown, Search, X } from "lucide-react";
import { Button } from "./button";
import { cn } from "./ui";

export type SearchSelectOption = {
  value: string;
  label: string;
  hint?: string;
  icon?: ReactNode;
  group?: string;
};

// 可搜索下拉与普通下拉共用同一组件：
// 选项多或长列表（项目 / 归属 / 操作类型等）才需要搜索框；固定短列表（时间范围、分类方式，
// 总数不超过 8 项）只做单选，不渲染搜索框，避免「4 个日期选项下面还带搜索框」的反直觉形态。
// 两种形态都支持上下键 / 回车选择与 Esc 关闭；不传 searchable 时按选项总数自动判断。
const SEARCHABLE_MIN_OPTIONS = 9;

export function SearchSelect({
  ariaLabel,
  value,
  valueLabel,
  valueIcon,
  searchPlaceholder,
  emptyText = t("没有匹配项"),
  searchable,
  pinnedOptions = [],
  options,
  onChange,
}: {
  ariaLabel: string;
  value: string;
  valueLabel: string;
  valueIcon?: ReactNode;
  searchPlaceholder?: string;
  emptyText?: string;
  /** 显式指定是否显示搜索框；不传时选项总数 ≥ 9 才显示。 */
  searchable?: boolean;
  pinnedOptions?: SearchSelectOption[];
  options: SearchSelectOption[];
  onChange: (value: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [activeIndex, setActiveIndex] = useState(0);
  const boxRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const showSearch = searchable ?? pinnedOptions.length + options.length >= SEARCHABLE_MIN_OPTIONS;
  const keyword = showSearch ? query.trim().toLowerCase() : "";
  const filtered = keyword
    ? options.filter((item) => [item.label, item.hint || "", item.group || ""].join(" ").toLowerCase().includes(keyword))
    : options;
  const selectable = [...pinnedOptions, ...filtered];
  const navigable = keyword ? filtered : selectable;

  const focusTrigger = () => {
    boxRef.current?.querySelector<HTMLButtonElement>('button[aria-haspopup="listbox"]')?.focus();
  };
  const openMenu = () => {
    const all = [...pinnedOptions, ...options];
    const selected = all.findIndex((item) => item.value === value);
    setQuery("");
    setActiveIndex(selected >= 0 ? selected : 0);
    setOpen(true);
  };
  const closeMenu = () => setOpen(false);
  const choose = (item: SearchSelectOption | undefined) => {
    if (!item) return;
    onChange(item.value);
    closeMenu();
    focusTrigger();
  };

  useEffect(() => {
    if (!open) return;
    // 有搜索框时聚焦输入框；普通下拉没有输入框，把焦点放到列表上，方向键与回车才可用。
    if (showSearch) inputRef.current?.focus();
    else listRef.current?.focus();
    const onDown = (event: MouseEvent) => {
      if (boxRef.current && !boxRef.current.contains(event.target as Node)) setOpen(false);
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setOpen(false);
        focusTrigger();
      }
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open, showSearch]);

  useEffect(() => {
    if (!open) return;
    const el = listRef.current?.querySelector<HTMLElement>('[data-active="true"]');
    if (el && typeof el.scrollIntoView === "function") el.scrollIntoView({ block: "nearest" });
  }, [activeIndex, open]);

  const onSearchKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      if (navigable.length) setActiveIndex((prev) => (prev + 1) % navigable.length);
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      if (navigable.length) setActiveIndex((prev) => (prev - 1 + navigable.length) % navigable.length);
    } else if (event.key === "Enter") {
      event.preventDefault();
      choose(navigable[activeIndex] ?? navigable[0]);
    }
  };

  // 普通下拉（无搜索框）的键盘处理：焦点在 listbox 上。
  const onListKeyDown = (event: React.KeyboardEvent<HTMLDivElement>) => {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      if (navigable.length) setActiveIndex((prev) => (prev + 1) % navigable.length);
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      if (navigable.length) setActiveIndex((prev) => (prev - 1 + navigable.length) % navigable.length);
    } else if (event.key === "Enter") {
      event.preventDefault();
      choose(navigable[activeIndex] ?? navigable[0]);
    }
  };

  const renderOption = (item: SearchSelectOption, activeIdx: number, active: boolean, showGroup: boolean) => {
    const selected = item.value === value;
    return (
      <Fragment key={item.value || "all"}>
        {showGroup ? (
          <div role="presentation" className="px-2 pt-2 pb-1 text-micro font-medium text-muted-foreground">
            {item.group}
          </div>
        ) : null}
        <button
          type="button"
          role="option"
          aria-selected={selected}
          data-active={active ? "true" : undefined}
          className={cn(
            "flex w-full items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left text-label hover:bg-muted",
            active && "bg-muted",
            selected && active && "bg-muted",
            selected && !active && "bg-muted/60",
          )}
          onMouseEnter={() => setActiveIndex(activeIdx)}
          onClick={() => choose(item)}
        >
          <span className="flex min-w-0 items-start gap-2">
            {item.icon ? <span className="mt-0.5 shrink-0 text-muted-foreground">{item.icon}</span> : null}
            <span className="min-w-0">
              <span className="block truncate font-medium">{item.label}</span>
              {item.hint ? <span className="block truncate text-caption text-muted-foreground">{item.hint}</span> : null}
            </span>
          </span>
          {selected ? <Check className="size-3.5 shrink-0 text-foreground" /> : null}
        </button>
      </Fragment>
    );
  };

  return (
    <div className="relative" ref={boxRef}>
      <Button
        variant="outline"
        size="md"
        aria-label={ariaLabel}
        aria-expanded={open}
        aria-haspopup="listbox"
        title={valueLabel}
        onClick={() => (open ? closeMenu() : openMenu())}
      >
        {valueIcon}
        <span className="max-w-36 truncate">{valueLabel}</span>
        <ChevronDown className={cn("size-3.5 transition-transform", open && "rotate-180")} />
      </Button>
      {open ? (
        <div
          className={cn(
            "absolute left-0 z-30 mt-1 overflow-hidden rounded-lg border border-surface-border bg-popover shadow-[var(--floating-shadow)]",
            // 有搜索框时固定宽度放下输入框；普通下拉随选项自适应，避免在工具栏右端溢出。
            showSearch ? "w-72 max-w-[calc(100vw-2rem)]" : "w-max min-w-full max-w-[18rem]",
          )}
        >
          {showSearch ? (
            <div className="border-b border-border/70 p-1.5">
              <div className="relative">
                <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
                <input
                  ref={inputRef}
                  type="text"
                  value={query}
                  onChange={(event) => {
                    setQuery(event.target.value);
                    setActiveIndex(0);
                  }}
                  onKeyDown={onSearchKeyDown}
                  placeholder={searchPlaceholder || t("搜索")}
                  aria-label={searchPlaceholder || ariaLabel}
                  className="h-8 w-full rounded-md border border-surface-border bg-card pr-9 pl-8 text-label outline-none placeholder:text-muted-foreground focus:ring-2 focus:ring-ring"
                />
                {query ? (
                  <button
                    type="button"
                    aria-label={t("清除搜索")}
                    className="absolute top-1/2 right-1.5 flex size-5 -translate-y-1/2 items-center justify-center rounded-full bg-muted-foreground/70 text-card hover:bg-muted-foreground"
                    onMouseDown={(e) => e.preventDefault()}
                    onClick={() => {
                      setQuery("");
                      setActiveIndex(0);
                      inputRef.current?.focus();
                    }}
                  >
                    <X className="size-3" />
                  </button>
                ) : null}
              </div>
            </div>
          ) : null}
          <div
            ref={listRef}
            role="listbox"
            aria-label={ariaLabel}
            tabIndex={showSearch ? undefined : -1}
            onKeyDown={showSearch ? undefined : onListKeyDown}
            className="max-h-64 overflow-auto p-1 outline-none"
          >
            {pinnedOptions.map((item, index) => renderOption(item, index, !keyword && index === activeIndex, false))}
            {filtered.length > 0 ? (
              <>
                {pinnedOptions.length > 0 ? <div role="presentation" className="mx-1 my-1 border-t border-border/70" /> : null}
                {filtered.map((item, index) => {
                  const prevGroup = index > 0 ? filtered[index - 1].group : undefined;
                  const activeIdx = keyword ? index : pinnedOptions.length + index;
                  return renderOption(item, activeIdx, activeIdx === activeIndex, !!item.group && item.group !== prevGroup);
                })}
              </>
            ) : (
              <>
                {pinnedOptions.length > 0 ? <div role="presentation" className="mx-1 my-1 border-t border-border/70" /> : null}
                <div className="px-2 py-3 text-caption text-muted-foreground">{emptyText}</div>
              </>
            )}
          </div>
        </div>
      ) : null}
    </div>
  );
}

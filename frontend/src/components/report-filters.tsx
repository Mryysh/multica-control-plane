import { Fragment, useEffect, useRef, useState, type ReactNode } from "react";
import { Bot, Check, ChevronDown, FolderKanban, Search, Users, X } from "lucide-react";
import type { FilterOptions } from "../lib/types";
import { Button } from "./button";
import { cn } from "./ui";

type FilterOption = {
  value: string;
  label: string;
  hint?: string;
  icon?: ReactNode;
  group?: string;
};

function FilterDropdown({
  ariaLabel,
  value,
  valueLabel,
  valueIcon,
  searchPlaceholder,
  emptyText,
  pinnedOptions,
  options,
  onChange,
}: {
  ariaLabel: string;
  value: string;
  valueLabel: string;
  valueIcon: ReactNode;
  searchPlaceholder: string;
  emptyText: string;
  pinnedOptions: FilterOption[];
  options: FilterOption[];
  onChange: (value: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [activeIndex, setActiveIndex] = useState(0);
  const boxRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const keyword = query.trim().toLowerCase();
  const filtered = keyword
    ? options.filter((item) => [item.label, item.hint || "", item.group || ""].join(" ").toLowerCase().includes(keyword))
    : options;
  const selectable = [...pinnedOptions, ...filtered];
  const navigable = keyword ? filtered : selectable;

  const openMenu = () => {
    const all = [...pinnedOptions, ...options];
    const selected = all.findIndex((item) => item.value === value);
    setQuery("");
    setActiveIndex(selected >= 0 ? selected : 0);
    setOpen(true);
  };
  const closeMenu = () => setOpen(false);
  const choose = (item: FilterOption | undefined) => {
    if (!item) return;
    onChange(item.value);
    closeMenu();
  };

  useEffect(() => {
    if (!open) return;
    inputRef.current?.focus();
    const onDown = (event: MouseEvent) => {
      if (boxRef.current && !boxRef.current.contains(event.target as Node)) setOpen(false);
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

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

  const renderOption = (item: FilterOption, activeIdx: number, active: boolean, showGroup: boolean) => {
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
            <span className="mt-0.5 shrink-0 text-muted-foreground">{item.icon}</span>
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
        <div className="absolute left-0 z-30 mt-1 w-72 max-w-[calc(100vw-2rem)] overflow-hidden rounded-lg border border-surface-border bg-popover shadow-[var(--floating-shadow)]">
          <div className="border-b border-border/70 p-1.5">
            <div className="relative">
              <Search className="pointer-events-none absolute top-1/2 left-2 size-3.5 -translate-y-1/2 text-muted-foreground" />
              <input
                ref={inputRef}
                type="text"
                value={query}
                onChange={(event) => {
                  setQuery(event.target.value);
                  setActiveIndex(0);
                }}
                onKeyDown={onSearchKeyDown}
                placeholder={searchPlaceholder}
                aria-label={searchPlaceholder}
                className="h-8 w-full rounded-md border border-border bg-card pr-7 pl-7 text-label outline-none placeholder:text-muted-foreground focus:border-foreground/30"
              />
              {query ? (
                <button
                  type="button"
                  aria-label="清空搜索"
                  className="absolute top-1/2 right-1.5 -translate-y-1/2 rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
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
          <div ref={listRef} role="listbox" aria-label={ariaLabel} className="max-h-64 overflow-auto p-1">
            {pinnedOptions.map((item, index) => renderOption(item, index, !keyword && index === activeIndex, false))}
            {filtered.length > 0 ? (
              <>
                <div role="presentation" className="mx-1 my-1 border-t border-border/70" />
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

// 统计页顶部的模块与归属筛选，文案与 Multica 统计页一致；
// 数据量大时模块 / 小队可能跨多个工作区，下拉支持搜索、键盘选择与一键清除。
export function ReportFilterControls({
  options,
  projectId,
  squadId,
  onProjectChange,
  onSquadChange,
}: {
  options: FilterOptions | null;
  projectId: string;
  squadId: string;
  onProjectChange: (value: string) => void;
  onSquadChange: (value: string) => void;
}) {
  const projects = options?.projects || [];
  const squads = options?.squads || [];
  const selectedProject = projects.find((p) => p.id === projectId);
  const selectedSquad = squadId && squadId !== "__standalone__" ? squads.find((s) => s.id === squadId) : undefined;
  const projectWorkspace = selectedProject?.workspace_id || "";
  const squadWorkspace = selectedSquad?.workspace_id || "";
  // 模块与 Squad 都归属工作区：选了 Squad 只列同工作区模块，选了模块只列同工作区 Squad。
  // 仅独立智能体不属于具体工作区，不限制模块列表。
  const visibleProjects = squadWorkspace
    ? projects.filter((p) => !p.workspace_id || p.workspace_id === squadWorkspace)
    : projects;
  const visibleSquads = projectWorkspace
    ? squads.filter((s) => !s.workspace_id || s.workspace_id === projectWorkspace)
    : squads;
  const projectOptions: FilterOption[] = visibleProjects.map((p) => ({
    value: p.id,
    label: p.name,
    hint: p.workspace || undefined,
    icon: <FolderKanban className="size-3.5" />,
  }));
  const squadOptions: FilterOption[] = visibleSquads.map((s) => ({
    value: s.id,
    label: s.name,
    hint: [s.workspace, s.archived ? "已归档" : ""].filter(Boolean).join(" · ") || undefined,
    icon: <Users className="size-3.5" />,
    group: "Squad",
  }));
  const projectLabel = selectedProject?.name || (projectId ? "筛选模块" : "全部模块");
  const squadLabel =
    squadId === "__standalone__" ? "仅独立智能体" : selectedSquad?.name || (squadId ? "筛选归属" : "全部归属");
  return (
    <>
      <FilterDropdown
        ariaLabel="按模块筛选"
        value={projectId}
        valueLabel={projectLabel}
        valueIcon={<FolderKanban className="size-3.5 text-muted-foreground" />}
        searchPlaceholder="搜索模块或工作区"
        emptyText="没有匹配的模块"
        pinnedOptions={[{ value: "", label: "全部模块", icon: <FolderKanban className="size-3.5" /> }]}
        options={projectOptions}
        onChange={onProjectChange}
      />
      <FilterDropdown
        ariaLabel="按归属筛选"
        value={squadId}
        valueLabel={squadLabel}
        valueIcon={
          squadId === "__standalone__" ? (
            <Bot className="size-3.5 text-muted-foreground" />
          ) : (
            <Users className="size-3.5 text-muted-foreground" />
          )
        }
        searchPlaceholder="搜索 Squad 或工作区"
        emptyText="没有匹配的 Squad"
        pinnedOptions={[
          { value: "", label: "全部归属", icon: <Users className="size-3.5" /> },
          { value: "__standalone__", label: "仅独立智能体", hint: "未归属 Squad 的运行", icon: <Bot className="size-3.5" /> },
        ]}
        options={squadOptions}
        onChange={onSquadChange}
      />
    </>
  );
}

import { useEffect, useRef, useState } from "react";
import { ArrowDown, ArrowUp, CornerDownLeft, Loader2, Search, X } from "lucide-react";
import { getJSON } from "../lib/api";
import type { Page, SearchHit } from "../lib/types";

export type CommandItem = {
  page: Page;
  label: string;
  group: string;
};

// 搜索结果按对象类型跳到对应页，并把名称带进该页的搜索词。
const PAGE_OF_HIT: Record<string, Page> = {
  workspace: "workspaces",
  agent: "agents",
  member: "members",
  project: "projects",
};

const GROUP_OF_HIT: Record<string, string> = {
  workspace: "工作区",
  agent: "智能体",
  member: "成员",
  project: "模块",
};

const HIT_ORDER = ["workspace", "agent", "member", "project"];

type Row = {
  key: string;
  label: string;
  hint?: string;
  group: string;
  run: () => void;
};

export function CommandPalette({
  open,
  onClose,
  onNavigate,
  items,
}: {
  open: boolean;
  onClose: () => void;
  onNavigate: (page: Page, q?: string) => void;
  items: CommandItem[];
}) {
  if (!open) return null;
  return <CommandDialog onClose={onClose} onNavigate={onNavigate} items={items} />;
}

function CommandDialog({
  onClose,
  onNavigate,
  items,
}: {
  onClose: () => void;
  onNavigate: (page: Page, q?: string) => void;
  items: CommandItem[];
}) {
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const [hits, setHits] = useState<SearchHit[]>([]);
  // searchedTerm 记录当前 hits 对应的搜索词；与输入不一致时视为搜索中。
  // 这样 pending 由现有状态推导，effect 里不用同步 setState。
  const [searchedTerm, setSearchedTerm] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const term = query.trim();
  const keyword = term.toLowerCase();
  const pending = term !== "" && searchedTerm !== term;

  const pageRows: Row[] = items
    .filter((item) => !keyword || `${item.group} ${item.label}`.toLowerCase().includes(keyword))
    .map((item) => ({
      key: `page:${item.page}`,
      label: item.label,
      group: item.group,
      run: () => onNavigate(item.page),
    }));
  const hitRows: Row[] = term
    ? [...hits]
        .filter((hit) => PAGE_OF_HIT[hit.type])
        .sort((a, b) => HIT_ORDER.indexOf(a.type) - HIT_ORDER.indexOf(b.type))
        .map((hit) => ({
          key: `hit:${hit.type}:${hit.id}`,
          label: hit.name,
          hint: hit.subtitle,
          group: GROUP_OF_HIT[hit.type] ?? "其他",
          run: () => onNavigate(PAGE_OF_HIT[hit.type], hit.name),
        }))
    : [];
  const rows = [...pageRows, ...hitRows];

  useEffect(() => {
    if (!term) return;
    let cancelled = false;
    const timer = window.setTimeout(async () => {
      try {
        const res = await getJSON<{ items: SearchHit[] }>("/api/search", { q: term });
        if (!cancelled) {
          setHits(res.items || []);
          setSearchedTerm(term);
        }
      } catch {
        if (!cancelled) {
          setHits([]);
          setSearchedTerm(term);
        }
      }
    }, 250);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [term]);

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [onClose]);

  useEffect(() => {
    inputRef.current?.focus();
  }, []);

  function choose(row: Row | undefined) {
    if (!row) return;
    row.run();
    onClose();
  }

  const groups = [...new Set(rows.map((row) => row.group))];

  return (
    <div className="fixed inset-0 z-[60] bg-black/35 p-4 pt-[12vh] backdrop-blur-[2px]" role="presentation" onMouseDown={onClose}>
      <section
        role="dialog"
        aria-modal="true"
        aria-label="全局搜索"
        className="mx-auto flex max-h-[70vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-surface-border bg-popover shadow-[var(--floating-shadow)]"
        onMouseDown={(event) => event.stopPropagation()}
      >
        <div className="flex items-center gap-2 border-b border-border px-4">
          <Search className="size-4 shrink-0 text-muted-foreground" />
          <input
            ref={inputRef}
            value={query}
            placeholder="搜索页面 / 工作区 / 智能体 / 成员 / 模块"
            aria-label="全局搜索"
            className="h-12 min-w-0 flex-1 bg-transparent text-body outline-none placeholder:text-muted-foreground"
            onChange={(event) => {
              setQuery(event.target.value);
              // 换关键词时把键盘选中项收回第一行（原来放在搜索 effect 里，会触发级联渲染）。
              setActive(0);
            }}
            onKeyDown={(event) => {
              if (event.key === "ArrowDown") {
                event.preventDefault();
                setActive((index) => (rows.length ? (index + 1) % rows.length : 0));
              } else if (event.key === "ArrowUp") {
                event.preventDefault();
                setActive((index) => (rows.length ? (index - 1 + rows.length) % rows.length : 0));
              } else if (event.key === "Enter") {
                event.preventDefault();
                choose(rows[active]);
              }
            }}
          />
          {pending ? <Loader2 className="size-4 shrink-0 animate-spin text-muted-foreground" /> : null}
          <button
            type="button"
            aria-label="关闭搜索"
            className="rounded-md p-1.5 text-muted-foreground hover:bg-muted hover:text-foreground"
            onClick={onClose}
          >
            <X className="size-4" />
          </button>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto p-2">
          {rows.length ? (
            groups.map((group) => (
              <div key={group} className="mb-2 last:mb-0">
                <div className="px-2 pt-2 pb-1 text-micro font-medium tracking-wide text-muted-foreground">{group}</div>
                {rows
                  .filter((row) => row.group === group)
                  .map((row) => {
                    const index = rows.indexOf(row);
                    return (
                      <button
                        key={row.key}
                        type="button"
                        className={`flex w-full items-center justify-between gap-3 rounded-lg px-3 py-2 text-left text-label ${index === active ? "bg-muted text-foreground" : "text-muted-foreground hover:bg-muted/60"}`}
                        onMouseEnter={() => setActive(index)}
                        onClick={() => choose(row)}
                      >
                        <span className="min-w-0 truncate">
                          {row.label}
                          {row.hint ? <span className="ml-2 text-caption text-muted-foreground">{row.hint}</span> : null}
                        </span>
                        {index === active ? <CornerDownLeft className="size-3.5 shrink-0" /> : null}
                      </button>
                    );
                  })}
              </div>
            ))
          ) : (
            <div className="px-3 py-10 text-center text-caption text-muted-foreground">
              {pending ? "正在搜索…" : `没有匹配「${query.trim()}」的页面或对象。`}
            </div>
          )}
        </div>

        <footer className="flex items-center gap-4 border-t border-border px-4 py-2 text-micro text-muted-foreground">
          <span className="inline-flex items-center gap-1">
            <ArrowUp className="size-3" />
            <ArrowDown className="size-3" />
            移动
          </span>
          <span className="inline-flex items-center gap-1">
            <CornerDownLeft className="size-3" />
            打开
          </span>
          <span className="ml-auto">Esc 关闭</span>
        </footer>
      </section>
    </div>
  );
}

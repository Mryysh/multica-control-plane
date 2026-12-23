import { useEffect, useRef, useState } from "react";
import { Check, ChevronsUpDown, LogOut, Monitor, Moon, Sun, type LucideIcon } from "lucide-react";
import { cn } from "./ui";

export type ThemeMode = "system" | "light" | "dark";

const THEMES: Array<[ThemeMode, string, LucideIcon]> = [
  ["system", "跟随系统", Monitor],
  ["light", "浅色", Sun],
  ["dark", "深色", Moon],
];

// 侧栏左下角的账号入口：主题（含跟随系统）与退出登录都收在这里。
// 管理后台的惯例位置，不随顶栏调整而移动。
export function UserMenu({
  user,
  roleLabel,
  theme,
  onTheme,
}: {
  user: string;
  roleLabel?: string;
  theme: ThemeMode;
  onTheme: (t: ThemeMode) => void;
}) {
  const [open, setOpen] = useState(false);
  const boxRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (!boxRef.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  const initial = (user || "?").trim().slice(0, 1).toUpperCase();

  return (
    <div ref={boxRef} className="relative mt-auto border-t border-sidebar-border p-2">
      {open ? (
        <div
          role="menu"
          aria-label="账号与外观"
          className="absolute inset-x-2 bottom-full mb-1 rounded-lg border border-surface-border bg-popover p-1 shadow-[var(--floating-shadow)]"
        >
          {roleLabel ? (
            <p className="px-2 pt-1.5 pb-1 text-micro text-muted-foreground">
              当前身份：{roleLabel}
            </p>
          ) : null}
          <p className="px-2 pt-1 pb-1.5 text-micro font-medium tracking-wide text-muted-foreground uppercase">主题</p>
          {THEMES.map(([key, label, Icon]) => (
            <button
              key={key}
              type="button"
              role="menuitemradio"
              aria-checked={theme === key}
              className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-body hover:bg-muted"
              onClick={() => {
                onTheme(key);
                setOpen(false);
              }}
            >
              <Icon className="size-3.5 shrink-0 text-muted-foreground" />
              <span className="flex-1 text-left">{label}</span>
              {theme === key ? <Check className="size-3.5 shrink-0 text-primary" /> : null}
            </button>
          ))}
          <div className="my-1 border-t border-border" />
          <form method="post" action="/logout">
            <button
              type="submit"
              role="menuitem"
              className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-body text-destructive hover:bg-muted"
            >
              <LogOut className="size-3.5 shrink-0" />
              退出登录
            </button>
          </form>
        </div>
      ) : null}
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        className={cn(
          "flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-body hover:bg-sidebar-accent/60",
          open && "bg-sidebar-accent",
        )}
        onClick={() => setOpen(!open)}
      >
        <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-muted text-caption font-medium text-foreground">
          {initial}
        </span>
        <span className="min-w-0 flex-1 truncate text-left">{user || "账号"}</span>
        <ChevronsUpDown className="size-3.5 shrink-0 text-muted-foreground" />
      </button>
    </div>
  );
}

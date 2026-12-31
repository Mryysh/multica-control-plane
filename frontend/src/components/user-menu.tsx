import { useEffect, useRef, useState } from "react";
import { ChevronsUpDown, LogOut, Monitor, Moon, Sun, type LucideIcon } from "lucide-react";
import { LOCALE_OPTIONS, getLocale, setLocale, t } from "../i18n";
import { cn } from "./ui";

export type ThemeMode = "system" | "light" | "dark";

const THEMES: Array<[ThemeMode, string, LucideIcon]> = [
  ["system", t("跟随系统"), Monitor],
  ["light", t("浅色"), Sun],
  ["dark", t("深色"), Moon],
];

// 侧栏左下角的账号入口：身份直接可见，主题三态做成图标分段，退出登录保持红色文字；
// 对齐 MiniMax 控制台账户区的信息密度（2026-12-24 按参考页重做）。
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
  const locale = getLocale();

  return (
    <div ref={boxRef} className="relative mt-auto border-t border-sidebar-border p-2">
      {open ? (
        <div
          role="menu"
          aria-label={t("账号与外观")}
          className="absolute inset-x-2 bottom-full mb-1.5 rounded-xl border border-surface-border bg-popover p-1.5 shadow-[var(--floating-shadow)]"
        >
          <div className="px-2 pt-1 pb-2">
            <p className="truncate text-label font-medium text-foreground">{user || t("账号")}</p>
            <p className="mt-0.5 truncate text-micro text-muted-foreground">{roleLabel || t("已登录")}</p>
          </div>
          <div className="my-1 border-t border-border" />
          <div className="px-2 py-1.5">
            <p className="mb-1.5 text-micro font-medium text-muted-foreground">{t("主题")}</p>
            <div className="flex items-center gap-0.5 rounded-lg bg-muted p-0.5" role="group" aria-label={t("主题")}>
              {THEMES.map(([key, label, Icon]) => (
                <button
                  key={key}
                  type="button"
                  role="menuitemradio"
                  aria-checked={theme === key}
                  aria-label={label}
                  title={label}
                  className={cn(
                    "flex h-7 flex-1 items-center justify-center rounded-md transition-colors",
                    theme === key
                      ? "bg-card text-foreground ring-1 ring-surface-border dark:bg-surface-selected"
                      : "text-muted-foreground hover:text-foreground",
                  )}
                  onClick={() => onTheme(key)}
                >
                  <Icon className="size-3.5" />
                </button>
              ))}
            </div>
          </div>
          <div className="my-1 border-t border-border" />
          <div className="px-2 py-1.5">
            <p className="mb-1.5 text-micro font-medium text-muted-foreground">{t("语言")}</p>
            <div className="flex items-center gap-0.5 rounded-lg bg-muted p-0.5" role="group" aria-label={t("语言")}>
              {LOCALE_OPTIONS.map((item) => {
                const active = locale === item.value;
                return (
                  <button
                    key={item.value}
                    type="button"
                    role="menuitemradio"
                    aria-checked={active}
                    aria-label={item.label}
                    title={item.label}
                    className={cn(
                      "flex h-7 flex-1 items-center justify-center rounded-md text-micro whitespace-nowrap transition-colors",
                      active
                        ? "bg-card font-medium text-foreground ring-1 ring-surface-border dark:bg-surface-selected"
                        : "text-muted-foreground hover:text-foreground",
                    )}
                    onClick={() => setLocale(item.value)}
                  >
                    {item.label}
                  </button>
                );
              })}
            </div>
          </div>
          <div className="my-1 border-t border-border" />
          <form method="post" action="/logout">
            <button
              type="submit"
              role="menuitem"
              className="flex h-8 w-full items-center gap-2 rounded-md px-2 text-label text-destructive hover:bg-destructive/10"
            >
              <LogOut className="size-3.5 shrink-0" />
              {t("退出登录")}
            </button>
          </form>
        </div>
      ) : null}
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        className={cn(
          "flex w-full items-center gap-2.5 rounded-lg px-2 py-1.5 text-left transition-colors hover:bg-sidebar-accent/60",
          open && "bg-sidebar-accent",
        )}
        onClick={() => setOpen(!open)}
      >
        <span className="flex size-8 shrink-0 items-center justify-center rounded-full bg-brand/12 text-label font-semibold text-brand">
          {initial}
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate text-label leading-5 font-medium text-foreground">{user || t("账号")}</span>
          {roleLabel ? (
            <span className="block truncate text-micro leading-4 text-muted-foreground">{roleLabel}</span>
          ) : null}
        </span>
        <ChevronsUpDown className="size-3.5 shrink-0 text-muted-foreground" />
      </button>
    </div>
  );
}

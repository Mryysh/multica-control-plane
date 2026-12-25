import { t } from "../i18n";
import { useState } from "react";
import { ChevronDown, Download } from "lucide-react";
import { fmtNum } from "../lib/format";
import { Button } from "./button";
import { cn } from "./ui";

// 每页条数档位，与参考的分页控件一致。
export const PAGE_SIZES = [10, 20, 50, 100];
export const DEFAULT_PAGE_SIZE = PAGE_SIZES[0];

// 页码列表：首尾 + 当前页附近，隔开的用 … 折叠（1 … 4 5 6 … 46）。
export function pageItems(page: number, pages: number): Array<number | "…"> {
  if (pages <= 7) return Array.from({ length: pages }, (_, i) => i + 1);
  const keep = new Set<number>([1, pages]);
  for (let d = -1; d <= 1; d++) {
    const n = page + d;
    if (n >= 1 && n <= pages) keep.add(n);
  }
  if (page <= 3) [2, 3, 4].forEach((n) => n <= pages && keep.add(n));
  if (page >= pages - 2) [pages - 3, pages - 2, pages - 1].forEach((n) => n >= 1 && keep.add(n));
  const sorted = [...keep].sort((a, b) => a - b);
  const out: Array<number | "…"> = [];
  let prev = 0;
  for (const n of sorted) {
    if (n - prev > 1) out.push("…");
    out.push(n);
    prev = n;
  }
  return out;
}

// 列表与排行榜共用的分页控件：共 N 条、每页条数、页码、跳页、导出 CSV。
export function Pager({
  total,
  page,
  pageSize,
  onPage,
  onPageSize,
  onExport,
}: {
  total: number;
  page: number;
  pageSize: number;
  onPage: (p: number) => void;
  onPageSize?: (n: number) => void;
  onExport?: () => void;
}) {
  const pages = Math.max(1, Math.ceil(total / pageSize));
  const cur = Math.min(Math.max(1, page), pages);
  const [sizeOpen, setSizeOpen] = useState(false);
  const [jump, setJump] = useState("");
  const btn = "h-8 rounded-md px-2.5 hover:bg-muted disabled:opacity-40";

  function goto(raw: string) {
    const n = Number(raw);
    if (Number.isFinite(n) && n >= 1) onPage(Math.min(Math.floor(n), pages));
    setJump("");
  }

  return (
    <nav aria-label={t("分页")} className="mt-4 flex flex-wrap items-center justify-between gap-3 text-caption text-muted-foreground">
      <span>{t("共 {total} 条数据", { total: fmtNum(total) })}</span>
      <div className="flex flex-wrap items-center gap-2">
        {onExport ? (
          <Button variant="primary" size="md" onClick={onExport}>
            <Download className="size-3.5" />
            {t("导出 CSV")}
          </Button>
        ) : null}
        {onPageSize ? (
          <div className="relative">
            <Button
              variant="outline"
              size="md"
              aria-haspopup="listbox"
              aria-expanded={sizeOpen}
              onClick={() => setSizeOpen(!sizeOpen)}
            >
              {t("{n} 条/页", { n: pageSize })}
              <ChevronDown className={cn("size-3.5 transition-transform", sizeOpen && "rotate-180")} />
            </Button>
            {sizeOpen ? (
              <div className="absolute right-0 z-10 mt-1 w-24 rounded-lg border border-surface-border bg-popover p-1 shadow-[var(--floating-shadow)]">
                {PAGE_SIZES.map((n) => (
                  <button
                    key={n}
                    type="button"
                    className={cn(
                      "block w-full rounded-md px-2 py-1 text-left",
                      n === pageSize ? "bg-primary/10 font-medium text-primary" : "hover:bg-muted",
                    )}
                    onClick={() => {
                      onPageSize(n);
                      setSizeOpen(false);
                    }}
                  >
                    {t("{n} 条/页", { n })}
                  </button>
                ))}
              </div>
            ) : null}
          </div>
        ) : null}
        {pages > 1 ? (
          <>
            <div className="flex items-center gap-1">
              <button type="button" className={btn} disabled={cur <= 1} aria-label={t("上一页")} onClick={() => onPage(cur - 1)}>
                ‹
              </button>
              {pageItems(cur, pages).map((it, i) =>
                it === "…" ? (
                  <span key={`gap-${i}`} className="px-1">
                    …
                  </span>
                ) : (
                  <button
                    key={it}
                    type="button"
                    aria-current={it === cur ? "page" : undefined}
                    className={cn(
                      "h-8 min-w-8 rounded-md px-1.5 tabular-nums",
                      it === cur ? "bg-primary text-primary-foreground" : "hover:bg-muted",
                    )}
                    onClick={() => onPage(it)}
                  >
                    {it}
                  </button>
                ),
              )}
              <button type="button" className={btn} disabled={cur >= pages} aria-label={t("下一页")} onClick={() => onPage(cur + 1)}>
                ›
              </button>
            </div>
            <span className="flex items-center gap-1">
              {t("跳至")}
              <input
                value={jump}
                inputMode="numeric"
                aria-label={t("跳至页码")}
                className="h-8 w-10 rounded-md border border-surface-border bg-card text-center text-label tabular-nums outline-none focus:ring-2 focus:ring-ring"
                onChange={(e) => setJump(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") goto(jump);
                }}
                onBlur={() => (jump ? goto(jump) : undefined)}
              />
              {t("/ {pages} 页", { pages })}
            </span>
          </>
        ) : null}
      </div>
    </nav>
  );
}

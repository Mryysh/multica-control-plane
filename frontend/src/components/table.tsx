import { getLocale, t } from "../i18n";
import { Fragment, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { ArrowDown, ArrowUp, ArrowUpDown, CircleHelp, MoreHorizontal } from "lucide-react";
import { downloadCSV } from "../lib/csv";
import { DEFAULT_PAGE_SIZE, Pager } from "./pager";
import { EmptyState } from "./ui";

/**
 * 表头口径说明：ⓘ + 原生 title 提示。
 *
 * 用原生 `title` 而不是自绘 tooltip：不需要额外状态，也不会被表格容器的
 * 横向滚动裁掉。
 */
function InfoTip({ text }: { text: string }) {
  return (
    <span
      className="inline-flex shrink-0 cursor-help items-center text-muted-foreground hover:text-foreground"
      title={text}
      tabIndex={0}
      data-focus-ring
      aria-label={text}
    >
      <CircleHelp className="size-3.5" aria-hidden="true" />
    </span>
  );
}

export type Col<T> = {
  key: string;
  label: string;
  sort?: (row: T) => string | number;
  cell: (row: T) => ReactNode;
  /** 数字列右对齐：表头与单元格一起对齐，否则一列长短不一的数字读起来很散。 */
  align?: "left" | "right";
  /**
   * 列宽。不填的列平分剩余空间。
   * 数字列一定要给，否则浏览器会把剩余宽度全给文字列（名称一列能撑到半个表格）。
   */
  width?: string;
  /**
   * 口径说明：表头右侧出一个 ⓘ，悬停显示。
   *
   * 参考图的做法。口径复杂的列（缓存命中率、失败率、耗时）只把说明写在页面 Note 里时，
   * 用户得回滚页面去找；挂在列头上就能在读到这一列时立刻看到。
   * 只给真正有歧义的列加——每列都有 ⓘ 等于没有。
   */
  hint?: string;
};


/**
 * 表格单元格：内容被裁时自动加 title，悬停显示完整值。
 *
 * `overflow-hidden` + `whitespace-nowrap` 会把长文本直接切掉（实测
 * `custom-local:external-deepseek` 裁 129px、`.multica-agent-builder-…` 裁 256px），
 * 没有 title 用户就看不到完整值。用 ResizeObserver 在布局后量一次，
 * 只在真的被裁时设 title——每格都有 title 等于没有。
 */
function Cell({ align, children }: { align?: "left" | "right"; children: ReactNode }) {
  const ref = useRef<HTMLTableCellElement>(null);
  const [tip, setTip] = useState("");
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = () => setTip(el.scrollWidth > el.clientWidth + 2 ? el.textContent?.trim() || "" : "");
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [children]);
  return (
    <td
      ref={ref}
      title={tip || undefined}
      className={`overflow-hidden px-4 py-3.5 align-middle whitespace-nowrap ${align === "right" ? "text-right tabular-nums" : ""}`}
    >
      {children}
    </td>
  );
}

export function PagedTable<T>({
  rows,
  cols,
  rowKey,
  detail,
  onRow,
  exportName,
  csv,
  csvHeaders,
  serverTotal,
  serverPage,
  serverPageSize,
  onServerPage,
  onServerPageSize,
  onServerExport,
  rowActions,
  summary,
  prepend,
  empty,
  initialSort,
  onSortChange,
}: {
  rows: T[];
  cols: Col<T>[];
  rowKey?: (row: T) => string;
  detail?: (row: T) => ReactNode;
  onRow?: (row: T) => void;
  exportName?: string;
  csv?: (row: T) => Array<string | number>;
  /** 导出表头；csv 行比可见列多（带 ID、时间等附加字段）时用它，避免表头与数据错位。 */
  csvHeaders?: string[];
  /** 初始排序列与方向：调用方自带默认排序时用它，让表头箭头与默认行序一致。 */
  initialSort?: { key: string; dir: "asc" | "desc" };
  /** 排序变化回调（含方向）：调用方需要跟随当前排序列时使用。 */
  onSortChange?: (sort: { key: string; dir: "asc" | "desc" }) => void;
  /** 服务端分页：此时 rows 是当前页，total/page/pageSize 由接口提供。 */
  serverTotal?: number;
  serverPage?: number;
  serverPageSize?: number;
  onServerPage?: (page: number) => void;
  onServerPageSize?: (size: number) => void;
  onServerExport?: () => void;
  /** 行末只读菜单：给出要复制的字段，不涉及写操作。 */
  rowActions?: (row: T) => Array<{ label: string; value: string }>;
  /**
   * 底部合计行：按列 key 给出已格式化的合计值（未给出的列留空）。
   * 必须由调用方按**全量数据**算好，不能是当前页合计——分页表格里
   * 「当前页合计」会让用户误读成总量（Carbon 与参考图都明确要求全量）。
   * 服务端分页时 rows 只有当前页，更必须由接口给。
   */
  summary?: Record<string, string>;
  /** 插在表体最前面的一行或多行（新增行），不参与排序与分页。 */
  prepend?: ReactNode;
  /** 空数据时的展示；不传用默认空态。有搜索/筛选的表格应传入带恢复动作的空态。 */
  empty?: ReactNode;
}) {
  const [sortKey, setSortKey] = useState(initialSort?.key ?? "");
  const [dir, setDir] = useState<"asc" | "desc">(initialSort?.dir ?? "desc");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE);
  const [open, setOpen] = useState("");
  // 行操作菜单挂到 body 并固定定位：表格容器有横向滚动（overflow-x-auto 会把
  // overflow-y 计算成 auto），菜单留在容器里会在最后一行撑出纵向滚动条并被裁切。
  const [menu, setMenu] = useState<{ key: string; top: number; left: number } | null>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const [copied, setCopied] = useState("");
  const serverMode = serverTotal !== undefined;

  useEffect(() => {
    if (!menu) return;
    const onPointer = (e: PointerEvent) => {
      const t = e.target instanceof Element ? e.target : null;
      if (t && (menuRef.current?.contains(t) || t.closest("[data-row-actions]"))) return;
      setMenu(null);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setMenu(null);
    };
    const onViewportChange = () => setMenu(null);
    window.addEventListener("pointerdown", onPointer, true);
    window.addEventListener("keydown", onKey);
    window.addEventListener("scroll", onViewportChange, true);
    window.addEventListener("resize", onViewportChange);
    return () => {
      window.removeEventListener("pointerdown", onPointer, true);
      window.removeEventListener("keydown", onKey);
      window.removeEventListener("scroll", onViewportChange, true);
      window.removeEventListener("resize", onViewportChange);
    };
  }, [menu]);

  const sorted = useMemo(() => {
    if (serverMode) return rows;
    const col = cols.find((c) => c.key === sortKey && c.sort);
    if (!col?.sort) return rows;
    const mul = dir === "asc" ? 1 : -1;
    return [...rows].sort((a, b) => {
      const av = col.sort!(a);
      const bv = col.sort!(b);
      if (typeof av === "string" || typeof bv === "string") {
        return String(av).localeCompare(String(bv), getLocale()) * mul;
      }
      return (Number(av) - Number(bv)) * mul;
    });
  }, [rows, cols, sortKey, dir, serverMode]);

  const total = serverTotal ?? sorted.length;
  const size = serverPageSize ?? pageSize;
  const pages = Math.max(1, Math.ceil(total / size));
  const cur = serverMode ? (serverPage ?? 1) : Math.min(page, pages);
  const start = (cur - 1) * size;
  const slice = serverMode ? rows : sorted.slice(start, start + size);
  const onPage = onServerPage ?? setPage;
  const onPageSize = onServerPageSize ?? ((n: number) => {
    setPageSize(n);
    setPage(1);
  });
  const onExport = onServerExport ?? (
    csv && exportName
      ? () => downloadCSV(exportName, csvHeaders ?? cols.map((c) => (typeof c.label === "string" ? c.label : c.key)), sorted.map(csv))
      : undefined
  );
  const clickable = !!onRow || !!detail;
  // 所有列都给了宽度才用 table-fixed：否则浏览器会把剩余宽度全给文字列。
  const fixed = cols.every((c) => c.width);

  // 有 prepend（新增行）时即使没有数据也要把表画出来，否则「新增」点了没反应。
  if (!rows.length && !prepend) return <>{empty ?? <EmptyState title={t("没有符合条件的数据")} />}</>;

  return (
    <div>
      {/* 按分页条数完整展开，不做容器内纵向滚动；只有窄屏横向放不下时
          才由容器横向滚动（对齐 MiniMax 用量明细与 CodeBuddy 成员用量）。 */}
      <div className="table-scroll overflow-x-auto rounded-xl border border-surface-border">
        <table
          // 窄屏下 table-fixed 会把列压扁、内容被裁；按列数给一个最小宽度，
          // 放不下就让容器横向滚动，而不是牺牲可读性。
          style={{ minWidth: cols.length * 96 }}
          className={`w-full border-collapse text-left text-body ${fixed ? "table-fixed" : ""}`}
        >
          <thead>
            {/* 表头浅灰底：把「列名」和「数据」分成两个视觉层（CodeBuddy / MiniMax 参考）。
                表头随页面滚动、不吸顶；表格本身不做容器内纵向滚动。 */}
            <tr className="border-b border-table-row-border bg-muted text-label text-muted-foreground">
              {cols.map((c) => (
                <th
                  key={c.key}
                  aria-sort={c.sort && !serverMode && sortKey === c.key ? (dir === "asc" ? "ascending" : "descending") : undefined}
                  style={c.width ? { width: c.width } : undefined}
                  // 表头按 MiniMax 开放平台用量明细表实测校准：13px / 500 / px-4 py-3（约 42px 高），
                  // 浅灰底 + 比表体小一号，既饱满又不抢数据注意力。
                  // 表体 14px / px-4 py-3.5：单行约 48px，双行约 64px；横向 16px 适配 1280 视口。
                  className={`px-4 py-3 font-medium whitespace-nowrap ${c.align === "right" ? "text-right" : ""}`}
                >
                  <div className={`flex items-center gap-1.5 ${c.align === "right" ? "justify-end" : ""}`}>
                    {c.sort && !serverMode ? (
                      <button
                        type="button"
                        className="group/sort inline-flex items-center gap-1 hover:text-foreground"
                        onClick={() => {
                          setPage(1);
                          const nextDir = sortKey === c.key ? (dir === "asc" ? "desc" : "asc") : "desc";
                          setSortKey(c.key);
                          setDir(nextDir);
                          onSortChange?.({ key: c.key, dir: nextDir });
                        }}
                      >
                        {c.label}
                        {sortKey === c.key ? (
                          dir === "asc" ? (
                            <ArrowUp className="size-3.5" />
                          ) : (
                            <ArrowDown className="size-3.5" />
                          )
                        ) : (
                          // 常显：可排序这件事必须一眼看出来，不能等悬停才提示
                          <ArrowUpDown className="size-3.5 opacity-35" />
                        )}
                      </button>
                    ) : (
                      <span>{c.label}</span>
                    )}
                    {/* 问号说明放在排序按钮外：button 里再嵌可交互元素违反 HTML 规范，也会吞掉 hover。 */}
                    {c.hint ? <InfoTip text={c.hint} /> : null}
                  </div>
                </th>
              ))}
              {/* 操作列内边距收到 px-1：w-12(48px) 扣掉 px-1 两侧留白后，28px 按钮居中可容纳。表头同步。 */}
              {rowActions ? <th className="w-12 px-1 py-3 text-center font-medium whitespace-nowrap">{t("操作")}</th> : null}
            </tr>
          </thead>
          <tbody>
            {prepend}
            {slice.map((row, i) => {
              const key = rowKey ? rowKey(row) : String(i);
              const expanded = detail && open === key;
              return (
                <Fragment key={key}>
                  <tr
                    tabIndex={clickable ? 0 : undefined}
                    aria-expanded={detail ? expanded : undefined}
                    className={`border-b border-table-row-border last:border-b-0 ${clickable ? "cursor-pointer hover:bg-muted/40" : ""} ${expanded ? "bg-muted/30" : ""}`}
                    onClick={
                      detail
                        ? () => setOpen(expanded ? "" : key)
                        : onRow
                          ? () => onRow(row)
                          : undefined
                    }
                    onKeyDown={
                      clickable
                        ? (e) => {
                            if (e.target !== e.currentTarget) return;
                            if (e.key !== "Enter" && e.key !== " ") return;
                            e.preventDefault();
                            if (detail) setOpen(expanded ? "" : key);
                            else onRow?.(row);
                          }
                        : undefined
                    }
                  >
                    {cols.map((c) => (
                      <Cell key={c.key} align={c.align}>
                        {c.cell(row)}
                      </Cell>
                    ))}
                    {rowActions ? (
                      <td className="relative w-12 px-1 py-2.5 align-middle text-center" onClick={(e) => e.stopPropagation()}>
                        <button
                          type="button"
                          aria-label={t("更多操作")}
                          title={t("更多操作")}
                          aria-haspopup="menu"
                          aria-expanded={menu?.key === key}
                          data-row-actions="true"
                          className="inline-flex size-7 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground"
                          onClick={(e) => {
                            if (menu?.key === key) {
                              setMenu(null);
                              return;
                            }
                            const rect = e.currentTarget.getBoundingClientRect();
                            const actions = rowActions(row);
                            const width = 160;
                            const height = actions.length * 30 + 10;
                            const left = Math.max(8, Math.min(rect.right - width, window.innerWidth - width - 8));
                            const top =
                              rect.bottom + 4 + height > window.innerHeight - 8
                                ? Math.max(8, rect.top - height - 4)
                                : rect.bottom + 4;
                            setMenu({ key, top, left });
                          }}
                        >
                          <MoreHorizontal className="size-4" aria-hidden="true" />
                        </button>
                        {menu?.key === key
                          ? createPortal(
                              <div
                                ref={menuRef}
                                role="menu"
                                className="fixed z-50 w-40 rounded-lg border border-surface-border bg-popover p-1 text-left shadow-[var(--menu-shadow)]"
                                style={{ top: menu.top, left: menu.left }}
                              >
                                {rowActions(row).map((a) => (
                                  <button
                                    key={a.label}
                                    type="button"
                                    role="menuitem"
                                    className="block w-full rounded-md px-2 py-1.5 text-left text-label hover:bg-muted"
                                    onClick={async () => {
                                      try {
                                        await navigator.clipboard.writeText(a.value);
                                        setCopied(key + a.label);
                                        setTimeout(() => setCopied(""), 1500);
                                      } catch {
                                        // 非 HTTPS 环境剪贴板不可用时静默失败，不打断操作
                                      }
                                      setMenu(null);
                                    }}
                                  >
                                    {copied === key + a.label ? t("已复制") : a.label}
                                  </button>
                                ))}
                              </div>,
                              document.body,
                            )
                          : null}
                      </td>
                    ) : null}
                  </tr>
                  {expanded ? (
                    <tr key={key + "-detail"} className="border-b border-table-row-border last:border-b-0">
                      <td colSpan={cols.length + (rowActions ? 1 : 0)} className="bg-muted/20 px-4 py-4 whitespace-normal">
                        {detail(row)}
                      </td>
                    </tr>
                  ) : null}
                </Fragment>
              );
            })}
          </tbody>
          {summary ? (
            // 合计行：上边框加粗区分，数值与列同向对齐（Carbon 要求合计与明细列对齐方式相同）。
            <tfoot>
              <tr className="border-t-2 border-table-row-border bg-muted/40 font-medium">
                {cols.map((c, i) => (
                  <td
                    key={c.key}
                    className={`px-4 py-3.5 whitespace-nowrap tabular-nums ${c.align === "right" ? "text-right" : ""}`}
                  >
                    {i === 0 && !summary[c.key] ? t("合计") : summary[c.key] || ""}
                  </td>
                ))}
                {rowActions ? <td className="w-12 px-1 py-3.5" /> : null}
              </tr>
            </tfoot>
          ) : null}
        </table>
      </div>
      <Pager
        total={total}
        page={cur}
        pageSize={size}
        onPage={onPage}
        onPageSize={onPageSize}
        onExport={onExport}
      />
    </div>
  );
}

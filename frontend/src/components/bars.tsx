import { useState, type ReactNode } from "react";
import { t } from "../i18n";

export type BarItem = {
  key: string;
  label: string;
  /** 决定条长；与 text 分开，因为按星期是时长、分布有条数 */
  value: number;
  text: string;
  /** 排行序号。留空则这一列空着，让四张表的名称列对齐 */
  rank?: number;
  color?: string;
};

// 条形列表：分布 / 排行共用一套行结构（序号、名称、条、数值四列），
// 条高与行距固定，避免同一张卡里两种画法。
export function BarList({
  items,
  top,
  empty = t("暂无数据"),
  footer,
}: {
  items: BarItem[];
  /** 超过 top 条先收起，给出「展开全部」/「只看前 N 个」；榜单可能上百条，不设上限会拉很长 */
  top?: number;
  empty?: string;
  footer?: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  if (!items.length) return <div className="text-caption text-muted-foreground">{empty}</div>;
  const cropped = top != null && items.length > top;
  const shown = cropped && !open ? items.slice(0, top) : items;
  const max = Math.max(...items.map((i) => i.value), 1);
  return (
    <div>
      <div className="space-y-1.5">
        {shown.map((it) => (
          <div key={it.key} className="grid grid-cols-[1.25rem_minmax(0,8.5rem)_minmax(0,1fr)_4.5rem] items-center gap-2 text-caption">
            <span className="text-right tabular-nums text-muted-foreground">{it.rank ?? ""}</span>
            <span className="truncate" title={it.label}>
              {it.label}
            </span>
            <div className="h-1.5 overflow-hidden rounded-full bg-muted">
              <div
                className="h-full rounded-full"
                style={{
                  width: `${it.value > 0 ? Math.max(2, Math.round((it.value / max) * 100)) : 0}%`,
                  background: it.color || "var(--chart-1)",
                }}
              />
            </div>
            <span className="text-right tabular-nums">{it.text}</span>
          </div>
        ))}
      </div>
      {footer || cropped ? (
        <div className="mt-2 text-caption text-muted-foreground">
          {footer ? <span>{footer}</span> : null}
          {cropped ? (
            <>
              {footer ? " · " : null}
              <button
                type="button"
                aria-expanded={open}
                className="text-caption text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
                onClick={() => setOpen(!open)}
              >
                {open ? t("只看前 {n} 个", { n: top ?? 0 }) : t("展开全部")}
              </button>
            </>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}

// 运行时卡里的分栏标题：两张表用同一号字，不再一张有表头一张没有。
export function BarTitle({ children, extra }: { children: ReactNode; extra?: ReactNode }) {
  return (
    <div className="mb-2 flex items-baseline justify-between gap-2">
      <span className="text-label font-medium">{children}</span>
      {extra ? <span className="text-micro text-muted-foreground">{extra}</span> : null}
    </div>
  );
}

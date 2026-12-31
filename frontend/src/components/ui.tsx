import { t } from "../i18n";
import { clsx } from "clsx";
import { CircleAlert, Search, X } from "lucide-react";
import { Button } from "./button";
import { extendTailwindMerge } from "tailwind-merge";
import { type ReactNode } from "react";
import { fmtNum } from "../lib/format";

/**
 * 合并 class。必须给 twMerge 声明自定义字号类，否则它会把 `text-label`
 * 当成「文字颜色」类，与同串的 `text-foreground` / `text-muted-foreground`
 * 判为互斥并**静默丢弃**——Seg 控件实测因此退回继承的 16px（应为 13px）。
 * button.tsx 的注释记过这个坑，但只在那一处绕开；这里一次性根治全站。
 */
const twMergeWithTokens = extendTailwindMerge({
  extend: {
    classGroups: {
      "font-size": [{ text: ["micro", "caption", "label", "body", "title-sm", "title", "kpi", "display"] }],
    },
  },
});

export function cn(...xs: Array<string | false | null | undefined>) {
  return twMergeWithTokens(clsx(xs));
}

// KPI 连成一条统计带，格间 1px 竖线分格。
// 早期注释写「分隔线由容器底色透出」，但容器和格子都是白色，线根本透不出来——
// 实测 kidBorderRight 是 0px，KPI 之间完全没有分界，一排数字连成一片。
// 改用 divide-x 显式画线；宽屏竖线、窄屏换行后用 divide-y 保持分格。
// cols 只影响最宽屏：窄屏两列、手机一列，不会被挤成豆腐块。
// flush 用于卡片内部：去掉外框与圆角，避免「卡中卡」。
// 同时用 -mx-6 把条拉到卡片内边距边缘、格内补回 px-6——这样首个 KPI 的标签
// 与卡片标题同一条左基准线（都是卡片内边距 24px），分隔线也贯穿整张卡。
// 不这样做的话，KPI 标签会比标题多缩进 12px，一屏里出现 24 / 36 两个起点。
export function KpiStrip({
  children,
  cols = 4,
  flush = false,
  exact = false,
  dense = false,
  radius = "2xl",
}: {
  children: ReactNode;
  cols?: 3 | 4 | 5;
  flush?: boolean;
  /** 卡片本身很窄时用：固定列数，避免 auto-fit 掉成两行、右边空一截。 */
  exact?: boolean;
  /** 半宽卡里塞 4 格时收窄格内边距（px-4），为 28px 大数字留出宽度；首格仍与卡片标题左对齐。 */
  dense?: boolean;
  /** 弹窗内嵌的指标带用 xl，与弹窗内其它容器同档（Modal 自身是 2xl）。 */
  radius?: "2xl" | "xl";
}) {
  return (
    <div
      style={{
        gridTemplateColumns: exact
          ? `repeat(${cols}, minmax(0, 1fr))`
          : `repeat(auto-fit, minmax(${cols >= 5 ? 120 : 140}px, 1fr))`,
      }}
      className={cn(
        // 分隔线用伪元素而不是 border-left：border 会贯穿整格、上下顶到卡片边缘，
        // 线长等于格子高（实测 73/95/125/126px 四种），视觉上很重。
        // 伪元素加 inset-y-4 让线上下各留 16px，变成 inset divider——
        // Material Design 明确要求「inset dividers, which don't run the full width
        // of a card, to separate related content」，full-width 只用于可展开区域。
        // inset-y-4 用 margin 实现（absolute + margin 才对），所以写 my-4。
        "grid overflow-hidden [&>*+*]:relative [&>*+*]:before:absolute [&>*+*]:before:inset-y-0 [&>*+*]:before:left-0 [&>*+*]:before:my-4 [&>*+*]:before:w-px [&>*+*]:before:bg-border [&>*+*]:before:content-['']",
        flush
          ? dense
            ? "-mx-4 [&>div]:px-4"
            : "-mx-6 [&>div]:px-6"
          : `${radius === "xl" ? "rounded-xl" : "rounded-2xl"} border border-border bg-card`,
      )}
    >
      {children}
    </div>
  );
}

// 色标只在需要区分指标类别时给，不给就等于纯文字。
const KPI_DOT: Record<string, string> = {
  ok: "bg-success",
  info: "bg-info",
  warn: "bg-warning",
  danger: "bg-destructive",
};

// 曾经试过左侧主色竖线（Codebuddy 参考图的做法），已移除：
// 我们的 KPI 条本身有 1px 分隔线，再加竖线是双重分隔；而且只给少数几格加时，
// 两条竖线夹在中间会把一排数字「切」出突兀的段落（用户 2026-12-04 指出）。
// 参考图能这么用，是因为它整条 KPI 带都没有分隔线、只靠竖线分格——前提不同。

// KPI 三行堆叠：标签独占一行、数值一行、副文案一行。
// 标签不再挂指标图标：参考站 CodeBuddy / MiniMax 的 KPI 都是纯文字标签配大号数字，
// 每个指标都配图标会让同一页里侧栏、卡片、KPI 重复出现同一个图标（2026-12-24 用户反馈）。
// 字号只用 token class，不写任意值——官方 type scale 是为了消灭「几十个字号」而设的。
// 不用官方的 uppercase：官方面向英文，大写是 eyebrow 的常规做法；中文界面里大写
// 对汉字无效，却会把 Token 变成 TOKEN、P50 保持 P50，同排标签反而更不齐。
export function Kpi({
  label,
  value,
  hint,
  delta,
  tone,
  spark,
  onClick,
  active = false,
  compact = false,
}: {
  label: ReactNode;
  value: string;
  hint?: ReactNode;
  delta?: ReactNode;
  /** 窄卡（半宽卡里并排 4 格）降一档字号（20px），并配合 KpiStrip dense 使用。 */
  compact?: boolean;
  /** 标签前的小色点，用于区分同组指标的性质（在线/离线、本地/云）。 */
  tone?: "ok" | "info" | "warn" | "danger";
  /** 迷你趋势线的数值序列；少于 2 个点自动不画。 */
  spark?: number[];
  /** 可点击的汇总格（如筛选型指标卡）：渲染为 button，并用 aria-pressed 表达选中。 */
  onClick?: () => void;
  active?: boolean;
}) {
  const className = cn(
    "flex min-w-0 flex-col gap-1.5 bg-card px-6 py-4",
    onClick && "text-left transition-colors",
    onClick && (active ? "bg-accent" : "hover:bg-muted/50"),
  );
  const content = (
    <>
      <div className="flex items-center gap-1.5 text-caption leading-4 font-medium text-muted-foreground">
        {tone ? <span className={`size-1.5 shrink-0 rounded-full ${KPI_DOT[tone]}`} /> : null}
        {label}
      </div>
      {/* gap-x-1：数值与环比的水平间距 4px，读作「数值 + 变化」而不是两个数字；
          用 token 自带行高（28px 字号 / 36px 行高）而不是 leading-none，数字上下不贴边。 */}
      {/* flex-wrap：极端长数值 + 环比放不下一行时让环比折到下一行，不挤出卡片。 */}
      <div className="flex min-w-0 flex-wrap items-baseline gap-x-1 gap-y-0">
        <div className={cn(compact ? "text-title leading-7" : "text-kpi", "font-semibold tracking-tight tabular-nums")}>{value}</div>
        {delta ? <span className="shrink-0 text-caption tabular-nums">{delta}</span> : null}
      </div>
      {/* 副文案不固定高度：min-h-[32px] 会让只有一行的格多出 16px 空白。
          带内等高已由 grid 的 items-stretch 保证。 */}
      {hint ? (
        typeof hint === "string" ? (
          <div className="line-clamp-2 text-caption leading-4 text-muted-foreground">{hint}</div>
        ) : (
          <div className="space-y-0.5 text-caption leading-4 text-muted-foreground">{hint}</div>
        )
      ) : null}
      {/* 趋势线放最后并 mt-auto 吸底：同一排 KPI 格等高，但副文案一行 / 两行不一，
          不吸底会让五条趋势线高低错位（2026-12-24 用户指出）。
          数据点不足 2 个时 Spark 不画，也不留占位。 */}
      {spark && spark.filter((v) => Number.isFinite(v)).length >= 2 ? (
        <div className="mt-auto">
          <Spark values={spark} tone={tone === "danger" ? "chart-fail" : "chart-1"} />
        </div>
      ) : null}
    </>
  );
  if (onClick) {
    return (
      <button type="button" aria-pressed={active} className={className} onClick={onClick}>
        {content}
      </button>
    );
  }
  return <div className={className}>{content}</div>;
}

/**
 * 环比：与上一个等长窗口比。上期为 0 时无可比性，不显示。
 *
 * `inverse` 用于「越高越差」的指标（耗时、失败率、成本）：上升标红、下降标绿。
 * 颜色不能是唯一编码，所以始终配箭头——灰度打印和色盲用户靠箭头判断方向。
 */
export function Delta({ now, prev, inverse = false }: { now: number; prev?: number | null; inverse?: boolean }) {
  if (prev == null || prev === 0) return null;
  const pct = ((now - prev) / prev) * 100;
  const up = pct >= 0;
  const good = inverse ? !up : up;
  const abs = Math.abs(pct);
  return (
    <span
      className={good ? "text-success-strong" : "text-destructive"}
      title={t("较上一周期")}
    >
      {up ? "↑" : "↓"}
      {abs >= 9.95 ? abs.toFixed(0) : abs.toFixed(1)}%
    </span>
  );
}

/**
 * 微型柱状火花条：给 KPI 补上「一眼知走势」的一维。
 * 无坐标轴无网格，高度 20px；低对比柱体 + 末柱强调，作用是形状，不是读数。
 * 数据少于 2 个点不画。
 */
export function Spark({ values, tone = "chart-1" }: { values: number[]; tone?: "chart-1" | "chart-fail" }) {
  const pts = values.filter((v) => Number.isFinite(v));
  if (pts.length < 2) return null;
  const w = 100;
  const h = 20;
  const gap = 1.2;
  const min = Math.min(...pts);
  const max = Math.max(...pts);
  // 全平的时候给一个非零跨度，否则除零得到 NaN。
  const span = max - min || 1;
  const barW = Math.max(0.6, (w - gap * (pts.length - 1)) / pts.length);
  return (
    <svg
      viewBox={`0 0 ${w} ${h}`}
      preserveAspectRatio="none"
      className="h-5 w-full"
      aria-hidden="true"
      role="img"
    >
      {pts.map((v, i) => {
        const barH = Math.max(1.5, ((v - min) / span) * (h - 2) + 2);
        const x = i * (barW + gap);
        return (
          <rect
            key={i}
            x={x.toFixed(2)}
            y={(h - barH).toFixed(2)}
            width={barW.toFixed(2)}
            height={barH.toFixed(2)}
            fill={`var(--${tone})`}
            opacity={i === pts.length - 1 ? 0.9 : 0.3}
          />
        );
      })}
    </svg>
  );
}

// 数据在途：旧数据留在页面上，顶部只走一条细进度条。
export function LoadingBar({ active }: { active: boolean }) {
  if (!active) return null;
  return (
    <div className="h-0.5 w-full overflow-hidden rounded-full bg-muted" role="status" aria-label={t("正在刷新")}>
      <div className="loading-indicator h-full w-1/3 rounded-full bg-brand" style={{ animation: "data-progress 1.2s ease-in-out infinite" }} />
    </div>
  );
}

// 首次加载：骨架屏，比一句「加载中…」更接近最终版式。
export function Skeleton({ cards = 4 }: { cards?: number }) {
  return (
    <div className="space-y-3" aria-busy="true" aria-label={t("加载中")}>
      {cards > 0 ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {Array.from({ length: cards }).map((_, i) => (
            <div key={i} className="h-[5.5rem] animate-pulse rounded-2xl border border-border bg-card" />
          ))}
        </div>
      ) : null}
      <div className="h-64 animate-pulse rounded-2xl border border-border bg-card" />
      <div className="h-32 animate-pulse rounded-2xl border border-border bg-card" />
    </div>
  );
}

// 空态插画：空文件夹 + 虚线，线性风格与图标一致，不引入外部图片资源。
// 参考图用约 120px 的插画；这里给 72px——我们的空态多在卡片内，120px 会把卡片撑高。
function EmptyArt() {
  return (
    <svg className="size-18 text-muted-foreground/40" viewBox="0 0 72 72" fill="none" aria-hidden="true">
      {/* 文件夹主体 */}
      <path d="M10 24a4 4 0 0 1 4-4h14l6 7h24a4 4 0 0 1 4 4v21a4 4 0 0 1-4 4H14a4 4 0 0 1-4-4z" stroke="currentColor" strokeWidth="2.5" strokeLinejoin="round" />
      {/* 内部虚线：表示「这里是空的」 */}
      <path d="M22 42h28" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeDasharray="4 6" />
    </svg>
  );
}

// 空态：说清楚为什么空就行，不写「调整筛选后再试」这类操作教学。
// py-6 而不是 py-10：上下各 40px 的留白在卡片里会变成一大块空白。
export function EmptyState({ title, hint, action }: { title: string; hint?: string; action?: ReactNode }) {
  return (
    <div role="status" className="flex flex-col items-center gap-2 px-4 py-6 text-center">
      <EmptyArt />
      <div className="text-title-sm font-medium text-foreground">{title}</div>
      {hint ? <p className="max-w-sm text-label text-muted-foreground">{hint}</p> : null}
      {action ? <div className="mt-1">{action}</div> : null}
    </div>
  );
}

/**
 * 错误态：接口失败时给一句人话和一个重试入口，不要让用户去刷整页。
 *
 * 整页读不到时由调用方套一层 `Card`——裸渲染会让整页 95% 是空白，
 * 用户看不出自己在哪个页面。
 */
export function ErrorState({ message, onRetry }: { message: string; onRetry?: () => void }) {
  return (
    <div role="alert" className="flex flex-col items-center gap-2 px-4 py-6 text-center">
      <CircleAlert className="size-5 text-destructive" />
      <p className="max-w-md text-label text-foreground">{message}</p>
      {onRetry ? (
        <Button variant="primary" size="md" onClick={onRetry}>
          {t("重试")}
        </Button>
      ) : null}
    </div>
  );
}

// 卡片：白底 + 极浅描边，无阴影。
// 对齐 Codebuddy 实测（0.67px #EBEBEB、radius 16px、shadow none）。
// 早期版本靠阴影分层——阴影是发散的，卡片边缘没有明确轮廓，整页看起来像浮着；
// 描边才是清晰的边界。DESIGN.md 曾写「每个容器都画边框会让整页变成线框稿」，
// 那个判断针对的是「深色重边框」，0.67px 极浅描边不属此类，已按实测改掉。
export function Card({
  title,
  extra,
  children,
}: {
  title?: ReactNode;
  extra?: ReactNode;
  children?: ReactNode;
}) {
  const hasBody = children !== null && children !== undefined && children !== false;
  return (
    <section className="rounded-2xl border border-surface-border bg-card p-6">
      {title || extra ? (
        <div className={`flex items-center justify-between gap-3${hasBody ? " mb-3" : ""}`}>
          {title ? <h2 className="text-title-sm font-semibold text-foreground">{title}</h2> : <span />}
          {extra}
        </div>
      ) : null}
      {hasBody ? children : null}
    </section>
  );
}

export function Seg<T extends string>({
  value,
  options,
  onChange,
  label,
}: {
  value: T;
  options: Array<[T, string]>;
  onChange: (v: T) => void;
  label?: string;
}) {
  return (
    <div
      className="inline-flex items-center rounded-lg bg-muted p-0.5"
      role={label ? "group" : undefined}
      aria-label={label}
    >
      {options.map(([k, text]) => {
        const active = k === value;
        return (
          <button
            key={k}
            type="button"
            aria-pressed={active}
            className={cn(
              "h-7 rounded-md px-3 text-label whitespace-nowrap transition-colors",
              active
                ? "bg-card font-medium text-foreground ring-1 ring-surface-border dark:bg-surface-selected"
                : "text-muted-foreground hover:text-foreground",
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

// 列表页统一的搜索工具条：搜索框固定占 max-w-sm（384px），同行可放筛选项（children），
// 放不下自动换行；传了计数就在最右侧显示「共 N 个 · 筛选后 M 个」。
// 搜索框自身在任意容器都保持 384px（窄屏随容器收缩），不会按 input 固有宽度被挤窄。
export function SearchBox({
  value,
  onChange,
  placeholder,
  total,
  shown,
  children,
}: {
  value: string;
  onChange: (v: string) => void;
  placeholder: string;
  total?: number;
  shown?: number;
  /** 同排筛选控件（Seg / 下拉 / 已选条件等）：与搜索框同一行，放不下自动换行。 */
  children?: ReactNode;
}) {
  const withCount = total !== undefined && shown !== undefined;
  const hasChildren = children !== undefined && children !== null && children !== false;
  const field = (
    <label className="relative block w-full max-w-sm">
      <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
      <input
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        className="h-8 w-full rounded-md border border-surface-border bg-card pr-9 pl-8 text-label outline-none focus:ring-2 focus:ring-ring"
      />
      {/* 有内容才出现的一键清除；按下时不抢输入框焦点 */}
      {value ? (
        <button
          type="button"
          aria-label={t("清除搜索")}
          className="absolute top-1/2 right-1.5 flex size-5 -translate-y-1/2 items-center justify-center rounded-full bg-muted-foreground/70 text-card hover:bg-muted-foreground"
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => onChange("")}
        >
          <X className="size-3" />
        </button>
      ) : null}
    </label>
  );
  if (!withCount && !hasChildren) return field;
  return (
    <div className="flex w-full flex-wrap items-center gap-2">
      {field}
      {hasChildren ? children : null}
      {withCount ? (
        <span className="ml-auto whitespace-nowrap text-caption text-muted-foreground">
          {t("共 {total} 个 · 筛选后 {shown} 个", { total: fmtNum(total), shown: fmtNum(shown) })}
        </span>
      ) : null}
    </div>
  );
}

const RANGES = [
  { label: t("近 1 天"), days: 1, weekly: false },
  { label: t("近 7 天"), days: 7, weekly: false },
  { label: t("近 30 天"), days: 30, weekly: true },
  { label: t("近 90 天"), days: 90, weekly: true },
  { label: t("近 180 天"), days: 180, weekly: true, daily: false },
  { label: t("近 365 天"), days: 365, weekly: true, daily: false },
];

export function rangeOf(days: number) {
  return RANGES.find((r) => r.days === days) || RANGES[2];
}

export const TIME_RANGES = RANGES;

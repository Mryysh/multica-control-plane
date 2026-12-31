// 统一按钮：后台里「可点击的东西」应该有形状，不只靠颜色和文字区分。
// 五种变体：primary（实心近黑，深色下反白，页面/卡片/弹窗的主操作）、outline（白底浅描边次操作）、
// ghost（纯图标/低强调）、danger（删除/停用）、link（行内文本链接）。
// 2026-12-24 参照 MiniMax / CodeBuddy：主操作使用全黑高对比实心按钮，次操作白底描边，
// 不再让重要入口使用灰底弱按钮。
import type { ButtonHTMLAttributes, ReactNode } from "react";
import { cn } from "./ui";

type Variant = "primary" | "outline" | "ghost" | "danger" | "link";
type Size = "sm" | "md";

const BASE =
  "inline-flex items-center justify-center gap-1.5 rounded-md font-medium transition-colors disabled:pointer-events-none disabled:opacity-50";

const VARIANT: Record<Variant, string> = {
  // 实心：页面上唯一的主操作（保存、导入、新建）
  primary: "bg-foreground text-background hover:bg-foreground/85 active:bg-foreground/80",
  // 次按钮：白底 + 浅描边（深色下卡片底 + 10% 白描边），与参考站次按钮一致；
  // 比原来的灰底更清晰，又不会和实心黑主按钮抢层级。
  outline: "border border-surface-border bg-card text-foreground hover:bg-muted active:bg-muted",
  ghost: "text-foreground hover:bg-muted active:bg-muted",
  danger: "bg-destructive text-destructive-foreground hover:bg-destructive/90 active:bg-destructive/80",
  link: "text-primary hover:underline",
};

// 字号用任意值而不是 text-label / text-caption：
// tailwind-merge 会把 text-label 也当成「文字颜色」，与 text-background 互斥，
// 结果主按钮的黑底会被保留、白字被丢掉（黑底黑字看不见）。
// 两档：md 32px（页面 / 卡片 / 弹窗 / 分页动作，对齐 MiniMax 32px、CodeBuddy 30px），
// sm 24px（仅表格行内联动作与紧凑输入行，保持表格行高稳定）。
const SIZE: Record<Size, string> = {
  sm: "h-6 px-2 text-caption",
  md: "h-8 px-3.5 text-label",
};

/** 需要在 <button> 上直接拼类名时用它，保证与 Button 组件同一套样式。 */
export function btnClass(variant: Variant = "outline", size: Size = "md", extra?: string) {
  return cn(BASE, VARIANT[variant], SIZE[size], extra);
}

export function Button({
  variant = "outline",
  size = "sm",
  className,
  children,
  ...rest
}: {
  variant?: Variant;
  size?: Size;
  className?: string;
  children: ReactNode;
} & ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button type="button" className={btnClass(variant, size, className)} {...rest}>
      {children}
    </button>
  );
}

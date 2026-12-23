// 统一按钮：后台里「可点击的东西」应该有形状，不只靠颜色和文字区分。
// 四种变体够用——主操作、次操作、纯图标/低强调、行内链接，不再各页各写一套 class。
import type { ButtonHTMLAttributes, ReactNode } from "react";
import { cn } from "./ui";

type Variant = "primary" | "outline" | "ghost" | "danger" | "link";
type Size = "sm" | "md";

const BASE =
  "inline-flex items-center justify-center gap-1.5 rounded-md font-medium transition-colors disabled:pointer-events-none disabled:opacity-50";

const VARIANT: Record<Variant, string> = {
  // 实心：页面上唯一的主操作（保存、导入、新建）
  primary: "bg-foreground text-background hover:bg-foreground/90",
  // 描边：次要操作与「去另一页看看」这类导航式动作。
  // 底色用 muted、边框用 muted-foreground 的半透明：卡片本身是纯白，
  // 换成 card 底色 + surface-border 时按钮几乎看不见（0.945 的灰在 1.0 的白上）。
  outline: "bg-muted text-foreground hover:bg-muted-foreground/15",
  ghost: "text-foreground hover:bg-muted",
  danger: "bg-destructive text-destructive-foreground hover:bg-destructive/90",
  link: "text-primary hover:underline",
};

// 字号用任意值而不是 text-label / text-caption：
// tailwind-merge 会把 text-label 也当成「文字颜色」，与 text-background 互斥，
// 结果主按钮的黑底会被保留、白字被丢掉（黑底黑字看不见）。
const SIZE: Record<Size, string> = {
  sm: "h-6 px-2 text-caption",
  md: "h-7 px-2.5 text-caption",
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

// 提示条：页面级说明与操作结果都用它，别再各页自己写 div。
// 浅底 + 1px 边框 + 图标 + 13px 正文色；说明用 info / warn，操作成功用 success，失败用 danger。
import type { ReactNode } from "react";
import { CircleCheck, Info, TriangleAlert } from "lucide-react";

const TONE = {
  info: { box: "border-brand/20 bg-brand/5", icon: "text-brand", Icon: Info },
  warn: { box: "border-warning/30 bg-warning/10", icon: "text-warning-strong", Icon: TriangleAlert },
  success: { box: "border-success/25 bg-success/5", icon: "text-success", Icon: CircleCheck },
  danger: { box: "border-destructive/25 bg-destructive/5", icon: "text-destructive", Icon: TriangleAlert },
} as const;

export function Note({
  tone = "info",
  action,
  children,
}: {
  tone?: keyof typeof TONE;
  /** 提示条右侧的动作槽（跳转 / 查看名单等）；与正文左右对齐，窄屏换行。 */
  action?: ReactNode;
  children: ReactNode;
}) {
  const { box, icon, Icon } = TONE[tone];
  return (
    <div className={`flex items-start gap-2.5 rounded-lg border px-3.5 py-3 text-label text-foreground ${box}`}>
      <Icon className={`mt-0.5 size-4 shrink-0 ${icon}`} aria-hidden="true" />
      <div className="flex min-w-0 flex-1 flex-wrap items-center justify-between gap-x-3 gap-y-2">
        <div className="min-w-0 flex-1">{children}</div>
        {action ? <div className="shrink-0">{action}</div> : null}
      </div>
    </div>
  );
}

import type { ReactNode } from "react";

/**
 * 卡片标题。
 *
 * 对齐 Multica 官方与 CodeBuddy / MiniMax 控制台：卡片标题是纯文字，靠字号与 600 字重
 * 建立层级，不在标题前挂图标（2026-12-24 用户反馈：同一页里侧栏、KPI、卡片标题
 * 重复同一个图标，图标密度远高于参考站）。
 */
export function Heading({ children }: { children: ReactNode }) {
  return <span className="inline-flex items-center">{children}</span>;
}

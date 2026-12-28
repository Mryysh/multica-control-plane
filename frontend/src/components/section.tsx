import type { ReactNode } from "react";
import { Card } from "./ui";

// 无搜索框时的工具条行（如排行榜的分类下拉）：控件在同一行对齐。
// 有 SearchBox 的表格把筛选项作为 SearchBox 的 children 与搜索框同排，不再固定拆成两行。
// 控件高度与字号统一在各自组件里（主操作 32px / 表格行内 24px），这里只负责布局。
export function ToolbarRow({ children }: { children: ReactNode }) {
  return <div className="flex flex-wrap items-center gap-2">{children}</div>;
}

// 统一主表卡：必须带标题；工具栏固定放在卡内标题下方，表格紧跟其后。
// 这样搜索/筛选不再悬空在卡片之间，分析区与主表也有明确边界。
export function TableCard({
  title,
  extra,
  toolbar,
  children,
}: {
  title: ReactNode;
  extra?: ReactNode;
  toolbar?: ReactNode;
  children: ReactNode;
}) {
  return (
    <Card title={title} extra={extra}>
      {toolbar ? <div className="mb-3 space-y-2">{toolbar}</div> : null}
      {children}
    </Card>
  );
}

import {
  Activity,
  Bot,
  CalendarDays,
  Boxes,
  CircleDollarSign,
  Clock,
  Coins,
  FolderKanban,
  Gauge,
  Hash,
  HeartPulse,
  KeyRound,
  Layers,
  MessageSquare,
  Server,
  StickyNote,
  Tag,
  UserRound,
  Wifi,
  WifiOff,
  type LucideIcon,
} from "lucide-react";
import type { ReactNode } from "react";

const ICONS: Record<string, LucideIcon> = {
  工作区: Boxes,
  模块: FolderKanban,
  智能体: Bot,
  成员: UserRound,
  用户: UserRound,
  名称: Tag,
  标识: Hash,
  Key: KeyRound,
  任务: Layers,
  运行: Activity,
  窗口内运行: Activity,
  状态: Activity,
  更新时间: Clock,
  时间: Clock,
  更新: Clock,
  日期: CalendarDays,
  活跃: Activity,
  在线: Wifi,
  离线: WifiOff,
  缓存命中: Gauge,
  Issue: Layers,
  "创建任务": Layers,
  "创建 Issue": Layers,
  "智能体运行": Bot,
  Runtime: Server,
  运行时: Server,
  运行时供应商: Server,
  最近心跳: HeartPulse,
  标签: Tag,
  角色: UserRound,
  Token: Coins,
  费用: CircleDollarSign,
  耗时: Clock,
  运行数: Activity,
  模型供应商: Server,
  模型: Bot,
  输入: Coins,
  输出: Coins,
  缓存读: Layers,
  缓存写: Layers,
  来源: Tag,
  操作: StickyNote,
  内容: MessageSquare,
  处理人: UserRound,
  备注: StickyNote,
};

export function fieldIcon(label: string) {
  const Icon = ICONS[label];
  if (!Icon) return null;
  return <Icon className="size-3.5 shrink-0" aria-hidden="true" />;
}

/**
 * 卡片标题。
 *
 * 不再渲染图标：Multica 官方 KpiCard 与 Codebuddy 企业控制台的卡片标题都是纯文字，
 * 图标是早期自造的装饰——它不传达信息，只让标题行多一个视觉锚点，
 * 还导致不同卡片标题的左起点因图标宽度而漂移。
 * 参数保留是为了不改动 33 处调用点；传了也不画。
 */
export function Heading({ children }: { icon?: LucideIcon; children: ReactNode }) {
  return <span className="inline-flex items-center">{children}</span>;
}

// 表头不配图标：输入/输出、缓存读/写这些字段用的是同一个图标，
// 只增加视觉噪声，不提升辨识度。卡片标题同理（见 Heading）。
export function withFieldIcon(label: string) {
  return label;
}

import type { Page, StatsTab } from "../lib/types";

// 各页共用的外部状态：统计窗口、刷新计数、是否绕过缓存、跳页。
export type PageProps = {
  days: number;
  reload: number;
  noCache: boolean;
  // extra 用于跳转时带页内参数（例如从智能体档案直达统计页的「按智能体」维度）。
  onNavigate: (page: Page, q?: string, tab?: StatsTab, extra?: Record<string, string>) => void;
};

// 搜索词写进 URL 的两个页面（用量、智能体）共用。
export type SearchProps = {
  query: string;
  onQuery: (q: string) => void;
};

// 用量 / 错误页顶部的项目与归属筛选。
export type ReportFilterProps = {
  projectId?: string;
  squadId?: string;
  squadName?: string;
  workspaceId?: string;
};

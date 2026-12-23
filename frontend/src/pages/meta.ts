// 侧栏与页头的标题、短副标题。
import type { Page } from "../lib/types";

// 术语统一：任务 = Multica 的 issue；运行 = 智能体的一次执行；运行时 = 执行智能体的
// 本机 / 云端进程（agent_runtime）。副标题只说明这一页看什么，不写实现细节。
export const PAGE_META: Record<Page, [string, string]> = {
  overview: ["总览", "运行概览"],
  workspaces: ["工作区", ""],
  projects: ["模块", ""],
  agents: ["智能体", ""],
  members: ["成员", ""],
  runtimes: ["运行时", ""],
  clients: ["客户端", ""],
  stats: ["统计", ""],
  runs: ["运行记录", ""],
  prices: ["模型价目", ""],
  audit: ["操作日志", ""],
  ops: ["运行监控", ""],
};

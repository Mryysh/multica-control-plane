// 侧栏与页头的标题、短副标题。
import { t } from "../i18n";
import type { Page } from "../lib/types";

// 术语统一：任务 = Multica 的 issue；运行 = 智能体的一次执行；运行时 = 执行智能体的
// 本机 / 云端进程（agent_runtime）。副标题只说明这一页看什么，不写实现细节。
export const PAGE_META: Record<Page, [string, string]> = {
  overview: [t("总览"), t("运行概览")],
  workspaces: [t("工作区"), ""],
  projects: [t("项目"), ""],
  agents: [t("智能体"), ""],
  members: [t("成员"), ""],
  runtimes: [t("运行时"), ""],
  clients: [t("客户端"), ""],
  stats: [t("统计"), ""],
  runs: [t("运行记录"), ""],
  prices: [t("模型价目"), t("官方价优先，补充价目与别名兜底")],
  audit: [t("操作日志"), ""],
  ops: [t("运行监控"), ""],
};

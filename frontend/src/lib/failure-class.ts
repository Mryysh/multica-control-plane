// 失败分类的名称与配色：错误页与运行监控页共用，避免两处各写一套。
import { t } from "../i18n";
import type { FailureClass } from "./types";

export const CLASS_LABEL: Record<string, string> = {
  auth: t("认证"),
  rate_limit: t("限流"),
  timeout: t("超时"),
  provider: t("模型服务"),
  runtime: t("运行时"),
  agent: t("智能体"),
  other: t("其他"),
};

// 七类共用一条 destructive 色阶：整根柱读作「错误」，相邻分段又能区分。
// 向 --card 混色，深色主题下也不会糊成一片；顺序即堆叠顺序，最该先处理的在最前。
export const CLASS_COLOR: Record<string, string> = {
  auth: "var(--destructive)",
  rate_limit: "color-mix(in oklch, var(--destructive) 86%, var(--card))",
  timeout: "color-mix(in oklch, var(--destructive) 72%, var(--card))",
  provider: "color-mix(in oklch, var(--destructive) 60%, var(--card))",
  runtime: "color-mix(in oklch, var(--destructive) 48%, var(--card))",
  agent: "color-mix(in oklch, var(--destructive) 38%, var(--card))",
  other: "color-mix(in oklch, var(--destructive) 30%, var(--card))",
};

export const CLASS_ORDER: FailureClass[] = ["auth", "rate_limit", "timeout", "provider", "runtime", "agent", "other"];

export function classLabel(name: string) {
  return CLASS_LABEL[name] || name;
}

export function classColor(name: string) {
  return CLASS_COLOR[name] || CLASS_COLOR.other;
}

// 只画窗口里真出现过的分类：七类全上会让图例和悬停里塞满 0。
export function usedClasses(rows: Array<Record<string, number>>) {
  return CLASS_ORDER.filter((c) => rows.some((r) => (r[c] || 0) > 0));
}

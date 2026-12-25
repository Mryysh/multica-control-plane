import en from "./messages/en";

export type Locale = "zh-CN" | "en";

export const LOCALE_OPTIONS: ReadonlyArray<{ value: Locale; label: string }> = [
  { value: "zh-CN", label: "简体中文" },
  { value: "en", label: "English" },
];

const STORAGE_KEY = "locale";
const testProcess = globalThis as { process?: { env?: Record<string, string | undefined> } };
const isTestEnv = import.meta.env?.MODE === "test" || testProcess.process?.env?.NODE_ENV === "test";

function normalizeLocale(value: string | null | undefined): Locale | null {
  if (!value) return null;
  const lower = value.toLowerCase();
  if (lower === "zh-cn" || lower.startsWith("zh")) return "zh-CN";
  if (lower === "en" || lower.startsWith("en")) return "en";
  return null;
}

function detectLocale(): Locale {
  if (typeof window === "undefined") return "zh-CN";
  try {
    const saved = normalizeLocale(window.localStorage.getItem(STORAGE_KEY));
    if (saved) return saved;
  } catch {
    // localStorage 可能被禁用，退回浏览器语言。
  }
  if (isTestEnv) return "zh-CN";
  const language = typeof navigator !== "undefined" ? navigator.language : "";
  return language.toLowerCase().startsWith("zh") ? "zh-CN" : "en";
}

let activeLocale: Locale = detectLocale();
const zh: Record<string, string> = {
  "action.cancel": "取消",
};
const messages: Record<Locale, Record<string, string>> = { "zh-CN": zh, en };

// 当前语言（模块级状态）：t() 可在组件、常量与工具函数中直接使用；
// 切换语言会刷新页面，确保模块级常量也重新按新语言计算。
export function getLocale(): Locale {
  return activeLocale;
}

export function setLocale(locale: Locale): void {
  activeLocale = locale;
  if (typeof window !== "undefined") {
    try {
      window.localStorage.setItem(STORAGE_KEY, locale);
    } catch {
      // 存储不可用时只切换当前运行语言。
    }
  }
  applyDocumentLocale();
  if (typeof window !== "undefined" && !isTestEnv) window.location.reload();
}

export function applyDocumentLocale(): void {
  if (typeof document !== "undefined") document.documentElement.lang = activeLocale;
}

// 以简体中文文案为 msgid 的轻量翻译函数；英文词典缺项时回退到中文原文。
// 动态文案使用 {name} 占位符：t("共 {n} 条", { n: 12 })。
export function t(source: string, vars?: Record<string, string | number>): string {
  const template = messages[activeLocale]?.[source] ?? source;
  if (!vars) return template;
  return template.replace(/\{(\w+)\}/g, (match, key: string) => (key in vars ? String(vars[key]) : match));
}

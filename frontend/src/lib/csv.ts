// CSV 导出：在前端把当前筛选、排序后的行转成 CSV，不新增导出接口。
// 导出行为本身要进统一审计，所以下载后向服务端上报一次（导出内容不经过服务端）。
import { sendJSON } from "./api";

function toCSV(headers: string[], rows: Array<Array<string | number>>) {
  const cell = (v: string | number) => {
    const s = String(v ?? "");
    return /[",\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
  };
  return [headers, ...rows].map((row) => row.map(cell).join(",")).join("\n");
}

// 带 BOM，让 Excel 按 UTF-8 打开中文表头和内容。
export function downloadCSV(name: string, headers: string[], rows: Array<Array<string | number>>) {
  const blob = new Blob(["\ufeff" + toCSV(headers, rows)], { type: "text/csv;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = name.endsWith(".csv") ? name : `${name}.csv`;
  link.click();
  URL.revokeObjectURL(url);
  // 审计失败不拦截已经发生的下载；服务端会留下错误日志。
  void sendJSON("/api/exports", "POST", { page: name, rows: rows.length }).catch(() => {});
}

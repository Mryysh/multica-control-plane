// 失败构成在运行监控与错误页共用：同一条 8px 占比条 + 同一套图例（8px 色块、计数用正文色）。
import { t } from "../i18n";
import { fmtNum } from "../lib/format";
import { classColor, classLabel } from "../lib/failure-class";
import { SummaryBar, SummaryLegend } from "./summary";

export function FailureBreakdown({ classes }: { classes: { name: string; count: number }[] }) {
  const rows = classes.filter((c) => (c.count || 0) > 0);
  const total = rows.reduce((n, c) => n + (c.count || 0), 0);
  if (!total) return null;
  return (
    <>
      <SummaryBar
        label={t("失败构成")}
        segments={rows.map((c) => ({ key: c.name, value: c.count, total, color: classColor(c.name) }))}
      />
      <SummaryLegend
        items={rows.map((c) => ({ key: c.name, label: classLabel(c.name), value: fmtNum(c.count), color: classColor(c.name) }))}
      />
    </>
  );
}

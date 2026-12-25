// 运行时订阅额度：详情卡片（全部窗口）与列表状态列的紧凑摘要。
import { t } from "../i18n";
import { fmtTime } from "../lib/format";
import {
  describeRateLimits,
  rateLimitNow,
  rateLimitResetText,
  rateLimitShortLabel,
  rateLimitUsageText,
  rateLimitVerdict,
  rateLimitWindowLabel,
  runtimeReportsRateLimits,
  tightestRateLimitWindow,
  type RateLimitTone,
} from "../lib/rate-limits";
import type { RuntimeRateLimits } from "../lib/types";
import { Heading } from "./field";
import { Card } from "./ui";

const FILL_CLASS: Record<RateLimitTone, string> = {
  normal: "bg-primary",
  warning: "bg-warning",
  critical: "bg-destructive",
};

const TONE_TEXT: Record<RateLimitTone, string> = {
  normal: "text-muted-foreground",
  warning: "text-warning-strong",
  critical: "text-destructive",
};

export function RateLimitSection({ rateLimits, provider }: { rateLimits?: RuntimeRateLimits | null; provider: string }) {
  if (!runtimeReportsRateLimits(provider)) return null;
  const title = <Heading>{t("订阅额度")}</Heading>;
  if (!rateLimits) {
    return (
      <Card title={title}>
        <p className="text-body font-medium">{t("还没有额度数据")}</p>
        <p className="mt-1 text-caption text-muted-foreground">
          {t("该运行时下次执行运行时会自动记录。API Key 账号没有套餐额度。")}
        </p>
      </Card>
    );
  }
  const views = describeRateLimits(rateLimits, rateLimitNow());
  const plan = rateLimits.plan_type ? rateLimits.plan_type + " · " : "";
  return (
    <Card
      title={title}
      extra={<span className="text-caption text-muted-foreground">{plan}{t("更新于 {time}", { time: fmtTime(rateLimits.observed_at) })}</span>}
    >
      {views.length === 0 ? (
        <p className="text-caption text-muted-foreground">{t("最近一次上报中没有可显示的额度信息。")}</p>
      ) : (
        <ul className="space-y-3">
          {views.map((view, i) => {
            const pct = view.limited ? 100 : Math.min(100, Math.max(0, view.used ?? 0));
            const usage = rateLimitUsageText(view);
            const reset = rateLimitResetText(view);
            const verdict = rateLimitVerdict(view);
            const title = [
              rateLimitWindowLabel(view.window),
              usage || "",
              verdict || "",
              reset || "",
            ].filter(Boolean).join(" · ");
            return (
              <li key={view.window.kind + "-" + i} title={title}>
                <div className="flex flex-wrap items-baseline justify-between gap-2 text-caption">
                  <span className="font-medium">{rateLimitWindowLabel(view.window)}</span>
                  <span className="text-muted-foreground">
                    {usage ? (
                      <span className={"font-medium " + (view.tone === "normal" ? "text-foreground" : TONE_TEXT[view.tone])}>
                        {usage}
                      </span>
                    ) : null}
                    {usage && reset ? " · " : ""}
                    {reset}
                  </span>
                </div>
                <div className="mt-1.5 h-2 overflow-hidden rounded-full bg-muted">
                  <div className={"h-full rounded-full " + FILL_CLASS[view.tone]} style={{ width: pct + "%" }} />
                </div>
                {verdict ? <p className={"mt-1 text-caption " + TONE_TEXT[view.tone]}>{verdict}</p> : null}
              </li>
            );
          })}
        </ul>
      )}
      {rateLimits.credits ? (
        <p className="mt-3 border-t border-border pt-2 text-caption text-muted-foreground">
          {rateLimits.credits.unlimited
            ? t("Credits：不限")
            : rateLimits.credits.has_credits
              ? t("Credits：余额 {balance}", { balance: rateLimits.credits.balance })
              : t("Credits：无")}
        </p>
      ) : null}
    </Card>
  );
}

/** 状态列的紧凑额度摘要：只显示最接近上限的窗口，详情在悬停提示与展开面板里。 */
export function RateLimitBadge({ rateLimits, provider }: { rateLimits?: RuntimeRateLimits | null; provider: string }) {
  if (!runtimeReportsRateLimits(provider) || !rateLimits) return null;
  const tight = tightestRateLimitWindow(describeRateLimits(rateLimits, rateLimitNow()));
  if (!tight) return null;
  const usage = rateLimitUsageText(tight);
  if (!usage) return null;
  const text = tight.limited
    ? t("额度已触顶")
    : t("额度 {window} {percent}%", {
        window: rateLimitShortLabel(tight.window),
        percent: Math.round(tight.used ?? 0),
      });
  const tone = tight.tone === "critical" ? "text-destructive" : tight.tone === "warning" ? "text-warning-strong" : "text-muted-foreground";
  return (
    <span className={"mt-0.5 block whitespace-nowrap text-caption " + tone} title={rateLimitVerdict(tight) || usage}>
      {text}
    </span>
  );
}

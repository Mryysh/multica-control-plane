import type { ReactNode } from "react";
import { CircleCheck, KeyRound, LogIn, Moon, ShieldCheck, Sun, UserRound } from "lucide-react";
import type { AuthConfig } from "../lib/types";
import { btnClass } from "../components/button";
import { LOCALE_OPTIONS, getLocale, setLocale, t } from "../i18n";

function BrandMark() {
  return (
    <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-brand/12 text-brand" aria-hidden="true">
      <ShieldCheck className="size-4" />
    </span>
  );
}

function Chrome({ dark, onToggleTheme, children }: { dark: boolean; onToggleTheme: () => void; children: ReactNode }) {
  return (
    <div className="flex min-h-full flex-col bg-app-shell text-foreground">
      <header className="flex items-center justify-between gap-3 px-6 py-4">
        <div className="flex min-w-0 items-center gap-2.5">
          <BrandMark />
          <span className="truncate text-title-sm font-semibold">Multica</span>
          <span className="hidden truncate text-caption text-muted-foreground sm:inline">Control Plane</span>
        </div>
        <div className="flex items-center gap-2">
          <div className="inline-flex items-center gap-0.5 rounded-lg bg-muted p-0.5" role="group" aria-label={t("语言")}>
            {LOCALE_OPTIONS.map((item) => {
              const active = getLocale() === item.value;
              return (
                <button
                  key={item.value}
                  type="button"
                  aria-label={item.label}
                  aria-pressed={active}
                  title={item.label}
                  className={
                    "h-7 rounded-md px-2 text-caption transition-colors " +
                    (active
                      ? "bg-card font-medium text-foreground ring-1 ring-surface-border dark:bg-surface-selected"
                      : "text-muted-foreground hover:text-foreground")
                  }
                  onClick={() => setLocale(item.value)}
                >
                  {item.label}
                </button>
              );
            })}
          </div>
          <button
            type="button"
            aria-label={t("切换主题")}
            title={t("切换主题")}
            className="inline-flex size-8 items-center justify-center rounded-lg border border-surface-border bg-card text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
            onClick={onToggleTheme}
          >
            {dark ? <Sun className="size-3.5" /> : <Moon className="size-3.5" />}
          </button>
        </div>
      </header>
      <main className="flex flex-1 items-center justify-center px-6 pb-12">{children}</main>
    </div>
  );
}

const ERROR_HINTS: Record<string, string> = {
  oidc_denied: t("该账号不在访问名单内，无法登录。"),
  oidc_state: t("登录已过期，请重新登录。"),
  oidc_failed: t("OIDC 登录失败，请稍后重试。"),
  oidc_unavailable: t("OIDC 服务暂时不可用，请稍后重试。"),
  oidc_unconfigured: t("尚未配置 OIDC 登录。"),
  denied: t("该账号没有访问权限。"),
  unavailable: t("服务暂时不可用，请稍后重试。"),
};

export function LoginPage({
  auth,
  hint,
  failed,
  next,
  dark,
  onToggleTheme,
}: {
  auth: AuthConfig | null;
  hint: string;
  failed: boolean;
  next: string;
  dark: boolean;
  onToggleTheme: () => void;
}) {
  const password = auth?.password !== false;
  const oidc = !!auth?.oidc.enabled;
  const errorParam = new URLSearchParams(location.search).get("error") || "";
  const errorHint = ERROR_HINTS[errorParam];
  const message = hint || errorHint || "";
  const intro = password && oidc ? t("使用管理员账号或 OIDC 登录。") : password ? t("使用管理员账号登录。") : t("使用 OIDC 登录。");
  const points = [
    t("跨工作区成本 / 用量与运行观测"),
    t("运行时与客户端版本治理"),
    t("跨工作区访问名单与统一审计"),
  ];
  return (
    <Chrome dark={dark} onToggleTheme={onToggleTheme}>
      <div className="grid w-full max-w-4xl items-center gap-10 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <section className="hidden lg:block">
          <h1 className="max-w-lg text-balance text-display font-semibold tracking-tight">{t("自托管 Multica 的治理控制平面")}</h1>
          <p className="mt-4 max-w-md text-body text-muted-foreground">
            {t("汇总各工作区的运行、用量与成本，提供可审计的配置治理。")}
          </p>
          <ul className="mt-6 space-y-2.5 text-label text-muted-foreground">
            {points.map((text) => (
              <li key={text} className="flex items-start gap-2">
                <CircleCheck className="mt-0.5 size-4 shrink-0 text-brand" aria-hidden="true" />
                <span>{text}</span>
              </li>
            ))}
          </ul>
        </section>
        <section className="rounded-2xl border border-surface-border bg-card p-6">
          <h2 className="text-title-sm font-semibold">{t("登录")}</h2>
          <p
            role={failed || message ? "alert" : undefined}
            className={"mt-1 text-caption " + (failed || message ? "text-destructive" : "text-muted-foreground")}
          >
            {message || intro}
          </p>
          {auth === null ? (
            <p role="status" className="mt-4 text-caption text-muted-foreground">{t("正在准备登录…")}</p>
          ) : (
            <div className="mt-5 space-y-4">
              {password ? (
                <form method="post" action="/login" className="space-y-3">
                  <input type="hidden" name="next" value={next} />
                  <div className="space-y-1.5">
                    <label htmlFor="login-username" className="block text-label font-medium text-foreground">
                      {t("用户名")}
                    </label>
                    <div className="relative">
                      <UserRound className="pointer-events-none absolute top-2.5 left-2.5 size-3.5 text-muted-foreground" aria-hidden="true" />
                      <input
                        id="login-username"
                        name="username"
                        autoComplete="username"
                        required
                        autoFocus
                        aria-invalid={failed || undefined}
                        className="h-9 w-full rounded-md border border-surface-border bg-background pr-3 pl-8 text-body outline-none focus:ring-2 focus:ring-ring"
                      />
                    </div>
                  </div>
                  <div className="space-y-1.5">
                    <label htmlFor="login-password" className="block text-label font-medium text-foreground">
                      {t("密码")}
                    </label>
                    <div className="relative">
                      <KeyRound className="pointer-events-none absolute top-2.5 left-2.5 size-3.5 text-muted-foreground" aria-hidden="true" />
                      <input
                        id="login-password"
                        name="password"
                        type="password"
                        autoComplete="current-password"
                        required
                        aria-invalid={failed || undefined}
                        className="h-9 w-full rounded-md border border-surface-border bg-background pr-3 pl-8 text-body outline-none focus:ring-2 focus:ring-ring"
                      />
                    </div>
                  </div>
                  <button type="submit" className={btnClass("primary", "md", "h-9 w-full")}>
                    <LogIn className="size-4" aria-hidden="true" />
                    {t("进入控制台")}
                  </button>
                </form>
              ) : null}
              {oidc ? (
                <a
                  href={"/api/auth/oidc/start?next=" + encodeURIComponent(next)}
                  className={btnClass("outline", "md", "h-9 w-full")}
                >
                  {t("使用 OIDC 登录")}
                </a>
              ) : null}
              {!password && !oidc ? <p className="text-label text-muted-foreground">{t("还没有配置登录方式，请联系管理员。")}</p> : null}
            </div>
          )}
        </section>
      </div>
    </Chrome>
  );
}

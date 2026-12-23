import type { ReactNode } from "react";
import { KeyRound, LogIn, Moon, Sun, UserRound } from "lucide-react";
import type { AuthConfig } from "../lib/types";
import { btnClass } from "../components/button";

function BrandMark() {
  return (
    <svg className="size-7 text-brand" viewBox="0 0 80 80" aria-hidden="true">
      <polygon
        fill="currentColor"
        points="35,51.1 35,80 45,80 45,51.1 71.8,77.9 78.9,70.8 52.1,44 90,44 90,34 52.1,34 78.9,7.2 71.8,0.1 45,26.9 45,-11 35,-11 35,26.9 8.2,0.1 1.1,7.2 27.9,34 -10,34 -10,44 27.9,44 1.1,70.8 8.2,77.9"
        transform="translate(5, 5.5) scale(0.87)"
      />
    </svg>
  );
}

function Chrome({ dark, onToggleTheme, children }: { dark: boolean; onToggleTheme: () => void; children: ReactNode }) {
  return (
    <div className="flex min-h-full flex-col bg-app-shell text-foreground">
      <header className="flex items-center justify-between px-6 py-4">
        <div className="flex items-center gap-2">
          <BrandMark />
          <span className="text-title-sm font-semibold">Multica Control Plane</span>
        </div>
        <button
          type="button"
          aria-label="切换主题"
          className="inline-flex size-8 items-center justify-center rounded-lg border border-surface-border bg-card"
          onClick={onToggleTheme}
        >
          {dark ? <Sun className="size-3.5" /> : <Moon className="size-3.5" />}
        </button>
      </header>
      <main className="flex flex-1 items-center justify-center px-6 pb-10">{children}</main>
    </div>
  );
}

const ERROR_HINTS: Record<string, string> = {
  oidc_denied: "该账号不在访问名单内，无法登录。",
  oidc_state: "登录已过期，请重新登录。",
  oidc_failed: "OIDC 登录失败，请稍后重试。",
  oidc_unavailable: "OIDC 服务暂时不可用，请稍后重试。",
  oidc_unconfigured: "尚未配置 OIDC 登录。",
  denied: "该账号没有访问权限。",
  unavailable: "服务暂时不可用，请稍后重试。",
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
  const message = hint || ERROR_HINTS[errorParam] || "";
  return (
    <Chrome dark={dark} onToggleTheme={onToggleTheme}>
      <div className="grid w-full max-w-4xl items-center gap-8 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <section className="hidden lg:block">
          <h1 className="text-title font-semibold tracking-tight">自托管 Multica 的治理控制平面</h1>
          <p className="mt-3 text-body text-muted-foreground">
            汇总各工作区的运行、用量与成本，提供可审计的配置治理。
          </p>
          <ul className="mt-5 space-y-2 text-label text-muted-foreground">
            <li>· 跨工作区成本 / 用量与运行观测</li>
            <li>· 运行时与客户端版本治理</li>
            <li>· 跨工作区访问名单与统一审计</li>
          </ul>
        </section>
        <section className="rounded-2xl border border-border bg-card p-6">
          <h2 className="text-title-sm font-semibold">登录</h2>
          <p className={`mt-1 text-caption ${failed || message ? "text-destructive" : "text-muted-foreground"}`}>
            {message || (password && oidc ? "使用管理员账号或 OIDC 登录。" : password ? "使用管理员账号登录。" : "使用 OIDC 登录。")}
          </p>
          {auth === null ? (
            <p className="mt-4 text-caption text-muted-foreground">正在准备登录…</p>
          ) : (
            <div className="mt-4 space-y-3">
              {password ? (
                <form method="post" action="/login" className="space-y-2">
                  <input type="hidden" name="next" value={next} />
                  <label className="relative block">
                    <UserRound className="pointer-events-none absolute top-2.5 left-2.5 size-3.5 text-muted-foreground" />
                    <input
                      name="username"
                      autoComplete="username"
                      placeholder="用户名"
                      required
                      autoFocus
                      className="h-9 w-full rounded-md border border-surface-border bg-background pr-3 pl-8 text-body outline-none focus:ring-2 focus:ring-ring"
                    />
                  </label>
                  <label className="relative block">
                    <KeyRound className="pointer-events-none absolute top-2.5 left-2.5 size-3.5 text-muted-foreground" />
                    <input
                      name="password"
                      type="password"
                      autoComplete="current-password"
                      placeholder="密码"
                      required
                      className="h-9 w-full rounded-md border border-surface-border bg-background pr-3 pl-8 text-body outline-none focus:ring-2 focus:ring-ring"
                    />
                  </label>
                  <button type="submit" className={btnClass("primary", "md", "h-9 w-full")}>
                    <LogIn className="size-4" />
                    进入控制台
                  </button>
                </form>
              ) : null}
              {oidc ? (
                <a
                  href={`/api/auth/oidc/start?next=${encodeURIComponent(next)}`}
                  className="inline-flex h-9 w-full items-center justify-center gap-1.5 rounded-lg border border-surface-border text-label hover:bg-muted"
                >
                  使用 OIDC 登录
                </a>
              ) : null}
              {!password && !oidc ? <p className="text-label text-muted-foreground">还没有配置登录方式，请联系管理员。</p> : null}
            </div>
          )}
        </section>
      </div>
    </Chrome>
  );
}

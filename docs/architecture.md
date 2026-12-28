# 架构

## 运行形态

- 单 Go 二进制（`:8091`，`go:embed` 内嵌前端）与独立控制面 Postgres（`:5434`）。
- 读路径：通过只读账号、只读副本或稳定视图读取 Multica Postgres（`MULTICA_READ_DATABASE_URL`）；会话层默认启用 `default_transaction_read_only = on`。
- 写路径：仅写控制面库 `CONTROL_DATABASE_URL`（会话、访问名单、价目、审计），不写 Multica 业务数据，不持有上游令牌。

```
浏览器
  │ HTTP :8091（同源）
  ▼
┌──────────────────────────────────────────────┐
│ cmd/controlplane（Go 单二进制，embed web）     │
│  internal/api     路由 / 会话 / RBAC / 审计    │
│  internal/store   Multica 只读查询 + Demo      │
│  internal/usage   价格与用量计算                │
│  internal/appdb   控制面库                     │
│  internal/oidc    OIDC 客户端                  │
│  internal/applog  结构化日志与脱敏              │
└───────┬──────────────────────────────────────┘
        │ 只读
        ▼
  Multica Postgres
```

## 鉴权与会话

- 公开接口：`/api/health`、`/api/auth/config`、`/api/auth/oidc/start`、`/api/auth/oidc/callback`；其余 `/api/*` 需要登录。
- 登录方式：`POST /login`（`ADMIN_ACCOUNTS`）、`API_TOKEN` Bearer、OIDC。
- 会话：控制面库 `dashboard_session` 与签名 Cookie（HttpOnly、HTTPS 下 Secure、SameSite=Lax）；每次请求复核账号、名单与角色，变更即撤销。
- 角色：`admin` / `operator`；审计、访问名单与价目写接口仅管理员可用。
- CSRF：Cookie 会话下的非安全方法校验 Origin / Referer 与 Host（含 `X-Forwarded-Host`）同源；Bearer 请求不受影响。反向代理需传递 `X-Forwarded-Proto` 与 `X-Forwarded-Host`。

## 数据与兼容

- 已验证上游基线见 [docs/compat-matrix.md](compat-matrix.md)。
- 升级步骤：拉取上游指定提交 → 在 5435 纯净库执行迁移 → 运行 `make compat` → 完成真实库联调并更新兼容矩阵。

## 前端

- `frontend/`：React 19、TypeScript、Vite、Tailwind CSS 4、recharts、Radix Dialog、TanStack Query。
- 开发环境：Vite `:5173`，`/api` 代理到 `:8091`；发布时 `make web` 输出至 `cmd/controlplane/web` 并由 `go:embed all:web` 打包。
- 设计规范见 [docs/DESIGN.md](DESIGN.md)。

## 测试

- `make ci`：gofmt、`go vet`、`go test`、ESLint、`tsc --noEmit`、Vitest、i18n check。
- `make compat`：针对 `MULTICA_COMPAT_DSN` 运行只读兼容探针。

## 决策记录

- [ADR 0001：首版范围与非目标](adr/0001-v01-scope.md)
- [ADR 0002：只读控制面边界](adr/0002-readonly-control-plane.md)

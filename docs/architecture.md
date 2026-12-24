# 架构

## 运行形态

- **单 Go 二进制**（`:8091`，`go:embed` 内嵌前端产物）+ **独立控制面 Postgres**（`:5434`）。不引入 Redis、消息队列、微服务或独立 BFF。
- **读路径**：控制面通过只读账号 / 只读副本 / 稳定视图读取 Multica Postgres（`MULTICA_READ_DATABASE_URL`）；会话层默认 `default_transaction_read_only = on`。
- **写路径**：控制面只写自己的控制面库 `CONTROL_DATABASE_URL`（会话、访问名单、价目、审计）。不提供向 Multica 写入的接口或令牌，不修改 Multica 业务数据。

```
浏览器
  │ HTTP :8091（同源，无 CORS）
  ▼
┌──────────────────────────────────────────────┐
│ cmd/controlplane（Go 单二进制，embed web）     │
│  internal/api     路由/会话/RBAC/审计/处理器   │
│  internal/store   只读 Multica 查询 + Demo      │
│  internal/usage   价格/用量计算                 │
│  internal/appdb   控制面库（迁移/会话/审计/价目）│
│  internal/oidc    通用 OIDC 客户端               │
│  internal/applog  slog / request_id / 脱敏      │
└───────┬──────────────────────────────────────┘
        │ 只读
        ▼
  Multica Postgres
```

## 请求鉴权

- `/api/health`、`/api/auth/config`、`/api/auth/oidc/start`、`/api/auth/oidc/callback` 公开；其余 `/api/*` 需要登录。
- 登录入口：`POST /login`（`ADMIN_ACCOUNTS`）、`API_TOKEN` Bearer、OIDC（`/api/auth/oidc/start` → 回调 `/api/auth/oidc/callback`）。
- 会话：控制面库 `dashboard_session` + Cookie `dashboard_session`（HttpOnly、按 HTTPS 置 Secure、SameSite=Lax，HMAC 签名）；请求时复核账号/名单/角色，变化即撤销。
- 角色：`admin` / `operator`；审计、访问名单、价目写接口仅管理员可用。
- CSRF：Cookie 会话下的写请求（非 GET/HEAD/OPTIONS）校验 Origin / Referer 与 Host（含 `X-Forwarded-Host`）同源，跨站返回 403；Bearer 令牌请求不受影响。反向代理需正确传递 `X-Forwarded-Proto` / `X-Forwarded-Host`。
- 未知/越权写请求返回 403 或 401，并尽力写审计。

## 数据与兼容

- `docs/compat-matrix.md` 记录与上游 schema 的差异：成员统计不再依赖非上游表；`to_jsonb()` 读取的可选扩展字段在纯净上游为空；核心只读查询已在 `c35fd3a59`（迁移 988）与最新 `c917fbceec62`（迁移 1045、200 张表，真实库联调）验证。
- 上游升级步骤：拉取官方源码 → 在 5435 纯净库跑迁移 → `make compat` → 更新兼容矩阵。

## 前端

- `frontend/`：React 19 + TypeScript + Vite + Tailwind CSS 4 + recharts + Radix Dialog + TanStack Query。
- 开发态：Vite `:5173`，`/api` 代理到 Go `:8091`（HMR）；发布态：`make web` 输出到 `cmd/controlplane/web`，由 `go:embed all:web` 打包。
- 设计规范见 [docs/DESIGN.md](DESIGN.md)。

## 测试

- `go test ./cmd/... ./internal/...`：store / usage / appdb / API 单元测试。
- `make compat`：针对 `MULTICA_COMPAT_DSN`（默认 127.0.0.1:5435 纯净上游库）运行只读兼容探针。
- 前端：`npm run lint`、`npm run typecheck`、`npm test`（Vitest）。

## 决策记录

- [ADR 0001：首版范围与非目标](adr/0001-v01-scope.md)
- [ADR 0002：只读控制面边界](adr/0002-readonly-control-plane.md)

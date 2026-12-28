# Multica Control Plane

简体中文 | [English](README.en.md)

面向自托管 [Multica](https://github.com/multica-ai/multica) 的开源治理控制平面（非官方社区项目）。它把跨工作区的成本 / 用量、运行与客户端状态、访问与审计集中到一个默认只读的控制台。

> 本项目与 Index Labs / Multica 官方无关联，基于 Multica 生态构建；Multica 是其各自权利人的商标。

## 界面截图

演示模式（`DEMO_MODE=1`，内置样例数据）下的总览与运行监控：

![总览](docs/screenshots/overview-zh.png)

![运行监控](docs/screenshots/ops-zh.png)

## 功能

- **跨工作区观测**：总览、统计（用量 / 错误）、运行记录、工作区、模块、成员、智能体、运行时、客户端
- **成本归因**：8 个维度（成员 / 智能体 / 工作区 / 模型 / 供应商 / 模块 / 小队 / 运行时）+ 官方价优先、本地价目 / 别名 / 不计价兜底
- **治理与审计**：本地管理员账号、访问令牌、通用 OIDC 登录、访问名单、admin / operator 角色、统一审计日志、模型价目管理
- **运维辅助**：运行监控（实例健康 / 队列 / 数据新鲜度 / 跨维度核对）、客户端版本治理、daemon 版本快照
- **交付形态**：单个 Go 二进制（内嵌 React 前端）+ 独立控制面 Postgres；默认只读，不写 Multica 业务表
- **中英双语**：界面与接口返回文案支持简体中文与 English，首次按浏览器语言自动选择，可在左下角账号菜单切换

## 架构

```
浏览器 ──HTTP :8091──▶ Multica Control Plane（Go 单二进制，embed React UI）
                         ├── 控制面库（Postgres :5434）：会话 / 审计 / 访问名单 / 价目
                         └── Multica 只读库：统计、成本与观测（只读事务 / 只读账号 / 只读副本）
```

源码前后端分离：`frontend/`（React 19 + Vite + Tailwind 4）与 `cmd/`、`internal/`（Go）独立开发；发布时由 `make web` 构建前端并通过 `go:embed` 打入同一二进制。

## 快速开始

### Docker Compose

```bash
cp .env.example .env.local
# 编辑 .env.local：设置 MULTICA_READ_DATABASE_URL、ADMIN_ACCOUNTS / OIDC 等
# 未接入真实库时可先保留 DEMO_MODE=1 预览演示数据
docker compose up -d --build
# 打开 http://localhost:8091
```

### 本地开发（WSL2 Ubuntu / Linux）

依赖：Go 1.25+、Node 24（建议 nvm，见 `.nvmrc`）、GNU make、Docker（用于本地控制面库）。

```bash
cp .env.example .env.local
make doctor        # 检查工具链与端口
make demo          # 首次自动构建前端；演示模式不连库：http://127.0.0.1:8091
make run           # 启动 control-db（:5434）并运行服务（读取 .env.local）
make ci            # gofmt / go vet / go test + 前端 lint / typecheck / vitest / i18n check
```

前端产物缺失时 `make demo` / `make run` 会自动执行一次 `make web`；只改前端时可单独运行 `make web`，或用 `cd frontend && npm run dev` 启动 Vite 开发服务器（`/api` 代理到 8091）。

## 配置

| 变量 | 默认 / 说明 |
| --- | --- |
| `LISTEN_ADDR` | `:8091`，控制面监听地址 |
| `DEMO_MODE` | `1` 时使用内存样例数据，不连任何数据库；生产禁止 |
| `MULTICA_READ_DATABASE_URL` | Multica 只读连接串（只读账号 / 只读副本 / 稳定视图）；本地快速开始前请先在 Multica 库上设置只读账号 |
| `CONTROL_DATABASE_URL` | 控制面自有库连接串（默认 `postgres://control:control@127.0.0.1:5434/control?sslmode=disable`） |
| `ADMIN_ACCOUNTS` | 本地管理员，`user:pass` 逗号分隔；`APP_ENV=production` 时拒绝占位密码 `CHANGE_ME`，建议配合 OIDC 使用 |
| `API_TOKEN` | 可选，Bearer 访问令牌（脚本 / 自动化，等效管理员；兼容旧名 `DASHBOARD_TOKEN`） |
| `SESSION_SECRET` | 会话签名密钥；`APP_ENV=production` 时必填且 ≥32 字符 |
| `SESSION_TTL_HOURS` | 会话绝对有效期，默认 12 小时 |
| `APP_ENV` | `production` 时强制登录方式 + 强 `SESSION_SECRET` 并禁止 `DEMO_MODE` |
| `OIDC_ISSUER` / `OIDC_CLIENT_ID` / `OIDC_CLIENT_SECRET` | 通用 OIDC 登录；三项齐备后启用（发现地址 `{issuer}/.well-known/openid-configuration`，支持 userinfo 返回 email） |
| `OIDC_REDIRECT_URI` | 可选；不填时为 `{当前站点}/api/auth/oidc/callback` |
| `OIDC_ALLOWED_EMAILS` | OIDC 登录启动兜底名单；日常在「访问名单」页面维护（`access_user`） |
| `DASHBOARD_ADMIN_EMAILS` | OIDC 登录中拥有管理员角色的邮箱（其余通过名单的账号为只读运营） |
| `MULTICA_API_URL` | 可选；Multica 主服务地址，仅用于「运行监控」页探测主服务健康状态，不用于写入 |
| `DB_READONLY_SESSION` | 默认 `true`：对 Multica 库开启只读事务 |
| `LOG_LEVEL` / `LOG_FORMAT` | `info` / `text`（或 `json`） |

## 登录与权限

- 角色只有两个：**管理员**（可读写治理数据、价目、访问名单）与**只读运营**（只能看统计与控制台）
- 管理员来源：`ADMIN_ACCOUNTS`、`API_TOKEN`、或 OIDC 邮箱位于 `DASHBOARD_ADMIN_EMAILS`
- OIDC 登录还需要在访问名单中：环境变量 `OIDC_ALLOWED_EMAILS` ∪ 控制面库 `access_user`；两边都为空时拒绝所有 OIDC 登录
- 会话保存在控制面库 `dashboard_session`，浏览器 Cookie 只有随机会话号 + HMAC 签名（HttpOnly / Secure / SameSite=Lax）；到期、退出、移出名单或角色变化后旧会话立即失效
- 登录、退出、导出与全部管理写操作写入统一审计 `audit_log`

## 兼容性

已验证的纯净上游基线：`multica-ai/multica` main @ `e9faee601dfc`（2026-12-24，迁移至 `1045_wakeup_change_actor`，public 表 200 张；旧基线 `c35fd3a59` / 迁移 988 已通过，最新上游已完成真实库联调；验收基于 `c917fbce`，随后同步到同迁移的 `e9faee60`）。
上游发布节奏较快（官方 README 说明多数工作日发版，巡检时最新 release 为 v0.17.3 / 2026-12-24），因此本仓库固定记录已验证的提交基线，而不追逐每个提交。详细核对记录、限制与上游巡检记录见 [docs/compat-matrix.md](docs/compat-matrix.md)。控制面读取的是 Multica 的数据库 schema，升级上游前请先跑 `make compat`（需要 5435 纯净上游库）。

## 开发命令

| 命令 | 说明 |
| --- | --- |
| `make doctor` | 检查工具链、Node、Docker 与端口 |
| `make demo` | 演示模式（内存数据，不连库） |
| `make run` | 启动 control-db（:5434）+ 服务（:8091，读取 `.env.local`） |
| `make web` | 构建前端并写入 `cmd/controlplane/web`（构建产物不入库） |
| `make build` | 先构建前端，再生成 `.bin/multica-control-plane` |
| `make ci` | 提交门禁：gofmt / go vet / go test + 前端 lint / typecheck / vitest |
| `make compat-db` | 启动 127.0.0.1:5435 的纯净上游 Postgres（需拉取官方源码并跑迁移） |
| `make compat` | 对 `MULTICA_COMPAT_DSN`（默认 5435）运行只读兼容探针 |

前端命令统一通过 `./scripts/with-node.sh` 使用 nvm 中的 Node（`.nvmrc`）。

## 目录结构

```
cmd/controlplane/    进程入口，embed 前端
internal/
  api/               HTTP 路由、会话、RBAC、审计、价目、访问名单与观测处理器
  appdb/             控制面库：迁移、会话、审计、价目、访问名单
  config/            环境变量校验
  oidc/              通用 OIDC 客户端
  store/             Multica 只读查询（Postgres + Demo）
  usage/             Token / 费用计算与价目解析
  applog/            结构化日志、request_id、敏感信息脱敏
frontend/            React + Vite + TypeScript + Tailwind CSS 4
frontend/src/styles/tokens.css  设计 token（唯一样式来源）
deploy/compose.dev.yaml  开发用控制面库 / 纯净上游库
compose.yaml         一体化 Docker Compose 部署
docs/                architecture.md、DESIGN.md、compat-matrix.md、adr/
```

## 安全说明

- 生产环境（`APP_ENV=production`）强制配置登录方式与 ≥32 字符的 `SESSION_SECRET`，否则拒绝启动；禁止 `DEMO_MODE=1`
- 对 Multica 库使用只读账号，并在会话层强制只读事务；建议指向只读副本或稳定视图
- 控制面不提供向 Multica 写入的接口，也不持有 Multica 管理员令牌
- `/api/health` 不鉴权且不返回数据库原始错误；其余 `/api/*` 默认需要登录
- 发现安全问题请按 [SECURITY.md](SECURITY.md) 私下报告

## 贡献与反馈

欢迎提交 Issue 和 PR：先阅读 [CONTRIBUTING.md](CONTRIBUTING.md)，按模板提供复现步骤、控制面版本与环境；界面改动请附演示数据截图（桌面 + 窄屏）。Multica 本体（服务端 / 桌面端 / CLI / daemon）的问题请反馈到 [multica-ai/multica](https://github.com/multica-ai/multica/issues)，控制面自身的漏洞请按 [SECURITY.md](SECURITY.md) 私下报告。

## 许可证与致谢

本项目代码以 [Apache License 2.0](LICENSE) 发布。它是基于 [Multica](https://github.com/multica-ai/multica) 的独立伴生项目，不捆绑或运行 Multica 服务端/前端；前端设计 token 与模型价目口径参考/衍生自 Multica（Multica License），归属与声明见 [NOTICE](NOTICE) 与 [third_party/multica/LICENSE](third_party/multica/LICENSE)。

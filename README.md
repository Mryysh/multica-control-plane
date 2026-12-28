# Multica Control Plane

简体中文 | [English](README.en.md) | [项目主页](https://mryysh.github.io/multica-control-plane/)

面向自托管 Multica 的只读治理控制台，提供跨工作区用量与成本、运行与客户端观测、访问名单、模型价目和审计能力。

> 本项目为独立社区项目，与 Index Labs / Multica 官方无关联，不使用 Multica 图形标识；Multica 为其权利人的商标。

## 界面截图

演示模式（`DEMO_MODE=1`）：

![总览](docs/screenshots/overview-zh.png)

![运行监控](docs/screenshots/ops-zh.png)

## 功能

- 跨工作区观测：总览、统计（用量 / 错误）、运行记录、工作区、项目、成员、智能体、运行时、客户端
- 成本归因：按成员、智能体、工作区、模型、供应商、项目、小队、运行时 8 个维度；支持模型价目、别名、不计价清单与 JSON 批量导入（附 OpenRouter 价目快照脚本）
- 治理与审计：本地管理员、访问令牌、OIDC、访问名单、管理员 / 只读运营角色、统一审计日志
- 运行监控：实例健康、队列压力、数据新鲜度、跨维度核对
- 交付形态：单个 Go 二进制（内嵌 React 前端）与独立控制面 Postgres；对 Multica 库只读
- 语言：简体中文与 English

## 架构

```
浏览器 ──HTTP :8091──▶ Multica Control Plane（Go 单二进制，embed React UI）
                         ├── 控制面库（Postgres :5434）：会话 / 审计 / 访问名单 / 价目
                         └── Multica 只读库：统计、成本与观测（只读事务）
```

前端位于 `frontend/`（React 19、Vite、Tailwind CSS 4），后端位于 `cmd/`、`internal/`（Go）。发布时由 `make web` 构建前端并通过 `go:embed` 打入二进制。

## 快速开始

### Docker Compose

```bash
cp .env.example .env.local
# 演示模式可直接启动；接入真实库时配置 MULTICA_READ_DATABASE_URL 与 ADMIN_ACCOUNTS 或 OIDC
docker compose up -d --build
# 访问 http://localhost:8091
```

未接入真实库时可在 `.env.local` 中保留 `DEMO_MODE=1` 预览演示数据；演示模式未配置登录方式时无需登录。

### 本地开发（WSL2 Ubuntu / Linux）

依赖：Go 1.27+、Node 24（`.nvmrc`，建议 nvm）、GNU make、Docker。

```bash
cp .env.example .env.local
make doctor        # 检查工具链与端口
make demo          # 演示模式，首次自动构建前端：http://127.0.0.1:8091
make run           # 启动 control-db（:5434）并运行服务
make ci            # gofmt / go vet / go test + 前端 lint / typecheck / test / i18n
```

首次运行 `make demo` 或 `make run` 时若前端产物缺失会自动构建。修改前端可运行 `make web`，或使用 `cd frontend && npm run dev` 启动 Vite 开发服务器（`/api` 代理到 8091）。

## 配置

| 变量 | 说明 |
| --- | --- |
| `LISTEN_ADDR` | 监听地址，默认 `:8091` |
| `DEMO_MODE` | `1` 使用内存演示数据；生产环境禁止 |
| `MULTICA_READ_DATABASE_URL` | Multica 只读库连接串 |
| `CONTROL_DATABASE_URL` | 控制面库连接串，默认指向 `127.0.0.1:5434` |
| `ADMIN_ACCOUNTS` | 本地管理员 `user:pass`，逗号分隔；生产环境拒绝 `CHANGE_ME` |
| `API_TOKEN` | Bearer 访问令牌（兼容旧名 `DASHBOARD_TOKEN`） |
| `SESSION_SECRET` | 会话签名密钥；`APP_ENV=production` 时必填，至少 32 字符 |
| `SESSION_TTL_HOURS` | 会话有效期，默认 12 小时 |
| `APP_ENV` | 设为 `production` 时强制登录方式、强密钥并禁止演示模式 |
| `OIDC_ISSUER` / `OIDC_CLIENT_ID` / `OIDC_CLIENT_SECRET` | 通用 OIDC 登录配置，三项齐备后启用 |
| `OIDC_REDIRECT_URI` | OIDC 回调地址，默认 `{当前站点}/api/auth/oidc/callback` |
| `OIDC_ALLOWED_EMAILS` | OIDC 登录初始访问名单 |
| `DASHBOARD_ADMIN_EMAILS` | OIDC 管理员邮箱，其余名单账号为只读运营 |
| `MULTICA_API_URL` | 可选，仅用于运行监控页的主服务健康探测 |
| `DB_READONLY_SESSION` | 默认 `true`，对 Multica 库启用只读事务 |
| `LOG_LEVEL` / `LOG_FORMAT` | 日志级别与格式（`text` / `json`） |

## 模型价目与导入

控制面优先使用内置的 Multica 官方价；仅当官方未收录某个模型时，才使用控制面库中的 `model_price` / `model_price_alias` 兜底。可在「模型价目」页面手动新增或编辑、绑定模型别名、把无需计价的用量名标记为不计价，或批量导入 JSON 快照。

导入文件支持 `{"prices":[...]}`（也接受直接数组），单价单位为 **USD / 百万 Token**；`key`、`input`、`output` 必填，`cache_read`、`cache_write` 可省略，`is_free` 可选：

```json
{
  "prices": [
    {
      "key": "openai/gpt-5",
      "input": 1.25,
      "output": 10,
      "cache_read": 0.125,
      "cache_write": 0,
      "source": "openrouter"
    }
  ]
}
```

- 导入按 `key` 覆盖已有行，未提及的行保持不变；已确认免费的模型在导入单价仍全为 0 时保留免费标记；不合法条目会被跳过并在页面列出原因（`key_invalid` / `value_invalid` / `free_not_zero`）。
- 导入前页面会预览将新增与覆盖的条数；导入与手工修改均写入审计日志，且仅管理员可操作。
- 仓库自带 OpenRouter 价目脚本，可生成与导入格式一致的快照：

```bash
go run ./scripts/gen-openrouter-prices -o prices.json
# 只导出指定 vendor
go run ./scripts/gen-openrouter-prices -vendors openai,anthropic,google -o prices.json
```

然后在「模型价目」页面点击「导入价目」选择 `prices.json`。脚本按 OpenRouter 的 `/api/v1/models` 价格生成 `source: "openrouter"` 的快照（`vendor/model` 键），只对内置官方价未收录的模型生效。

## 权限与登录

- 角色：管理员（治理配置读写）与只读运营（只读访问）
- 管理员来源：`ADMIN_ACCOUNTS`、`API_TOKEN`、或 OIDC 邮箱位于 `DASHBOARD_ADMIN_EMAILS`
- OIDC 登录需在访问名单内：`OIDC_ALLOWED_EMAILS` 或控制面库 `access_user`
- 会话存放在控制面库 `dashboard_session`，Cookie 包含随机会话号与 HMAC 签名（HttpOnly、SameSite=Lax，HTTPS 下 Secure）；退出、移出名单或角色变更后会话失效
- 登录、退出、导出与管理写操作写入审计日志

## 兼容性

已验证基线：`multica-ai/multica` `v0.18.0` @ `6fa2e2ea96c5`（2026-12-28，迁移 `1062_browser_push_expires_idx`，public 表 202 张）。控制面通过只读查询读取 Multica Postgres schema；升级上游前运行 `make compat`。详细说明见 [docs/compat-matrix.md](docs/compat-matrix.md)。

## 开发命令

| 命令 | 说明 |
| --- | --- |
| `make doctor` | 检查工具链、Node、Docker 与端口 |
| `make demo` | 演示模式（内存数据） |
| `make run` | 启动 control-db 并运行服务 |
| `make web` | 构建前端到 `cmd/controlplane/web` |
| `make build` | 构建前端并生成 `.bin/multica-control-plane` |
| `make ci` | 提交门禁：gofmt / go vet / go test + 前端 lint / typecheck / test / i18n |
| `make compat-db` | 启动 `127.0.0.1:5435` 纯净上游库 |
| `make compat` | 对 `MULTICA_COMPAT_DSN` 运行只读兼容探针 |

前端命令通过 `./scripts/with-node.sh` 使用 `.nvmrc` 指定的 Node。

## 目录结构

```
cmd/controlplane/    进程入口，embed 前端
internal/
  api/               HTTP 路由、会话、RBAC、审计、价目、访问名单与观测接口
  appdb/             控制面库：迁移、会话、审计、价目、访问名单
  config/            环境变量校验
  oidc/              OIDC 客户端
  store/             Multica 只读查询与演示数据
  usage/             Token / 费用计算与价目解析
  applog/            结构化日志、request_id、敏感信息脱敏
frontend/            React + Vite + TypeScript + Tailwind CSS 4
frontend/src/styles/tokens.css  设计 token
deploy/compose.dev.yaml  开发环境数据库
compose.yaml         一体化部署
docs/                架构、设计规范与兼容矩阵
scripts/             辅助脚本（含 gen-openrouter-prices）
```

## 安全

- 生产环境（`APP_ENV=production`）要求配置登录方式与至少 32 字符的 `SESSION_SECRET`，并禁止 `DEMO_MODE=1`
- Multica 库使用只读账号，并在会话层强制只读事务
- 控制面不提供向 Multica 写入的接口，也不持有 Multica 管理员令牌
- `/api/health` 无需鉴权且不返回数据库原始错误；其余 `/api/*` 需要登录
- 安全问题请按 [SECURITY.md](SECURITY.md) 私下报告

## 贡献

欢迎提交 Issue 与 PR。开始前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md)；界面改动请附演示数据截图（桌面与窄屏）。Multica 本体问题请反馈至 [multica-ai/multica](https://github.com/multica-ai/multica/issues)，本项目漏洞请按 [SECURITY.md](SECURITY.md) 报告。

## 许可证与致谢

本项目代码以 [Apache License 2.0](LICENSE) 发布。项目基于 [Multica](https://github.com/multica-ai/multica) 生态构建，不捆绑或运行 Multica 服务端与前端；前端设计 token 与模型价目口径参考 Multica（Multica License），归属声明见 [NOTICE](NOTICE) 与 [third_party/multica/LICENSE](third_party/multica/LICENSE)。

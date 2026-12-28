# Multica Control Plane · AGENTS.md

## 常用命令（仓库根目录执行）
- `make doctor`：检查工具链、Node、Docker 与端口。
- `make demo`：演示模式，内存数据，不连库（:8091）。
- `make run`：启动 control-db（:5434）与服务（:8091，读取 `.env.local`）。
- `make ci`：gofmt / go vet / go test + 前端 lint / typecheck / vitest / i18n check。
- `make web` / `make build`：构建前端（写入 `cmd/controlplane/web`）/ 单二进制 `.bin/multica-control-plane`。
- `make compat-db` / `make compat`：纯净上游库与只读兼容探针。

## 开发约定
- **Node**：使用 `./scripts/with-node.sh`（nvm，`.nvmrc` = 24.14.0）；不要使用 Windows 侧 `/mnt/*` 的 npm。
- **端口**：控制面 8091；控制面库 5434；纯净上游库 5435。compose 项目名固定 `multica-control-plane`。
- **只读**：不写 Multica 业务表；不添加向 Multica 写入的接口或令牌。
- **兼容**：不依赖非上游 schema 字段、迁移或私有管理接口；修改查询后运行 `make compat`。
- **术语**：界面与文档使用上游官方中文（工作区、项目、任务、智能体、小队、运行时、成员、技能）；禁止使用内部别名。
- **公开内容**：不写入内部域名、邮箱、项目名、内部功能标识或真实示例数据；不使用 Multica 图形 logo。
- **前端**：构建产物不入库（`cmd/controlplane/web` 除 `.gitkeep` 外忽略）；设计遵循 `docs/DESIGN.md`，样式只使用 `tokens.css` 与共享组件。
- **API**：统一走 `/api/*` JSON，Cookie 会话与管理写接口服务端 RBAC 校验；写操作写入审计。

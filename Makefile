SHELL := /bin/bash
.DEFAULT_GOAL := help

DOCKER_COMPOSE := docker compose -f deploy/compose.dev.yaml -p multica-control-plane
GO_PKGS := ./cmd/... ./internal/... ./scripts/...
COMPAT_DSN ?= postgres://multica:multica@127.0.0.1:5435/multica?sslmode=disable

.PHONY: help doctor demo run control-db compat-db web web-assets build test ci docker compat fmt

help: ## 显示可用命令
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-12s %s\n", $$1, $$2}'

doctor: ## 检查 WSL 工具链与端口
	@bash ./scripts/doctor.sh

fmt: ## 格式化 Go 代码
	@gofmt -w cmd internal scripts

control-db: ## 启动控制面库（127.0.0.1:5434）
	@$(DOCKER_COMPOSE) up -d control-db

run: control-db web-assets ## 启动控制面（读取 .env.local，监听 :8091）
	@set -a; [ ! -f .env.local ] || . ./.env.local; set +a; go run ./cmd/controlplane

demo: web-assets ## 演示模式（不连库）
	@DEMO_MODE=1 go run ./cmd/controlplane

test: ## Go 单元测试
	@go test $(GO_PKGS)

ci: ## 提交 / PR 门禁：gofmt、go vet/test、前端 lint/typecheck/test/i18n
	@test -z "$$(gofmt -l cmd internal scripts 2>/dev/null)" || (echo "gofmt required: run make fmt" && exit 1)
	@go vet $(GO_PKGS)
	@go test $(GO_PKGS)
	@if [ -f frontend/package.json ]; then ./scripts/with-node.sh sh -c 'cd frontend && ([ -d node_modules ] || npm ci) && npm run lint && npm run typecheck && npm test && npm run i18n:check'; fi

web-assets: ## 前端产物缺失时自动构建（供 demo / run 首次启动）
	@if [ -f frontend/package.json ] && [ ! -f cmd/controlplane/web/index.html ]; then $(MAKE) --no-print-directory web; fi

web: ## 构建前端并写入 embed 目录
	@if [ -f frontend/package.json ]; then find cmd/controlplane/web -mindepth 1 ! -name .gitkeep -delete 2>/dev/null || true; ./scripts/with-node.sh sh -c 'cd frontend && ([ -d node_modules ] || npm ci) && npm run build'; else echo "frontend not initialized yet"; fi

build: web ## 构建单二进制 .bin/multica-control-plane
	@mkdir -p .bin
	@go build -o .bin/multica-control-plane ./cmd/controlplane

docker: ## 构建 Docker 镜像
	@docker build -t multica-control-plane:dev .

compat-db: ## 启动纯净上游库（127.0.0.1:5435）
	@$(DOCKER_COMPOSE) --profile compat up -d upstream-db

compat: ## 对纯净上游库运行只读兼容探针（MULTICA_COMPAT_DSN，默认 5435）
	@MULTICA_COMPAT_DSN="$(COMPAT_DSN)" go test ./internal/store -run 'TestUpstreamCompat' -v

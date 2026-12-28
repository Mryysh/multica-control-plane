# 兼容矩阵

## 已验证基线

| 项目 | 值 |
| --- | --- |
| 上游仓库 | `multica-ai/multica` |
| 已验证版本 | `v0.18.0`（2026-12-28） |
| 已验证提交 | `6fa2e2ea96c5`（2026-12-28） |
| 迁移版本 | `1062_browser_push_expires_idx` |
| public 表数量 | 202 |
| 验证方式 | 官方 v0.18.0 migrate 纯净库迁移（pgvector 镜像）、只读兼容探针、本地官方 backend 真实数据联调 |

## 只读查询覆盖

`make compat` 覆盖 Ping、Overview、Workspaces、Projects、Agents、Members、Usage、Errors、Runtimes、FilterOptions、Ops、Monitor、ClientUsage、Search、Runs。空库下详情接口返回 `ErrNotFound` 属于预期结果。成员查询不依赖 `service_account` 表。

## 上游 schema 约定

- 核心表：`workspace`、`member`、`user`、`agent`、`issue`、`project`、`squad`、`agent_task_queue`、`task_usage`、`task_usage_hourly`、`agent_runtime`、`runtime_rate_limit`、`client_usage_daily`、`feedback`、`issue_status`、`squad_member`、`issue_label`、`agent_skill`、`skill`、`autopilot`、`autopilot_run`、`chat_session`、`activity_log`。
- 关键列：`agent.model`；`agent_runtime` 的 `shared_with` / `max_concurrent_tasks` / `custom_name` / `visibility` / `profile_id` / `daemon_id`；`agent_task_queue` 的 `accountable_user_id` / `squad_id` / `usage_squad_id` / `completed_at`；`task_usage_hourly` 的 `squad_id` / `uncosted_input_tokens`；`client_usage_daily.activity_date`。
- `agent_runtime.metadata`：`cli_version` 表示 Multica 守护进程版本，`version` 表示 agent CLI 工具版本。
- `agent_runtime.runtime_mode` 取值为 `local` / `cloud`；历史值 `cloud_service` 仅做兼容展示，云端合计为 `cloud + cloud_service`。

## 可选扩展字段

以下字段通过 `to_jsonb()` 读取，纯净上游为空，不影响核心查询：

| 对象 | 用途 | 处理 |
| --- | --- | --- |
| `user.chinese_name` / `user.oa_account` | 可选姓名与账号标识 | 上游为空时回退为标准字段 |
| `agent.diy_name` / `source_template_*` | 可选显示名与来源模板 | 上游为空时回退；不关联模板表 |
| `agent_runtime.custom_diy_name` | 可选运行时自定义名 | 上游为空时回退 |
| `label` / `issue_to_project` / `agent_task_message` | 历史查询可能引用 | 不阻塞核心查询 |
| `task_usage_daily` / `task_usage_dashboard_daily` | 上游已移除 | 不读取 |

## 升级流程

1. 拉取目标上游提交。
2. 在 `127.0.0.1:5435` 纯净库执行上游迁移。
3. 运行 `make compat` 与相关单元测试。
4. 使用真实上游实例完成只读联调后，更新本文件的已验证基线。

## 限制

- 控制面只读访问 Multica，不调用写接口，不保存上游管理员令牌。
- 兼容探针默认在空库上校验 schema 与 SQL；数据语义相关的验证需在真实库完成。
- 上游 schema 发生变更时，只读查询可能失效，升级前必须重新运行兼容探针。
- v0.18.0 基线在纯净空库上通过只读兼容探针（`TestUpstreamCompat` 15 项、`TestUpstreamCompatDetails` 5 项）。
- 已在本地官方 v0.18.0 backend + PostgreSQL 实例完成真实数据联调：账号、工作区、项目、任务与智能体经官方 API 创建（智能体绑定测试运行时），并补充任务运行、用量与客户端测试记录；控制面以只读账号读取并正确归因成本。

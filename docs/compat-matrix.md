# 兼容矩阵（M0 + 最新上游联调）

- 纯净上游：multica-ai/multica main @ e9faee601dfcf0cb8acfa8a8ce7d02ec1ed17217（2026-12-24；官方 codeload 快照，独立目录不入库；验收基于 c917fbce，期间 main 前进 3 个 desktop / daemon / 文档提交且无新增迁移，已再次同步）
- 测试库：127.0.0.1:5435（compose 服务 upstream-db），从空 schema 重新迁移：schema_migrations 1047 条，最大迁移 1045_wakeup_change_actor，public 表 200 张
- 核对日期：2026-12-24
- 旧基线：c35fd3a59（迁移 988、191 张表）已于 2026-12-23 验证；本次升级未修改只读 SQL 即通过兼容探针

## 只读查询（internal/store）
在 5435 最新上游库上运行 `make compat`（TestUpstreamCompat / TestUpstreamCompatDetails）：
- 通过：Ping、Overview、Workspaces、Projects、Agents、Members、Usage、Errors、Runtimes、FilterOptions、Ops、Monitor、ClientUsage、Search、Runs
- 详情方法（MemberBoard / ProjectProgress / RuntimeDetail / RunDetail）返回 ErrNotFound 属正常（空库时 SQL 已通过 schema 校验）
- 修复：Members() 原先硬依赖 service_account 表，已移除该依赖

## 已确认的上游 schema
- 核心表：workspace, member, user, agent, issue, project, squad, agent_task_queue, task_usage, task_usage_hourly, agent_runtime, runtime_rate_limit, client_usage_daily, feedback, issue_status, squad_member, issue_label, agent_skill, skill, autopilot, autopilot_run, chat_session, activity_log
- 关键列：agent.model；agent_runtime.shared_with / max_concurrent_tasks / custom_name / visibility / profile_id / daemon_id；agent_task_queue.accountable_user_id / squad_id / usage_squad_id / completed_at；task_usage_hourly.squad_id / uncosted_input_tokens；client_usage_daily.activity_date
- agent_runtime.metadata 语义：`cli_version` = Multica 守护进程版本（同机所有运行时相同），`version` = agent CLI 工具版本（按 provider 不同）；界面据此分开展示守护进程版本与工具版本
- agent_runtime.runtime_mode 约束为 local / cloud（历史部署类型 cloud_service 仅做兼容展示，云端合计 = cloud + cloud_service）

## 非上游核心 schema 的可选扩展（通用版已移除或安全降级）
| 对象 | 用途 | 处理 |
| --- | --- | --- |
| service_account 表 | 成员排除服务账号 | 已移除该过滤 |
| user.chinese_name / user.oa_account | 可选姓名 / 账号展示列 | 通过 to_jsonb() 读取，上游为空 |
| agent.diy_name / source_template_* | 可选显示名与来源模板列 | 通过 to_jsonb() 读取，上游为空；不 JOIN agent_template* |
| agent_runtime.custom_diy_name | 可选运行时自定义名 | 上游无此列，走 fallback |
| label / issue_to_project / agent_task_message | 旧查询可能引用 | 目前未阻塞核心查询，后续按页核对 |
| task_usage_daily / task_usage_dashboard_daily | 上游已移除 | 看板未读，无影响 |

## 最新上游变化记录（c35fd3a59 → e9faee60）
- 迁移 989–1045 包括查询索引优化、chat_session 滚动摘要、两步验证 / Passkey、用户时区相关字段、移除多项遗留外键等；未破坏控制面只读查询
- c917fbce → e9faee60 仅涉及 apps/desktop、server/internal/daemon、apps/web 文案与多语言资源，无迁移与 handler schema 变化
- 运行时列表查询继续用 to_jsonb() 兼容旧 schema，保留 profile_id；新增 TestPostgresRuntimeOldSchema（模拟旧库缺可选列）通过

## 真实库联调验收（2026-12-24）
- 上游服务：最新 main 二进制运行在 127.0.0.1:18080，/health、/readyz 返回 200
- 只读账号：5435 新建 multica_ro，仅授权 CONNECT / USAGE / SELECT；INSERT / UPDATE / DELETE 均返回 permission denied；控制面以该 DSN + DB_READONLY_SESSION=true 启动
- 联调数据：通过官方 API 开发登录创建 2 个用户、2 个工作区、labels / skills / agents 及绑定；SQL 测试数据包含 3 个 runtime、3 个 project、2 个 squad、15 个 issue、14 个任务及 task_usage / task_usage_hourly、7 天 client_usage_daily
- 控制面真实模式（127.0.0.1:8091 → 5435 / 5434）：登录 303、未登录 401、注销后 401、CSRF 跨站写 403 / 同源写 200 均通过；/api/legacy 返回 404
- 写接口：access add / list / delete / re-add、exports、prices upsert / import / delete（被别名引用时 409 保护）、别名 upsert + delete、不计价 upsert + delete 均通过并写审计
- 接口：overview、workspaces、projects、projects/{id}/progress、agents、members、members/{id}、filter-options、usage、errors、runtimes、daemon-versions、clients、runs、runs/{id}、runtimes/{id}、search、access、prices、prices/aliases、prices/ignored、audit、audit/export、ops、monitor 全部 200
- 数值核对：task_usage 与 task_usage_hourly Token 合计均 413,050；/api/usage total_tokens=413,050、cost_usd_ticks=65,800,000,000；overview progress scope=14（全部事项 15 条，含 1 条已取消）、completed=4；errors 失败 5（timeout 2 / rate_limit 1 / runtime 1 / agent 1）；ops 实例、队列、一致性与跨维度核对在验收时点均为 ok
- 故障探测：停止上游服务后 /api/ops 在 0.02s 返回 200，Multica 主服务为 bad；重启后恢复 ok
- 浏览器逐页验收：总览、统计、错误、运行记录、成员、智能体、工作区、模块、运行时、客户端、模型价目、操作日志、运行监控共 13 页全部通过，无 console error / 失败请求，无配置蓝图入口（通过临时本地代理注入会话 Cookie，不改产品代码；真实登录、注销与会话校验通过 HTTP 验证）
- 联调期间修正：总览 / 运行时摘要“云端”口径改为 cloud + cloud_service（上游仅产出 local / cloud）
- 边界：控制面只读，不调用 Multica 写接口，不保存上游管理员令牌
- 验收限制：联调数据通过官方 API + SQL 构造，未运行真实 Multica daemon；runtime 心跳 / 在线状态与队列等待时间会随时间衰减（超时后上游自动标 offline、队列转 warn），在线与 ops 绿色为验收时点结果；真实 OIDC 登录 / 非管理员 403、TLS 反向代理、Docker 镜像重建未在本轮实测

## 上游巡检记录（2026-12-25）
- 官方活跃度：官方 README 说明多数工作日发版；巡检时最新 release 为 v0.17.3（2026-12-24），12 月已发布 12 个版本，main 每日有大量提交。
- 巡检时上游 main 最新为 `c2fc4c924fe6eee4bfb72565cdf9fc8a810dc1f0`（2026-12-25T08:08:36Z），出现新的迁移（如 `1053_inbox_item_settlement_times`，新增 nullable 列）。
- 当前控制面已验证基线仍固定为 `e9faee60`（迁移 1045、200 表）；下一次升级上游前需重新生成纯净上游快照并执行 `make compat` 与真实库联调后再更新基线。

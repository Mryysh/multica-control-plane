# 兼容矩阵（M0）

- 纯净上游：multica-ai/multica main @ c35fd3a59（2026-12-23；官方源码快照）
- 测试库：127.0.0.1:5435（compose 服务 upstream-db），迁移至 988_comment_reply_actions，public 表 191 张
- 核对日期：2026-12-23

## 只读查询（internal/store）
在 5435 干净库上运行 `make compat`（TestUpstreamCompat / TestUpstreamCompatDetails）：
- 通过：Ping、Overview、Workspaces、Projects、Agents、Members、Usage、Errors、Runtimes、FilterOptions、Ops、Monitor、ClientUsage、Search、Runs
- 修复：Members() 原先硬依赖 service_account 表，已移除该依赖
- 详情方法（MemberBoard / ProjectProgress / RuntimeDetail / RunDetail）返回 ErrNotFound 属正常（无数据但 SQL 已通过 schema 校验）

## 已确认的上游 schema
- 核心表：workspace, member, user, agent, issue, project, squad, agent_task_queue, task_usage, task_usage_hourly, agent_runtime, runtime_rate_limit, client_usage_daily, feedback, issue_status, squad_member, issue_label, agent_skill, skill, autopilot, autopilot_run, chat_session, activity_log
- 关键列：agent.model；agent_runtime.shared_with / max_concurrent_tasks / custom_name / visibility / profile_id / daemon_id；agent_task_queue.accountable_user_id / squad_id / usage_squad_id / completed_at；task_usage_hourly.squad_id / uncosted_input_tokens；client_usage_daily.activity_date

## 非上游核心 schema 的可选扩展（通用版已移除或安全降级）
| 对象 | 用途 | 处理 |
| --- | --- | --- |
| service_account 表 | 成员排除服务账号 | 已移除该过滤 |
| user.chinese_name / user.oa_account | 可选姓名 / 账号展示列 | 通过 to_jsonb() 读取，上游为空 |
| agent.diy_name / source_template_* | 可选显示名与来源模板列 | 通过 to_jsonb() 读取，上游为空；不 JOIN agent_template* |
| agent_runtime.custom_diy_name | 可选运行时自定义名 | 上游无此列，走 fallback |
| label / issue_to_project / agent_task_message | 旧查询可能引用 | 目前未阻塞核心查询，后续按页核对 |
| task_usage_daily / task_usage_dashboard_daily | 上游已移除 | 看板未读，无影响 |

## 边界
- 控制面只执行只读查询，不调用 Multica 写接口，也不保存上游管理员令牌。

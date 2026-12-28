# ADR 0002：只读控制面边界

- 状态：Accepted
- 日期：2026-12-24

## 决策
1. 控制面只通过只读账号 / 只读副本读取 Multica Postgres（`MULTICA_READ_DATABASE_URL`），启动时设置只读事务。
2. 控制面只写自己的 `CONTROL_DATABASE_URL`（会话、访问名单、价目、审计）。
3. 不提供向 Multica 写入的功能或接口；不保存 Multica 管理员令牌。
4. 缺表 / 缺列 / 缺 API 时通过能力探测降级，并在兼容矩阵中记录。

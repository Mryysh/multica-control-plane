-- 控制面：服务端会话与统一审计。
-- 会话只存控制面库，cookie 里只有随机会话号与签名；不保存上游令牌。
CREATE TABLE IF NOT EXISTS dashboard_session (
    id           TEXT PRIMARY KEY,
    user_email   TEXT NOT NULL,
    role         TEXT NOT NULL,
    entry        TEXT NOT NULL,
    access_token TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at   TIMESTAMPTZ,
    revoked_by   TEXT NOT NULL DEFAULT '',
    remote_ip    TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_dashboard_session_user ON dashboard_session(user_email);
CREATE INDEX IF NOT EXISTS idx_dashboard_session_expires ON dashboard_session(expires_at);

-- 审计只追加：真实操作人、入口、动作、对象、原因、前后状态、结果与 request_id。
-- 登录、导出和全部管理写操作（含失败与越权拒绝）都写这里。
CREATE TABLE IF NOT EXISTS audit_log (
    id           BIGSERIAL PRIMARY KEY,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    actor        TEXT NOT NULL,
    actor_role   TEXT NOT NULL DEFAULT '',
    entry        TEXT NOT NULL DEFAULT '',
    action       TEXT NOT NULL,
    object       TEXT NOT NULL DEFAULT '',
    reason       TEXT NOT NULL DEFAULT '',
    before_state JSONB,
    after_state  JSONB,
    result       TEXT NOT NULL,
    detail       TEXT NOT NULL DEFAULT '',
    request_id   TEXT NOT NULL DEFAULT '',
    remote_ip    TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_audit_log_created ON audit_log(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_log_actor ON audit_log(actor);
CREATE INDEX IF NOT EXISTS idx_audit_log_action ON audit_log(action, created_at DESC);

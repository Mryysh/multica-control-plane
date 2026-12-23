-- 控制台访问名单：哪些 OIDC 邮箱能进控制台。
-- 环境变量 OIDC_ALLOWED_EMAILS 只作启动兜底；日常加人在这里增删，登录时读库，改完即时生效。
-- 两个名单都为空时拒绝所有 OIDC 登录（默认不对外开放，必须显式加人）。
CREATE TABLE IF NOT EXISTS access_user (
    email      TEXT PRIMARY KEY,
    note       TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by TEXT NOT NULL DEFAULT ''
);

-- 看板独立库：反馈工单状态。不存放 Multica 业务表。
CREATE TABLE IF NOT EXISTS schema_migrations (
    version     INT PRIMARY KEY,
    applied_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS feedback_status (
    code        TEXT PRIMARY KEY,
    label       TEXT NOT NULL,
    sort_order  INT NOT NULL,
    is_terminal BOOLEAN NOT NULL DEFAULT false
);

CREATE TABLE IF NOT EXISTS feedback_case (
    feedback_id TEXT PRIMARY KEY,
    status_code TEXT NOT NULL REFERENCES feedback_status(code),
    handler     TEXT NOT NULL DEFAULT '',
    note        TEXT NOT NULL DEFAULT '',
    accepted_at TIMESTAMPTZ,
    accepted_by TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS feedback_case_event (
    id          BIGSERIAL PRIMARY KEY,
    feedback_id TEXT NOT NULL,
    from_status TEXT NOT NULL DEFAULT '',
    to_status   TEXT NOT NULL,
    actor       TEXT NOT NULL,
    note        TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_feedback_case_status ON feedback_case(status_code);
CREATE INDEX IF NOT EXISTS idx_feedback_case_event_fid ON feedback_case_event(feedback_id, created_at);

INSERT INTO feedback_status (code, label, sort_order, is_terminal) VALUES
    ('pending',     '待处理',   10, false),
    ('accepted',    '已受理',   20, false),
    ('in_progress', '处理中',   30, false),
    ('resolved',    '已解决',   40, true),
    ('unresolved',  '未解决',   50, true),
    ('duplicate',   '重复',     60, true),
    ('wontfix',     '不予处理', 70, true)
ON CONFLICT (code) DO NOTHING;

-- 守护进程版本按天快照。
--
-- 为什么需要这张表：Multica 主服务的 agent_runtime.metadata 每次注册被整体覆盖
-- （metadata = EXCLUDED.metadata），旧版本号直接丢失，库里没有版本变更历史。
-- 「版本分布随时间变化」因此必须由看板自己按天采样，无法从主服务回溯。
--
-- 口径对齐 Cursor Analytics 的 Client Versions：一人一天只记一个版本，
-- 取当天最后一次上报的版本。所以同一天各版本台数之和 = 当天上报过的运行时数。
--
-- 一天一行一个运行时：重复采集同一天只刷新 cli_version 与 seen_at（UPSERT），
-- 这样一天内多次采集不会把同一台机器算成多台。

CREATE TABLE IF NOT EXISTS daemon_version_snapshot (
    snapshot_date DATE        NOT NULL,
    runtime_id    TEXT        NOT NULL,
    cli_version   TEXT        NOT NULL DEFAULT '',
    seen_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (snapshot_date, runtime_id)
);

-- 按天取分布是这张表唯一的读法，索引与主键前缀一致即可覆盖；
-- 再加一个按版本的索引，供「某版本从哪天开始出现 / 最后哪天出现」排查用。
CREATE INDEX IF NOT EXISTS idx_daemon_version_snapshot_version
    ON daemon_version_snapshot(cli_version, snapshot_date);

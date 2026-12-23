-- 看板独立库：价目「不计价」清单。
--
-- 未映射用量里有些名字确认无需计价（网关路由分组、模型名未上报等）。
-- 记在这里后，界面把它们归入「已忽略（不计价）」，不再计入缺价目提醒；
-- 估算费用仍按 0 记，统计口径不变。与价目行、别名互斥：
-- 同名用量补价、绑定别名或导入价目时自动清除这里的标记。

CREATE TABLE IF NOT EXISTS model_price_ignore (
    usage_key  TEXT PRIMARY KEY,
    note       TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by TEXT NOT NULL DEFAULT ''
);

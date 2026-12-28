-- 看板独立库：显式别名映射 + 「已确认免费」标记。
--
-- 别名把「用量侧上报的用量标识」人工绑到一条已经存在的价目行，估算时按那一行计价。
-- 不做模糊推断，也不改写任何一行的 key；目标行被引用时不允许删除（RESTRICT），
-- 免得删一行价目就静默让一批型号失去价目、费用掉回 0。

-- is_free 只表示「已确认免费」：0 价既可能是免费，也可能是还没填价，
-- 两者在费用上都显示 0，必须靠这个标记分开。标了免费的行四段单价必须都是 0。
ALTER TABLE model_price
    ADD COLUMN IF NOT EXISTS is_free BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE model_price
    ADD CONSTRAINT model_price_free_zero_chk
    CHECK (is_free = FALSE OR (input_usd = 0 AND output_usd = 0 AND cache_read_usd = 0 AND cache_write_usd = 0));

CREATE TABLE IF NOT EXISTS model_price_alias (
    usage_key  TEXT PRIMARY KEY,
    price_key  TEXT NOT NULL REFERENCES model_price (key) ON DELETE RESTRICT,
    note       TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by TEXT NOT NULL DEFAULT ''
);

-- 删除价目行前要按 price_key 数引用，索引让这一步不必全表扫。
CREATE INDEX IF NOT EXISTS model_price_alias_price_key_idx ON model_price_alias (price_key);

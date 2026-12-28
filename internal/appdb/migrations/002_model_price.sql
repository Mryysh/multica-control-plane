-- 看板独立库：模型价目覆盖（运行时人工维护）。
-- key 是用量侧上报的模型名：裸模型名（gpt-5.4）、vendor/model（cursor/auto），
-- 或运行时原样上报的展示名（如 antigravity/Gemini 4 Neon (High)、demo/group/glm53-failover）；不做字符集限制。
-- 查找时优先级：本表 > modelPricing > OpenRouter 镜像。
CREATE TABLE IF NOT EXISTS model_price (
    key         TEXT PRIMARY KEY,
    input_usd   NUMERIC NOT NULL DEFAULT 0,
    output_usd  NUMERIC NOT NULL DEFAULT 0,
    cache_read_usd  NUMERIC NOT NULL DEFAULT 0,
    cache_write_usd NUMERIC NOT NULL DEFAULT 0,
    source      TEXT NOT NULL DEFAULT 'manual',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  TEXT NOT NULL DEFAULT ''
);

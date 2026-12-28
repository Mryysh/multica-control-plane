package store

import "time"

// RuntimeRateLimits 是主服务 runtime_rate_limit.snapshot 的结构（对齐上游 MUL-9427）。
// 每个运行时只保留最新一份快照；Claude Code / Codex 的订阅账号在执行任务时上报。
type RuntimeRateLimits struct {
	PlanType   string                   `json:"plan_type,omitempty"`
	Status     string                   `json:"status,omitempty"`
	Windows    []RuntimeRateLimitWindow `json:"windows"`
	Credits    *RuntimeRateLimitCredits `json:"credits,omitempty"`
	ObservedAt time.Time                `json:"observed_at"`
}

type RuntimeRateLimitWindow struct {
	Kind          string     `json:"kind"`
	UsedPercent   *float64   `json:"used_percent,omitempty"`
	WindowMinutes int64      `json:"window_minutes,omitempty"`
	ResetsAt      *time.Time `json:"resets_at,omitempty"`
	Status        string     `json:"status,omitempty"`
}

type RuntimeRateLimitCredits struct {
	HasCredits bool   `json:"has_credits"`
	Unlimited  bool   `json:"unlimited"`
	Balance    string `json:"balance,omitempty"`
}

// HourUsage 是某个小时内（Asia/Shanghai）的用量与费用拆分，字段与 DailyUsage 同名，
// 前端复用同一套堆叠柱与图例。
type HourUsage struct {
	Hour              int     `json:"hour"`
	InputTokens       int64   `json:"input_tokens"`
	OutputTokens      int64   `json:"output_tokens"`
	CacheReadTokens   int64   `json:"cache_read_tokens"`
	CacheWriteTokens  int64   `json:"cache_write_tokens"`
	TotalTokens       int64   `json:"total_tokens"`
	CostUSD           float64 `json:"cost_usd"`
	CostInputUSD      float64 `json:"cost_input_usd"`
	CostOutputUSD     float64 `json:"cost_output_usd"`
	CostCacheReadUSD  float64 `json:"cost_cache_read_usd"`
	CostCacheWriteUSD float64 `json:"cost_cache_write_usd"`
}

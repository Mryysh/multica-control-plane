package store

import "time"

// demoRateLimits 给演示数据一份 Claude Code 订阅额度快照：会话接近一半、本周偏高（warning）。
func demoRateLimits(now time.Time) *RuntimeRateLimits {
	session := 46.0
	weekly := 72.0
	opus := 18.0
	sessionReset := now.Add(2*time.Hour + 20*time.Minute)
	weeklyReset := now.Add(3*24*time.Hour + 4*time.Hour)
	return &RuntimeRateLimits{
		PlanType: "max",
		Status:   "allowed",
		Windows: []RuntimeRateLimitWindow{
			{Kind: "session", UsedPercent: &session, WindowMinutes: 300, ResetsAt: &sessionReset, Status: "allowed"},
			{Kind: "weekly", UsedPercent: &weekly, WindowMinutes: 10080, ResetsAt: &weeklyReset, Status: "warning"},
			{Kind: "weekly_opus", UsedPercent: &opus, WindowMinutes: 10080, ResetsAt: &weeklyReset, Status: "allowed"},
		},
		ObservedAt: now.Add(-8 * time.Minute),
	}
}

// demoHourUsage 把总用量按典型工作时段权重摊到 24 个小时，让「按小时」演示图有形状。
func demoHourUsage(totalTokens int64, totalCost float64) []HourUsage {
	weights := make([]float64, 24)
	var sum float64
	for h := range weights {
		w := 0.15
		if h >= 9 && h <= 19 {
			w = 1 + float64((h+3)%4)*0.35
		}
		weights[h] = w
		sum += w
	}
	out := make([]HourUsage, 24)
	for h := range out {
		share := weights[h] / sum
		in := int64(float64(totalTokens) * 0.62 * share)
		output := int64(float64(totalTokens) * 0.12 * share)
		cacheRead := int64(float64(totalTokens) * 0.24 * share)
		cacheWrite := int64(float64(totalTokens) * 0.02 * share)
		cost := totalCost * share
		out[h] = HourUsage{
			Hour: h, InputTokens: in, OutputTokens: output,
			CacheReadTokens: cacheRead, CacheWriteTokens: cacheWrite,
			TotalTokens: in + output + cacheRead + cacheWrite,
			CostUSD:     cost, CostInputUSD: cost * 0.62, CostOutputUSD: cost * 0.24,
			CostCacheReadUSD: cost * 0.12, CostCacheWriteUSD: cost * 0.02,
		}
	}
	return out
}

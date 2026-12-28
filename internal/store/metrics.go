package store

import (
	"sort"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

// mergeDailyMetrics 把用量与任务运行数据按日期合并，保留任一侧独有的日期。
func mergeDailyMetrics(usageRows, runtimeRows []DailyUsage) []DailyUsage {
	byDate := make(map[string]DailyUsage, len(usageRows)+len(runtimeRows))
	for _, row := range usageRows {
		byDate[row.Date] = row
	}
	for _, row := range runtimeRows {
		merged := byDate[row.Date]
		merged.Date = row.Date
		merged.RunSeconds = row.RunSeconds
		merged.Tasks = row.Tasks
		merged.CancelledTasks = row.CancelledTasks
		merged.FailedTasks = row.FailedTasks
		byDate[row.Date] = merged
	}

	out := make([]DailyUsage, 0, len(byDate))
	for _, row := range byDate {
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

// mergeRankMetrics 把 Token/成本与任务指标按实体 ID 合并。
func mergeRankMetrics(usageRows, runtimeRows []NamedUsage) []NamedUsage {
	byID := make(map[string]NamedUsage, len(usageRows)+len(runtimeRows))
	order := make([]string, 0, len(usageRows)+len(runtimeRows))
	for _, row := range usageRows {
		if _, exists := byID[row.ID]; !exists {
			order = append(order, row.ID)
		}
		byID[row.ID] = row
	}
	for _, row := range runtimeRows {
		merged, exists := byID[row.ID]
		if !exists {
			order = append(order, row.ID)
			merged.ID = row.ID
		}
		if merged.Name == "" {
			merged.Name = row.Name
		}
		if merged.Workspace == "" {
			merged.Workspace = row.Workspace
		}
		merged.RunSeconds = row.RunSeconds
		merged.Tasks = row.Tasks
		merged.CancelledTasks = row.CancelledTasks
		merged.FailedTasks = row.FailedTasks
		merged.TasksWithoutUsage = row.TasksWithoutUsage
		byID[row.ID] = merged
	}

	out := make([]NamedUsage, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	return out
}

// reconcileTotals 让 KPI 等于趋势图里可见自然日之和。
// 窗口外的日期会被 fillDailyWindow 丢掉；若合计仍用 SQL 原值，卡片会大于图。
func reconcileTotals(totals UsageTotals, daily []DailyUsage) UsageTotals {
	var in, out, cacheRead, cacheWrite, uncosted, tasks, cancelled, failed, run int64
	var cost, savings float64
	for _, d := range daily {
		in += d.InputTokens
		out += d.OutputTokens
		cacheRead += d.CacheReadTokens
		cacheWrite += d.CacheWriteTokens
		uncosted += d.UncostedTokens
		cost += d.CostUSD
		savings += d.CacheSavingsUSD
		tasks += d.Tasks
		cancelled += d.CancelledTasks
		failed += d.FailedTasks
		run += d.RunSeconds
	}
	totals.InputTokens = in
	totals.OutputTokens = out
	totals.CacheReadTokens = cacheRead
	totals.CacheWriteTokens = cacheWrite
	totals.TotalTokens = usage.TotalTokens(in, out, cacheRead, cacheWrite)
	totals.UncostedTokens = uncosted
	totals.CostUSD = cost
	totals.CacheSavingsUSD = savings
	totals.Tasks = tasks
	totals.CancelledTasks = cancelled
	totals.FailedTasks = failed
	totals.RunSeconds = run
	return totals
}

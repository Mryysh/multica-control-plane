package store

import "context"

// 演示数据店的筛选：只做交互演示；生产口径由 Postgres 明细查询保证。
// 模块与小队在演示数据中通过固定的工作区 / 成员映射关联。

const (
	demoFilterProject1 = "10000000-0000-0000-0000-000000000001"
	demoFilterProject2 = "10000000-0000-0000-0000-000000000002"
	demoFilterProject3 = "10000000-0000-0000-0000-000000000003"
	demoFilterSquad1   = "20000000-0000-0000-0000-000000000001"
	demoFilterSquad2   = "20000000-0000-0000-0000-000000000002"
	demoFilterSquad3   = "20000000-0000-0000-0000-000000000003"
)

func demoInternalProjectID(id string) string {
	switch id {
	case demoFilterProject1:
		return "p-1"
	case demoFilterProject2:
		return "p-2"
	case demoFilterProject3:
		return "p-3"
	default:
		return id
	}
}

func demoInternalSquadID(id string) string {
	switch id {
	case demoFilterSquad1:
		return "sq-1"
	case demoFilterSquad2:
		return "sq-2"
	case demoFilterSquad3:
		return "sq-3"
	default:
		return id
	}
}

var demoProjectWorkspace = map[string]string{
	"p-1": "示例工作区 A",
	"p-2": "示例工作区 A",
	"p-3": "示例工作区 B",
}

var demoSquadMembers = map[string][]string{
	"sq-1": {"a-1", "a-2"},
	"sq-2": {"a-3"},
	"sq-3": {"a-4"},
}

func (DemoStore) FilterOptions(context.Context) (FilterOptions, error) {
	return FilterOptions{
		Projects: []FilterProject{
			{ID: demoFilterProject1, Name: "企业管理看板", WorkspaceID: "ws-1", Workspace: "示例工作区 A"},
			{ID: demoFilterProject2, Name: "智能体编排", WorkspaceID: "ws-1", Workspace: "示例工作区 A"},
			{ID: demoFilterProject3, Name: "研报摘要", WorkspaceID: "ws-2", Workspace: "示例工作区 B"},
		},
		Squads: []FilterSquad{
			{ID: demoFilterSquad1, Name: "平台研发小队", WorkspaceID: "ws-1", Workspace: "示例工作区 A"},
			{ID: demoFilterSquad2, Name: "研报流水线小队", WorkspaceID: "ws-2", Workspace: "示例工作区 B"},
			{ID: demoFilterSquad3, Name: "示例工作区 C小队", WorkspaceID: "ws-3", Workspace: "示例工作区 C"},
		},
	}, nil
}

func filterDemoUsage(r UsageReport, f ReportFilter) UsageReport {
	if !f.Active() {
		return r
	}
	if f.ProjectID != "" {
		f.ProjectID = demoInternalProjectID(f.ProjectID)
	}
	if f.SquadID != "" && f.SquadID != StandaloneSquad {
		f.SquadID = demoInternalSquadID(f.SquadID)
	}
	origProject := r.ByProject
	origSquad := r.BySquad
	allowedAgent := map[string]bool{}
	hasAgentFilter := false
	workspace := ""
	if f.ProjectID != "" {
		matched := false
		out := make([]NamedUsage, 0, 1)
		for _, row := range origProject {
			if row.ID == f.ProjectID {
				out = append(out, row)
				matched = true
				workspace = demoProjectWorkspace[row.ID]
			}
		}
		r.ByProject = out
		if !matched {
			return emptyDemoUsage(r)
		}
	}
	if f.SquadID != "" {
		target := f.SquadID
		if target == StandaloneSquad {
			target = "(none)"
		}
		matched := false
		out := make([]NamedUsage, 0, 1)
		for _, row := range origSquad {
			if row.ID == target {
				out = append(out, row)
				matched = true
			}
		}
		r.BySquad = out
		if !matched {
			return emptyDemoUsage(r)
		}
		if target == "(none)" {
			hasAgentFilter = true
		} else {
			hasAgentFilter = true
			for _, id := range demoSquadMembers[target] {
				allowedAgent[id] = true
			}
		}
		outMembers := make([]SquadMemberUsage, 0)
		for _, m := range r.SquadMembers {
			if m.SquadID == target {
				outMembers = append(outMembers, m)
			}
		}
		r.SquadMembers = outMembers
	}
	// 工作区 / 智能体按映射裁剪；模块或小队筛选都会收敛到对应工作区。
	if workspace != "" {
		out := make([]NamedUsage, 0)
		for _, row := range r.ByWorkspace {
			if row.Name == workspace {
				out = append(out, row)
			}
		}
		if len(out) > 0 {
			r.ByWorkspace = out
		}
	}
	if hasAgentFilter {
		out := make([]NamedUsage, 0)
		for _, row := range r.ByAgent {
			if allowedAgent[row.ID] {
				out = append(out, row)
			}
		}
		r.ByAgent = out
	}
	if f.SquadID == StandaloneSquad {
		r.ByTask = []TaskUsageRow{}
	} else if hasAgentFilter {
		out := r.ByTask[:0]
		for _, row := range r.ByTask {
			if allowedAgent[row.AgentID] {
				out = append(out, row)
			}
		}
		r.ByTask = out
	} else if f.ProjectID != "" {
		out := r.ByTask[:0]
		for _, row := range r.ByTask {
			if row.ProjectID == f.ProjectID {
				out = append(out, row)
			}
		}
		r.ByTask = out
	}
	// 演示 KPI：按所选项目 / 小队行占总量的比例缩放，避免界面仍显示全局数。
	scopeTokens := int64(0)
	scopeCost := 0.0
	scopeFound := false
	if f.ProjectID != "" {
		for _, row := range origProject {
			if row.ID == f.ProjectID {
				scopeTokens, scopeCost, scopeFound = row.TotalTokens, row.CostUSD, true
			}
		}
	} else {
		target := f.SquadID
		if target == StandaloneSquad {
			target = "(none)"
		}
		for _, row := range origSquad {
			if row.ID == target {
				scopeTokens, scopeCost, scopeFound = row.TotalTokens, row.CostUSD, true
			}
		}
	}
	if scopeFound && r.Totals.TotalTokens > 0 {
		ratio := float64(scopeTokens) / float64(r.Totals.TotalTokens)
		r.Totals = scaleUsageTotals(r.Totals, ratio)
		r.Totals.TotalTokens = scopeTokens
		r.Totals.CostUSD = scopeCost
		if r.Previous != nil {
			prev := scaleUsageTotals(*r.Previous, ratio)
			r.Previous = &prev
		}
		daily := make([]DailyUsage, 0, len(r.Daily))
		for _, d := range r.Daily {
			d = scaleDailyUsage(d, ratio)
			daily = append(daily, d)
		}
		r.Daily = daily
	}
	if hasAgentFilter && f.SquadID != StandaloneSquad {
		if row, ok := demoScopeAgentRow(origSquad, f.SquadID); ok {
			r.Totals.RunSeconds = row.RunSeconds
			r.Totals.Tasks = row.Tasks
			r.Totals.FailedTasks = row.FailedTasks
			r.Totals.CancelledTasks = row.CancelledTasks
			r.Totals.TasksWithoutUsage = row.TasksWithoutUsage
		}
	}
	return r
}

func demoScopeAgentRow(rows []NamedUsage, id string) (NamedUsage, bool) {
	for _, row := range rows {
		if row.ID == id {
			return row, true
		}
	}
	return NamedUsage{}, false
}

func emptyDemoUsage(r UsageReport) UsageReport {
	r.Totals = UsageTotals{}
	r.Daily = []DailyUsage{}
	r.DailyModels = []DailyModelUsage{}
	r.ByWorkspace = []NamedUsage{}
	r.ByAgent = []NamedUsage{}
	r.ByUser = []NamedUsage{}
	r.ByModel = []NamedUsage{}
	r.ByProvider = []NamedUsage{}
	r.ByProject = []NamedUsage{}
	r.BySquad = []NamedUsage{}
	r.SquadMembers = []SquadMemberUsage{}
	r.ByRuntime = []NamedUsage{}
	r.ByTask = []TaskUsageRow{}
	r.Previous = &UsageTotals{}
	return r
}

func scaleUsageTotals(t UsageTotals, ratio float64) UsageTotals {
	if ratio < 0 {
		ratio = 0
	}
	t.InputTokens = int64(float64(t.InputTokens) * ratio)
	t.OutputTokens = int64(float64(t.OutputTokens) * ratio)
	t.CacheReadTokens = int64(float64(t.CacheReadTokens) * ratio)
	t.CacheWriteTokens = int64(float64(t.CacheWriteTokens) * ratio)
	t.TotalTokens = int64(float64(t.TotalTokens) * ratio)
	t.CostUSD *= ratio
	t.CostTicks = int64(float64(t.CostTicks) * ratio)
	t.CacheSavingsUSD *= ratio
	t.RunSeconds = int64(float64(t.RunSeconds) * ratio)
	t.Tasks = int64(float64(t.Tasks) * ratio)
	t.CancelledTasks = int64(float64(t.CancelledTasks) * ratio)
	t.FailedTasks = int64(float64(t.FailedTasks) * ratio)
	t.TasksWithoutUsage = int64(float64(t.TasksWithoutUsage) * ratio)
	return t
}

func scaleDailyUsage(d DailyUsage, ratio float64) DailyUsage {
	if ratio < 0 {
		ratio = 0
	}
	d.InputTokens = int64(float64(d.InputTokens) * ratio)
	d.OutputTokens = int64(float64(d.OutputTokens) * ratio)
	d.CacheReadTokens = int64(float64(d.CacheReadTokens) * ratio)
	d.CacheWriteTokens = int64(float64(d.CacheWriteTokens) * ratio)
	d.TotalTokens = int64(float64(d.TotalTokens) * ratio)
	d.CostUSD *= ratio
	d.CostInputUSD *= ratio
	d.CostOutputUSD *= ratio
	d.CostCacheReadUSD *= ratio
	d.CostCacheWriteUSD *= ratio
	d.CacheSavingsUSD *= ratio
	d.RunSeconds = int64(float64(d.RunSeconds) * ratio)
	d.Tasks = int64(float64(d.Tasks) * ratio)
	d.CancelledTasks = int64(float64(d.CancelledTasks) * ratio)
	d.FailedTasks = int64(float64(d.FailedTasks) * ratio)
	return d
}

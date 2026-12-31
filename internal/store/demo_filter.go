package store

import "context"

// 演示数据店的筛选：只做交互演示；生产口径由 Postgres 明细查询保证。
// 项目与小队在演示数据中通过固定的工作区 / 成员映射关联。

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

var demoWorkspaceNames = map[string]string{
	"ws-1": "示例工作区 A",
	"ws-2": "示例工作区 B",
	"ws-3": "示例工作区 C",
}

var demoSquadWorkspace = map[string]string{
	"sq-1": "示例工作区 A",
	"sq-2": "示例工作区 B",
	"sq-3": "示例工作区 C",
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
			{ID: demoFilterSquad3, Name: "运维值班小队", WorkspaceID: "ws-3", Workspace: "示例工作区 C"},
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
	if f.WorkspaceID != "" && f.ProjectID == "" && f.SquadID == "" {
		return filterDemoUsageByWorkspace(r, f.WorkspaceID)
	}
	if f.WorkspaceID != "" {
		wsName := demoWorkspaceNames[f.WorkspaceID]
		if wsName == "" || (f.ProjectID != "" && demoProjectWorkspace[f.ProjectID] != wsName) ||
			(f.SquadID != "" && f.SquadID != StandaloneSquad && demoSquadWorkspace[f.SquadID] != wsName) {
			return emptyDemoUsage(r)
		}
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
	// 工作区 / 智能体按映射裁剪；项目或小队筛选都会收敛到对应工作区。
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

// filterDemoUsageByWorkspace 让演示数据的工作区作用域可验收：KPI、趋势与维度表都收敛到所选工作区。
func filterDemoUsageByWorkspace(r UsageReport, workspaceID string) UsageReport {
	var scope NamedUsage
	found := false
	for _, row := range r.ByWorkspace {
		if row.ID == workspaceID {
			scope = row
			found = true
			break
		}
	}
	if !found {
		return emptyDemoUsage(r)
	}
	wsName := scope.Name
	r.ByWorkspace = []NamedUsage{scope}
	filterByWorkspace := func(rows []NamedUsage) []NamedUsage {
		out := make([]NamedUsage, 0)
		for _, row := range rows {
			if row.Workspace == wsName {
				out = append(out, row)
			}
		}
		return out
	}
	r.ByAgent = filterByWorkspace(r.ByAgent)
	r.ByRuntime = filterByWorkspace(r.ByRuntime)
	tasks := make([]TaskUsageRow, 0)
	for _, row := range r.ByTask {
		if row.Workspace == wsName {
			tasks = append(tasks, row)
		}
	}
	r.ByTask = tasks
	members := make([]SquadMemberUsage, 0)
	for _, row := range r.SquadMembers {
		if row.Workspace == wsName {
			members = append(members, row)
		}
	}
	r.SquadMembers = members
	projects := make([]NamedUsage, 0)
	for _, row := range r.ByProject {
		if demoProjectWorkspace[row.ID] == wsName {
			projects = append(projects, row)
		}
	}
	r.ByProject = projects
	squads := make([]NamedUsage, 0)
	for _, row := range r.BySquad {
		if demoSquadWorkspace[row.ID] == wsName {
			squads = append(squads, row)
		}
	}
	r.BySquad = squads
	totalBefore := r.Totals.TotalTokens
	ratio := 0.0
	if totalBefore > 0 {
		ratio = float64(scope.TotalTokens) / float64(totalBefore)
	}
	r.Totals = scaleUsageTotals(r.Totals, ratio)
	r.Totals.TotalTokens = scope.TotalTokens
	r.Totals.CostUSD = scope.CostUSD
	r.Totals.RunSeconds = scope.RunSeconds
	r.Totals.Tasks = scope.Tasks
	r.Totals.FailedTasks = scope.FailedTasks
	r.Totals.CancelledTasks = scope.CancelledTasks
	r.Totals.TasksWithoutUsage = scope.TasksWithoutUsage
	if r.Previous != nil {
		prev := scaleUsageTotals(*r.Previous, ratio)
		r.Previous = &prev
	}
	daily := make([]DailyUsage, 0, len(r.Daily))
	for _, d := range r.Daily {
		daily = append(daily, scaleDailyUsage(d, ratio))
	}
	r.Daily = daily
	r.ByUser = scaleNamedUsageRows(r.ByUser, ratio)
	r.ByModel = scaleNamedUsageRows(r.ByModel, ratio)
	r.ByProvider = scaleNamedUsageRows(r.ByProvider, ratio)
	return r
}

func scaleNamedUsageRows(rows []NamedUsage, ratio float64) []NamedUsage {
	if ratio < 0 {
		ratio = 0
	}
	out := make([]NamedUsage, 0, len(rows))
	for _, row := range rows {
		row.TotalTokens = int64(float64(row.TotalTokens) * ratio)
		row.CostUSD *= ratio
		row.RunSeconds = int64(float64(row.RunSeconds) * ratio)
		row.Tasks = int64(float64(row.Tasks) * ratio)
		row.CancelledTasks = int64(float64(row.CancelledTasks) * ratio)
		row.FailedTasks = int64(float64(row.FailedTasks) * ratio)
		row.TasksWithoutUsage = int64(float64(row.TasksWithoutUsage) * ratio)
		out = append(out, row)
	}
	return out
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

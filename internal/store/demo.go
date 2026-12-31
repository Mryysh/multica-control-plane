package store

import (
	"context"
	"strings"
	"time"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

// DemoStore 在未接库时提供可预览的样例数据，结构与真实接口一致。
type DemoStore struct{}

func (DemoStore) Ping(context.Context) error { return nil }

func (d DemoStore) Overview(_ context.Context, days int) (Overview, error) {
	days = usage.ClampDays(days)
	return Overview{
		ActiveWindowDays: days,
		Workspaces:       CountPair{Total: 6, Active: 4},
		Projects:         CountPair{Total: 18, Active: 9},
		Agents:           CountPair{Total: 11, Active: 7},
		Members:          CountPair{Total: 24, Active: 11},
		Progress: IssueProgress{
			Scope: 815, Completed: 528, Started: 96, Unstarted: 191, Cancelled: 43, Percent: 64,
		},
	}, nil
}

func (DemoStore) Workspaces(_ context.Context, days int) ([]WorkspaceRow, error) {
	_ = usage.ClampDays(days)
	now := time.Now().UTC()
	last := now.Add(-3 * time.Hour)
	older := now.Add(-20 * 24 * time.Hour)
	return []WorkspaceRow{
		{ID: "ws-1", Name: "示例工作区 A", Slug: "sample-a", CreatedAt: now.AddDate(0, -4, 0), ProjectCount: 5, AgentCount: 4, MemberCount: 8, IssueCount: 412, RecentIssues: 96, RecentRuns: 86, LastTaskAt: &last, Active: true},
		{ID: "ws-2", Name: "示例工作区 B", Slug: "research", CreatedAt: now.AddDate(0, -3, 0), ProjectCount: 4, AgentCount: 3, MemberCount: 5, IssueCount: 236, RecentIssues: 58, RecentRuns: 41, LastTaskAt: &last, Active: true},
		{ID: "ws-3", Name: "示例工作区 C", Slug: "ops", CreatedAt: now.AddDate(0, -2, 0), ProjectCount: 3, AgentCount: 2, MemberCount: 4, IssueCount: 121, RecentIssues: 24, RecentRuns: 12, LastTaskAt: &last, Active: true},
		{ID: "ws-4", Name: "示例工作区 D", Slug: "trial", CreatedAt: now.AddDate(0, -1, 0), ProjectCount: 2, AgentCount: 1, MemberCount: 3, IssueCount: 46, RecentIssues: 0, RecentRuns: 0, LastTaskAt: &older, Active: false},
	}, nil
}

func (DemoStore) Projects(_ context.Context, days int) ([]ProjectRow, error) {
	_ = usage.ClampDays(days)
	now := time.Now().UTC()
	return []ProjectRow{
		{ID: "p-1", Title: "企业管理看板", Status: "in_progress", WorkspaceID: "ws-1", Workspace: "示例工作区 A", IssueCount: 12, Scope: 11, Completed: 7, Percent: 63, StartDate: now.AddDate(0, 0, -40).Format("2006-01-02"), DueDate: now.AddDate(0, 0, 12).Format("2006-01-02"), UpdatedAt: now.Add(-2 * time.Hour), Active: true},
		{ID: "p-2", Title: "智能体编排", Status: "planned", WorkspaceID: "ws-1", Workspace: "示例工作区 A", IssueCount: 8, Scope: 8, Completed: 0, Percent: 0, StartDate: now.AddDate(0, 0, 7).Format("2006-01-02"), UpdatedAt: now.Add(-26 * time.Hour), Active: true},
		{ID: "p-3", Title: "研报摘要", Status: "in_progress", WorkspaceID: "ws-2", Workspace: "示例工作区 B", IssueCount: 21, Scope: 20, Completed: 14, Percent: 70, StartDate: now.AddDate(0, 0, -60).Format("2006-01-02"), DueDate: now.AddDate(0, 0, -3).Format("2006-01-02"), UpdatedAt: now.Add(-5 * time.Hour), Active: true},
		{ID: "p-4", Title: "旧试点", Status: "completed", WorkspaceID: "ws-4", Workspace: "示例工作区 D", IssueCount: 3, Scope: 3, Completed: 3, Percent: 100, UpdatedAt: now.AddDate(0, 0, -20), Active: false},
	}, nil
}

// demoProgressHistory 生成一段线性推进的周历史，末尾落到给定的完成数。
func demoProgressHistory(weeks int, scope, completed int64, now time.Time) []ProjectProgressPoint {
	today := utcDay(now)
	out := make([]ProjectProgressPoint, 0, weeks+1)
	for i := 0; i <= weeks; i++ {
		d := today.AddDate(0, 0, -7*(weeks-i))
		done := completed * int64(i) / int64(weeks)
		out = append(out, ProjectProgressPoint{
			Date:      d.Format("2006-01-02"),
			Scope:     scope,
			Completed: done,
			Started:   min64(2, scope-done),
		})
	}
	return out
}

// ProjectProgress 按项目给不同形态的样例：稳定推进、未开始、逾期、已完成。
// 测试环境常常没有足够数据喂出这几种形态，DEMO_MODE 至少要能把它们都画出来。
func (DemoStore) ProjectProgress(_ context.Context, id string) (ProjectProgressReport, error) {
	now := time.Now().UTC()
	switch id {
	case "p-2": // 未开始：没有完成增量，不该给预测
		return ProjectProgressReport{
			Progress:   ProjectProgress{Unit: "issues", Scope: 8, Completed: 0, Started: 0, Unstarted: 8, Cancelled: 0, Percent: 0},
			ByAssignee: []ProjectProgressAssignee{{AssigneeType: "member", AssigneeID: "u-2", Name: "李四", Scope: 8}},
			ByLabel:    []ProjectProgressLabel{{Name: "", Scope: 8}},
			History:    demoProgressHistory(8, 8, 0, now),
		}, nil
	case "p-3": // 逾期：进度在走，但预测晚于截止日
		history := demoProgressHistory(10, 20, 14, now)
		return ProjectProgressReport{
			Progress: ProjectProgress{Unit: "issues", Scope: 20, Completed: 14, Started: 3, Unstarted: 3, Cancelled: 1, Percent: 70},
			ByAssignee: []ProjectProgressAssignee{
				{AssigneeType: "member", AssigneeID: "u-1", Name: "张三", Scope: 9, Completed: 7, Started: 2},
				{AssigneeType: "agent", AssigneeID: "a-3", Name: "研报助手", Scope: 7, Completed: 5, Started: 1},
				{AssigneeType: "squad", AssigneeID: "sq-2", Name: "研报流水线小队", Scope: 4, Completed: 2},
			},
			ByLabel: []ProjectProgressLabel{
				{LabelID: "l-2", Name: "后端", Color: "#22c55e", Scope: 12, Completed: 9, Started: 2},
				{LabelID: "l-1", Name: "前端", Color: "#3b82f6", Scope: 8, Completed: 5, Started: 1},
			},
			History:  history,
			Forecast: forecastProjectCompletion(history, now),
		}, nil
	case "p-4": // 已完成：不应给预测
		history := demoProgressHistory(6, 3, 3, now)
		return ProjectProgressReport{
			Progress: ProjectProgress{Unit: "issues", Scope: 3, Completed: 3, Started: 0, Unstarted: 0, Cancelled: 0, Percent: 100},
			ByLabel:  []ProjectProgressLabel{{Name: "", Scope: 3, Completed: 3}},
			History:  history,
		}, nil
	default: // p-1 稳定推进，有预测
		history := demoProgressHistory(12, 11, 7, now)
		return ProjectProgressReport{
			Progress: ProjectProgress{Unit: "issues", Scope: 11, Completed: 7, Started: 2, Unstarted: 2, Cancelled: 1, Percent: 63},
			ByAssignee: []ProjectProgressAssignee{
				{AssigneeType: "member", AssigneeID: "u-1", Name: "张三", Scope: 4, Completed: 3, Started: 1},
				{AssigneeType: "agent", AssigneeID: "a-1", Name: "示例通用智能体", Scope: 3, Completed: 2, Started: 1},
				{AssigneeType: "squad", AssigneeID: "sq-1", Name: "平台研发小队", Scope: 2, Completed: 2},
				{Scope: 2, Completed: 0},
			},
			ByLabel: []ProjectProgressLabel{
				{LabelID: "l-1", Name: "前端", Color: "#3b82f6", Scope: 4, Completed: 3, Started: 1},
				{LabelID: "l-2", Name: "后端", Color: "#22c55e", Scope: 5, Completed: 3, Started: 1},
				{Scope: 2, Completed: 1},
			},
			History:  history,
			Forecast: forecastProjectCompletion(history, now),
		}, nil
	}
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func (DemoStore) Agents(_ context.Context, days int) ([]AgentRow, error) {
	_ = usage.ClampDays(days)
	now := time.Now().UTC()
	seen := now.Add(-4 * time.Minute)
	stale := now.Add(-3 * 24 * time.Hour)
	run1 := now.Add(-15 * time.Minute)
	run2 := now.Add(-2 * time.Hour)
	run3 := now.Add(-3 * 24 * time.Hour)
	return []AgentRow{
		{ID: "a-1", Name: "示例通用智能体", DiyName: "通用智能体", OwnerName: "张三", OwnerOAAccount: "zhangsan", WorkspaceID: "ws-1", Workspace: "示例工作区 A", Model: "claude-sonnet-4-6", TemplateName: "通用助手模板", RuntimeName: "Cursor (demo-desktop-01)", RuntimeProvider: "cursor", RuntimeMode: "local", RuntimeStatus: "online", LastSeenAt: &seen, LastRunAt: &run1, Tasks: 34, CompletedTasks: 32, FailedTasks: 1, CancelledTasks: 1, RunSeconds: 5400, TotalTokens: 12400000, CostUSD: 18.42, Active: true, Labels: []string{"通用", "生产"}, Skills: []string{"代码审查", "需求拆解"}, MCPServers: []string{"gitlab"}, Squads: []string{"平台研发小队"}},
		{ID: "a-2", Name: "代码审查员", DiyName: "代码审查员", OwnerName: "李四", OwnerOAAccount: "lisi", WorkspaceID: "ws-1", Workspace: "示例工作区 A", Model: "claude-sonnet-4-6", TemplateName: "代码审查模板", RuntimeName: "Cursor (demo-desktop-01)", RuntimeProvider: "cursor", RuntimeMode: "local", RuntimeStatus: "online", LastSeenAt: &seen, LastRunAt: &run2, Tasks: 19, CompletedTasks: 17, FailedTasks: 2, TasksWithoutUsage: 1, RunSeconds: 3100, TotalTokens: 6800000, CostUSD: 9.37, Active: true, Labels: []string{"评审", "生产"}, Skills: []string{"代码审查"}, Squads: []string{"平台研发小队"}},
		{ID: "a-3", Name: "研报助手", DiyName: "研报助手", OwnerName: "张三", OwnerOAAccount: "zhangsan", WorkspaceID: "ws-2", Workspace: "示例工作区 B", RuntimeName: "Claude Code", RuntimeProvider: "claude", RuntimeMode: "cloud", RuntimeStatus: "offline", LastSeenAt: &stale, LastRunAt: &run3, Tasks: 7, CompletedTasks: 6, FailedTasks: 1, RunSeconds: 920, TotalTokens: 2100000, CostUSD: 3.15, Active: true, Labels: []string{"研究"}, Skills: []string{"研报摘要"}, MCPServers: []string{"研报数据"}, Squads: []string{"投研小队"}},
		{ID: "a-4", Name: "试用智能体", WorkspaceID: "ws-4", Workspace: "示例工作区 D", RuntimeName: "local", RuntimeProvider: "", RuntimeMode: "local", RuntimeStatus: "offline", Labels: []string{"试用"}},
	}, nil
}

func (DemoStore) Members(_ context.Context, days int) (MemberList, error) {
	days = usage.ClampDays(days)
	now := time.Now().UTC()
	items := []MemberRow{
		{ID: "u-1", Name: "张三", Email: "zhangsan@example.com", ChineseName: "张三", OAAccount: "zhangsan", Role: "owner", OwnerSeats: 1, AdminSeats: 0, MemberSeats: 1, WorkspaceCount: 2, WorkspaceNames: []string{"示例工作区 A", "示例工作区 B"}, IssueCreated: 18, IssueDone: 7, TaskCount: 34, TaskFailed: 1, CostUSD: 12.6, CreatedAt: now.AddDate(0, -6, 0), Active: true},
		{ID: "u-2", Name: "李四", Email: "lisi@example.com", ChineseName: "李四", OAAccount: "lisi", Role: "admin", OwnerSeats: 0, AdminSeats: 1, MemberSeats: 0, WorkspaceCount: 1, WorkspaceNames: []string{"示例工作区 B"}, IssueCreated: 9, IssueDone: 4, TaskCount: 12, TaskFailed: 0, CostUSD: 5.4, CreatedAt: now.AddDate(0, -4, 0), Active: true},
		{ID: "u-3", Name: "王五", Email: "wangwu@example.com", Role: "member", OwnerSeats: 0, AdminSeats: 0, MemberSeats: 1, WorkspaceCount: 1, WorkspaceNames: []string{"示例工作区 C"}, IssueCreated: 0, IssueDone: 0, TaskCount: 0, TaskFailed: 0, CostUSD: 0, CreatedAt: now.AddDate(0, -2, 0), Active: false},
		{ID: "u-4", Name: "赵六", Email: "zhaoliu@example.com", Role: "member", OwnerSeats: 0, AdminSeats: 0, MemberSeats: 1, WorkspaceCount: 1, WorkspaceNames: []string{"示例工作区 D"}, IssueCreated: 0, IssueDone: 0, TaskCount: 0, TaskFailed: 0, CostUSD: 0, CreatedAt: now.AddDate(0, -1, 0), Active: false},
	}
	var active, created, done, tasks, failed int64
	var cost float64
	for _, r := range items {
		if r.Active {
			active++
		}
		created += r.IssueCreated
		done += r.IssueDone
		tasks += r.TaskCount
		failed += r.TaskFailed
		cost += r.CostUSD
	}
	return MemberList{
		ActiveWindowDays: days,
		Total:            24,
		Active:           active,
		Roles:            MemberRoleCounts{Owner: 6, Admin: 8, Member: 18},
		IssueCreated:     created,
		IssueDone:        done,
		Tasks:            tasks,
		TaskFailed:       failed,
		CostUSD:          cost,
		Items:            items,
	}, nil
}

func (DemoStore) MemberBoard(_ context.Context, id string, days int) (MemberBoard, error) {
	days = usage.ClampDays(days)
	list, err := DemoStore{}.Members(context.Background(), days)
	if err != nil {
		return MemberBoard{}, err
	}
	var row *MemberRow
	for i := range list.Items {
		if list.Items[i].ID == id {
			row = &list.Items[i]
			break
		}
	}
	if row == nil {
		return MemberBoard{}, ErrNotFound
	}
	// Total / Done 是窗口内的流量；Open 是此刻的存量，两者不同口径，不能相减。
	// ByStatus / ByPriority 描述窗口内创建的那批任务，所以用 cohortOpen 凑总数。
	cohortOpen := max64(0, row.IssueCreated-row.IssueDone)
	open := row.IssueCreated/2 + 8
	overdue := open / 5
	board := MemberBoard{
		ID: row.ID, Name: row.Name,
		Total: row.IssueCreated, Done: row.IssueDone, Open: open, Overdue: overdue,
		ByStatus: []NamedCount{
			{Name: "done", Count: row.IssueDone},
			{Name: "in_progress", Count: cohortOpen / 2},
			{Name: "todo", Count: cohortOpen - cohortOpen/2},
		},
		ByPriority: []NamedCount{
			{Name: "high", Count: cohortOpen / 3},
			{Name: "medium", Count: row.IssueCreated / 2},
			{Name: "low", Count: max64(0, row.IssueCreated-row.IssueCreated/2-cohortOpen/3)},
		},
		ByAgent: []MemberAgent{
			{ID: "demo-owned", Name: "示例通用智能体", Count: row.TaskCount * 2 / 3, Scope: "owned"},
			{ID: "demo-public", Name: "代码审查员", Count: row.TaskCount - row.TaskCount*2/3, Scope: "public"},
		},
		DueSoon: []MemberIssue{},
	}
	if overdue > 0 {
		board.DueSoon = append(board.DueSoon, MemberIssue{
			Title: "登录白屏还没关", Status: "in_progress", Priority: "high",
			DueDate: time.Now().AddDate(0, 0, -1).Format("2006-01-02"),
		})
	}
	if open > 0 {
		board.DueSoon = append(board.DueSoon, MemberIssue{
			Title: "用量导出", Status: "todo", Priority: "medium",
			DueDate: time.Now().AddDate(0, 0, 3).Format("2006-01-02"),
		})
	}
	created := map[string]int64{}
	done := map[string]int64{}
	if row.IssueCreated > 0 {
		loc := shanghaiLoc()
		today := time.Now().In(loc)
		created[today.AddDate(0, 0, -2).Format("2006-01-02")] = row.IssueCreated / 2
		created[today.Format("2006-01-02")] = row.IssueCreated - row.IssueCreated/2
		done[today.AddDate(0, 0, -1).Format("2006-01-02")] = row.IssueDone
	}
	board.Daily = fillMemberDays(created, done, days)
	return board, nil
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func (DemoStore) Feedback(_ context.Context, q FeedbackQuery) (FeedbackList, error) {
	q = ClampFeedbackQuery(q)
	now := time.Now().UTC()
	all := []FeedbackRow{
		{
			ID: "fb-1", UserID: "u-1", UserName: "张三", UserEmail: "zhangsan@example.com",
			WorkspaceID: "ws-1", Workspace: "示例工作区 A",
			Message: "桌面端登录后白屏，刷新才恢复。",
			URL:     "https://app.example.com/issues", Platform: "desktop", Version: "0.12.1", OS: "Windows",
			CreatedAt: now.Add(-2 * time.Hour),
		},
		{
			ID: "fb-2", UserID: "u-2", UserName: "李四", UserEmail: "lisi@example.com",
			WorkspaceID: "ws-2", Workspace: "示例工作区 B",
			Message: "希望总览页能导出用量 CSV。",
			URL:     "https://app.example.com/overview", Platform: "web", Version: "web", OS: "macOS",
			CreatedAt: now.Add(-26 * time.Hour),
		},
		{
			ID: "fb-3", UserID: "u-3", UserName: "王五", UserEmail: "wangwu@example.com",
			Message:  "智能体有时会重复提交评论。",
			Platform: "desktop", Version: "0.12.0", OS: "Linux",
			CreatedAt: now.Add(-3 * 24 * time.Hour),
		},
	}
	needle := strings.ToLower(q.Q)
	include := make(map[string]struct{}, len(q.IncludeIDs))
	for _, id := range q.IncludeIDs {
		include[id] = struct{}{}
	}
	exclude := make(map[string]struct{}, len(q.ExcludeIDs))
	for _, id := range q.ExcludeIDs {
		exclude[id] = struct{}{}
	}
	filtered := make([]FeedbackRow, 0, len(all))
	for _, row := range all {
		if len(include) > 0 {
			if _, ok := include[row.ID]; !ok {
				continue
			}
		}
		if _, ok := exclude[row.ID]; ok {
			continue
		}
		if needle == "" || strings.Contains(strings.ToLower(feedbackSearchBlob(row)), needle) {
			filtered = append(filtered, row)
		}
	}
	total := int64(len(filtered))
	start := q.Offset
	if start > len(filtered) {
		start = len(filtered)
	}
	end := start + q.Limit
	if end > len(filtered) {
		end = len(filtered)
	}
	return FeedbackList{Items: filtered[start:end], Total: total, Limit: q.Limit, Offset: q.Offset}, nil
}

func feedbackSearchBlob(row FeedbackRow) string {
	return strings.Join([]string{row.Message, row.UserName, row.UserEmail, row.Workspace, row.URL, row.Platform}, " ")
}

func (d DemoStore) Usage(_ context.Context, days int, filter ReportFilter) (UsageReport, error) {
	days = usage.ClampDays(days)
	now := time.Now().UTC()
	daily := demoDaily(days)
	totals := sumDaily(daily)
	totals.UncostedTokens = 12000
	totals.TasksWithoutUsage = 5
	// 三种未映射类型都在演示里出现一次，价目页的分类展示才有内容。
	totals.UnmappedModels = []usage.UnmappedModel{
		{Key: "codebuddy/model-std", Tokens: 9000, Kind: usage.UnmappedKindModel},
		{Key: "codex/unknown", Tokens: 2000, Kind: usage.UnmappedKindUnreported},
		{Key: "demo/group/research-failover", Tokens: 1000, Kind: usage.UnmappedKindGateway},
	}
	// 命中样例：一条人工绑定、一条标了免费的裸名匹配，让「自动补上的型号」表在演示里也有内容。
	hits := []usage.RateMatch{
		{UsageKey: "codebuddy/model-std", CatalogKey: "demo-catalog/model", How: usage.HowAlias, Source: usage.SourceOverlay, Input: 0.8, Output: 2.5, CacheRead: 0.16, CacheWrite: 0.8, Tokens: 240_000},
		{UsageKey: "custom-local:glm-5.3-flash", CatalogKey: "zai/glm-5.3-flash", How: usage.HowBare, Source: usage.SourceOverlay, Free: true, Tokens: 8_000},
	}
	report := UsageReport{
		ActiveWindowDays: days,
		Totals:           totals,
		Previous:         demoPrevious(days),
		Daily:            daily,
		DailyModels:      demoModelDays(daily),
		Issues:           IssueTotals{Total: 815, Created: 246, Done: 173},
		UnmappedModels:   totals.UnmappedModels,
		PriceHits:        hits,

		TasksWithoutUsage: totals.TasksWithoutUsage,
		ByWorkspace: []NamedUsage{
			{ID: "ws-1", Name: "示例工作区 A", TotalTokens: 1_280_000, CostUSD: 18.4, RunSeconds: 18_720, Tasks: 86, FailedTasks: 3},
			{ID: "ws-2", Name: "示例工作区 B", TotalTokens: 640_000, CostUSD: 9.1, RunSeconds: 9_480, Tasks: 41, FailedTasks: 1},
			{ID: "ws-3", Name: "示例工作区 C", TotalTokens: 180_000, CostUSD: 2.2, RunSeconds: 3_060, Tasks: 12, FailedTasks: 1},
			{ID: "ws-4", Name: "量化回测", TotalTokens: 150_000, CostUSD: 1.8, RunSeconds: 2_400, Tasks: 10},
			{ID: "ws-5", Name: "合规助手", TotalTokens: 120_000, CostUSD: 1.4, RunSeconds: 1_980, Tasks: 8},
			{ID: "ws-6", Name: "客服知识库", TotalTokens: 96_000, CostUSD: 1.1, RunSeconds: 1_560, Tasks: 7},
			{ID: "ws-7", Name: "研报流水线", TotalTokens: 84_000, CostUSD: 0.9, RunSeconds: 1_320, Tasks: 6},
			{ID: "ws-8", Name: "数据标注", TotalTokens: 72_000, CostUSD: 0.7, RunSeconds: 1_080, Tasks: 5},
			{ID: "ws-9", Name: "工具空间", TotalTokens: 48_000, CostUSD: 0.5, RunSeconds: 720, Tasks: 4},
			{ID: "ws-10", Name: "示例工作区 D", TotalTokens: 24_000, CostUSD: 0.2, RunSeconds: 360, Tasks: 2},
			{ID: "ws-11", Name: "归档沙箱", TotalTokens: 12_000, CostUSD: 0.1, RunSeconds: 180, Tasks: 1},
			{ID: "ws-12", Name: "空闲实验", TotalTokens: 6_000, CostUSD: 0.05, RunSeconds: 90, Tasks: 1},
		},
		ByAgent: []NamedUsage{
			{ID: "a-1", Name: "示例通用智能体", Workspace: "示例工作区 A", TotalTokens: 820_000, CostUSD: 12.6, RunSeconds: 11_820, Tasks: 34, FailedTasks: 1, TasksWithoutUsage: 6},
			{ID: "a-2", Name: "代码审查员", Workspace: "示例工作区 A", TotalTokens: 460_000, CostUSD: 5.8, RunSeconds: 6_900, Tasks: 19, FailedTasks: 2},
			{ID: "a-3", Name: "研报助手", Workspace: "示例工作区 B", TotalTokens: 390_000, CostUSD: 5.4, RunSeconds: 5_760, Tasks: 18, FailedTasks: 1, TasksWithoutUsage: 2},
			{ID: "a-4", Name: "运维协调员", Workspace: "示例工作区 C", TotalTokens: 180_000, CostUSD: 2.2, RunSeconds: 3_060, Tasks: 12, FailedTasks: 1},
		},
		ByUser: []NamedUsage{
			{ID: "u-1", Name: "张三", TotalTokens: 1_280_000, CostUSD: 18.4, RunSeconds: 18_720, Tasks: 53, FailedTasks: 3, TasksWithoutUsage: 4},
			{ID: "u-2", Name: "李四", TotalTokens: 390_000, CostUSD: 5.4, RunSeconds: 5_760, Tasks: 18, FailedTasks: 1},
			{ID: "u-3", Name: "王五", TotalTokens: 180_000, CostUSD: 2.2, RunSeconds: 3_060, Tasks: 12, FailedTasks: 1},
		},
		ByModel: []NamedUsage{
			{Name: "claude-sonnet-4-6", TotalTokens: 1_100_000, CostUSD: 16.8, RunSeconds: 9_600, Tasks: 90, FailedTasks: 4},
			{Name: "gpt-5.4", TotalTokens: 720_000, CostUSD: 10.2, RunSeconds: 6_480, Tasks: 38, FailedTasks: 1},
			{Name: "gemini-3-flash", TotalTokens: 280_000, CostUSD: 2.7, RunSeconds: 2_160, Tasks: 11},
			// 缺价目的型号也要出现在「按模型」里，否则演示里看不到「未计价」标记。
			{Name: "codebuddy/model-std", TotalTokens: 12_000, Tasks: 3},
			// 已确认免费的样例用自托管 0 价型号，费用与徽标自洽。
			{Name: "custom-local:glm-5.3-flash", TotalTokens: 96_000, Tasks: 6},
		},
		ByProvider: []NamedUsage{
			{Name: "cursor", TotalTokens: 1_400_000, CostUSD: 22.0, RunSeconds: 12_200, Tasks: 102, FailedTasks: 4},
			{Name: "codebuddy", TotalTokens: 480_000, CostUSD: 6.1, RunSeconds: 4_320, Tasks: 28, FailedTasks: 1},
			{Name: "codex", TotalTokens: 220_000, CostUSD: 2.8, RunSeconds: 1_980, Tasks: 10},
			{Name: "opencode", TotalTokens: 100_000, CostUSD: 0.9, RunSeconds: 900, Tasks: 5},
		},
		ByProject: []NamedUsage{
			{ID: "p-1", Name: "企业管理看板", TotalTokens: 820_000, CostUSD: 12.6, RunSeconds: 7_200, Tasks: 58, FailedTasks: 2},
			{ID: "p-2", Name: "智能体编排", TotalTokens: 460_000, CostUSD: 7.4, RunSeconds: 4_140, Tasks: 33, FailedTasks: 1},
			{ID: "p-3", Name: "研报摘要", TotalTokens: 640_000, CostUSD: 9.1, RunSeconds: 5_760, Tasks: 41, FailedTasks: 1},
			{ID: "(none)", Name: "(未关联项目)", TotalTokens: 280_000, CostUSD: 2.7, RunSeconds: 2_300, Tasks: 13, FailedTasks: 1},
		},
		BySquad: []NamedUsage{
			{ID: "sq-1", Name: "平台研发小队", TotalTokens: 1_240_000, CostUSD: 17.2, RunSeconds: 13_800, Tasks: 72, FailedTasks: 1},
			{ID: "sq-2", Name: "研报流水线小队", TotalTokens: 520_000, CostUSD: 7.6, RunSeconds: 5_040, Tasks: 34, FailedTasks: 2},
			{ID: "sq-3", Name: "运维值班小队", TotalTokens: 180_000, CostUSD: 2.2, RunSeconds: 3_060, Tasks: 12},
			{ID: "(none)", Name: "(独立运行)", TotalTokens: 320_000, CostUSD: 4.3, RunSeconds: 3_840, Tasks: 26, FailedTasks: 1, TasksWithoutUsage: 3},
		},
		SquadMembers: []SquadMemberUsage{
			{SquadID: "sq-1", AgentID: "a-1", AgentName: "示例通用智能体", Workspace: "示例工作区 A", IsLeader: true, TotalTokens: 700_000, CostUSD: 9.8, RunSeconds: 8_200, Tasks: 42, FailedTasks: 1, TasksWithoutUsage: 4},
			{SquadID: "sq-1", AgentID: "a-2", AgentName: "代码审查员", Workspace: "示例工作区 A", TotalTokens: 540_000, CostUSD: 7.4, RunSeconds: 5_600, Tasks: 30, TasksWithoutUsage: 2},
			{SquadID: "sq-2", AgentID: "a-3", AgentName: "研报助手", Workspace: "示例工作区 B", IsLeader: true, TotalTokens: 520_000, CostUSD: 7.6, RunSeconds: 5_040, Tasks: 34, FailedTasks: 2},
			{SquadID: "sq-3", AgentID: "a-4", AgentName: "运维协调员", Workspace: "示例工作区 C", TotalTokens: 180_000, CostUSD: 2.2, RunSeconds: 3_060, Tasks: 12},
		},
		ByRuntime: []NamedUsage{
			{ID: "rt-1", Name: "Cursor (demo-desktop-01)", Workspace: "示例工作区 A", TotalTokens: 1_280_000, CostUSD: 18.4, RunSeconds: 18_720, Tasks: 86, FailedTasks: 3, TasksWithoutUsage: 6},
			{ID: "rt-2", Name: "Codebuddy Desktop", Workspace: "示例工作区 A", TotalTokens: 480_000, CostUSD: 6.1, RunSeconds: 4_320, Tasks: 28, FailedTasks: 1},
			{ID: "rt-3", Name: "Claude Code", Workspace: "示例工作区 B", TotalTokens: 390_000, CostUSD: 5.4, RunSeconds: 5_760, Tasks: 18, FailedTasks: 1, TasksWithoutUsage: 2},
		},
		ByTask: []TaskUsageRow{
			{
				TaskID: "t-1001", AgentID: "a-1", AgentName: "示例通用智能体", Workspace: "示例工作区 A",
				ProjectID: "p-1", Project: "企业管理看板",
				Provider: "cursor", Model: "claude-sonnet-4-6",
				InputTokens: 320_000, OutputTokens: 80_000, CacheReadTokens: 16_000, CacheWriteTokens: 4_000,
				TotalTokens: 420_000, CostTicks: int64(4.2 * usage.TicksPerUSD), CostUSD: 4.2,
				RunSeconds: 1_320, Status: "completed",
				StartedAt: now.Add(-2 * time.Hour), CompletedAt: now.Add(-2*time.Hour + 22*time.Minute),
			},
			{
				TaskID: "t-1002", AgentID: "a-2", AgentName: "代码审查员", Workspace: "示例工作区 A",
				ProjectID: "p-2", Project: "智能体编排",
				Provider: "codebuddy", Model: "gpt-5.4",
				InputTokens: 240_000, OutputTokens: 48_000, CacheReadTokens: 12_000, CacheWriteTokens: 0,
				TotalTokens: 300_000, CostTicks: int64(1.32 * usage.TicksPerUSD), CostUSD: 1.32,
				RunSeconds: 720, Status: "completed",
				StartedAt: now.Add(-26 * time.Hour), CompletedAt: now.Add(-26*time.Hour + 12*time.Minute),
			},
			{
				TaskID: "t-1003", AgentID: "a-3", AgentName: "研报助手", Workspace: "示例工作区 B",
				ProjectID: "p-3", Project: "研报摘要",
				Provider: "codex", Model: "gemini-3-flash",
				InputTokens: 180_000, OutputTokens: 36_000, CacheReadTokens: 9_000, CacheWriteTokens: 0,
				TotalTokens: 225_000, CostTicks: int64(0.27 * usage.TicksPerUSD), CostUSD: 0.27,
				RunSeconds: 540, Status: "failed", Failed: true,
				StartedAt: now.Add(-50 * time.Hour), CompletedAt: now.Add(-50*time.Hour + 9*time.Minute),
			},
		},
		Runtime: RuntimeFleet{
			Total: 8, Online: 5, Offline: 3, Local: 4, CloudService: 2, Cloud: 2,
			// 后端 CacheHitRate 已改为 0–100 的百分数（与上游 cacheHitRatePercent 对齐），
			// 演示值必须同量纲，否则 fmtHitRate 会把 0.42 显示成 0%。
			CacheHitRate: 42,
			// 供应商台数之和须等于 Total（8），否则「按供应商」构成条与页头台数对不上。
			ByProvider: []NamedCount{
				{Name: "cursor", Count: 3, CacheHitRate: 51},
				{Name: "codebuddy", Count: 1, CacheHitRate: 38},
				{Name: "claude", Count: 1, CacheHitRate: 29},
				{Name: "codex", Count: 1, CacheHitRate: 44},
				{Name: "opencode", Count: 1, CacheHitRate: 12},
				{Name: "demo", Count: 1, CacheHitRate: 8},
			},
		},
		DurationBuckets: []DurationBucket{
			{Key: "lt1m", Label: "<1 分钟", Count: 18, Seconds: 540},
			{Key: "1to5m", Label: "1–5 分钟", Count: 52, Seconds: 8_400},
			{Key: "5to15m", Label: "5–15 分钟", Count: 41, Seconds: 22_140},
			{Key: "15to60m", Label: "15–60 分钟", Count: 21, Seconds: 37_800},
			{Key: "gt1h", Label: ">1 小时", Count: 7, Seconds: 37_380},
		},
	}
	// 演示数据按当前价目与别名收敛：处理过的型号从待处理里消失、状态跟着变，
	// 否则在演示里绑完别名「待处理」还亮着，看起来像坏了。
	report.UnmappedModels = demoUnmapped(report.UnmappedModels)
	report.Totals.UnmappedModels = report.UnmappedModels
	report.Totals.UncostedTokens = 0
	for _, m := range report.UnmappedModels {
		report.Totals.UncostedTokens += m.Tokens
	}
	report.ModelPriceStates = demoPriceStates(report.ByModel)
	return filterDemoUsage(report, filter), nil
}

// splitPricingKey 把用量标识拆回 (provider, model)，与 usage.PricingKey 互逆。
func splitPricingKey(key string) (provider, model string) {
	if i := strings.IndexByte(key, '/'); i > 0 {
		return key[:i], key[i+1:]
	}
	return "", key
}

// demoUnmapped 丢掉已经能定价的条目，并给剩下的补上候选。
func demoUnmapped(items []usage.UnmappedModel) []usage.UnmappedModel {
	out := make([]usage.UnmappedModel, 0, len(items))
	for _, m := range items {
		provider, model := splitPricingKey(m.Key)
		if usage.IsPriced(model, provider) {
			continue
		}
		m.Kind = usage.UnmappedKind(m.Key)
		m.Candidates = usage.SuggestPriceKeys(m.Key, 3)
		m.Ignored = usage.IsIgnored(m.Key)
		out = append(out, m)
	}
	return out
}

// demoPriceStates 按当前价目与别名给出「按模型」各行的价格状态。
func demoPriceStates(rows []NamedUsage) map[string]string {
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		provider, model := splitPricingKey(r.Name)
		switch {
		case !usage.IsPriced(model, provider):
			out[r.Name] = usage.PriceStateUnpriced
		default:
			if hit, ok := usage.Explain(model, provider); ok && hit.Free {
				out[r.Name] = usage.PriceStateFree
			} else {
				out[r.Name] = usage.PriceStatePriced
			}
		}
	}
	return out
}

func demoDaily(days int) []DailyUsage {
	now := time.Now().UTC()
	out := make([]DailyUsage, 0, days)
	for i := days - 1; i >= 0; i-- {
		d := now.AddDate(0, 0, -i)
		base := int64(80000 + (days-i)*3500 + (i%3)*12000)
		input := base * 7 / 10
		output := base * 2 / 10
		cacheRead := base / 20
		cacheWrite := base - input - output - cacheRead
		cost := float64(base) / 80_000
		out = append(out, DailyUsage{
			Date:              d.Format("2006-01-02"),
			InputTokens:       input,
			OutputTokens:      output,
			CacheReadTokens:   cacheRead,
			CacheWriteTokens:  cacheWrite,
			TotalTokens:       base,
			CostUSD:           cost,
			CostInputUSD:      cost * 0.55,
			CostOutputUSD:     cost * 0.30,
			CostCacheReadUSD:  cost * 0.05,
			CostCacheWriteUSD: cost * 0.10,
			CacheSavingsUSD:   cost * 0.18,
			Tasks:             6 + int64(i%5)*3,
			CancelledTasks:    int64(i % 9 / 8),
			RunSeconds:        900 + int64(i%4)*420,
			FailedTasks:       int64(i % 6 / 5),
		})
	}
	return out
}

func demoModelDays(daily []DailyUsage) []DailyModelUsage {
	names := []struct {
		name string
		part float64
	}{
		{"claude-sonnet-4-6", 0.7},
		{"gpt-5.4", 0.3},
	}
	out := make([]DailyModelUsage, 0, len(daily)*len(names))
	for i := len(daily) - 1; i >= 0; i-- {
		d := daily[i]
		for _, n := range names {
			out = append(out, DailyModelUsage{
				Date:             d.Date,
				Model:            n.name,
				InputTokens:      int64(float64(d.InputTokens) * n.part),
				OutputTokens:     int64(float64(d.OutputTokens) * n.part),
				CacheReadTokens:  int64(float64(d.CacheReadTokens) * n.part),
				CacheWriteTokens: int64(float64(d.CacheWriteTokens) * n.part),
				TotalTokens:      int64(float64(d.TotalTokens) * n.part),
				CostUSD:          d.CostUSD * n.part,
			})
		}
	}
	return out
}

// demoPrevious 造一个比当前窗口低约 12% 的上窗口合计，让 KPI 环比在演示数据里可见。
func demoPrevious(days int) *UsageTotals {
	t := sumDaily(demoDaily(days))
	t.TotalTokens = t.TotalTokens * 88 / 100
	t.InputTokens = t.InputTokens * 88 / 100
	t.OutputTokens = t.OutputTokens * 88 / 100
	t.CacheReadTokens = t.CacheReadTokens * 88 / 100
	t.CacheWriteTokens = t.CacheWriteTokens * 88 / 100
	t.CostTicks = t.CostTicks * 88 / 100
	t.CostUSD *= 0.88
	t.CacheSavingsUSD *= 0.88
	t.Tasks = t.Tasks * 88 / 100
	t.CancelledTasks = t.CancelledTasks * 88 / 100
	t.RunSeconds = t.RunSeconds * 88 / 100
	t.FailedTasks = t.FailedTasks * 88 / 100
	return &t
}

func sumDaily(daily []DailyUsage) UsageTotals {
	var t UsageTotals
	for _, d := range daily {
		t.TotalTokens += d.TotalTokens
		t.InputTokens += d.TotalTokens * 7 / 10
		t.OutputTokens += d.TotalTokens * 2 / 10
		t.CacheReadTokens += d.TotalTokens / 20
		t.CacheWriteTokens += d.TotalTokens / 20
		t.CostUSD += d.CostUSD
		t.CacheSavingsUSD += d.CacheSavingsUSD
		t.Tasks += d.Tasks
		t.CancelledTasks += d.CancelledTasks
		t.RunSeconds += d.RunSeconds
		t.FailedTasks += d.FailedTasks
	}
	t.CostTicks = int64(t.CostUSD * usage.TicksPerUSD)
	return t
}

// Errors 造一份与真实接口同构的失败数据：每日有完成数与少量失败，
// 原因覆盖六类，智能体榜按失败数降序。
func (DemoStore) Errors(_ context.Context, days int, filter ReportFilter) (ErrorReport, error) {
	days = usage.ClampDays(days)
	loc := shanghaiLoc()
	today := time.Now().In(loc)
	agents := []struct{ id, name, workspace string }{
		{"a-1", "示例通用智能体", "示例工作区 A"},
		{"a-2", "代码审查员", "示例工作区 A"},
		{"a-3", "研报助手", "示例工作区 B"},
	}
	squads := map[string]struct{ id, name, workspace string }{
		"a-1": {"sq-1", "平台研发小队", "示例工作区 A"},
		"a-2": {"sq-1", "平台研发小队", "示例工作区 A"},
		"a-3": {"sq-2", "研报流水线小队", "示例工作区 B"},
	}
	if filter.Active() {
		wsName := ""
		if filter.WorkspaceID != "" {
			wsName = demoWorkspaceNames[filter.WorkspaceID]
			if wsName == "" {
				return buildErrorReport(nil, nil, nil, days), nil
			}
		}
		project := demoInternalProjectID(filter.ProjectID)
		squad := filter.SquadID
		if squad != "" && squad != StandaloneSquad {
			squad = demoInternalSquadID(squad)
		}
		filtered := make([]struct{ id, name, workspace string }, 0, len(agents))
		for _, ag := range agents {
			if wsName != "" && ag.workspace != wsName {
				continue
			}
			if project != "" && ag.workspace != demoProjectWorkspace[project] {
				continue
			}
			if squad != "" {
				if squad == StandaloneSquad {
					continue
				}
				if sq, ok := squads[ag.id]; !ok || sq.id != squad {
					continue
				}
			}
			filtered = append(filtered, ag)
		}
		agents = filtered
	}
	if len(agents) == 0 {
		return buildErrorReport(nil, nil, nil, days), nil
	}
	reasons := []string{
		"agent_error.context_overflow",
		"runtime_offline",
		"agent_error.provider_capacity_or_rate_limit",
		"agent_error.provider_auth_or_access",
		"timeout",
		"unclassified",
	}
	daily := make([]failureBucket, 0, days*4)
	byAgent := make([]agentFailureBucket, 0, days*3)
	bySquad := make([]squadFailureBucket, 0, days*3)
	add := func(agent struct{ id, name, workspace string }, reason string, count int64) {
		byAgent = append(byAgent, agentFailureBucket{
			AgentID: agent.id, AgentName: agent.name, Workspace: agent.workspace,
			Reason: reason, Count: count,
		})
		if sq, ok := squads[agent.id]; ok {
			bySquad = append(bySquad, squadFailureBucket{
				SquadID: sq.id, SquadName: sq.name, Workspace: sq.workspace,
				Reason: reason, Count: count,
			})
		}
	}
	for i := days - 1; i >= 0; i-- {
		date := today.AddDate(0, 0, -i).Format("2006-01-02")
		completed := int64(24 + (i%7)*6)
		// 成功次数按智能体均摊并记入榜单，否则每个人都是 100% 失败率。
		successPerAgent := completed / int64(len(agents))
		completed = successPerAgent * int64(len(agents))
		daily = append(daily, failureBucket{Date: date, Count: completed})
		for _, ag := range agents {
			add(ag, "", successPerAgent)
		}
		failed := i % 4
		for j := 0; j < failed; j++ {
			reason := reasons[(i+j)%len(reasons)]
			agent := agents[(i+j)%len(agents)]
			daily = append(daily, failureBucket{Date: date, Reason: reason, Count: 1})
			add(agent, reason, 1)
		}
	}
	return buildErrorReport(daily, byAgent, bySquad, days), nil
}

// demoRuntimes 是运行时页的样例清单，与 Usage 的 ByRuntime 对得上。
func demoRuntimes() []RuntimeRow {
	now := time.Now().UTC()
	seen := now.Add(-4 * time.Minute)
	hourAgo := now.Add(-time.Hour)
	stale := now.Add(-3 * 24 * time.Hour)
	return []RuntimeRow{
		{
			ID: "rt-1", Name: "Cursor (demo-desktop-01)", WorkspaceID: "ws-1", Workspace: "示例工作区 A",
			OwnerID: "u-1", Owner: "张三", Provider: "cursor", Mode: "local", Status: "online",
			Device: "Windows 11 (x86_64) · demo-desktop-01", Version: "2.183.0", DaemonID: "daemon-1", MaxConcurrentTasks: 4,
			Visibility: "private", LastSeenAt: &seen, CreatedAt: now.AddDate(0, -4, 0), AgentCount: 2,
			TotalTokens: 1_280_000, CostUSD: 18.4, RunSeconds: 18_720, Tasks: 86, FailedTasks: 3, TasksWithoutUsage: 6,
		},
		{
			ID: "rt-2", Name: "Codebuddy Desktop", WorkspaceID: "ws-1", Workspace: "示例工作区 A",
			OwnerID: "u-2", Owner: "李四", Provider: "codebuddy", Mode: "local", Status: "online",
			Device: "Ubuntu 22.04 (x86_64) · demo-laptop-01", Version: "3.1.0", DaemonID: "daemon-2", CustomDiyName: "Desktop",
			Visibility: "public", LastSeenAt: &hourAgo, CreatedAt: now.AddDate(0, -3, 0), AgentCount: 1,
			TotalTokens: 480_000, CostUSD: 6.1, RunSeconds: 4_320, Tasks: 28, FailedTasks: 1,
		},
		{
			ID: "rt-3", Name: "Claude Code", WorkspaceID: "ws-2", Workspace: "示例工作区 B",
			OwnerID: "u-1", Owner: "张三", Provider: "claude", Mode: "cloud", Deploy: usage.DeployCloud, Status: "offline",
			Device: "Linux (x86_64) · demo-cloud-01", Version: "1.9.4", DaemonID: "daemon-3",
			SharedWith: []string{"u-2"}, SharedWithNames: []string{"李四"}, RateLimits: demoRateLimits(now),
			Visibility: "private", LastSeenAt: &stale, CreatedAt: now.AddDate(0, -2, 0), AgentCount: 1,
			TotalTokens: 390_000, CostUSD: 5.4, RunSeconds: 5_760, Tasks: 18, FailedTasks: 1, TasksWithoutUsage: 2,
		},
		{
			ID: "rt-4", Name: "Codebuddy (demo-cloud-02)", Hostname: "demo-cloud-02", WorkspaceID: "ws-1", Workspace: "示例工作区 A",
			OwnerID: "u-2", Owner: "李四", Provider: "codebuddy", Mode: "cloud_service", Deploy: usage.DeployCloudService, Status: "online",
			Device: "demo-cloud-02 · 2.138.0", Version: "2.138.0", DaemonID: "daemon-4", MaxConcurrentTasks: 2,
			Visibility: "private", LastSeenAt: &seen, CreatedAt: now.AddDate(0, -1, 0), AgentCount: 1,
			TotalTokens: 210_000, CostUSD: 2.8, RunSeconds: 2_160, Tasks: 12,
		},
	}
}

func (d DemoStore) Runtimes(_ context.Context, days int) (RuntimeList, error) {
	days = usage.ClampDays(days)
	items := demoRuntimes()
	list := RuntimeList{ActiveWindowDays: days, Items: items}
	for _, it := range items {
		list.Summary.Total++
		if it.Status == "online" {
			list.Summary.Online++
		}
		switch it.Deploy {
		case usage.DeployCloudService:
			list.Summary.CloudService++
		case usage.DeployCloud:
			list.Summary.Cloud++
		default:
			list.Summary.Local++
		}
		if it.Tasks > 0 {
			list.Summary.Active++
		}
	}
	list.Summary.Offline = list.Summary.Total - list.Summary.Online
	return list, nil
}

func (d DemoStore) RuntimeDetail(_ context.Context, id string, days int) (RuntimeDetail, error) {
	days = usage.ClampDays(days)
	var row RuntimeRow
	for _, it := range demoRuntimes() {
		if it.ID == id {
			row = it
		}
	}
	if row.ID == "" {
		return RuntimeDetail{}, ErrNotFound
	}
	loc := shanghaiLoc()
	today := time.Now().In(loc)
	weights := make([]float64, days)
	total := 0.0
	for i := range weights {
		weights[i] = 1 + float64(i%5)*0.4
		total += weights[i]
	}
	daily := make([]DailyUsage, 0, days)
	for i := days - 1; i >= 0; i-- {
		share := weights[days-1-i] / total
		in := int64(float64(row.TotalTokens) * 0.62 * share)
		out := int64(float64(row.TotalTokens) * 0.12 * share)
		cacheRead := int64(float64(row.TotalTokens) * 0.24 * share)
		cacheWrite := int64(float64(row.TotalTokens) * 0.02 * share)
		cost := row.CostUSD * share
		daily = append(daily, DailyUsage{
			Date:              today.AddDate(0, 0, -i).Format("2006-01-02"),
			InputTokens:       in,
			OutputTokens:      out,
			CacheReadTokens:   cacheRead,
			CacheWriteTokens:  cacheWrite,
			TotalTokens:       usage.TotalTokens(in, out, cacheRead, cacheWrite),
			CostUSD:           cost,
			CostInputUSD:      cost * 0.62,
			CostOutputUSD:     cost * 0.24,
			CostCacheReadUSD:  cost * 0.12,
			CostCacheWriteUSD: cost * 0.02,
			CacheSavingsUSD:   cost * 0.3,
			Tasks:             int64(float64(row.Tasks) * share),
			FailedTasks:       int64(float64(row.FailedTasks) * share),
			RunSeconds:        int64(float64(row.RunSeconds) * share),
		})
	}
	heat := make([]HeatCell, 0, 182)
	for i := 181; i >= 0; i-- {
		date := today.AddDate(0, 0, -i)
		if date.Weekday() == time.Saturday || date.Weekday() == time.Sunday {
			continue
		}
		cost := 0.4 + float64(i%6)*0.55
		heat = append(heat, HeatCell{Date: date.Format("2006-01-02"), CostUSD: cost, TotalTokens: int64(cost * 70_000)})
	}
	running := int64(0)
	if row.Status == "online" {
		running = 1
	}
	return RuntimeDetail{
		RuntimeRow:      row,
		ByHour:          demoHourUsage(row.TotalTokens, row.CostUSD),
		RunningTasks:    running,
		CacheSavingsUSD: 5.6,
		CacheHitRate:    0.42,
		Daily:           daily,
		Heatmap:         heat,
		ByAgent: []NamedUsage{
			{ID: "a-1", Name: "示例通用智能体", Workspace: "示例工作区 A", TotalTokens: 820_000, CostUSD: 12.6},
			{ID: "a-2", Name: "代码审查员", Workspace: "示例工作区 A", TotalTokens: 460_000, CostUSD: 5.8},
		},
		ByModel: []NamedUsage{
			{Name: "claude-sonnet-4-6", TotalTokens: 900_000, CostUSD: 14.2},
			{Name: "gpt-5.4", TotalTokens: 380_000, CostUSD: 4.2},
		},
	}, nil
}

func (d DemoStore) Search(_ context.Context, q string, limit int) ([]SearchHit, error) {
	term := strings.ToLower(strings.TrimSpace(q))
	if term == "" {
		return []SearchHit{}, nil
	}
	all := []SearchHit{
		{Type: "workspace", ID: "ws-1", Name: "示例工作区 A", Subtitle: "sample-workspace-a"},
		{Type: "workspace", ID: "ws-2", Name: "示例工作区 B", Subtitle: "research"},
		{Type: "agent", ID: "a-1", Name: "示例通用智能体", Subtitle: "示例工作区 A"},
		{Type: "agent", ID: "a-2", Name: "代码审查员", Subtitle: "示例工作区 A"},
		{Type: "member", ID: "u-1", Name: "张三", Subtitle: "zhangsan@example.com"},
		{Type: "project", ID: "p-2", Name: "智能体编排", Subtitle: "示例工作区 A"},
	}
	out := make([]SearchHit, 0, limit)
	for _, hit := range all {
		if strings.Contains(strings.ToLower(hit.Name), term) || strings.Contains(strings.ToLower(hit.Subtitle), term) {
			out = append(out, hit)
			if len(out) >= limit*4 {
				break
			}
		}
	}
	return out, nil
}

func (DemoStore) Runs(_ context.Context, days int) (RunList, error) {
	days = usage.ClampDays(days)
	now := time.Now().UTC()
	items := []RunIssueRow{
		{
			IssueID: "demo-issue-1", Identifier: "DEMO-12", Title: "核对本期报表数据",
			Workspace: "示例工作区 B", Project: "数据平台", Agent: "研报助手",
			Runs: 2, RunSeconds: 246, LastRunAt: now.Add(-35 * time.Minute),
		},
		{
			IssueID: "demo-issue-2", Identifier: "DEMO-9", Title: "生成接口文档",
			Workspace: "示例工作区 A", Agent: "代码审查员",
			Runs: 1, Failed: 1, RunSeconds: 118, LastRunAt: now.Add(-3 * time.Hour),
		},
	}
	summary := RunSummary{}
	for _, item := range items {
		summary.Runs += item.Runs
		summary.Failed += item.Failed
		summary.Cancelled += item.Cancelled
		summary.RunSeconds += item.RunSeconds
		if item.Failed == 0 && item.Cancelled == 0 {
			summary.CleanTasks++
		}
	}
	return RunList{
		ActiveWindowDays: days,
		Total:            int64(len(items)),
		Summary:          summary,
		Items:            items,
	}, nil
}

func (d DemoStore) RunDetail(_ context.Context, issueID string, days int) (IssueRunDetail, error) {
	list, _ := d.Runs(context.Background(), days)
	var found *RunIssueRow
	for i := range list.Items {
		if list.Items[i].IssueID == issueID {
			found = &list.Items[i]
			break
		}
	}
	if found == nil {
		return IssueRunDetail{}, ErrNotFound
	}
	now := time.Now().UTC().Truncate(time.Second)
	mk := func(id, agent, status, model string, started time.Time, dur, in, out, cr, cw int64, trigger string) TaskRun {
		p := usage.Priceable{Model: model, InputTokens: in, OutputTokens: out, CacheReadTokens: cr, CacheWriteTokens: cw}
		parts := usage.EstimateCostBreakdown(p)
		cost := parts.Total()
		total := usage.TotalTokens(in, out, cr, cw)
		run := TaskRun{
			RunID: id, Agent: agent, Status: status, Trigger: trigger,
			StartedAt: started, CompletedAt: started.Add(time.Duration(dur) * time.Second), RunSeconds: dur,
			HasUsage:    total > 0 || cost > 0,
			InputTokens: in, OutputTokens: out, CacheReadTokens: cr, CacheWriteTokens: cw, TotalTokens: total,
			CostUSD:         cost,
			Cost:            RunCost{Input: parts.Input, Output: parts.Output, CacheRead: parts.CacheRead, CacheWrite: parts.CacheWrite, Total: cost},
			CacheSavingsUSD: usage.CacheSavings(p),
			CacheHitRate:    usage.CacheHitRate(in, cr, cw),
			Models: []RunModelUsage{{
				Model: model, InputTokens: in, OutputTokens: out, CacheReadTokens: cr, CacheWriteTokens: cw,
				TotalTokens: total, CostUSD: cost,
			}},
			Unpriced: []string{},
		}
		if key := usage.UnmappedKey(p); key != "" {
			run.Models[0].Unpriced = true
			run.Unpriced = []string{key}
		}
		return run
	}
	runs := []TaskRun{
		mk("run-2", found.Agent, "completed", "claude-sonnet-4-5", now.Add(-35*time.Minute), 84, 120_000, 4_000, 180_000, 0, "补充核对数据"),
		mk("run-1", found.Agent, "completed", "claude-sonnet-4-5", now.Add(-5*time.Hour), 162, 180_000, 6_000, 240_000, 0, "首次运行"),
	}
	if issueID == "demo-issue-2" {
		runs = []TaskRun{
			mk("run-3", found.Agent, "failed", "gpt-5.4", now.Add(-3*time.Hour), 118, 90_000, 2_000, 120_000, 0, "首次运行"),
		}
	}
	return IssueRunDetail{
		IssueID: found.IssueID, Identifier: found.Identifier, Title: found.Title,
		Workspace: found.Workspace, Project: found.Project,
		Totals: sumRunTotals(runs), Runs: runs,
	}, nil
}

// Ops 给运维视图一组健康的样例：排队很短、用量汇总刚跑过，
// 让 DEMO_MODE 下也能看到完整的正常态版式。
func (DemoStore) Ops(context.Context) (OpsSnapshot, error) {
	now := time.Now().UTC()
	collected := now.Add(-4 * time.Minute)
	usageAt := now.Add(-12 * time.Minute)
	runsAt := now.Add(-2 * time.Minute)
	seenAt := now.Add(-30 * time.Second)
	return OpsSnapshot{
		Queue: OpsQueue{
			Queued:                2,
			Dispatched:            1,
			Running:               3,
			OldestWaitSeconds:     95,
			OldestDispatchSeconds: 40,
			ObservedAt:            now,
			OldestTask: &OpsQueueTask{
				ID: "demo-q-1", AgentID: "a-1", AgentName: "示例通用智能体",
				WorkspaceID: "ws-1", WorkspaceName: "示例工作区 A",
				IssueTitle: "核对本期报表数据", CreatedAt: now.Add(-95 * time.Second),
			},
		},
		Freshness: []OpsFreshness{
			{
				Key: "usage", Label: "用量汇总", Feeds: "用量 / 错误 / 总览",
				Source: "task_usage_hourly", Kind: OpsKindCollected,
				Status: OpsStatusOK, Watermark: &usageAt, Collected: &collected,
				LagSeconds: lagSeconds(now, usageAt),
				Detail:     "最近一次成功采集在 4 分钟前；最新用量数据在" + usageAt.In(shanghaiLoc()).Format("01-02 15:04"),
			},
			{
				Key: "runs", Label: "运行记录", Feeds: "错误 / 运行时 / 用量",
				Source: "agent_task_queue", Kind: OpsKindDirect,
				Status: OpsStatusOK, Watermark: &runsAt,
				LagSeconds: lagSeconds(now, runsAt),
				Detail:     "最近一条记录在 2 分钟前；没有新记录不代表采集故障",
			},
			{
				Key: "runtimes", Label: "最近上报", Feeds: "运行时 / 智能体",
				Source: "agent_runtime", Kind: OpsKindDirect,
				Status: OpsStatusOK, Watermark: &seenAt,
				LagSeconds: lagSeconds(now, seenAt),
				Detail:     "最近一条记录在不到 1 分钟前；没有新记录不代表采集故障",
			},
		},
		// 演示一份「对不上」的样例：真实环境里这通常是旧数据没重新统计。
		Consistency: OpsConsistency{
			Hours: 720, HourlyTokens: 40_368_833, RawTokens: 13_623_293,
			Deviation: 196, Status: OpsStatusBad,
			Detail: "明细汇总 13.6M，页面显示 40.4M，多计 196%。原因为历史统计存在重复计算，算法调整后该时段未重新汇总，费用与 Token 高于实际值。需由 Multica 侧重新汇总该时段数据。",
		},
		CrossDimension: OpsCrossDimension{
			Hours: 720, TotalTokens: 5_698_512, Status: OpsStatusOK,
			Detail: "五个分类汇总一致（5.7M Token）。",
			Dimensions: []OpsDimensionCheck{
				{Key: "agent", Label: "按智能体", Tokens: 5_698_512},
				{Key: "workspace", Label: "按工作区", Tokens: 5_698_512},
				{Key: "model", Label: "按模型", Tokens: 5_698_512},
				{Key: "provider", Label: "按模型供应商", Tokens: 5_698_512},
				{Key: "user", Label: "按成员", Tokens: 5_698_512},
			},
		},
	}, nil
}

// Monitor 给运维页一组有起伏的样例：运行量、失败与分位都能看出趋势。
func (DemoStore) Monitor(_ context.Context, days int) (RunMonitor, error) {
	// 演示数据同样遵守页头时间范围，避免页头「近 30 天」而 KPI 只显示近 14 天。
	days = usage.ClampDays(days)
	now := time.Now().In(shanghaiLoc())
	out := RunMonitor{ActiveWindowDays: days, GeneratedAt: time.Now().UTC()}
	for i := days - 1; i >= 0; i-- {
		day := now.AddDate(0, 0, -i)
		runs := int64(18 + (i*7)%23)
		failed := int64((i * 3) % 4)
		out.Daily = append(out.Daily, MonitorDay{
			Date:       day.Format("2006-01-02"),
			Runs:       runs,
			Failed:     failed,
			P50Seconds: 42 + float64((i*11)%30),
			P95Seconds: 240 + float64((i*37)%180),
		})
		out.Totals.Runs += runs
		out.Totals.Failed += failed
	}
	out.Totals.Agents = 6
	out.Totals.Workspaces = 3
	out.Totals.P50Seconds = 58
	out.Totals.P95Seconds = 380
	if out.Totals.Runs > 0 {
		out.Totals.AvgSeconds = 96
	}
	return out, nil
}

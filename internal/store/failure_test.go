package store

import "testing"

func TestFailureClassOfFoldsReasonsIntoClasses(t *testing.T) {
	cases := map[string]string{
		"agent_error.provider_auth_or_access":         "auth",
		"agent_error.provider_capacity_or_rate_limit": "rate_limit",
		"agent_error.agent_timeout":                   "timeout",
		"agent_error.provider_server_error":           "provider",
		"runtime_offline":                             "runtime",
		"agent_error.context_overflow":                "agent",
		"unclassified":                                "other",
		// 后端新增、看板还不认识的值：落到 other，保证分类合计等于失败总数。
		"agent_error.some_future_reason": "other",
	}
	for reason, want := range cases {
		if got := failureClassOf(reason); got != want {
			t.Fatalf("failureClassOf(%q) = %q, want %q", reason, got, want)
		}
	}
}

func TestBuildErrorReportCountsCompletedAsDenominatorOnly(t *testing.T) {
	days := 2
	today := fillFailureWindow(nil, days)[days-1].Date
	daily := []failureBucket{
		{Date: today, Count: 10},
		{Date: today, Reason: "runtime_offline", Count: 2},
		{Date: today, Reason: "agent_error.context_overflow", Count: 1},
	}
	agents := []agentFailureBucket{
		{AgentID: "a-1", AgentName: "甲", Workspace: "ws", Reason: "", Count: 10},
		{AgentID: "a-1", AgentName: "甲", Workspace: "ws", Reason: "runtime_offline", Count: 2},
		{AgentID: "a-2", AgentName: "乙", Workspace: "ws", Reason: "agent_error.context_overflow", Count: 1},
		{AgentID: "a-3", AgentName: "丙", Workspace: "ws", Reason: "", Count: 7},
	}

	report := buildErrorReport(daily, agents, nil, days)

	if report.Totals.Failed != 3 || report.Totals.Total != 13 {
		t.Fatalf("totals = %+v, want 3/13", report.Totals)
	}
	if len(report.Daily) != days {
		t.Fatalf("daily rows = %d, want %d", len(report.Daily), days)
	}
	// 分类合计必须等于失败数，否则图例和 KPI 会对不上。
	var classSum int64
	for _, c := range report.Classes {
		classSum += c.Count
	}
	if classSum != report.Totals.Failed {
		t.Fatalf("class sum = %d, want %d", classSum, report.Totals.Failed)
	}
	// 原始原因按次数降序，空原因（成功）不进原因表。
	if len(report.Reasons) != 2 || report.Reasons[0].Name != "runtime_offline" {
		t.Fatalf("reasons = %+v", report.Reasons)
	}
	// 一次都没失败的智能体不进错误榜。
	if len(report.ByAgent) != 2 {
		t.Fatalf("agents = %+v, want 2", report.ByAgent)
	}
	if report.ByAgent[0].AgentID != "a-1" || report.ByAgent[0].Failed != 2 || report.ByAgent[0].Total != 12 {
		t.Fatalf("first agent = %+v", report.ByAgent[0])
	}
}

func TestReconcileTotalsSumsCancelledRuns(t *testing.T) {
	daily := []DailyUsage{
		{Date: "2026-11-11", Tasks: 10, CancelledTasks: 2, FailedTasks: 1},
		{Date: "2026-11-12", Tasks: 5, CancelledTasks: 1},
	}
	got := reconcileTotals(UsageTotals{Tasks: 999}, daily)
	if got.Tasks != 15 || got.CancelledTasks != 3 || got.FailedTasks != 1 {
		t.Fatalf("reconciled = %+v", got)
	}
	// 三种结局不能超过运行总数。
	if done := got.Tasks - got.CancelledTasks - got.FailedTasks; done != 11 {
		t.Fatalf("completed = %d, want 11", done)
	}
}

func TestBuildErrorReportSquadFailures(t *testing.T) {
	today := fillFailureWindow(nil, 1)[0].Date
	daily := []failureBucket{{Date: today, Count: 4}, {Date: today, Reason: "runtime_offline", Count: 1}}
	squads := []squadFailureBucket{
		{SquadID: "s-1", SquadName: "甲队", Workspace: "ws", Reason: "", Count: 3},
		{SquadID: "s-1", SquadName: "甲队", Workspace: "ws", Reason: "runtime_offline", Count: 1},
		{SquadID: "s-2", SquadName: "乙队", Workspace: "ws", Reason: "", Count: 1},
	}
	report := buildErrorReport(daily, nil, squads, 1)
	if len(report.BySquad) != 1 {
		t.Fatalf("squads = %+v, want 1 (only squads with failures)", report.BySquad)
	}
	row := report.BySquad[0]
	if row.SquadID != "s-1" || row.SquadName != "甲队" || row.Failed != 1 || row.Total != 4 || row.Classes["runtime"] != 1 {
		t.Fatalf("squad row = %+v", row)
	}
}

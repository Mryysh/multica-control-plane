package store

import (
	"testing"
	"time"
)

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

// 历史状态回放：取 t 之后第一条变更的 from，没有变更才用当前状态。
func TestProgressStatusAt(t *testing.T) {
	issue := progressIssue{
		status:    "done",
		createdAt: day("2026-01-01"),
		changes: []progressStatusChange{
			{at: day("2026-02-01"), from: "todo"},
			{at: day("2026-03-01"), from: "in_progress"},
		},
	}
	cases := []struct{ at, want string }{
		{"2026-01-15", "todo"},        // 先于第一条变更：取首条变更的 from
		{"2026-02-15", "in_progress"}, // 已过第一条：取第二条的 from
		{"2026-04-01", "done"},        // 没有任何变更晚于 t：用当前状态
	}
	for _, c := range cases {
		if got := issue.statusAt(day(c.at)); got != c.want {
			t.Errorf("statusAt(%s) = %q, want %q", c.at, got, c.want)
		}
	}
}

// 已取消不进分母：历史点里 scope 不应包含 closed 的事项。
func TestProgressHistoryExcludesClosed(t *testing.T) {
	cat := statusCategorizer{}
	issues := []progressIssue{
		{status: "done", createdAt: day("2026-01-01")},
		{status: "cancelled", createdAt: day("2026-01-01")},
		{status: "in_progress", createdAt: day("2026-01-01")},
		{status: "todo", createdAt: day("2026-03-20")}, // 窗口中途创建，早期点不计
	}
	now := day("2026-03-29").Add(12 * time.Hour)
	points := buildProjectProgressHistory(issues, cat, day("2026-03-01"), now)

	if len(points) != 5 {
		t.Fatalf("点数 = %d, want 5（4 个整周 + 今天）", len(points))
	}
	last := points[len(points)-1]
	if last.Scope != 3 {
		t.Errorf("末尾 scope = %d, want 3（cancelled 不计）", last.Scope)
	}
	if last.Completed != 1 || last.Started != 1 {
		t.Errorf("末尾 completed=%d started=%d, want 1/1", last.Completed, last.Started)
	}

	first := points[0]
	if first.Scope != 2 {
		t.Errorf("起点 scope = %d, want 2（中途创建的不计入）", first.Scope)
	}
}

// 速度为 0 或剩余为 0 时不预测。
func TestProgressForecast(t *testing.T) {
	flat := []ProjectProgressPoint{
		{Date: "2026-03-01", Scope: 8, Completed: 4},
		{Date: "2026-03-08", Scope: 8, Completed: 4},
		{Date: "2026-03-29", Scope: 8, Completed: 4},
	}
	if got := forecastProjectCompletion(flat, day("2026-03-29")); got != nil {
		t.Errorf("速度为 0 时不应预测，得到 %+v", got)
	}

	rising := []ProjectProgressPoint{
		{Date: "2026-03-01", Scope: 10, Completed: 0},
		{Date: "2026-03-08", Scope: 10, Completed: 1},
		{Date: "2026-03-15", Scope: 10, Completed: 2},
		{Date: "2026-03-22", Scope: 10, Completed: 3},
		{Date: "2026-03-29", Scope: 10, Completed: 4},
	}
	got := forecastProjectCompletion(rising, day("2026-03-29"))
	if got == nil {
		t.Fatal("每周 1 件、剩 6 件，应当能预测")
	}
	if got.WeeklyVelocity != 1 {
		t.Errorf("速度 = %v, want 1", got.WeeklyVelocity)
	}
	if got.CompletionDate != "2026-05-10" {
		t.Errorf("完成日 = %s, want 2026-05-10（剩余 6 件 × 7 天）", got.CompletionDate)
	}

	full := []ProjectProgressPoint{
		{Date: "2026-03-22", Scope: 5, Completed: 5},
		{Date: "2026-03-29", Scope: 5, Completed: 5},
	}
	if got := forecastProjectCompletion(full, day("2026-03-29")); got != nil {
		t.Errorf("已全部完成时不应预测，得到 %+v", got)
	}
}

// 老库的 7 类 category 要折到 4 类生命周期，否则自定义状态会被当成未知。
func TestNormalizeCategory(t *testing.T) {
	cases := map[string]string{
		"backlog": catUnstarted, "todo": catUnstarted,
		"in_progress": catStarted, "in_review": catStarted, "blocked": catStarted,
		"done": catDone, "cancelled": catClosed,
		"unstarted": catUnstarted, "started": catStarted, "closed": catClosed,
		"whatever": "",
	}
	for in, want := range cases {
		if got := normalizeCategory(in); got != want {
			t.Errorf("normalizeCategory(%q) = %q, want %q", in, got, want)
		}
	}
}

// 进度口径与官方 project.progress 一致：scope = 总数 - 已取消。
func TestNewProjectProgress(t *testing.T) {
	// total 10, terminal 4（3 完成 + 1 取消）
	p := newProjectProgress(10, 4, 3, 2)
	if p.Cancelled != 1 {
		t.Errorf("cancelled = %d, want 1", p.Cancelled)
	}
	if p.Scope != 9 {
		t.Errorf("scope = %d, want 9", p.Scope)
	}
	if p.Unstarted != 4 {
		t.Errorf("unstarted = %d, want 4（9-3-2）", p.Unstarted)
	}
	if p.Percent != 33 {
		t.Errorf("percent = %d, want 33（3*100/9 向下取整）", p.Percent)
	}
}

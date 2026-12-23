package store

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// COUNT(...) FILTER 的结果是 bigint。Postgres CASE WHEN 要求 boolean，
// 漏写 `> 0` 会得到 SQLSTATE 42804（成员页真实故障）。
func TestMembersListSQLCaseWhenIsBoolean(t *testing.T) {
	sql := (&Postgres{}).membersListSQL()
	bareCountThen := regexp.MustCompile(`(?i)WHEN\s+COUNT\([^;]+?\)\s+THEN`)
	if m := bareCountThen.FindString(sql); m != "" {
		t.Fatalf("CASE WHEN COUNT 必须写成 boolean（加 > 0），发现: %s", m)
	}
	for _, role := range []string{"owner", "admin", "member"} {
		needle := "WHEN COUNT(m.id) FILTER (WHERE m.role = '" + role + "') > 0 THEN"
		if !strings.Contains(sql, needle) {
			t.Fatalf("缺少 %s 席位的 boolean 比较", role)
		}
	}
}

// 成员任务只认创建人：本人 + 名下智能体。漏掉智能体这一支，智能体的产出就
// 不计入 owner，页面上会出现「Agent 运行 44 次、任务 0」的自相矛盾。
func TestMemberIssueScopeCoversOwnedAgents(t *testing.T) {
	got := memberIssueScope("$1::uuid")
	for _, needle := range []string{"i.creator_type = 'member'", "i.creator_type = 'agent'", "ag.owner_id = $1::uuid"} {
		if !strings.Contains(got, needle) {
			t.Fatalf("归属条件缺少 %q: %s", needle, got)
		}
	}
	// 成员列表改用 memberIssueOwner 做单次聚合，语义必须与 memberIssueScope 一致：
	// 本人创建归本人，智能体创建归 agent.owner_id。
	owner := memberIssueOwner
	for _, needle := range []string{"i.creator_type = 'member'", "i.creator_id", "i.creator_type = 'agent'", "ag.owner_id"} {
		if !strings.Contains(owner, needle) {
			t.Fatalf("memberIssueOwner 缺少 %q: %s", needle, owner)
		}
	}
	if !strings.Contains((&Postgres{}).membersListSQL(), "issue_by_owner") {
		t.Fatal("成员列表必须用 issue_by_owner 单次聚合，不能退回每用户一个子查询")
	}
}

// 成员列表与总览活跃成员都不能退回「每个用户一个相关子查询」：
// 那种写法让 issue 的扫描次数等于用户数，大规模工作区（数百人 / 上万事项）会放大到十秒级。
func TestMemberQueriesAggregateOnce(t *testing.T) {
	list := (&Postgres{}).membersListSQL()
	for _, needle := range []string{"WITH issue_by_owner", "run_by_owner", "GROUP BY 1"} {
		if !strings.Contains(list, needle) {
			t.Fatalf("成员列表缺少单次聚合结构 %q", needle)
		}
	}
	// 相关子查询的特征：FROM issue 的子查询里直接引用外层 u.id。
	if strings.Contains(list, "ag.owner_id = u.id") {
		t.Fatal("成员列表不应再有按 u.id 关联的相关子查询")
	}
}

// 有 issue_effective_status 时，done/cancelled 必须与函数语义等价（内置键 +
// 自定义 category），但不能在 issue 每一行上调函数，否则无法走索引。
// 老库没有这个函数时退回改造前的判定。startedExpr 本次保持现行函数写法。
func TestStatusPredicatesFollowEffectiveStatus(t *testing.T) {
	legacy := &Postgres{}
	if got := legacy.doneExpr("i"); got != "i.status = 'done'" {
		t.Fatalf("老库 doneExpr = %q", got)
	}
	if got := legacy.cancelledExpr("i"); got != "i.status = 'cancelled'" {
		t.Fatalf("老库 cancelledExpr = %q", got)
	}
	if got := legacy.openExpr("i"); got != "i.status NOT IN ('done', 'cancelled')" {
		t.Fatalf("老库 openExpr = %q", got)
	}
	if got := legacy.startedExpr("i"); got != "i.status IN ('in_progress', 'in_review', 'blocked')" {
		t.Fatalf("老库 startedExpr = %q", got)
	}

	modern := &Postgres{hasEffectiveStatus: true}
	done := modern.doneExpr("i")
	if strings.Contains(done, "issue_effective_status") {
		t.Fatalf("新版 doneExpr 不应再调用无法走索引的函数: %q", done)
	}
	for _, needle := range []string{
		"i.status = 'done'",
		"i.status NOT IN ('backlog','todo','in_progress','in_review','done','blocked','cancelled')",
		"(i.workspace_id, i.status) IN (SELECT s.workspace_id, s.key FROM issue_status s WHERE s.category = 'done')",
	} {
		if !strings.Contains(done, needle) {
			t.Fatalf("新版 doneExpr 缺少 %q: %s", needle, done)
		}
	}
	cancelled := modern.cancelledExpr("i")
	if strings.Contains(cancelled, "issue_effective_status") {
		t.Fatalf("新版 cancelledExpr 不应再调用无法走索引的函数: %q", cancelled)
	}
	for _, needle := range []string{
		"i.status = 'cancelled'",
		"i.status NOT IN ('backlog','todo','in_progress','in_review','done','blocked','cancelled')",
		"(i.workspace_id, i.status) IN (SELECT s.workspace_id, s.key FROM issue_status s WHERE s.category = 'closed')",
	} {
		if !strings.Contains(cancelled, needle) {
			t.Fatalf("新版 cancelledExpr 缺少 %q: %s", needle, cancelled)
		}
	}
	if got := modern.openExpr("i"); !strings.Contains(got, "issue_effective_status") ||
		!strings.Contains(got, "NOT IN ('done', 'cancelled')") {
		t.Fatalf("新版 openExpr = %q", got)
	}
	if got := modern.startedExpr("i"); !strings.Contains(got, "i.status IN ('in_progress', 'in_review', 'blocked')") ||
		!strings.Contains(got, "s.category IN ('started', 'in_progress', 'in_review', 'blocked')") ||
		strings.Contains(got, "issue_effective_status") {
		t.Fatalf("startedExpr 需同时覆盖内置进行中状态与 issue_status 的 started 类自定义状态，得到 %q", got)
	}
}

func TestPostgresMembersQuery(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL 未设置，跳过真实库查询")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	p, err := OpenPostgres(ctx, url, true)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer p.Close()
	list, err := p.Members(ctx, 30)
	if err != nil {
		t.Fatalf("Members: %v", err)
	}
	if list.ActiveWindowDays != 30 {
		t.Fatalf("window = %d, want 30", list.ActiveWindowDays)
	}
	if list.Items == nil {
		t.Fatal("Items 不应为 nil")
	}
}

// 真库上跑一次展开详情：确认新的归属条件在真实表结构（uuid 列、必有 priority / due_date）下不报错，
// 且合计自洽（任务 = 已完成 + 未完成）。
func TestPostgresMemberBoardQuery(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL 未设置，跳过真实库查询")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := OpenPostgres(ctx, url, true)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer p.Close()
	list, err := p.Members(ctx, 30)
	if err != nil {
		t.Fatalf("Members: %v", err)
	}
	target := ""
	for _, m := range list.Items {
		if m.IssueCreated > 0 {
			target = m.ID
			break
		}
	}
	if target == "" {
		t.Skip("窗口内没有成员任务，跳过详情查询")
	}
	board, err := p.MemberBoard(ctx, target, 30)
	if err != nil {
		t.Fatalf("MemberBoard(%s): %v", target, err)
	}
	// Total 是窗口内创建（流量）、Open 是此刻未办结（存量），分母不同不能相减；
	// 能自洽的是：执行者拆分之和等于已办结，逾期是未办结的子集，趋势按窗口天数补零。
	if got := board.DoneBy.Self + board.DoneBy.Other + board.DoneBy.Unassigned; got != board.Done {
		t.Fatalf("执行者拆分 %d ≠ 已办结 %d（本人 %d / 他人 %d / 未指派 %d）",
			got, board.Done, board.DoneBy.Self, board.DoneBy.Other, board.DoneBy.Unassigned)
	}
	if board.Overdue > board.Open {
		t.Fatalf("逾期 %d 超过未办结 %d", board.Overdue, board.Open)
	}
	if len(board.Daily) != 30 {
		t.Fatalf("趋势天数 = %d, want 30", len(board.Daily))
	}
}

func TestPostgresUsageByModelHasRunSeconds(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL 未设置，跳过真实库查询")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := OpenPostgres(ctx, url, true)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer p.Close()
	runtimeRows, err := p.runtimeByModel(ctx, 30)
	if err != nil {
		t.Fatalf("runtimeByModel: %v", err)
	}
	var maxSec int64
	for _, row := range runtimeRows {
		if row.RunSeconds > maxSec {
			maxSec = row.RunSeconds
		}
	}
	if len(runtimeRows) == 0 || maxSec == 0 {
		t.Fatalf("runtimeByModel 为空: n=%d max=%d", len(runtimeRows), maxSec)
	}
	report, err := p.Usage(ctx, 30, ReportFilter{})
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	maxSec = 0
	for _, row := range report.ByModel {
		if row.RunSeconds > maxSec {
			maxSec = row.RunSeconds
		}
	}
	if len(report.ByModel) == 0 || maxSec == 0 {
		t.Fatalf("by_model 运行时长仍为 0: n=%d max=%d runtime=%d", len(report.ByModel), maxSec, len(runtimeRows))
	}
}

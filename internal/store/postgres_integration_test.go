package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

// 用户 id 用真 UUID：MemberBoard 按 $1::uuid 查，text id 会直接报类型错。
const (
	uid1 = "11111111-1111-1111-1111-111111111111"
	uid2 = "22222222-2222-2222-2222-222222222222"
	uid3 = "33333333-3333-3333-3333-333333333333"
	uid4 = "44444444-4444-4444-4444-444444444444"
	// 智能体 id 在真库是 uuid，issue.creator_id / agent_task_queue.agent_id 都按 uuid 比。
	aid1 = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	// 运行时 id 同样是 uuid：详情按 $1::uuid 查，agent.runtime_id / atq.runtime_id 都是 uuid 列。
	rt1   = "11111111-2222-3333-4444-555555555555"
	ghost = "99999999-9999-9999-9999-999999999999"
)

// 真库集成测试。默认跳过；给了 TEST_DATABASE_URL（一个可随意写坏的库）才跑：
//
//	TEST_DATABASE_URL='postgres://control:control@127.0.0.1:15434/sqlcheck?sslmode=disable' \
//	  go test ./internal/store/ -run 'TestPostgresWindowAndMemberCriteria|TestPostgresRuntimeUsage' -v
//
// 它建最小的 Multica 表结构，验证窗口边界、成员活跃口径（总览与成员页一致）与运行口径；
// 同文件第二个测试覆盖运行时维度（hourly 用量 + 运行侧合并、未上报、runtime_id 解绑）。
func TestPostgresWindowAndMemberCriteria(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run the Postgres integration test")
	}
	ctx := context.Background()
	pg, err := OpenPostgres(ctx, dsn, false)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer pg.Close()

	resetMulticaSchema(t, ctx, pg)

	now := time.Now()
	// days=2：当前窗口 [昨天 0 点, 现在]，上一窗口 [前天 0 点, 昨天 0 点)。
	winStart := WindowSince(now, 2)
	prevStart := WindowSince(now, 4)
	inWindow := winStart.Add(2 * time.Hour)
	inPrev := prevStart.Add(2 * time.Hour)
	beforeAll := prevStart.Add(-72 * time.Hour)

	mustExec(t, ctx, pg, `INSERT INTO workspace VALUES ('ws1','主工作区','main',$1)`, beforeAll)
	mustExec(t, ctx, pg, `INSERT INTO squad (id, name, workspace_id) VALUES ('sq1', '小队一', 'ws1')`)
	mustExec(t, ctx, pg, `INSERT INTO project VALUES ('p1','看板','in_progress','ws1',$1)`, inWindow)
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO agent VALUES ('%s','助理','ws1','user',NULL,'%s','%s','local')`, aid1, rt1, uid3))
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO agent_runtime (id, workspace_id, name, custom_name, provider, runtime_mode, status, last_seen_at) VALUES ('%s','ws1','Cursor (dev)','Cursor (dev)','cursor','local','online',$1)`, rt1), inWindow)
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO "user" VALUES ('%s','张三','z@example.com',$1), ('%s','李四','l@example.com',$1), ('%s','王五','w@example.com',$1), ('%s','赵六','zhao@example.com',$1)`, uid1, uid2, uid3, uid4), beforeAll)
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO member VALUES ('m1','%s','ws1','owner'), ('m2','%s','ws1','admin'), ('m3','%s','ws1','member'), ('m4','%s','ws1','member')`, uid1, uid2, uid3, uid4))
	// 当前窗口：两个成功、一个失败、一个取消；上一窗口：一个成功。t1 没有用量记录。
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO agent_task_queue (id, agent_id, status, failure_reason, created_at, started_at, completed_at) VALUES
  ('t1','%s','completed',NULL,$1::timestamptz,$1::timestamptz,$2::timestamptz),
  ('t2','%s','completed',NULL,$3::timestamptz,$3::timestamptz,$4::timestamptz),
  ('t3','%s','failed','agent_error.context_overflow',$1::timestamptz,$1::timestamptz,$2::timestamptz),
  ('t4','%s','cancelled',NULL,$1::timestamptz,$1::timestamptz,$2::timestamptz)`, aid1, aid1, aid1, aid1), inWindow, inWindow.Add(10*time.Minute), inPrev, inPrev.Add(10*time.Minute))
	mustExec(t, ctx, pg, `UPDATE agent_task_queue SET squad_id='sq1' WHERE id='t1'`)
	mustExec(t, ctx, pg, `UPDATE agent_task_queue SET usage_squad_id='sq1' WHERE id='t3'`)
	mustExec(t, ctx, pg, `INSERT INTO task_usage VALUES ('t3','cursor','claude',100,10,0,0,0,$1)`, inWindow)
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO task_usage_hourly
  (bucket_hour, runtime_id, provider, model, workspace_id, agent_id, project_id, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost_usd_ticks, uncosted_input_tokens, uncosted_output_tokens, uncosted_cache_read_tokens, uncosted_cache_write_tokens, task_count) VALUES
  ($1,'%s','cursor','claude-4','ws1','%s','p1',1000000,100000,0,0,500000000,0,0,0,0,1),
  ($2,'%s','cursor','claude-4','ws1','%s','p1',500000,50000,0,0,250000000,0,0,0,0,1)`, rt1, aid1, rt1, aid1), inWindow, inPrev)
	// u1 窗口内建了 Issue；u2 的 Issue 早就建好、窗口内才办结；u3 名下智能体窗口内有运行；
	// i3 是 u3 名下智能体 a1 建的任务（应计入 u3），i4 的创建智能体已不存在（不计入任何人）。
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO issue (id, workspace_id, creator_type, creator_id, project_id, status, created_at, updated_at) VALUES
  ('i1','ws1','member','%s','p1','todo',$1,$1),
  ('i2','ws1','member','%s','p1','done',$2,$1),
  ('i3','ws1','agent','%s','p1','done',$1,$1),
  ('i4','ws1','agent','%s','p1','done',$1,$1)`, uid1, uid2, aid1, ghost), inWindow, beforeAll)

	// 反馈：按受理状态筛出来的 id 交给查询过滤（include / exclude），不在内存里截断
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO feedback VALUES
  ('f1','%s','ws1','第一条',NULL,$1),
  ('f2','%s','ws1','第二条',NULL,$1),
  ('f3','%s','ws1','第三条',NULL,$1)`, uid1, uid1, uid1), inWindow)
	all, err := pg.Feedback(ctx, FeedbackQuery{Limit: 15})
	if err != nil {
		t.Fatalf("feedback all: %v", err)
	}
	if all.Total != 3 || len(all.Items) != 3 {
		t.Fatalf("feedback all = %d/%d, want 3", all.Total, len(all.Items))
	}
	only, err := pg.Feedback(ctx, FeedbackQuery{Limit: 15, IncludeIDs: []string{"f2"}})
	if err != nil {
		t.Fatalf("feedback include: %v", err)
	}
	if only.Total != 1 || len(only.Items) != 1 || only.Items[0].ID != "f2" {
		t.Fatalf("feedback include = %+v", only.Items)
	}
	rest, err := pg.Feedback(ctx, FeedbackQuery{Limit: 15, ExcludeIDs: []string{"f2"}})
	if err != nil {
		t.Fatalf("feedback exclude: %v", err)
	}
	if rest.Total != 2 {
		t.Fatalf("feedback exclude total = %d, want 2", rest.Total)
	}
	searched, err := pg.Feedback(ctx, FeedbackQuery{Limit: 15, Q: "第二"})
	if err != nil {
		t.Fatalf("feedback search: %v", err)
	}
	if searched.Total != 1 || searched.Items[0].ID != "f2" {
		t.Fatalf("feedback search = %+v", searched.Items)
	}

	ov, err := pg.Overview(ctx, 2)
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	if ov.Workspaces.Total != 1 || ov.Workspaces.Active != 1 {
		t.Fatalf("workspaces = %+v", ov.Workspaces)
	}
	if ov.Agents.Total != 1 || ov.Agents.Active != 1 {
		t.Fatalf("agents = %+v", ov.Agents)
	}
	// u1(创建) + u2(办结) + u3(名下运行)，u4 不算。
	if ov.Members.Total != 4 || ov.Members.Active != 3 {
		t.Fatalf("members = %+v, want total 4 active 3", ov.Members)
	}

	list, err := pg.Members(ctx, 2)
	if err != nil {
		t.Fatalf("members: %v", err)
	}
	if list.Active != ov.Members.Active {
		t.Fatalf("总览成员活跃 %d 与成员页 %d 口径不一致", ov.Members.Active, list.Active)
	}
	// 名下智能体创建的任务要计入 owner；创建智能体已删除的任务谁的账都不进。
	byID := map[string]MemberRow{}
	for _, m := range list.Items {
		byID[m.ID] = m
	}
	if m := byID[uid3]; m.IssueCreated != 1 || m.IssueDone != 1 {
		t.Fatalf("u3 名下智能体创建的任务未计入: created=%d done=%d", m.IssueCreated, m.IssueDone)
	}
	// 合计只该有 u1 的 i1 + u3 的 i3，i4 的创建智能体查不到 owner，谁的账都不进。
	if list.IssueCreated != 2 {
		t.Fatalf("窗口内创建任务合计 = %d, want 2", list.IssueCreated)
	}
	if m := byID[uid4]; m.IssueCreated != 0 || m.IssueDone != 0 {
		t.Fatalf("u4 不应有任务: created=%d done=%d", m.IssueCreated, m.IssueDone)
	}

	report, err := pg.Usage(ctx, 2, ReportFilter{})
	if err != nil {
		t.Fatalf("usage: %v", err)
	}
	if len(report.Daily) != 2 {
		t.Fatalf("daily = %d, want 2", len(report.Daily))
	}
	if report.Totals.TotalTokens != 1_100_000 {
		t.Fatalf("window tokens = %d, want 1100000", report.Totals.TotalTokens)
	}
	if report.Previous == nil || report.Previous.TotalTokens != 550_000 {
		t.Fatalf("previous window tokens = %+v, want 550000", report.Previous)
	}
	// 当前窗口三个已结束运行（completed + failed + cancelled），上一窗口一个；
	// t1 与 t4 没有用量记录。
	if report.Totals.Tasks != 3 || report.Totals.FailedTasks != 1 || report.Totals.CancelledTasks != 1 {
		t.Fatalf("window tasks = %+v", report.Totals)
	}
	if report.Previous.Tasks != 1 {
		t.Fatalf("previous tasks = %+v", report.Previous)
	}
	if report.Totals.TasksWithoutUsage != 2 {
		t.Fatalf("tasks without usage = %d, want 2", report.Totals.TasksWithoutUsage)
	}
	if len(report.SquadMembers) != 1 {
		t.Fatalf("squad members = %+v", report.SquadMembers)
	}
	member := report.SquadMembers[0]
	if member.SquadID != "sq1" || member.AgentID != aid1 || member.AgentName != "助理" || member.Workspace != "主工作区" ||
		member.TotalTokens != 110 || member.Tasks != 2 || member.FailedTasks != 1 || member.CancelledTasks != 0 ||
		member.TasksWithoutUsage != 1 || member.RunSeconds != 1200 {
		t.Fatalf("squad member = %+v", member)
	}
	if report.Runtime.Total != 1 || report.Runtime.Online != 1 {
		t.Fatalf("runtime fleet = %+v", report.Runtime)
	}
	if len(report.ByWorkspace) == 0 || len(report.ByModel) == 0 || len(report.ByTask) == 0 {
		t.Fatalf("grouping tables empty: ws=%d model=%d task=%d", len(report.ByWorkspace), len(report.ByModel), len(report.ByTask))
	}
	// 成员面板：创建按窗口、办结按窗口内完成（不限创建时间）、未办结是当前存量。
	// u1 只建了一张 todo；u2 的旧任务在窗口内办结；u3 的任务由名下智能体创建并在窗口内办结。
	boards := map[string]MemberBoard{}
	for name, id := range map[string]string{"u1": uid1, "u2": uid2, "u3": uid3} {
		board, err := pg.MemberBoard(ctx, id, 2)
		if err != nil {
			t.Fatalf("member board %s: %v", name, err)
		}
		boards[name] = board
	}
	if b := boards["u1"]; b.Total != 1 || b.Done != 0 || b.Open != 1 {
		t.Fatalf("u1 board = %+v, want total 1 done 0 open 1", b)
	}
	if b := boards["u2"]; b.Total != 0 || b.Done != 1 || b.Open != 0 {
		t.Fatalf("u2 board = %+v, want total 0 done 1 open 0", b)
	}
	if b := boards["u3"]; b.Total != 1 || b.Done != 1 || b.Open != 0 || b.DoneBy.Unassigned != 1 {
		t.Fatalf("u3 board = %+v", b)
	}

	// 任务（issue）与运行分开数：全部工作区 4 张任务，窗口内新建 3 张。
	if report.Issues.Total != 4 || report.Issues.Created != 3 {
		t.Fatalf("issue totals = %+v, want total 4 created 3", report.Issues)
	}

	list2, err := pg.Workspaces(ctx, 2)
	if err != nil {
		t.Fatalf("workspaces: %v", err)
	}
	if len(list2) != 1 || list2[0].IssueCount != 4 || list2[0].RecentIssues != 3 || list2[0].RecentRuns != 3 {
		t.Fatalf("workspace row = %+v", list2)
	}

	// 错误报表：取消不算错误，失败率分母只有完成 + 失败（2 次）。
	errs, err := pg.Errors(ctx, 2, ReportFilter{})
	if err != nil {
		t.Fatalf("errors: %v", err)
	}
	if errs.Totals.Failed != 1 || errs.Totals.Total != 2 {
		t.Fatalf("error totals = %+v, want 1/2", errs.Totals)
	}
	if len(errs.Classes) != 1 || errs.Classes[0].Name != "agent" {
		t.Fatalf("error classes = %+v, want agent", errs.Classes)
	}
	if len(errs.ByAgent) != 1 || errs.ByAgent[0].AgentName != "助理" || errs.ByAgent[0].Failed != 1 {
		t.Fatalf("error agents = %+v", errs.ByAgent)
	}
	if len(errs.BySquad) != 1 || errs.BySquad[0].SquadID != "sq1" || errs.BySquad[0].SquadName != "小队一" ||
		errs.BySquad[0].Workspace != "主工作区" || errs.BySquad[0].Failed != 1 || errs.BySquad[0].Total != 2 ||
		errs.BySquad[0].Classes["agent"] != 1 {
		t.Fatalf("error squads = %+v", errs.BySquad)
	}
}

// 运行记录：任务列表、逐次运行计价、未计价模型与触发说明。
func TestPostgresRuns(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run the Postgres integration test")
	}
	ctx := context.Background()
	pg, err := OpenPostgres(ctx, dsn, false)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer pg.Close()
	resetMulticaSchema(t, ctx, pg)

	start := WindowSince(time.Now(), 2).Add(2 * time.Hour)
	mustExec(t, ctx, pg, `INSERT INTO workspace (id, name, slug, created_at, issue_prefix) VALUES ('ws1','主工作区','main',$1,'OPS')`, start.Add(-time.Hour))
	mustExec(t, ctx, pg, `INSERT INTO project VALUES ('p1','看板','in_progress','ws1',$1)`, start)
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO agent VALUES ('%s','助理','ws1','user',NULL,NULL,'%s','local')`, aid1, uid3))
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO issue (id, workspace_id, creator_type, creator_id, project_id, status, title, number, created_at, updated_at) VALUES ('i-run','ws1','member','%s','p1','in_progress','核对本期报表',506,$1,$1)`, uid1), start.Add(-time.Hour))
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO agent_task_queue (id, agent_id, issue_id, status, failure_reason, created_at, started_at, completed_at, trigger_summary, trigger_evidence_kind) VALUES
  ('r1','%s','i-run','completed',NULL,$1,$1,$2,'**补充** 核对口径','comment'),
  ('r2','%s','i-run','failed','agent_error.context_overflow',$3,$3,$4,'','issue_assignment')`, aid1, aid1),
		start, start.Add(10*time.Minute), start.Add(20*time.Minute), start.Add(25*time.Minute))
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO issue (id, workspace_id, creator_type, creator_id, project_id, status, title, number, created_at, updated_at) VALUES ('i-clean','ws1','member','%s','p1','in_progress','生成周报',507,$1,$1)`, uid1), start.Add(-time.Hour))
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO agent_task_queue (id, agent_id, issue_id, status, failure_reason, created_at, started_at, completed_at, trigger_summary, trigger_evidence_kind) VALUES ('r3','%s','i-clean','completed',NULL,$1,$1,$2,'','issue_assignment')`, aid1), start.Add(5*time.Minute), start.Add(7*time.Minute))
	mustExec(t, ctx, pg, `INSERT INTO task_usage (task_id, provider, model, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost_usd_ticks, created_at) VALUES
  ('r1','cursor','auto',1000000,100000,500000,0,NULL,$1),
  ('r2','acme','unknown',100,10,0,0,NULL,$2)`, start, start.Add(20*time.Minute))

	list, err := pg.Runs(ctx, 2)
	if err != nil {
		t.Fatalf("runs: %v", err)
	}
	if len(list.Items) != 2 {
		t.Fatalf("runs = %+v", list)
	}
	if list.Total != 2 || list.Summary.Runs != 3 || list.Summary.Failed != 1 || list.Summary.Cancelled != 0 ||
		list.Summary.RunSeconds != 1020 || list.Summary.CleanTasks != 1 {
		t.Fatalf("runs summary = total:%d %+v", list.Total, list.Summary)
	}
	if list.Items[1].IssueID != "i-clean" || list.Items[1].Runs != 1 || list.Items[1].Failed != 0 {
		t.Fatalf("clean run item = %+v", list.Items[1])
	}
	item := list.Items[0]
	if item.IssueID != "i-run" || item.Identifier != "OPS-506" || item.Title != "核对本期报表" ||
		item.Workspace != "主工作区" || item.Project != "看板" || item.Agent != "助理" ||
		item.Runs != 2 || item.Failed != 1 || item.RunSeconds != 900 {
		t.Fatalf("run item = %+v", item)
	}

	detail, err := pg.RunDetail(ctx, "i-run", 2)
	if err != nil {
		t.Fatalf("run detail: %v", err)
	}
	if detail.Identifier != "OPS-506" || len(detail.Runs) != 2 || detail.Totals.Runs != 2 || detail.Totals.Failed != 1 {
		t.Fatalf("run detail = %+v", detail)
	}
	if detail.Totals.RunSeconds != 900 || detail.Totals.ElapsedSeconds != 1500 || detail.Totals.TotalTokens != 1_600_110 {
		t.Fatalf("run totals = %+v", detail.Totals)
	}
	byID := map[string]TaskRun{}
	for _, run := range detail.Runs {
		byID[run.RunID] = run
	}
	r1 := byID["r1"]
	if !r1.HasUsage || len(r1.Models) != 1 || r1.Trigger != "补充 核对口径" {
		t.Fatalf("r1 = %+v", r1)
	}
	if diff := r1.CostUSD - (1.25 + 0.6 + 0.125); diff > 1e-6 || diff < -1e-6 {
		t.Fatalf("r1 cost = %v", r1.CostUSD)
	}
	if r1.CacheHitRate != 33 {
		t.Fatalf("r1 cache hit rate = %v, want 33", r1.CacheHitRate)
	}
	if diff := r1.CacheSavingsUSD - 0.5; diff > 1e-6 || diff < -1e-6 {
		t.Fatalf("r1 cache savings = %v, want 0.5", r1.CacheSavingsUSD)
	}
	r2 := byID["r2"]
	if r2.Trigger != "首次运行" || len(r2.Unpriced) != 1 || r2.Unpriced[0] != "acme/unknown" {
		t.Fatalf("r2 = %+v", r2)
	}
	if len(detail.Totals.Unpriced) != 1 || detail.Totals.Unpriced[0] != "acme/unknown" {
		t.Fatalf("unpriced = %+v", detail.Totals.Unpriced)
	}
	if _, err := pg.RunDetail(ctx, "missing", 2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing run detail err = %v", err)
	}
}

func mustExec(t *testing.T, ctx context.Context, pg *Postgres, sql string, args ...any) {
	t.Helper()
	if _, err := pg.pool.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("exec failed: %v\n%s", err, sql)
	}
}

// testMulticaSchema 是测试用的最小 Multica 结构。列要覆盖 store 里现有查询的分支：
// 缺列会让查询静默回退到 *_raw（甚至直接失败），测到的就不是真实路径。
const testMulticaSchema = `
DROP TABLE IF EXISTS task_usage_hourly, task_usage, agent_task_queue, agent_runtime, runtime_rate_limit, client_usage_daily, agent_to_label, issue_label, agent, issue, member, project, workspace, squad, "user", feedback, service_account CASCADE;
CREATE TABLE workspace (id text PRIMARY KEY, name text, slug text, created_at timestamptz, issue_prefix text DEFAULT '');
CREATE TABLE squad (id text PRIMARY KEY, name text, workspace_id text, leader_id uuid);
CREATE TABLE project (id text PRIMARY KEY, title text, status text, workspace_id text, updated_at timestamptz);
CREATE TABLE agent (id uuid PRIMARY KEY, name text, workspace_id text, kind text, archived_at timestamptz, runtime_id uuid, owner_id uuid, runtime_mode text, diy_name text);
CREATE TABLE agent_runtime (
  id uuid PRIMARY KEY, workspace_id text, name text, custom_name text,
  provider text, runtime_mode text, status text, device_info text,
  metadata jsonb, owner_id uuid, visibility text, daemon_id text,
  last_seen_at timestamptz, created_at timestamptz,
  profile_id uuid, custom_diy_name text, shared_with uuid[] DEFAULT '{}', max_concurrent_tasks integer
);
CREATE TABLE agent_task_queue (
  id text PRIMARY KEY, agent_id uuid, issue_id text, runtime_id uuid,
  status text, failure_reason text, accountable_user_id uuid,
  trigger_summary text, trigger_evidence_kind text,
  squad_id text, usage_squad_id text,
  created_at timestamptz, started_at timestamptz, completed_at timestamptz
);
CREATE TABLE task_usage (task_id text, provider text, model text, input_tokens bigint, output_tokens bigint, cache_read_tokens bigint, cache_write_tokens bigint, cost_usd_ticks bigint, created_at timestamptz);
CREATE TABLE task_usage_hourly (
  bucket_hour timestamptz, runtime_id uuid, provider text, model text,
  workspace_id text, agent_id uuid, project_id text,
  input_tokens bigint, output_tokens bigint, cache_read_tokens bigint, cache_write_tokens bigint,
  cost_usd_ticks bigint,
  uncosted_input_tokens bigint, uncosted_output_tokens bigint,
  uncosted_cache_read_tokens bigint, uncosted_cache_write_tokens bigint,
  task_count bigint
);
CREATE TABLE issue (id text PRIMARY KEY, workspace_id text, creator_type text, creator_id uuid, project_id text, status text, title text, number int, priority text, assignee_type text, assignee_id uuid, due_date date, created_at timestamptz, updated_at timestamptz);
CREATE TABLE member (id text PRIMARY KEY, user_id uuid, workspace_id text, role text);
CREATE TABLE "user" (id uuid PRIMARY KEY, name text, email text, created_at timestamptz, chinese_name text, oa_account text);
CREATE TABLE feedback (id text PRIMARY KEY, user_id uuid, workspace_id text, message text, metadata jsonb, created_at timestamptz);
CREATE TABLE service_account (id uuid PRIMARY KEY, user_id uuid);
CREATE TABLE issue_label (id text PRIMARY KEY, name text, resource_type text, workspace_id text);
CREATE TABLE agent_to_label (agent_id uuid, label_id text);
CREATE TABLE runtime_rate_limit (
  runtime_id uuid PRIMARY KEY, workspace_id text, snapshot jsonb,
  observed_at timestamptz, updated_at timestamptz
);
CREATE TABLE client_usage_daily (
  user_id uuid, client_type text, install_id uuid, activity_date date, workspace_id uuid,
  client_version text, os text, first_active_at timestamptz, last_active_at timestamptz,
  runtime_probed_at timestamptz, probe_result text, runtime_count integer, provider_summary jsonb,
  online_count integer, offline_count integer, created_at timestamptz, updated_at timestamptz
);
`

func resetMulticaSchema(t *testing.T, ctx context.Context, pg *Postgres) {
	t.Helper()
	mustExec(t, ctx, pg, testMulticaSchema)
}

// 运行时维度：用量来自 task_usage_hourly、运行来自 agent_task_queue，按 runtime_id 合并；
// runtime_id 被解绑（NULL）的历史任务归到「已删除的运行时」，未上报用量按维度统计。
func TestPostgresRuntimeUsage(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run the Postgres integration test")
	}
	ctx := context.Background()
	pg, err := OpenPostgres(ctx, dsn, false)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer pg.Close()
	resetMulticaSchema(t, ctx, pg)

	// 运行时 id 必须是 uuid：详情按 $1::uuid 查。agent id 同理。
	const (
		rtA = "aaaaaaaa-0000-0000-0000-00000000000a"
		rtB = "bbbbbbbb-0000-0000-0000-00000000000b"
		rtC = "cccccccc-0000-0000-0000-00000000000c"
		agA = "a0000000-0000-0000-0000-00000000000a"
		agB = "b0000000-0000-0000-0000-00000000000b"
		agC = "c0000000-0000-0000-0000-00000000000c"
	)

	now := time.Now()
	winStart := WindowSince(now, 2)
	prevStart := WindowSince(now, 4)
	inWindow := winStart.Add(2 * time.Hour)
	inPrev := prevStart.Add(2 * time.Hour)
	old := prevStart.Add(-72 * time.Hour)

	mustExec(t, ctx, pg, `INSERT INTO workspace VALUES ('ws1','主工作区','main',$1), ('ws2','副工作区','sub',$1)`, old)
	mustExec(t, ctx, pg, `INSERT INTO project VALUES ('p1','看板','in_progress','ws1',$1)`, inWindow)
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO "user" VALUES ('%s','张三','z@example.com',$1)`, uid1), old)
	// r1 在线且最后心跳最新；r3 在线但更早；r2 离线。排序按「在线优先、心跳倒序」。
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO agent_runtime (id, workspace_id, name, custom_name, provider, runtime_mode, status, last_seen_at, created_at) VALUES
  ('%s','ws1','Cursor (dev)','','cursor','local','online',$1,$3),
  ('%s','ws1','Cursor (old)','','cursor','local','offline',$2,$3),
  ('%s','ws2','Cloud','','cloud','cloud','online',$4,$3)`, rtA, rtB, rtC), inWindow.Add(time.Hour), old, old, inWindow)
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO agent (id, name, workspace_id, kind, runtime_id, owner_id, runtime_mode) VALUES
  ('%s','助理','ws1','user','%s','%s','local'),
  ('%s','审查员','ws1','user','%s','%s','local'),
  ('%s','公共助理','ws2','user','%s',NULL,'cloud')`, agA, rtA, uid1, agB, rtB, uid1, agC, rtC))
	mustExec(t, ctx, pg, `INSERT INTO issue (id, workspace_id, project_id, status, created_at, updated_at) VALUES ('i1','ws1','p1','done',$1,$1)`, inWindow)
	// 窗口内 6 次运行（t1..t6），t7 在上一窗口；t1/t2 挂在 p1 上。
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO agent_task_queue (id, agent_id, issue_id, runtime_id, status, created_at, started_at, completed_at) VALUES
  ('t1','%s','i1','%s','completed',$1,$1,$2),
  ('t2','%s','i1','%s','failed',$1,$1,$2),
  ('t3','%s',NULL,'%s','cancelled',$1,$1,$2),
  ('t4','%s',NULL,'%s','completed',$1,$1,$2),
  ('t5','%s',NULL,NULL,'completed',$1,$1,$2),
  ('t6','%s',NULL,'%s','completed',$1,$1,$2),
  ('t7','%s',NULL,'%s','completed',$3,$3,$4)`,
		agA, rtA, agA, rtA, agA, rtA, agB, rtB, agA, agC, rtC, agA, rtA),
		inWindow, inWindow.Add(10*time.Minute), inPrev, inPrev.Add(10*time.Minute))
	// t1/t4/t6 有小时用量；t2/t3/t5 没有 → 未上报。t7 只进热力图，不进窗口。
	mustExec(t, ctx, pg, fmt.Sprintf(`INSERT INTO task_usage_hourly
  (bucket_hour, runtime_id, provider, model, workspace_id, agent_id, project_id, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost_usd_ticks, uncosted_input_tokens, uncosted_output_tokens, uncosted_cache_read_tokens, uncosted_cache_write_tokens, task_count) VALUES
  ($1,'%s','cursor','claude-sonnet-4-6','ws1','%s','p1',1000000,100000,0,0,500000000,0,0,0,0,1),
  ($1,'%s','cursor','claude-sonnet-4-6','ws1','%s',NULL,200000,20000,0,0,100000000,0,0,0,0,1),
  ($1,'%s','cloud','gemini-3-flash','ws2','%s',NULL,300000,0,0,0,0,0,0,0,0,1),
  ($2,'%s','cursor','claude-sonnet-4-6','ws1','%s','p1',400000,40000,0,0,200000000,0,0,0,0,1)`,
		rtA, agA, rtB, agB, rtC, agC, rtA, agA), inWindow, inPrev)
	// 真实库里 task_usage 是源表、hourly 是它的汇总；未上报用量按源表判断，所以两张表都要有。
	mustExec(t, ctx, pg, `INSERT INTO task_usage (task_id, provider, model, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost_usd_ticks, created_at) VALUES
  ('t1','cursor','claude-sonnet-4-6',1000000,100000,0,0,500000000,$1),
  ('t4','cursor','claude-sonnet-4-6',200000,20000,0,0,100000000,$1),
  ('t6','cloud','gemini-3-flash',300000,0,0,0,0,$1),
  ('t7','cursor','claude-sonnet-4-6',400000,40000,0,0,200000000,$2)`, inWindow, inPrev)

	report, err := pg.Usage(ctx, 2, ReportFilter{})
	if err != nil {
		t.Fatalf("usage: %v", err)
	}
	// 窗口内 6 次运行：1 失败、1 取消、3 次没上报用量（t2/t3/t5）。
	if report.Totals.Tasks != 6 || report.Totals.FailedTasks != 1 || report.Totals.CancelledTasks != 1 {
		t.Fatalf("totals = %+v, want tasks 6 failed 1 cancelled 1", report.Totals)
	}
	if report.Totals.TasksWithoutUsage != 3 {
		t.Fatalf("tasks without usage = %d, want 3", report.Totals.TasksWithoutUsage)
	}
	if report.Totals.TotalTokens != 1_620_000 {
		t.Fatalf("window tokens = %d, want 1620000", report.Totals.TotalTokens)
	}

	byRuntime := map[string]NamedUsage{}
	for _, r := range report.ByRuntime {
		byRuntime[r.ID] = r
	}
	if len(byRuntime) != 4 {
		t.Fatalf("by_runtime = %d rows, want 4（r1/r2/r3 + 已删除）: %+v", len(byRuntime), byRuntime)
	}
	if r := byRuntime[rtA]; r.Tasks != 3 || r.TasksWithoutUsage != 2 || r.TotalTokens != 1_100_000 || r.FailedTasks != 1 || r.CancelledTasks != 1 {
		t.Fatalf("runtime r1 = %+v", r)
	}
	if r := byRuntime[rtB]; r.Tasks != 1 || r.TotalTokens != 220_000 || r.TasksWithoutUsage != 0 {
		t.Fatalf("runtime r2 = %+v", r)
	}
	if r := byRuntime[rtC]; r.Tasks != 1 || r.TotalTokens != 300_000 {
		t.Fatalf("runtime r3 = %+v", r)
	}
	// t5 的 runtime_id 被解绑：运行照样计数，但归到工作区的「已删除的运行时」。
	if r := byRuntime["deleted:ws1"]; r.Tasks != 1 || r.TasksWithoutUsage != 1 || r.TotalTokens != 0 {
		t.Fatalf("deleted runtime bucket = %+v", r)
	}

	byAgent := map[string]NamedUsage{}
	for _, r := range report.ByAgent {
		byAgent[r.ID] = r
	}
	if r := byAgent[agA]; r.Tasks != 4 || r.TasksWithoutUsage != 3 {
		t.Fatalf("agent a1 = %+v, want tasks 4 without 3", r)
	}
	if r := byAgent[agB]; r.Tasks != 1 || r.TasksWithoutUsage != 0 {
		t.Fatalf("agent a2 = %+v", r)
	}

	// 无 owner 的智能体（a3）不进成员维度：合计 5 次，仍然只有一条成员。
	if len(report.ByUser) != 1 || report.ByUser[0].Tasks != 5 || report.ByUser[0].TasksWithoutUsage != 3 {
		t.Fatalf("by_user = %+v, want one row tasks 5 without 3", report.ByUser)
	}
	byWorkspace := map[string]NamedUsage{}
	for _, r := range report.ByWorkspace {
		byWorkspace[r.ID] = r
	}
	if r := byWorkspace["ws1"]; r.Tasks != 5 || r.TasksWithoutUsage != 3 {
		t.Fatalf("workspace ws1 = %+v", r)
	}
	if r := byWorkspace["ws2"]; r.Tasks != 1 || r.TasksWithoutUsage != 0 {
		t.Fatalf("workspace ws2 = %+v", r)
	}
	byProject := map[string]NamedUsage{}
	for _, r := range report.ByProject {
		byProject[r.ID] = r
	}
	if r := byProject["p1"]; r.Tasks != 2 || r.TasksWithoutUsage != 1 {
		t.Fatalf("project p1 = %+v", r)
	}
	if r := byProject["(none)"]; r.Tasks != 4 || r.TasksWithoutUsage != 2 {
		t.Fatalf("no-project bucket = %+v", r)
	}

	list, err := pg.Runtimes(ctx, 2)
	if err != nil {
		t.Fatalf("runtimes: %v", err)
	}
	if len(list.Items) != 3 || list.Summary.Total != 3 || list.Summary.Online != 2 || list.Summary.Active != 3 {
		t.Fatalf("runtime list summary = %+v items=%d", list.Summary, len(list.Items))
	}
	// 在线优先 + 心跳倒序：r1 在最前，离线的 r2 在最后。
	if list.Items[0].ID != rtA || list.Items[2].ID != rtB {
		t.Fatalf("runtime order = %s..%s, want r1..r2", list.Items[0].ID, list.Items[2].ID)
	}
	if first := list.Items[0]; first.Tasks != 3 || first.FailedTasks != 1 || first.TasksWithoutUsage != 2 || first.TotalTokens != 1_100_000 || first.AgentCount != 1 {
		t.Fatalf("runtime row r1 = %+v", first)
	}

	detail, err := pg.RuntimeDetail(ctx, rtA, 2)
	if err != nil {
		t.Fatalf("runtime detail: %v", err)
	}
	if len(detail.Daily) != 2 {
		t.Fatalf("detail daily = %d rows, want 2", len(detail.Daily))
	}
	if detail.Tasks != 3 || detail.TasksWithoutUsage != 2 || detail.TotalTokens != 1_100_000 || detail.FailedTasks != 1 {
		t.Fatalf("detail totals = %+v", detail.RuntimeRow)
	}
	if len(detail.ByAgent) != 1 || detail.ByAgent[0].ID != agA || detail.ByAgent[0].TotalTokens != 1_100_000 {
		t.Fatalf("detail by agent = %+v", detail.ByAgent)
	}
	if len(detail.ByModel) != 1 || detail.ByModel[0].TotalTokens != 1_100_000 {
		t.Fatalf("detail by model = %+v", detail.ByModel)
	}
	// 热力图取 26 周：窗口 1 天 + 上一窗口 1 天，共 2 格。
	if len(detail.Heatmap) != 2 {
		t.Fatalf("heatmap = %d cells, want 2（窗口内 1 天 + 上一窗口 1 天）", len(detail.Heatmap))
	}
	if _, err := pg.RuntimeDetail(ctx, "99999999-9999-9999-9999-999999999999", 2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing runtime err = %v, want ErrNotFound", err)
	}
}

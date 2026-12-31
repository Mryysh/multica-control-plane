package store

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestPostgresReportFilters(t *testing.T) {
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
	winStart := WindowSince(now, 2)
	prevStart := WindowSince(now, 4)
	inWindow := winStart.Add(2 * time.Hour)
	inPrev := prevStart.Add(2 * time.Hour)
	beforeAll := prevStart.Add(-72 * time.Hour)

	const (
		aidB = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	)
	mustExec(t, ctx, pg, `INSERT INTO workspace VALUES ('ws1','主工作区','main',$1)`, beforeAll)
	mustExec(t, ctx, pg, `INSERT INTO project VALUES ('p1','项目一','in_progress','ws1',$1), ('p2','项目二','in_progress','ws1',$1)`, inWindow)
	mustExec(t, ctx, pg, `INSERT INTO squad (id, name, workspace_id) VALUES ('sq1','小队一','ws1'), ('sq2','小队二','ws1')`)
	mustExec(t, ctx, pg, `INSERT INTO "user" VALUES ('11111111-1111-1111-1111-111111111111','张三','z@example.com',$1), ('22222222-2222-2222-2222-222222222222','李四','l@example.com',$1)`, beforeAll)
	mustExec(t, ctx, pg, `INSERT INTO agent (id, name, workspace_id, kind, runtime_id, owner_id, runtime_mode) VALUES
  ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa','助理','ws1','user','11111111-2222-3333-4444-555555555555','11111111-1111-1111-1111-111111111111','local'),
  ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb','审查员','ws1','user','11111111-2222-3333-4444-555555555555','22222222-2222-2222-2222-222222222222','local')`)
	mustExec(t, ctx, pg, `INSERT INTO agent_runtime (id, workspace_id, name, custom_name, provider, runtime_mode, status, last_seen_at) VALUES ('11111111-2222-3333-4444-555555555555','ws1','Cursor (dev)','Cursor (dev)','cursor','local','online',$1)`, inWindow)
	mustExec(t, ctx, pg, `INSERT INTO issue (id, workspace_id, creator_type, creator_id, project_id, status, title, number, created_at, updated_at) VALUES
  ('i1','ws1','member','11111111-1111-1111-1111-111111111111','p1','todo','项目一任务',701,$1,$1),
  ('i2','ws1','member','11111111-1111-1111-1111-111111111111','p2','done','项目二任务',702,$1,$1),
  ('i4','ws1','member','22222222-2222-2222-2222-222222222222','p2','todo','项目二任务二',704,$1,$1)`, inWindow)
	mustExec(t, ctx, pg, `INSERT INTO agent_task_queue (id, agent_id, issue_id, runtime_id, status, failure_reason, squad_id, usage_squad_id, created_at, started_at, completed_at) VALUES
  ('t1','aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa','i1','11111111-2222-3333-4444-555555555555','completed',NULL,NULL,'sq1',$1,$1,$2),
  ('t2','aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa','i2','11111111-2222-3333-4444-555555555555','failed','agent_error.context_overflow',NULL,NULL,$1,$1,$2),
  ('t3','bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb','i4','11111111-2222-3333-4444-555555555555','completed',NULL,'sq2',NULL,$1,$1,$2),
  ('t5','bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb','i4','11111111-2222-3333-4444-555555555555','completed',NULL,'sq2',NULL,$1,$1,$2),
  ('t4','aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa','i1','11111111-2222-3333-4444-555555555555','completed',NULL,'sq1',NULL,$3,$3,$4)`,
		inWindow, inWindow.Add(10*time.Minute), inPrev, inPrev.Add(10*time.Minute))
	mustExec(t, ctx, pg, `INSERT INTO task_usage (task_id, provider, model, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost_usd_ticks, created_at) VALUES
  ('t1','cursor','claude',100,10,0,0,0,$1),
  ('t2','cursor','claude',50,0,0,0,0,$1),
  ('t3','cursor','claude',30,0,0,0,0,$1),
  ('t4','cursor','claude',20,0,0,0,0,$2)`, inWindow, inPrev)

	opts, err := pg.FilterOptions(ctx)
	if err != nil {
		t.Fatalf("filter options: %v", err)
	}
	if len(opts.Projects) != 2 || opts.Projects[0].ID != "p1" || opts.Projects[1].ID != "p2" ||
		opts.Projects[0].WorkspaceID != "ws1" || opts.Projects[1].WorkspaceID != "ws1" {
		t.Fatalf("filter projects = %+v", opts.Projects)
	}
	if len(opts.Squads) != 2 || opts.Squads[0].ID != "sq1" || opts.Squads[1].ID != "sq2" ||
		opts.Squads[0].WorkspaceID != "ws1" || opts.Squads[1].WorkspaceID != "ws1" {
		t.Fatalf("filter squads = %+v", opts.Squads)
	}

	report, err := pg.Usage(ctx, 2, ReportFilter{ProjectID: "p1"})
	if err != nil {
		t.Fatalf("p1 usage: %v", err)
	}
	if report.Totals.TotalTokens != 110 || report.Totals.Tasks != 1 || report.Totals.TasksWithoutUsage != 0 {
		t.Fatalf("p1 totals = %+v", report.Totals)
	}
	if report.Previous == nil || report.Previous.TotalTokens != 20 || report.Previous.Tasks != 1 {
		t.Fatalf("p1 previous = %+v", report.Previous)
	}
	if len(report.ByProject) != 1 || report.ByProject[0].ID != "p1" || len(report.ByTask) != 1 || report.ByTask[0].TaskID != "t1" {
		t.Fatalf("p1 tables project=%+v task=%+v", report.ByProject, report.ByTask)
	}
	if len(report.BySquad) != 1 || report.BySquad[0].ID != "sq1" || report.BySquad[0].TotalTokens != 110 {
		t.Fatalf("p1 by_squad = %+v", report.BySquad)
	}
	if report.Issues.Total != 1 || report.Issues.Created != 1 || report.Issues.Done != 0 {
		t.Fatalf("p1 issues = %+v", report.Issues)
	}

	errs, err := pg.Errors(ctx, 2, ReportFilter{ProjectID: "p2"})
	if err != nil {
		t.Fatalf("p2 errors: %v", err)
	}
	if errs.Totals.Failed != 1 || errs.Totals.Total != 3 {
		t.Fatalf("p2 errors totals = %+v", errs.Totals)
	}
	if len(errs.ByAgent) != 1 || errs.ByAgent[0].AgentName != "助理" || errs.ByAgent[0].Failed != 1 {
		t.Fatalf("p2 error agents = %+v", errs.ByAgent)
	}

	report, err = pg.Usage(ctx, 2, ReportFilter{SquadID: "sq1"})
	if err != nil {
		t.Fatalf("sq1 usage: %v", err)
	}
	if report.Totals.TotalTokens != 110 || report.Totals.Tasks != 1 || report.Totals.FailedTasks != 0 {
		t.Fatalf("sq1 totals = %+v", report.Totals)
	}
	if len(report.SquadMembers) != 1 || report.SquadMembers[0].SquadID != "sq1" ||
		report.SquadMembers[0].AgentName != "助理" || report.SquadMembers[0].TotalTokens != 110 || report.SquadMembers[0].Tasks != 1 {
		t.Fatalf("sq1 members = %+v", report.SquadMembers)
	}
	if len(report.BySquad) != 1 || report.BySquad[0].ID != "sq1" {
		t.Fatalf("sq1 by_squad = %+v", report.BySquad)
	}

	report, err = pg.Usage(ctx, 2, ReportFilter{SquadID: StandaloneSquad})
	if err != nil {
		t.Fatalf("standalone usage: %v", err)
	}
	if report.Totals.TotalTokens != 50 || report.Totals.Tasks != 1 || report.Totals.FailedTasks != 1 {
		t.Fatalf("standalone totals = %+v", report.Totals)
	}
	if len(report.SquadMembers) != 0 || len(report.BySquad) != 1 || report.BySquad[0].ID != "(none)" || report.BySquad[0].Name != "(独立运行)" {
		t.Fatalf("standalone by_squad=%+v members=%+v", report.BySquad, report.SquadMembers)
	}
	errs, err = pg.Errors(ctx, 2, ReportFilter{SquadID: StandaloneSquad})
	if err != nil {
		t.Fatalf("standalone errors: %v", err)
	}
	if errs.Totals.Failed != 1 || errs.Totals.Total != 1 || len(errs.BySquad) != 0 {
		t.Fatalf("standalone errors = %+v", errs)
	}

	report, err = pg.Usage(ctx, 2, ReportFilter{ProjectID: "p2"})
	if err != nil {
		t.Fatalf("p2 usage: %v", err)
	}
	if report.Totals.TotalTokens != 80 || report.Totals.Tasks != 3 || report.Totals.TasksWithoutUsage != 1 || report.Totals.FailedTasks != 1 {
		t.Fatalf("p2 totals = %+v", report.Totals)
	}
	if report.Issues.Total != 2 || report.Issues.Created != 2 || report.Issues.Done != 1 {
		t.Fatalf("p2 issues = %+v", report.Issues)
	}
	if len(report.ByTask) != 2 || len(report.BySquad) != 2 {
		t.Fatalf("p2 tables task=%d squad=%+v", len(report.ByTask), report.BySquad)
	}

	report, err = pg.Usage(ctx, 2, ReportFilter{ProjectID: "p2", SquadID: "sq2"})
	if err != nil {
		t.Fatalf("p2 sq2 usage: %v", err)
	}
	if report.Totals.TotalTokens != 30 || report.Totals.Tasks != 2 || report.Totals.TasksWithoutUsage != 1 {
		t.Fatalf("p2 sq2 totals = %+v", report.Totals)
	}
	if len(report.SquadMembers) != 1 || report.SquadMembers[0].AgentName != "审查员" || report.SquadMembers[0].Tasks != 2 {
		t.Fatalf("p2 sq2 members = %+v", report.SquadMembers)
	}

	// 工作区作用域：ws2 的数据不能混进 ws1；by_workspace 合计与 totals 对齐。
	mustExec(t, ctx, pg, `INSERT INTO workspace VALUES ('ws2','副工作区','sub',$1)`, beforeAll)
	mustExec(t, ctx, pg, `INSERT INTO agent (id, name, workspace_id, kind, runtime_id, owner_id, runtime_mode) VALUES
  ('cccccccc-cccc-cccc-cccc-cccccccccccc','副助理','ws2','user','11111111-2222-3333-4444-555555555555','11111111-1111-1111-1111-111111111111','local')`)
	mustExec(t, ctx, pg, `INSERT INTO issue (id, workspace_id, creator_type, creator_id, project_id, status, title, number, created_at, updated_at) VALUES
  ('i5','ws2','member','11111111-1111-1111-1111-111111111111',NULL,'todo','副工作区任务',801,$1,$1)`, inWindow)
	mustExec(t, ctx, pg, `INSERT INTO agent_task_queue (id, agent_id, issue_id, runtime_id, status, failure_reason, squad_id, usage_squad_id, created_at, started_at, completed_at) VALUES
  ('t6','cccccccc-cccc-cccc-cccc-cccccccccccc','i5','11111111-2222-3333-4444-555555555555','completed',NULL,NULL,NULL,$1,$1,$2)`, inWindow, inWindow.Add(10*time.Minute))
	mustExec(t, ctx, pg, `INSERT INTO task_usage (task_id, provider, model, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost_usd_ticks, created_at) VALUES
  ('t6','cursor','claude',7,0,0,0,0,$1)`, inWindow)

	ws1, err := pg.Usage(ctx, 2, ReportFilter{WorkspaceID: "ws1"})
	if err != nil {
		t.Fatalf("ws1 usage: %v", err)
	}
	if ws1.Totals.TotalTokens != 190 || ws1.Totals.Tasks != 4 || ws1.Totals.TasksWithoutUsage != 1 {
		t.Fatalf("ws1 totals = %+v", ws1.Totals)
	}
	if len(ws1.ByWorkspace) != 1 || ws1.ByWorkspace[0].ID != "ws1" || ws1.ByWorkspace[0].TotalTokens != 190 {
		t.Fatalf("ws1 by_workspace = %+v", ws1.ByWorkspace)
	}
	ws2, err := pg.Usage(ctx, 2, ReportFilter{WorkspaceID: "ws2"})
	if err != nil {
		t.Fatalf("ws2 usage: %v", err)
	}
	if ws2.Totals.TotalTokens != 7 || ws2.Totals.Tasks != 1 {
		t.Fatalf("ws2 totals = %+v", ws2.Totals)
	}
	if len(ws2.ByWorkspace) != 1 || ws2.ByWorkspace[0].ID != "ws2" || len(ws2.ByAgent) != 1 || ws2.ByAgent[0].Name != "副助理" {
		t.Fatalf("ws2 scoped dims = workspace %+v agents %+v", ws2.ByWorkspace, ws2.ByAgent)
	}
	ws1Err, err := pg.Errors(ctx, 2, ReportFilter{WorkspaceID: "ws1"})
	if err != nil {
		t.Fatalf("ws1 errors: %v", err)
	}
	if ws1Err.Totals.Failed != 1 || ws1Err.Totals.Total != 4 {
		t.Fatalf("ws1 errors totals = %+v", ws1Err.Totals)
	}
}

func TestPostgresRuntimeDedup(t *testing.T) {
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
	mustExec(t, ctx, pg, `INSERT INTO workspace VALUES ('ws1','主工作区','main',$1), ('ws2','副工作区','sub',$1)`, now)
	mustExec(t, ctx, pg, `INSERT INTO agent_runtime (id, workspace_id, name, provider, runtime_mode, status, daemon_id, last_seen_at, created_at) VALUES
  ('11111111-1111-1111-1111-111111111111','ws1','Cursor (shared)','cursor','local','online','d-shared',$1,$2),
  ('22222222-2222-2222-2222-222222222222','ws2','Cursor (shared)','cursor','local','online','d-shared',$1,$2),
  ('33333333-3333-3333-3333-333333333333','ws1','Claude (shared)','claude','local','offline','d-shared',$3,$2),
  ('44444444-4444-4444-4444-444444444444','ws2','Cursor (other)','cursor','local','offline','d-other',$3,$2)`,
		now.Add(-time.Minute), now.Add(-time.Hour), now.Add(-2*time.Hour))

	mustExec(t, ctx, pg, `INSERT INTO agent_runtime (id, workspace_id, name, provider, runtime_mode, status, daemon_id, profile_id, last_seen_at, created_at) VALUES
  ('55555555-5555-5555-5555-555555555555','ws1','Custom A','cursor','local','online','d-shared','aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',$1,$2),
  ('66666666-6666-6666-6666-666666666666','ws2','Custom A','cursor','local','online','d-shared','aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',$1,$2),
  ('77777777-7777-7777-7777-777777777777','ws1','Custom B','cursor','local','offline','d-shared','bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',$3,$2)`,
		now.Add(-time.Minute), now.Add(-time.Hour), now.Add(-2*time.Hour))

	fleet, err := pg.loadRuntimeFleet(ctx)
	if err != nil {
		t.Fatalf("fleet: %v", err)
	}
	if fleet.Total != 5 || fleet.Registrations != 7 || fleet.Online != 2 || fleet.Offline != 3 || fleet.Local != 5 {
		t.Fatalf("fleet = %+v", fleet)
	}
	byProvider := map[string]int64{}
	for _, p := range fleet.ByProvider {
		byProvider[p.Name] = p.Count
	}
	if byProvider["cursor"] != 4 || byProvider["claude"] != 1 {
		t.Fatalf("fleet providers = %+v", fleet.ByProvider)
	}

	list, err := pg.Runtimes(ctx, 1)
	if err != nil {
		t.Fatalf("runtimes: %v", err)
	}
	if len(list.Items) != 7 {
		t.Fatalf("runtime items = %d, want 7", len(list.Items))
	}
	if list.Summary.Total != 5 || list.Summary.Registrations != 7 || list.Summary.Online != 2 || list.Summary.Offline != 3 {
		t.Fatalf("runtime summary = %+v", list.Summary)
	}
}

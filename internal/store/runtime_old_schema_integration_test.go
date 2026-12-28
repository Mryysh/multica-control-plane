package store

import (
	"context"
	"os"
	"testing"
)

// 老库缺少运行时/用户的可选列时：查询不能整条降级丢掉 profile_id，
// 否则 Runtimes 列表汇总按错误实例键合并（同一守护进程多个自定义配置被并成一台），
// 与总览/用量的舰队台数不一致。
func TestPostgresRuntimeOldSchema(t *testing.T) {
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

	// 模拟旧库：缺少后加的扩展列（custom_diy_name / shared_with /
	// max_concurrent_tasks / visibility），但 daemon_id / profile_id 存在。
	mustExec(t, ctx, pg, `
ALTER TABLE agent_runtime
  DROP COLUMN visibility,
  DROP COLUMN custom_diy_name,
  DROP COLUMN shared_with,
  DROP COLUMN max_concurrent_tasks;
`)

	const (
		ws1 = "11111111-1111-1111-1111-111111111111"
		ws2 = "22222222-2222-2222-2222-222222222222"
		uid = "33333333-3333-3333-3333-333333333333"
		p1  = "aaaaaaaa-1111-1111-1111-111111111111"
		p2  = "bbbbbbbb-2222-2222-2222-222222222222"
		rt1 = "cccccccc-3333-3333-3333-333333333333"
		rt2 = "dddddddd-4444-4444-4444-444444444444"
		rt3 = "eeeeeeee-5555-5555-5555-555555555555"
		rt4 = "ffffffff-6666-6666-6666-666666666666"
	)
	mustExec(t, ctx, pg, `INSERT INTO workspace (id, name, slug, created_at) VALUES ($1,'主工作区','main',now()), ($2,'副工作区','sub',now())`, ws1, ws2)
	mustExec(t, ctx, pg, `INSERT INTO "user" (id, name, email, created_at) VALUES ($1,'张三','z@example.com',now())`, uid)
	// 同一守护进程在两个工作区重复登记（去重成 1 台）+ 同一守护进程两个自定义配置（profile_id 不同，算 2 台）。
	mustExec(t, ctx, pg, `
INSERT INTO agent_runtime (id, workspace_id, name, provider, runtime_mode, status, device_info, metadata, owner_id, daemon_id, profile_id, last_seen_at, created_at) VALUES
  ($1, $7, 'Codebuddy (dev)', 'CodeBuddy', 'local', 'online', '', '{}'::jsonb, $3, 'd1', NULL, now(), now()),
  ($2, $8, 'Codebuddy (dev)', 'CodeBuddy', 'local', 'offline', '', '{}'::jsonb, $3, 'd1', NULL, now(), now()),
  ($4, $7, '自定义 A', 'custom', 'local', 'online', '', '{}'::jsonb, $3, 'd1', $5, now(), now()),
  ($6, $7, '自定义 B', 'custom', 'local', 'offline', '', '{}'::jsonb, $3, 'd1', $9, now(), now())
`, rt1, rt2, uid, rt3, p1, rt4, ws1, ws2, p2)

	list, err := pg.Runtimes(ctx, 7)
	if err != nil {
		t.Fatalf("runtimes old schema: %v", err)
	}
	if len(list.Items) != 4 || list.Summary.Registrations != 4 {
		t.Fatalf("runtimes list = %d items, registrations %d", len(list.Items), list.Summary.Registrations)
	}
	if list.Summary.Total != 3 || list.Summary.Online != 2 || list.Summary.Offline != 1 {
		t.Fatalf("summary = %+v, want total 3 online 2 offline 1", list.Summary)
	}
	profiles := map[string]string{}
	for _, it := range list.Items {
		profiles[it.ID] = it.ProfileID
	}
	if profiles[rt3] != p1 || profiles[rt4] != p2 || profiles[rt1] != "" || profiles[rt2] != "" {
		t.Fatalf("profile ids lost in old schema fallback: %+v", profiles)
	}
	fleet, err := pg.loadRuntimeFleet(ctx)
	if err != nil {
		t.Fatalf("fleet old schema: %v", err)
	}
	if fleet.Total != list.Summary.Total || fleet.Online != list.Summary.Online || fleet.Offline != list.Summary.Offline {
		t.Fatalf("fleet %+v != summary %+v", fleet, list.Summary)
	}
	usage, err := pg.Usage(ctx, 7, ReportFilter{})
	if err != nil {
		t.Fatalf("usage old schema: %v", err)
	}
	if usage.Runtime.Total != list.Summary.Total || usage.Runtime.Online != list.Summary.Online {
		t.Fatalf("usage runtime %+v != summary %+v", usage.Runtime, list.Summary)
	}
}

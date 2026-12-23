package store

import (
	"context"
	"os"
	"testing"
)

func TestPostgresProfileFields(t *testing.T) {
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

	u1 := "11111111-1111-1111-1111-111111111111"
	rt := "22222222-2222-2222-2222-222222222222"
	a1 := "33333333-3333-3333-3333-333333333333"
	a2 := "44444444-4444-4444-4444-444444444444"
	mustExec(t, ctx, pg, `INSERT INTO workspace (id, name, slug, created_at) VALUES ('ws1', '主工作区', 'main', now())`)
	mustExec(t, ctx, pg, `INSERT INTO "user" (id, name, email, chinese_name, oa_account, created_at) VALUES ($1, '张三(zhangsan)', 'zhangsan@example.com', '张三', 'zhangsan', now())`, u1)
	mustExec(t, ctx, pg, `INSERT INTO agent_runtime (id, workspace_id, name, provider, runtime_mode, status, owner_id, daemon_id, last_seen_at, created_at) VALUES ($1, 'ws1', 'Cursor', 'cursor', 'local', 'online', $2, 'd1', now(), now())`, rt, u1)
	mustExec(t, ctx, pg, `INSERT INTO agent (id, name, workspace_id, kind, runtime_id, owner_id, runtime_mode, diy_name) VALUES
  ($1, '张三-代码审查员', 'ws1', 'user', $3, $4, 'local', '代码审查员'),
  ($2, '张三-小助手', 'ws1', 'user', $3, $4, 'local', '小助手')`, a1, a2, rt, u1)
	mustExec(t, ctx, pg, `INSERT INTO squad (id, name, workspace_id, leader_id) VALUES ('sq1', '小队一', 'ws1', $1)`, a1)
	mustExec(t, ctx, pg, `INSERT INTO agent_task_queue (id, agent_id, runtime_id, status, usage_squad_id, started_at, completed_at, created_at) VALUES
  ('t1', $1, $3, 'completed', 'sq1', now() - interval '10 minutes', now() - interval '5 minutes', now() - interval '12 minutes'),
  ('t2', $2, $3, 'completed', 'sq1', now() - interval '9 minutes', now() - interval '4 minutes', now() - interval '11 minutes')`, a1, a2, rt)
	mustExec(t, ctx, pg, `INSERT INTO task_usage (task_id, provider, model, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, created_at) VALUES
  ('t1', 'cursor', 'claude-sonnet-4-6', 100, 50, 0, 0, now()),
  ('t2', 'cursor', 'claude-sonnet-4-6', 30, 10, 0, 0, now())`)

	agents, err := pg.Agents(ctx, 7)
	if err != nil {
		t.Fatalf("agents: %v", err)
	}
	foundAgent := false
	for _, a := range agents {
		if a.ID == a1 {
			foundAgent = true
			if a.DiyName != "代码审查员" || a.OwnerName != "张三" || a.OwnerOAAccount != "zhangsan" {
				t.Fatalf("agent profile fields = %+v", a)
			}
		}
	}
	if !foundAgent {
		t.Fatalf("agent a1 not found: %+v", agents)
	}

	members, err := pg.Members(ctx, 7)
	if err != nil {
		t.Fatalf("members: %v", err)
	}
	foundMember := false
	for _, m := range members.Items {
		if m.ID == u1 {
			foundMember = true
			if m.ChineseName != "张三" || m.OAAccount != "zhangsan" {
				t.Fatalf("member profile fields = %+v", m)
			}
		}
	}
	if !foundMember {
		t.Fatalf("member u1 not found")
	}

	sqMembers, err := pg.squadMembers(ctx, 30)
	if err != nil {
		t.Fatalf("squad members: %v", err)
	}
	leaders := map[string]bool{}
	for _, m := range sqMembers {
		if m.SquadID == "sq1" {
			leaders[m.AgentID] = m.IsLeader
		}
	}
	if !leaders[a1] || leaders[a2] {
		t.Fatalf("leaders = %+v", leaders)
	}
}

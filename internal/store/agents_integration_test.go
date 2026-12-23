package store

import (
	"context"
	"os"
	"testing"
	"time"
)

// 智能体运营档案：基础归属/模型/绑定资产与窗口内运行、用量指标合并；
// 归档智能体排除、禁用的 Skill/MCP 不计、模板版本优先取记录版本（缺失退回最新版）。
func TestPostgresAgentsProfile(t *testing.T) {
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
	defer func() {
		_, _ = pg.pool.Exec(ctx, `DROP TABLE IF EXISTS skill, agent_skill, workspace_mcp_server, agent_mcp_server, squad_member, agent_template_version CASCADE`)
	}()

	mustExec(t, ctx, pg, `
CREATE TABLE skill (id uuid PRIMARY KEY, name text);
CREATE TABLE agent_skill (agent_id uuid, skill_id uuid, enabled boolean DEFAULT true);
CREATE TABLE workspace_mcp_server (id uuid PRIMARY KEY, name text);
CREATE TABLE agent_mcp_server (agent_id uuid, server_id uuid, enabled boolean DEFAULT true);
CREATE TABLE squad_member (squad_id text, member_type text, member_id uuid, role text);
CREATE TABLE agent_template_version (id uuid PRIMARY KEY, template_id uuid, number integer, name text);
ALTER TABLE agent ADD COLUMN model text, ADD COLUMN source_template_id uuid, ADD COLUMN source_template_version_id uuid;
ALTER TABLE squad ADD COLUMN archived_at timestamptz;
`)

	const (
		agA    = "a0000000-0000-0000-0000-00000000000a"
		agB    = "b0000000-0000-0000-0000-00000000000a"
		agC    = "c0000000-0000-0000-0000-00000000000a"
		rtA    = "11111111-2222-3333-4444-555555555555"
		tplID  = "d0000000-0000-0000-0000-00000000000d"
		verOld = "e1000000-0000-0000-0000-00000000000e"
		verNew = "e2000000-0000-0000-0000-00000000000e"
		sk1    = "f0000000-0000-0000-0000-00000000000f"
		sk2    = "f1000000-0000-0000-0000-00000000000f"
		mcp1   = "a1000000-0000-0000-0000-00000000000a"
		mcp2   = "b1000000-0000-0000-0000-00000000000b"
	)

	now := time.Now()
	inWindow := WindowSince(now, 7).Add(2 * time.Hour)
	prevWindow := WindowSince(now, 14).Add(2 * time.Hour)
	runEnd := inWindow.Add(20 * time.Minute).Truncate(time.Second)

	mustExec(t, ctx, pg, `INSERT INTO workspace (id, name, slug, created_at) VALUES ('ws1', '主工作区', 'main', $1)`, prevWindow)
	mustExec(t, ctx, pg, `INSERT INTO "user" (id, name, email, chinese_name, oa_account, created_at) VALUES ($1, '张三(zhangsan)', 'zhangsan@example.com', '张三', 'zhangsan', $2)`, uid1, prevWindow)
	mustExec(t, ctx, pg, `INSERT INTO agent_runtime (id, workspace_id, name, custom_name, provider, runtime_mode, status, last_seen_at) VALUES ($1, 'ws1', 'Cursor (dev)', '', 'Cursor', 'local', 'online', $2)`, rtA, inWindow)
	mustExec(t, ctx, pg, `
INSERT INTO agent (id, name, workspace_id, kind, runtime_id, owner_id, runtime_mode, diy_name, model, source_template_id, source_template_version_id, archived_at) VALUES
  ($1, '张三-审查员', 'ws1', 'user', $4, $5, 'local', '审查员', 'claude-sonnet-4-6', $6, $7, NULL),
  ($2, '无主助手', 'ws1', 'user', NULL, NULL, 'cloud', NULL, NULL, $6, NULL, NULL),
  ($3, '已归档助手', 'ws1', 'user', NULL, $5, 'local', NULL, NULL, NULL, NULL, $8)`,
		agA, agB, agC, rtA, uid1, tplID, verOld, prevWindow)

	mustExec(t, ctx, pg, `INSERT INTO skill (id, name) VALUES ($1, '代码审查'), ($2, '已停用技能')`, sk1, sk2)
	mustExec(t, ctx, pg, `INSERT INTO agent_skill (agent_id, skill_id, enabled) VALUES ($1, $3, true), ($1, $4, false), ($2, $3, true)`, agA, agB, sk1, sk2)
	mustExec(t, ctx, pg, `INSERT INTO workspace_mcp_server (id, name) VALUES ($1, 'gitlab'), ($2, '已停用连接')`, mcp1, mcp2)
	mustExec(t, ctx, pg, `INSERT INTO agent_mcp_server (agent_id, server_id, enabled) VALUES ($1, $2, true), ($1, $3, false)`, agA, mcp1, mcp2)
	mustExec(t, ctx, pg, `INSERT INTO squad (id, name, workspace_id, archived_at) VALUES ('sq1', '平台小队', 'ws1', NULL), ('sq2', '归档小队', 'ws1', $1)`, prevWindow)
	mustExec(t, ctx, pg, `INSERT INTO squad_member (squad_id, member_type, member_id, role) VALUES ('sq1', 'agent', $1, 'member'), ('sq2', 'agent', $1, 'member'), ('sq1', 'member', $2, 'member')`, agA, uid1)
	mustExec(t, ctx, pg, `INSERT INTO agent_template_version (id, template_id, number, name) VALUES ($1, $3, 1, '审查助手模板 v1'), ($2, $3, 2, '审查助手模板 v2')`, verOld, verNew, tplID)

	// t1 完成、t2 失败、t3 取消；t4 在上一窗口；t5 未启动即失败（queued_expired，不计入窗口与最近运行）。
	mustExec(t, ctx, pg, `
INSERT INTO agent_task_queue (id, agent_id, status, created_at, started_at, completed_at) VALUES
  ('t1', $1, 'completed', $2, $2, $3),
  ('t2', $1, 'failed', $2, $2, $4),
  ('t3', $1, 'cancelled', $2, $2, $5),
  ('t4', $1, 'completed', $6, $6, $7),
  ('t5', $1, 'failed', $2, NULL, $8)`,
		agA, inWindow, inWindow.Add(10*time.Minute), runEnd, inWindow.Add(2*time.Minute), prevWindow, prevWindow.Add(5*time.Minute), inWindow.Add(30*time.Minute))
	mustExec(t, ctx, pg, `
INSERT INTO task_usage_hourly (bucket_hour, runtime_id, provider, model, workspace_id, agent_id, input_tokens, output_tokens, cost_usd_ticks, uncosted_input_tokens, uncosted_output_tokens, uncosted_cache_read_tokens, uncosted_cache_write_tokens, task_count) VALUES
  ($1, $2, 'cursor', 'claude-sonnet-4-6', 'ws1', $3, 1000000, 100000, 5000000000, 0, 0, 0, 0, 1)`,
		inWindow, rtA, agA)
	mustExec(t, ctx, pg, `INSERT INTO task_usage (task_id, provider, model, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost_usd_ticks, created_at) VALUES ('t1', 'cursor', 'claude-sonnet-4-6', 1000000, 100000, 0, 0, 5000000000, $1)`, inWindow)

	agents, err := pg.Agents(ctx, 7)
	if err != nil {
		t.Fatalf("agents: %v", err)
	}
	if len(agents) != 2 {
		t.Fatalf("agents = %d, want 2 active user agents", len(agents))
	}
	a := agents[0]
	if a.ID != agA {
		t.Fatalf("first agent = %s, want %s", a.ID, agA)
	}
	if a.DiyName != "审查员" || a.OwnerName != "张三" || a.OwnerOAAccount != "zhangsan" || a.Model != "claude-sonnet-4-6" {
		t.Fatalf("base fields = %+v", a)
	}
	if a.RuntimeProvider != "cursor" || a.RuntimeName != "Cursor (dev)" || a.RuntimeStatus != "online" {
		t.Fatalf("runtime fields = %+v", a)
	}
	if a.TemplateName != "审查助手模板 v1" {
		t.Fatalf("template = %q, want recorded version v1", a.TemplateName)
	}
	if len(a.Skills) != 1 || a.Skills[0] != "代码审查" {
		t.Fatalf("skills = %+v, want only enabled skill", a.Skills)
	}
	if len(a.MCPServers) != 1 || a.MCPServers[0] != "gitlab" {
		t.Fatalf("mcp = %+v, want only enabled mcp", a.MCPServers)
	}
	if len(a.Squads) != 1 || a.Squads[0] != "平台小队" {
		t.Fatalf("squads = %+v, want non-archived squad", a.Squads)
	}
	if a.Tasks != 3 || a.CompletedTasks != 1 || a.FailedTasks != 1 || a.CancelledTasks != 1 || a.TasksWithoutUsage != 2 {
		t.Fatalf("task metrics = %+v", a)
	}
	if a.TotalTokens != 1_100_000 || a.CostUSD != 0.5 || a.RunSeconds != 1920 {
		t.Fatalf("usage metrics = %+v", a)
	}
	if a.LastRunAt == nil || !a.LastRunAt.Equal(runEnd) {
		t.Fatalf("last_run_at = %v, want %v", a.LastRunAt, runEnd)
	}
	if !a.Active {
		t.Fatalf("agent should be active: %+v", a)
	}

	b := agents[1]
	if b.ID != agB || b.OwnerName != "" || b.Model != "" || b.RuntimeProvider != "" {
		t.Fatalf("agent b base = %+v", b)
	}
	if b.TemplateName != "审查助手模板 v2" {
		t.Fatalf("agent b template = %q, want latest version fallback", b.TemplateName)
	}
	if len(b.Skills) != 1 || b.Skills[0] != "代码审查" {
		t.Fatalf("agent b skills = %+v", b.Skills)
	}
	if b.Tasks != 0 || b.CompletedTasks != 0 || b.Active || b.LastRunAt != nil {
		t.Fatalf("agent b metrics = %+v", b)
	}
}

// 老库（缺可选扩展列、缺绑定表）不能整条 SQL 降级：所有者与基础字段仍要正常返回。
func TestPostgresAgentsOldSchema(t *testing.T) {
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
	mustExec(t, ctx, pg, `ALTER TABLE agent DROP COLUMN diy_name`)

	const ag = "a0000000-0000-0000-0000-00000000000a"
	mustExec(t, ctx, pg, `INSERT INTO workspace (id, name, slug, created_at) VALUES ('ws1', '主工作区', 'main', $1)`, time.Now())
	mustExec(t, ctx, pg, `INSERT INTO "user" (id, name, email, chinese_name, oa_account, created_at) VALUES ($1, '张三(zhangsan)', 'zhangsan@example.com', '张三', 'zhangsan', $2)`, uid1, time.Now())
	mustExec(t, ctx, pg, `INSERT INTO agent (id, name, workspace_id, kind, owner_id, runtime_mode) VALUES ($1, '老库助手', 'ws1', 'user', $2, 'local')`, ag, uid1)

	agents, err := pg.Agents(ctx, 7)
	if err != nil {
		t.Fatalf("agents old schema: %v", err)
	}
	if len(agents) != 1 {
		t.Fatalf("agents = %d, want 1", len(agents))
	}
	a := agents[0]
	if a.OwnerName != "张三" || a.OwnerOAAccount != "zhangsan" || a.DiyName != "" || a.Model != "" {
		t.Fatalf("old schema agent = %+v", a)
	}
	if len(a.Skills) != 0 || len(a.MCPServers) != 0 || len(a.Squads) != 0 || a.TemplateName != "" {
		t.Fatalf("old schema bindings should be empty: %+v", a)
	}
}

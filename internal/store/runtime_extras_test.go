package store

import (
	"context"
	"os"
	"testing"
)

func TestPostgresRuntimeExtras(t *testing.T) {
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
	u2 := "22222222-2222-2222-2222-222222222222"
	rt := "33333333-3333-3333-3333-333333333333"
	a1 := "44444444-4444-4444-4444-444444444444"
	mustExec(t, ctx, pg, `INSERT INTO workspace (id, name, slug, created_at) VALUES ('ws1', '主工作区', 'main', now())`)
	mustExec(t, ctx, pg, `INSERT INTO "user" (id, name, email, chinese_name, oa_account, created_at) VALUES
  ($1, '张三(zhangsan)', 'zhangsan@example.com', '张三', 'zhangsan', now()),
  ($2, '李四(lisi)', 'lisi@example.com', '李四', 'lisi', now())`, u1, u2)
	mustExec(t, ctx, pg, `INSERT INTO agent_runtime
  (id, workspace_id, name, custom_name, provider, runtime_mode, status, device_info, metadata, owner_id, visibility, daemon_id, profile_id, custom_diy_name, shared_with, max_concurrent_tasks, last_seen_at, created_at)
  VALUES ($1, 'ws1', 'Claude Code', '张三-代码助手', 'claude', 'local', 'online', 'Linux', '{"cli_version":"0.13.0","version":"2.1"}'::jsonb, $2, 'private', 'd1', NULL, '代码助手', ARRAY[$3]::uuid[], 3, now(), now())`, rt, u1, u2)
	mustExec(t, ctx, pg, `INSERT INTO agent (id, name, workspace_id, kind, runtime_id, owner_id, runtime_mode, diy_name) VALUES ($1, '张三-代码助手', 'ws1', 'user', $2, $3, 'local', '代码助手')`, a1, rt, u1)

	snapshot := `{"plan_type":"max","status":"allowed","windows":[{"kind":"session","used_percent":46,"window_minutes":300,"resets_at":"2099-01-01T00:00:00Z","status":"allowed"}],"observed_at":"2026-12-17T00:00:00Z"}`
	mustExec(t, ctx, pg, `INSERT INTO runtime_rate_limit (runtime_id, workspace_id, snapshot, observed_at) VALUES ($1, 'ws1', $2::jsonb, now())`, rt, snapshot)
	mustExec(t, ctx, pg, `INSERT INTO agent_task_queue (id, agent_id, runtime_id, status, started_at, created_at) VALUES
  ('run-1', $1, $2, 'running', now(), now() - interval '5 minutes'),
  ('run-2', $1, $2, 'waiting_local_directory', now(), now() - interval '3 minutes'),
  ('run-3', $1, $2, 'completed', now() - interval '1 hour', now() - interval '2 hours')`, a1, rt)
	mustExec(t, ctx, pg, `INSERT INTO task_usage_hourly
  (bucket_hour, runtime_id, provider, model, workspace_id, agent_id, project_id, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost_usd_ticks, uncosted_input_tokens, uncosted_output_tokens, uncosted_cache_read_tokens, uncosted_cache_write_tokens, task_count) VALUES
  (date_trunc('hour', now()), $1, 'claude', 'claude-sonnet-4-6', 'ws1', $2, NULL, 1000, 200, 300, 40, 5000000000, 0, 0, 0, 0, 1),
  (date_trunc('hour', now()) - interval '2 hours', $1, 'claude', 'claude-sonnet-4-6', 'ws1', $2, NULL, 1000, 200, 300, 40, 5000000000, 0, 0, 0, 0, 1)`, rt, a1)

	list, err := pg.Runtimes(ctx, 1)
	if err != nil {
		t.Fatalf("runtimes: %v", err)
	}
	if len(list.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(list.Items))
	}
	row := list.Items[0]
	if row.RateLimits == nil || row.RateLimits.PlanType != "max" || len(row.RateLimits.Windows) != 1 || row.RateLimits.Windows[0].Kind != "session" {
		t.Fatalf("rate limits = %+v", row.RateLimits)
	}
	if row.CustomDiyName != "代码助手" || row.MaxConcurrentTasks != 3 {
		t.Fatalf("runtime extras fields = %+v", row)
	}
	if len(row.SharedWith) != 1 || row.SharedWith[0] != u2 || len(row.SharedWithNames) != 1 || row.SharedWithNames[0] != "李四" {
		t.Fatalf("shared = %+v / %+v", row.SharedWith, row.SharedWithNames)
	}

	detail, err := pg.RuntimeDetail(ctx, rt, 7)
	if err != nil {
		t.Fatalf("runtime detail: %v", err)
	}
	if detail.RateLimits == nil || len(detail.RateLimits.Windows) != 1 {
		t.Fatalf("detail rate limits = %+v", detail.RateLimits)
	}
	if detail.RunningTasks != 2 {
		t.Fatalf("running tasks = %d, want 2", detail.RunningTasks)
	}
	if len(detail.ByHour) != 24 {
		t.Fatalf("by_hour len = %d, want 24", len(detail.ByHour))
	}
	var tokens int64
	var nonZero int
	for _, h := range detail.ByHour {
		tokens += h.TotalTokens
		if h.TotalTokens > 0 {
			nonZero++
		}
	}
	if tokens != 3080 || nonZero != 2 {
		t.Fatalf("by_hour tokens = %d nonZero = %d", tokens, nonZero)
	}
	if detail.CostUSD <= 0 || len(detail.ByAgent) == 0 || len(detail.ByModel) == 0 {
		t.Fatalf("detail = %+v", detail)
	}
}

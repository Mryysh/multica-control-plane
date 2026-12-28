package store

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestSummarizeCrossDimension(t *testing.T) {
	dims := func(tokens int64) []OpsDimensionCheck {
		return []OpsDimensionCheck{
			{Key: "agent", Label: "按智能体", Tokens: tokens},
			{Key: "workspace", Label: "按工作区", Tokens: tokens},
			{Key: "model", Label: "按模型", Tokens: tokens},
			{Key: "provider", Label: "按模型供应商", Tokens: tokens},
			{Key: "user", Label: "按成员", Tokens: tokens},
		}
	}
	empty := summarizeCrossDimension(OpsCrossDimension{Hours: 720, Dimensions: dims(0)})
	if empty.Status != OpsStatusUnknown {
		t.Fatalf("empty status = %q", empty.Status)
	}
	ok := summarizeCrossDimension(OpsCrossDimension{Hours: 720, TotalTokens: 1000, Dimensions: dims(1000)})
	if ok.Status != OpsStatusOK || !strings.Contains(ok.Detail, "一致") {
		t.Fatalf("ok = %+v", ok)
	}
	badDims := dims(1000)
	badDims[1].Tokens = 900
	badDims[4].Tokens = 1100
	for i := range badDims {
		badDims[i].Diff = badDims[i].Tokens - 1000
	}
	bad := summarizeCrossDimension(OpsCrossDimension{Hours: 720, TotalTokens: 1000, Dimensions: badDims})
	if bad.Status != OpsStatusBad || !strings.Contains(bad.Detail, "按工作区少计") || !strings.Contains(bad.Detail, "按成员多计") {
		t.Fatalf("bad = %+v", bad)
	}
}

func TestPostgresOpsCrossDimension(t *testing.T) {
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

	empty := pg.opsCrossDimension(ctx, 720)
	if empty.Status != OpsStatusUnknown || empty.TotalTokens != 0 {
		t.Fatalf("empty = %+v", empty)
	}

	u1 := "11111111-1111-1111-1111-111111111111"
	a1 := "22222222-2222-2222-2222-222222222222"
	mustExec(t, ctx, pg, `INSERT INTO workspace (id, name, slug, created_at) VALUES ('ws1', '主工作区', 'main', now())`)
	mustExec(t, ctx, pg, `INSERT INTO "user" (id, name, email, created_at) VALUES ($1, '张三', 'zhangsan@example.com', now())`, u1)
	mustExec(t, ctx, pg, `INSERT INTO agent (id, name, workspace_id, kind, owner_id, runtime_mode) VALUES ($1, '代码审查员', 'ws1', 'user', $2, 'local')`, a1, u1)
	mustExec(t, ctx, pg, `INSERT INTO agent_task_queue (id, agent_id, status, accountable_user_id, completed_at, started_at, created_at) VALUES ('task-1', $1, 'completed', $2, now(), now(), now())`, a1, u1)
	mustExec(t, ctx, pg, `INSERT INTO task_usage (task_id, provider, model, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, created_at) VALUES ('task-1', 'cursor', 'm1', 100, 50, 10, 5, now())`)

	ok := pg.opsCrossDimension(ctx, 720)
	if ok.Status != OpsStatusOK || ok.TotalTokens != 165 || len(ok.Dimensions) != 5 {
		t.Fatalf("ok = %+v", ok)
	}
	for _, d := range ok.Dimensions {
		if d.Tokens != 165 || d.Diff != 0 {
			t.Fatalf("dimension = %+v", d)
		}
	}

	mustExec(t, ctx, pg, `INSERT INTO task_usage (task_id, provider, model, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, created_at) VALUES ('orphan', 'cursor', 'm1', 100, 0, 0, 0, now())`)
	bad := pg.opsCrossDimension(ctx, 720)
	if bad.Status != OpsStatusBad || bad.TotalTokens != 265 || !strings.Contains(bad.Detail, "少计 100 Token") {
		t.Fatalf("bad = %+v", bad)
	}
}

package store

import (
	"context"
	"os"
	"testing"
)

// 真库集成测试（只读）：默认跳过，给了 TEST_DATABASE_URL 才跑。
//
//	TEST_DATABASE_URL='postgres://multica:multica@127.0.0.1:5432/multica?sslmode=disable' \
//	  go test ./internal/store/ -run TestPostgresOps -v
//
// 它只验证 Ops 的 SQL 与真实表结构对得上：不建表、不写数据。
func TestPostgresOpsAgainstRealSchema(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run the Postgres integration test")
	}
	ctx := context.Background()
	pg, err := OpenPostgres(ctx, dsn, true)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(pg.Close)

	snap, err := pg.Ops(ctx)
	if err != nil {
		t.Fatalf("ops: %v", err)
	}
	if snap.Queue.ObservedAt.IsZero() {
		t.Fatal("queue observed_at should come from the database clock")
	}
	if snap.Queue.Queued < 0 || snap.Queue.Running < 0 || snap.Queue.OldestWaitSeconds < 0 {
		t.Fatalf("negative queue counters: %+v", snap.Queue)
	}
	if len(snap.Freshness) != 3 {
		t.Fatalf("freshness items = %d, want 3", len(snap.Freshness))
	}
	valid := map[string]bool{"ok": true, "warn": true, "bad": true, "unknown": true}
	for _, item := range snap.Freshness {
		if !valid[item.Status] {
			t.Errorf("%s: invalid status %q", item.Key, item.Status)
		}
		if item.Detail == "" {
			t.Errorf("%s: missing business-language detail", item.Key)
		}
		if item.Kind != OpsKindCollected && item.Kind != OpsKindDirect {
			t.Errorf("%s: invalid kind %q", item.Key, item.Kind)
		}
	}
	// 最新部署有小时汇总表：用量这一项必须走 collected，而不是回退。
	usage := snap.Freshness[0]
	if usage.Key != "usage" || usage.Kind != OpsKindCollected {
		t.Fatalf("usage freshness should be collected, got %+v", usage)
	}
}

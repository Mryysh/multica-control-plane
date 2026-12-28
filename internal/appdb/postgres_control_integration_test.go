package appdb

import (
	"context"
	"os"
	"testing"
	"time"
)

// 真库测试默认跳过；给一个可任意写入的控制面库再跑：
//
//	docker run --rm -d --name control-ctl-test -p 15433:5432 \
//	  -e POSTGRES_USER=control -e POSTGRES_PASSWORD=control -e POSTGRES_DB=control postgres:16-alpine
//	TEST_APP_DATABASE_URL='postgres://control:control@127.0.0.1:15433/control?sslmode=disable' \
//	  go test ./internal/appdb/ -run TestPostgresControlPlane -v
func TestPostgresControlPlane(t *testing.T) {
	dsn := os.Getenv("TEST_APP_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_APP_DATABASE_URL 未设置")
	}
	ctx := context.Background()
	db, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	now := time.Now().UTC().Truncate(time.Second)
	sess := Session{
		ID:          "it-session-1",
		User:        "it@example.com",
		Role:        RoleAdmin,
		Entry:       EntryOIDC,
		AccessToken: "tok-it",
		CreatedAt:   now,
		ExpiresAt:   now.Add(time.Hour),
		RemoteIP:    "10.1.2.3",
	}
	if err := db.CreateSession(ctx, sess); err != nil {
		t.Fatal(err)
	}
	got, err := db.SessionByID(ctx, sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.User != sess.User || got.Role != RoleAdmin || got.AccessToken != "tok-it" || !got.Active(now) {
		t.Fatalf("session = %+v", got)
	}
	if err := db.RevokeSession(ctx, sess.ID, "admin"); err != nil {
		t.Fatal(err)
	}
	got, _ = db.SessionByID(ctx, sess.ID)
	if got.Active(now) || got.RevokedBy != "admin" {
		t.Fatalf("revoked session = %+v", got)
	}

	other := Session{ID: "it-session-2", User: sess.User, Role: RoleOperator, Entry: EntryOIDC, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	if err := db.CreateSession(ctx, other); err != nil {
		t.Fatal(err)
	}
	n, err := db.RevokeUserSessions(ctx, "IT@example.com", "admin")
	if err != nil || n != 1 {
		t.Fatalf("revoke user sessions = %d err=%v", n, err)
	}

	want := AuditEntry{
		Actor:     "it@example.com",
		ActorRole: RoleAdmin,
		Entry:     EntryOIDC,
		Action:    "price.upsert",
		Object:    "vendor/it-model",
		Reason:    "测试前后状态",
		Before:    map[string]any{"input": 1},
		After:     map[string]any{"input": 2},
		Result:    ResultSuccess,
		Detail:    "真库往返",
		RequestID: "req-it-1",
		RemoteIP:  "10.1.2.3",
	}
	saved, err := db.AppendAudit(ctx, want)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == 0 {
		t.Fatal("audit id not returned")
	}
	page, err := db.AuditLog(ctx, AuditQuery{Action: "price.upsert", Result: ResultSuccess, Q: "it-model", Days: 1})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total < 1 {
		t.Fatalf("audit page = %+v", page)
	}
	found := false
	for _, e := range page.Items {
		if e.RequestID != want.RequestID {
			continue
		}
		found = true
		if e.Actor != want.Actor || e.Entry != want.Entry || e.Reason != want.Reason || e.RemoteIP != want.RemoteIP {
			t.Fatalf("audit roundtrip lost fields: %+v", e)
		}
		if e.Before == nil || e.After == nil {
			t.Fatalf("audit roundtrip lost states: %+v", e)
		}
	}
	if !found {
		t.Fatalf("audit entry not found: %+v", page.Items)
	}

	// 不计价清单 + 与价目 / 别名 / 导入的互斥清理（CTE 与批量清理都在真库验证）。
	if _, err := db.UpsertPriceIgnore(ctx, PriceIgnore{UsageKey: "demo/group/research-failover", Note: "真库往返", CreatedBy: "it@example.com"}); err != nil {
		t.Fatal(err)
	}
	ignores, err := db.PriceIgnores(ctx)
	if err != nil || len(ignores) != 1 || ignores[0].Note != "真库往返" || ignores[0].CreatedAt.IsZero() {
		t.Fatalf("price ignores = %+v, %v", ignores, err)
	}
	if _, err := db.UpsertPrice(ctx, Price{Key: "demo/group/research-failover", Input: 1, Output: 2, UpdatedBy: "it@example.com"}); err != nil {
		t.Fatal(err)
	}
	if ignores, _ := db.PriceIgnores(ctx); len(ignores) != 0 {
		t.Fatalf("补价后应清掉不计价格记: %+v", ignores)
	}
	if _, err := db.UpsertPriceIgnore(ctx, PriceIgnore{UsageKey: "codebuddy/model-std"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.UpsertPriceAlias(ctx, PriceAlias{UsageKey: "codebuddy/model-std", PriceKey: "demo/group/research-failover"}); err != nil {
		t.Fatal(err)
	}
	if ignores, _ := db.PriceIgnores(ctx); len(ignores) != 0 {
		t.Fatalf("绑定别名后应清掉不计价格记: %+v", ignores)
	}
	if _, err := db.UpsertPriceIgnore(ctx, PriceIgnore{UsageKey: "vendor/imported"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ImportPrices(ctx, []Price{{Key: "vendor/imported", Input: 1, Output: 2}}, "it"); err != nil {
		t.Fatal(err)
	}
	if ignores, _ := db.PriceIgnores(ctx); len(ignores) != 0 {
		t.Fatalf("导入后应清掉不计价格记: %+v", ignores)
	}
	if _, err := db.UpsertPriceIgnore(ctx, PriceIgnore{UsageKey: "vendor/delete-me"}); err != nil {
		t.Fatal(err)
	}
	if err := db.DeletePriceIgnore(ctx, "vendor/delete-me"); err != nil {
		t.Fatal(err)
	}
	if ignores, _ := db.PriceIgnores(ctx); len(ignores) != 0 {
		t.Fatalf("删除后不计价清单应为空: %+v", ignores)
	}
}

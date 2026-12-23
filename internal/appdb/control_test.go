package appdb

import (
	"context"
	"testing"
	"time"
)

func TestMemorySessionLifecycle(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	now := time.Now().UTC()
	sess := Session{
		ID: "s1", User: "a@example.com", Role: RoleOperator, Entry: EntryOIDC,
		CreatedAt: now, ExpiresAt: now.Add(time.Hour), RemoteIP: "10.0.0.1",
	}
	if err := m.CreateSession(ctx, sess); err != nil {
		t.Fatal(err)
	}
	got, err := m.SessionByID(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if got.User != sess.User || got.Role != RoleOperator || !got.Active(now) {
		t.Fatalf("session = %+v", got)
	}
	if _, err := m.SessionByID(ctx, "missing"); err != ErrSessionNotFound {
		t.Fatalf("missing session err = %v", err)
	}

	if err := m.RevokeSession(ctx, "s1", "admin"); err != nil {
		t.Fatal(err)
	}
	got, _ = m.SessionByID(ctx, "s1")
	if got.Active(now) {
		t.Fatalf("revoked session still active: %+v", got)
	}
	if got.RevokedBy != "admin" || got.RevokedAt == nil {
		t.Fatalf("revocation attribution = %+v", got)
	}
}

func TestMemoryRevokeUserSessions(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	now := time.Now().UTC()
	for _, s := range []Session{
		{ID: "s1", User: "a@example.com", Role: RoleOperator, Entry: EntryOIDC, CreatedAt: now, ExpiresAt: now.Add(time.Hour)},
		{ID: "s2", User: "A@Example.com", Role: RoleOperator, Entry: EntryOIDC, CreatedAt: now, ExpiresAt: now.Add(time.Hour)},
		{ID: "s3", User: "b@example.com", Role: RoleOperator, Entry: EntryOIDC, CreatedAt: now, ExpiresAt: now.Add(time.Hour)},
	} {
		if err := m.CreateSession(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	n, err := m.RevokeUserSessions(ctx, "a@example.com", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("revoked = %d, want 2 (email match is case insensitive)", n)
	}
	if s, _ := m.SessionByID(ctx, "s3"); !s.Active(now) {
		t.Fatal("other user session must stay active")
	}
}

func TestMemoryRejectsBadSession(t *testing.T) {
	m := NewMemory()
	if err := m.CreateSession(context.Background(), Session{ID: "", User: "a"}); err == nil {
		t.Fatal("session without id must fail")
	}
	if err := m.CreateSession(context.Background(), Session{ID: "s1", User: "a", Role: "root"}); err == nil {
		t.Fatal("unknown role must fail")
	}
}

func TestMemoryAuditAppendAndQuery(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	base := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	entries := []AuditEntry{
		{Action: "auth.login", Actor: "a@example.com", ActorRole: RoleOperator, Result: ResultSuccess, CreatedAt: base},
		{Action: "price.upsert", Actor: "b@example.com", ActorRole: RoleAdmin, Result: ResultSuccess, Object: "vendor/model", CreatedAt: base.Add(time.Minute)},
		{Action: "price.upsert", Actor: "b@example.com", ActorRole: RoleAdmin, Result: ResultFailed, Object: "bad key", CreatedAt: base.Add(2 * time.Minute)},
	}
	for _, e := range entries {
		if _, err := m.AppendAudit(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.AppendAudit(ctx, AuditEntry{Action: "x", Result: "maybe"}); err == nil {
		t.Fatal("unknown result must be rejected")
	}

	page, err := m.AuditLog(ctx, AuditQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || len(page.Items) != 3 {
		t.Fatalf("page = %+v", page)
	}
	if page.Items[0].Result != ResultFailed {
		t.Fatalf("newest first, got %+v", page.Items[0])
	}

	only, err := m.AuditLog(ctx, AuditQuery{Action: "price.upsert", Result: ResultFailed})
	if err != nil {
		t.Fatal(err)
	}
	if only.Total != 1 || only.Items[0].Object != "bad key" {
		t.Fatalf("filtered = %+v", only)
	}
	if only.Counts[ResultSuccess] != 1 || only.Counts[ResultFailed] != 1 {
		t.Fatalf("counts must include all results in scope, got %+v", only.Counts)
	}

	keyword, err := m.AuditLog(ctx, AuditQuery{Q: "vendor"})
	if err != nil {
		t.Fatal(err)
	}
	if keyword.Total != 1 || keyword.Items[0].Action != "price.upsert" {
		t.Fatalf("keyword = %+v", keyword)
	}

	paged, err := m.AuditLog(ctx, AuditQuery{Limit: 1, Offset: 1})
	if err != nil {
		t.Fatal(err)
	}
	if paged.Total != 3 || len(paged.Items) != 1 || paged.Items[0].Action != "price.upsert" {
		t.Fatalf("paged = %+v", paged)
	}
}

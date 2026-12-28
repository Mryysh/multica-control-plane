package appdb

import (
	"context"
	"testing"
)

func TestMemoryAcceptAndStatus(t *testing.T) {
	mem := NewMemory()
	ctx := context.Background()

	got, err := mem.Apply(ctx, "fb-1", Patch{Accept: true, Actor: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "accepted" || got.AcceptedBy != "admin" || got.Handler != "admin" || got.AcceptedAt == nil {
		t.Fatalf("accept: %+v", got)
	}

	resolved := "resolved"
	note := "已修复登录白屏"
	got, err = mem.Apply(ctx, "fb-1", Patch{Status: &resolved, Note: &note, Actor: "leader"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "resolved" || got.Note != note || got.UpdatedBy != "leader" {
		t.Fatalf("resolve: %+v", got)
	}
	if got.AcceptedBy != "admin" {
		t.Fatalf("accept attribution must stick: %+v", got)
	}

	events, err := mem.Events(ctx, "fb-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("events = %d, want 2", len(events))
	}
	if events[0].ToStatus != "accepted" || events[1].ToStatus != "resolved" {
		t.Fatalf("events: %+v", events)
	}

	m, err := mem.CasesByIDs(ctx, []string{"fb-1", "missing"})
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 1 || m["fb-1"].Status != "resolved" {
		t.Fatalf("%+v", m)
	}
}

func TestMemoryRejectsUnknownStatus(t *testing.T) {
	mem := NewMemory()
	bad := "not-a-status"
	_, err := mem.Apply(context.Background(), "fb-1", Patch{Status: &bad, Actor: "admin"})
	if err != ErrInvalidStatus {
		t.Fatalf("err = %v, want ErrInvalidStatus", err)
	}
}

func TestMemoryRejectsBadID(t *testing.T) {
	mem := NewMemory()
	_, err := mem.Apply(context.Background(), "../etc/passwd", Patch{Accept: true, Actor: "admin"})
	if err != ErrInvalidID {
		t.Fatalf("err = %v, want ErrInvalidID", err)
	}
}

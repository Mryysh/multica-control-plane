package store

import (
	"testing"
	"time"
)

func TestRuntimeInstanceKey(t *testing.T) {
	cases := []struct {
		name string
		row  RuntimeRow
		want string
	}{
		{"共享守护进程只按进程与供应商区分", RuntimeRow{ID: "r1", DaemonID: "d1", Provider: "cursor"}, "daemon:d1|cursor|"},
		{"自定义运行时配置单独算实例", RuntimeRow{ID: "r2", DaemonID: "d1", Provider: "cursor", ProfileID: "p1"}, "daemon:d1|cursor|p1"},
		{"缺少守护进程时按行 id", RuntimeRow{ID: "r3", Provider: "cursor"}, "r3"},
	}
	for _, tc := range cases {
		if got := RuntimeInstanceKey(tc.row); got != tc.want {
			t.Errorf("%s: key = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestRuntimeInstancesPicksLatestRegistration(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	older := now.Add(-2 * time.Hour)
	newer := now.Add(-time.Minute)
	items := []RuntimeRow{
		{ID: "a", DaemonID: "d1", Provider: "cursor", Version: "0.12.0", LastSeenAt: &older},
		{ID: "b", DaemonID: "d1", Provider: "cursor", Version: "0.13.0", LastSeenAt: &newer},
		{ID: "c", DaemonID: "d1", Provider: "claude", Version: "0.12.0", LastSeenAt: &older},
		{ID: "d", DaemonID: "d1", Provider: "cursor", ProfileID: "p1", Version: "0.13.0", LastSeenAt: &newer},
		{ID: "e", Provider: "codex", Version: "0.13.0", LastSeenAt: &older},
	}
	got := RuntimeInstances(items)
	if len(got) != 4 {
		t.Fatalf("instances = %d, want 4: %+v", len(got), got)
	}
	if got[0].ID != "b" || got[0].Version != "0.13.0" {
		t.Fatalf("representative = %+v, want latest registration b", got[0])
	}
	if got[1].ID != "c" || got[2].ID != "d" || got[3].ID != "e" {
		t.Fatalf("instances = %+v", got)
	}
}

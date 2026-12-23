package appdb

import (
	"context"
	"testing"
	"time"
)

func TestMemoryRekeyDaemonVersionSnapshots(t *testing.T) {
	ctx := context.Background()
	m := NewMemory()
	day := time.Now().UTC()
	if _, err := m.RecordDaemonVersions(ctx, day, []DaemonVersionRow{
		{InstanceKey: "reg-1", Version: "0.13.0"},
		{InstanceKey: "reg-2", Version: "0.13.0"},
		{InstanceKey: "reg-3", Version: "0.12.0"},
		{InstanceKey: "reg-4", Version: "0.12.0"},
	}); err != nil {
		t.Fatal(err)
	}
	aliases := map[string]string{
		"reg-1": "daemon:d1|cursor|",
		"reg-2": "daemon:d1|cursor|",
		"reg-3": "daemon:d2|claude|",
	}
	n, err := m.RekeyDaemonVersionSnapshots(ctx, aliases)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("rekeyed rows = %d, want 2", n)
	}
	if n, err := m.RekeyDaemonVersionSnapshots(ctx, aliases); err != nil || n != 0 {
		t.Fatalf("second rekey = %d err=%v, want 0", n, err)
	}
	tl, err := m.DaemonVersions(ctx, 30)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, d := range tl.Days {
		for _, p := range d.Versions {
			got[p.Version] += p.Count
		}
	}
	if got["0.13.0"] != 1 || got["0.12.0"] != 2 {
		t.Fatalf("timeline versions = %+v, want 0.13.0=1 0.12.0=2（reg-4 没有映射应保留）", got)
	}
}

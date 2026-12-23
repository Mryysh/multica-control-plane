package store

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestUpstreamCompat 在纯净上游 Multica 库上逐项执行只读查询（M0 兼容矩阵）。
func TestUpstreamCompat(t *testing.T) {
	dsn := os.Getenv("MULTICA_COMPAT_DSN")
	if dsn == "" {
		t.Skip("MULTICA_COMPAT_DSN not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pg, err := OpenPostgres(ctx, dsn, true)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer pg.Close()

	checks := []struct {
		name string
		run  func() error
	}{
		{"Ping", func() error { return pg.Ping(ctx) }},
		{"Overview", func() error { _, err := pg.Overview(ctx, 30); return err }},
		{"Workspaces", func() error { _, err := pg.Workspaces(ctx, 30); return err }},
		{"Projects", func() error { _, err := pg.Projects(ctx, 30); return err }},
		{"Agents", func() error { _, err := pg.Agents(ctx, 30); return err }},
		{"Members", func() error { _, err := pg.Members(ctx, 30); return err }},
		{"Usage", func() error { _, err := pg.Usage(ctx, 30, ReportFilter{}); return err }},
		{"Errors", func() error { _, err := pg.Errors(ctx, 30, ReportFilter{}); return err }},
		{"Runtimes", func() error { _, err := pg.Runtimes(ctx, 30); return err }},
		{"FilterOptions", func() error { _, err := pg.FilterOptions(ctx); return err }},
		{"Ops", func() error { _, err := pg.Ops(ctx); return err }},
		{"Monitor", func() error { _, err := pg.Monitor(ctx, 30); return err }},
		{"ClientUsage", func() error { _, err := pg.ClientUsage(ctx, 30); return err }},
		{"Search", func() error { _, err := pg.Search(ctx, "a", 5); return err }},
		{"Runs", func() error { _, err := pg.Runs(ctx, 30); return err }},
	}
	for _, c := range checks {
		start := time.Now()
		if err := c.run(); err != nil {
			t.Errorf("%s: %v", c.name, err)
		} else {
			t.Logf("ok %-14s (%s)", c.name, time.Since(start).Round(time.Millisecond))
		}
	}
}

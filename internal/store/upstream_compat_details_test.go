package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestUpstreamCompatDetails(t *testing.T) {
	dsn := os.Getenv("MULTICA_COMPAT_DSN")
	if dsn == "" {
		t.Skip("MULTICA_COMPAT_DSN not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pg, err := OpenPostgres(ctx, dsn, true)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer pg.Close()
	id := "00000000-0000-4000-8000-000000000000"
	checks := []struct {
		name string
		run  func() error
	}{
		{"MemberBoard", func() error { _, err := pg.MemberBoard(ctx, id, 30); return err }},
		{"ProjectProgress", func() error { _, err := pg.ProjectProgress(ctx, id); return err }},
		{"RuntimeDetail", func() error { _, err := pg.RuntimeDetail(ctx, id, 30); return err }},
		{"RunDetail", func() error { _, err := pg.RunDetail(ctx, id, 30); return err }},
		{"Feedback", func() error { _, err := pg.Feedback(ctx, FeedbackQuery{Limit: 10}); return err }},
	}
	for _, c := range checks {
		if err := c.run(); err != nil && !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", c.name, err)
		} else {
			t.Logf("ok %s", c.name)
		}
	}
}

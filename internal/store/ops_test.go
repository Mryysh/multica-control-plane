package store

import (
	"testing"
	"time"
)

func TestQueueStatusFollowsOldestWait(t *testing.T) {
	cases := []struct {
		wait time.Duration
		want string
	}{
		{0, OpsStatusOK},
		{4 * time.Minute, OpsStatusOK},
		{QueueWatchAfter, OpsStatusWarn},
		{14 * time.Minute, OpsStatusWarn},
		{QueueBadAfter, OpsStatusBad},
		{2 * time.Hour, OpsStatusBad},
	}
	for _, c := range cases {
		if got := QueueStatus(c.wait); got != c.want {
			t.Errorf("QueueStatus(%s) = %s, want %s", c.wait, got, c.want)
		}
	}
}

func TestCollectStatusUsesLastRunAndError(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		lastRun time.Time
		err     string
		want    string
	}{
		{"刚跑完", now.Add(-2 * time.Minute), "", OpsStatusOK},
		{"略慢", now.Add(-20 * time.Minute), "", OpsStatusWarn},
		{"已停止", now.Add(-45 * time.Minute), "", OpsStatusBad},
		{"报错优先", now.Add(-time.Minute), "rollup failed", OpsStatusBad},
		{"没有状态行", time.Time{}, "", OpsStatusUnknown},
	}
	for _, c := range cases {
		if got := CollectStatus(c.lastRun, c.err, now); got != c.want {
			t.Errorf("%s: CollectStatus = %s, want %s", c.name, got, c.want)
		}
	}
}

func TestCollectStatusClampsFutureRun(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	if got := CollectStatus(now.Add(time.Hour), "", now); got != OpsStatusOK {
		t.Fatalf("未来时间应按 0 处理，得到 %s", got)
	}
}

func TestLagSecondsClampsNegativeAndZero(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	if got := lagSeconds(now, time.Time{}); got != 0 {
		t.Fatalf("空水位应为 0，得到 %d", got)
	}
	if got := lagSeconds(now, now.Add(time.Hour)); got != 0 {
		t.Fatalf("未来时间为负应夹到 0，得到 %d", got)
	}
	if got := lagSeconds(now, now.Add(-90*time.Minute)); got != 5400 {
		t.Fatalf("90 分钟应为 5400 秒，得到 %d", got)
	}
}

func TestDirectFreshnessDoesNotTreatQuietAsFailure(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	old := now.Add(-30 * 24 * time.Hour)
	item := directFreshness(OpsFreshness{Key: "runs"}, &old, now, "最近一条记录在")
	if item.Status != OpsStatusOK {
		t.Fatalf("直写表没有新记录不应判故障，得到 %s", item.Status)
	}
	if item.LagSeconds <= 0 {
		t.Fatal("应给出落后秒数")
	}
	empty := directFreshness(OpsFreshness{Key: "runs"}, nil, now, "最近一条记录在")
	if empty.Status != OpsStatusUnknown || empty.Detail != "还没有任何记录" {
		t.Fatalf("空表应为未知，得到 %+v", empty)
	}
}

func TestTrimDiagnosticStripsNewlinesAndCapsLength(t *testing.T) {
	got := trimDiagnostic("boom\n  at line 2\n")
	if got != "boom at line 2" {
		t.Fatalf("应为单行，得到 %q", got)
	}
	long := make([]rune, 400)
	for i := range long {
		long[i] = '错'
	}
	if n := len([]rune(trimDiagnostic(string(long)))); n != 301 {
		t.Fatalf("应截断到 300 字符加省略号，得到 %d", n)
	}
}

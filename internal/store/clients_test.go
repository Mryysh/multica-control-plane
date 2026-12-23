package store

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestFillClientDays(t *testing.T) {
	today := time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)
	got := fillClientDays([]ClientUsageDay{{Date: "2026-12-15", Users: 3}}, 4, today)
	wantDates := []string{"2026-12-14", "2026-12-15", "2026-12-16", "2026-12-17"}
	if len(got) != len(wantDates) {
		t.Fatalf("len = %d, want %d", len(got), len(wantDates))
	}
	for i, d := range wantDates {
		if got[i].Date != d {
			t.Fatalf("day[%d] = %q, want %q", i, got[i].Date, d)
		}
	}
	if got[1].Users != 3 || got[0].Users != 0 || got[3].Users != 0 {
		t.Fatalf("rows = %+v", got)
	}
}

func TestPostgresClientUsage(t *testing.T) {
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

	u1 := "11111111-1111-1111-1111-111111111111"
	u2 := "22222222-2222-2222-2222-222222222222"
	u3 := "33333333-3333-3333-3333-333333333333"
	ws1 := "eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee"
	mustExec(t, ctx, pg, `INSERT INTO workspace (id, name, slug, created_at) VALUES ($1, '示例空间', 'demo', now())`, ws1)
	mustExec(t, ctx, pg, `INSERT INTO "user" (id, name, email, chinese_name, oa_account, created_at) VALUES
  ($1, '张三(zhangsan)', 'zhangsan@example.com', '张三', 'zhangsan', now()),
  ($2, '李四(lisi)', 'lisi@example.com', '李四', 'lisi', now()),
  ($3, '王五', 'wangwu@example.com', '王五', '', now())`, u1, u2, u3)
	// u1 昨天用旧 Web 版本、今天升级到新版本；同一成员在版本分布里只归到新版本一次，
	// 旧版本仍保留日活记录数。u2 仍停留在旧 Web 版本。workspace 为空的 u2 要正常返回。
	mustExec(t, ctx, pg, `
INSERT INTO client_usage_daily (user_id, client_type, install_id, activity_date, workspace_id, client_version, os, first_active_at, last_active_at, runtime_probed_at, probe_result, runtime_count, online_count, offline_count) VALUES
  ($1, 'web', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', (now() AT TIME ZONE 'UTC')::date - 1, $4::uuid, '0.12.0-custom.0.1.0', 'windows', now() - interval '2 days', now() - interval '1 day', NULL, NULL, NULL, NULL, NULL),
  ($1, 'web', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', (now() AT TIME ZONE 'UTC')::date, $4::uuid, '0.12.0-custom.0.1.4', 'windows', now() - interval '2 hours', now() - interval '30 minutes', NULL, NULL, NULL, NULL, NULL),
  ($1, 'desktop', 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb', (now() AT TIME ZONE 'UTC')::date, $4::uuid, '0.4.43', 'windows', now() - interval '2 hours', now() - interval '20 minutes', now() - interval '20 minutes', 'success', 2, 2, 0),
  ($2, 'web', 'cccccccc-cccc-cccc-cccc-cccccccccccc', (now() AT TIME ZONE 'UTC')::date - 1, NULL, '0.12.0-custom.0.1.0', 'macos', now() - interval '1 day', now() - interval '1 day', now() - interval '1 day', 'error', NULL, NULL, NULL),
  ($3, 'web', 'dddddddd-dddd-dddd-dddd-dddddddddddd', (now() AT TIME ZONE 'UTC')::date - 40, NULL, '0.12.0-custom.0.1.0', 'linux', now() - interval '40 days', now() - interval '40 days', NULL, NULL, NULL, NULL, NULL)
`, u1, u2, u3, ws1)

	report, err := pg.ClientUsage(ctx, 7)
	if err != nil {
		t.Fatalf("client usage: %v", err)
	}
	if len(report.Daily) != 7 {
		t.Fatalf("daily len = %d, want 7", len(report.Daily))
	}
	if report.Totals.ActiveUsers != 2 || report.Totals.ActiveInstalls != 3 || report.Totals.WebUsers != 2 || report.Totals.DesktopUsers != 1 || report.Totals.Rows != 4 {
		t.Fatalf("totals = %+v", report.Totals)
	}
	if report.Totals.LatestActiveAt == nil {
		t.Fatalf("latest_active_at is nil")
	}
	if report.Totals.WebOnlyUsers != 1 || report.Totals.BothUsers != 1 || report.Totals.DesktopOnlyUsers != 0 {
		t.Fatalf("user mix = %+v", report.Totals)
	}
	var dailyWebOnly, dailyBoth int64
	for _, d := range report.Daily {
		dailyWebOnly += d.WebOnly
		dailyBoth += d.Both
		if d.WebOnly+d.Both+d.DesktopOnly != d.Users {
			t.Fatalf("day %s mix = %d, users = %d", d.Date, d.WebOnly+d.Both+d.DesktopOnly, d.Users)
		}
	}
	if dailyWebOnly != 2 || dailyBoth != 1 {
		t.Fatalf("daily mix webOnly=%d both=%d", dailyWebOnly, dailyBoth)
	}
	if report.Probe.Attempts != 2 || report.Probe.Success != 1 || report.Probe.Error != 1 || report.Probe.SuccessRate != 0.5 {
		t.Fatalf("probe = %+v", report.Probe)
	}
	byOS := map[string]ClientUsageBreakdown{}
	for _, b := range report.ByOS {
		byOS[b.Name] = b
	}
	if len(byOS) != 2 || byOS["windows"].Users != 1 || byOS["windows"].Rows != 3 || byOS["macos"].Users != 1 || byOS["macos"].Rows != 1 {
		t.Fatalf("by_os = %+v", report.ByOS)
	}
	if report.LatestVersions["web"] != "0.12.0-custom.0.1.4" || report.LatestVersions["desktop"] != "0.4.43" {
		t.Fatalf("latest versions = %+v", report.LatestVersions)
	}
	if len(report.ByVersion) != 3 {
		t.Fatalf("by_version = %+v", report.ByVersion)
	}
	byVersion := map[string]ClientVersionRow{}
	for _, v := range report.ByVersion {
		byVersion[v.ClientType+"|"+v.Version] = v
	}
	webNew := byVersion["web|0.12.0-custom.0.1.4"]
	if webNew.Users != 1 || webNew.Rows != 1 || webNew.Status != clientVersionStatusLatest || webNew.LastActiveAt == nil {
		t.Fatalf("web new version = %+v", webNew)
	}
	webOld := byVersion["web|0.12.0-custom.0.1.0"]
	if webOld.Users != 1 || webOld.Rows != 2 || webOld.Status != clientVersionStatusOutdated {
		t.Fatalf("web old version = %+v", webOld)
	}
	desktop := byVersion["desktop|0.4.43"]
	if desktop.Users != 1 || desktop.Rows != 1 || desktop.Status != clientVersionStatusLatest {
		t.Fatalf("desktop version = %+v", desktop)
	}
	byUser := map[string]ClientUserRow{}
	for _, u := range report.ByUser {
		byUser[u.UserID] = u
	}
	zhang := byUser[u1]
	if zhang.Name != "张三(zhangsan)" || zhang.OAAccount != "zhangsan" || zhang.ActiveDays != 2 || zhang.Installs != 2 || zhang.WebDays != 2 || zhang.DesktopDays != 1 || zhang.LastActiveAt == nil {
		t.Fatalf("u1 = %+v", zhang)
	}
	if zhang.WebVersion != "0.12.0-custom.0.1.4" || zhang.WebOS != "windows" || zhang.WebOutdated {
		t.Fatalf("u1 web = %+v", zhang)
	}
	if zhang.DesktopVersion != "0.4.43" || zhang.DesktopOS != "windows" || zhang.DesktopOutdated {
		t.Fatalf("u1 desktop = %+v", zhang)
	}
	if len(zhang.Workspaces) != 1 || zhang.Workspaces[0] != "示例空间" || zhang.ProbeAttempts != 1 || zhang.ProbeErrors != 0 {
		t.Fatalf("u1 extras = %+v", zhang)
	}
	li := byUser[u2]
	if li.WebVersion != "0.12.0-custom.0.1.0" || li.WebOS != "macos" || !li.WebOutdated || li.DesktopVersion != "" {
		t.Fatalf("u2 = %+v", li)
	}
	if len(li.Workspaces) != 0 || li.ProbeAttempts != 1 || li.ProbeErrors != 1 {
		t.Fatalf("u2 extras = %+v", li)
	}
	if _, ok := byUser[u3]; ok {
		t.Fatalf("u3 outside window should not be included")
	}
}

func TestDemoClientDailyMix(t *testing.T) {
	report, err := (DemoStore{}).ClientUsage(context.Background(), 30)
	if err != nil {
		t.Fatalf("demo client usage: %v", err)
	}
	totals := report.Totals
	if totals.WebOnlyUsers+totals.BothUsers+totals.DesktopOnlyUsers != totals.ActiveUsers {
		t.Fatalf("totals mix does not sum to active users: %+v", totals)
	}
	for _, d := range report.Daily {
		if d.WebOnly+d.Both+d.DesktopOnly != d.Users {
			t.Fatalf("day %s mix does not sum to users: %+v", d.Date, d)
		}
		if d.WebOnly+d.Both != d.WebUsers || d.Both+d.DesktopOnly != d.DesktopUsers {
			t.Fatalf("day %s mix does not match web/desktop users: %+v", d.Date, d)
		}
	}
}

package store

import (
	"context"
	"time"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

// ClientUsage 给「客户端」页一组稳定的演示数据：活跃成员、Web / 桌面端、OS 与版本分布、探活结果。
// 版本按成员最近使用的版本归属，Web / 桌面端各自合计等于该端活跃成员，方便验证版本下钻与旧版本提示。
func (DemoStore) ClientUsage(_ context.Context, days int) (ClientUsageReport, error) {
	days = usage.ClampDays(days)
	now := time.Now().UTC()
	ago := func(d time.Duration) *time.Time {
		t := now.Add(-d)
		return &t
	}
	daily := make([]ClientUsageDay, 0, days)
	var rowTotal int64
	for i := days - 1; i >= 0; i-- {
		date := now.AddDate(0, 0, -i).Format("2006-01-02")
		users := int64(4 + (i*3)%5)
		desktop := int64(1 + i%3)
		if desktop > users {
			desktop = users
		}
		both := desktop - 1
		if both < 0 {
			both = 0
		}
		desktopOnly := desktop - both
		// 互斥三段相加等于当日活跃成员：webOnly = users - both - desktopOnly = users - desktop
		webOnly := users - desktop
		rowTotal += users
		daily = append(daily, ClientUsageDay{
			Date: date, Users: users, WebUsers: webOnly + both, DesktopUsers: desktop, Installs: users + 1,
			WebOnly: webOnly, Both: both, DesktopOnly: desktopOnly,
		})
	}

	latest := now.Add(-6 * time.Minute)
	users := []ClientUserRow{
		{UserID: "u-1", Name: "张三", Email: "zhangsan@example.com", OAAccount: "zhangsan", ActiveDays: 21, Installs: 3, WebDays: 21, DesktopDays: 12, LastActiveAt: ago(15 * time.Minute), WebVersion: "0.12.0-custom.0.1.4", WebOS: "windows", DesktopVersion: "0.12.0-custom.0.1.3", DesktopOS: "windows", Workspaces: []string{"示例工作区 A", "示例工作区 B"}, ProbeAttempts: 5},
		{UserID: "u-2", Name: "李四", Email: "lisi@example.com", OAAccount: "lisi", ActiveDays: 17, Installs: 2, WebDays: 15, DesktopDays: 8, LastActiveAt: ago(2 * time.Hour), WebVersion: "0.12.0-custom.0.1.0", WebOS: "windows", DesktopVersion: "0.12.0-custom.0.1.0", DesktopOS: "macos", Workspaces: []string{"示例工作区 B"}, ProbeAttempts: 3},
		{UserID: "u-3", Name: "王五", Email: "wangwu@example.com", OAAccount: "wangwu", ActiveDays: 9, Installs: 1, WebDays: 9, LastActiveAt: ago(26 * time.Hour), WebVersion: "0.9.0-custom.0.1.2", WebOS: "linux", Workspaces: []string{"示例工作区 C"}, ProbeAttempts: 2, ProbeErrors: 1},
		{UserID: "u-4", Name: "赵六", Email: "zhaoliu@example.com", OAAccount: "zhaoliu", ActiveDays: 3, Installs: 1, WebDays: 2, DesktopDays: 2, LastActiveAt: ago(4 * 24 * time.Hour), WebVersion: "0.12.0-custom.0.1.4", WebOS: "macos", DesktopVersion: "0.9.1-custom.0.1.0-Beta-V2", DesktopOS: "windows", Workspaces: []string{"示例工作区 D"}},
		{UserID: "u-5", Name: "孙七", Email: "sunqi@example.com", OAAccount: "sunqi", ActiveDays: 12, Installs: 1, WebDays: 12, LastActiveAt: ago(time.Hour), WebVersion: "0.12.0-custom.0.1.4", WebOS: "windows", Workspaces: []string{"示例工作区 A"}, ProbeAttempts: 2},
		{UserID: "u-6", Name: "周八", Email: "zhouba@example.com", OAAccount: "zhouba", ActiveDays: 8, Installs: 1, DesktopDays: 8, LastActiveAt: ago(3 * time.Hour), DesktopVersion: "0.12.0-custom.0.1.3", DesktopOS: "macos", Workspaces: []string{"示例工作区 B"}, ProbeAttempts: 3},
		{UserID: "u-7", Name: "吴九", Email: "wujiu@example.com", OAAccount: "wujiu", ActiveDays: 14, Installs: 2, WebDays: 14, DesktopDays: 6, LastActiveAt: ago(5 * time.Hour), WebVersion: "0.12.0-custom.0.1.4", WebOS: "windows", DesktopVersion: "0.12.0-custom.0.1.3", DesktopOS: "windows", Workspaces: []string{"示例工作区 A"}, ProbeAttempts: 4},
		{UserID: "u-8", Name: "郑十", Email: "zhengshi@example.com", OAAccount: "zhengshi", ActiveDays: 5, Installs: 1, WebDays: 5, LastActiveAt: ago(2 * 24 * time.Hour), WebVersion: "0.12.0-custom.0.1.0", WebOS: "windows", Workspaces: []string{"示例工作区 D"}},
	}

	byVersion := []ClientVersionRow{
		{ClientType: "web", Version: "0.12.0-custom.0.1.4", Users: 4, Rows: 96, LastActiveAt: ago(15 * time.Minute)},
		{ClientType: "desktop", Version: "0.12.0-custom.0.1.3", Users: 3, Rows: 28, LastActiveAt: ago(15 * time.Minute)},
		{ClientType: "web", Version: "0.12.0-custom.0.1.0", Users: 2, Rows: 24, LastActiveAt: ago(2 * 24 * time.Hour)},
		{ClientType: "desktop", Version: "0.12.0-custom.0.1.0", Users: 1, Rows: 16, LastActiveAt: ago(2 * time.Hour)},
		{ClientType: "web", Version: "0.9.0-custom.0.1.2", Users: 1, Rows: 18, LastActiveAt: ago(26 * time.Hour)},
		{ClientType: "desktop", Version: "0.9.1-custom.0.1.0-Beta-V2", Users: 1, Rows: 8, LastActiveAt: ago(4 * 24 * time.Hour)},
	}
	latestVersions := annotateClientVersions(byVersion)
	for i := range users {
		users[i].WebOutdated = clientVersionOutdated(users[i].WebVersion, latestVersions["web"])
		users[i].DesktopOutdated = clientVersionOutdated(users[i].DesktopVersion, latestVersions["desktop"])
	}

	return ClientUsageReport{
		ActiveWindowDays: days,
		Totals: ClientUsageTotals{
			ActiveUsers: 8, ActiveInstalls: 12, WebUsers: 7, DesktopUsers: 5, Rows: rowTotal,
			WebOnlyUsers: 3, BothUsers: 4, DesktopOnlyUsers: 1,
			LatestActiveAt: &latest,
		},
		Daily: daily,
		ByOS: []ClientUsageBreakdown{
			{Name: "windows", Users: 6, Rows: 120},
			{Name: "macos", Users: 3, Rows: 80},
			{Name: "linux", Users: 1, Rows: 12},
		},
		ByVersion:      byVersion,
		LatestVersions: latestVersions,
		ByUser:         users,
		Probe:          ClientProbeSummary{Attempts: 19, Success: 18, Error: 1, SuccessRate: 18.0 / 19.0},
	}, nil
}

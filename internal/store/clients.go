package store

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

// ClientUsageReport 是「客户端」页数据：窗口内谁在用 Multica 客户端、用什么端与版本、运行时探活情况。
// 数据源 client_usage_daily 的 activity_date 由主服务按 UTC 自然日写入，因此窗口与每日序列都按 UTC 日期。
type ClientUsageReport struct {
	ActiveWindowDays int                    `json:"active_window_days"`
	GeneratedAt      time.Time              `json:"generated_at"`
	Totals           ClientUsageTotals      `json:"totals"`
	Daily            []ClientUsageDay       `json:"daily"`
	ByOS             []ClientUsageBreakdown `json:"by_os"`
	ByVersion        []ClientVersionRow     `json:"by_version"`
	// LatestVersions 各客户端类型窗口内观察到的最高可比较版本，用于展示基线与判断旧版本。
	LatestVersions map[string]string  `json:"latest_versions,omitempty"`
	ByUser         []ClientUserRow    `json:"by_user"`
	Probe          ClientProbeSummary `json:"probe"`
}

type ClientUsageTotals struct {
	ActiveUsers int64 `json:"active_users"`
	// ActiveInstalls 是窗口内活跃的不同客户端安装数（按 install_id 去重）：
	// 同一浏览器或桌面端安装各计 1 个，同一人可有多个。
	ActiveInstalls int64 `json:"active_installs"`
	WebUsers       int64 `json:"web_users"`
	DesktopUsers   int64 `json:"desktop_users"`
	// 按成员去重后的互斥构成：仅 Web / 双端 / 仅桌面端，三者之和 = ActiveUsers。
	WebOnlyUsers     int64      `json:"web_only_users"`
	BothUsers        int64      `json:"both_users"`
	DesktopOnlyUsers int64      `json:"desktop_only_users"`
	Rows             int64      `json:"rows"`
	LatestActiveAt   *time.Time `json:"latest_active_at,omitempty"`
}

type ClientUsageDay struct {
	Date         string `json:"date"`
	Users        int64  `json:"users"`
	WebUsers     int64  `json:"web_users"`
	DesktopUsers int64  `json:"desktop_users"`
	// 当天按成员去重后的互斥构成：仅 Web / 双端 / 仅桌面端，三者之和 = Users。
	WebOnly     int64 `json:"web_only"`
	Both        int64 `json:"both"`
	DesktopOnly int64 `json:"desktop_only"`
	// Installs 是当天活跃的不同客户端安装数（按 install_id 去重）。
	Installs int64 `json:"installs"`
}

type ClientUsageBreakdown struct {
	Name  string `json:"name"`
	Users int64  `json:"users"`
	Rows  int64  `json:"rows"`
}

type ClientVersionRow struct {
	ClientType string `json:"client_type"`
	Version    string `json:"version"`
	// Users 按成员窗口内最后使用的版本归属，同一成员每个端只计一次，可按端加总为活跃成员。
	Users int64 `json:"users"`
	// Rows 是窗口内该版本出现的日活记录数（保留历史使用量，同一人跨版本会计入各自版本）。
	Rows         int64      `json:"rows"`
	Status       string     `json:"status"`
	LastActiveAt *time.Time `json:"last_active_at,omitempty"`
}

type ClientUserRow struct {
	UserID     string `json:"user_id"`
	Name       string `json:"name"`
	Email      string `json:"email,omitempty"`
	OAAccount  string `json:"oa_account,omitempty"`
	ActiveDays int64  `json:"active_days"`
	// Installs 是窗口内活跃的不同客户端安装数（按 install_id 去重）。
	Installs        int64      `json:"installs"`
	WebDays         int64      `json:"web_days"`
	DesktopDays     int64      `json:"desktop_days"`
	LastActiveAt    *time.Time `json:"last_active_at,omitempty"`
	WebVersion      string     `json:"web_version,omitempty"`
	WebOS           string     `json:"web_os,omitempty"`
	WebOutdated     bool       `json:"web_outdated,omitempty"`
	DesktopVersion  string     `json:"desktop_version,omitempty"`
	DesktopOS       string     `json:"desktop_os,omitempty"`
	DesktopOutdated bool       `json:"desktop_outdated,omitempty"`
	Workspaces      []string   `json:"workspaces,omitempty"`
	ProbeAttempts   int64      `json:"probe_attempts"`
	ProbeErrors     int64      `json:"probe_errors"`
}

// ClientProbeSummary 是客户端运行时探活的成功情况（只统计上报了 probe_result 的行）。
type ClientProbeSummary struct {
	Attempts    int64   `json:"attempts"`
	Success     int64   `json:"success"`
	Error       int64   `json:"error"`
	SuccessRate float64 `json:"success_rate"`
}

const clientUsageWindow = "activity_date >= (now() AT TIME ZONE 'UTC')::date - ($1::int - 1)"

// 成员最近一次客户端记录的排序：日期新优先，其次最近活跃时间、记录写入时间，
// 再以 install_id 与版本号兜底，保证同一成员每个端只归属到一个版本（by_version / by_user 同口径）。
const clientLatestOrder = `activity_date DESC, last_active_at DESC NULLS LAST, created_at DESC NULLS LAST, install_id::text DESC NULLS LAST, COALESCE(NULLIF(TRIM(client_version), ''), '(未知)') DESC`

// ClientUsage 汇总窗口内的客户端活跃。表不存在（旧库没有 207 迁移）时按无数据返回，不影响页面其余部分。
func (p *Postgres) ClientUsage(ctx context.Context, days int) (ClientUsageReport, error) {
	days = usage.ClampDays(days)
	out := ClientUsageReport{
		ActiveWindowDays: days,
		Daily:            []ClientUsageDay{},
		ByOS:             []ClientUsageBreakdown{},
		ByVersion:        []ClientVersionRow{},
		ByUser:           []ClientUserRow{},
	}
	var latest *time.Time
	err := p.pool.QueryRow(ctx, `
SELECT COUNT(DISTINCT user_id)::bigint,
       COUNT(DISTINCT install_id)::bigint,
       COUNT(DISTINCT user_id) FILTER (WHERE client_type = 'web')::bigint,
       COUNT(DISTINCT user_id) FILTER (WHERE client_type = 'desktop')::bigint,
       COUNT(*)::bigint,
       MAX(last_active_at),
       COUNT(*) FILTER (WHERE probe_result IS NOT NULL)::bigint,
       COUNT(*) FILTER (WHERE probe_result = 'success')::bigint,
       COUNT(*) FILTER (WHERE probe_result = 'error')::bigint
FROM client_usage_daily
WHERE `+clientUsageWindow, days).Scan(
		&out.Totals.ActiveUsers, &out.Totals.ActiveInstalls, &out.Totals.WebUsers, &out.Totals.DesktopUsers,
		&out.Totals.Rows, &latest, &out.Probe.Attempts, &out.Probe.Success, &out.Probe.Error,
	)
	if err != nil {
		if isMissingRelationOrColumn(err) {
			out.Daily = fillClientDays(out.Daily, days, time.Now().UTC())
			return out, nil
		}
		return ClientUsageReport{}, fmt.Errorf("client usage totals: %w", err)
	}
	out.Totals.LatestActiveAt = latest
	if out.Probe.Attempts > 0 {
		out.Probe.SuccessRate = float64(out.Probe.Success) / float64(out.Probe.Attempts)
	}

	// 成员互斥构成：同一成员在窗口内同时用过 Web 与桌面端计为「双端」，
	// 三段相加等于活跃成员，堆叠占比才不会超过 100%。
	err = p.pool.QueryRow(ctx, `
WITH per_user AS (
  SELECT user_id,
         BOOL_OR(client_type = 'web') AS web,
         BOOL_OR(client_type = 'desktop') AS desktop
  FROM client_usage_daily
  WHERE `+clientUsageWindow+`
  GROUP BY user_id
)
SELECT COUNT(*) FILTER (WHERE web AND NOT desktop)::bigint,
       COUNT(*) FILTER (WHERE web AND desktop)::bigint,
       COUNT(*) FILTER (WHERE desktop AND NOT web)::bigint
FROM per_user`, days).Scan(&out.Totals.WebOnlyUsers, &out.Totals.BothUsers, &out.Totals.DesktopOnlyUsers)
	if err != nil {
		return ClientUsageReport{}, fmt.Errorf("client usage user mix: %w", err)
	}

	rows, err := p.pool.Query(ctx, `
SELECT activity_date::text,
       COUNT(DISTINCT user_id)::bigint,
       COUNT(DISTINCT user_id) FILTER (WHERE client_type = 'web')::bigint,
       COUNT(DISTINCT user_id) FILTER (WHERE client_type = 'desktop')::bigint,
       COUNT(DISTINCT install_id)::bigint
FROM client_usage_daily
WHERE `+clientUsageWindow+`
GROUP BY 1
ORDER BY 1`, days)
	if err != nil {
		return ClientUsageReport{}, fmt.Errorf("client usage daily: %w", err)
	}
	daily := make([]ClientUsageDay, 0)
	for rows.Next() {
		var d ClientUsageDay
		if err := rows.Scan(&d.Date, &d.Users, &d.WebUsers, &d.DesktopUsers, &d.Installs); err != nil {
			rows.Close()
			return ClientUsageReport{}, err
		}
		daily = append(daily, d)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ClientUsageReport{}, err
	}
	rows.Close()

	// 每日互斥构成：供「每日活跃成员构成」堆叠柱使用。
	exclusive := map[string][3]int64{}
	erows, err := p.pool.Query(ctx, `
WITH per_user_day AS (
  SELECT activity_date, user_id,
         BOOL_OR(client_type = 'web') AS web,
         BOOL_OR(client_type = 'desktop') AS desktop
  FROM client_usage_daily
  WHERE `+clientUsageWindow+`
  GROUP BY 1, 2
)
SELECT activity_date::text,
       COUNT(*) FILTER (WHERE web AND NOT desktop)::bigint,
       COUNT(*) FILTER (WHERE web AND desktop)::bigint,
       COUNT(*) FILTER (WHERE desktop AND NOT web)::bigint
FROM per_user_day
GROUP BY 1`, days)
	if err != nil {
		return ClientUsageReport{}, fmt.Errorf("client usage daily mix: %w", err)
	}
	for erows.Next() {
		var date string
		var webOnly, both, desktopOnly int64
		if err := erows.Scan(&date, &webOnly, &both, &desktopOnly); err != nil {
			erows.Close()
			return ClientUsageReport{}, err
		}
		exclusive[date] = [3]int64{webOnly, both, desktopOnly}
	}
	if err := erows.Err(); err != nil {
		erows.Close()
		return ClientUsageReport{}, err
	}
	erows.Close()
	for i := range daily {
		if mix, ok := exclusive[daily[i].Date]; ok {
			daily[i].WebOnly, daily[i].Both, daily[i].DesktopOnly = mix[0], mix[1], mix[2]
		}
	}
	out.Daily = fillClientDays(daily, days, time.Now().UTC())

	rows, err = p.pool.Query(ctx, `
SELECT COALESCE(NULLIF(TRIM(os), ''), '(未知)'), COUNT(DISTINCT user_id)::bigint, COUNT(*)::bigint
FROM client_usage_daily
WHERE `+clientUsageWindow+`
GROUP BY 1
ORDER BY 2 DESC, 1`, days)
	if err != nil {
		return ClientUsageReport{}, fmt.Errorf("client usage by os: %w", err)
	}
	for rows.Next() {
		var b ClientUsageBreakdown
		if err := rows.Scan(&b.Name, &b.Users, &b.Rows); err != nil {
			rows.Close()
			return ClientUsageReport{}, err
		}
		out.ByOS = append(out.ByOS, b)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ClientUsageReport{}, err
	}
	rows.Close()

	rows, err = p.pool.Query(ctx, `
WITH latest AS (
  SELECT DISTINCT ON (user_id, client_type)
         user_id::text AS user_key,
         client_type,
         COALESCE(NULLIF(TRIM(client_version), ''), '(未知)') AS version,
         last_active_at
  FROM client_usage_daily
  WHERE `+clientUsageWindow+`
  ORDER BY user_id, client_type, `+clientLatestOrder+`
),
per_user AS (
  SELECT client_type, version, COUNT(*)::bigint AS users, MAX(last_active_at) AS last_active_at
  FROM latest
  GROUP BY client_type, version
),
version_rows AS (
  SELECT client_type, COALESCE(NULLIF(TRIM(client_version), ''), '(未知)') AS version, COUNT(*)::bigint AS rows
  FROM client_usage_daily
  WHERE `+clientUsageWindow+`
  GROUP BY 1, 2
)
SELECT p.client_type, p.version, p.users, COALESCE(v.rows, 0)::bigint, p.last_active_at
FROM per_user p
LEFT JOIN version_rows v ON v.client_type = p.client_type AND v.version = p.version
ORDER BY CASE p.client_type WHEN 'web' THEN 0 WHEN 'desktop' THEN 1 ELSE 2 END, p.users DESC, p.version ASC
`, days)
	if err != nil {
		return ClientUsageReport{}, fmt.Errorf("client usage by version: %w", err)
	}
	for rows.Next() {
		var v ClientVersionRow
		if err := rows.Scan(&v.ClientType, &v.Version, &v.Users, &v.Rows, &v.LastActiveAt); err != nil {
			rows.Close()
			return ClientUsageReport{}, err
		}
		out.ByVersion = append(out.ByVersion, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ClientUsageReport{}, err
	}
	rows.Close()
	out.LatestVersions = annotateClientVersions(out.ByVersion)

	rows, err = p.pool.Query(ctx, `
SELECT c.user_id::text,
       COALESCE(MAX(NULLIF(TRIM(u.name), '')), MAX(NULLIF(TRIM(to_jsonb(u)->>'chinese_name'), '')), MAX(u.email), c.user_id::text),
       COALESCE(MAX(u.email), ''),
       COALESCE(MAX(NULLIF(TRIM(to_jsonb(u)->>'oa_account'), '')), ''),
       COUNT(DISTINCT c.activity_date)::bigint,
       COUNT(DISTINCT c.install_id)::bigint,
       COUNT(DISTINCT c.activity_date) FILTER (WHERE c.client_type = 'web')::bigint,
       COUNT(DISTINCT c.activity_date) FILTER (WHERE c.client_type = 'desktop')::bigint,
       MAX(c.last_active_at),
       COUNT(*) FILTER (WHERE c.probe_result IS NOT NULL)::bigint,
       COUNT(*) FILTER (WHERE c.probe_result = 'error')::bigint,
       COALESCE(ARRAY_AGG(DISTINCT NULLIF(TRIM(w.name), '')) FILTER (WHERE NULLIF(TRIM(w.name), '') IS NOT NULL), '{}') AS workspaces
FROM client_usage_daily c
LEFT JOIN "user" u ON u.id = c.user_id
LEFT JOIN workspace w ON w.id::text = c.workspace_id::text
WHERE `+clientUsageWindow+`
GROUP BY c.user_id
ORDER BY 5 DESC, 9 DESC NULLS LAST, 2
`, days)
	if err != nil {
		return ClientUsageReport{}, fmt.Errorf("client usage by user: %w", err)
	}
	for rows.Next() {
		var u ClientUserRow
		if err := rows.Scan(&u.UserID, &u.Name, &u.Email, &u.OAAccount, &u.ActiveDays, &u.Installs, &u.WebDays, &u.DesktopDays, &u.LastActiveAt, &u.ProbeAttempts, &u.ProbeErrors, &u.Workspaces); err != nil {
			rows.Close()
			return ClientUsageReport{}, err
		}
		sort.Strings(u.Workspaces)
		out.ByUser = append(out.ByUser, u)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ClientUsageReport{}, err
	}
	rows.Close()

	if len(out.ByUser) > 0 {
		index := make(map[string]*ClientUserRow, len(out.ByUser))
		for i := range out.ByUser {
			index[out.ByUser[i].UserID] = &out.ByUser[i]
		}
		rows, err = p.pool.Query(ctx, `
SELECT DISTINCT ON (user_id, client_type)
       user_id::text,
       client_type,
       COALESCE(NULLIF(TRIM(client_version), ''), '(未知)') AS version,
       COALESCE(NULLIF(TRIM(os), ''), '(未知)') AS os
FROM client_usage_daily
WHERE `+clientUsageWindow+`
ORDER BY user_id, client_type, `+clientLatestOrder+`
`, days)
		if err != nil {
			return ClientUsageReport{}, fmt.Errorf("client usage user versions: %w", err)
		}
		for rows.Next() {
			var userID, clientType, version, osName string
			if err := rows.Scan(&userID, &clientType, &version, &osName); err != nil {
				rows.Close()
				return ClientUsageReport{}, err
			}
			u := index[userID]
			if u == nil {
				continue
			}
			switch clientType {
			case "web":
				u.WebVersion, u.WebOS = version, osName
			case "desktop":
				u.DesktopVersion, u.DesktopOS = version, osName
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return ClientUsageReport{}, err
		}
		rows.Close()

		latestWeb := out.LatestVersions["web"]
		latestDesktop := out.LatestVersions["desktop"]
		for i := range out.ByUser {
			u := &out.ByUser[i]
			u.WebOutdated = clientVersionOutdated(u.WebVersion, latestWeb)
			u.DesktopOutdated = clientVersionOutdated(u.DesktopVersion, latestDesktop)
		}
	}
	return out, nil
}

// fillClientDays 把窗口内缺失的 UTC 日期补成 0，横轴连续；today 传 UTC 当天。
func fillClientDays(rows []ClientUsageDay, days int, today time.Time) []ClientUsageDay {
	byDate := make(map[string]ClientUsageDay, len(rows))
	for _, r := range rows {
		byDate[r.Date] = r
	}
	start := today.UTC().AddDate(0, 0, -(days - 1))
	out := make([]ClientUsageDay, 0, days)
	for i := 0; i < days; i++ {
		date := start.AddDate(0, 0, i).Format("2006-01-02")
		row, ok := byDate[date]
		if !ok {
			row = ClientUsageDay{Date: date}
		}
		out = append(out, row)
	}
	return out
}

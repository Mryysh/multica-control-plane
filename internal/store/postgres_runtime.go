package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

func (p *Postgres) loadRuntimeFleet(ctx context.Context) (RuntimeFleet, error) {
	var f RuntimeFleet
	// 与 Runtimes() 列表共用同一批登记（JOIN workspace）和实例键（provider 统一 LOWER(TRIM)），
	// 避免同一份 agent_runtime 在总览与运行时页出现两个台数；按供应商台数从同一批行累加，
	// 保证 sum(by_provider) == total。
	rows, err := p.pool.Query(ctx, `
SELECT r.id::text, COALESCE(r.daemon_id, ''), LOWER(TRIM(COALESCE(r.provider, ''))), COALESCE(r.profile_id::text, ''),
       COALESCE(r.runtime_mode, ''), COALESCE(r.status, '')
FROM agent_runtime r
JOIN workspace w ON w.id = r.workspace_id
`)
	if err != nil {
		if isMissingRelationOrColumn(err) {
			return RuntimeFleet{ByProvider: []NamedCount{}}, nil
		}
		return RuntimeFleet{}, fmt.Errorf("runtime fleet: %w", err)
	}
	defer rows.Close()
	onlineSeen := map[string]bool{}
	seen := map[string]bool{}
	byProvider := map[string]int64{}
	providerOrder := make([]string, 0)
	for rows.Next() {
		var id, daemonID, provider, profileID, mode, status string
		if err := rows.Scan(&id, &daemonID, &provider, &profileID, &mode, &status); err != nil {
			return RuntimeFleet{}, err
		}
		f.Registrations++
		key := runtimeInstanceKey(id, daemonID, provider, profileID)
		if !seen[key] {
			seen[key] = true
			f.Total++
			switch usage.DeployType(mode) {
			case usage.DeployCloudService:
				f.CloudService++
			case usage.DeployCloud:
				f.Cloud++
			default:
				f.Local++
			}
			providerName := provider
			if providerName == "" {
				providerName = "(unknown)"
			}
			if _, ok := byProvider[providerName]; !ok {
				providerOrder = append(providerOrder, providerName)
			}
			byProvider[providerName]++
		}
		if status == "online" && !onlineSeen[key] {
			onlineSeen[key] = true
			f.Online++
		}
	}
	if err := rows.Err(); err != nil {
		return RuntimeFleet{}, err
	}
	f.Offline = f.Total - f.Online
	f.ByProvider = make([]NamedCount, 0, len(providerOrder))
	for _, name := range providerOrder {
		f.ByProvider = append(f.ByProvider, NamedCount{Name: name, Count: byProvider[name]})
	}
	sort.SliceStable(f.ByProvider, func(i, j int) bool {
		if f.ByProvider[i].Count != f.ByProvider[j].Count {
			return f.ByProvider[i].Count > f.ByProvider[j].Count
		}
		return f.ByProvider[i].Name < f.ByProvider[j].Name
	})
	return f, nil
}

func (p *Postgres) attachCacheHits(ctx context.Context, days int, f *RuntimeFleet) error {
	overall, byProv, err := p.loadCacheHits(ctx, days)
	if err != nil {
		if isMissingRelationOrColumn(err) {
			return nil
		}
		return err
	}
	f.CacheHitRate = overall
	for i := range f.ByProvider {
		if rate, ok := byProv[f.ByProvider[i].Name]; ok {
			f.ByProvider[i].CacheHitRate = rate
		}
	}
	return nil
}

func (p *Postgres) loadCacheHits(ctx context.Context, days int) (float64, map[string]float64, error) {
	byProv, err := p.loadCacheHitsFrom(ctx, `
SELECT LOWER(COALESCE(NULLIF(TRIM(provider), ''), '(unknown)')),
       COALESCE(SUM(cache_read_tokens), 0)::bigint,
       COALESCE(SUM(input_tokens), 0)::bigint,
       COALESCE(SUM(cache_write_tokens), 0)::bigint
FROM task_usage_hourly
WHERE bucket_hour >= $1::timestamptz
GROUP BY 1
`, cutoff(days))
	if err != nil {
		if !isMissingRelationOrColumn(err) {
			return 0, nil, fmt.Errorf("cache hit hourly: %w", err)
		}
		byProv, err = p.loadCacheHitsFrom(ctx, `
SELECT LOWER(COALESCE(NULLIF(TRIM(provider), ''), '(unknown)')),
       COALESCE(SUM(cache_read_tokens), 0)::bigint,
       COALESCE(SUM(input_tokens), 0)::bigint,
       COALESCE(SUM(cache_write_tokens), 0)::bigint
FROM task_usage
WHERE created_at >= $1::timestamptz
GROUP BY 1
`, cutoff(days))
		if err != nil {
			return 0, nil, fmt.Errorf("cache hit raw: %w", err)
		}
	}
	var input, cacheRead, cacheWrite int64
	for _, v := range byProv {
		input += v.input
		cacheRead += v.cacheRead
		cacheWrite += v.cacheWrite
	}
	out := make(map[string]float64, len(byProv))
	for name, v := range byProv {
		out[name] = usage.CacheHitRate(v.input, v.cacheRead, v.cacheWrite)
	}
	return usage.CacheHitRate(input, cacheRead, cacheWrite), out, nil
}

type cacheHitAcc struct {
	input      int64
	cacheRead  int64
	cacheWrite int64
}

func (p *Postgres) loadCacheHitsFrom(ctx context.Context, q string, since time.Time) (map[string]cacheHitAcc, error) {
	rows, err := p.pool.Query(ctx, q, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]cacheHitAcc)
	for rows.Next() {
		var name string
		var acc cacheHitAcc
		if err := rows.Scan(&name, &acc.cacheRead, &acc.input, &acc.cacheWrite); err != nil {
			return nil, err
		}
		out[name] = acc
	}
	return out, rows.Err()
}

func (p *Postgres) loadDurationBuckets(ctx context.Context, days int) ([]DurationBucket, error) {
	out := emptyDurationBuckets()
	rows, err := p.pool.Query(ctx, `
SELECT
  CASE
    WHEN sec < 60 THEN 'lt1m'
    WHEN sec < 300 THEN '1to5m'
    WHEN sec < 900 THEN '5to15m'
    WHEN sec < 3600 THEN '15to60m'
    ELSE 'gt1h'
  END,
  COUNT(*)::bigint,
  COALESCE(SUM(sec), 0)::bigint
FROM (
  SELECT EXTRACT(EPOCH FROM (completed_at - started_at)) AS sec
  FROM agent_task_queue
  WHERE status IN ('completed', 'failed', 'cancelled')
    AND started_at IS NOT NULL
    AND completed_at IS NOT NULL
    AND completed_at >= $1::timestamptz
) t
GROUP BY 1
`, cutoff(days))
	if err != nil {
		if isMissingRelationOrColumn(err) {
			return out, nil
		}
		return nil, fmt.Errorf("duration buckets: %w", err)
	}
	defer rows.Close()
	byKey := map[string]DurationBucket{}
	for _, b := range out {
		byKey[b.Key] = b
	}
	for rows.Next() {
		var key string
		var count, seconds int64
		if err := rows.Scan(&key, &count, &seconds); err != nil {
			return nil, err
		}
		b := byKey[key]
		b.Key = key
		b.Count = count
		b.Seconds = seconds
		byKey[key] = b
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, b := range out {
		if got, ok := byKey[b.Key]; ok {
			out[i] = got
			if out[i].Label == "" {
				out[i].Label = b.Label
			}
		}
	}
	return out, nil
}

// ── 运行时页 ──────────────────────────────────────────────

// runtimeRowsSQL 是运行时清单 / 单条的公共投影。custom_name 与 visibility 是较新的列，
// 老库缺列时由 runtimeRowsSQLFallback 提供同序的结果。
// tool_version 是 agent 自己的 CLI 工具版本（Claude Code / Codex / Cursor…），
// 与 cli_version（Multica 守护进程版本，同一台机器上所有运行时相同）分开取：
// 两者混在一起会让版本分布看不出谁是谁。
const runtimeRowsSQL = `
SELECT r.id::text,
       COALESCE(NULLIF(TRIM(to_jsonb(r)->>'custom_name'), ''), NULLIF(TRIM(r.name), ''), r.id::text),
       COALESCE(r.name, ''),
       r.workspace_id::text, w.name,
       COALESCE(r.owner_id::text, ''), COALESCE(NULLIF(u.name, ''), u.email, ''),
       LOWER(TRIM(COALESCE(r.provider, ''))), r.runtime_mode, r.status,
       COALESCE(r.device_info, ''), COALESCE(r.metadata->>'cli_version', ''),
       COALESCE(r.daemon_id, ''), COALESCE(to_jsonb(r)->>'profile_id', ''), COALESCE(to_jsonb(r)->>'visibility', ''),
       COALESCE(to_jsonb(r)->>'custom_diy_name', ''), COALESCE((to_jsonb(r)->>'max_concurrent_tasks')::bigint, 0),
       COALESCE(ARRAY(
         SELECT sid FROM jsonb_array_elements_text(
           CASE WHEN jsonb_typeof(to_jsonb(r)->'shared_with') = 'array' THEN to_jsonb(r)->'shared_with' ELSE '[]'::jsonb END
         ) AS shared(sid) ORDER BY 1
       ), '{}'),
       COALESCE(ARRAY(
         SELECT COALESCE(NULLIF(TRIM(to_jsonb(u2)->>'chinese_name'), ''), NULLIF(TRIM(u2.name), ''), u2.email, sid)
         FROM jsonb_array_elements_text(
           CASE WHEN jsonb_typeof(to_jsonb(r)->'shared_with') = 'array' THEN to_jsonb(r)->'shared_with' ELSE '[]'::jsonb END
         ) AS shared(sid)
         LEFT JOIN "user" u2 ON u2.id::text = sid
         ORDER BY 1
       ), '{}'),
       r.last_seen_at, r.created_at,
       (SELECT COUNT(*) FROM agent a
         WHERE a.runtime_id = r.id AND a.kind = 'user' AND a.archived_at IS NULL)::bigint,
       COALESCE(r.metadata->>'version', '')
FROM agent_runtime r
JOIN workspace w ON w.id = r.workspace_id
LEFT JOIN "user" u ON u.id = r.owner_id
`

const runtimeRowsSQLFallback = `
SELECT r.id::text,
       COALESCE(NULLIF(TRIM(to_jsonb(r)->>'custom_name'), ''), NULLIF(TRIM(r.name), ''), r.id::text),
       COALESCE(r.name, ''),
       r.workspace_id::text, w.name,
       COALESCE(r.owner_id::text, ''), COALESCE(NULLIF(u.name, ''), u.email, ''),
       LOWER(TRIM(COALESCE(r.provider, ''))), r.runtime_mode, r.status,
       COALESCE(r.device_info, ''), COALESCE(r.metadata->>'cli_version', ''),
       COALESCE(r.daemon_id, ''), COALESCE(to_jsonb(r)->>'profile_id', ''), COALESCE(to_jsonb(r)->>'visibility', ''),
       COALESCE(to_jsonb(r)->>'custom_diy_name', ''), COALESCE((to_jsonb(r)->>'max_concurrent_tasks')::bigint, 0),
       COALESCE(ARRAY(
         SELECT sid FROM jsonb_array_elements_text(
           CASE WHEN jsonb_typeof(to_jsonb(r)->'shared_with') = 'array' THEN to_jsonb(r)->'shared_with' ELSE '[]'::jsonb END
         ) AS shared(sid) ORDER BY 1
       ), '{}'),
       COALESCE(ARRAY(
         SELECT COALESCE(NULLIF(TRIM(to_jsonb(u2)->>'chinese_name'), ''), NULLIF(TRIM(u2.name), ''), u2.email, sid)
         FROM jsonb_array_elements_text(
           CASE WHEN jsonb_typeof(to_jsonb(r)->'shared_with') = 'array' THEN to_jsonb(r)->'shared_with' ELSE '[]'::jsonb END
         ) AS shared(sid)
         LEFT JOIN "user" u2 ON u2.id::text = sid
         ORDER BY 1
       ), '{}'),
       r.last_seen_at, r.created_at,
       (SELECT COUNT(*) FROM agent a
         WHERE a.runtime_id = r.id AND a.kind = 'user' AND a.archived_at IS NULL)::bigint,
       COALESCE(r.metadata->>'version', '')
FROM agent_runtime r
JOIN workspace w ON w.id = r.workspace_id
LEFT JOIN "user" u ON u.id = r.owner_id
`

func queryRuntimeRows(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, sql string, args ...any) ([]RuntimeRow, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RuntimeRow, 0)
	for rows.Next() {
		var r RuntimeRow
		if err := rows.Scan(
			&r.ID, &r.Name, &r.Hostname, &r.WorkspaceID, &r.Workspace,
			&r.OwnerID, &r.Owner, &r.Provider, &r.Mode, &r.Status,
			&r.Device, &r.Version, &r.DaemonID, &r.ProfileID, &r.Visibility,
			&r.CustomDiyName, &r.MaxConcurrentTasks, &r.SharedWith, &r.SharedWithNames,
			&r.LastSeenAt, &r.CreatedAt, &r.AgentCount, &r.ToolVersion,
		); err != nil {
			return nil, err
		}
		r.Deploy = usage.DeployType(r.Mode)
		out = append(out, r)
	}
	return out, rows.Err()
}

// Runtimes 是「运行时」页：现存的 agent_runtime 加上窗口内用量与运行指标。
// 用量侧复用统计页的 usageByRuntime，运行侧复用 runtimeByRuntime，口径与统计一致。
func (p *Postgres) Runtimes(ctx context.Context, days int) (RuntimeList, error) {
	days = usage.ClampDays(days)
	sql := runtimeRowsSQL + ` ORDER BY (r.status = 'online') DESC, r.last_seen_at DESC NULLS LAST, w.name, r.name`
	items, err := queryRuntimeRows(ctx, p.pool, sql)
	if err != nil {
		if !isMissingRelationOrColumn(err) {
			return RuntimeList{}, fmt.Errorf("list runtimes: %w", err)
		}
		items, err = queryRuntimeRows(ctx, p.pool, runtimeRowsSQLFallback+` ORDER BY (r.status = 'online') DESC, r.last_seen_at DESC NULLS LAST, w.name, r.name`)
		if err != nil {
			return RuntimeList{}, fmt.Errorf("list runtimes fallback: %w", err)
		}
	}

	usageRows, err := p.usageByRuntime(ctx, days)
	if err != nil {
		return RuntimeList{}, err
	}
	runtimeRows, err := p.runtimeByRuntime(ctx, days)
	if err != nil {
		return RuntimeList{}, err
	}
	byID := make(map[string]NamedUsage, len(usageRows))
	for _, m := range mergeRankMetrics(usageRows, runtimeRows) {
		byID[m.ID] = m
	}
	rateLimits, err := p.loadRuntimeRateLimitsMap(ctx)
	if err != nil {
		return RuntimeList{}, err
	}
	list := RuntimeList{ActiveWindowDays: days, Items: items, Summary: RuntimeSummary{}}
	type instanceAcc struct {
		online bool
		active bool
		deploy string
	}
	instances := map[string]*instanceAcc{}
	order := make([]string, 0)
	for i := range list.Items {
		item := &list.Items[i]
		if rl := rateLimits[item.ID]; rl != nil {
			item.RateLimits = rl
		}
		if m, ok := byID[item.ID]; ok {
			item.TotalTokens = m.TotalTokens
			item.CostUSD = m.CostUSD
			item.RunSeconds = m.RunSeconds
			item.Tasks = m.Tasks
			item.FailedTasks = m.FailedTasks
			item.TasksWithoutUsage = m.TasksWithoutUsage
		}
		list.Summary.Registrations++
		key := runtimeInstanceKey(item.ID, item.DaemonID, item.Provider, item.ProfileID)
		acc := instances[key]
		if acc == nil {
			acc = &instanceAcc{deploy: item.Deploy}
			instances[key] = acc
			order = append(order, key)
		}
		if item.Status == "online" {
			acc.online = true
		}
		if item.Tasks > 0 {
			acc.active = true
		}
	}
	for _, key := range order {
		acc := instances[key]
		list.Summary.Total++
		if acc.online {
			list.Summary.Online++
		}
		switch acc.deploy {
		case usage.DeployCloudService:
			list.Summary.CloudService++
		case usage.DeployCloud:
			list.Summary.Cloud++
		default:
			list.Summary.Local++
		}
		if acc.active {
			list.Summary.Active++
		}
	}
	list.Summary.Offline = list.Summary.Total - list.Summary.Online
	return list, nil
}

// heatmapSince 是热力图的起点：本周一往前 25 周（含本周共 26 周），按上海时区。
func heatmapSince(now time.Time) time.Time {
	loc := shanghaiLoc()
	local := now.In(loc)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	weekday := (int(day.Weekday()) + 6) % 7
	return day.AddDate(0, 0, -weekday-25*7)
}

// sortDailyModels 按日期倒序、同日内按费用倒序排，让最新日期在上、
// 同一天里花费最多的模型在前。上游 DailyBreakdownTable 不排序、按 provider/model
// 字母序铺开；这里按花费排是为了让读者先看到当天的大头，属展示层选择，不改口径。
func sortDailyModels(rows []DailyModelUsage) {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Date != rows[j].Date {
			return rows[i].Date > rows[j].Date
		}
		return rows[i].CostUSD > rows[j].CostUSD
	})
}

// RuntimeDetail 是单个运行时的用量：窗口内每日趋势、26 周热力图、按智能体 / 模型分摊。
func (p *Postgres) RuntimeDetail(ctx context.Context, id string, days int) (RuntimeDetail, error) {
	days = usage.ClampDays(days)
	row, err := p.runtimeRow(ctx, id)
	if err != nil {
		return RuntimeDetail{}, err
	}
	since := cutoff(days)
	heatSince := heatmapSince(time.Now())
	if heatSince.After(since) {
		heatSince = since
	}
	buckets, err := p.runtimeUsageBuckets(ctx, id, heatSince)
	if err != nil {
		return RuntimeDetail{}, err
	}
	_, allDaily, allModels, _ := foldDaily(buckets)
	// 窗口内的用量逐日切出来，KPI 与趋势图用同一份数。
	windowSince := since.In(shanghaiLoc()).Format("2006-01-02")
	windowDaily := make([]DailyUsage, 0, days)
	for _, d := range allDaily {
		if d.Date >= windowSince {
			windowDaily = append(windowDaily, d)
		}
	}
	windowDaily = fillDailyWindow(windowDaily, days)
	// 「每日明细表」用日期 × 模型粒度，与上游 DailyBreakdownTable 的 6 列对应。
	windowModels := make([]DailyModelUsage, 0, len(allModels))
	for _, m := range allModels {
		if m.Date >= windowSince {
			windowModels = append(windowModels, m)
		}
	}
	sortDailyModels(windowModels)

	runtimeDaily, runtimeTotals, err := p.runtimeDaily(ctx, id, days)
	if err != nil {
		return RuntimeDetail{}, err
	}
	daily := fillDailyWindow(mergeDailyMetrics(windowDaily, runtimeDaily), days)

	detail := RuntimeDetail{
		RuntimeRow:  row,
		Daily:       daily,
		DailyModels: windowModels,
		Heatmap:     heatCells(allDaily),
	}
	detail.RunSeconds = runtimeTotals.RunSeconds
	detail.Tasks = runtimeTotals.Tasks
	detail.FailedTasks = runtimeTotals.FailedTasks
	detail.TasksWithoutUsage = runtimeTotals.TasksWithoutUsage
	var input, cacheRead, cacheWrite int64
	var savingsUSD float64
	for _, d := range daily {
		detail.TotalTokens += d.TotalTokens
		detail.CostUSD += d.CostUSD
		input += d.InputTokens
		cacheRead += d.CacheReadTokens
		cacheWrite += d.CacheWriteTokens
		savingsUSD += d.CacheSavingsUSD
	}
	detail.CacheSavingsUSD = savingsUSD
	detail.CacheHitRate = usage.CacheHitRate(input, cacheRead, cacheWrite)
	// 上期费用单独查：allDaily 从 heatSince 起（最多 26 周），不保证覆盖
	// 紧邻的上期窗口（days 最大 365 天时上期要回溯 730 天）。
	if detail.PrevCostUSD, err = p.runtimePrevCost(ctx, id, days); err != nil {
		return RuntimeDetail{}, err
	}
	if detail.ByAgent, err = p.runtimeUsageByAgent(ctx, id, since); err != nil {
		return RuntimeDetail{}, err
	}
	if detail.ByModel, err = p.runtimeUsageByModel(ctx, id, since); err != nil {
		return RuntimeDetail{}, err
	}
	if detail.RateLimits, err = p.loadRuntimeRateLimits(ctx, id); err != nil {
		return RuntimeDetail{}, err
	}
	if err := p.pool.QueryRow(ctx, `
SELECT COUNT(*)::bigint
FROM agent_task_queue
WHERE runtime_id = $1::uuid
  AND status IN ('dispatched', 'running', 'waiting_local_directory')
`, id).Scan(&detail.RunningTasks); err != nil && !isMissingRelationOrColumn(err) {
		return RuntimeDetail{}, fmt.Errorf("runtime running tasks: %w", err)
	}
	if detail.ByHour, err = p.runtimeUsageByHour(ctx, id, since); err != nil {
		return RuntimeDetail{}, err
	}
	return detail, nil
}

func (p *Postgres) runtimeRow(ctx context.Context, id string) (RuntimeRow, error) {
	rows, err := queryRuntimeRows(ctx, p.pool, runtimeRowsSQL+` WHERE r.id = $1::uuid`, id)
	if err != nil && isMissingRelationOrColumn(err) {
		rows, err = queryRuntimeRows(ctx, p.pool, runtimeRowsSQLFallback+` WHERE r.id = $1::uuid`, id)
	}
	if err != nil {
		return RuntimeRow{}, fmt.Errorf("runtime: %w", err)
	}
	if len(rows) == 0 {
		return RuntimeRow{}, ErrNotFound
	}
	return rows[0], nil
}

// heatCells 把逐日用量折成热力图格子：费用决定颜色深浅，Token 供悬停。
func heatCells(daily []DailyUsage) []HeatCell {
	out := make([]HeatCell, 0, len(daily))
	for _, d := range daily {
		if d.CostUSD == 0 && d.TotalTokens == 0 {
			continue
		}
		out = append(out, HeatCell{Date: d.Date, CostUSD: d.CostUSD, TotalTokens: d.TotalTokens})
	}
	return out
}

// runtimeDaily 是单个运行时在窗口内的运行侧逐日数据（时长、结局、未上报用量）。
func (p *Postgres) runtimeDaily(ctx context.Context, id string, days int) ([]DailyUsage, UsageTotals, error) {
	rows, err := p.pool.Query(ctx, `
SELECT (completed_at AT TIME ZONE 'Asia/Shanghai')::date::text,
       COALESCE(SUM(EXTRACT(EPOCH FROM (completed_at - started_at)))::bigint, 0),
       COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE status = 'cancelled')::bigint,
       COUNT(*) FILTER (WHERE status = 'failed')::bigint,
       COUNT(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM task_usage tu WHERE tu.task_id = agent_task_queue.id))::bigint
FROM agent_task_queue
WHERE runtime_id = $1::uuid
  AND status IN ('completed', 'failed', 'cancelled')
  AND started_at IS NOT NULL
  AND completed_at IS NOT NULL
  AND completed_at >= $2::timestamptz
GROUP BY 1
ORDER BY 1
`, id, cutoff(days))
	if err != nil {
		return nil, UsageTotals{}, fmt.Errorf("runtime daily: %w", err)
	}
	defer rows.Close()
	var totals UsageTotals
	daily := make([]DailyUsage, 0)
	for rows.Next() {
		var row DailyUsage
		var withoutUsage int64
		if err := rows.Scan(&row.Date, &row.RunSeconds, &row.Tasks, &row.CancelledTasks, &row.FailedTasks, &withoutUsage); err != nil {
			return nil, UsageTotals{}, err
		}
		totals.RunSeconds += row.RunSeconds
		totals.Tasks += row.Tasks
		totals.CancelledTasks += row.CancelledTasks
		totals.FailedTasks += row.FailedTasks
		totals.TasksWithoutUsage += withoutUsage
		daily = append(daily, row)
	}
	return daily, totals, rows.Err()
}

func (p *Postgres) runtimeUsageBuckets(ctx context.Context, id string, since time.Time) ([]modelBucket, error) {
	rows, err := p.pool.Query(ctx, `
SELECT (bucket_hour AT TIME ZONE 'Asia/Shanghai')::date::text,
       LOWER(COALESCE(provider, '')), COALESCE(model, ''),
       COALESCE(SUM(input_tokens), 0),
       COALESCE(SUM(output_tokens), 0),
       COALESCE(SUM(cache_read_tokens), 0),
       COALESCE(SUM(cache_write_tokens), 0),
       COALESCE(SUM(cost_usd_ticks), 0),
       COALESCE(SUM(COALESCE(uncosted_input_tokens, input_tokens)), 0),
       COALESCE(SUM(COALESCE(uncosted_output_tokens, output_tokens)), 0),
       COALESCE(SUM(COALESCE(uncosted_cache_read_tokens, cache_read_tokens)), 0),
       COALESCE(SUM(COALESCE(uncosted_cache_write_tokens, cache_write_tokens)), 0)
FROM task_usage_hourly
WHERE runtime_id = $1::uuid
  AND bucket_hour >= $2::timestamptz
GROUP BY 1, 2, 3
ORDER BY 1
`, id, since)
	if err != nil {
		if isMissingRelationOrColumn(err) {
			return p.runtimeUsageBucketsRaw(ctx, id, since)
		}
		return nil, fmt.Errorf("runtime usage: %w", err)
	}
	defer rows.Close()
	return scanModelBuckets(rows, true)
}

func (p *Postgres) runtimeUsageBucketsRaw(ctx context.Context, id string, since time.Time) ([]modelBucket, error) {
	rows, err := p.pool.Query(ctx, `
SELECT (tu.created_at AT TIME ZONE 'Asia/Shanghai')::date::text,
       LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, ''),
       COALESCE(SUM(tu.input_tokens), 0),
       COALESCE(SUM(tu.output_tokens), 0),
       COALESCE(SUM(tu.cache_read_tokens), 0),
       COALESCE(SUM(tu.cache_write_tokens), 0),
       COALESCE(SUM(tu.cost_usd_ticks), 0),
       COALESCE(SUM(tu.input_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0),
       COALESCE(SUM(tu.output_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0),
       COALESCE(SUM(tu.cache_read_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0),
       COALESCE(SUM(tu.cache_write_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0)
FROM task_usage tu
JOIN agent_task_queue atq ON atq.id = tu.task_id
WHERE atq.runtime_id = $1::uuid
  AND tu.created_at >= $2::timestamptz
GROUP BY 1, 2, 3
ORDER BY 1
`, id, since)
	if err != nil {
		return nil, fmt.Errorf("runtime usage raw: %w", err)
	}
	defer rows.Close()
	return scanModelBuckets(rows, true)
}

// runtimePrevCost 是紧邻当前窗口之前的等长窗口费用，供 KPI 环比使用。
//
// 窗口取法与上游一致（packages/views/runtimes/utils.ts 的 sliceWindow）：
// 当前窗含今天共 days 天，上一窗取其前 days 天，即 [today-(2*days-1), today-(days-1))。
//
// 必须走与当前窗口完全相同的估价路径（runtimeUsageBuckets + foldDaily）：上游两个窗口
// 都用同一个 estimateCost 求和，所以环比可比。此前这里用裸 SUM(cost_usd_ticks)，
// 只含权威报价、不含未报价 token 的估算部分——当前窗含估算、上一窗不含，
// 窗口内有 uncosted token 时环比会失真。
func (p *Postgres) runtimePrevCost(ctx context.Context, id string, days int) (float64, error) {
	prev := PreviousWindow(days)
	buckets, err := p.runtimeUsageBuckets(ctx, id, prev.Since)
	if err != nil {
		return 0, fmt.Errorf("runtime prev cost: %w", err)
	}
	_, daily, _, _ := foldDaily(buckets)
	until := prev.Until.In(shanghaiLoc()).Format("2006-01-02")
	var cost float64
	for _, d := range daily {
		// buckets 只能按起点过滤，终点在这里补：只累加上期窗口内的日子。
		if d.Date < until {
			cost += d.CostUSD
		}
	}
	return cost, nil
}

// runtimeUsageByAgent 是运行时详情里的「按智能体分摊」，只算费用与 Token。
func (p *Postgres) runtimeUsageByAgent(ctx context.Context, id string, since time.Time) ([]NamedUsage, error) {
	rows, err := p.pool.Query(ctx, `
SELECT COALESCE(a.id::text, '__deleted_agents__'),
       COALESCE(a.name, '已删除的智能体'),
       COALESCE(w.name, ''),
       LOWER(COALESCE(h.provider, '')), COALESCE(h.model, ''),
       COALESCE(SUM(h.input_tokens), 0),
       COALESCE(SUM(h.output_tokens), 0),
       COALESCE(SUM(h.cache_read_tokens), 0),
       COALESCE(SUM(h.cache_write_tokens), 0),
       COALESCE(SUM(h.cost_usd_ticks), 0),
       COALESCE(SUM(COALESCE(h.uncosted_input_tokens, h.input_tokens)), 0),
       COALESCE(SUM(COALESCE(h.uncosted_output_tokens, h.output_tokens)), 0),
       COALESCE(SUM(COALESCE(h.uncosted_cache_read_tokens, h.cache_read_tokens)), 0),
       COALESCE(SUM(COALESCE(h.uncosted_cache_write_tokens, h.cache_write_tokens)), 0),
       COALESCE(SUM(h.task_count), 0)
FROM task_usage_hourly h
-- LEFT JOIN：硬删除的智能体折成「已删除的智能体」一行，理由同 usageByAgent。
-- 此前这里是 INNER JOIN，硬删除智能体的用量被整块丢掉，与同页 KPI 的 cost_usd
-- （foldDaily 汇总、不过滤 agent）对不上。
LEFT JOIN agent a ON a.id = h.agent_id
LEFT JOIN workspace w ON w.id = a.workspace_id
WHERE h.runtime_id = $1::uuid
  AND h.bucket_hour >= $2::timestamptz
GROUP BY COALESCE(a.id::text, '__deleted_agents__'), COALESCE(a.name, '已删除的智能体'), COALESCE(w.name, ''),
         LOWER(COALESCE(h.provider, '')), COALESCE(h.model, '')
`, id, since)
	if err != nil {
		if isMissingRelationOrColumn(err) {
			return p.runtimeUsageByAgentRaw(ctx, id, since)
		}
		return nil, fmt.Errorf("runtime usage by agent: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	return foldNamed(buckets), nil
}

func (p *Postgres) runtimeUsageByAgentRaw(ctx context.Context, id string, since time.Time) ([]NamedUsage, error) {
	rows, err := p.pool.Query(ctx, `
SELECT COALESCE(a.id::text, '__deleted_agents__'),
       COALESCE(a.name, '已删除的智能体'),
       COALESCE(w.name, ''),
       LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, ''),
       COALESCE(SUM(tu.input_tokens), 0),
       COALESCE(SUM(tu.output_tokens), 0),
       COALESCE(SUM(tu.cache_read_tokens), 0),
       COALESCE(SUM(tu.cache_write_tokens), 0),
       COALESCE(SUM(tu.cost_usd_ticks), 0),
       COALESCE(SUM(tu.input_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0),
       COALESCE(SUM(tu.output_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0),
       COALESCE(SUM(tu.cache_read_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0),
       COALESCE(SUM(tu.cache_write_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0),
       COUNT(DISTINCT tu.task_id)
FROM task_usage tu
JOIN agent_task_queue atq ON atq.id = tu.task_id
-- LEFT JOIN：理由同 runtimeUsageByAgent。
LEFT JOIN agent a ON a.id = atq.agent_id
LEFT JOIN workspace w ON w.id = a.workspace_id
WHERE atq.runtime_id = $1::uuid
  AND tu.created_at >= $2::timestamptz
GROUP BY COALESCE(a.id::text, '__deleted_agents__'), COALESCE(a.name, '已删除的智能体'), COALESCE(w.name, ''),
         LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')
`, id, since)
	if err != nil {
		return nil, fmt.Errorf("runtime usage by agent raw: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	return foldNamed(buckets), nil
}

// runtimeUsageByModel 是运行时详情里的「按模型分摊」。
func (p *Postgres) runtimeUsageByModel(ctx context.Context, id string, since time.Time) ([]NamedUsage, error) {
	rows, err := p.pool.Query(ctx, `
SELECT '', '', '',
       LOWER(COALESCE(provider, '')), COALESCE(NULLIF(model, ''), '(unknown)'),
       COALESCE(SUM(input_tokens), 0),
       COALESCE(SUM(output_tokens), 0),
       COALESCE(SUM(cache_read_tokens), 0),
       COALESCE(SUM(cache_write_tokens), 0),
       COALESCE(SUM(cost_usd_ticks), 0),
       COALESCE(SUM(COALESCE(uncosted_input_tokens, input_tokens)), 0),
       COALESCE(SUM(COALESCE(uncosted_output_tokens, output_tokens)), 0),
       COALESCE(SUM(COALESCE(uncosted_cache_read_tokens, cache_read_tokens)), 0),
       COALESCE(SUM(COALESCE(uncosted_cache_write_tokens, cache_write_tokens)), 0),
       COALESCE(SUM(task_count), 0)
FROM task_usage_hourly
WHERE runtime_id = $1::uuid
  AND bucket_hour >= $2::timestamptz
GROUP BY LOWER(COALESCE(provider, '')), COALESCE(NULLIF(model, ''), '(unknown)')
`, id, since)
	if err != nil {
		if isMissingRelationOrColumn(err) {
			return p.runtimeUsageByModelRaw(ctx, id, since)
		}
		return nil, fmt.Errorf("runtime usage by model: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	return foldNamed(buckets), nil
}

func (p *Postgres) runtimeUsageByModelRaw(ctx context.Context, id string, since time.Time) ([]NamedUsage, error) {
	rows, err := p.pool.Query(ctx, `
SELECT '', '', '',
       LOWER(COALESCE(tu.provider, '')), COALESCE(NULLIF(tu.model, ''), '(unknown)'),
       COALESCE(SUM(tu.input_tokens), 0),
       COALESCE(SUM(tu.output_tokens), 0),
       COALESCE(SUM(tu.cache_read_tokens), 0),
       COALESCE(SUM(tu.cache_write_tokens), 0),
       COALESCE(SUM(tu.cost_usd_ticks), 0),
       COALESCE(SUM(tu.input_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0),
       COALESCE(SUM(tu.output_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0),
       COALESCE(SUM(tu.cache_read_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0),
       COALESCE(SUM(tu.cache_write_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0),
       COUNT(DISTINCT tu.task_id)
FROM task_usage tu
JOIN agent_task_queue atq ON atq.id = tu.task_id
WHERE atq.runtime_id = $1::uuid
  AND tu.created_at >= $2::timestamptz
GROUP BY LOWER(COALESCE(tu.provider, '')), COALESCE(NULLIF(tu.model, ''), '(unknown)')
`, id, since)
	if err != nil {
		return nil, fmt.Errorf("runtime usage by model raw: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	return foldNamed(buckets), nil
}

// loadRuntimeRateLimits 读取单个运行时的最新订阅额度快照。
// 未上报（无行）或旧库没有 runtime_rate_limit 表时返回 nil，不影响运行时详情其余部分。
func (p *Postgres) loadRuntimeRateLimits(ctx context.Context, runtimeID string) (*RuntimeRateLimits, error) {
	var raw []byte
	var observed time.Time
	err := p.pool.QueryRow(ctx, `SELECT snapshot, observed_at FROM runtime_rate_limit WHERE runtime_id = $1::uuid`, runtimeID).Scan(&raw, &observed)
	if err != nil {
		if isMissingRelationOrColumn(err) || errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("runtime rate limits: %w", err)
	}
	return decodeRuntimeRateLimits(raw, observed), nil
}

// loadRuntimeRateLimitsMap 一次读出全部运行时的额度快照，供运行时列表附加摘要。
func (p *Postgres) loadRuntimeRateLimitsMap(ctx context.Context) (map[string]*RuntimeRateLimits, error) {
	rows, err := p.pool.Query(ctx, `SELECT runtime_id::text, snapshot, observed_at FROM runtime_rate_limit`)
	if err != nil {
		if isMissingRelationOrColumn(err) {
			return map[string]*RuntimeRateLimits{}, nil
		}
		return nil, fmt.Errorf("runtime rate limits: %w", err)
	}
	defer rows.Close()
	out := map[string]*RuntimeRateLimits{}
	for rows.Next() {
		var id string
		var raw []byte
		var observed time.Time
		if err := rows.Scan(&id, &raw, &observed); err != nil {
			return nil, err
		}
		if rl := decodeRuntimeRateLimits(raw, observed); rl != nil {
			out[id] = rl
		}
	}
	return out, rows.Err()
}

// decodeRuntimeRateLimits 把主服务写入的 snapshot 解析成结构；坏数据跳过而不是让页面报错。
func decodeRuntimeRateLimits(raw []byte, observed time.Time) *RuntimeRateLimits {
	var rl RuntimeRateLimits
	if json.Unmarshal(raw, &rl) != nil {
		return nil
	}
	if rl.ObservedAt.IsZero() {
		rl.ObservedAt = observed
	}
	if rl.Windows == nil {
		rl.Windows = []RuntimeRateLimitWindow{}
	}
	return &rl
}

// runtimeUsageByHour 返回窗口内按 Asia/Shanghai 小时聚合的用量，固定 24 桶（0..23，无用量的小时为 0）。
// 优先读 task_usage_hourly，缺表 / 缺列时回退到 task_usage 明细（与主服务 GetRuntimeUsageByHour 同口径）。
func (p *Postgres) runtimeUsageByHour(ctx context.Context, id string, since time.Time) ([]HourUsage, error) {
	buckets, err := p.runtimeHourBuckets(ctx, id, since)
	if err != nil {
		if isMissingRelationOrColumn(err) {
			buckets, err = p.runtimeHourBucketsRaw(ctx, id, since)
		}
		if err != nil {
			return nil, fmt.Errorf("runtime usage by hour: %w", err)
		}
	}
	_, daily, _, _ := foldDaily(buckets)
	byHour := make([]HourUsage, 24)
	for h := range byHour {
		byHour[h].Hour = h
	}
	for _, d := range daily {
		h, convErr := strconv.Atoi(d.Date)
		if convErr != nil || h < 0 || h > 23 {
			continue
		}
		byHour[h] = HourUsage{
			Hour: h, InputTokens: d.InputTokens, OutputTokens: d.OutputTokens,
			CacheReadTokens: d.CacheReadTokens, CacheWriteTokens: d.CacheWriteTokens,
			TotalTokens: d.TotalTokens, CostUSD: d.CostUSD,
			CostInputUSD: d.CostInputUSD, CostOutputUSD: d.CostOutputUSD,
			CostCacheReadUSD: d.CostCacheReadUSD, CostCacheWriteUSD: d.CostCacheWriteUSD,
		}
	}
	return byHour, nil
}

func (p *Postgres) runtimeHourBuckets(ctx context.Context, id string, since time.Time) ([]modelBucket, error) {
	rows, err := p.pool.Query(ctx, `
SELECT LPAD(EXTRACT(HOUR FROM bucket_hour AT TIME ZONE 'Asia/Shanghai')::int::text, 2, '0'),
       LOWER(COALESCE(provider, '')), COALESCE(model, ''),
       COALESCE(SUM(input_tokens), 0),
       COALESCE(SUM(output_tokens), 0),
       COALESCE(SUM(cache_read_tokens), 0),
       COALESCE(SUM(cache_write_tokens), 0),
       COALESCE(SUM(cost_usd_ticks), 0),
       COALESCE(SUM(COALESCE(uncosted_input_tokens, input_tokens)), 0),
       COALESCE(SUM(COALESCE(uncosted_output_tokens, output_tokens)), 0),
       COALESCE(SUM(COALESCE(uncosted_cache_read_tokens, cache_read_tokens)), 0),
       COALESCE(SUM(COALESCE(uncosted_cache_write_tokens, cache_write_tokens)), 0)
FROM task_usage_hourly
WHERE runtime_id = $1::uuid
  AND bucket_hour >= $2::timestamptz
GROUP BY 1, 2, 3
ORDER BY 1
`, id, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanModelBuckets(rows, true)
}

func (p *Postgres) runtimeHourBucketsRaw(ctx context.Context, id string, since time.Time) ([]modelBucket, error) {
	rows, err := p.pool.Query(ctx, `
SELECT LPAD(EXTRACT(HOUR FROM tu.created_at AT TIME ZONE 'Asia/Shanghai')::int::text, 2, '0'),
       LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, ''),
       COALESCE(SUM(tu.input_tokens), 0),
       COALESCE(SUM(tu.output_tokens), 0),
       COALESCE(SUM(tu.cache_read_tokens), 0),
       COALESCE(SUM(tu.cache_write_tokens), 0),
       COALESCE(SUM(tu.cost_usd_ticks), 0),
       COALESCE(SUM(tu.input_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0),
       COALESCE(SUM(tu.output_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0),
       COALESCE(SUM(tu.cache_read_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0),
       COALESCE(SUM(tu.cache_write_tokens) FILTER (WHERE tu.cost_usd_ticks IS NULL), 0)
FROM task_usage tu
JOIN agent_task_queue atq ON atq.id = tu.task_id
WHERE atq.runtime_id = $1::uuid
  AND tu.created_at >= $2::timestamptz
GROUP BY 1, 2, 3
ORDER BY 1
`, id, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanModelBuckets(rows, true)
}

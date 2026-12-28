package store

import (
	"context"
	"fmt"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

func (p *Postgres) Usage(ctx context.Context, days int, filter ReportFilter) (UsageReport, error) {
	days = usage.ClampDays(days)
	if filter.Active() {
		return p.filteredUsage(ctx, days, filter)
	}
	var (
		totals                UsageTotals
		daily                 []DailyUsage
		models                []DailyModelUsage
		byWS, byAgent         []NamedUsage
		byUser, byModel       []NamedUsage
		byProvider, byProject []NamedUsage
		bySquad, byRuntime    []NamedUsage
		squadMembers          []SquadMemberUsage
		byTask                []TaskUsageRow
		issues                IssueTotals
		fleet                 RuntimeFleet
		buckets               []DurationBucket
		previous              UsageTotals
	)
	// 互不依赖的查询并行跑，最多 usageQueryConcurrency 个同时进行。
	if err := runParallel(ctx, usageQueryConcurrency,
		func(ctx context.Context) (err error) {
			totals, daily, models, err = p.loadUsageSeries(ctx, days)
			return err
		},
		func(ctx context.Context) (err error) { byWS, err = p.usageByWorkspace(ctx, days); return err },
		func(ctx context.Context) (err error) { byAgent, err = p.usageByAgent(ctx, days); return err },
		func(ctx context.Context) (err error) { byUser, err = p.usageByUser(ctx, days); return err },
		func(ctx context.Context) (err error) { byModel, err = p.usageByModel(ctx, days); return err },
		func(ctx context.Context) (err error) { byProvider, err = p.usageByProvider(ctx, days); return err },
		func(ctx context.Context) (err error) { byProject, err = p.usageByProject(ctx, days); return err },
		func(ctx context.Context) (err error) { bySquad, err = p.usageBySquad(ctx, days); return err },
		func(ctx context.Context) (err error) { squadMembers, err = p.squadMembers(ctx, days); return err },
		func(ctx context.Context) (err error) {
			usageRows, usageErr := p.usageByRuntime(ctx, days)
			if usageErr != nil {
				return usageErr
			}
			runtimeRows, runtimeErr := p.runtimeByRuntime(ctx, days)
			if runtimeErr != nil {
				return runtimeErr
			}
			byRuntime = mergeRankMetrics(usageRows, runtimeRows)
			return nil
		},
		func(ctx context.Context) (err error) { byTask, err = p.taskUsageList(ctx, days); return err },
		func(ctx context.Context) (err error) { issues, err = p.issueTotals(ctx, days); return err },
		func(ctx context.Context) (err error) { fleet, err = p.loadRuntimeFleet(ctx); return err },
		func(ctx context.Context) (err error) { buckets, err = p.loadDurationBuckets(ctx, days); return err },
		func(ctx context.Context) (err error) { previous, err = p.previousTotals(ctx, days); return err },
	); err != nil {
		return UsageReport{}, err
	}
	if err := p.attachCacheHits(ctx, days, &fleet); err != nil {
		return UsageReport{}, err
	}
	hits := totals.PriceHits
	totals.PriceHits = nil
	states := totals.ModelPriceStates
	totals.ModelPriceStates = nil
	return UsageReport{
		ActiveWindowDays:  days,
		Totals:            totals,
		Previous:          &previous,
		Daily:             daily,
		DailyModels:       models,
		ByWorkspace:       byWS,
		ByAgent:           byAgent,
		ByUser:            byUser,
		ByModel:           byModel,
		ByProvider:        byProvider,
		ByProject:         byProject,
		BySquad:           bySquad,
		SquadMembers:      squadMembers,
		ByRuntime:         byRuntime,
		ByTask:            byTask,
		Issues:            issues,
		UnmappedModels:    totals.UnmappedModels,
		PriceHits:         hits,
		ModelPriceStates:  states,
		TasksWithoutUsage: totals.TasksWithoutUsage,
		Runtime:           fleet,
		DurationBuckets:   buckets,
	}, nil
}

// previousTotals 是紧邻当前窗口之前的等长窗口合计，用于 KPI 环比；口径与当前窗口一致。
func (p *Postgres) previousTotals(ctx context.Context, days int) (UsageTotals, error) {
	w := PreviousWindow(days)
	totals, daily, _, err := p.loadUsageRange(ctx, w)
	if err != nil {
		return UsageTotals{}, err
	}
	runtimeTotals, runtimeDaily, err := p.loadRuntimeSeries(ctx, w)
	if err != nil {
		return UsageTotals{}, err
	}
	totals.Tasks = runtimeTotals.Tasks
	totals.CancelledTasks = runtimeTotals.CancelledTasks
	totals.RunSeconds = runtimeTotals.RunSeconds
	totals.FailedTasks = runtimeTotals.FailedTasks
	out := reconcileTotals(totals, mergeDailyMetrics(daily, runtimeDaily))
	out.PriceHits = nil
	return out, nil
}

// issueTotals 数任务（Multica 的 issue）：总数是存量，Created / Done 看窗口。
// 任务与运行不是同一件事：一张任务可以被领取并跑很多次。
func (p *Postgres) issueTotals(ctx context.Context, days int) (IssueTotals, error) {
	var t IssueTotals
	err := p.pool.QueryRow(ctx, `
SELECT COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE i.created_at >= $1::timestamptz)::bigint,
       COUNT(*) FILTER (WHERE `+p.doneExpr("i")+` AND i.updated_at >= $1::timestamptz)::bigint
FROM issue i
`, cutoff(days)).Scan(&t.Total, &t.Created, &t.Done)
	if err != nil {
		return IssueTotals{}, fmt.Errorf("issue totals: %w", err)
	}
	// 每日新建数：给「任务总数」KPI 画趋势线用。存量没有时间维度，
	// 每天新建的量才有——与另外四个 KPI（费用 / Token / 耗时 / 运行数）口径一致。
	// 时区与其他每日查询一致（硬编码 Asia/Shanghai），否则同一天会错位。
	rows, err := p.pool.Query(ctx, `
SELECT (i.created_at AT TIME ZONE 'Asia/Shanghai')::date::text,
       COUNT(*)::bigint
FROM issue i
WHERE i.created_at >= $1::timestamptz
GROUP BY 1
ORDER BY 1
`, cutoff(days))
	if err != nil {
		return IssueTotals{}, fmt.Errorf("issue daily: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var d IssueDay
		if err := rows.Scan(&d.Date, &d.Created); err != nil {
			return IssueTotals{}, fmt.Errorf("issue daily scan: %w", err)
		}
		t.Daily = append(t.Daily, d)
	}
	if err := rows.Err(); err != nil {
		return IssueTotals{}, fmt.Errorf("issue daily rows: %w", err)
	}
	return t, nil
}

// loadUsageRange 优先按小时表聚合，缺表 / 缺列时回退到 task_usage。
func (p *Postgres) loadUsageRange(ctx context.Context, w Window) (UsageTotals, []DailyUsage, []DailyModelUsage, error) {
	totals, daily, models, err := p.loadUsageHourly(ctx, w)
	if err == nil {
		return totals, daily, models, nil
	}
	if !isMissingRelationOrColumn(err) {
		return UsageTotals{}, nil, nil, err
	}
	return p.loadUsageRaw(ctx, w)
}

func (p *Postgres) loadUsageSeries(ctx context.Context, days int) (UsageTotals, []DailyUsage, []DailyModelUsage, error) {
	w := CurrentWindow(days)
	totals, daily, models, err := p.loadUsageRange(ctx, w)
	if err != nil {
		return UsageTotals{}, nil, nil, err
	}
	if n, missErr := p.tasksWithoutUsage(ctx, w); missErr == nil {
		totals.TasksWithoutUsage = n
	}
	runtimeTotals, runtimeDaily, err := p.loadRuntimeSeries(ctx, w)
	if err != nil {
		return UsageTotals{}, nil, nil, err
	}
	totals.Tasks = runtimeTotals.Tasks
	totals.CancelledTasks = runtimeTotals.CancelledTasks
	totals.RunSeconds = runtimeTotals.RunSeconds
	totals.FailedTasks = runtimeTotals.FailedTasks
	filled := fillDailyWindow(mergeDailyMetrics(daily, runtimeDaily), days)
	return reconcileTotals(totals, filled), filled, clipModelDays(models, filled), nil
}

func (p *Postgres) tasksWithoutUsage(ctx context.Context, w Window) (int64, error) {
	since, until := w.Bounds()
	var n int64
	err := p.pool.QueryRow(ctx, `
SELECT COUNT(*)::bigint
FROM agent_task_queue atq
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
  AND ($2::timestamptz IS NULL OR atq.completed_at < $2::timestamptz)
  AND NOT EXISTS (SELECT 1 FROM task_usage tu WHERE tu.task_id = atq.id)
`, since, until).Scan(&n)
	return n, err
}

func (p *Postgres) loadRuntimeSeries(ctx context.Context, w Window) (UsageTotals, []DailyUsage, error) {
	since, until := w.Bounds()
	var totals UsageTotals
	err := p.pool.QueryRow(ctx, `
SELECT
  COALESCE(SUM(EXTRACT(EPOCH FROM (completed_at - started_at)))::bigint, 0),
  COUNT(*)::bigint,
  COUNT(*) FILTER (WHERE status = 'cancelled')::bigint,
  COUNT(*) FILTER (WHERE status = 'failed')::bigint
FROM agent_task_queue
WHERE status IN ('completed', 'failed', 'cancelled')
  AND started_at IS NOT NULL
  AND completed_at IS NOT NULL
  AND completed_at >= $1::timestamptz
  AND ($2::timestamptz IS NULL OR completed_at < $2::timestamptz)
`, since, until).Scan(&totals.RunSeconds, &totals.Tasks, &totals.CancelledTasks, &totals.FailedTasks)
	if err != nil {
		return UsageTotals{}, nil, fmt.Errorf("runtime totals: %w", err)
	}

	rows, err := p.pool.Query(ctx, `
SELECT
  (completed_at AT TIME ZONE 'Asia/Shanghai')::date::text,
  COALESCE(SUM(EXTRACT(EPOCH FROM (completed_at - started_at)))::bigint, 0),
  COUNT(*)::bigint,
  COUNT(*) FILTER (WHERE status = 'cancelled')::bigint,
  COUNT(*) FILTER (WHERE status = 'failed')::bigint
FROM agent_task_queue
WHERE status IN ('completed', 'failed', 'cancelled')
  AND started_at IS NOT NULL
  AND completed_at IS NOT NULL
  AND completed_at >= $1::timestamptz
  AND ($2::timestamptz IS NULL OR completed_at < $2::timestamptz)
GROUP BY 1
ORDER BY 1
`, since, until)
	if err != nil {
		return UsageTotals{}, nil, fmt.Errorf("runtime daily: %w", err)
	}
	defer rows.Close()
	daily := make([]DailyUsage, 0)
	for rows.Next() {
		var row DailyUsage
		if err := rows.Scan(&row.Date, &row.RunSeconds, &row.Tasks, &row.CancelledTasks, &row.FailedTasks); err != nil {
			return UsageTotals{}, nil, err
		}
		daily = append(daily, row)
	}
	return totals, daily, rows.Err()
}

func (p *Postgres) loadUsageHourly(ctx context.Context, w Window) (UsageTotals, []DailyUsage, []DailyModelUsage, error) {
	since, until := w.Bounds()
	rows, err := p.pool.Query(ctx, `
SELECT
  (bucket_hour AT TIME ZONE 'Asia/Shanghai')::date::text,
  LOWER(COALESCE(provider, '')),
  COALESCE(model, ''),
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
WHERE bucket_hour >= $1::timestamptz
  AND ($2::timestamptz IS NULL OR bucket_hour < $2::timestamptz)
GROUP BY 1, 2, 3
ORDER BY 1
`, since, until)
	if err != nil {
		return UsageTotals{}, nil, nil, fmt.Errorf("usage hourly daily: %w", err)
	}
	defer rows.Close()
	buckets, err := scanModelBuckets(rows, true)
	if err != nil {
		return UsageTotals{}, nil, nil, err
	}
	totals, daily, models, _ := foldDaily(buckets)
	return totals, daily, models, nil
}

func (p *Postgres) loadUsageRaw(ctx context.Context, w Window) (UsageTotals, []DailyUsage, []DailyModelUsage, error) {
	since, until := w.Bounds()
	rows, err := p.pool.Query(ctx, `
SELECT
  (tu.created_at AT TIME ZONE 'Asia/Shanghai')::date::text,
  LOWER(COALESCE(tu.provider, '')),
  COALESCE(tu.model, ''),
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
WHERE tu.created_at >= $1::timestamptz
  AND ($2::timestamptz IS NULL OR tu.created_at < $2::timestamptz)
GROUP BY 1, 2, 3
ORDER BY 1
`, since, until)
	if err != nil {
		return UsageTotals{}, nil, nil, fmt.Errorf("usage raw daily: %w", err)
	}
	defer rows.Close()
	buckets, err := scanModelBuckets(rows, true)
	if err != nil {
		return UsageTotals{}, nil, nil, err
	}
	totals, daily, models, _ := foldDaily(buckets)
	return totals, daily, models, nil
}

package store

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

func optionalTimeArg(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func scanNamedUsageRows(rows pgx.Rows) ([]NamedUsage, error) {
	out := make([]NamedUsage, 0)
	for rows.Next() {
		var row NamedUsage
		if err := rows.Scan(&row.ID, &row.Name, &row.Workspace, &row.RunSeconds, &row.Tasks, &row.CancelledTasks, &row.FailedTasks, &row.TasksWithoutUsage); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// FilterOptions 返回项目与小队筛选候选项；列表按工作区、名称排序，前端可再按需展示。
func (p *Postgres) FilterOptions(ctx context.Context) (FilterOptions, error) {
	out := FilterOptions{Projects: []FilterProject{}, Squads: []FilterSquad{}}
	rows, err := p.pool.Query(ctx, `
SELECT p.id::text,
       COALESCE(NULLIF(p.title, ''), '(未命名项目)'),
       COALESCE(p.workspace_id::text, ''),
       COALESCE(w.name, '')
FROM project p
LEFT JOIN workspace w ON w.id = p.workspace_id
ORDER BY COALESCE(w.name, ''), COALESCE(NULLIF(p.title, ''), '(未命名项目)'), p.id`)
	if err == nil {
		for rows.Next() {
			var item FilterProject
			if scanErr := rows.Scan(&item.ID, &item.Name, &item.WorkspaceID, &item.Workspace); scanErr != nil {
				rows.Close()
				return FilterOptions{}, fmt.Errorf("filter projects scan: %w", scanErr)
			}
			out.Projects = append(out.Projects, item)
		}
		err = rows.Err()
		rows.Close()
	}
	if err != nil && !isMissingRelationOrColumn(err) {
		return FilterOptions{}, fmt.Errorf("filter projects: %w", err)
	}

	rows, err = p.pool.Query(ctx, `
SELECT s.id::text,
       COALESCE(NULLIF(s.name, ''), '(未命名小队)'),
       COALESCE(s.workspace_id::text, ''),
       COALESCE(w.name, ''),
       COALESCE(to_jsonb(s)->>'archived_at', '') <> ''
FROM squad s
LEFT JOIN workspace w ON w.id = s.workspace_id
ORDER BY COALESCE(to_jsonb(s)->>'archived_at', '') <> '', COALESCE(w.name, ''), s.name, s.id`)
	if err == nil {
		for rows.Next() {
			var item FilterSquad
			if scanErr := rows.Scan(&item.ID, &item.Name, &item.WorkspaceID, &item.Workspace, &item.Archived); scanErr != nil {
				rows.Close()
				return FilterOptions{}, fmt.Errorf("filter squads scan: %w", scanErr)
			}
			out.Squads = append(out.Squads, item)
		}
		err = rows.Err()
		rows.Close()
	}
	if err != nil && !isMissingRelationOrColumn(err) {
		return FilterOptions{}, fmt.Errorf("filter squads: %w", err)
	}
	return out, nil
}

// filteredUsage 是带项目 / 归属筛选的用量报表：统一走 task_usage 明细 + agent_task_queue 归属，
// 不读 task_usage_hourly（历史桶 squad_id 可能为空，无法可靠按小队筛选）。
// 不筛选时 Usage 仍走原有小时表快路径。
func (p *Postgres) filteredUsage(ctx context.Context, days int, f ReportFilter) (UsageReport, error) {
	var (
		totals     UsageTotals
		daily      []DailyUsage
		models     []DailyModelUsage
		byWS       []NamedUsage
		byAgent    []NamedUsage
		byUser     []NamedUsage
		byModel    []NamedUsage
		byProvider []NamedUsage
		byProject  []NamedUsage
		bySquad    []NamedUsage
		byRuntime  []NamedUsage
		squadMates []SquadMemberUsage
		byTask     []TaskUsageRow
		issues     IssueTotals
		previous   UsageTotals
		fleet      RuntimeFleet
		buckets    []DurationBucket
	)
	cur := CurrentWindow(days)
	prev := PreviousWindow(days)
	if err := runParallel(ctx, usageQueryConcurrency,
		func(ctx context.Context) (err error) {
			usageTotals, usageDaily, usageModels, err := p.filteredUsageRange(ctx, cur, f)
			if err != nil {
				return err
			}
			runtimeTotals, runtimeDaily, err := p.filteredRuntimeSeries(ctx, cur, f)
			if err != nil {
				return err
			}
			usageTotals.TasksWithoutUsage, err = p.filteredTasksWithoutUsage(ctx, cur, f)
			if err != nil {
				return err
			}
			usageTotals.Tasks = runtimeTotals.Tasks
			usageTotals.CancelledTasks = runtimeTotals.CancelledTasks
			usageTotals.RunSeconds = runtimeTotals.RunSeconds
			usageTotals.FailedTasks = runtimeTotals.FailedTasks
			filled := fillDailyWindow(mergeDailyMetrics(usageDaily, runtimeDaily), days)
			totals = reconcileTotals(usageTotals, filled)
			daily = filled
			models = clipModelDays(usageModels, filled)
			return nil
		},
		func(ctx context.Context) (err error) {
			usageTotals, usageDaily, _, err := p.filteredUsageRange(ctx, prev, f)
			if err != nil {
				return err
			}
			runtimeTotals, runtimeDaily, err := p.filteredRuntimeSeries(ctx, prev, f)
			if err != nil {
				return err
			}
			usageTotals.Tasks = runtimeTotals.Tasks
			usageTotals.CancelledTasks = runtimeTotals.CancelledTasks
			usageTotals.RunSeconds = runtimeTotals.RunSeconds
			usageTotals.FailedTasks = runtimeTotals.FailedTasks
			previous = reconcileTotals(usageTotals, mergeDailyMetrics(usageDaily, runtimeDaily))
			return nil
		},
		func(ctx context.Context) (err error) { byWS, err = p.filteredByWorkspace(ctx, days, f); return err },
		func(ctx context.Context) (err error) { byAgent, err = p.filteredByAgent(ctx, days, f); return err },
		func(ctx context.Context) (err error) { byUser, err = p.filteredByUser(ctx, days, f); return err },
		func(ctx context.Context) (err error) { byModel, err = p.filteredByModel(ctx, days, f); return err },
		func(ctx context.Context) (err error) {
			byProvider, err = p.filteredByProvider(ctx, days, f)
			return err
		},
		func(ctx context.Context) (err error) { byProject, err = p.filteredByProject(ctx, days, f); return err },
		func(ctx context.Context) (err error) { bySquad, err = p.filteredBySquad(ctx, days, f); return err },
		func(ctx context.Context) (err error) { byRuntime, err = p.filteredByRuntime(ctx, days, f); return err },
		func(ctx context.Context) (err error) {
			squadMates, err = p.filteredSquadMembers(ctx, days, f)
			return err
		},
		func(ctx context.Context) (err error) { byTask, err = p.filteredTaskUsageList(ctx, days, f); return err },
		func(ctx context.Context) (err error) { issues, err = p.filteredIssueTotals(ctx, days, f); return err },
		func(ctx context.Context) (err error) {
			if f.WorkspaceID != "" {
				return nil
			}
			fleet, err = p.loadRuntimeFleet(ctx)
			return err
		},
		func(ctx context.Context) (err error) {
			if f.WorkspaceID != "" {
				return nil
			}
			buckets, err = p.loadDurationBuckets(ctx, days)
			return err
		},
	); err != nil {
		return UsageReport{}, err
	}
	if f.WorkspaceID == "" {
		if err := p.attachCacheHits(ctx, days, &fleet); err != nil {
			return UsageReport{}, err
		}
	}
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
		SquadMembers:      squadMates,
		ByRuntime:         byRuntime,
		ByTask:            byTask,
		Issues:            issues,
		UnmappedModels:    totals.UnmappedModels,
		PriceHits:         totals.PriceHits,
		ModelPriceStates:  totals.ModelPriceStates,
		TasksWithoutUsage: totals.TasksWithoutUsage,
		Runtime:           fleet,
		DurationBuckets:   buckets,
	}, nil
}

func (p *Postgres) filteredUsageRange(ctx context.Context, w Window, f ReportFilter) (UsageTotals, []DailyUsage, []DailyModelUsage, error) {
	b := newFilterArgs(w.Since)
	until := b.add(optionalTimeArg(w.Until))
	cond := b.projectCond("i", f) + b.workspaceCond("i", "atq", f) + b.squadCond("atq", f)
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
JOIN agent_task_queue atq ON atq.id = tu.task_id
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE tu.created_at >= $1::timestamptz
  AND (`+until+`::timestamptz IS NULL OR tu.created_at < `+until+`::timestamptz)
  AND atq.status IN ('completed', 'failed', 'cancelled')`+cond+`
GROUP BY 1, 2, 3
ORDER BY 1`, b.args...)
	if err != nil {
		return UsageTotals{}, nil, nil, fmt.Errorf("filtered usage raw daily: %w", err)
	}
	defer rows.Close()
	buckets, err := scanModelBuckets(rows, true)
	if err != nil {
		return UsageTotals{}, nil, nil, err
	}
	totals, daily, models, _ := foldDaily(buckets)
	return totals, daily, models, nil
}

func (p *Postgres) filteredRuntimeSeries(ctx context.Context, w Window, f ReportFilter) (UsageTotals, []DailyUsage, error) {
	b := newFilterArgs(w.Since)
	until := b.add(optionalTimeArg(w.Until))
	cond := b.projectCond("i", f) + b.workspaceCond("i", "atq", f) + b.squadCond("atq", f)
	var totals UsageTotals
	err := p.pool.QueryRow(ctx, `
SELECT
  COALESCE(SUM(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at)))::bigint, 0),
  COUNT(*)::bigint,
  COUNT(*) FILTER (WHERE atq.status = 'cancelled')::bigint,
  COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint
FROM agent_task_queue atq
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
  AND (`+until+`::timestamptz IS NULL OR atq.completed_at < `+until+`::timestamptz)`+cond, b.args...).Scan(
		&totals.RunSeconds, &totals.Tasks, &totals.CancelledTasks, &totals.FailedTasks,
	)
	if err != nil {
		return UsageTotals{}, nil, fmt.Errorf("filtered runtime totals: %w", err)
	}
	rows, err := p.pool.Query(ctx, `
SELECT
  (atq.completed_at AT TIME ZONE 'Asia/Shanghai')::date::text,
  COALESCE(SUM(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at)))::bigint, 0),
  COUNT(*)::bigint,
  COUNT(*) FILTER (WHERE atq.status = 'cancelled')::bigint,
  COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint
FROM agent_task_queue atq
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
  AND (`+until+`::timestamptz IS NULL OR atq.completed_at < `+until+`::timestamptz)`+cond+`
GROUP BY 1
ORDER BY 1`, b.args...)
	if err != nil {
		return UsageTotals{}, nil, fmt.Errorf("filtered runtime daily: %w", err)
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

func (p *Postgres) filteredTasksWithoutUsage(ctx context.Context, w Window, f ReportFilter) (int64, error) {
	b := newFilterArgs(w.Since)
	until := b.add(optionalTimeArg(w.Until))
	cond := b.projectCond("i", f) + b.workspaceCond("i", "atq", f) + b.squadCond("atq", f)
	var n int64
	err := p.pool.QueryRow(ctx, `
SELECT COUNT(*)::bigint
FROM agent_task_queue atq
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
  AND (`+until+`::timestamptz IS NULL OR atq.completed_at < `+until+`::timestamptz)
  AND NOT EXISTS (SELECT 1 FROM task_usage tu WHERE tu.task_id = atq.id)`+cond, b.args...).Scan(&n)
	return n, err
}

func (p *Postgres) filteredIssueTotals(ctx context.Context, days int, f ReportFilter) (IssueTotals, error) {
	b := newFilterArgs(cutoff(days))
	project := b.projectCond("i", f)
	workspace := b.issueWorkspaceCond("i", f)
	var t IssueTotals
	where := " WHERE TRUE" + project + workspace
	join := ""
	countExpr := "COUNT(*)"
	if f.SquadID != "" {
		join = " JOIN agent_task_queue atq ON atq.issue_id = i.id"
		where = " WHERE atq.status IN ('completed', 'failed', 'cancelled') AND atq.completed_at IS NOT NULL" + project + workspace + b.squadCond("atq", f)
		countExpr = "COUNT(DISTINCT i.id)"
	}
	err := p.pool.QueryRow(ctx, `
SELECT `+countExpr+`,
       `+countExpr+` FILTER (WHERE i.created_at >= $1::timestamptz),
       `+countExpr+` FILTER (WHERE `+p.doneExpr("i")+` AND i.updated_at >= $1::timestamptz)
FROM issue i`+join+where, b.args...).Scan(&t.Total, &t.Created, &t.Done)
	if err != nil {
		return IssueTotals{}, fmt.Errorf("filtered issue totals: %w", err)
	}
	rows, err := p.pool.Query(ctx, `
SELECT (i.created_at AT TIME ZONE 'Asia/Shanghai')::date::text,
       `+countExpr+`
FROM issue i`+join+where+`
  AND i.created_at >= $1::timestamptz
GROUP BY 1
ORDER BY 1`, b.args...)
	if err != nil {
		return IssueTotals{}, fmt.Errorf("filtered issue daily: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var d IssueDay
		if err := rows.Scan(&d.Date, &d.Created); err != nil {
			return IssueTotals{}, fmt.Errorf("filtered issue daily scan: %w", err)
		}
		t.Daily = append(t.Daily, d)
	}
	return t, rows.Err()
}

func (p *Postgres) filteredByWorkspace(ctx context.Context, days int, f ReportFilter) ([]NamedUsage, error) {
	b := newFilterArgs(cutoff(days))
	cond := b.projectCond("i", f) + b.workspaceCond("i", "atq", f) + b.squadCond("atq", f)
	rows, err := p.pool.Query(ctx, `
SELECT w.id::text, w.name, '',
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
JOIN agent a ON a.id = atq.agent_id
JOIN workspace w ON w.id = a.workspace_id
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE tu.created_at >= $1::timestamptz
  AND atq.status IN ('completed', 'failed', 'cancelled')`+cond+`
GROUP BY w.id, w.name, LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered usage by workspace: %w", err)
	}
	buckets, err := scanNamedModelBuckets(rows, true)
	rows.Close()
	if err != nil {
		return nil, err
	}
	rrows, err := p.pool.Query(ctx, `
SELECT w.id::text, w.name, '',
       COALESCE(SUM(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at)))::bigint, 0),
       COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'cancelled')::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint,
       COUNT(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM task_usage tu WHERE tu.task_id = atq.id))::bigint
FROM agent_task_queue atq
JOIN agent a ON a.id = atq.agent_id
JOIN workspace w ON w.id = a.workspace_id
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz`+cond+`
GROUP BY w.id, w.name
ORDER BY 3 DESC`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered runtime by workspace: %w", err)
	}
	defer rrows.Close()
	runtimeRows, err := scanNamedUsageRows(rrows)
	if err != nil {
		return nil, err
	}
	return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
}

func (p *Postgres) filteredByAgent(ctx context.Context, days int, f ReportFilter) ([]NamedUsage, error) {
	b := newFilterArgs(cutoff(days))
	cond := b.projectCond("i", f) + b.workspaceCond("i", "atq", f) + b.squadCond("atq", f)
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
LEFT JOIN agent a ON a.id = atq.agent_id
LEFT JOIN workspace w ON w.id = a.workspace_id
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE tu.created_at >= $1::timestamptz
  AND atq.status IN ('completed', 'failed', 'cancelled')`+cond+`
GROUP BY COALESCE(a.id::text, '__deleted_agents__'), COALESCE(a.name, '已删除的智能体'), COALESCE(w.name, ''),
         LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered usage by agent: %w", err)
	}
	buckets, err := scanNamedModelBuckets(rows, true)
	rows.Close()
	if err != nil {
		return nil, err
	}
	rrows, err := p.pool.Query(ctx, `
SELECT COALESCE(a.id::text, '__deleted_agents__'),
       COALESCE(a.name, '已删除的智能体'),
       COALESCE(w.name, ''),
       COALESCE(SUM(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at)))::bigint, 0),
       COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'cancelled')::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint,
       COUNT(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM task_usage tu WHERE tu.task_id = atq.id))::bigint
FROM agent_task_queue atq
LEFT JOIN agent a ON a.id = atq.agent_id
LEFT JOIN workspace w ON w.id = a.workspace_id
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz`+cond+`
GROUP BY COALESCE(a.id::text, '__deleted_agents__'), COALESCE(a.name, '已删除的智能体'), COALESCE(w.name, '')
ORDER BY 4 DESC`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered runtime by agent: %w", err)
	}
	defer rrows.Close()
	runtimeRows, err := scanNamedUsageRows(rrows)
	if err != nil {
		return nil, err
	}
	return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
}

func (p *Postgres) filteredByUser(ctx context.Context, days int, f ReportFilter) ([]NamedUsage, error) {
	b := newFilterArgs(cutoff(days))
	cond := b.projectCond("i", f) + b.workspaceCond("i", "atq", f) + b.squadCond("atq", f)
	rows, err := p.pool.Query(ctx, `
SELECT u.id::text, COALESCE(NULLIF(u.name, ''), u.email), '',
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
JOIN "user" u ON u.id = COALESCE(atq.accountable_user_id, (SELECT a2.owner_id FROM agent a2 WHERE a2.id = atq.agent_id))
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE tu.created_at >= $1::timestamptz
  AND atq.status IN ('completed', 'failed', 'cancelled')`+cond+`
GROUP BY u.id, u.name, u.email, LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered usage by user: %w", err)
	}
	buckets, err := scanNamedModelBuckets(rows, true)
	rows.Close()
	if err != nil {
		return nil, err
	}
	rrows, err := p.pool.Query(ctx, `
SELECT u.id::text, COALESCE(NULLIF(u.name, ''), u.email), '',
       COALESCE(SUM(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at)))::bigint, 0),
       COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'cancelled')::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint,
       COUNT(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM task_usage tu WHERE tu.task_id = atq.id))::bigint
FROM agent_task_queue atq
JOIN "user" u ON u.id = COALESCE(atq.accountable_user_id, (SELECT a2.owner_id FROM agent a2 WHERE a2.id = atq.agent_id))
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz`+cond+`
GROUP BY u.id, u.name, u.email
ORDER BY 3 DESC`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered runtime by user: %w", err)
	}
	defer rrows.Close()
	runtimeRows, err := scanNamedUsageRows(rrows)
	if err != nil {
		return nil, err
	}
	return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
}

func (p *Postgres) filteredByModel(ctx context.Context, days int, f ReportFilter) ([]NamedUsage, error) {
	b := newFilterArgs(cutoff(days))
	cond := b.projectCond("i", f) + b.workspaceCond("i", "atq", f) + b.squadCond("atq", f)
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
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE tu.created_at >= $1::timestamptz
  AND atq.status IN ('completed', 'failed', 'cancelled')`+cond+`
GROUP BY LOWER(COALESCE(tu.provider, '')), COALESCE(NULLIF(tu.model, ''), '(unknown)')`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered usage by model: %w", err)
	}
	buckets, err := scanNamedModelBuckets(rows, true)
	rows.Close()
	if err != nil {
		return nil, err
	}
	rrows, err := p.pool.Query(ctx, `
SELECT LOWER(COALESCE(provider, '')), model,
       COALESCE(SUM(dur), 0)::bigint,
       COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE is_cancelled)::bigint,
       COUNT(*) FILTER (WHERE is_failed)::bigint
FROM (
  SELECT tu.provider,
         COALESCE(NULLIF(tu.model, ''), '(unknown)') AS model,
         EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at))::bigint AS dur,
         (atq.status = 'cancelled') AS is_cancelled,
         (atq.status = 'failed') AS is_failed
  FROM task_usage tu
  JOIN agent_task_queue atq ON atq.id = tu.task_id
  LEFT JOIN issue i ON i.id = atq.issue_id
  WHERE atq.status IN ('completed', 'failed', 'cancelled')
    AND atq.started_at IS NOT NULL
    AND atq.completed_at IS NOT NULL
    AND atq.completed_at >= $1::timestamptz`+cond+`
  GROUP BY tu.provider, COALESCE(NULLIF(tu.model, ''), '(unknown)'),
           atq.id, atq.completed_at, atq.started_at, atq.status
) s
GROUP BY 1, 2`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered runtime by model: %w", err)
	}
	defer rrows.Close()
	runtimeRows := make([]NamedUsage, 0)
	for rrows.Next() {
		var provider, model string
		var row NamedUsage
		if err := rrows.Scan(&provider, &model, &row.RunSeconds, &row.Tasks, &row.CancelledTasks, &row.FailedTasks); err != nil {
			return nil, err
		}
		name := usage.GroupingName(model, provider)
		row.ID = name
		row.Name = name
		runtimeRows = append(runtimeRows, row)
	}
	if err := rrows.Err(); err != nil {
		return nil, err
	}
	return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
}

func (p *Postgres) filteredByProvider(ctx context.Context, days int, f ReportFilter) ([]NamedUsage, error) {
	b := newFilterArgs(cutoff(days))
	cond := b.projectCond("i", f) + b.workspaceCond("i", "atq", f) + b.squadCond("atq", f)
	rows, err := p.pool.Query(ctx, `
SELECT LOWER(COALESCE(tu.provider, '')), LOWER(COALESCE(tu.provider, '')), '',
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
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE tu.created_at >= $1::timestamptz
  AND atq.status IN ('completed', 'failed', 'cancelled')`+cond+`
GROUP BY LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered usage by provider: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	return foldNamed(buckets), nil
}

func (p *Postgres) filteredByProject(ctx context.Context, days int, f ReportFilter) ([]NamedUsage, error) {
	b := newFilterArgs(cutoff(days))
	cond := b.projectCond("i", f) + b.workspaceCond("i", "atq", f) + b.squadCond("atq", f)
	rows, err := p.pool.Query(ctx, `
SELECT COALESCE(p.id::text, '(none)'), COALESCE(p.title, '(未关联项目)'), '',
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
LEFT JOIN issue i ON i.id = atq.issue_id
LEFT JOIN project p ON p.id = i.project_id
WHERE tu.created_at >= $1::timestamptz
  AND atq.status IN ('completed', 'failed', 'cancelled')`+cond+`
GROUP BY COALESCE(p.id::text, '(none)'), COALESCE(p.title, '(未关联项目)'),
         LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered usage by project: %w", err)
	}
	buckets, err := scanNamedModelBuckets(rows, true)
	rows.Close()
	if err != nil {
		return nil, err
	}
	rrows, err := p.pool.Query(ctx, `
SELECT COALESCE(p.id::text, '(none)'), COALESCE(p.title, '(未关联项目)'), '',
       COALESCE(SUM(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at)))::bigint, 0),
       COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'cancelled')::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint,
       COUNT(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM task_usage tu WHERE tu.task_id = atq.id))::bigint
FROM agent_task_queue atq
LEFT JOIN issue i ON i.id = atq.issue_id
LEFT JOIN project p ON p.id = i.project_id
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz`+cond+`
GROUP BY COALESCE(p.id::text, '(none)'), COALESCE(p.title, '(未关联项目)')`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered runtime by project: %w", err)
	}
	defer rrows.Close()
	runtimeRows, err := scanNamedUsageRows(rrows)
	if err != nil {
		return nil, err
	}
	return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
}

func (p *Postgres) filteredBySquad(ctx context.Context, days int, f ReportFilter) ([]NamedUsage, error) {
	b := newFilterArgs(cutoff(days))
	cond := b.projectCond("i", f) + b.workspaceCond("i", "atq", f) + b.squadCond("atq", f)
	expr := squadTextExpr("atq")
	rows, err := p.pool.Query(ctx, `
SELECT COALESCE(s.id::text, '(none)'), COALESCE(s.name, '(独立运行)'), '',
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
LEFT JOIN issue i ON i.id = atq.issue_id
LEFT JOIN squad s ON s.id::text = `+expr+`
WHERE tu.created_at >= $1::timestamptz
  AND atq.status IN ('completed', 'failed', 'cancelled')`+cond+`
GROUP BY COALESCE(s.id::text, '(none)'), COALESCE(s.name, '(独立运行)'),
         LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered usage by squad: %w", err)
	}
	buckets, err := scanNamedModelBuckets(rows, true)
	rows.Close()
	if err != nil {
		return nil, err
	}
	rrows, err := p.pool.Query(ctx, `
SELECT COALESCE(s.id::text, '(none)'), COALESCE(s.name, '(独立运行)'), '',
       COALESCE(SUM(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at)))::bigint, 0),
       COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'cancelled')::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint,
       COUNT(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM task_usage tu WHERE tu.task_id = atq.id))::bigint
FROM agent_task_queue atq
LEFT JOIN issue i ON i.id = atq.issue_id
LEFT JOIN squad s ON s.id::text = `+expr+`
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz`+cond+`
GROUP BY COALESCE(s.id::text, '(none)'), COALESCE(s.name, '(独立运行)')`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered runtime by squad: %w", err)
	}
	defer rrows.Close()
	runtimeRows, err := scanNamedUsageRows(rrows)
	if err != nil {
		return nil, err
	}
	return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
}

func (p *Postgres) filteredByRuntime(ctx context.Context, days int, f ReportFilter) ([]NamedUsage, error) {
	b := newFilterArgs(cutoff(days))
	cond := b.projectCond("i", f) + b.workspaceCond("i", "atq", f) + b.squadCond("atq", f)
	rows, err := p.pool.Query(ctx, `
SELECT COALESCE(r.id::text, 'deleted:' || w.id::text),
       COALESCE(NULLIF(TRIM(r.custom_name), ''), NULLIF(TRIM(r.name), ''), '(已删除的运行时)'),
       w.name,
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
JOIN agent a ON a.id = atq.agent_id
JOIN workspace w ON w.id = a.workspace_id
LEFT JOIN agent_runtime r ON r.id = atq.runtime_id
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE tu.created_at >= $1::timestamptz
  AND atq.status IN ('completed', 'failed', 'cancelled')`+cond+`
GROUP BY COALESCE(r.id::text, 'deleted:' || w.id::text),
         COALESCE(NULLIF(TRIM(r.custom_name), ''), NULLIF(TRIM(r.name), ''), '(已删除的运行时)'),
         w.name, LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered usage by runtime: %w", err)
	}
	buckets, err := scanNamedModelBuckets(rows, true)
	rows.Close()
	if err != nil {
		return nil, err
	}
	rrows, err := p.pool.Query(ctx, `
SELECT COALESCE(r.id::text, 'deleted:' || w.id::text),
       COALESCE(NULLIF(TRIM(r.custom_name), ''), NULLIF(TRIM(r.name), ''), '(已删除的运行时)'),
       w.name,
       COALESCE(SUM(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at)))::bigint, 0),
       COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'cancelled')::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint,
       COUNT(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM task_usage tu WHERE tu.task_id = atq.id))::bigint
FROM agent_task_queue atq
JOIN agent a ON a.id = atq.agent_id
JOIN workspace w ON w.id = a.workspace_id
LEFT JOIN agent_runtime r ON r.id = atq.runtime_id
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz`+cond+`
GROUP BY COALESCE(r.id::text, 'deleted:' || w.id::text),
         COALESCE(NULLIF(TRIM(r.custom_name), ''), NULLIF(TRIM(r.name), ''), '(已删除的运行时)'),
         w.name`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered runtime by runtime: %w", err)
	}
	defer rrows.Close()
	runtimeRows, err := scanNamedUsageRows(rrows)
	if err != nil {
		return nil, err
	}
	return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
}

func (p *Postgres) filteredSquadMembers(ctx context.Context, days int, f ReportFilter) ([]SquadMemberUsage, error) {
	b := newFilterArgs(cutoff(days))
	cond := b.projectCond("i", f) + b.workspaceCond("i", "atq", f) + b.squadCond("atq", f)
	expr := squadTextExpr("atq")
	byKey := map[string]*SquadMemberUsage{}
	order := make([]string, 0)
	ensure := func(squadID, agentID, agentName, workspace string) *SquadMemberUsage {
		key := squadID + "|" + agentID
		item := byKey[key]
		if item == nil {
			item = &SquadMemberUsage{SquadID: squadID, AgentID: agentID, AgentName: agentName, Workspace: workspace}
			byKey[key] = item
			order = append(order, key)
			return item
		}
		if item.AgentName == "" {
			item.AgentName = agentName
		}
		if item.Workspace == "" {
			item.Workspace = workspace
		}
		return item
	}
	rows, err := p.pool.Query(ctx, `
SELECT s.id::text,
       COALESCE(atq.agent_id::text, ''),
       COALESCE(a.name, '(已删除智能体)'),
       COALESCE(w.name, ''),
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
JOIN agent_task_queue atq ON atq.id = tu.task_id
JOIN squad s ON s.id::text = `+expr+`
LEFT JOIN agent a ON a.id = atq.agent_id
LEFT JOIN workspace w ON w.id = s.workspace_id
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE tu.created_at >= $1::timestamptz
  AND atq.status IN ('completed', 'failed', 'cancelled')`+cond+`
GROUP BY s.id, atq.agent_id, a.name, w.name, LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered squad member usage: %w", err)
	}
	for rows.Next() {
		var squadID, agentID, agentName, workspace, provider, model string
		var input, output, cacheRead, cacheWrite, ticks, uin, uout, ucr, ucw int64
		if err := rows.Scan(&squadID, &agentID, &agentName, &workspace, &provider, &model,
			&input, &output, &cacheRead, &cacheWrite, &ticks, &uin, &uout, &ucr, &ucw); err != nil {
			rows.Close()
			return nil, err
		}
		item := ensure(squadID, agentID, agentName, workspace)
		item.TotalTokens += usage.TotalTokens(input, output, cacheRead, cacheWrite)
		item.CostUSD += usage.EstimateCost(usage.Priceable{
			Provider: provider, Model: model, InputTokens: input, OutputTokens: output,
			CacheReadTokens: cacheRead, CacheWriteTokens: cacheWrite, CostTicks: ticks,
			UncostedInputTokens: usage.Int64(uin), UncostedOutputTokens: usage.Int64(uout),
			UncostedCacheReadTokens: usage.Int64(ucr), UncostedCacheWriteTokens: usage.Int64(ucw),
		})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = p.pool.Query(ctx, `
SELECT s.id::text,
       COALESCE(atq.agent_id::text, ''),
       COALESCE(a.name, '(已删除智能体)'),
       COALESCE(w.name, ''),
       COALESCE(SUM(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at)))::bigint, 0),
       COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'cancelled')::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint,
       COUNT(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM task_usage tu WHERE tu.task_id = atq.id))::bigint
FROM agent_task_queue atq
JOIN squad s ON s.id::text = `+expr+`
LEFT JOIN agent a ON a.id = atq.agent_id
LEFT JOIN workspace w ON w.id = s.workspace_id
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz`+cond+`
GROUP BY s.id, atq.agent_id, a.name, w.name`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered squad member runtime: %w", err)
	}
	for rows.Next() {
		var squadID, agentID, agentName, workspace string
		var runSeconds, tasks, cancelled, failed, withoutUsage int64
		if err := rows.Scan(&squadID, &agentID, &agentName, &workspace, &runSeconds, &tasks, &cancelled, &failed, &withoutUsage); err != nil {
			rows.Close()
			return nil, err
		}
		item := ensure(squadID, agentID, agentName, workspace)
		item.RunSeconds += runSeconds
		item.Tasks += tasks
		item.CancelledTasks += cancelled
		item.FailedTasks += failed
		item.TasksWithoutUsage += withoutUsage
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	out := make([]SquadMemberUsage, 0, len(order))
	for _, key := range order {
		item := byKey[key]
		if item.SquadID == "" || item.SquadID == "(none)" {
			continue
		}
		if item.AgentName == "" {
			item.AgentName = "未知成员"
		}
		out = append(out, *item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SquadID != out[j].SquadID {
			return out[i].SquadID < out[j].SquadID
		}
		if out[i].CostUSD != out[j].CostUSD {
			return out[i].CostUSD > out[j].CostUSD
		}
		if out[i].Tasks != out[j].Tasks {
			return out[i].Tasks > out[j].Tasks
		}
		return out[i].AgentName < out[j].AgentName
	})
	return out, nil
}

func (p *Postgres) filteredTaskUsageList(ctx context.Context, days int, f ReportFilter) ([]TaskUsageRow, error) {
	b := newFilterArgs(cutoff(days))
	cond := b.projectCond("i0", f) + b.workspaceCond("i0", "atq0", f) + b.squadCond("atq0", f)
	rows, err := p.pool.Query(ctx, `
WITH per_task AS (
  SELECT tu.task_id,
         tu.provider, tu.model,
         COALESCE(SUM(tu.input_tokens), 0)::bigint         AS in_tok,
         COALESCE(SUM(tu.output_tokens), 0)::bigint        AS out_tok,
         COALESCE(SUM(tu.cache_read_tokens), 0)::bigint    AS cr_tok,
         COALESCE(SUM(tu.cache_write_tokens), 0)::bigint   AS cw_tok,
         COALESCE(SUM(tu.cost_usd_ticks), 0)::bigint       AS ticks
  FROM task_usage tu
  JOIN agent_task_queue atq0 ON atq0.id = tu.task_id
  LEFT JOIN issue i0 ON i0.id = atq0.issue_id
  WHERE tu.task_id IS NOT NULL
    AND atq0.status IN ('completed', 'failed', 'cancelled')
    AND atq0.completed_at IS NOT NULL
    AND atq0.completed_at >= $1::timestamptz`+cond+`
  GROUP BY tu.task_id, tu.provider, tu.model
),
top AS (
  SELECT DISTINCT ON (task_id) task_id, provider, model,
         in_tok, out_tok, cr_tok, cw_tok, ticks
  FROM per_task
  ORDER BY task_id, ticks DESC NULLS LAST, in_tok + out_tok + cr_tok + cw_tok DESC
)
SELECT atq.id::text,
       atq.agent_id::text,
       a.name,
       w.name,
       COALESCE(p.id::text, '') AS project_id,
       COALESCE(p.title, '')    AS project_title,
       LOWER(COALESCE(t.provider, '')),
       COALESCE(t.model, ''),
       t.in_tok, t.out_tok, t.cr_tok, t.cw_tok, t.ticks,
       EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at))::bigint,
       atq.status,
       (atq.status = 'failed'),
       atq.started_at,
       atq.completed_at
FROM agent_task_queue atq
JOIN top t ON t.task_id = atq.id
JOIN agent a ON a.id = atq.agent_id
JOIN workspace w ON w.id = a.workspace_id
LEFT JOIN issue i ON i.id = atq.issue_id
LEFT JOIN project p ON p.id = i.project_id
WHERE atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
ORDER BY t.ticks DESC NULLS LAST
LIMIT 200`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("filtered task usage list: %w", err)
	}
	defer rows.Close()
	return scanTaskUsageRows(rows)
}

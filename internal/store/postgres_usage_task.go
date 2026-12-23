package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

// runtimeByRuntime 是「按运行时」的运行侧：时长、数量、失败与未上报用量。
// 运行时被删除后历史任务的 runtime_id 会被解绑（runtime_id 为 NULL），这部分归到
// 各工作区的「已删除的运行时」，避免合计凭空少一截。
func (p *Postgres) runtimeByRuntime(ctx context.Context, days int) ([]NamedUsage, error) {
	rows, err := p.pool.Query(ctx, `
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
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
GROUP BY r.id, r.custom_name, r.name, w.id, w.name
ORDER BY 4 DESC
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("runtime by runtime: %w", err)
	}
	defer rows.Close()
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

// usageByRuntime 把窗口内用量按运行时聚合。保留 (provider, model) 分桶交给 foldNamed 估价，
// 与 usageByProvider / usageByProject 同一套写法。
func (p *Postgres) usageByRuntime(ctx context.Context, days int) ([]NamedUsage, error) {
	rows, err := p.pool.Query(ctx, `
SELECT COALESCE(r.id::text, 'deleted:' || h.workspace_id::text),
       COALESCE(NULLIF(TRIM(r.custom_name), ''), NULLIF(TRIM(r.name), ''), '(已删除的运行时)'),
       w.name,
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
JOIN workspace w ON w.id = h.workspace_id
LEFT JOIN agent_runtime r ON r.id = h.runtime_id
WHERE h.bucket_hour >= $1::timestamptz
GROUP BY COALESCE(r.id::text, 'deleted:' || h.workspace_id::text),
         COALESCE(NULLIF(TRIM(r.custom_name), ''), NULLIF(TRIM(r.name), ''), '(已删除的运行时)'),
         w.name, LOWER(COALESCE(h.provider, '')), COALESCE(h.model, '')
`, cutoff(days))
	if err != nil {
		if isMissingRelationOrColumn(err) {
			return p.usageByRuntimeRaw(ctx, days)
		}
		return nil, fmt.Errorf("usage by runtime: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	return foldNamed(buckets), nil
}

func (p *Postgres) usageByRuntimeRaw(ctx context.Context, days int) ([]NamedUsage, error) {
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
WHERE tu.created_at >= $1::timestamptz
GROUP BY COALESCE(r.id::text, 'deleted:' || w.id::text),
         COALESCE(NULLIF(TRIM(r.custom_name), ''), NULLIF(TRIM(r.name), ''), '(已删除的运行时)'),
         w.name, LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("usage by runtime raw: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	return foldNamed(buckets), nil
}

// taskUsageList 返回窗口内「按花费」排序的前 200 条 task 摘要。
// provider / model 取该 task 花费最多的 (provider, model)，不展示多模型明细。
func (p *Postgres) taskUsageList(ctx context.Context, days int) ([]TaskUsageRow, error) {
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
  -- 时间条件必须下推到 CTE 内：只写外层 WHERE 会先对全历史 task_usage 做
  -- GROUP BY 再过滤，外层 LIMIT 救不了内层代价，在 statementTimeout=20s 下有超时风险。
  WHERE tu.task_id IS NOT NULL
    AND atq0.completed_at >= $1::timestamptz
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
LEFT JOIN issue i   ON i.id = atq.issue_id
LEFT JOIN project p ON p.id = i.project_id
WHERE atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
ORDER BY t.ticks DESC NULLS LAST
LIMIT 200
`, cutoff(days))
	if err != nil {
		if isMissingRelationOrColumn(err) {
			return p.taskUsageListRaw(ctx, days)
		}
		return nil, fmt.Errorf("task usage list: %w", err)
	}
	defer rows.Close()
	return scanTaskUsageRows(rows)
}

func (p *Postgres) taskUsageListRaw(ctx context.Context, days int) ([]TaskUsageRow, error) {
	rows, err := p.pool.Query(ctx, `
SELECT tu.task_id::text,
       atq.agent_id::text,
       a.name,
       w.name,
       '' AS project_id,
       '' AS project_title,
       LOWER(COALESCE(tu.provider, '')),
       COALESCE(tu.model, ''),
       COALESCE(SUM(tu.input_tokens), 0),
       COALESCE(SUM(tu.output_tokens), 0),
       COALESCE(SUM(tu.cache_read_tokens), 0),
       COALESCE(SUM(tu.cache_write_tokens), 0),
       COALESCE(SUM(tu.cost_usd_ticks), 0),
       COALESCE(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at))::bigint, 0),
       atq.status,
       (atq.status = 'failed'),
       atq.started_at,
       atq.completed_at
FROM task_usage tu
JOIN agent_task_queue atq ON atq.id = tu.task_id
JOIN agent a     ON a.id = atq.agent_id
JOIN workspace w ON w.id = a.workspace_id
WHERE atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
GROUP BY tu.task_id, atq.agent_id, a.name, w.name,
         tu.provider, tu.model,
         atq.completed_at, atq.started_at, atq.status
ORDER BY SUM(tu.cost_usd_ticks) DESC NULLS LAST
LIMIT 200
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("task usage list raw: %w", err)
	}
	defer rows.Close()
	return scanTaskUsageRowsRaw(rows)
}

func scanTaskUsageRows(rows pgx.Rows) ([]TaskUsageRow, error) {
	out := make([]TaskUsageRow, 0)
	for rows.Next() {
		var r TaskUsageRow
		var projectID, projectTitle string
		if err := rows.Scan(
			&r.TaskID, &r.AgentID, &r.AgentName, &r.Workspace,
			&projectID, &projectTitle,
			&r.Provider, &r.Model,
			&r.InputTokens, &r.OutputTokens, &r.CacheReadTokens, &r.CacheWriteTokens,
			&r.CostTicks,
			&r.RunSeconds, &r.Status, &r.Failed,
			&r.StartedAt, &r.CompletedAt,
		); err != nil {
			return nil, err
		}
		r.ProjectID = projectID
		r.Project = projectTitle
		if r.Project == "" {
			r.Project = "(未关联模块)"
		}
		r.TotalTokens = usage.TotalTokens(r.InputTokens, r.OutputTokens, r.CacheReadTokens, r.CacheWriteTokens)
		r.CostUSD = usage.CostUSD(r.CostTicks)
		out = append(out, r)
	}
	return out, rows.Err()
}

func scanTaskUsageRowsRaw(rows pgx.Rows) ([]TaskUsageRow, error) {
	out := make([]TaskUsageRow, 0)
	for rows.Next() {
		var r TaskUsageRow
		var projectID, projectTitle string
		if err := rows.Scan(
			&r.TaskID, &r.AgentID, &r.AgentName, &r.Workspace,
			&projectID, &projectTitle,
			&r.Provider, &r.Model,
			&r.InputTokens, &r.OutputTokens, &r.CacheReadTokens, &r.CacheWriteTokens,
			&r.CostTicks,
			&r.RunSeconds, &r.Status, &r.Failed,
			&r.StartedAt, &r.CompletedAt,
		); err != nil {
			return nil, err
		}
		if projectTitle != "" {
			r.Project = projectTitle
		} else {
			r.Project = "(未关联模块)"
		}
		r.TotalTokens = usage.TotalTokens(r.InputTokens, r.OutputTokens, r.CacheReadTokens, r.CacheWriteTokens)
		r.CostUSD = usage.CostUSD(r.CostTicks)
		out = append(out, r)
	}
	return out, rows.Err()
}

func scanModelBuckets(rows pgx.Rows, hasUncosted bool) ([]modelBucket, error) {
	out := make([]modelBucket, 0)
	for rows.Next() {
		var b modelBucket
		b.HasUncostedSplit = hasUncosted
		if err := rows.Scan(
			&b.Date, &b.Provider, &b.Model,
			&b.InputTokens, &b.OutputTokens, &b.CacheReadTokens, &b.CacheWriteTokens, &b.CostTicks,
			&b.UncostedInputTokens, &b.UncostedOutputTokens, &b.UncostedCacheReadTokens, &b.UncostedCacheWriteTokens,
		); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func scanNamedModelBuckets(rows pgx.Rows, hasUncosted bool) ([]modelBucket, error) {
	out := make([]modelBucket, 0)
	for rows.Next() {
		var b modelBucket
		b.HasUncostedSplit = hasUncosted
		if err := rows.Scan(
			&b.ID, &b.Name, &b.Workspace, &b.Provider, &b.Model,
			&b.InputTokens, &b.OutputTokens, &b.CacheReadTokens, &b.CacheWriteTokens, &b.CostTicks,
			&b.UncostedInputTokens, &b.UncostedOutputTokens, &b.UncostedCacheReadTokens, &b.UncostedCacheWriteTokens,
			&b.Tasks,
		); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

package store

import (
	"context"
	"fmt"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

func (p *Postgres) usageByWorkspace(ctx context.Context, days int) ([]NamedUsage, error) {
	rows, err := p.pool.Query(ctx, `
SELECT w.id::text, w.name, '',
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
WHERE h.bucket_hour >= $1::timestamptz
GROUP BY w.id, w.name, LOWER(COALESCE(h.provider, '')), COALESCE(h.model, '')
`, cutoff(days))
	if err != nil {
		if isMissingRelationOrColumn(err) {
			usageRows, rawErr := p.usageByWorkspaceRaw(ctx, days)
			if rawErr != nil {
				return nil, rawErr
			}
			runtimeRows, runtimeErr := p.runtimeByWorkspace(ctx, days)
			if runtimeErr != nil {
				return nil, runtimeErr
			}
			return mergeRankMetrics(usageRows, runtimeRows), nil
		}
		return nil, fmt.Errorf("usage by workspace: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	runtimeRows, err := p.runtimeByWorkspace(ctx, days)
	if err != nil {
		return nil, err
	}
	return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
}

func (p *Postgres) usageByWorkspaceRaw(ctx context.Context, days int) ([]NamedUsage, error) {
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
WHERE tu.created_at >= $1::timestamptz
GROUP BY w.id, w.name, LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("usage by workspace raw: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	return foldNamed(buckets), nil
}

func (p *Postgres) runtimeByWorkspace(ctx context.Context, days int) ([]NamedUsage, error) {
	rows, err := p.pool.Query(ctx, `
SELECT w.id::text, w.name,
       COALESCE(SUM(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at)))::bigint, 0),
       COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'cancelled')::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint,
       COUNT(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM task_usage tu WHERE tu.task_id = atq.id))::bigint
FROM agent_task_queue atq
JOIN agent a ON a.id = atq.agent_id
JOIN workspace w ON w.id = a.workspace_id
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
GROUP BY w.id, w.name
ORDER BY 3 DESC
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("runtime by workspace: %w", err)
	}
	defer rows.Close()
	out := make([]NamedUsage, 0)
	for rows.Next() {
		var row NamedUsage
		if err := rows.Scan(&row.ID, &row.Name, &row.RunSeconds, &row.Tasks, &row.CancelledTasks, &row.FailedTasks, &row.TasksWithoutUsage); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (p *Postgres) usageByAgent(ctx context.Context, days int) ([]NamedUsage, error) {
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
-- LEFT JOIN：硬删除的智能体折成「已删除的智能体」一行，理由同 usageByAgentRaw。
LEFT JOIN agent a ON a.id = h.agent_id
LEFT JOIN workspace w ON w.id = a.workspace_id
WHERE h.bucket_hour >= $1::timestamptz
GROUP BY COALESCE(a.id::text, '__deleted_agents__'), COALESCE(a.name, '已删除的智能体'), COALESCE(w.name, ''),
         LOWER(COALESCE(h.provider, '')), COALESCE(h.model, '')
`, cutoff(days))
	if err != nil {
		if isMissingRelationOrColumn(err) {
			return p.usageByAgentRaw(ctx, days)
		}
		return nil, fmt.Errorf("usage by agent: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	runtimeRows, err := p.runtimeByAgent(ctx, days)
	if err != nil {
		return nil, err
	}
	return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
}

func (p *Postgres) usageByAgentRaw(ctx context.Context, days int) ([]NamedUsage, error) {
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
-- LEFT JOIN：智能体被硬删除后 agent 行不存在，INNER JOIN 会把这部分用量
-- 整块丢掉。与上游一致折成一行「已删除的智能体」，保证各分类合计对得上。
-- 归档（archived_at 非空）的智能体仍保留自己的名字，只有硬删除才进桶。
LEFT JOIN agent a ON a.id = atq.agent_id
LEFT JOIN workspace w ON w.id = a.workspace_id
WHERE tu.created_at >= $1::timestamptz
GROUP BY COALESCE(a.id::text, '__deleted_agents__'), COALESCE(a.name, '已删除的智能体'), COALESCE(w.name, ''),
         LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("usage by agent raw: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	runtimeRows, err := p.runtimeByAgent(ctx, days)
	if err != nil {
		return nil, err
	}
	return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
}

func (p *Postgres) runtimeByAgent(ctx context.Context, days int) ([]NamedUsage, error) {
	rows, err := p.pool.Query(ctx, `
SELECT COALESCE(a.id::text, '__deleted_agents__'),
       COALESCE(a.name, '已删除的智能体'),
       COALESCE(w.name, ''),
       COALESCE(SUM(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at)))::bigint, 0),
       COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'cancelled')::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint,
       COUNT(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM task_usage tu WHERE tu.task_id = atq.id))::bigint
FROM agent_task_queue atq
-- LEFT JOIN：硬删除的智能体折成「已删除的智能体」一行，理由同 usageByAgent。
-- 桶 ID 与用量侧保持一致，mergeRankMetrics 才能把两边的运行数与用量合到同一行。
LEFT JOIN agent a ON a.id = atq.agent_id
LEFT JOIN workspace w ON w.id = a.workspace_id
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
GROUP BY COALESCE(a.id::text, '__deleted_agents__'), COALESCE(a.name, '已删除的智能体'), COALESCE(w.name, '')
ORDER BY 4 DESC
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("runtime by agent: %w", err)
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

// usageByUser 直接走 task_usage 明细，不读 task_usage_hourly。
//
// 成本归属要用 agent_task_queue.accountable_user_id，而小时表只有 agent_id、
// 没有责任人列，无法按上游定义归属。这与 usageBySquad 刻意绕开小时表是同一原因。
// 代价是性能：明细表无 created_at 之外的可用索引时比小时表慢一个量级，
// 因此调用方（用量页的「成员」维度）需要接受这一点。
func (p *Postgres) usageByUser(ctx context.Context, days int) ([]NamedUsage, error) {
	return p.usageByUserRaw(ctx, days)
}

func (p *Postgres) usageByUserRaw(ctx context.Context, days int) ([]NamedUsage, error) {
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
-- 成本归属按上游定义的担责人，而非智能体所有者：
-- models.go 的 accountable_user_id 注释写明它是「the one human accountable for
-- this run, for audit / visibility / cost only」。按 owner_id 归属会把他人调用
-- 公共智能体产生的用量记到所有者名下。
-- 担责人为空（autopilot 规则未解析等）时回退到所有者，与上游 owner_fallback 一致。
JOIN "user" u ON u.id = COALESCE(atq.accountable_user_id, (SELECT a2.owner_id FROM agent a2 WHERE a2.id = atq.agent_id))
WHERE tu.created_at >= $1::timestamptz
GROUP BY u.id, u.name, u.email, LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("usage by user raw: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	runtimeRows, err := p.runtimeByUser(ctx, days)
	if err != nil {
		return nil, err
	}
	return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
}

func (p *Postgres) runtimeByUser(ctx context.Context, days int) ([]NamedUsage, error) {
	rows, err := p.pool.Query(ctx, `
SELECT u.id::text, COALESCE(NULLIF(u.name, ''), u.email),
       COALESCE(SUM(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at)))::bigint, 0),
       COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'cancelled')::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint,
       COUNT(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM task_usage tu WHERE tu.task_id = atq.id))::bigint
FROM agent_task_queue atq
-- 成本归属按上游定义的担责人，理由同 usageByUserRaw。
JOIN "user" u ON u.id = COALESCE(atq.accountable_user_id, (SELECT a2.owner_id FROM agent a2 WHERE a2.id = atq.agent_id))
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
GROUP BY u.id, u.name, u.email
ORDER BY 3 DESC
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("runtime by user: %w", err)
	}
	defer rows.Close()
	out := make([]NamedUsage, 0)
	for rows.Next() {
		var row NamedUsage
		if err := rows.Scan(&row.ID, &row.Name, &row.RunSeconds, &row.Tasks, &row.CancelledTasks, &row.FailedTasks, &row.TasksWithoutUsage); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (p *Postgres) usageByModel(ctx context.Context, days int) ([]NamedUsage, error) {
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
WHERE bucket_hour >= $1::timestamptz
GROUP BY LOWER(COALESCE(provider, '')), COALESCE(NULLIF(model, ''), '(unknown)')
`, cutoff(days))
	if err != nil {
		if isMissingRelationOrColumn(err) {
			return p.usageByModelRaw(ctx, days)
		}
		return nil, fmt.Errorf("usage by model: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	runtimeRows, err := p.runtimeByModel(ctx, days)
	if err != nil {
		return nil, err
	}
	return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
}

func (p *Postgres) usageByModelRaw(ctx context.Context, days int) ([]NamedUsage, error) {
	rows, err := p.pool.Query(ctx, `
SELECT '', '', '',
       LOWER(COALESCE(provider, '')), COALESCE(NULLIF(model, ''), '(unknown)'),
       COALESCE(SUM(input_tokens), 0),
       COALESCE(SUM(output_tokens), 0),
       COALESCE(SUM(cache_read_tokens), 0),
       COALESCE(SUM(cache_write_tokens), 0),
       COALESCE(SUM(cost_usd_ticks), 0),
       COALESCE(SUM(input_tokens) FILTER (WHERE cost_usd_ticks IS NULL), 0),
       COALESCE(SUM(output_tokens) FILTER (WHERE cost_usd_ticks IS NULL), 0),
       COALESCE(SUM(cache_read_tokens) FILTER (WHERE cost_usd_ticks IS NULL), 0),
       COALESCE(SUM(cache_write_tokens) FILTER (WHERE cost_usd_ticks IS NULL), 0),
       COUNT(DISTINCT task_id)
FROM task_usage
WHERE created_at >= $1::timestamptz
GROUP BY LOWER(COALESCE(provider, '')), COALESCE(NULLIF(model, ''), '(unknown)')
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("usage by model raw: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	runtimeRows, err := p.runtimeByModel(ctx, days)
	if err != nil {
		return nil, err
	}
	return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
}

func (p *Postgres) runtimeByModel(ctx context.Context, days int) ([]NamedUsage, error) {
	rows, err := p.pool.Query(ctx, `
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
  WHERE atq.status IN ('completed', 'failed', 'cancelled')
    AND atq.started_at IS NOT NULL
    AND atq.completed_at IS NOT NULL
    AND atq.completed_at >= $1::timestamptz
  GROUP BY tu.provider, COALESCE(NULLIF(tu.model, ''), '(unknown)'),
           atq.id, atq.completed_at, atq.started_at, atq.status
) s
GROUP BY 1, 2
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("runtime by model: %w", err)
	}
	defer rows.Close()
	out := make([]NamedUsage, 0)
	for rows.Next() {
		var provider, model string
		var row NamedUsage
		if err := rows.Scan(&provider, &model, &row.RunSeconds, &row.Tasks, &row.CancelledTasks, &row.FailedTasks); err != nil {
			return nil, err
		}
		name := usage.GroupingName(model, provider)
		row.ID = name
		row.Name = name
		out = append(out, row)
	}
	return out, rows.Err()
}

// usageByProvider 把窗口内用量按 provider 聚合。
// 保留 (provider, model) 分桶——估价必须逐桶做（ResolveRate 按 model 命中），
// 再由 foldNamed 按 ID=provider 折叠。SQL 聚合掉 model 会让费用永远估成 0。
func (p *Postgres) usageByProvider(ctx context.Context, days int) ([]NamedUsage, error) {
	rows, err := p.pool.Query(ctx, `
SELECT LOWER(COALESCE(provider, '')), LOWER(COALESCE(provider, '')), '',
       LOWER(COALESCE(provider, '')), COALESCE(model, ''),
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
WHERE bucket_hour >= $1::timestamptz
GROUP BY LOWER(COALESCE(provider, '')), COALESCE(model, '')
`, cutoff(days))
	if err != nil {
		if isMissingRelationOrColumn(err) {
			return p.usageByProviderRaw(ctx, days)
		}
		return nil, fmt.Errorf("usage by provider: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	return foldNamed(buckets), nil
}

func (p *Postgres) usageByProviderRaw(ctx context.Context, days int) ([]NamedUsage, error) {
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
WHERE tu.created_at >= $1::timestamptz
GROUP BY LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("usage by provider raw: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	return foldNamed(buckets), nil
}

// usageByProject 把窗口内用量按 project 聚合；无项目归到 "(未关联项目)"。
// 与 usageByProvider 同理保留 (provider, model) 分桶，foldNamed 按 ID=project 折叠估价；
// runtime 时长单独聚合后用 mergeRankMetrics 合并。
func (p *Postgres) usageByProject(ctx context.Context, days int) ([]NamedUsage, error) {
	rows, err := p.pool.Query(ctx, `
SELECT COALESCE(p.id::text, '(none)'), COALESCE(p.title, '(未关联项目)'), '',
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
LEFT JOIN project p ON p.id = h.project_id
WHERE h.bucket_hour >= $1::timestamptz
GROUP BY COALESCE(p.id::text, '(none)'), COALESCE(p.title, '(未关联项目)'),
         LOWER(COALESCE(h.provider, '')), COALESCE(h.model, '')
`, cutoff(days))
	if err != nil {
		if isMissingRelationOrColumn(err) {
			return p.usageByProjectRaw(ctx, days)
		}
		return nil, fmt.Errorf("usage by project: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	runtimeRows, err := p.runtimeByProject(ctx, days)
	if err != nil {
		return nil, err
	}
	return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
}

func (p *Postgres) usageByProjectRaw(ctx context.Context, days int) ([]NamedUsage, error) {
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
GROUP BY COALESCE(p.id::text, '(none)'), COALESCE(p.title, '(未关联项目)'),
         LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("usage by project raw: %w", err)
	}
	defer rows.Close()
	buckets, err := scanNamedModelBuckets(rows, true)
	if err != nil {
		return nil, err
	}
	runtimeRows, err := p.runtimeByProject(ctx, days)
	if err != nil {
		return nil, err
	}
	return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
}

// runtimeByProject 聚合窗口内已结束 task 的时长 / 数量 / 失败，按 issue → project 归属。
func (p *Postgres) runtimeByProject(ctx context.Context, days int) ([]NamedUsage, error) {
	rows, err := p.pool.Query(ctx, `
SELECT COALESCE(p.id::text, '(none)'), COALESCE(p.title, '(未关联项目)'),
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
  AND atq.completed_at >= $1::timestamptz
GROUP BY COALESCE(p.id::text, '(none)'), COALESCE(p.title, '(未关联项目)')
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("runtime by project: %w", err)
	}
	defer rows.Close()
	out := make([]NamedUsage, 0)
	for rows.Next() {
		var row NamedUsage
		if err := rows.Scan(&row.ID, &row.Name, &row.RunSeconds, &row.Tasks, &row.CancelledTasks, &row.FailedTasks, &row.TasksWithoutUsage); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// usageBySquad 把窗口内用量按小队聚合；未归属小队的独立运行归到「(独立运行)」。
//
// 这里刻意不读 task_usage_hourly.squad_id：该列由 rollup 管线写入（迁移 735/739），
// 实测存在“表结构已升级、历史桶 squad_id 仍全为 NULL”的库，走小时表会把小队消耗
// 全部算进「独立运行」，看起来正常但数字是错的。改从 task_usage 关联
// agent_task_queue，按 COALESCE(usage_squad_id, squad_id) 归属——与 multica 官方
// 看板的运行侧口径一致，三个指标同源。
// 小队被硬删时名字取不到，会并入「(独立运行)」；软删（archived）仍保留名字。
func (p *Postgres) usageBySquad(ctx context.Context, days int) ([]NamedUsage, error) {
	// usage_squad_id 是迁移 735 才加的列，老库缺列时退回只看 squad_id。
	for _, expr := range []string{"COALESCE(atq.usage_squad_id, atq.squad_id)", "atq.squad_id"} {
		buckets, err := p.querySquadUsageRaw(ctx, days, expr)
		if err != nil {
			if isMissingRelationOrColumn(err) {
				continue
			}
			return nil, err
		}
		runtimeRows, err := p.runtimeBySquad(ctx, days)
		if err != nil {
			return nil, err
		}
		return mergeRankMetrics(foldNamed(buckets), runtimeRows), nil
	}
	// 老库连 squad 归属列都没有：该维度不适用，返回空而不是让整页失败。
	return []NamedUsage{}, nil
}

func (p *Postgres) querySquadUsageRaw(ctx context.Context, days int, squadExpr string) ([]modelBucket, error) {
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
LEFT JOIN squad s ON s.id = `+squadExpr+`
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
GROUP BY COALESCE(s.id::text, '(none)'), COALESCE(s.name, '(独立运行)'),
         LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')
`, cutoff(days))
	if err != nil {
		return nil, err
	}
	buckets, err := scanNamedModelBuckets(rows, true)
	rows.Close()
	return buckets, err
}

// runtimeBySquad 是「按小队」的运行侧：时长、数量、失败与未上报用量。
// 归属读 COALESCE(usage_squad_id, squad_id)，与用量侧保持一致。
func (p *Postgres) runtimeBySquad(ctx context.Context, days int) ([]NamedUsage, error) {
	for _, expr := range []string{"COALESCE(atq.usage_squad_id, atq.squad_id)", "atq.squad_id"} {
		rows, err := p.pool.Query(ctx, `
SELECT COALESCE(s.id::text, '(none)'), COALESCE(s.name, '(独立运行)'),
       COALESCE(SUM(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at)))::bigint, 0),
       COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'cancelled')::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint,
       COUNT(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM task_usage tu WHERE tu.task_id = atq.id))::bigint
FROM agent_task_queue atq
LEFT JOIN squad s ON s.id = `+expr+`
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
GROUP BY COALESCE(s.id::text, '(none)'), COALESCE(s.name, '(独立运行)')
`, cutoff(days))
		if err != nil {
			if isMissingRelationOrColumn(err) {
				continue
			}
			return nil, fmt.Errorf("runtime by squad: %w", err)
		}
		out := make([]NamedUsage, 0)
		for rows.Next() {
			var row NamedUsage
			if err := rows.Scan(&row.ID, &row.Name, &row.RunSeconds, &row.Tasks, &row.CancelledTasks, &row.FailedTasks, &row.TasksWithoutUsage); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, row)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		return out, nil
	}
	return []NamedUsage{}, nil
}

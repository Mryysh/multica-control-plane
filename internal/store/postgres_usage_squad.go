package store

import (
	"context"
	"fmt"
	"sort"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

// squadMembers 按 (小队, 成员智能体) 汇总窗口内用量与运行指标，供排行榜展开成员消耗构成。
// 归属与 usageBySquad 一致：COALESCE(usage_squad_id, squad_id)；未归属小队（独立运行）不进入成员明细。
func (p *Postgres) squadMembers(ctx context.Context, days int) ([]SquadMemberUsage, error) {
	for _, expr := range []string{"COALESCE(atq.usage_squad_id, atq.squad_id)", "atq.squad_id"} {
		members, err := p.squadMembersWithExpr(ctx, days, expr)
		if err != nil {
			if isMissingRelationOrColumn(err) {
				continue
			}
			return nil, err
		}
		return members, nil
	}
	return []SquadMemberUsage{}, nil
}

func (p *Postgres) squadMembersWithExpr(ctx context.Context, days int, squadExpr string) ([]SquadMemberUsage, error) {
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
       COALESCE(s.leader_id = atq.agent_id, false),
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
JOIN squad s ON s.id = `+squadExpr+`
LEFT JOIN agent a ON a.id = atq.agent_id
LEFT JOIN workspace w ON w.id = s.workspace_id
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
GROUP BY s.id, atq.agent_id, a.name, w.name, s.leader_id, LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("squad member usage: %w", err)
	}
	for rows.Next() {
		var squadID, agentID, agentName, workspace, provider, model string
		var isLeader bool
		var input, output, cacheRead, cacheWrite, ticks, uin, uout, ucr, ucw int64
		if err := rows.Scan(&squadID, &agentID, &agentName, &workspace, &isLeader, &provider, &model,
			&input, &output, &cacheRead, &cacheWrite, &ticks, &uin, &uout, &ucr, &ucw); err != nil {
			rows.Close()
			return nil, err
		}
		item := ensure(squadID, agentID, agentName, workspace)
		if isLeader {
			item.IsLeader = true
		}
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
JOIN squad s ON s.id = `+squadExpr+`
LEFT JOIN agent a ON a.id = atq.agent_id
LEFT JOIN workspace w ON w.id = s.workspace_id
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
GROUP BY s.id, atq.agent_id, a.name, w.name
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("squad member runtime: %w", err)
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

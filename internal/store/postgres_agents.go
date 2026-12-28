package store

import (
	"context"
	"fmt"
	"sort"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

// Agents 返回活跃的 user 智能体运营档案：基础信息、窗口内运行/费用指标与绑定资产。
//
// 基础查询统一用 to_jsonb(a) 读取可选扩展列（diy_name / model / source_template_*）：
// 列不存在时取到 NULL 而不是报错，精简 schema 或旧库下不会整条 SQL 降级。
// 绑定资产、小队与来源模板分别查，缺表/缺列时降级为空，不影响主列表。
func (p *Postgres) Agents(ctx context.Context, days int) ([]AgentRow, error) {
	days = usage.ClampDays(days)
	rows, err := p.pool.Query(ctx, `
SELECT
  a.id,
  a.name,
  COALESCE(to_jsonb(a)->>'diy_name', '') AS diy_name,
  COALESCE(NULLIF(TRIM(to_jsonb(u)->>'chinese_name'), ''), NULLIF(TRIM(u.name), ''), COALESCE(to_jsonb(u)->>'email', ''), '') AS owner_name,
  COALESCE(to_jsonb(u)->>'oa_account', '') AS owner_oa_account,
  a.workspace_id,
  w.name AS workspace_name,
  COALESCE(NULLIF(TRIM(to_jsonb(a)->>'model'), ''), '') AS model,
  COALESCE(NULLIF(TRIM(to_jsonb(r)->>'custom_name'), ''), NULLIF(TRIM(r.name), ''), COALESCE(a.runtime_mode, '')) AS runtime_name,
  LOWER(TRIM(COALESCE(r.provider, ''))) AS runtime_provider,
  COALESCE(NULLIF(TRIM(r.runtime_mode), ''), COALESCE(a.runtime_mode, '')) AS runtime_mode,
  COALESCE(r.status, 'offline') AS runtime_status,
  r.last_seen_at,
  (SELECT MAX(atq.completed_at) FROM agent_task_queue atq
    WHERE atq.agent_id = a.id
      AND atq.status IN ('completed', 'failed', 'cancelled')
      AND atq.started_at IS NOT NULL) AS last_run_at,
  COALESCE((
    SELECT array_agg(DISTINCT il.name ORDER BY il.name)
    FROM agent_to_label atl
    JOIN issue_label il ON il.id = atl.label_id AND il.resource_type = 'agent' AND il.workspace_id = a.workspace_id
    WHERE atl.agent_id = a.id
  ), '{}') AS labels
FROM agent a
JOIN workspace w ON w.id = a.workspace_id
LEFT JOIN "user" u ON u.id = a.owner_id
LEFT JOIN agent_runtime r ON r.id = a.runtime_id
WHERE a.kind = 'user' AND a.archived_at IS NULL
ORDER BY a.name ASC
`)
	if err != nil {
		return nil, fmt.Errorf("list agents: %w", err)
	}
	defer rows.Close()

	out := make([]AgentRow, 0)
	index := map[string]int{}
	for rows.Next() {
		var r AgentRow
		if err := rows.Scan(
			&r.ID, &r.Name, &r.DiyName, &r.OwnerName, &r.OwnerOAAccount,
			&r.WorkspaceID, &r.Workspace, &r.Model,
			&r.RuntimeName, &r.RuntimeProvider, &r.RuntimeMode, &r.RuntimeStatus,
			&r.LastSeenAt, &r.LastRunAt, &r.Labels,
		); err != nil {
			return nil, err
		}
		if r.Labels == nil {
			r.Labels = []string{}
		}
		index[r.ID] = len(out)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// 窗口指标复用 /api/usage 的「按智能体」维度：口径（已开始的完成/失败/取消、
	// 未上报用量、费用估算）与统计页完全一致；已归档与已删除的桶不会匹配到本页。
	metrics, err := p.usageByAgent(ctx, days)
	if err != nil {
		return nil, fmt.Errorf("agents usage: %w", err)
	}
	for _, m := range metrics {
		i, ok := index[m.ID]
		if !ok {
			continue
		}
		a := &out[i]
		a.Tasks = m.Tasks
		a.FailedTasks = m.FailedTasks
		a.CancelledTasks = m.CancelledTasks
		a.CompletedTasks = m.Tasks - m.FailedTasks - m.CancelledTasks
		if a.CompletedTasks < 0 {
			a.CompletedTasks = 0
		}
		a.TasksWithoutUsage = m.TasksWithoutUsage
		a.RunSeconds = m.RunSeconds
		a.TotalTokens = m.TotalTokens
		a.CostUSD = m.CostUSD
		a.Active = a.Tasks > 0
	}

	bindings, err := p.agentBindings(ctx)
	if err != nil {
		return nil, err
	}
	for id, b := range bindings {
		i, ok := index[id]
		if !ok {
			continue
		}
		out[i].Skills = b.skills
		out[i].MCPServers = b.mcpServers
		out[i].Squads = b.squads
		out[i].TemplateName = b.templateName
	}

	// 默认按窗口内运行次数倒序，同次数保持 SQL 的名称顺序。
	sort.SliceStable(out, func(i, j int) bool { return out[i].Tasks > out[j].Tasks })
	return out, nil
}

type agentBindingSet struct {
	skills       []string
	mcpServers   []string
	squads       []string
	templateName string
}

// agentBindings 批量取每个智能体的已启用 Skill / MCP、所属小队与来源模板。
// 每类绑定独立执行：老库缺表或缺列时只跳过该类，不影响其它绑定与主列表。
func (p *Postgres) agentBindings(ctx context.Context) (map[string]*agentBindingSet, error) {
	out := map[string]*agentBindingSet{}
	pick := func(id string) *agentBindingSet {
		b := out[id]
		if b == nil {
			b = &agentBindingSet{}
			out[id] = b
		}
		return b
	}

	skills, err := p.agentBindingRows(ctx, `
SELECT DISTINCT asl.agent_id::text, s.name
FROM agent_skill asl
JOIN skill s ON s.id = asl.skill_id
WHERE COALESCE((to_jsonb(asl)->>'enabled')::boolean, true)
  AND COALESCE(TRIM(s.name), '') <> ''
ORDER BY s.name ASC
`)
	if err != nil {
		return nil, fmt.Errorf("agent skills: %w", err)
	}
	for _, row := range skills {
		pick(row[0]).skills = append(pick(row[0]).skills, row[1])
	}

	mcps, err := p.agentBindingRows(ctx, `
SELECT DISTINCT ams.agent_id::text, m.name
FROM agent_mcp_server ams
JOIN workspace_mcp_server m ON m.id = ams.server_id
WHERE COALESCE((to_jsonb(ams)->>'enabled')::boolean, true)
  AND COALESCE(TRIM(m.name), '') <> ''
ORDER BY m.name ASC
`)
	if err != nil {
		return nil, fmt.Errorf("agent mcp: %w", err)
	}
	for _, row := range mcps {
		pick(row[0]).mcpServers = append(pick(row[0]).mcpServers, row[1])
	}

	// 小队成员用 member_type='agent' 关联；sq.archived_at 缺失时按未归档处理。
	squads, err := p.agentBindingRows(ctx, `
SELECT DISTINCT sm.member_id::text, sq.name
FROM squad_member sm
JOIN squad sq ON sq.id = sm.squad_id
WHERE sm.member_type = 'agent'
  AND to_jsonb(sq)->>'archived_at' IS NULL
  AND COALESCE(TRIM(sq.name), '') <> ''
ORDER BY sq.name ASC
`)
	if err != nil {
		return nil, fmt.Errorf("agent squads: %w", err)
	}
	for _, row := range squads {
		pick(row[0]).squads = append(pick(row[0]).squads, row[1])
	}

	// 来源模板：优先取创建时记录的版本名，缺版本时退回该模板最新版本名。
	templates, err := p.agentBindingRows(ctx, `
SELECT a.id::text,
       COALESCE(
         NULLIF(TRIM(v.name), ''),
         COALESCE((
           SELECT NULLIF(TRIM(v2.name), '')
           FROM agent_template_version v2
           WHERE v2.template_id::text = to_jsonb(a)->>'source_template_id'
           ORDER BY v2.number DESC
           LIMIT 1
         ), '')
       ) AS template_name
FROM agent a
LEFT JOIN agent_template_version v ON v.id::text = to_jsonb(a)->>'source_template_version_id'
WHERE a.kind = 'user' AND a.archived_at IS NULL
`)
	if err != nil {
		return nil, fmt.Errorf("agent templates: %w", err)
	}
	for _, row := range templates {
		pick(row[0]).templateName = row[1]
	}
	return out, nil
}

// agentBindingRows 执行「智能体 ID, 绑定名称」查询；缺表/缺列时返回空结果。
func (p *Postgres) agentBindingRows(ctx context.Context, sql string) ([][2]string, error) {
	rows, err := p.pool.Query(ctx, sql)
	if err != nil {
		if isMissingRelationOrColumn(err) {
			return nil, nil
		}
		return nil, err
	}
	defer rows.Close()
	out := make([][2]string, 0)
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		if name != "" {
			out = append(out, [2]string{id, name})
		}
	}
	return out, rows.Err()
}

package store

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

// agentFailureBucket 是一条 (智能体, 原始原因) 的计数，只在 store 内部流转。
type agentFailureBucket struct {
	AgentID   string
	AgentName string
	Workspace string
	Reason    string
	Count     int64
}

// squadFailureBucket 是一条 (小队, 原始原因) 的计数，只在 store 内部流转。
type squadFailureBucket struct {
	SquadID   string
	SquadName string
	Workspace string
	Reason    string
	Count     int64
}

// Errors 汇总窗口内的失败运行。只数完成 + 失败的运行：主动取消不是错误，
// 既不计进失败数，也不进失败率的分母（与 Multica 统计页「错误」tab 同口径）。
func (p *Postgres) Errors(ctx context.Context, days int, filter ReportFilter) (ErrorReport, error) {
	days = usage.ClampDays(days)
	var (
		dailyRows []failureBucket
		agentRows []agentFailureBucket
		squadRows []squadFailureBucket
	)
	if err := runParallel(ctx, usageQueryConcurrency,
		func(ctx context.Context) (err error) {
			dailyRows, err = p.failureDailyRows(ctx, days, filter)
			return err
		},
		func(ctx context.Context) (err error) {
			agentRows, err = p.failureAgentRows(ctx, days, filter)
			return err
		},
		func(ctx context.Context) (err error) {
			squadRows, err = p.failureSquadRows(ctx, days, filter)
			return err
		},
	); err != nil {
		return ErrorReport{}, err
	}
	return buildErrorReport(dailyRows, agentRows, squadRows, days), nil
}

// failureDailyRows 按自然日 × 原始原因计数。空原因那一行是该日的成功次数，
// 用来做失败率的分母；失败但没写原因的老记录折成 unclassified，不会被当成成功。
func (p *Postgres) failureDailyRows(ctx context.Context, days int, filter ReportFilter) ([]failureBucket, error) {
	b := newFilterArgs(cutoff(days))
	cond := b.projectCond("i", filter) + b.workspaceCond("i", "atq", filter) + b.squadCond("atq", filter)
	rows, err := p.pool.Query(ctx, `
SELECT
  (atq.completed_at AT TIME ZONE 'Asia/Shanghai')::date::text,
  CASE
    WHEN atq.status = 'failed'
      THEN COALESCE(NULLIF(atq.failure_reason, ''), 'unclassified')
    ELSE ''
  END AS reason,
  COUNT(*)::bigint
FROM agent_task_queue atq
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE atq.status IN ('completed', 'failed')
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz`+cond+`
GROUP BY 1, 2
ORDER BY 1`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("failure daily: %w", err)
	}
	defer rows.Close()
	out := make([]failureBucket, 0)
	for rows.Next() {
		var row failureBucket
		if err := rows.Scan(&row.Date, &row.Reason, &row.Count); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (p *Postgres) failureAgentRows(ctx context.Context, days int, filter ReportFilter) ([]agentFailureBucket, error) {
	b := newFilterArgs(cutoff(days))
	cond := b.projectCond("i", filter) + b.workspaceCond("i", "atq", filter) + b.squadCond("atq", filter)
	rows, err := p.pool.Query(ctx, `
SELECT
  COALESCE(a.id::text, atq.agent_id::text),
  COALESCE(a.name, '(已删除智能体)'),
  COALESCE(w.name, ''),
  CASE
    WHEN atq.status = 'failed'
      THEN COALESCE(NULLIF(atq.failure_reason, ''), 'unclassified')
    ELSE ''
  END AS reason,
  COUNT(*)::bigint
FROM agent_task_queue atq
LEFT JOIN agent a ON a.id = atq.agent_id
LEFT JOIN workspace w ON w.id = a.workspace_id
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE atq.status IN ('completed', 'failed')
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz`+cond+`
GROUP BY 1, 2, 3, 4`, b.args...)
	if err != nil {
		return nil, fmt.Errorf("failure by agent: %w", err)
	}
	defer rows.Close()
	out := make([]agentFailureBucket, 0)
	for rows.Next() {
		var row agentFailureBucket
		if err := rows.Scan(&row.AgentID, &row.AgentName, &row.Workspace, &row.Reason, &row.Count); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (p *Postgres) failureSquadRows(ctx context.Context, days int, filter ReportFilter) ([]squadFailureBucket, error) {
	b := newFilterArgs(cutoff(days))
	projectCond := b.projectCond("i", filter)
	workspaceCond := b.workspaceCond("i", "atq", filter)
	squadCond := b.squadCond("atq", filter)
	for _, expr := range []string{"COALESCE(atq.usage_squad_id, atq.squad_id)", "atq.squad_id"} {
		rows, err := p.pool.Query(ctx, `
SELECT
  s.id::text,
  COALESCE(NULLIF(s.name, ''), '(未命名小队)'),
  COALESCE(w.name, ''),
  CASE
    WHEN atq.status = 'failed'
      THEN COALESCE(NULLIF(atq.failure_reason, ''), 'unclassified')
    ELSE ''
  END AS reason,
  COUNT(*)::bigint
FROM agent_task_queue atq
JOIN squad s ON s.id = `+expr+`
LEFT JOIN workspace w ON w.id = s.workspace_id
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE atq.status IN ('completed', 'failed')
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz`+projectCond+workspaceCond+squadCond+`
GROUP BY 1, 2, 3, 4`, b.args...)
		if err != nil {
			if isMissingRelationOrColumn(err) {
				continue
			}
			return nil, fmt.Errorf("failure by squad: %w", err)
		}
		out := make([]squadFailureBucket, 0)
		for rows.Next() {
			var row squadFailureBucket
			if err := rows.Scan(&row.SquadID, &row.SquadName, &row.Workspace, &row.Reason, &row.Count); err != nil {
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
	return []squadFailureBucket{}, nil
}

func buildErrorReport(dailyRows []failureBucket, agentRows []agentFailureBucket, squadRows []squadFailureBucket, days int) ErrorReport {
	report := ErrorReport{ActiveWindowDays: days}

	byDate := map[string]*failureBucketRows{}
	reasonTotals := map[string]int64{}
	classTotals := map[string]int64{}
	for _, row := range dailyRows {
		b := byDate[row.Date]
		if b == nil {
			b = &failureBucketRows{}
			byDate[row.Date] = b
		}
		b.add(row.Reason, row.Count)
		if row.Reason != "" {
			reasonTotals[row.Reason] += row.Count
			classTotals[failureClassOf(row.Reason)] += row.Count
		}
	}
	for date, b := range byDate {
		report.Daily = append(report.Daily, FailureDay{
			Date:    date,
			Failed:  b.failed(),
			Total:   b.total(),
			Classes: b.classes(),
		})
	}
	report.Daily = fillFailureWindow(report.Daily, days)
	for _, d := range report.Daily {
		report.Totals.Failed += d.Failed
		report.Totals.Total += d.Total
	}
	report.Classes = sortFailureClasses(classTotals)

	report.Reasons = make([]FailureReasonCount, 0, len(reasonTotals))
	for reason, count := range reasonTotals {
		report.Reasons = append(report.Reasons, FailureReasonCount{
			Name:  reason,
			Class: failureClassOf(reason),
			Count: count,
		})
	}
	sort.Slice(report.Reasons, func(i, j int) bool {
		if report.Reasons[i].Count != report.Reasons[j].Count {
			return report.Reasons[i].Count > report.Reasons[j].Count
		}
		return report.Reasons[i].Name < report.Reasons[j].Name
	})

	byAgent := map[string]*failureBucketRows{}
	names := map[string]agentFailureBucket{}
	order := make([]string, 0, len(agentRows))
	for _, row := range agentRows {
		b := byAgent[row.AgentID]
		if b == nil {
			b = &failureBucketRows{}
			byAgent[row.AgentID] = b
			names[row.AgentID] = row
			order = append(order, row.AgentID)
		}
		b.add(row.Reason, row.Count)
	}
	report.ByAgent = make([]AgentFailureRow, 0, len(order))
	for _, id := range order {
		b := byAgent[id]
		if b.failed() == 0 {
			// 一次都没失败的智能体不进错误榜：这个榜回答的是「谁在出错」。
			continue
		}
		report.ByAgent = append(report.ByAgent, AgentFailureRow{
			AgentID:   id,
			AgentName: names[id].AgentName,
			Workspace: names[id].Workspace,
			Failed:    b.failed(),
			Total:     b.total(),
			Classes:   b.classes(),
		})
	}
	sort.Slice(report.ByAgent, func(i, j int) bool {
		if report.ByAgent[i].Failed != report.ByAgent[j].Failed {
			return report.ByAgent[i].Failed > report.ByAgent[j].Failed
		}
		return report.ByAgent[i].AgentName < report.ByAgent[j].AgentName
	})

	bySquad := map[string]*failureBucketRows{}
	squadNames := map[string]squadFailureBucket{}
	squadOrder := make([]string, 0, len(squadRows))
	for _, row := range squadRows {
		b := bySquad[row.SquadID]
		if b == nil {
			b = &failureBucketRows{}
			bySquad[row.SquadID] = b
			squadNames[row.SquadID] = row
			squadOrder = append(squadOrder, row.SquadID)
		}
		b.add(row.Reason, row.Count)
	}
	report.BySquad = make([]SquadFailureRow, 0, len(squadOrder))
	for _, id := range squadOrder {
		b := bySquad[id]
		if b.failed() == 0 {
			continue
		}
		report.BySquad = append(report.BySquad, SquadFailureRow{
			SquadID:   id,
			SquadName: squadNames[id].SquadName,
			Workspace: squadNames[id].Workspace,
			Failed:    b.failed(),
			Total:     b.total(),
			Classes:   b.classes(),
		})
	}
	sort.Slice(report.BySquad, func(i, j int) bool {
		if report.BySquad[i].Failed != report.BySquad[j].Failed {
			return report.BySquad[i].Failed > report.BySquad[j].Failed
		}
		return report.BySquad[i].SquadName < report.BySquad[j].SquadName
	})
	return report
}

// fillFailureWindow 补上窗口内没有失败的日期，图里不会缺柱。
func fillFailureWindow(rows []FailureDay, days int) []FailureDay {
	if days <= 0 {
		return rows
	}
	loc := shanghaiLoc()
	today := time.Now().In(loc)
	byDate := make(map[string]FailureDay, len(rows))
	for _, row := range rows {
		byDate[row.Date] = row
	}
	out := make([]FailureDay, 0, days)
	for i := days - 1; i >= 0; i-- {
		date := today.AddDate(0, 0, -i).Format("2006-01-02")
		row := byDate[date]
		row.Date = date
		if row.Classes == nil {
			row.Classes = emptyFailureClasses()
		}
		out = append(out, row)
	}
	return out
}

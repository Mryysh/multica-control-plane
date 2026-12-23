package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

// Runs 返回窗口内有终态运行的任务（issue），按最近运行时间倒序，最多 200 条。
func (p *Postgres) Runs(ctx context.Context, days int) (RunList, error) {
	days = usage.ClampDays(days)
	out := RunList{ActiveWindowDays: days, Items: []RunIssueRow{}}
	if err := p.pool.QueryRow(ctx, `
WITH scoped AS (
  SELECT atq.issue_id, atq.status, atq.started_at, atq.completed_at
  FROM agent_task_queue atq
  WHERE atq.issue_id IS NOT NULL
    AND atq.status IN ('completed', 'failed', 'cancelled')
    AND atq.started_at IS NOT NULL
    AND atq.completed_at IS NOT NULL
    AND atq.completed_at >= $1::timestamptz
),
per_issue AS (
  SELECT issue_id, COUNT(*) FILTER (WHERE status IN ('failed', 'cancelled'))::bigint AS bad
  FROM scoped
  GROUP BY issue_id
)
SELECT (SELECT COUNT(*)::bigint FROM per_issue),
       (SELECT COUNT(*)::bigint FROM scoped),
       (SELECT COUNT(*) FILTER (WHERE status = 'failed')::bigint FROM scoped),
       (SELECT COUNT(*) FILTER (WHERE status = 'cancelled')::bigint FROM scoped),
       (SELECT COALESCE(SUM(EXTRACT(EPOCH FROM (completed_at - started_at)))::bigint, 0) FROM scoped),
       (SELECT COUNT(*)::bigint FROM per_issue WHERE bad = 0)`, cutoff(days)).Scan(
		&out.Total, &out.Summary.Runs, &out.Summary.Failed, &out.Summary.Cancelled, &out.Summary.RunSeconds, &out.Summary.CleanTasks,
	); err != nil {
		return RunList{}, fmt.Errorf("runs summary: %w", err)
	}
	rows, err := p.pool.Query(ctx, `
SELECT i.id::text,
       COALESCE(w.issue_prefix, ''),
       COALESCE(i.number, 0),
       COALESCE(i.title, ''),
       COALESCE(w.name, ''),
       COALESCE(p.title, ''),
       COALESCE((ARRAY_AGG(COALESCE(a.name, '') ORDER BY atq.completed_at DESC))[1], ''),
       COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'cancelled')::bigint,
       COALESCE(SUM(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at)))::bigint, 0),
       MAX(atq.completed_at)
FROM agent_task_queue atq
JOIN issue i ON i.id = atq.issue_id
JOIN workspace w ON w.id = i.workspace_id
LEFT JOIN project p ON p.id = i.project_id
LEFT JOIN agent a ON a.id = atq.agent_id
WHERE atq.issue_id IS NOT NULL
  AND atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
GROUP BY i.id, w.issue_prefix, i.number, i.title, w.name, p.title
ORDER BY MAX(atq.completed_at) DESC
LIMIT 200`, cutoff(days))
	if err != nil {
		return RunList{}, fmt.Errorf("runs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var row RunIssueRow
		var prefix string
		var number int64
		if err := rows.Scan(
			&row.IssueID, &prefix, &number, &row.Title,
			&row.Workspace, &row.Project, &row.Agent,
			&row.Runs, &row.Failed, &row.Cancelled, &row.RunSeconds, &row.LastRunAt,
		); err != nil {
			return RunList{}, err
		}
		row.Identifier = issueIdentifier(prefix, number, row.IssueID)
		out.Items = append(out.Items, row)
	}
	return out, rows.Err()
}

func issueIdentifier(prefix string, number int64, id string) string {
	if prefix != "" && number > 0 {
		return fmt.Sprintf("%s-%d", prefix, number)
	}
	if number > 0 {
		return fmt.Sprintf("#%d", number)
	}
	if len(id) > 8 {
		return id[:8]
	}
	if id == "" {
		return "—"
	}
	return id
}

// RunDetail 返回一个任务在窗口内的运行记录与逐次费用。
func (p *Postgres) RunDetail(ctx context.Context, issueID string, days int) (IssueRunDetail, error) {
	days = usage.ClampDays(days)
	var detail IssueRunDetail
	var prefix string
	var number int64
	err := p.pool.QueryRow(ctx, `
SELECT i.id::text, COALESCE(w.issue_prefix, ''), COALESCE(i.number, 0),
       COALESCE(i.title, ''), COALESCE(w.name, ''), COALESCE(p.title, '')
FROM issue i
JOIN workspace w ON w.id = i.workspace_id
LEFT JOIN project p ON p.id = i.project_id
WHERE i.id = $1`, issueID).Scan(&detail.IssueID, &prefix, &number, &detail.Title, &detail.Workspace, &detail.Project)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return IssueRunDetail{}, ErrNotFound
		}
		return IssueRunDetail{}, fmt.Errorf("run detail issue: %w", err)
	}
	detail.Identifier = issueIdentifier(prefix, number, detail.IssueID)

	since := cutoff(days)
	runs, err := p.issueRuns(ctx, issueID, since)
	if err != nil {
		return IssueRunDetail{}, err
	}
	buckets, err := p.runUsageBuckets(ctx, issueID, since)
	if err != nil {
		return IssueRunDetail{}, err
	}
	detail.Runs = priceRuns(runs, buckets)
	detail.Totals = sumRunTotals(detail.Runs)
	return detail, nil
}

type issueRunMeta struct {
	RunID         string
	AgentID       string
	Agent         string
	Status        string
	FailureReason string
	StartedAt     time.Time
	CompletedAt   time.Time
	RunSeconds    int64
	Trigger       string
}

func (p *Postgres) issueRuns(ctx context.Context, issueID string, since time.Time) ([]issueRunMeta, error) {
	queries := []string{
		`
SELECT atq.id::text, COALESCE(atq.agent_id::text, ''), COALESCE(a.name, '—'),
       atq.status, COALESCE(atq.failure_reason, ''), atq.started_at, atq.completed_at,
       COALESCE(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at))::bigint, 0),
       COALESCE(atq.trigger_summary, ''), COALESCE(atq.trigger_evidence_kind, '')
FROM agent_task_queue atq
LEFT JOIN agent a ON a.id = atq.agent_id
WHERE atq.issue_id = $1
  AND atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $2::timestamptz
ORDER BY atq.started_at DESC, atq.id DESC`,
		`
SELECT atq.id::text, COALESCE(atq.agent_id::text, ''), COALESCE(a.name, '—'),
       atq.status, COALESCE(atq.failure_reason, ''), atq.started_at, atq.completed_at,
       COALESCE(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at))::bigint, 0),
       '', ''
FROM agent_task_queue atq
LEFT JOIN agent a ON a.id = atq.agent_id
WHERE atq.issue_id = $1
  AND atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $2::timestamptz
ORDER BY atq.started_at DESC, atq.id DESC`,
	}
	var rows pgx.Rows
	var err error
	for i, q := range queries {
		rows, err = p.pool.Query(ctx, q, issueID, since)
		if err == nil {
			break
		}
		if i == len(queries)-1 || !isMissingRelationOrColumn(err) {
			return nil, fmt.Errorf("issue runs: %w", err)
		}
	}
	defer rows.Close()

	out := make([]issueRunMeta, 0)
	for rows.Next() {
		var r issueRunMeta
		var summary, kind string
		if err := rows.Scan(
			&r.RunID, &r.AgentID, &r.Agent, &r.Status, &r.FailureReason,
			&r.StartedAt, &r.CompletedAt, &r.RunSeconds, &summary, &kind,
		); err != nil {
			return nil, err
		}
		r.Trigger = runTrigger(summary, kind)
		out = append(out, r)
	}
	return out, rows.Err()
}

type runUsageBucket struct {
	RunID            string
	Provider         string
	Model            string
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	CostTicks        int64
}

func (p *Postgres) runUsageBuckets(ctx context.Context, issueID string, since time.Time) (map[string][]runUsageBucket, error) {
	rows, err := p.pool.Query(ctx, `
SELECT tu.task_id::text, LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, ''),
       COALESCE(SUM(tu.input_tokens), 0), COALESCE(SUM(tu.output_tokens), 0),
       COALESCE(SUM(tu.cache_read_tokens), 0), COALESCE(SUM(tu.cache_write_tokens), 0),
       COALESCE(SUM(tu.cost_usd_ticks), 0)
FROM task_usage tu
JOIN agent_task_queue atq ON atq.id = tu.task_id
WHERE atq.issue_id = $1
  AND atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $2::timestamptz
GROUP BY tu.task_id, LOWER(COALESCE(tu.provider, '')), COALESCE(tu.model, '')`, issueID, since)
	if err != nil {
		return nil, fmt.Errorf("run usage: %w", err)
	}
	defer rows.Close()
	out := map[string][]runUsageBucket{}
	for rows.Next() {
		var b runUsageBucket
		if err := rows.Scan(
			&b.RunID, &b.Provider, &b.Model,
			&b.InputTokens, &b.OutputTokens, &b.CacheReadTokens, &b.CacheWriteTokens, &b.CostTicks,
		); err != nil {
			return nil, err
		}
		out[b.RunID] = append(out[b.RunID], b)
	}
	return out, rows.Err()
}

// priceRuns 把每次运行的用量桶折算成费用明细与模型列表，口径与用量统计一致。
func priceRuns(runs []issueRunMeta, buckets map[string][]runUsageBucket) []TaskRun {
	out := make([]TaskRun, 0, len(runs))
	for _, meta := range runs {
		run := TaskRun{
			RunID:         meta.RunID,
			AgentID:       meta.AgentID,
			Agent:         meta.Agent,
			Status:        meta.Status,
			FailureReason: meta.FailureReason,
			Trigger:       meta.Trigger,
			StartedAt:     meta.StartedAt,
			CompletedAt:   meta.CompletedAt,
			RunSeconds:    meta.RunSeconds,
			Models:        []RunModelUsage{},
			Unpriced:      []string{},
		}
		unpriced := map[string]struct{}{}
		var input, cacheRead, cacheWrite int64
		for _, b := range buckets[meta.RunID] {
			run.HasUsage = true
			p := usage.Priceable{
				Provider:         b.Provider,
				Model:            b.Model,
				InputTokens:      b.InputTokens,
				OutputTokens:     b.OutputTokens,
				CacheReadTokens:  b.CacheReadTokens,
				CacheWriteTokens: b.CacheWriteTokens,
				CostTicks:        b.CostTicks,
			}
			parts := usage.EstimateCostBreakdown(p)
			cost := parts.Total()
			modelRow := RunModelUsage{
				Provider:         b.Provider,
				Model:            b.Model,
				InputTokens:      b.InputTokens,
				OutputTokens:     b.OutputTokens,
				CacheReadTokens:  b.CacheReadTokens,
				CacheWriteTokens: b.CacheWriteTokens,
				TotalTokens:      usage.TotalTokens(b.InputTokens, b.OutputTokens, b.CacheReadTokens, b.CacheWriteTokens),
				CostUSD:          cost,
			}
			if key := usage.UnmappedKey(p); key != "" {
				modelRow.Unpriced = true
				unpriced[key] = struct{}{}
			}
			run.Models = append(run.Models, modelRow)
			run.InputTokens += b.InputTokens
			run.OutputTokens += b.OutputTokens
			run.CacheReadTokens += b.CacheReadTokens
			run.CacheWriteTokens += b.CacheWriteTokens
			run.CostUSD += cost
			run.Cost.Input += parts.Input
			run.Cost.Output += parts.Output
			run.Cost.CacheRead += parts.CacheRead
			run.Cost.CacheWrite += parts.CacheWrite
			run.CacheSavingsUSD += usage.CacheSavings(p)
			input += b.InputTokens
			cacheRead += b.CacheReadTokens
			cacheWrite += b.CacheWriteTokens
		}
		run.TotalTokens = usage.TotalTokens(run.InputTokens, run.OutputTokens, run.CacheReadTokens, run.CacheWriteTokens)
		run.Cost.Total = run.CostUSD
		run.CacheHitRate = usage.CacheHitRate(input, cacheRead, cacheWrite)
		for key := range unpriced {
			run.Unpriced = append(run.Unpriced, key)
		}
		sort.Strings(run.Unpriced)
		sort.SliceStable(run.Models, func(i, j int) bool {
			if run.Models[i].CostUSD != run.Models[j].CostUSD {
				return run.Models[i].CostUSD > run.Models[j].CostUSD
			}
			if run.Models[i].TotalTokens != run.Models[j].TotalTokens {
				return run.Models[i].TotalTokens > run.Models[j].TotalTokens
			}
			return run.Models[i].Model < run.Models[j].Model
		})
		out = append(out, run)
	}
	return out
}

func sumRunTotals(runs []TaskRun) RunTotals {
	var t RunTotals
	t.Runs = int64(len(runs))
	unpriced := map[string]struct{}{}
	var input, cacheRead, cacheWrite int64
	var firstStart, lastEnd time.Time
	for _, run := range runs {
		t.RunSeconds += run.RunSeconds
		if run.Status == "failed" {
			t.Failed++
		}
		if run.Status == "cancelled" {
			t.Cancelled++
		}
		if !run.HasUsage {
			t.RunsWithoutUsage++
		}
		t.InputTokens += run.InputTokens
		t.OutputTokens += run.OutputTokens
		t.CacheReadTokens += run.CacheReadTokens
		t.CacheWriteTokens += run.CacheWriteTokens
		t.TotalTokens += run.TotalTokens
		t.CostUSD += run.CostUSD
		t.Cost.Input += run.Cost.Input
		t.Cost.Output += run.Cost.Output
		t.Cost.CacheRead += run.Cost.CacheRead
		t.Cost.CacheWrite += run.Cost.CacheWrite
		t.CacheSavingsUSD += run.CacheSavingsUSD
		input += run.InputTokens
		cacheRead += run.CacheReadTokens
		cacheWrite += run.CacheWriteTokens
		for _, key := range run.Unpriced {
			unpriced[key] = struct{}{}
		}
		if !run.StartedAt.IsZero() && (firstStart.IsZero() || run.StartedAt.Before(firstStart)) {
			firstStart = run.StartedAt
		}
		if !run.CompletedAt.IsZero() && (lastEnd.IsZero() || run.CompletedAt.After(lastEnd)) {
			lastEnd = run.CompletedAt
		}
	}
	t.Cost.Total = t.CostUSD
	t.CacheHitRate = usage.CacheHitRate(input, cacheRead, cacheWrite)
	if !firstStart.IsZero() && !lastEnd.IsZero() && lastEnd.After(firstStart) {
		t.ElapsedSeconds = int64(lastEnd.Sub(firstStart).Seconds())
	}
	t.Unpriced = make([]string, 0, len(unpriced))
	for key := range unpriced {
		t.Unpriced = append(t.Unpriced, key)
	}
	sort.Strings(t.Unpriced)
	return t
}

var triggerMentionRe = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)

// runTrigger 把触发摘要整理成一句可读文本；没有摘要时按触发来源给默认名称。
func runTrigger(summary, kind string) string {
	text := strings.TrimSpace(summary)
	if text != "" {
		text = triggerMentionRe.ReplaceAllString(text, "$1")
		text = strings.NewReplacer("\r", " ", "\n", " ", "\t", " ", "#", " ", "*", " ", "\x60", " ", ">", " ").Replace(text)
		text = strings.Join(strings.Fields(text), " ")
		if text != "" {
			runes := []rune(text)
			if len(runes) > 80 {
				return string(runes[:80]) + "…"
			}
			return text
		}
	}
	switch kind {
	case "issue_assignment":
		return "首次运行"
	case "chat":
		return "对话触发"
	case "autopilot_run":
		return "定时触发"
	case "rerun", "retry":
		return "重新运行"
	case "comment":
		return "评论触发"
	default:
		return "首次运行"
	}
}

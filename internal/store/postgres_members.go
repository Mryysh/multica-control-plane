package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

func (p *Postgres) MemberBoard(ctx context.Context, id string, days int) (MemberBoard, error) {
	days = usage.ClampDays(days)
	var b MemberBoard
	b.ID = id
	err := p.pool.QueryRow(ctx, `SELECT COALESCE(name, '') FROM "user" WHERE id = $1::uuid`, id).Scan(&b.Name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MemberBoard{}, ErrNotFound
		}
		return MemberBoard{}, fmt.Errorf("member: %w", err)
	}
	since := cutoff(days)
	// Total 是窗口内创建（流量），Open 是当前存量（手上还没关的），
	// Done 是窗口内办结（流量，含窗口前创建的旧任务）。三者分母不同，不能相减。
	err = p.pool.QueryRow(ctx, `
SELECT COUNT(*)::bigint
FROM issue i
WHERE `+memberIssueScope("$1::uuid")+`
  AND i.created_at >= $2::timestamptz
`, id, since).Scan(&b.Total)
	if err != nil {
		return MemberBoard{}, fmt.Errorf("member issues: %w", err)
	}
	err = p.pool.QueryRow(ctx, `
SELECT COUNT(*)::bigint
FROM issue i
WHERE `+memberIssueScope("$1::uuid")+`
  AND `+p.openExpr("i")+`
`, id).Scan(&b.Open)
	if err != nil {
		return MemberBoard{}, fmt.Errorf("member open issues: %w", err)
	}
	err = p.pool.QueryRow(ctx, `
SELECT COUNT(*)::bigint
FROM issue i
WHERE `+memberIssueScope("$1::uuid")+`
  AND `+p.doneExpr("i")+`
  AND i.updated_at >= $2::timestamptz
`, id, since).Scan(&b.Done)
	if err != nil {
		return MemberBoard{}, fmt.Errorf("member done issues: %w", err)
	}
	// 已办结的事是谁了结的：本人 / 名下智能体，还是别人。与 b.Done 同一批任务，
	// 三项之和应等于 b.Done；老库没有 assignee 列时留 0，前端据此不显示拆分。
	if err := p.pool.QueryRow(ctx, `
SELECT
  COUNT(*) FILTER (WHERE (i.assignee_type = 'member' AND i.assignee_id = $1::uuid)
                      OR (i.assignee_type = 'agent' AND EXISTS (
                            SELECT 1 FROM agent ag
                             WHERE ag.id = i.assignee_id AND ag.owner_id = $1::uuid)))::bigint,
  COUNT(*) FILTER (WHERE i.assignee_type IS NOT NULL AND i.assignee_id IS NOT NULL
                     AND NOT ((i.assignee_type = 'member' AND i.assignee_id = $1::uuid)
                       OR (i.assignee_type = 'agent' AND EXISTS (
                            SELECT 1 FROM agent ag
                             WHERE ag.id = i.assignee_id AND ag.owner_id = $1::uuid))))::bigint,
  COUNT(*) FILTER (WHERE i.assignee_type IS NULL OR i.assignee_id IS NULL)::bigint
FROM issue i
WHERE `+memberIssueScope("$1::uuid")+`
  AND `+p.doneExpr("i")+`
  AND i.updated_at >= $2::timestamptz
`, id, since).Scan(&b.DoneBy.Self, &b.DoneBy.Other, &b.DoneBy.Unassigned); err != nil && !isMissingRelationOrColumn(err) {
		return MemberBoard{}, fmt.Errorf("member done breakdown: %w", err)
	}
	if err := p.pool.QueryRow(ctx, `
SELECT COUNT(*)::bigint
FROM issue i
WHERE `+memberIssueScope("$1::uuid")+`
  AND `+p.openExpr("i")+`
  AND i.due_date IS NOT NULL
  AND i.due_date < (CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Shanghai')::date
`, id).Scan(&b.Overdue); err != nil && !isMissingRelationOrColumn(err) {
		return MemberBoard{}, fmt.Errorf("member overdue: %w", err)
	}
	b.ByStatus, err = p.memberCounts(ctx, `
SELECT COALESCE(NULLIF(i.status, ''), '(无状态)'), COUNT(*)::bigint
FROM issue i
WHERE `+memberIssueScope("$1::uuid")+`
  AND i.created_at >= $2::timestamptz
GROUP BY 1 ORDER BY 2 DESC
`, id, since)
	if err != nil {
		return MemberBoard{}, err
	}
	b.ByPriority, err = p.memberCounts(ctx, `
SELECT COALESCE(NULLIF(i.priority, ''), 'none'), COUNT(*)::bigint
FROM issue i
WHERE `+memberIssueScope("$1::uuid")+`
  AND i.created_at >= $2::timestamptz
GROUP BY 1 ORDER BY 2 DESC
`, id, since)
	if err != nil && !isMissingRelationOrColumn(err) {
		return MemberBoard{}, err
	}
	b.ByAgent, err = p.memberAgents(ctx, id, since)
	if err != nil {
		return MemberBoard{}, err
	}
	created, err := p.memberDayCounts(ctx, `
SELECT (i.created_at AT TIME ZONE 'Asia/Shanghai')::date::text, COUNT(*)::bigint
FROM issue i
WHERE `+memberIssueScope("$1::uuid")+`
  AND i.created_at >= $2::timestamptz
GROUP BY 1
`, id, since)
	if err != nil {
		return MemberBoard{}, err
	}
	done, err := p.memberDayCounts(ctx, `
SELECT (i.updated_at AT TIME ZONE 'Asia/Shanghai')::date::text, COUNT(*)::bigint
FROM issue i
WHERE `+memberIssueScope("$1::uuid")+`
  AND `+p.doneExpr("i")+`
  AND i.updated_at >= $2::timestamptz
GROUP BY 1
`, id, since)
	if err != nil {
		return MemberBoard{}, err
	}
	b.Daily = fillMemberDays(created, done, days)
	b.DueSoon, err = p.memberDueSoon(ctx, id)
	if err != nil {
		return MemberBoard{}, err
	}
	return b, nil
}

func (p *Postgres) memberCounts(ctx context.Context, q, id string, since time.Time) ([]NamedCount, error) {
	rows, err := p.pool.Query(ctx, q, id, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NamedCount{}
	for rows.Next() {
		var n NamedCount
		if err := rows.Scan(&n.Name, &n.Count); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// memberAgents 统计这个人窗口内的智能体运行。
// 名下私有，以及可被他人调用的公共智能体（自己拥有，或自己发起 / 担责的运行）。
// 旧库没有 permission_mode 或担责列时，退回只按 owner_id 统计。
func (p *Postgres) memberAgents(ctx context.Context, id string, since time.Time) ([]MemberAgent, error) {
	const rich = `
SELECT a.id::text,
       COALESCE(NULLIF(a.name, ''), '(未命名)'),
       COUNT(*)::bigint,
       CASE WHEN COALESCE(a.permission_mode, 'private') = 'public_to' THEN 'public' ELSE 'owned' END
FROM agent_task_queue atq
JOIN agent a ON a.id = atq.agent_id
WHERE atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $2::timestamptz
  AND (
    a.owner_id = $1::uuid
    OR (
      COALESCE(a.permission_mode, 'private') = 'public_to'
      AND (atq.accountable_user_id = $1::uuid OR atq.initiator_user_id = $1::uuid)
    )
  )
GROUP BY a.id, a.name, a.permission_mode
ORDER BY 3 DESC`
	const ownedOnly = `
SELECT a.id::text,
       COALESCE(NULLIF(a.name, ''), '(未命名)'),
       COUNT(*)::bigint,
       'owned'
FROM agent_task_queue atq
JOIN agent a ON a.id = atq.agent_id
WHERE a.owner_id = $1::uuid
  AND atq.status IN ('completed', 'failed', 'cancelled')
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $2::timestamptz
GROUP BY a.id, a.name
ORDER BY 3 DESC`
	rows, err := p.pool.Query(ctx, rich, id, since)
	if err != nil {
		if !isMissingRelationOrColumn(err) {
			return nil, err
		}
		rows, err = p.pool.Query(ctx, ownedOnly, id, since)
		if err != nil {
			return nil, err
		}
	}
	defer rows.Close()
	out := []MemberAgent{}
	for rows.Next() {
		var item MemberAgent
		if err := rows.Scan(&item.ID, &item.Name, &item.Count, &item.Scope); err != nil {
			return nil, err
		}
		if item.Scope != "public" {
			item.Scope = "owned"
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (p *Postgres) memberDayCounts(ctx context.Context, q, id string, since time.Time) (map[string]int64, error) {
	rows, err := p.pool.Query(ctx, q, id, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var day string
		var n int64
		if err := rows.Scan(&day, &n); err != nil {
			return nil, err
		}
		out[day] = n
	}
	return out, rows.Err()
}

func (p *Postgres) memberDueSoon(ctx context.Context, id string) ([]MemberIssue, error) {
	rows, err := p.pool.Query(ctx, `
SELECT COALESCE(i.title, ''), COALESCE(i.status, ''), COALESCE(i.priority, ''), COALESCE(i.due_date::text, '')
FROM issue i
WHERE `+memberIssueScope("$1::uuid")+`
  AND i.due_date IS NOT NULL
  AND i.due_date <= (CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Shanghai')::date + 7
  AND `+p.openExpr("i")+`
ORDER BY i.due_date
LIMIT 8
`, id)
	if err != nil {
		if isMissingRelationOrColumn(err) {
			return []MemberIssue{}, nil
		}
		return nil, err
	}
	defer rows.Close()
	out := []MemberIssue{}
	for rows.Next() {
		var item MemberIssue
		if err := rows.Scan(&item.Title, &item.Status, &item.Priority, &item.DueDate); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func fillMemberDays(created, done map[string]int64, days int) []MemberDay {
	loc := shanghaiLoc()
	today := time.Now().In(loc)
	out := make([]MemberDay, 0, days)
	for i := days - 1; i >= 0; i-- {
		d := today.AddDate(0, 0, -i).Format("2006-01-02")
		out = append(out, MemberDay{Date: d, Created: created[d], Done: done[d]})
	}
	return out
}

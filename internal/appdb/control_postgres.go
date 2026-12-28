package appdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (p *Postgres) CreateSession(ctx context.Context, s Session) error {
	if s.ID == "" || s.User == "" || !s.Role.Valid() {
		return ErrSessionNotFound
	}
	if s.CreatedAt.IsZero() {
		s.CreatedAt = time.Now().UTC()
	}
	_, err := p.pool.Exec(ctx, `
INSERT INTO dashboard_session (id, user_email, role, entry, access_token, created_at, expires_at, last_seen_at, remote_ip)
VALUES ($1, $2, $3, $4, $5, $6, $7, $6, $8)`,
		s.ID, s.User, string(s.Role), s.Entry, s.AccessToken, s.CreatedAt, s.ExpiresAt, s.RemoteIP)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	// 顺手清掉早已过期的会话；失败不影响登录。
	_, _ = p.pool.Exec(ctx, `DELETE FROM dashboard_session WHERE expires_at < now() - interval '1 day'`)
	return nil
}

func (p *Postgres) SessionByID(ctx context.Context, id string) (Session, error) {
	row := p.pool.QueryRow(ctx, `
SELECT id, user_email, role, entry, access_token, created_at, expires_at, revoked_at, revoked_by, remote_ip
FROM dashboard_session WHERE id = $1`, id)
	var s Session
	var role string
	err := row.Scan(&s.ID, &s.User, &role, &s.Entry, &s.AccessToken, &s.CreatedAt, &s.ExpiresAt, &s.RevokedAt, &s.RevokedBy, &s.RemoteIP)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrSessionNotFound
	}
	if err != nil {
		return Session{}, fmt.Errorf("load session: %w", err)
	}
	s.Role = Role(role)
	return s, nil
}

func (p *Postgres) RevokeSession(ctx context.Context, id, actor string) error {
	if _, err := p.pool.Exec(ctx, `
UPDATE dashboard_session
SET revoked_at = COALESCE(revoked_at, now()),
    revoked_by = CASE WHEN revoked_at IS NULL THEN $2 ELSE revoked_by END
WHERE id = $1`, id, actor); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

func (p *Postgres) RevokeUserSessions(ctx context.Context, user, actor string) (int, error) {
	tag, err := p.pool.Exec(ctx, `
UPDATE dashboard_session
SET revoked_at = now(), revoked_by = $2
WHERE lower(user_email) = lower($1) AND revoked_at IS NULL AND expires_at > now()`,
		strings.TrimSpace(user), actor)
	if err != nil {
		return 0, fmt.Errorf("revoke user sessions: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func (p *Postgres) AppendAudit(ctx context.Context, e AuditEntry) (AuditEntry, error) {
	if e.Action == "" {
		return AuditEntry{}, ErrInvalidID
	}
	if err := ValidateAuditResult(e.Result); err != nil {
		return AuditEntry{}, err
	}
	before, err := marshalState(e.Before)
	if err != nil {
		return AuditEntry{}, fmt.Errorf("marshal before state: %w", err)
	}
	after, err := marshalState(e.After)
	if err != nil {
		return AuditEntry{}, fmt.Errorf("marshal after state: %w", err)
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now().UTC()
	}
	err = p.pool.QueryRow(ctx, `
INSERT INTO audit_log (created_at, actor, actor_role, entry, action, object, reason, before_state, after_state, result, detail, request_id, remote_ip)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING id`,
		e.CreatedAt, e.Actor, string(e.ActorRole), e.Entry, e.Action, e.Object, e.Reason,
		before, after, e.Result, e.Detail, e.RequestID, e.RemoteIP,
	).Scan(&e.ID)
	if err != nil {
		return AuditEntry{}, fmt.Errorf("append audit: %w", err)
	}
	return e, nil
}

// FinishAudit 把一次写操作的结果回填到先前记录的 pending 审计上。
// 记录不存在时返回 ErrAuditNotFound，让调用方知道审计链断了。
func (p *Postgres) FinishAudit(ctx context.Context, id int64, out AuditOutcome) error {
	if id <= 0 {
		return ErrAuditNotFound
	}
	if err := ValidateAuditResult(out.Result); err != nil {
		return err
	}
	before, err := marshalState(out.Before)
	if err != nil {
		return fmt.Errorf("marshal before state: %w", err)
	}
	after, err := marshalState(out.After)
	if err != nil {
		return fmt.Errorf("marshal after state: %w", err)
	}
	tag, err := p.pool.Exec(ctx, `
UPDATE audit_log
SET object = CASE WHEN $2 = '' THEN object ELSE $2 END,
    detail = $3,
    before_state = $4,
    after_state = $5,
    result = $6
WHERE id = $1`,
		id, out.Object, out.Detail, before, after, out.Result,
	)
	if err != nil {
		return fmt.Errorf("finish audit: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrAuditNotFound
	}
	return nil
}

func marshalState(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	switch typed := v.(type) {
	case json.RawMessage:
		if len(typed) == 0 {
			return nil, nil
		}
		return typed, nil
	case []byte:
		if len(typed) == 0 {
			return nil, nil
		}
		return typed, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if string(b) == "null" {
		return nil, nil
	}
	return b, nil
}

func auditFilter(q AuditQuery) (string, []any) {
	where := []string{"true"}
	args := make([]any, 0, 8)
	// add 追加一条条件：clause 里的 %s 依次替换成占位符，参数按顺序绑定。
	add := func(clause string, values ...any) {
		placeholders := make([]any, len(values))
		for i, v := range values {
			args = append(args, v)
			placeholders[i] = fmt.Sprintf("$%d", len(args))
		}
		where = append(where, fmt.Sprintf(clause, placeholders...))
	}
	if q.Days > 0 {
		add("created_at >= %s", time.Now().AddDate(0, 0, -q.Days))
	}
	if q.Action != "" {
		add("action = %s", q.Action)
	}
	if q.Result != "" {
		add("result = %s", q.Result)
	}
	if q.Actor != "" {
		add("actor = %s", q.Actor)
	}
	if q.Q != "" {
		add("(actor ILIKE '%%' || %s || '%%' OR object ILIKE '%%' || %s || '%%' OR detail ILIKE '%%' || %s || '%%' OR request_id ILIKE '%%' || %s || '%%' OR reason ILIKE '%%' || %s || '%%')", q.Q, q.Q, q.Q, q.Q, q.Q)
	}
	return strings.Join(where, " AND "), args
}

func (p *Postgres) AuditLog(ctx context.Context, q AuditQuery) (AuditPage, error) {
	q = ClampAuditQuery(q)
	clause, args := auditFilter(q)

	page := AuditPage{Items: []AuditEntry{}, Limit: q.Limit, Offset: q.Offset, Counts: map[string]int{}}
	if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE `+clause, args...).Scan(&page.Total); err != nil {
		return AuditPage{}, fmt.Errorf("count audit: %w", err)
	}

	// 结果聚合不应用 result 条件：这样选择“成功”后，
	// 失败/拒绝卡片仍然展示同一时间、动作和搜索范围内的数量。
	countQuery := q
	countQuery.Result = ""
	countClause, countArgs := auditFilter(countQuery)
	countRows, err := p.pool.Query(ctx, `SELECT result, count(*) FROM audit_log WHERE `+countClause+` GROUP BY result`, countArgs...)
	if err != nil {
		return AuditPage{}, fmt.Errorf("count audit results: %w", err)
	}
	for countRows.Next() {
		var result string
		var count int
		if err := countRows.Scan(&result, &count); err != nil {
			countRows.Close()
			return AuditPage{}, err
		}
		page.Counts[result] = count
	}
	if err := countRows.Err(); err != nil {
		countRows.Close()
		return AuditPage{}, err
	}
	countRows.Close()

	rows, err := p.pool.Query(ctx, fmt.Sprintf(`
SELECT id, created_at, actor, actor_role, entry, action, object, reason, before_state, after_state, result, detail, request_id, remote_ip
FROM audit_log
WHERE %s
ORDER BY created_at DESC, id DESC
LIMIT $%d OFFSET $%d`, clause, len(args)+1, len(args)+2),
		append(args, q.Limit, q.Offset)...)
	if err != nil {
		return AuditPage{}, fmt.Errorf("list audit: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var e AuditEntry
		var role string
		var before, after []byte
		if err := rows.Scan(&e.ID, &e.CreatedAt, &e.Actor, &role, &e.Entry, &e.Action, &e.Object, &e.Reason,
			&before, &after, &e.Result, &e.Detail, &e.RequestID, &e.RemoteIP); err != nil {
			return AuditPage{}, err
		}
		e.ActorRole = Role(role)
		if len(before) > 0 {
			e.Before = json.RawMessage(before)
		}
		if len(after) > 0 {
			e.After = json.RawMessage(after)
		}
		page.Items = append(page.Items, e)
	}
	return page, rows.Err()
}

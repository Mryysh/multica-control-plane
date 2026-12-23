package appdb

import (
	"context"
	"sort"
	"strings"
	"time"
)

// 内存实现与 Postgres 语义保持一致：会话按 id 覆盖、过期视为不存在；
// 审计只追加，按时间倒序返回。

func (m *Memory) CreateSession(_ context.Context, s Session) error {
	if s.ID == "" || s.User == "" || !s.Role.Valid() {
		return ErrSessionNotFound
	}
	now := s.CreatedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	// 顺手清掉过期一天的旧会话，避免内存无限增长。
	for id, old := range m.sessions {
		if old.ExpiresAt.Before(now.Add(-24 * time.Hour)) {
			delete(m.sessions, id)
		}
	}
	s.CreatedAt = now
	m.sessions[s.ID] = s
	return nil
}

func (m *Memory) SessionByID(_ context.Context, id string) (Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return Session{}, ErrSessionNotFound
	}
	return s, nil
}

func (m *Memory) RevokeSession(_ context.Context, id, actor string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return nil
	}
	if s.RevokedAt == nil {
		now := time.Now().UTC()
		s.RevokedAt = &now
		s.RevokedBy = actor
		m.sessions[id] = s
	}
	return nil
}

func (m *Memory) RevokeUserSessions(_ context.Context, user, actor string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	user = strings.ToLower(strings.TrimSpace(user))
	now := time.Now().UTC()
	n := 0
	for id, s := range m.sessions {
		if strings.ToLower(s.User) != user || s.RevokedAt != nil || !now.Before(s.ExpiresAt) {
			continue
		}
		s.RevokedAt = &now
		s.RevokedBy = actor
		m.sessions[id] = s
		n++
	}
	return n, nil
}

func (m *Memory) AppendAudit(_ context.Context, e AuditEntry) (AuditEntry, error) {
	if e.Action == "" {
		return AuditEntry{}, ErrInvalidID
	}
	if err := ValidateAuditResult(e.Result); err != nil {
		return AuditEntry{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextAudit++
	e.ID = m.nextAudit
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now().UTC()
	}
	m.audits = append(m.audits, e)
	return e, nil
}

func (m *Memory) FinishAudit(_ context.Context, id int64, out AuditOutcome) error {
	if id <= 0 {
		return ErrAuditNotFound
	}
	if err := ValidateAuditResult(out.Result); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.audits {
		if m.audits[i].ID != id {
			continue
		}
		if out.Object != "" {
			m.audits[i].Object = out.Object
		}
		m.audits[i].Detail = out.Detail
		m.audits[i].Before = out.Before
		m.audits[i].After = out.After
		m.audits[i].Result = out.Result
		return nil
	}
	return ErrAuditNotFound
}

func (m *Memory) AuditLog(_ context.Context, q AuditQuery) (AuditPage, error) {
	q = ClampAuditQuery(q)
	m.mu.Lock()
	rows := make([]AuditEntry, 0, len(m.audits))
	for _, e := range m.audits {
		rows = append(rows, e)
	}
	m.mu.Unlock()

	now := time.Now().UTC()
	countQuery := q
	countQuery.Result = ""
	counts := map[string]int{}
	for _, e := range filterAudits(rows, countQuery, now) {
		counts[e.Result]++
	}
	rows = filterAudits(rows, q, now)

	page := AuditPage{Total: len(rows), Limit: q.Limit, Offset: q.Offset, Items: []AuditEntry{}, Counts: counts}
	// 最新在前；同毫秒按 id 倒序。
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].CreatedAt.Equal(rows[j].CreatedAt) {
			return rows[i].ID > rows[j].ID
		}
		return rows[i].CreatedAt.After(rows[j].CreatedAt)
	})
	start := q.Offset
	if start > len(rows) {
		start = len(rows)
	}
	end := start + q.Limit
	if end > len(rows) {
		end = len(rows)
	}
	page.Items = append(page.Items, rows[start:end]...)
	return page, nil
}

// filterAudits 与 Postgres 的 WHERE 条件保持一致：时间窗口、动作、结果、操作人、关键词。
func filterAudits(rows []AuditEntry, q AuditQuery, now time.Time) []AuditEntry {
	cutoff := time.Time{}
	if q.Days > 0 {
		cutoff = now.AddDate(0, 0, -q.Days)
	}
	keyword := strings.ToLower(q.Q)
	out := make([]AuditEntry, 0, len(rows))
	for _, e := range rows {
		if !cutoff.IsZero() && e.CreatedAt.Before(cutoff) {
			continue
		}
		if q.Action != "" && e.Action != q.Action {
			continue
		}
		if q.Result != "" && e.Result != q.Result {
			continue
		}
		if q.Actor != "" && e.Actor != q.Actor {
			continue
		}
		if keyword != "" {
			blob := strings.ToLower(strings.Join([]string{e.Actor, e.Object, e.Detail, e.RequestID, e.Reason, e.Action}, " "))
			if !strings.Contains(blob, keyword) {
				continue
			}
		}
		out = append(out, e)
	}
	return out
}

package store

// 全局搜索：只看名称，不搜正文。四类对象各自一条查询，缺表的老库跳过该类。

import (
	"context"
	"fmt"
	"strings"
)

// Search 按名称模糊匹配工作区、智能体、成员与项目，每类最多 limit 条。
func (p *Postgres) Search(ctx context.Context, q string, limit int) ([]SearchHit, error) {
	term := strings.TrimSpace(q)
	if term == "" {
		return []SearchHit{}, nil
	}
	if limit <= 0 || limit > 10 {
		limit = 5
	}
	pattern := "%" + term + "%"
	out := make([]SearchHit, 0, limit*4)
	queries := []struct{ typ, sql string }{
		{"workspace", `
SELECT id::text, name, COALESCE(slug, '')
FROM workspace
WHERE name ILIKE $1
ORDER BY name
LIMIT $2`},
		{"agent", `
SELECT a.id::text, a.name, w.name
FROM agent a
JOIN workspace w ON w.id = a.workspace_id
WHERE a.kind = 'user' AND a.archived_at IS NULL AND a.name ILIKE $1
ORDER BY a.name
LIMIT $2`},
		{"member", `
SELECT id::text, COALESCE(NULLIF(name, ''), email), email
FROM "user"
WHERE name ILIKE $1 OR email ILIKE $1
ORDER BY name NULLS LAST
LIMIT $2`},
		{"project", `
SELECT p.id::text, p.title, w.name
FROM project p
JOIN workspace w ON w.id = p.workspace_id
WHERE p.title ILIKE $1
ORDER BY p.title
LIMIT $2`},
	}
	for _, item := range queries {
		rows, err := p.pool.Query(ctx, item.sql, pattern, limit)
		if err != nil {
			if isMissingRelationOrColumn(err) {
				continue
			}
			return nil, fmt.Errorf("search %s: %w", item.typ, err)
		}
		for rows.Next() {
			hit := SearchHit{Type: item.typ}
			if err := rows.Scan(&hit.ID, &hit.Name, &hit.Subtitle); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, hit)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

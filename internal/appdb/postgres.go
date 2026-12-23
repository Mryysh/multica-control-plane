package appdb

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Postgres struct {
	pool *pgxpool.Pool
}

func Open(ctx context.Context, databaseURL string) (*Postgres, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse CONTROL_DATABASE_URL: %w", err)
	}
	cfg.MaxConns = 8
	cfg.MinConns = 1
	cfg.MaxConnLifetime = time.Hour
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect app db: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping control db: %w（请确认 CONTROL_DATABASE_URL 可连接且数据库已启动）", err)
	}
	if err := migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate app db: %w", err)
	}
	return &Postgres{pool: pool}, nil
}

func (p *Postgres) Close() {
	if p != nil && p.pool != nil {
		p.pool.Close()
	}
}

func (p *Postgres) Ping(ctx context.Context) error {
	return p.pool.Ping(ctx)
}

func (p *Postgres) Statuses(ctx context.Context) ([]Status, error) {
	rows, err := p.pool.Query(ctx, `
SELECT code, label, sort_order, is_terminal
FROM feedback_status
ORDER BY sort_order, code`)
	if err != nil {
		return nil, fmt.Errorf("list statuses: %w", err)
	}
	defer rows.Close()
	out := make([]Status, 0)
	for rows.Next() {
		var s Status
		if err := rows.Scan(&s.Code, &s.Label, &s.Sort, &s.Terminal); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (p *Postgres) CasesByIDs(ctx context.Context, ids []string) (map[string]Case, error) {
	out := make(map[string]Case, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := p.pool.Query(ctx, `
SELECT feedback_id, status_code, handler, note, accepted_at, accepted_by, updated_at, updated_by
FROM feedback_case
WHERE feedback_id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("list cases: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		c, err := scanCase(rows)
		if err != nil {
			return nil, err
		}
		out[c.FeedbackID] = c
	}
	return out, rows.Err()
}

func (p *Postgres) Apply(ctx context.Context, feedbackID string, patch Patch) (Case, error) {
	if !ValidID(feedbackID) {
		return Case{}, ErrInvalidID
	}
	catalog, err := p.Statuses(ctx)
	if err != nil {
		return Case{}, err
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Case{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cur, err := getCase(ctx, tx, feedbackID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Case{}, err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		cur = Case{FeedbackID: feedbackID, Status: DefaultStatus}
	}
	from := cur.Status
	if patch.Accept {
		now := time.Now().UTC()
		if cur.AcceptedAt == nil {
			cur.AcceptedAt = &now
			cur.AcceptedBy = patch.Actor
		}
		if cur.Handler == "" {
			cur.Handler = patch.Actor
		}
		if cur.Status == DefaultStatus {
			cur.Status = "accepted"
		}
	}
	if patch.Status != nil {
		if !knownStatus(*patch.Status, catalog) {
			return Case{}, ErrInvalidStatus
		}
		cur.Status = *patch.Status
	}
	if patch.Note != nil {
		cur.Note = *patch.Note
	}
	cur.UpdatedAt = time.Now().UTC()
	cur.UpdatedBy = patch.Actor
	cur.FeedbackID = feedbackID

	if _, err := tx.Exec(ctx, `
INSERT INTO feedback_case (feedback_id, status_code, handler, note, accepted_at, accepted_by, updated_at, updated_by)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
ON CONFLICT (feedback_id) DO UPDATE SET
  status_code = EXCLUDED.status_code,
  handler = EXCLUDED.handler,
  note = EXCLUDED.note,
  accepted_at = EXCLUDED.accepted_at,
  accepted_by = EXCLUDED.accepted_by,
  updated_at = EXCLUDED.updated_at,
  updated_by = EXCLUDED.updated_by
`, cur.FeedbackID, cur.Status, cur.Handler, cur.Note, cur.AcceptedAt, cur.AcceptedBy, cur.UpdatedAt, cur.UpdatedBy); err != nil {
		return Case{}, fmt.Errorf("upsert case: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO feedback_case_event (feedback_id, from_status, to_status, actor, note)
VALUES ($1,$2,$3,$4,$5)
`, feedbackID, from, cur.Status, patch.Actor, cur.Note); err != nil {
		return Case{}, fmt.Errorf("insert event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Case{}, err
	}
	return cur, nil
}

func (p *Postgres) Events(ctx context.Context, feedbackID string) ([]Event, error) {
	rows, err := p.pool.Query(ctx, `
SELECT id, feedback_id, from_status, to_status, actor, note, created_at
FROM feedback_case_event
WHERE feedback_id = $1
ORDER BY created_at ASC, id ASC`, feedbackID)
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	defer rows.Close()
	out := make([]Event, 0)
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.FeedbackID, &e.FromStatus, &e.ToStatus, &e.Actor, &e.Note, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func getCase(ctx context.Context, tx pgx.Tx, id string) (Case, error) {
	row := tx.QueryRow(ctx, `
SELECT feedback_id, status_code, handler, note, accepted_at, accepted_by, updated_at, updated_by
FROM feedback_case WHERE feedback_id = $1`, id)
	return scanCase(row)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCase(row rowScanner) (Case, error) {
	var c Case
	err := row.Scan(&c.FeedbackID, &c.Status, &c.Handler, &c.Note, &c.AcceptedAt, &c.AcceptedBy, &c.UpdatedAt, &c.UpdatedBy)
	return c, err
}

// ── 模型价目 ───────────────────────────────────────────────

// Cases 返回看板库全部受理记录的 feedback_id → 状态，用于按状态筛反馈。
func (p *Postgres) Cases(ctx context.Context) (map[string]string, error) {
	rows, err := p.pool.Query(ctx, `SELECT feedback_id, status_code FROM feedback_case`)
	if err != nil {
		return nil, fmt.Errorf("list cases: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, status string
		if err := rows.Scan(&id, &status); err != nil {
			return nil, err
		}
		out[id] = status
	}
	return out, rows.Err()
}

func (p *Postgres) AccessUsers(ctx context.Context) ([]AccessUser, error) {
	rows, err := p.pool.Query(ctx, `
SELECT email, note, created_at, created_by
FROM access_user
ORDER BY email`)
	if err != nil {
		return nil, fmt.Errorf("list access users: %w", err)
	}
	defer rows.Close()
	out := make([]AccessUser, 0)
	for rows.Next() {
		var u AccessUser
		if err := rows.Scan(&u.Email, &u.Note, &u.CreatedAt, &u.CreatedBy); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (p *Postgres) AddAccessUser(ctx context.Context, email, note, actor string) (AccessUser, error) {
	if !ValidEmail(email) {
		return AccessUser{}, ErrInvalidEmail
	}
	var u AccessUser
	err := p.pool.QueryRow(ctx, `
INSERT INTO access_user (email, note, created_by)
VALUES ($1, $2, $3)
ON CONFLICT (email) DO UPDATE SET note = EXCLUDED.note, created_by = EXCLUDED.created_by
RETURNING email, note, created_at, created_by`,
		NormalizeEmail(email), strings.TrimSpace(note), actor,
	).Scan(&u.Email, &u.Note, &u.CreatedAt, &u.CreatedBy)
	if err != nil {
		return AccessUser{}, fmt.Errorf("upsert access user: %w", err)
	}
	return u, nil
}

func (p *Postgres) DeleteAccessUser(ctx context.Context, email string) error {
	if !ValidEmail(email) {
		return ErrInvalidEmail
	}
	if _, err := p.pool.Exec(ctx, `DELETE FROM access_user WHERE email = $1`, NormalizeEmail(email)); err != nil {
		return fmt.Errorf("delete access user: %w", err)
	}
	return nil
}

func (p *Postgres) Prices(ctx context.Context, q string) ([]Price, error) {
	rows, err := p.pool.Query(ctx, `
SELECT key, input_usd, output_usd, cache_read_usd, cache_write_usd, is_free, source, updated_at, updated_by
FROM model_price
WHERE ($1 = '' OR key ILIKE '%' || $1 || '%')
ORDER BY key`, strings.TrimSpace(q))
	if err != nil {
		return nil, fmt.Errorf("list prices: %w", err)
	}
	defer rows.Close()
	out := make([]Price, 0)
	for rows.Next() {
		var p Price
		if err := rows.Scan(&p.Key, &p.Input, &p.Output, &p.CacheRead, &p.CacheWrite, &p.IsFree, &p.Source, &p.UpdatedAt, &p.UpdatedBy); err != nil {
			return nil, err
		}
		out = append(out, roundPrice(p))
	}
	return out, rows.Err()
}

func (p *Postgres) UpsertPrice(ctx context.Context, price Price) (Price, error) {
	if err := checkPrice(price); err != nil {
		return Price{}, err
	}
	price = normalizePrice(price)
	// 补价成功后同步清掉同名「不计价」标记（同一语句内的 CTE，两者互斥）。
	err := p.pool.QueryRow(ctx, `
WITH upserted AS (
  INSERT INTO model_price (key, input_usd, output_usd, cache_read_usd, cache_write_usd, is_free, source, updated_at, updated_by)
  VALUES ($1, $2, $3, $4, $5, $6, $7, now(), $8)
  ON CONFLICT (key) DO UPDATE SET
    input_usd = EXCLUDED.input_usd,
    output_usd = EXCLUDED.output_usd,
    cache_read_usd = EXCLUDED.cache_read_usd,
    cache_write_usd = EXCLUDED.cache_write_usd,
    is_free = EXCLUDED.is_free,
    source = EXCLUDED.source,
    updated_at = now(),
    updated_by = EXCLUDED.updated_by
  RETURNING key, input_usd, output_usd, cache_read_usd, cache_write_usd, is_free, source, updated_at, updated_by
), cleared AS (
  DELETE FROM model_price_ignore WHERE usage_key = $1
)
SELECT key, input_usd, output_usd, cache_read_usd, cache_write_usd, is_free, source, updated_at, updated_by FROM upserted`,
		price.Key, price.Input, price.Output, price.CacheRead, price.CacheWrite, price.IsFree, price.Source, price.UpdatedBy,
	).Scan(&price.Key, &price.Input, &price.Output, &price.CacheRead, &price.CacheWrite, &price.IsFree, &price.Source, &price.UpdatedAt, &price.UpdatedBy)
	if err != nil {
		return Price{}, fmt.Errorf("upsert price: %w", err)
	}
	return roundPrice(price), nil
}

func (p *Postgres) DeletePrice(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	// 被别名引用的价目行不能删：删掉会让那些用量名静默失去价目、费用掉回 0。
	// 外键的 ON DELETE RESTRICT 是兜底，这里先查是为了给出能读懂的错误。
	var refs int
	if err := p.pool.QueryRow(ctx, `SELECT COUNT(*) FROM model_price_alias WHERE price_key = $1`, key).Scan(&refs); err != nil {
		return fmt.Errorf("count price aliases: %w", err)
	}
	if refs > 0 {
		return ErrPriceInUse
	}
	if _, err := p.pool.Exec(ctx, `DELETE FROM model_price WHERE key = $1`, key); err != nil {
		return fmt.Errorf("delete price: %w", err)
	}
	return nil
}

// ImportPrices 批量 upsert；不合法条目跳过并记入返回的明细，不中断整批导入。
func (p *Postgres) ImportPrices(ctx context.Context, prices []Price, actor string) (PriceImportResult, error) {
	res := PriceImportResult{Skipped: []PriceSkip{}}
	if len(prices) == 0 {
		return res, nil
	}
	keys := make([]string, 0, len(prices))
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return PriceImportResult{}, err
	}
	defer tx.Rollback(ctx)
	for _, price := range prices {
		if err := checkPrice(price); err != nil {
			res.Skipped = append(res.Skipped, PriceSkip{Key: price.Key, Reason: skipReason(err)})
			continue
		}
		price = normalizePrice(price)
		who := price.UpdatedBy
		if who == "" {
			who = actor
		}
		// is_free 的保留规则与 memory 实现一致（keepFreeOnImport）：
		// 快照没有 is_free，导入单价仍全为 0 时保留人工标记，单价非 0 时按导入取消。
		if _, err := tx.Exec(ctx, `
INSERT INTO model_price (key, input_usd, output_usd, cache_read_usd, cache_write_usd, is_free, source, updated_at, updated_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, now(), $8)
ON CONFLICT (key) DO UPDATE SET
  input_usd = EXCLUDED.input_usd,
  output_usd = EXCLUDED.output_usd,
  cache_read_usd = EXCLUDED.cache_read_usd,
  cache_write_usd = EXCLUDED.cache_write_usd,
  is_free = EXCLUDED.is_free OR (model_price.is_free AND EXCLUDED.input_usd = 0 AND EXCLUDED.output_usd = 0 AND EXCLUDED.cache_read_usd = 0 AND EXCLUDED.cache_write_usd = 0),
  source = EXCLUDED.source,
  updated_at = now(),
  updated_by = EXCLUDED.updated_by`,
			price.Key, price.Input, price.Output, price.CacheRead, price.CacheWrite, price.IsFree, price.Source, who,
		); err != nil {
			return PriceImportResult{}, fmt.Errorf("import price %s: %w", price.Key, err)
		}
		res.Imported++
		keys = append(keys, price.Key)
	}
	if len(keys) > 0 {
		// 导入后这些 key 已经有价目，同名「不计价」标记自动失效。
		if _, err := tx.Exec(ctx, `DELETE FROM model_price_ignore WHERE usage_key = ANY($1)`, keys); err != nil {
			return PriceImportResult{}, fmt.Errorf("clear price ignores: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return PriceImportResult{}, err
	}
	return res, nil
}

func (p *Postgres) PriceAliases(ctx context.Context) ([]PriceAlias, error) {
	rows, err := p.pool.Query(ctx, `
SELECT usage_key, price_key, note, created_at, created_by
FROM model_price_alias
ORDER BY usage_key`)
	if err != nil {
		return nil, fmt.Errorf("list price aliases: %w", err)
	}
	defer rows.Close()
	out := make([]PriceAlias, 0)
	for rows.Next() {
		var a PriceAlias
		if err := rows.Scan(&a.UsageKey, &a.PriceKey, &a.Note, &a.CreatedAt, &a.CreatedBy); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// UpsertPriceAlias 绑定或改绑一条别名。目标价目行必须已经存在；
// 用量名自己已经是价目行时拒绝——那种情况直接改那一行的单价即可。
func (p *Postgres) UpsertPriceAlias(ctx context.Context, a PriceAlias) (PriceAlias, error) {
	a = normalizeAlias(a)
	if !ValidPriceAlias(a.UsageKey, a.PriceKey) {
		return PriceAlias{}, ErrInvalidAlias
	}
	var exists bool
	if err := p.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM model_price WHERE key = $1)`, a.PriceKey).Scan(&exists); err != nil {
		return PriceAlias{}, fmt.Errorf("check alias target: %w", err)
	}
	if !exists {
		return PriceAlias{}, ErrAliasTargetMissing
	}
	if err := p.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM model_price WHERE key = $1)`, a.UsageKey).Scan(&exists); err != nil {
		return PriceAlias{}, fmt.Errorf("check alias source: %w", err)
	}
	if exists {
		return PriceAlias{}, ErrAliasSourcePriced
	}
	// 绑定别名后同步清掉同名「不计价」标记（同一语句内的 CTE，两者互斥）。
	err := p.pool.QueryRow(ctx, `
WITH upserted AS (
  INSERT INTO model_price_alias (usage_key, price_key, note, created_at, created_by)
  VALUES ($1, $2, $3, now(), $4)
  ON CONFLICT (usage_key) DO UPDATE SET
    price_key = EXCLUDED.price_key,
    note = EXCLUDED.note,
    created_at = now(),
    created_by = EXCLUDED.created_by
  RETURNING usage_key, price_key, note, created_at, created_by
), cleared AS (
  DELETE FROM model_price_ignore WHERE usage_key = $1
)
SELECT usage_key, price_key, note, created_at, created_by FROM upserted`,
		a.UsageKey, a.PriceKey, a.Note, a.CreatedBy,
	).Scan(&a.UsageKey, &a.PriceKey, &a.Note, &a.CreatedAt, &a.CreatedBy)
	if err != nil {
		return PriceAlias{}, fmt.Errorf("upsert price alias: %w", err)
	}
	return a, nil
}

func (p *Postgres) DeletePriceAlias(ctx context.Context, usageKey string) error {
	if _, err := p.pool.Exec(ctx, `DELETE FROM model_price_alias WHERE usage_key = $1`, strings.TrimSpace(usageKey)); err != nil {
		return fmt.Errorf("delete price alias: %w", err)
	}
	return nil
}

func (p *Postgres) PriceIgnores(ctx context.Context) ([]PriceIgnore, error) {
	rows, err := p.pool.Query(ctx, `
SELECT usage_key, note, created_at, created_by
FROM model_price_ignore
ORDER BY usage_key`)
	if err != nil {
		return nil, fmt.Errorf("list price ignores: %w", err)
	}
	defer rows.Close()
	out := make([]PriceIgnore, 0)
	for rows.Next() {
		var g PriceIgnore
		if err := rows.Scan(&g.UsageKey, &g.Note, &g.CreatedAt, &g.CreatedBy); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (p *Postgres) UpsertPriceIgnore(ctx context.Context, g PriceIgnore) (PriceIgnore, error) {
	g.UsageKey = strings.TrimSpace(g.UsageKey)
	g.Note = strings.TrimSpace(g.Note)
	if !ValidPriceKey(g.UsageKey) {
		return PriceIgnore{}, fmt.Errorf("%w: %q", ErrInvalidPriceKey, g.UsageKey)
	}
	err := p.pool.QueryRow(ctx, `
INSERT INTO model_price_ignore (usage_key, note, created_at, created_by)
VALUES ($1, $2, now(), $3)
ON CONFLICT (usage_key) DO UPDATE SET
  note = EXCLUDED.note,
  created_at = now(),
  created_by = EXCLUDED.created_by
RETURNING usage_key, note, created_at, created_by`,
		g.UsageKey, g.Note, g.CreatedBy,
	).Scan(&g.UsageKey, &g.Note, &g.CreatedAt, &g.CreatedBy)
	if err != nil {
		return PriceIgnore{}, fmt.Errorf("upsert price ignore: %w", err)
	}
	return g, nil
}

func (p *Postgres) DeletePriceIgnore(ctx context.Context, usageKey string) error {
	if _, err := p.pool.Exec(ctx, `DELETE FROM model_price_ignore WHERE usage_key = $1`, strings.TrimSpace(usageKey)); err != nil {
		return fmt.Errorf("delete price ignore: %w", err)
	}
	return nil
}

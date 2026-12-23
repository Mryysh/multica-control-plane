package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

type Postgres struct {
	pool *pgxpool.Pool
	// hasEffectiveStatus 表示库里存在 issue_effective_status()。
	// 新版 multica 用它把自定义状态归一到 done/cancelled（迁移 469），
	// 老库没有这个函数，只能退回内置 key 的判定。
	hasEffectiveStatus bool
}

const (
	// maxConns 与连接池一致；/api/usage 的并行查询留出余量给其它请求。
	maxConns = 8
	// usageQueryConcurrency 是 /api/usage 内部并发上限（连接池 MaxConns=8）。
	usageQueryConcurrency = 6
	// statementTimeout 防 365d 慢查询占满连接池；只读连接上设置。
	statementTimeout = "20s"
)

func OpenPostgres(ctx context.Context, databaseURL string, readOnly bool) (*Postgres, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	cfg.MaxConns = maxConns
	cfg.MinConns = 1
	cfg.MaxConnLifetime = time.Hour
	if readOnly {
		cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
			if _, err := conn.Exec(ctx, "SET default_transaction_read_only = on"); err != nil {
				return err
			}
			_, err := conn.Exec(ctx, "SELECT set_config('statement_timeout', $1, false)", statementTimeout)
			return err
		}
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	p := &Postgres{pool: pool}
	p.hasEffectiveStatus = p.detectEffectiveStatus(ctx)
	return p, nil
}

// detectEffectiveStatus 探测 issue_effective_status(uuid,text) 是否存在。
// 探不到（老库、权限不足、catalog 查询失败）一律按不存在处理：
// 保持改造前的 status='done' 判定，不因为探测失败改变数字。
func (p *Postgres) detectEffectiveStatus(ctx context.Context) bool {
	var ok bool
	err := p.pool.QueryRow(ctx,
		`SELECT to_regprocedure('issue_effective_status(uuid,text)') IS NOT NULL`).Scan(&ok)
	if err != nil {
		return false
	}
	return ok
}

// builtinIssueStatusKeys 是 issue_effective_status 的 WHEN 分支：这 7 个内置
// key 原样返回，不会再查 issue_status。自定义 key 即便碰巧同名，也不会覆盖内置判定。
const builtinIssueStatusKeys = "'backlog','todo','in_progress','in_review','done','blocked','cancelled'"

// effectiveStatusCategoryExpr 与 issue_effective_status(workspace_id, status) = target
// 等价，但不在 issue 每一行上调函数，以便走索引。
// 内置键用 status = target；其余键用不相关子查询匹配 issue_status.category。
// 无匹配时函数 COALESCE 回原 status，本谓词同样不会命中。
func effectiveStatusCategoryExpr(alias, target, customCategory string) string {
	return fmt.Sprintf(
		"(%[1]s.status = '%[2]s' OR (%[1]s.status NOT IN (%[4]s) AND (%[1]s.workspace_id, %[1]s.status) IN (SELECT s.workspace_id, s.key FROM issue_status s WHERE s.category = '%[3]s')))",
		alias, target, customCategory, builtinIssueStatusKeys,
	)
}

// doneExpr 返回“事项已办结”的 SQL 谓词，alias 传 issue 表别名。
// 有 issue_effective_status 时写成与该函数等价、可走索引的谓词：
// 内置 done，或非内置键且 issue_status.category = done。
func (p *Postgres) doneExpr(alias string) string {
	if p.hasEffectiveStatus {
		return effectiveStatusCategoryExpr(alias, "done", "done")
	}
	return alias + ".status = 'done'"
}

// openExpr 返回“事项未办结”的 SQL 谓词（不含已取消）。
func (p *Postgres) openExpr(alias string) string {
	if p.hasEffectiveStatus {
		return fmt.Sprintf("issue_effective_status(%[1]s.workspace_id, %[1]s.status) NOT IN ('done', 'cancelled')", alias)
	}
	return alias + ".status NOT IN ('done', 'cancelled')"
}

// cancelledExpr 返回“事项已取消”的 SQL 谓词。项目完成度的分母要把取消排除，
// 与 multica 官方 project.progress 的 scope = 总数 - 已取消 保持一致。
func (p *Postgres) cancelledExpr(alias string) string {
	if p.hasEffectiveStatus {
		return effectiveStatusCategoryExpr(alias, "cancelled", "closed")
	}
	return alias + ".status = 'cancelled'"
}

// startedExpr 返回“事项进行中”的 SQL 谓词。
// issue_effective_status 返回的是状态 key（内置原样返回，自定义只把 done/closed 折叠），
// 不是生命周期 category；判断进行中必须同时看内置三态和 issue_status 的 started 类自定义状态，
// 不能比较 issue_effective_status(...) = 'started'（那样永远为 0）。
func (p *Postgres) startedExpr(alias string) string {
	if p.hasEffectiveStatus {
		return fmt.Sprintf("(%[1]s.status IN ('in_progress', 'in_review', 'blocked') OR (%[1]s.status NOT IN (%[2]s) AND (%[1]s.workspace_id, %[1]s.status) IN (SELECT s.workspace_id, s.key FROM issue_status s WHERE s.category IN ('started', 'in_progress', 'in_review', 'blocked'))))", alias, builtinIssueStatusKeys)
	}
	return alias + ".status IN ('in_progress', 'in_review', 'blocked')"
}

func (p *Postgres) Close() {
	if p != nil && p.pool != nil {
		p.pool.Close()
	}
}

func (p *Postgres) Ping(ctx context.Context) error {
	return p.pool.Ping(ctx)
}

// memberIssueScope 是成员页“任务”的归属条件，只认创建人：本人创建的，
// 或名下智能体（agent.owner_id 是这个人）创建的。不看 assignee——一张任务
// 已经有创建人和负责人两个视角，双算会让各成员合计大于任务总数。
// idExpr 传成员 id 表达式（列表页用关联列 `u.id`，详情页用参数 `$1`）；
// 调用方必须把 issue 表别名为 i。归档的智能体照样算，历史产出不随归档消失。
func memberIssueScope(idExpr string) string {
	return fmt.Sprintf(`((i.creator_type = 'member' AND i.creator_id = %[1]s)
   OR (i.creator_type = 'agent' AND EXISTS (
        SELECT 1 FROM agent ag WHERE ag.id = i.creator_id AND ag.owner_id = %[1]s)))`, idExpr)
}

func (p *Postgres) Overview(ctx context.Context, days int) (Overview, error) {
	days = usage.ClampDays(days)
	var o Overview
	o.ActiveWindowDays = days
	// 活跃成员：与成员列表同一口径（窗口内创建 / 办结任务，或名下智能体有已结束的运行），
	// 但用集合查询一次算完。原先每个用户三个 EXISTS，等于把 issue 扫「用户数」遍。
	activeMembersSQL := `
SELECT COUNT(*) FROM (
  SELECT ` + memberIssueOwner + ` AS owner_id
    FROM issue i
   WHERE ` + memberIssueOwner + ` IS NOT NULL
     AND (i.created_at >= $1::timestamptz
          OR (` + p.doneExpr("i") + ` AND i.updated_at >= $1::timestamptz))
  UNION
  SELECT a.owner_id
    FROM agent a
    JOIN agent_task_queue atq ON atq.agent_id = a.id
   WHERE a.owner_id IS NOT NULL
     AND atq.status IN ('completed', 'failed', 'cancelled')
     AND atq.completed_at IS NOT NULL
     AND atq.completed_at >= $1::timestamptz
) active`
	err := p.pool.QueryRow(ctx, `
SELECT
  (SELECT COUNT(*) FROM workspace),
  (SELECT COUNT(DISTINCT a.workspace_id)
     FROM agent_task_queue atq
     JOIN agent a ON a.id = atq.agent_id
    WHERE atq.status IN ('completed', 'failed', 'cancelled')
      AND atq.completed_at IS NOT NULL
      AND atq.completed_at >= $1::timestamptz),
  (SELECT COUNT(*) FROM project),
  (SELECT COUNT(*) FROM project
    WHERE status IN ('planned', 'in_progress')
       OR updated_at >= $1::timestamptz),
  (SELECT COUNT(*) FROM agent WHERE archived_at IS NULL AND kind = 'user'),
  (SELECT COUNT(DISTINCT atq.agent_id)
     FROM agent_task_queue atq
     JOIN agent a ON a.id = atq.agent_id
    WHERE a.archived_at IS NULL AND a.kind = 'user'
      AND atq.status IN ('completed', 'failed', 'cancelled')
      AND atq.completed_at IS NOT NULL
      AND atq.completed_at >= $1::timestamptz),
  (SELECT COUNT(*) FROM "user"),
  (`+activeMembersSQL+`),
  (SELECT COUNT(*) FROM issue i WHERE NOT (`+p.cancelledExpr("i")+`))::bigint,
  (SELECT COUNT(*) FROM issue i WHERE `+p.doneExpr("i")+`)::bigint,
  (SELECT COUNT(*) FROM issue i WHERE `+p.startedExpr("i")+`)::bigint,
  (SELECT COUNT(*) FROM issue i WHERE `+p.cancelledExpr("i")+`)::bigint
`, cutoff(days)).Scan(
		&o.Workspaces.Total, &o.Workspaces.Active,
		&o.Projects.Total, &o.Projects.Active,
		&o.Agents.Total, &o.Agents.Active,
		&o.Members.Total, &o.Members.Active,
		&o.Progress.Scope, &o.Progress.Completed, &o.Progress.Started, &o.Progress.Cancelled,
	)
	if err != nil {
		return Overview{}, fmt.Errorf("overview counts: %w", err)
	}
	o.Progress.Unstarted = o.Progress.Scope - o.Progress.Completed - o.Progress.Started
	if o.Progress.Scope > 0 {
		o.Progress.Percent = o.Progress.Completed * 100 / o.Progress.Scope
	}
	return o, nil
}

func (p *Postgres) Workspaces(ctx context.Context, days int) ([]WorkspaceRow, error) {
	days = usage.ClampDays(days)
	rows, err := p.pool.Query(ctx, `
SELECT
  w.id, w.name, w.slug, w.created_at,
  (SELECT COUNT(*) FROM project p WHERE p.workspace_id = w.id) AS project_count,
  (SELECT COUNT(*) FROM agent a
    WHERE a.workspace_id = w.id AND a.archived_at IS NULL AND a.kind = 'user') AS agent_count,
  (SELECT COUNT(*) FROM member m WHERE m.workspace_id = w.id) AS member_count,
  (SELECT COUNT(*) FROM issue i WHERE i.workspace_id = w.id) AS issue_count,
  (SELECT COUNT(*) FROM issue i
    WHERE i.workspace_id = w.id
      AND i.created_at >= $1::timestamptz) AS recent_issues,
  (SELECT COUNT(*) FROM agent_task_queue atq
     JOIN agent a ON a.id = atq.agent_id
    WHERE a.workspace_id = w.id
      AND atq.status IN ('completed', 'failed', 'cancelled')
      AND atq.completed_at IS NOT NULL
      AND atq.completed_at >= $1::timestamptz) AS recent_runs,
  (SELECT MAX(atq.completed_at) FROM agent_task_queue atq
     JOIN agent a ON a.id = atq.agent_id
    WHERE a.workspace_id = w.id
      AND atq.completed_at IS NOT NULL) AS last_task_at
FROM workspace w
ORDER BY recent_runs DESC, w.name ASC
`, cutoff(days))
	if err != nil {
		return nil, fmt.Errorf("list workspaces: %w", err)
	}
	defer rows.Close()
	out := make([]WorkspaceRow, 0)
	for rows.Next() {
		var r WorkspaceRow
		if err := rows.Scan(&r.ID, &r.Name, &r.Slug, &r.CreatedAt, &r.ProjectCount, &r.AgentCount, &r.MemberCount, &r.IssueCount, &r.RecentIssues, &r.RecentRuns, &r.LastTaskAt); err != nil {
			return nil, err
		}
		r.Active = r.RecentRuns > 0
		out = append(out, r)
	}
	return out, rows.Err()
}

func (p *Postgres) Projects(ctx context.Context, days int) ([]ProjectRow, error) {
	days = usage.ClampDays(days)
	// 完成度口径与 multica 官方 project.progress 一致：scope = 总数 - 已取消，
	// percent = floor(已完成 * 100 / scope)。已取消既不进分母也不算完成。
	// start_date / due_date 是迁移 166 才加的列，用 to_jsonb 取可以兼容没有这两列的老库。
	rows, err := p.pool.Query(ctx, `
SELECT
  p.id, p.title, p.status, p.workspace_id, w.name,
  COALESCE(st.total, 0)::bigint,
  COALESCE(st.scope, 0)::bigint,
  COALESCE(st.completed, 0)::bigint,
  COALESCE(to_jsonb(p)->>'start_date', ''),
  COALESCE(to_jsonb(p)->>'due_date', ''),
  p.updated_at
FROM project p
JOIN workspace w ON w.id = p.workspace_id
LEFT JOIN LATERAL (
  SELECT
    COUNT(*)::bigint AS total,
    COUNT(*) FILTER (WHERE NOT (`+p.cancelledExpr("i")+`))::bigint AS scope,
    COUNT(*) FILTER (WHERE `+p.doneExpr("i")+`)::bigint AS completed
  FROM issue i WHERE i.project_id = p.id
) st ON TRUE
ORDER BY p.updated_at DESC
`)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer rows.Close()
	cutoff := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
	out := make([]ProjectRow, 0)
	for rows.Next() {
		var r ProjectRow
		if err := rows.Scan(&r.ID, &r.Title, &r.Status, &r.WorkspaceID, &r.Workspace,
			&r.IssueCount, &r.Scope, &r.Completed, &r.StartDate, &r.DueDate, &r.UpdatedAt); err != nil {
			return nil, err
		}
		if r.Scope > 0 {
			r.Percent = r.Completed * 100 / r.Scope
		}
		r.Active = r.Status == "planned" || r.Status == "in_progress" || r.UpdatedAt.After(cutoff)
		out = append(out, r)
	}
	return out, rows.Err()
}

// membersListSQL 的 CASE WHEN 必须是 boolean。COUNT(...) FILTER 返回 bigint，
// 漏写 `> 0` 会在 Postgres 上报 SQLSTATE 42804。
// memberIssueOwner 把一条 issue 归到「提出它的人」：本人创建归本人，
// 智能体创建归该智能体的 owner。返回 owner_id（智能体无 owner 时为 NULL）。
// 抽成独立表达式是为了让 CTE 能按它 GROUP BY，一次扫描算出所有人的任务数，
// 而不是给每个用户各跑一次相关子查询。
const memberIssueOwner = `(CASE WHEN i.creator_type = 'member' THEN i.creator_id
                                WHEN i.creator_type = 'agent' THEN (SELECT ag.owner_id FROM agent ag WHERE ag.id = i.creator_id)
                           END)`

func (p *Postgres) membersListSQL() string {
	// issue / 运行各扫一遍后按归属人聚合，再 LEFT JOIN 回用户列表：
	// 扫描次数与用户数无关。原先每个用户 4 个相关子查询，用户数 × 事项数
	// 的成本在大规模工作区（数百人 / 上万事项）会放大到十秒级。
	return `
WITH issue_by_owner AS (
  SELECT ` + memberIssueOwner + ` AS owner_id,
         COUNT(*) FILTER (WHERE i.created_at >= $1::timestamptz) AS created,
         COUNT(*) FILTER (WHERE ` + p.doneExpr("i") + ` AND i.updated_at >= $1::timestamptz) AS done
    FROM issue i
   WHERE ` + memberIssueOwner + ` IS NOT NULL
   GROUP BY 1
), run_by_owner AS (
  SELECT a.owner_id,
         COUNT(*) AS runs,
         COUNT(*) FILTER (WHERE atq.status = 'failed') AS failed
    FROM agent_task_queue atq
    JOIN agent a ON a.id = atq.agent_id
   WHERE a.owner_id IS NOT NULL
     AND atq.status IN ('completed', 'failed', 'cancelled')
     AND atq.completed_at IS NOT NULL
     AND atq.completed_at >= $1::timestamptz
   GROUP BY 1
)
SELECT
  u.id::text, u.name, u.email,
  COALESCE(MAX(to_jsonb(u)->>'chinese_name'), '') AS chinese_name,
  COALESCE(MAX(to_jsonb(u)->>'oa_account'), '') AS oa_account,
  CASE
    WHEN COUNT(m.id) FILTER (WHERE m.role = 'owner') > 0 THEN 'owner'
    WHEN COUNT(m.id) FILTER (WHERE m.role = 'admin') > 0 THEN 'admin'
    WHEN COUNT(m.id) FILTER (WHERE m.role = 'member') > 0 THEN 'member'
    WHEN COUNT(m.id) FILTER (WHERE m.role = 'guest') > 0 THEN 'guest'
    ELSE ''
  END,
  COUNT(m.id) FILTER (WHERE m.role = 'owner')::bigint,
  COUNT(m.id) FILTER (WHERE m.role = 'admin')::bigint,
  COUNT(m.id) FILTER (WHERE m.role = 'member')::bigint,
  COUNT(DISTINCT m.workspace_id)::bigint,
  COALESCE(ARRAY_REMOVE(ARRAY_AGG(w.name ORDER BY w.name), NULL), '{}'),
  COALESCE(ibo.created, 0)::bigint,
  COALESCE(ibo.done, 0)::bigint,
  COALESCE(rbo.runs, 0)::bigint,
  COALESCE(rbo.failed, 0)::bigint,
  u.created_at
FROM "user" u
LEFT JOIN member m ON m.user_id = u.id
LEFT JOIN workspace w ON w.id = m.workspace_id
LEFT JOIN issue_by_owner ibo ON ibo.owner_id = u.id
LEFT JOIN run_by_owner rbo ON rbo.owner_id = u.id
GROUP BY u.id, u.name, u.email, u.created_at, ibo.created, ibo.done, rbo.runs, rbo.failed
ORDER BY COUNT(DISTINCT m.workspace_id) DESC, u.name ASC
`
}

func (p *Postgres) Members(ctx context.Context, days int) (MemberList, error) {
	days = usage.ClampDays(days)
	out := MemberList{ActiveWindowDays: days, Items: []MemberRow{}}
	err := p.pool.QueryRow(ctx, `
SELECT
  (SELECT COUNT(*) FROM "user"),
  (SELECT COUNT(*) FROM member WHERE role = 'owner'),
  (SELECT COUNT(*) FROM member WHERE role = 'admin'),
  (SELECT COUNT(*) FROM member WHERE role = 'member'),
  (SELECT COUNT(*) FROM member WHERE role = 'guest')
`).Scan(&out.Total, &out.Roles.Owner, &out.Roles.Admin, &out.Roles.Member, &out.Roles.Guest)
	if err != nil {
		return MemberList{}, fmt.Errorf("member totals: %w", err)
	}

	rows, err := p.pool.Query(ctx, p.membersListSQL(), cutoff(days))
	if err != nil {
		return MemberList{}, fmt.Errorf("list members: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r MemberRow
		if err := rows.Scan(
			&r.ID, &r.Name, &r.Email, &r.ChineseName, &r.OAAccount, &r.Role,
			&r.OwnerSeats, &r.AdminSeats, &r.MemberSeats,
			&r.WorkspaceCount, &r.WorkspaceNames,
			&r.IssueCreated, &r.IssueDone,
			&r.TaskCount, &r.TaskFailed, &r.CreatedAt,
		); err != nil {
			return MemberList{}, err
		}
		if r.WorkspaceNames == nil {
			r.WorkspaceNames = []string{}
		}
		r.Active = r.IssueCreated > 0 || r.IssueDone > 0 || r.TaskCount > 0
		if r.Active {
			out.Active++
		}
		out.IssueCreated += r.IssueCreated
		out.IssueDone += r.IssueDone
		out.Tasks += r.TaskCount
		out.TaskFailed += r.TaskFailed
		out.Items = append(out.Items, r)
	}
	return out, rows.Err()
}

func (p *Postgres) Feedback(ctx context.Context, q FeedbackQuery) (FeedbackList, error) {
	q = ClampFeedbackQuery(q)
	like := ""
	if q.Q != "" {
		like = likeContains(q.Q)
	}

	var total int64
	err := p.pool.QueryRow(ctx, `
SELECT COUNT(*)
FROM feedback f
JOIN "user" u ON u.id = f.user_id
LEFT JOIN workspace w ON w.id = f.workspace_id
WHERE ($1 = '' OR (
  f.message ILIKE $1 ESCAPE '\'
  OR u.name ILIKE $1 ESCAPE '\'
  OR u.email ILIKE $1 ESCAPE '\'
  OR COALESCE(w.name, '') ILIKE $1 ESCAPE '\'
))
  AND (COALESCE(CARDINALITY($2::text[]), 0) = 0 OR f.id::text = ANY($2::text[]))
  AND (COALESCE(CARDINALITY($3::text[]), 0) = 0 OR NOT (f.id::text = ANY($3::text[])))`, like, q.IncludeIDs, q.ExcludeIDs).Scan(&total)
	if err != nil {
		return FeedbackList{}, fmt.Errorf("count feedback: %w", err)
	}

	rows, err := p.pool.Query(ctx, `
SELECT
  f.id::text, f.user_id::text, u.name, u.email,
  COALESCE(f.workspace_id::text, ''), COALESCE(w.name, ''),
  f.message, f.metadata, f.created_at
FROM feedback f
JOIN "user" u ON u.id = f.user_id
LEFT JOIN workspace w ON w.id = f.workspace_id
WHERE ($1 = '' OR (
  f.message ILIKE $1 ESCAPE '\'
  OR u.name ILIKE $1 ESCAPE '\'
  OR u.email ILIKE $1 ESCAPE '\'
  OR COALESCE(w.name, '') ILIKE $1 ESCAPE '\'
))
  AND (COALESCE(CARDINALITY($2::text[]), 0) = 0 OR f.id::text = ANY($2::text[]))
  AND (COALESCE(CARDINALITY($3::text[]), 0) = 0 OR NOT (f.id::text = ANY($3::text[])))
ORDER BY f.created_at DESC
LIMIT $4 OFFSET $5
`, like, q.IncludeIDs, q.ExcludeIDs, q.Limit, q.Offset)
	if err != nil {
		return FeedbackList{}, fmt.Errorf("list feedback: %w", err)
	}
	defer rows.Close()

	items := make([]FeedbackRow, 0)
	for rows.Next() {
		var r FeedbackRow
		var meta []byte
		if err := rows.Scan(
			&r.ID, &r.UserID, &r.UserName, &r.UserEmail,
			&r.WorkspaceID, &r.Workspace, &r.Message, &meta, &r.CreatedAt,
		); err != nil {
			return FeedbackList{}, err
		}
		r.URL, r.Platform, r.Version, r.OS = parseFeedbackMeta(meta)
		items = append(items, r)
	}
	if err := rows.Err(); err != nil {
		return FeedbackList{}, err
	}
	return FeedbackList{Items: items, Total: total, Limit: q.Limit, Offset: q.Offset}, nil
}

func likeContains(q string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + replacer.Replace(q) + "%"
}

func parseFeedbackMeta(raw []byte) (url, platform, version, osName string) {
	if len(raw) == 0 {
		return
	}
	var m struct {
		URL      string `json:"url"`
		Platform string `json:"platform"`
		Version  string `json:"version"`
		OS       string `json:"os"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return
	}
	return m.URL, m.Platform, m.Version, m.OS
}

// isMissingRelationOrColumn 判定错误是否「表或列不存在」，用于触发降级路径。
//
// 只依据 SQLSTATE：42P01 是 undefined_table，42703 是 undefined_column。
// 此前还会匹配错误消息里的 "42P01" / "42703" / "does not exist" 字符串，
// 任何错误消息碰巧含这些字样（例如把状态码拼进日志的包装错误）都会被误判为
// 缺表缺列，从而静默走降级路径、数字口径悄悄改变。
func isMissingRelationOrColumn(err error) bool {
	var pe *pgconn.PgError
	if !errors.As(err, &pe) {
		return false
	}
	return pe.Code == "42P01" || pe.Code == "42703"
}

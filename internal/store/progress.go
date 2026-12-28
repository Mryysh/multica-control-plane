package store

// 项目进度的历史曲线与完成日预测，口径对齐 multica 官方
// `GET /api/projects/{id}/progress`（server/internal/handler/project_progress.go）：
//
//   - 历史最多回溯 52 周，每周一个采样点，末尾补今天；
//   - 每个点只统计「在该时刻已创建」的任务，状态用 activity_log 回放；
//   - 已取消（closed）不进入分母，也不算完成；
//   - 预测用最近 28 天的已完成增量换算成周速度，超过 3 年不预测。
//
// 与官方一致的已知限制：项目迁移不记录，后移入的任务从「创建时间」开始计入。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	projectProgressMaxWeeks        = 52
	projectProgressVelocityDays    = 28
	projectProgressMaxForecastDays = 3 * 365
)

type ProjectProgress struct {
	Unit      string `json:"unit"`
	Scope     int64  `json:"scope"`
	Completed int64  `json:"completed"`
	Started   int64  `json:"started"`
	Unstarted int64  `json:"unstarted"`
	Cancelled int64  `json:"cancelled"`
	Percent   int64  `json:"percent"`
}

type ProjectProgressPoint struct {
	Date      string `json:"date"`
	Scope     int64  `json:"scope"`
	Started   int64  `json:"started"`
	Completed int64  `json:"completed"`
}

type ProjectProgressForecast struct {
	CompletionDate string  `json:"completion_date"`
	WeeklyVelocity float64 `json:"weekly_velocity"`
}

// ProjectProgressAssignee 按负责人拆分。负责人可能是成员、智能体或小队，
// 未指派时 Type / ID 为空字符串，名称留空由前端显示「未指派」。
type ProjectProgressAssignee struct {
	AssigneeType string `json:"assignee_type"`
	AssigneeID   string `json:"assignee_id"`
	Name         string `json:"name"`
	Scope        int64  `json:"scope"`
	Completed    int64  `json:"completed"`
	Started      int64  `json:"started"`
}

// ProjectProgressLabel 按标签拆分。一件事挂多个标签时每行各计一次，
// 所以各行之和可以大于 scope。未打标签的归到 LabelID 为空的一行。
type ProjectProgressLabel struct {
	LabelID   string `json:"label_id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Scope     int64  `json:"scope"`
	Completed int64  `json:"completed"`
	Started   int64  `json:"started"`
}

type ProjectProgressReport struct {
	Progress   ProjectProgress           `json:"progress"`
	ByAssignee []ProjectProgressAssignee `json:"by_assignee"`
	ByLabel    []ProjectProgressLabel    `json:"by_label"`
	History    []ProjectProgressPoint    `json:"history"`
	Forecast   *ProjectProgressForecast  `json:"forecast"`
}

// 四类生命周期分类。内置 7 个 key 永远不变，自定义 key 从 issue_status 目录读。
const (
	catUnstarted = "unstarted"
	catStarted   = "started"
	catDone      = "done"
	catClosed    = "closed"
)

var builtinStatusCategory = map[string]string{
	"backlog":     catUnstarted,
	"todo":        catUnstarted,
	"in_progress": catStarted,
	"in_review":   catStarted,
	"blocked":     catStarted,
	"done":        catDone,
	"cancelled":   catClosed,
}

// normalizeCategory 把 332 迁移的 7 类 category 折到 469 之后的 4 类生命周期，
// 这样没跑 469 的库也能按同一套口径统计。
func normalizeCategory(c string) string {
	switch c {
	case "backlog", "todo":
		return catUnstarted
	case "in_progress", "in_review", "blocked":
		return catStarted
	case "cancelled":
		return catClosed
	case catUnstarted, catStarted, catDone, catClosed:
		return c
	}
	return ""
}

type statusCategorizer struct {
	custom map[string]string
}

// category 与 multica 的 Resolver.Category 同序：先查内置，再查工作区目录。
func (c statusCategorizer) category(status string) string {
	if cat, ok := builtinStatusCategory[status]; ok {
		return cat
	}
	return c.custom[status]
}

type progressStatusChange struct {
	at   time.Time
	from string
}

type progressIssue struct {
	id           string
	status       string
	assigneeType string
	assigneeID   string
	labelIDs     []string
	createdAt    time.Time
	changes      []progressStatusChange
}

// statusAt 是任务在 t 时刻的状态：t 之后第一条变更的 from；没有变更就是当前状态。
func (i progressIssue) statusAt(t time.Time) string {
	idx := sort.Search(len(i.changes), func(k int) bool { return i.changes[k].at.After(t) })
	if idx < len(i.changes) && i.changes[idx].from != "" {
		return i.changes[idx].from
	}
	return i.status
}

func utcDay(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// projectProgressWindowStart 取历史起点：项目创建日与 start_date 里更早的那个，
// 但不早于今天往前 52 周。
func projectProgressWindowStart(start, now time.Time) time.Time {
	today := utcDay(now)
	day := utcDay(start)
	if day.After(today) {
		return today
	}
	if earliest := today.AddDate(0, 0, -7*projectProgressMaxWeeks); day.Before(earliest) {
		return earliest
	}
	return day
}

func buildProjectProgressHistory(issues []progressIssue, cat statusCategorizer, windowStart, now time.Time) []ProjectProgressPoint {
	today := utcDay(now)
	var days []time.Time
	for d := utcDay(windowStart); d.Before(today); d = d.AddDate(0, 0, 7) {
		days = append(days, d)
	}
	days = append(days, today)

	points := make([]ProjectProgressPoint, len(days))
	for i, d := range days {
		// 采样点代表该日结束时刻；今天这个点用 now，避免把未来算进去。
		at := d.AddDate(0, 0, 1)
		if at.After(now) {
			at = now
		}
		p := ProjectProgressPoint{Date: d.Format("2006-01-02")}
		for _, issue := range issues {
			if issue.createdAt.After(at) {
				continue
			}
			switch cat.category(issue.statusAt(at)) {
			case catClosed:
				continue
			case catDone:
				p.Completed++
			case catStarted:
				p.Started++
			}
			p.Scope++
		}
		points[i] = p
	}
	return points
}

func forecastProjectCompletion(history []ProjectProgressPoint, now time.Time) *ProjectProgressForecast {
	if len(history) < 2 {
		return nil
	}
	today := utcDay(now)
	last := history[len(history)-1]
	remaining := last.Scope - last.Completed
	if remaining <= 0 {
		return nil
	}
	base := history[0]
	cutoff := today.AddDate(0, 0, -projectProgressVelocityDays)
	for _, p := range history[:len(history)-1] {
		if d, err := time.Parse("2006-01-02", p.Date); err == nil && !d.After(cutoff) {
			base = p
		}
	}
	baseDay, err := time.Parse("2006-01-02", base.Date)
	if err != nil {
		return nil
	}
	days := today.Sub(baseDay).Hours() / 24
	if days < 7 {
		return nil
	}
	velocity := float64(last.Completed-base.Completed) / (days / 7)
	if velocity <= 0 {
		return nil
	}
	ahead := int(math.Ceil(float64(remaining) / velocity * 7))
	if ahead > projectProgressMaxForecastDays {
		return nil
	}
	return &ProjectProgressForecast{
		CompletionDate: today.AddDate(0, 0, ahead).Format("2006-01-02"),
		WeeklyVelocity: math.Round(velocity*100) / 100,
	}
}

func newProjectProgress(total, terminal, completed, started int64) ProjectProgress {
	cancelled := terminal - completed
	scope := total - cancelled
	p := ProjectProgress{
		Unit:      "issues",
		Scope:     scope,
		Completed: completed,
		Started:   started,
		Unstarted: scope - completed - started,
		Cancelled: cancelled,
	}
	if scope > 0 {
		p.Percent = completed * 100 / scope
	}
	return p
}

// ProjectProgress 返回项目的进度、按负责人 / 标签分布、52 周历史与完成日预测。
func (p *Postgres) ProjectProgress(ctx context.Context, id string) (ProjectProgressReport, error) {
	var workspaceID, startDate string
	var createdAt time.Time
	err := p.pool.QueryRow(ctx, `
SELECT workspace_id::text, created_at, COALESCE(to_jsonb(p)->>'start_date', '')
FROM project p
WHERE p.id = $1::uuid
`, id).Scan(&workspaceID, &createdAt, &startDate)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ProjectProgressReport{}, ErrNotFound
		}
		return ProjectProgressReport{}, fmt.Errorf("project progress: %w", err)
	}

	now := time.Now().UTC()
	start := createdAt
	if startDate != "" {
		if d, perr := time.Parse("2006-01-02", startDate); perr == nil && d.Before(start) {
			start = d
		}
	}
	windowStart := projectProgressWindowStart(start, now)

	issues, err := p.progressIssues(ctx, workspaceID, id)
	if err != nil {
		return ProjectProgressReport{}, err
	}
	p.attachStatusChanges(ctx, workspaceID, issues, windowStart)

	cat := statusCategorizer{custom: p.customStatusCategories(ctx, workspaceID)}

	var total, terminal, completed, started int64
	for _, issue := range issues {
		category := cat.category(issue.status)
		total++
		if category == catClosed {
			terminal++
			continue
		}
		switch category {
		case catDone:
			terminal++
			completed++
		case catStarted:
			started++
		}
	}

	history := buildProjectProgressHistory(issues, cat, windowStart, now)
	return ProjectProgressReport{
		Progress:   newProjectProgress(total, terminal, completed, started),
		ByAssignee: p.progressByAssignee(ctx, issues, cat),
		ByLabel:    p.progressByLabel(ctx, issues, cat),
		History:    history,
		Forecast:   forecastProjectCompletion(history, now),
	}, nil
}

// customStatusCategories 读工作区自定义状态的分类；缺表就只用内置 key。
func (p *Postgres) customStatusCategories(ctx context.Context, workspaceID string) map[string]string {
	out := map[string]string{}
	rows, err := p.pool.Query(ctx,
		`SELECT key, category FROM issue_status WHERE workspace_id = $1::uuid`, workspaceID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var key, category string
		if rows.Scan(&key, &category) != nil {
			continue
		}
		if c := normalizeCategory(category); c != "" {
			out[key] = c
		}
	}
	return out
}

// progressIssues 取项目下全部任务。老库依次退到「不带标签」「不带负责人」的查询，
// 保证进度数量仍能算出来，而不是整页打不开。
func (p *Postgres) progressIssues(ctx context.Context, workspaceID, projectID string) ([]progressIssue, error) {
	queries := []string{
		`
SELECT i.id::text, i.status, COALESCE(i.assignee_type, ''), COALESCE(i.assignee_id::text, ''),
       i.created_at,
       COALESCE((SELECT array_agg(il.label_id::text) FROM issue_to_label il WHERE il.issue_id = i.id), '{}')
FROM issue i
WHERE i.workspace_id = $1::uuid AND i.project_id = $2::uuid`,
		`
SELECT i.id::text, i.status, COALESCE(i.assignee_type, ''), COALESCE(i.assignee_id::text, ''),
       i.created_at, '{}'::text[]
FROM issue i
WHERE i.workspace_id = $1::uuid AND i.project_id = $2::uuid`,
		`
SELECT i.id::text, i.status, '', '', i.created_at, '{}'::text[]
FROM issue i
WHERE i.workspace_id = $1::uuid AND i.project_id = $2::uuid`,
	}
	var rows pgx.Rows
	var err error
	for _, q := range queries {
		rows, err = p.pool.Query(ctx, q, workspaceID, projectID)
		if err == nil {
			break
		}
		if !isMissingRelationOrColumn(err) {
			return nil, fmt.Errorf("project progress issues: %w", err)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("project progress issues: %w", err)
	}
	defer rows.Close()

	out := make([]progressIssue, 0)
	for rows.Next() {
		var issue progressIssue
		var labels []string
		if err := rows.Scan(&issue.id, &issue.status, &issue.assigneeType, &issue.assigneeID, &issue.createdAt, &labels); err != nil {
			return nil, err
		}
		issue.labelIDs = labels
		out = append(out, issue)
	}
	return out, rows.Err()
}

// attachStatusChanges 读窗口内的状态变更用于回放。缺活动日志表时保留当前状态，
// 历史会表现为「现状平推」——比整页失败更可用。
func (p *Postgres) attachStatusChanges(ctx context.Context, workspaceID string, issues []progressIssue, since time.Time) {
	if len(issues) == 0 {
		return
	}
	ids := make([]string, 0, len(issues))
	index := make(map[string]int, len(issues))
	for i, issue := range issues {
		ids = append(ids, issue.id)
		index[issue.id] = i
	}
	rows, err := p.pool.Query(ctx, `
SELECT issue_id::text, details, created_at
FROM activity_log
WHERE workspace_id = $1::uuid
  AND issue_id = ANY($2::uuid[])
  AND action = 'status_changed'
  AND created_at >= $3
ORDER BY created_at, id
`, workspaceID, ids, since)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var issueID string
		var details []byte
		var at time.Time
		if rows.Scan(&issueID, &details, &at) != nil {
			continue
		}
		i, ok := index[issueID]
		if !ok {
			continue
		}
		var d struct {
			From string `json:"from"`
		}
		_ = json.Unmarshal(details, &d)
		issues[i].changes = append(issues[i].changes, progressStatusChange{at: at, from: d.From})
	}
}

func (p *Postgres) progressByAssignee(ctx context.Context, issues []progressIssue, cat statusCategorizer) []ProjectProgressAssignee {
	type key struct{ typ, id string }
	rows := map[key]*ProjectProgressAssignee{}
	var order []key
	for _, issue := range issues {
		category := cat.category(issue.status)
		if category == catClosed {
			continue
		}
		k := key{issue.assigneeType, issue.assigneeID}
		row, ok := rows[k]
		if !ok {
			row = &ProjectProgressAssignee{AssigneeType: k.typ, AssigneeID: k.id}
			rows[k] = row
			order = append(order, k)
		}
		row.Scope++
		switch category {
		case catDone:
			row.Completed++
		case catStarted:
			row.Started++
		}
	}
	out := make([]ProjectProgressAssignee, 0, len(order))
	for _, k := range order {
		out = append(out, *rows[k])
	}
	names := p.actorNames(ctx, out)
	for i := range out {
		out[i].Name = names[out[i].AssigneeType+"|"+out[i].AssigneeID]
	}
	// 占比大的在前，未指派排最后，同值按类型 + ID 稳定排序。
	sort.SliceStable(out, func(a, b int) bool {
		ua, ub := out[a].AssigneeID == "", out[b].AssigneeID == ""
		if ua != ub {
			return ub
		}
		if out[a].Scope != out[b].Scope {
			return out[a].Scope > out[b].Scope
		}
		if ua {
			return false
		}
		return out[a].AssigneeType+out[a].AssigneeID < out[b].AssigneeType+out[b].AssigneeID
	})
	return out
}

// actorNames 按负责人类型分别取名称；任一表缺失只影响该类型的显示。
func (p *Postgres) actorNames(ctx context.Context, rows []ProjectProgressAssignee) map[string]string {
	byType := map[string][]string{}
	for _, r := range rows {
		if r.AssigneeID != "" {
			byType[r.AssigneeType] = append(byType[r.AssigneeType], r.AssigneeID)
		}
	}
	queries := map[string]string{
		"member": `SELECT id::text, COALESCE(NULLIF(name, ''), email) FROM "user" WHERE id = ANY($1::uuid[])`,
		"agent":  `SELECT id::text, COALESCE(name, '') FROM agent WHERE id = ANY($1::uuid[])`,
		"squad":  `SELECT id::text, COALESCE(name, '') FROM squad WHERE id = ANY($1::uuid[])`,
	}
	out := map[string]string{}
	for typ, ids := range byType {
		q, ok := queries[typ]
		if !ok {
			continue
		}
		rs, err := p.pool.Query(ctx, q, ids)
		if err != nil {
			continue
		}
		for rs.Next() {
			var id, name string
			if rs.Scan(&id, &name) == nil {
				out[typ+"|"+id] = name
			}
		}
		rs.Close()
	}
	return out
}

func (p *Postgres) progressByLabel(ctx context.Context, issues []progressIssue, cat statusCategorizer) []ProjectProgressLabel {
	rows := map[string]*ProjectProgressLabel{}
	var order []string
	add := func(id, category string) {
		row, ok := rows[id]
		if !ok {
			row = &ProjectProgressLabel{LabelID: id}
			rows[id] = row
			order = append(order, id)
		}
		row.Scope++
		switch category {
		case catDone:
			row.Completed++
		case catStarted:
			row.Started++
		}
	}
	for _, issue := range issues {
		category := cat.category(issue.status)
		if category == catClosed {
			continue
		}
		if len(issue.labelIDs) == 0 {
			add("", category)
			continue
		}
		for _, id := range issue.labelIDs {
			add(id, category)
		}
	}
	out := make([]ProjectProgressLabel, 0, len(order))
	for _, id := range order {
		out = append(out, *rows[id])
	}
	names, colors := p.labelInfo(ctx, out)
	for i := range out {
		out[i].Name = names[out[i].LabelID]
		out[i].Color = colors[out[i].LabelID]
	}
	sort.SliceStable(out, func(a, b int) bool {
		na, nb := out[a].LabelID == "", out[b].LabelID == ""
		if na != nb {
			return nb
		}
		if out[a].Scope != out[b].Scope {
			return out[a].Scope > out[b].Scope
		}
		if na {
			return false
		}
		return out[a].LabelID < out[b].LabelID
	})
	return out
}

func (p *Postgres) labelInfo(ctx context.Context, rows []ProjectProgressLabel) (map[string]string, map[string]string) {
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.LabelID != "" {
			ids = append(ids, r.LabelID)
		}
	}
	names, colors := map[string]string{}, map[string]string{}
	if len(ids) == 0 {
		return names, colors
	}
	rs, err := p.pool.Query(ctx,
		`SELECT id::text, COALESCE(name, ''), COALESCE(color, '') FROM issue_label WHERE id = ANY($1::uuid[])`, ids)
	if err != nil {
		return names, colors
	}
	defer rs.Close()
	for rs.Next() {
		var id, name, color string
		if rs.Scan(&id, &name, &color) == nil {
			names[id] = name
			colors[id] = color
		}
	}
	return names, colors
}

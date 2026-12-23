package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

// ── 运行监控视图（只读） ──────────────────────────────────────
//
// 这组数据只回答「现在有没有问题」，不参与统计口径：
//   - 队列压力是此刻 agent_task_queue 里的存量，不是窗口累计；
//   - 数据新鲜度取源表高水位与采集状态，不使用接口缓存时间冒充。

// 运行监控视图统一状态词。界面按这四档上色，不展示上游原始状态码。
const (
	OpsStatusOK      = "ok"
	OpsStatusWarn    = "warn"
	OpsStatusBad     = "bad"
	OpsStatusUnknown = "unknown"
)

// 队列阈值按最长等待判断，不按队列深度：深度大但几秒内被领走不是问题，
// 深度小却卡住十几分钟，通常意味着没有可用运行时在领任务。
const (
	QueueWatchAfter = 5 * time.Minute
	QueueBadAfter   = 15 * time.Minute
)

// 采集阈值：小时用量汇总每 5 分钟跑一次。超过 15 分钟没跑完算落后，
// 超过 30 分钟算停止；连续失败时上游会写 last_error。
const (
	CollectWatchAfter = 15 * time.Minute
	CollectBadAfter   = 30 * time.Minute
)

// 数据源种类：collected 是汇总任务产出，direct 是业务写入的原始表。
const (
	OpsKindCollected = "collected"
	OpsKindDirect    = "direct"
)

// OpsQueueTask 是排队最久的一条任务的上下文，供运维页定位「是谁的任务在等」。
// 只读展示，不提供重试 / 取消入口。
type OpsQueueTask struct {
	ID            string    `json:"id"`
	AgentID       string    `json:"agent_id"`
	AgentName     string    `json:"agent_name"`
	WorkspaceID   string    `json:"workspace_id,omitempty"`
	WorkspaceName string    `json:"workspace_name"`
	IssueTitle    string    `json:"issue_title,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// OpsQueue 是此刻的队列存量。计数与等待时长都取数据库时钟，避免看板与库的时差。
type OpsQueue struct {
	Queued     int64 `json:"queued"`
	Dispatched int64 `json:"dispatched"`
	Running    int64 `json:"running"`
	// Stale 是排队超过 QueueBadAfter（15 分钟）仍未被领取的任务数。
	// 队列深度小但久等，往往是历史遗留任务，不该和当前拥堵混成一件事。
	Stale int64 `json:"stale"`
	// OldestWaitSeconds 是排队最久的任务已经等了多久。
	OldestWaitSeconds int64 `json:"oldest_wait_seconds"`
	// OldestDispatchSeconds 是「已派发但还没开始」最久的那条已经等了多久。
	OldestDispatchSeconds int64     `json:"oldest_dispatch_seconds"`
	ObservedAt            time.Time `json:"observed_at"`
	// OldestTask 是排队最久的那条任务；没有排队任务时为空。
	OldestTask *OpsQueueTask `json:"oldest_task,omitempty"`
}

// OpsFreshness 是一个数据源的新鲜度。
// Watermark 是源数据高水位（汇总表是最新桶，原始表是最近一条记录），
// Collected 只对汇总表有意义（最近一次成功跑完的时间）。
type OpsFreshness struct {
	Key        string     `json:"key"`
	Label      string     `json:"label"`
	Feeds      string     `json:"feeds"`
	Source     string     `json:"source"`
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	Watermark  *time.Time `json:"watermark"`
	Collected  *time.Time `json:"collected_at"`
	LagSeconds int64      `json:"lag_seconds"`
	Detail     string     `json:"detail"`
	// Error 是采集任务写下的最近一次错误，只在诊断时展开显示。
	Error string `json:"error,omitempty"`
}

// OpsConsistency 比对小时汇总表与原始明细表的用量合计，用来发现 rollup 没有重算。
//
// multica 的 735 迁移把「独立运行 + 各小队」的合并行拆成按小队分行，742 之后才改成
// 按小时键整体重算；在此之前的历史桶会保留旧的合并总量，若与同样被拆出的行同时存在，
// 汇总值就会重复累加。表现为看板 KPI 明显高于原始明细。
type OpsConsistency struct {
	Hours        int    `json:"hours"`
	HourlyTokens int64  `json:"hourly_tokens"`
	RawTokens    int64  `json:"raw_tokens"`
	Deviation    int64  `json:"deviation"`
	Status       string `json:"status"`
	Detail       string `json:"detail"`
}

// OpsDimensionCheck 是某个维度分组后的 Token 合计与明细总量的差（多计为正、少计为负）。
type OpsDimensionCheck struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Tokens int64  `json:"tokens"`
	Diff   int64  `json:"diff"`
}

// OpsCrossDimension 把同一批明细按五个维度分组后与明细总量比对，
// 用来发现分组 / 关联丢行或重复计数（例如已删除成员导致 INNER JOIN 少一块）。
type OpsCrossDimension struct {
	Hours       int                 `json:"hours"`
	TotalTokens int64               `json:"total_tokens"`
	Status      string              `json:"status"`
	Detail      string              `json:"detail"`
	Dimensions  []OpsDimensionCheck `json:"dimensions"`
}

// OpsSnapshot 是运行监控视图里由数据库回答的部分；实例健康来自 HTTP 探测。
type OpsSnapshot struct {
	Queue          OpsQueue          `json:"queue"`
	Freshness      []OpsFreshness    `json:"freshness"`
	Consistency    OpsConsistency    `json:"consistency"`
	CrossDimension OpsCrossDimension `json:"cross_dimension"`
}

// QueueStatus 只看最久等待：没有排队一律正常；5 分钟内正常，15 分钟内关注，
// 超过 15 分钟异常。秒数由调用方按数据库时钟算好。
func QueueStatus(oldestWait time.Duration) string {
	switch {
	case oldestWait <= 0:
		return OpsStatusOK
	case oldestWait < QueueWatchAfter:
		return OpsStatusOK
	case oldestWait < QueueBadAfter:
		return OpsStatusWarn
	default:
		return OpsStatusBad
	}
}

// CollectStatus 判断汇总任务是否还在正常跑：报错或超过 30 分钟没跑完是异常，
// 超过 15 分钟是关注。lastRun 为零表示没有采集状态记录。
func CollectStatus(lastRun time.Time, lastErr string, now time.Time) string {
	if strings.TrimSpace(lastErr) != "" {
		return OpsStatusBad
	}
	if lastRun.IsZero() {
		return OpsStatusUnknown
	}
	since := now.Sub(lastRun)
	if since < 0 {
		since = 0
	}
	switch {
	case since >= CollectBadAfter:
		return OpsStatusBad
	case since >= CollectWatchAfter:
		return OpsStatusWarn
	default:
		return OpsStatusOK
	}
}

// lagSeconds 返回 now - at 的秒数；没有高水位或时间在未来都按 0 处理。
func lagSeconds(now, at time.Time) int64 {
	if at.IsZero() {
		return 0
	}
	secs := int64(now.Sub(at).Seconds())
	if secs < 0 {
		return 0
	}
	return secs
}

// Ops 汇总队列压力与数据新鲜度。
// 队列读不到时整块失败（调用方按「未知」展示）；单个新鲜度数据源读不到
// 只在那一项上标未知，不影响其它项。
func (p *Postgres) Ops(ctx context.Context) (OpsSnapshot, error) {
	queue, err := p.opsQueue(ctx)
	if err != nil {
		return OpsSnapshot{}, fmt.Errorf("ops queue: %w", err)
	}
	return OpsSnapshot{
		Queue:          queue,
		Freshness:      p.opsFreshness(ctx, queue.ObservedAt),
		Consistency:    p.opsConsistency(ctx, 720),
		CrossDimension: p.opsCrossDimension(ctx, 720),
	}, nil
}

// usageTokenSum 是「输入 + 输出 + 缓存读 + 缓存写」，两张表用同一表达式。
const usageTokenSum = "COALESCE(SUM(input_tokens + output_tokens + cache_read_tokens + cache_write_tokens), 0)::bigint"

// opsConsistency 比对最近 hours 小时内，小时汇总与原始明细的 token 总量。
// 两条查询都不写库；任一失败就返回 unknown，不影响运维页其余部分。
func (p *Postgres) opsConsistency(ctx context.Context, hours int) OpsConsistency {
	out := OpsConsistency{Hours: hours, Status: OpsStatusUnknown}
	err := p.pool.QueryRow(ctx, `
SELECT `+usageTokenSum+`
FROM task_usage_hourly
WHERE bucket_hour >= now() - make_interval(hours => $1)
`, hours).Scan(&out.HourlyTokens)
	if err != nil {
		out.Detail = "用量汇总数据不可读，无法核对。"
		return out
	}
	err = p.pool.QueryRow(ctx, `
SELECT `+usageTokenSum+`
FROM task_usage tu
JOIN agent_task_queue atq ON atq.id = tu.task_id
-- 过滤条件与上游 rollup 管线一致（213 迁移:105 只有 WHERE atq.runtime_id IS NOT NULL）：
-- rollup 不过滤任务状态、也不要求 completed_at 非空，因此「已上报用量但任务仍在运行」
-- 的行会进小时表。此前这里额外加了 status 与 completed_at 限制，两侧不对称，
-- 系统正常时也会算出偏差并报警。
-- 时间基准同样对齐 rollup：按 task_usage_hour_bucket(tu.created_at) 归桶，
-- 与小时表的 bucket_hour 落在同一口径。
WHERE atq.runtime_id IS NOT NULL
  AND task_usage_hour_bucket(tu.created_at) >= now() - make_interval(hours => $1)
`, hours).Scan(&out.RawTokens)
	if err != nil {
		out.Detail = "运行明细不可读，无法核对。"
		return out
	}

	switch {
	case out.RawTokens == 0 && out.HourlyTokens == 0:
		out.Detail = "该时段无用量记录，暂无法核对。"
		return out
	case out.RawTokens == 0:
		out.Deviation = 100
		out.Status = OpsStatusBad
		out.Detail = fmt.Sprintf("明细无记录，页面显示 %s token。可能残留了已删除运行的汇总数据。", humanTokens(out.HourlyTokens))
		return out
	}

	diff := out.HourlyTokens - out.RawTokens
	if diff < 0 {
		diff = -diff
	}
	out.Deviation = diff * 100 / out.RawTokens
	switch {
	case out.Deviation <= 5:
		out.Status = OpsStatusOK
		out.Detail = fmt.Sprintf("页面值与明细汇总一致，差异 %d%%。", out.Deviation)
	case out.Deviation <= 20:
		out.Status = OpsStatusWarn
		out.Detail = fmt.Sprintf("页面值较明细汇总高 %d%%，可能存在少量重复统计。", out.Deviation)
	default:
		out.Status = OpsStatusBad
		if out.HourlyTokens >= out.RawTokens {
			out.Detail = fmt.Sprintf(
				"明细汇总 %s，页面显示 %s，多计 %d%%。原因为历史统计存在重复计算，算法调整后该时段未重新汇总，费用与 Token 高于实际值。需由 Multica 侧重新汇总该时段数据。",
				humanTokens(out.RawTokens), humanTokens(out.HourlyTokens), out.Deviation,
			)
		} else {
			out.Detail = fmt.Sprintf(
				"明细汇总 %s，页面仅显示 %s，少计 %d%%。可能为上次汇总未完成。需由 Multica 侧重新汇总该时段数据。",
				humanTokens(out.RawTokens), humanTokens(out.HourlyTokens), out.Deviation,
			)
		}
	}
	return out
}

// opsCrossDimension 校验最近 hours 小时内，同一批 task_usage 明细按五个维度分组后合计是否等于明细总量。
// 各维度的关联方式与对应用量查询一致（按工作区 / 按成员沿用 INNER JOIN，按智能体沿用 LEFT JOIN 并折叠已删除），
// 因此能直接暴露那几条查询路径的丢行或重复计数。查询失败只降级本项，不影响运维页其余部分。
func (p *Postgres) opsCrossDimension(ctx context.Context, hours int) OpsCrossDimension {
	out := OpsCrossDimension{Hours: hours, Status: OpsStatusUnknown, Dimensions: []OpsDimensionCheck{}}
	var byAgent, byWorkspace, byModel, byProvider, byUser int64
	err := p.pool.QueryRow(ctx, `
WITH usage_rows AS (
  SELECT tu.task_id, tu.provider, tu.model,
         (tu.input_tokens + tu.output_tokens + tu.cache_read_tokens + tu.cache_write_tokens)::bigint AS tokens
  FROM task_usage tu
  WHERE tu.created_at >= now() - make_interval(hours => $1)
),
joined AS (
  SELECT r.tokens, r.provider, r.model, atq.agent_id, atq.accountable_user_id
  FROM usage_rows r
  JOIN agent_task_queue atq ON atq.id = r.task_id
)
SELECT
  COALESCE((SELECT SUM(tokens) FROM usage_rows), 0)::bigint,
  COALESCE((SELECT SUM(t)::bigint FROM (
    SELECT SUM(j.tokens)::bigint AS t FROM joined j
    LEFT JOIN agent a ON a.id = j.agent_id
    GROUP BY COALESCE(a.id::text, '__deleted_agents__')
  ) s), 0)::bigint,
  COALESCE((SELECT SUM(t)::bigint FROM (
    SELECT SUM(j.tokens)::bigint AS t FROM joined j
    JOIN agent a ON a.id = j.agent_id
    JOIN workspace w ON w.id = a.workspace_id
    GROUP BY w.id, w.name
  ) s), 0)::bigint,
  COALESCE((SELECT SUM(t)::bigint FROM (
    SELECT SUM(j.tokens)::bigint AS t FROM joined j
    GROUP BY LOWER(COALESCE(j.provider, '')), COALESCE(NULLIF(j.model, ''), '(unknown)')
  ) s), 0)::bigint,
  COALESCE((SELECT SUM(t)::bigint FROM (
    SELECT SUM(j.tokens)::bigint AS t FROM joined j
    GROUP BY LOWER(COALESCE(j.provider, ''))
  ) s), 0)::bigint,
  COALESCE((SELECT SUM(t)::bigint FROM (
    SELECT SUM(j.tokens)::bigint AS t FROM joined j
    JOIN "user" u ON u.id = COALESCE(j.accountable_user_id, (SELECT a2.owner_id FROM agent a2 WHERE a2.id = j.agent_id))
    GROUP BY u.id
  ) s), 0)::bigint
`, hours).Scan(&out.TotalTokens, &byAgent, &byWorkspace, &byModel, &byProvider, &byUser)
	if err != nil {
		out.Detail = "用量明细不可读，无法核对。"
		return out
	}
	dims := []OpsDimensionCheck{
		{Key: "agent", Label: "按智能体", Tokens: byAgent},
		{Key: "workspace", Label: "按工作区", Tokens: byWorkspace},
		{Key: "model", Label: "按模型", Tokens: byModel},
		{Key: "provider", Label: "按模型供应商", Tokens: byProvider},
		{Key: "user", Label: "按成员", Tokens: byUser},
	}
	for i := range dims {
		dims[i].Diff = dims[i].Tokens - out.TotalTokens
	}
	out.Dimensions = dims
	return summarizeCrossDimension(out)
}

// summarizeCrossDimension 根据各维度合计与明细总量的差给出状态与说明（纯函数，便于单测）。
func summarizeCrossDimension(out OpsCrossDimension) OpsCrossDimension {
	if out.TotalTokens == 0 {
		out.Status = OpsStatusUnknown
		out.Detail = "该时段无用量记录，暂无法核对。"
		return out
	}
	bad := make([]string, 0)
	for _, d := range out.Dimensions {
		if d.Diff == 0 {
			continue
		}
		word := "多计"
		diff := d.Diff
		if diff < 0 {
			word = "少计"
			diff = -diff
		}
		bad = append(bad, fmt.Sprintf("%s%s %s Token", d.Label, word, humanTokens(diff)))
	}
	if len(bad) == 0 {
		out.Status = OpsStatusOK
		out.Detail = fmt.Sprintf("五个维度合计一致（%s Token）。", humanTokens(out.TotalTokens))
		return out
	}
	out.Status = OpsStatusBad
	out.Detail = "与明细合计不一致：" + strings.Join(bad, "、") + "。"
	return out
}

// humanTokens 把大数折成 B / M，用于运维页的说明文本。
func humanTokens(n int64) string {
	switch {
	case n >= 1_000_000_000:
		return fmt.Sprintf("%.1fB", float64(n)/1_000_000_000)
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fK", float64(n)/1_000)
	default:
		return fmt.Sprintf("%d", n)
	}
}

func (p *Postgres) opsQueue(ctx context.Context) (OpsQueue, error) {
	var q OpsQueue
	err := p.pool.QueryRow(ctx, `
SELECT COUNT(*) FILTER (WHERE status = 'queued')::bigint,
       COUNT(*) FILTER (WHERE status = 'queued' AND created_at < now() - ($1::bigint * INTERVAL '1 second'))::bigint,
       COUNT(*) FILTER (WHERE status = 'dispatched')::bigint,
       COUNT(*) FILTER (WHERE status = 'running')::bigint,
       COALESCE(EXTRACT(EPOCH FROM (now() - MIN(created_at) FILTER (WHERE status = 'queued')))::bigint, 0),
       COALESCE(EXTRACT(EPOCH FROM (now() - MIN(dispatched_at) FILTER (WHERE status = 'dispatched' AND started_at IS NULL)))::bigint, 0),
       now()
FROM agent_task_queue`, int64(QueueBadAfter/time.Second)).Scan(
		&q.Queued, &q.Stale, &q.Dispatched, &q.Running,
		&q.OldestWaitSeconds, &q.OldestDispatchSeconds, &q.ObservedAt,
	)
	if err != nil {
		return OpsQueue{}, err
	}
	if q.OldestWaitSeconds < 0 {
		q.OldestWaitSeconds = 0
	}
	if q.OldestDispatchSeconds < 0 {
		q.OldestDispatchSeconds = 0
	}
	if q.Queued > 0 {
		var t OpsQueueTask
		err := p.pool.QueryRow(ctx, `
SELECT atq.id::text, atq.agent_id::text,
       COALESCE(a.name, ''), COALESCE(w.id::text, ''), COALESCE(w.name, ''),
       COALESCE(i.title, ''), atq.created_at
FROM agent_task_queue atq
LEFT JOIN agent a ON a.id = atq.agent_id
LEFT JOIN workspace w ON w.id = a.workspace_id
LEFT JOIN issue i ON i.id = atq.issue_id
WHERE atq.status = 'queued'
ORDER BY atq.created_at ASC, atq.id ASC
LIMIT 1`).Scan(
			&t.ID, &t.AgentID, &t.AgentName, &t.WorkspaceID, &t.WorkspaceName, &t.IssueTitle, &t.CreatedAt,
		)
		if err == nil {
			q.OldestTask = &t
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return OpsQueue{}, fmt.Errorf("ops queue oldest task: %w", err)
		}
	}
	return q, nil
}

// opsFreshness 逐个数据源取高水位，互不影响。
func (p *Postgres) opsFreshness(ctx context.Context, now time.Time) []OpsFreshness {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return []OpsFreshness{
		p.usageFreshness(ctx, now),
		p.runFreshness(ctx, now),
		p.runtimeFreshness(ctx, now),
	}
}

// usageFreshness 取用量小时桶的水位与汇总任务状态。
// 老库没有小时桶时退回原始明细，只报「最近一条用量」，不冒充汇总水位。
func (p *Postgres) usageFreshness(ctx context.Context, now time.Time) OpsFreshness {
	item := OpsFreshness{
		Key:    "usage",
		Label:  "用量汇总",
		Feeds:  "用量 / 错误 / 总览",
		Source: "task_usage_hourly",
		Kind:   OpsKindCollected,
	}
	var lastRun *time.Time
	var lastErr *string
	err := p.pool.QueryRow(ctx, `
SELECT (SELECT MAX(bucket_hour) FROM task_usage_hourly),
       s.last_run_finished_at,
       s.last_error
FROM task_usage_hourly_rollup_state s
WHERE s.id = 1`).Scan(&item.Watermark, &lastRun, &lastErr)
	if err != nil {
		if !isMissingRelationOrColumn(err) {
			return unknownFreshness(item, "读取用量汇总状态失败，请检查数据连接", "")
		}
		return p.usageFreshnessFallback(ctx, now, item)
	}
	if lastRun != nil {
		item.Collected = lastRun
	}
	if lastErr != nil {
		item.Error = trimDiagnostic(*lastErr)
	}
	var lastRunAt time.Time
	if item.Collected != nil {
		lastRunAt = *item.Collected
	}
	item.Status = CollectStatus(lastRunAt, item.Error, now)
	item.LagSeconds = lagSeconds(now, derefTime(item.Watermark))
	item.Detail = usageDetail(item, lastRunAt, now)
	return item
}

// usageFreshnessFallback 用于还没有小时汇总表的老版本：只报原始明细的最近一条。
func (p *Postgres) usageFreshnessFallback(ctx context.Context, now time.Time, item OpsFreshness) OpsFreshness {
	item.Source = "task_usage"
	item.Kind = OpsKindDirect
	var at *time.Time
	if err := p.pool.QueryRow(ctx, `SELECT MAX(created_at) FROM task_usage`).Scan(&at); err != nil {
		return unknownFreshness(item, "读不到用量明细，请检查数据连接", "")
	}
	item.Watermark = at
	item.LagSeconds = lagSeconds(now, derefTime(at))
	if at == nil {
		item.Status = OpsStatusUnknown
		item.Detail = "还没有上报过用量，用量页暂时是空的"
		return item
	}
	item.Status = OpsStatusOK
	item.Detail = "当前版本暂未提供汇总数据，这里显示最近一条用量上报时间"
	return item
}

// runFreshness 取运行记录的最近完成时间，它决定错误页能看到的最后一条运行。
func (p *Postgres) runFreshness(ctx context.Context, now time.Time) OpsFreshness {
	item := OpsFreshness{
		Key:    "runs",
		Label:  "运行记录",
		Feeds:  "错误 / 运行时 / 用量",
		Source: "agent_task_queue",
		Kind:   OpsKindDirect,
	}
	var at *time.Time
	err := p.pool.QueryRow(ctx, `
SELECT MAX(completed_at)
FROM agent_task_queue
WHERE status IN ('completed', 'failed', 'cancelled')
  AND completed_at IS NOT NULL`).Scan(&at)
	if err != nil {
		return unknownFreshness(item, "读不到运行记录，请检查数据连接", "")
	}
	return directFreshness(item, at, now, "最近一条记录在")
}

// runtimeFreshness 取运行时心跳的最近时间，它决定运行时页看到的在线状态。
func (p *Postgres) runtimeFreshness(ctx context.Context, now time.Time) OpsFreshness {
	item := OpsFreshness{
		Key:    "runtimes",
		Label:  "运行时心跳",
		Feeds:  "运行时 / 智能体",
		Source: "agent_runtime",
		Kind:   OpsKindDirect,
	}
	var at *time.Time
	if err := p.pool.QueryRow(ctx, `SELECT MAX(last_seen_at) FROM agent_runtime`).Scan(&at); err != nil {
		return unknownFreshness(item, "读不到运行时状态，请检查数据连接", "")
	}
	return directFreshness(item, at, now, "最近一条记录在")
}

// directFreshness 给直写表用：有记录就是有数据，但不把「最近没有新记录」判成故障——
// 系统安静时没有新记录是正常的，把它标红只会制造假警报。
func directFreshness(item OpsFreshness, at *time.Time, now time.Time, prefix string) OpsFreshness {
	item.Watermark = at
	item.LagSeconds = lagSeconds(now, derefTime(at))
	if at == nil {
		item.Status = OpsStatusUnknown
		item.Detail = "还没有任何记录"
		return item
	}
	item.Status = OpsStatusOK
	item.Detail = prefix + humanAgo(now.Sub(*at)) + "前；没有新记录不代表采集故障"
	return item
}

func unknownFreshness(item OpsFreshness, detail, errText string) OpsFreshness {
	item.Status = OpsStatusUnknown
	item.Detail = detail
	item.Error = errText
	return item
}

func usageDetail(item OpsFreshness, lastRun time.Time, now time.Time) string {
	parts := make([]string, 0, 2)
	if !lastRun.IsZero() {
		parts = append(parts, "最近一次成功采集在"+humanAgo(now.Sub(lastRun))+"前")
	}
	if item.Watermark != nil && !item.Watermark.IsZero() {
		parts = append(parts, "最新用量数据在"+item.Watermark.In(shanghaiLoc()).Format("01-02 15:04"))
	} else {
		parts = append(parts, "还没有任何用量数据")
	}
	if item.Status == OpsStatusBad && strings.TrimSpace(item.Error) != "" {
		parts = append(parts, "采集任务报错，用量页会停在旧数据")
	}
	if item.Status == OpsStatusBad && strings.TrimSpace(item.Error) == "" {
		parts = append(parts, "采集任务超过"+humanDuration(CollectBadAfter)+"没有跑完，用量页会停在旧数据")
	}
	if item.Status == OpsStatusWarn {
		parts = append(parts, "采集比平时的 5 分钟节奏慢，请关注")
	}
	return strings.Join(parts, "；")
}

// humanAgo 把时长写成业务语言；超过一天给天，其余给分钟或小时。
// 只给时长本身，调用方按语境补「前」。
func humanAgo(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return "不到 1 分钟"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%.1f 小时", d.Hours())
	default:
		return fmt.Sprintf("%d 天", int(d.Hours()/24))
	}
}

func humanDuration(d time.Duration) string {
	if d < time.Hour {
		return fmt.Sprintf("%d 分钟", int(d.Minutes()))
	}
	return fmt.Sprintf("%.0f 小时", d.Hours())
}

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

// trimDiagnostic 压缩采集错误：去掉换行与多余空白，最多留 300 字符。
func trimDiagnostic(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) <= 300 {
		return s
	}
	return string([]rune(s)[:300]) + "…"
}

// Monitor 是运行监控页的运行质量趋势：每日运行量、失败数与耗时分位，外加整窗汇总。
// 只数完成 + 失败的运行；取消不是错误，既不进运行数也不进失败率分母。
func (p *Postgres) Monitor(ctx context.Context, days int) (RunMonitor, error) {
	days = usage.ClampDays(days)
	since := cutoff(days)
	out := RunMonitor{ActiveWindowDays: days, GeneratedAt: time.Now().UTC()}

	rows, err := p.pool.Query(ctx, `
SELECT to_char((atq.completed_at AT TIME ZONE 'Asia/Shanghai')::date, 'YYYY-MM-DD'),
       COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint,
       COALESCE(percentile_cont(0.5) WITHIN GROUP (
         ORDER BY EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at))), 0)::float8,
       COALESCE(percentile_cont(0.95) WITHIN GROUP (
         ORDER BY EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at))), 0)::float8
FROM agent_task_queue atq
WHERE atq.status IN ('completed', 'failed')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
GROUP BY 1
ORDER BY 1
`, since)
	if err != nil {
		return RunMonitor{}, fmt.Errorf("monitor daily: %w", err)
	}
	defer rows.Close()
	byDate := make(map[string]MonitorDay, days)
	for rows.Next() {
		var d MonitorDay
		if err := rows.Scan(&d.Date, &d.Runs, &d.Failed, &d.P50Seconds, &d.P95Seconds); err != nil {
			return RunMonitor{}, err
		}
		byDate[d.Date] = d
	}
	if err := rows.Err(); err != nil {
		return RunMonitor{}, err
	}

	if err := p.pool.QueryRow(ctx, `
SELECT COUNT(*)::bigint,
       COUNT(*) FILTER (WHERE atq.status = 'failed')::bigint,
       COUNT(DISTINCT atq.agent_id)::bigint,
       COUNT(DISTINCT a.workspace_id)::bigint,
       COALESCE(percentile_cont(0.5) WITHIN GROUP (
         ORDER BY EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at))), 0)::float8,
       COALESCE(percentile_cont(0.95) WITHIN GROUP (
         ORDER BY EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at))), 0)::float8,
       COALESCE(AVG(EXTRACT(EPOCH FROM (atq.completed_at - atq.started_at))), 0)::float8
FROM agent_task_queue atq
JOIN agent a ON a.id = atq.agent_id
WHERE atq.status IN ('completed', 'failed')
  AND atq.started_at IS NOT NULL
  AND atq.completed_at IS NOT NULL
  AND atq.completed_at >= $1::timestamptz
`, since).Scan(
		&out.Totals.Runs, &out.Totals.Failed, &out.Totals.Agents, &out.Totals.Workspaces,
		&out.Totals.P50Seconds, &out.Totals.P95Seconds, &out.Totals.AvgSeconds,
	); err != nil {
		return RunMonitor{}, fmt.Errorf("monitor totals: %w", err)
	}

	// 补齐没有运行的自然日：图上断档会让人误以为当天漏采。
	loc := shanghaiLoc()
	first := since.In(loc)
	day := time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, loc)
	now := time.Now().In(loc)
	last := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	for ; !day.After(last); day = day.AddDate(0, 0, 1) {
		key := day.Format("2006-01-02")
		if row, ok := byDate[key]; ok {
			out.Daily = append(out.Daily, row)
		} else {
			out.Daily = append(out.Daily, MonitorDay{Date: key})
		}
	}
	return out, nil
}

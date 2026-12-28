package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mryysh/multica-control-plane/internal/store"
)

// 运行监控视图：实例能不能用、任务排不排得上、数据是不是新鲜。
// 全部只读，不提供重试、取消、升级这类写操作；异常只给说明和处理入口。
//
// 数据分工：
//   - 实例健康来自对 Multica /health 与 /readyz 的探测，Prometheus 指标不参与；
//   - 队列压力与数据新鲜度来自 Multica 只读库；
//   - 失败运行与运行时分布由页面复用 /api/errors、/api/runtimes，不在这里重算。

const (
	// opsProbeTimeout 是单个探活请求的上限；上游黑洞时不能把整页拖住。
	opsProbeTimeout = 3 * time.Second
	// opsTotalTimeout 是整页上限：两个探活加两次库查询都要在这之内给出结果。
	opsTotalTimeout = 6 * time.Second
)

type opsCheck struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type opsInstance struct {
	Name    string `json:"name"`
	Role    string `json:"role"`
	Status  string `json:"status"`
	Summary string `json:"summary"`
	// CheckedAt 是这次探测的时间，不是数据时间。
	CheckedAt time.Time  `json:"checked_at"`
	LatencyMs int64      `json:"latency_ms"`
	Checks    []opsCheck `json:"checks"`
}

type opsInstances struct {
	Status string        `json:"status"`
	Items  []opsInstance `json:"items"`
}

type opsQueueView struct {
	Status                string              `json:"status"`
	Summary               string              `json:"summary"`
	Hint                  string              `json:"hint"`
	Queued                int64               `json:"queued"`
	Stale                 int64               `json:"stale"`
	Dispatched            int64               `json:"dispatched"`
	Running               int64               `json:"running"`
	OldestWaitSeconds     int64               `json:"oldest_wait_seconds"`
	OldestDispatchSeconds int64               `json:"oldest_dispatch_seconds"`
	ObservedAt            time.Time           `json:"observed_at"`
	OldestTask            *store.OpsQueueTask `json:"oldest_task,omitempty"`
}

type opsFreshnessView struct {
	Status  string               `json:"status"`
	Summary string               `json:"summary"`
	Items   []store.OpsFreshness `json:"items"`
}

type opsView struct {
	GeneratedAt    time.Time               `json:"generated_at"`
	Instances      opsInstances            `json:"instances"`
	Queue          opsQueueView            `json:"queue"`
	Freshness      opsFreshnessView        `json:"freshness"`
	Consistency    store.OpsConsistency    `json:"consistency"`
	CrossDimension store.OpsCrossDimension `json:"cross_dimension"`
}

// ops 汇总一次运维快照。库查询与上游探测互不依赖，并发跑，谁慢等谁到上限。
func (s *Server) ops(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), opsTotalTimeout)
	defer cancel()

	var (
		snap      store.OpsSnapshot
		snapErr   error
		instances []opsInstance
	)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		snap, snapErr = s.Store.Ops(ctx)
	}()
	go func() {
		defer wg.Done()
		instances = s.probeInstances(ctx)
	}()
	wg.Wait()

	if snapErr != nil {
		s.logger().Error("ops snapshot failed", "component", "ops", "err", snapErr)
	}
	cross := snap.CrossDimension
	if snapErr != nil {
		cross = store.OpsCrossDimension{
			Hours: 720, Status: store.OpsStatusUnknown,
			Detail: "暂时无法读取用量明细，请稍后重试。", Dimensions: []store.OpsDimensionCheck{},
		}
	}
	writeJSON(w, http.StatusOK, opsView{
		GeneratedAt:    time.Now().UTC(),
		Instances:      opsInstances{Status: worstStatus(instanceStatuses(instances)...), Items: instances},
		Queue:          buildQueueView(snap.Queue, snapErr),
		Freshness:      buildFreshnessView(snap.Freshness, snapErr),
		Consistency:    snap.Consistency,
		CrossDimension: cross,
	})
}

// ── 实例健康 ──────────────────────────────────────────────

func (s *Server) probeInstances(ctx context.Context) []opsInstance {
	out := []opsInstance{s.dashboardInstance(ctx)}
	if s.MulticaAPIURL == "" {
		out = append(out, opsInstance{
			Name:      "Multica 主服务",
			Role:      "multica",
			Status:    store.OpsStatusUnknown,
			Summary:   "尚未配置 MULTICA_API_URL，无法检测主服务；下方队列与数据更新情况仍可查看。",
			CheckedAt: time.Now().UTC(),
			Checks: []opsCheck{{
				Key: "config", Label: "检测配置", Status: store.OpsStatusUnknown,
				Detail: "需要部署维护人配置管理服务地址与凭证",
			}},
		})
		return out
	}
	out = append(out, s.probeMultica(ctx))
	return out
}

// probeMultica 探测主服务：/health 看进程，/readyz 看数据库与迁移。
// 进程都不通时不再打就绪，省一次注定失败的等待。
func (s *Server) probeMultica(ctx context.Context) opsInstance {
	item := opsInstance{Name: "Multica 主服务", Role: "multica", CheckedAt: time.Now().UTC()}
	probeCtx, cancel := context.WithTimeout(ctx, opsProbeTimeout)
	defer cancel()

	start := time.Now()
	status, body, err := s.probeMulticaEndpoint(probeCtx, "/health")
	item.LatencyMs = time.Since(start).Milliseconds()

	live := opsCheck{Key: "live", Label: "进程存活", Status: store.OpsStatusOK}
	liveReachable := err == nil && status == http.StatusOK
	liveOK := false
	switch {
	case err != nil:
		live.Status = store.OpsStatusBad
		live.Detail = "连不上主服务（网络不通或超时）"
	case status != http.StatusOK:
		live.Status = store.OpsStatusBad
		live.Detail = fmt.Sprintf("主服务存活检查返回 HTTP %d", status)
	default:
		var resp struct {
			Status    string `json:"status"`
			Commit    string `json:"commit"`
			StartedAt string `json:"started_at"`
		}
		if json.Unmarshal(body, &resp) != nil || resp.Status == "" {
			live.Status = store.OpsStatusUnknown
			live.Detail = "存活检查返回的内容无法识别"
		} else {
			liveOK = true
			live.Detail = liveDetail(resp.Commit, resp.StartedAt)
		}
	}
	item.Checks = append(item.Checks, live)

	ready := opsCheck{Key: "ready", Label: "就绪", Status: store.OpsStatusOK}
	if !liveOK {
		ready.Status = store.OpsStatusUnknown
		if liveReachable {
			ready.Detail = "存活检查结果无法识别，未做就绪检查"
		} else {
			ready.Detail = "进程不通，未做就绪检查"
		}
	} else {
		status, body, err = s.probeMulticaEndpoint(probeCtx, "/readyz")
		switch {
		case err != nil:
			ready.Status = store.OpsStatusUnknown
			ready.Detail = "就绪检查超时或连不上"
		case status == http.StatusOK:
			ready.Detail = readyDetail(body)
		default:
			ready.Status = store.OpsStatusBad
			ready.Detail = readyDetail(body)
		}
	}
	item.Checks = append(item.Checks, ready)
	item.Status = worstStatus(live.Status, ready.Status)
	item.Summary = instanceSummary(item.Status, live.Status, ready.Status)
	return item
}

// dashboardInstance 是看板自己的健康状况：它能否读到两个库，决定页面上有没有数据。
func (s *Server) dashboardInstance(ctx context.Context) opsInstance {
	item := opsInstance{Name: "本看板", Role: "dashboard", CheckedAt: time.Now().UTC()}
	checks := make([]opsCheck, 0, 2)

	multica := opsCheck{Key: "multica_db", Label: "Multica 数据源", Status: store.OpsStatusOK, Detail: "连接正常"}
	if err := s.Store.Ping(ctx); err != nil {
		multica.Status = store.OpsStatusBad
		multica.Detail = "连接失败，统计页读不到数据"
	}
	checks = append(checks, multica)

	app := opsCheck{Key: "dashboard_db", Label: "看板数据源", Status: store.OpsStatusOK, Detail: "连接正常"}
	if s.App == nil {
		app.Status = store.OpsStatusUnknown
		app.Detail = "没有配置看板数据源，登录会话与审计不可用"
	} else if err := s.App.Ping(ctx); err != nil {
		app.Status = store.OpsStatusBad
		app.Detail = "连接失败，登录会话与审计不可用"
	}
	checks = append(checks, app)

	item.Checks = checks
	item.Status = worstStatus(multica.Status, app.Status)
	switch item.Status {
	case store.OpsStatusOK:
		item.Summary = "看板与 Multica 服务连接正常。"
	case store.OpsStatusBad:
		item.Summary = "看板数据服务连接异常，页面可能出现空白或无法登录。"
	default:
		item.Summary = "看板有部分依赖没有配置，相关页面会给出部署提示。"
	}
	return item
}

func liveDetail(commit, startedAt string) string {
	parts := make([]string, 0, 2)
	if c := strings.TrimSpace(commit); c != "" {
		if len(c) > 8 {
			c = c[:8]
		}
		parts = append(parts, "提交 "+c)
	}
	if started, err := time.Parse(time.RFC3339, strings.TrimSpace(startedAt)); err == nil {
		parts = append(parts, "已运行 "+humanSpan(time.Since(started)))
	}
	if len(parts) == 0 {
		return "进程存活"
	}
	return strings.Join(parts, " · ")
}

// readyDetail 把就绪响应折成一句人话；解析不了就给通用说明，不回显原始 JSON。
func readyDetail(body []byte) string {
	var resp struct {
		Checks struct {
			DB         string `json:"db"`
			Migrations string `json:"migrations"`
		} `json:"checks"`
	}
	if json.Unmarshal(body, &resp) != nil {
		return "就绪检查没有通过"
	}
	var failed []string
	if resp.Checks.DB != "" && resp.Checks.DB != "ok" {
		failed = append(failed, "数据服务")
	}
	if resp.Checks.Migrations != "" && resp.Checks.Migrations != "ok" {
		failed = append(failed, "迁移")
	}
	if len(failed) == 0 {
		return "数据服务与版本检查通过"
	}
	return strings.Join(failed, "与") + "检查没有通过"
}

func instanceSummary(status, live, ready string) string {
	switch {
	case status == store.OpsStatusOK:
		return "进程存活、就绪检查通过，统计与任务请求可以正常处理。"
	case live == store.OpsStatusBad:
		return "连不上主服务，看板上的统计会停在最后一次成功查询。"
	case ready == store.OpsStatusBad:
		return "进程还在，但就绪检查没有通过，数据查询可能失败。"
	default:
		return "健康状态无法完全确认，请展开检查项查看细节。"
	}
}

func instanceStatuses(items []opsInstance) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Status)
	}
	return out
}

// ── 队列压力 ──────────────────────────────────────────────

func buildQueueView(q store.OpsQueue, err error) opsQueueView {
	if err != nil {
		return opsQueueView{
			Status:  store.OpsStatusUnknown,
			Summary: "队列状态暂时读不到，这里显示的不是实时情况。",
			Hint:    "检查看板到 Multica 只读库的连接；恢复后刷新本页。",
		}
	}
	wait := time.Duration(q.OldestWaitSeconds) * time.Second
	dispatchWait := time.Duration(q.OldestDispatchSeconds) * time.Second
	status := store.QueueStatus(wait)
	if q.Dispatched > 0 {
		status = worstStatus(status, store.QueueStatus(dispatchWait))
	}
	v := opsQueueView{
		Status:                status,
		Queued:                q.Queued,
		Stale:                 q.Stale,
		Dispatched:            q.Dispatched,
		Running:               q.Running,
		OldestWaitSeconds:     q.OldestWaitSeconds,
		OldestDispatchSeconds: q.OldestDispatchSeconds,
		ObservedAt:            q.ObservedAt,
		OldestTask:            q.OldestTask,
	}
	// 队列慢要分清两件事：新任务在排队等运行时（当前拥堵），还是老任务一直没被领取（滞留）。
	// 后者不是「没有可用运行时」一句话能解释的——同页的运行时状态可能显示几百台在线，
	// 这时直接指出滞留任务属于哪个智能体 / 工作区，比猜测原因更有用。
	stale := q.Stale
	if stale > q.Queued {
		stale = q.Queued
	}
	switch status {
	case store.OpsStatusOK:
		if q.Queued == 0 {
			v.Summary = "没有任务在排队，运行中的任务由在线运行时正常领取。"
		} else {
			v.Summary = fmt.Sprintf("有 %d 个任务在排队，最久的等了 %s，在正常范围内。", q.Queued, humanSpan(wait))
		}
	case store.OpsStatusWarn:
		if q.Queued > 0 && wait >= store.QueueWatchAfter {
			v.Summary = fmt.Sprintf("有 %d 个任务在排队，最久的等了 %s，比平时慢。", q.Queued, humanSpan(wait))
			// 不引导到别的页面：同一页下方的运行时状态卡已经给了在线台数。
			v.Hint = "在线运行时可能不够用；持续变长时检查是否有机器离线。"
		} else {
			v.Summary = fmt.Sprintf("有 %d 个任务已派发但最久 %s 没有开始执行。", q.Dispatched, humanSpan(dispatchWait))
			v.Hint = "运行时已领取任务但尚未开始，检查对应运行时是否卡住或离线。"
		}
	default:
		switch {
		case stale > 0 && wait >= store.QueueBadAfter:
			fresh := q.Queued - stale
			if fresh > 0 {
				v.Summary = fmt.Sprintf("有 %d 个任务排队超过 15 分钟仍未执行（最久已等待 %s），另外 %d 个任务在正常排队。", stale, humanSpan(wait), fresh)
			} else {
				v.Summary = fmt.Sprintf("当前没有新任务排队；有 %d 个任务排队超过 15 分钟仍未执行，最久的已等待 %s。", stale, humanSpan(wait))
			}
			v.Hint = queueStaleHint(q.OldestTask)
		case q.Dispatched > 0 && dispatchWait >= store.QueueBadAfter:
			v.Summary = fmt.Sprintf("有 %d 个任务已派发但最久 %s 仍未开始执行。", q.Dispatched, humanSpan(dispatchWait))
			v.Hint = "运行时已领取任务但尚未开始，检查对应运行时是否卡住或离线。"
		default:
			v.Summary = fmt.Sprintf("排队最久的任务已经等了 %s，通常说明没有可用的运行时在领任务。", humanSpan(wait))
			v.Hint = "有机器恢复在线后，排队任务会自动被领走。"
		}
	}
	// 已派发但等待变长时补一句；bad 分支里已经单独说明过就不再重复。
	if status != store.OpsStatusBad && q.Dispatched > 0 && dispatchWait >= store.QueueWatchAfter {
		v.Summary += fmt.Sprintf(" 另有 %d 个任务已派发但最久 %s 没有开始。", q.Dispatched, humanSpan(dispatchWait))
	}
	return v
}

// queueStaleHint 给滞留任务一句带上下文的说明：指出是哪个智能体 / 工作区的任务，
// 不假设滞留原因，是否因为运行时不够或任务已废弃交给管理员判断。
func queueStaleHint(task *store.OpsQueueTask) string {
	if task == nil {
		return "请检查对应智能体的运行时是否在线；若任务已不需要，可在 Multica 中取消。"
	}
	agent := task.AgentName
	if agent == "" {
		agent = "未知智能体"
	}
	where := ""
	if task.WorkspaceName != "" {
		where = "（工作区「" + task.WorkspaceName + "」）"
	}
	return fmt.Sprintf("等待最久的是智能体「%s」%s的任务；请检查该智能体对应的运行时是否在线；若任务已不需要，可在 Multica 中取消。", agent, where)
}

// ── 数据新鲜度 ─────────────────────────────────────────────

func buildFreshnessView(items []store.OpsFreshness, err error) opsFreshnessView {
	if err != nil {
		return opsFreshnessView{
			Status:  store.OpsStatusUnknown,
			Summary: "数据源状态暂时读不到，无法判断数据是不是最新的。",
			Items:   []store.OpsFreshness{},
		}
	}
	if len(items) == 0 {
		return opsFreshnessView{
			Status:  store.OpsStatusUnknown,
			Summary: "没有可用的数据源状态，无法判断数据是否最新。",
			Items:   []store.OpsFreshness{},
		}
	}
	statuses := make([]string, 0, len(items))
	for _, it := range items {
		statuses = append(statuses, it.Status)
	}
	status := worstStatus(statuses...)
	bad, unknown := 0, 0
	for _, it := range items {
		switch it.Status {
		case store.OpsStatusBad:
			bad++
		case store.OpsStatusUnknown:
			unknown++
		}
	}
	summary := "各数据源都在正常更新，页头显示的数据与源数据一致。"
	switch status {
	case store.OpsStatusBad:
		summary = fmt.Sprintf("%d 个数据源更新异常，相关页面的数字会停在旧数据。", bad)
	case store.OpsStatusWarn:
		summary = "数据更新比平时慢，可能还没落下最新的记录。"
	case store.OpsStatusUnknown:
		summary = fmt.Sprintf("%d 个数据源读不到状态，无法确认数据是否最新。", unknown)
	}
	return opsFreshnessView{Status: status, Summary: summary, Items: items}
}

// worstStatus 取最严重的一档：bad > warn > unknown > ok。
func worstStatus(statuses ...string) string {
	rank := map[string]int{
		store.OpsStatusOK:      0,
		store.OpsStatusUnknown: 1,
		store.OpsStatusWarn:    2,
		store.OpsStatusBad:     3,
	}
	worst, worstRank := store.OpsStatusOK, -1
	for _, s := range statuses {
		if r, ok := rank[s]; ok && r > worstRank {
			worst, worstRank = s, r
		}
	}
	return worst
}

// humanSpan 把时长写成运维看得懂的粒度：秒级给秒，分钟级给分钟，超过一天给天。
func humanSpan(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%.0f 秒", d.Seconds())
	case d < time.Hour:
		return fmt.Sprintf("%.0f 分钟", d.Minutes())
	case d < 24*time.Hour:
		return fmt.Sprintf("%.1f 小时", d.Hours())
	default:
		return fmt.Sprintf("%.0f 天", d.Hours()/24)
	}
}

func (s *Server) probeMulticaEndpoint(ctx context.Context, path string) (int, []byte, error) {
	base := strings.TrimRight(s.MulticaAPIURL, "/")
	if base == "" {
		return 0, nil, fmt.Errorf("MULTICA_API_URL not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return 0, nil, err
	}
	client := &http.Client{Timeout: opsProbeTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, body, nil
}

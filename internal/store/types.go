package store

import (
	"strings"
	"time"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

type CountPair struct {
	Total  int64 `json:"total"`
	Active int64 `json:"active"`
}

// IssueTotals 是「任务」（Multica 的 issue）的三个数：存量总数、
// 窗口内新建、窗口内办结。任务与 Agent 运行是两件事：一张任务可以被跑多次。
type IssueTotals struct {
	Total   int64 `json:"total"`
	Created int64 `json:"created"`
	Done    int64 `json:"done"`
	// 每日新建数：存量没有时间维度，只有新建的量能画趋势线。
	Daily []IssueDay `json:"daily,omitempty"`
}

// IssueDay 是某一天新建的任务数，日期为本地时区（Asia/Shanghai）的 YYYY-MM-DD。
type IssueDay struct {
	Date    string `json:"date"`
	Created int64  `json:"created"`
}

type UsageTotals struct {
	InputTokens       int64                 `json:"input_tokens"`
	OutputTokens      int64                 `json:"output_tokens"`
	CacheReadTokens   int64                 `json:"cache_read_tokens"`
	CacheWriteTokens  int64                 `json:"cache_write_tokens"`
	TotalTokens       int64                 `json:"total_tokens"`
	CostUSD           float64               `json:"cost_usd"`
	CacheSavingsUSD   float64               `json:"cache_savings_usd"`
	CostTicks         int64                 `json:"cost_usd_ticks"`
	UncostedTokens    int64                 `json:"uncosted_tokens"`
	UnmappedModels    []usage.UnmappedModel `json:"unmapped_models,omitempty"`
	TasksWithoutUsage int64                 `json:"tasks_without_usage"`
	Tasks             int64                 `json:"tasks"`
	CancelledTasks    int64                 `json:"cancelled_tasks"`
	RunSeconds        int64                 `json:"run_seconds"`
	FailedTasks       int64                 `json:"failed_tasks"`
	PriceHits         []usage.RateMatch     `json:"-"`
	// ModelPriceStates 按分组名给出价格状态（priced / free / unpriced）；
	// 与 PriceHits 一样不进 totals 的 JSON，由报表层搬到 UsageReport。
	ModelPriceStates map[string]string `json:"-"`
}

type DailyUsage struct {
	Date              string  `json:"date"`
	InputTokens       int64   `json:"input_tokens"`
	OutputTokens      int64   `json:"output_tokens"`
	CacheReadTokens   int64   `json:"cache_read_tokens"`
	CacheWriteTokens  int64   `json:"cache_write_tokens"`
	TotalTokens       int64   `json:"total_tokens"`
	CostUSD           float64 `json:"cost_usd"`
	CostInputUSD      float64 `json:"cost_input_usd"`
	CostOutputUSD     float64 `json:"cost_output_usd"`
	CostCacheReadUSD  float64 `json:"cost_cache_read_usd"`
	CostCacheWriteUSD float64 `json:"cost_cache_write_usd"`
	CacheSavingsUSD   float64 `json:"cache_savings_usd"`
	Tasks             int64   `json:"tasks"`
	CancelledTasks    int64   `json:"cancelled_tasks"`
	RunSeconds        int64   `json:"run_seconds"`
	FailedTasks       int64   `json:"failed_tasks"`
	UncostedTokens    int64   `json:"uncosted_tokens,omitempty"`
}

// DailyModelUsage 是某一自然日、某一个模型的用量，对应 Multica 运行时「每日明细」。
type DailyModelUsage struct {
	Date             string  `json:"date"`
	Model            string  `json:"model"`
	InputTokens      int64   `json:"input_tokens"`
	OutputTokens     int64   `json:"output_tokens"`
	CacheReadTokens  int64   `json:"cache_read_tokens"`
	CacheWriteTokens int64   `json:"cache_write_tokens"`
	TotalTokens      int64   `json:"total_tokens"`
	CostUSD          float64 `json:"cost_usd"`
}

type NamedUsage struct {
	ID             string  `json:"id,omitempty"`
	Name           string  `json:"name"`
	Workspace      string  `json:"workspace,omitempty"`
	TotalTokens    int64   `json:"total_tokens"`
	CostUSD        float64 `json:"cost_usd"`
	Tasks          int64   `json:"tasks"`
	CancelledTasks int64   `json:"cancelled_tasks"`
	RunSeconds     int64   `json:"run_seconds"`
	FailedTasks    int64   `json:"failed_tasks"`
	// TasksWithoutUsage 是这一行里已结束、但没有 task_usage 记录的运行数。
	// 大于 0 时该行的 Token / 费用只会更多（前端在数值前加 ≥）。
	TasksWithoutUsage int64 `json:"tasks_without_usage"`
}

// Overview 只有资源存量；用量统计走 /api/usage，避免同一份序列算两遍。
type Overview struct {
	ActiveWindowDays int       `json:"active_window_days"`
	Workspaces       CountPair `json:"workspaces"`
	Projects         CountPair `json:"projects"`
	Agents           CountPair `json:"agents"`
	Members          CountPair `json:"members"`
	// Progress 是全部工作区的任务进度合计，口径与项目页一致：
	// scope = 总数 - 已取消，percent = 已完成 / scope。
	Progress IssueProgress `json:"progress"`
}

// IssueProgress 是跨项目 / 跨工作区的任务进度合计，不含已完成的时间维度。
type IssueProgress struct {
	Scope     int64 `json:"scope"`
	Completed int64 `json:"completed"`
	Started   int64 `json:"started"`
	Unstarted int64 `json:"unstarted"`
	Cancelled int64 `json:"cancelled"`
	Percent   int64 `json:"percent"`
}

type WorkspaceRow struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Slug         string     `json:"slug"`
	CreatedAt    time.Time  `json:"created_at"`
	ProjectCount int64      `json:"project_count"`
	AgentCount   int64      `json:"agent_count"`
	MemberCount  int64      `json:"member_count"`
	IssueCount   int64      `json:"issue_count"`
	RecentIssues int64      `json:"recent_issues"`
	RecentRuns   int64      `json:"recent_runs"`
	LastTaskAt   *time.Time `json:"last_task_at"`
	Active       bool       `json:"active"`
}

type ProjectRow struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	WorkspaceID string `json:"workspace_id"`
	Workspace   string `json:"workspace"`
	IssueCount  int64  `json:"issue_count"`
	// Scope 是完成度分母（总数 - 已取消），Completed / Percent 与 multica 官方 project.progress 同口径。
	Scope     int64     `json:"scope"`
	Completed int64     `json:"completed"`
	Percent   int64     `json:"percent"`
	StartDate string    `json:"start_date"`
	DueDate   string    `json:"due_date"`
	UpdatedAt time.Time `json:"updated_at"`
	Active    bool      `json:"active"`
}

type AgentRow struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// DiyName 是去掉所有者前缀后的显示名（来自可选扩展列，上游不存在时为空）。
	DiyName           string     `json:"diy_name,omitempty"`
	OwnerName         string     `json:"owner_name,omitempty"`
	OwnerOAAccount    string     `json:"owner_oa_account,omitempty"`
	WorkspaceID       string     `json:"workspace_id"`
	Workspace         string     `json:"workspace"`
	Model             string     `json:"model,omitempty"`
	TemplateName      string     `json:"template_name,omitempty"`
	RuntimeName       string     `json:"runtime_name"`
	RuntimeProvider   string     `json:"runtime_provider"`
	RuntimeMode       string     `json:"runtime_mode"`
	RuntimeStatus     string     `json:"runtime_status"`
	LastSeenAt        *time.Time `json:"last_seen_at"`
	LastRunAt         *time.Time `json:"last_run_at"`
	Tasks             int64      `json:"tasks"`
	CompletedTasks    int64      `json:"completed_tasks"`
	FailedTasks       int64      `json:"failed_tasks"`
	CancelledTasks    int64      `json:"cancelled_tasks"`
	TasksWithoutUsage int64      `json:"tasks_without_usage"`
	RunSeconds        int64      `json:"run_seconds"`
	TotalTokens       int64      `json:"total_tokens"`
	CostUSD           float64    `json:"cost_usd"`
	Active            bool       `json:"active"`
	Labels            []string   `json:"labels"`
	Skills            []string   `json:"skills,omitempty"`
	MCPServers        []string   `json:"mcp_servers,omitempty"`
	Squads            []string   `json:"squads,omitempty"`
}

type MemberRoleCounts struct {
	Owner  int64 `json:"owner"`
	Admin  int64 `json:"admin"`
	Member int64 `json:"member"`
	// Guest 是上游 699 迁移放宽的第四档角色；缺这一档时 guest 成员会落到空角色，
	// 且三档之和不等于总数，席位审计会漏计。
	Guest int64 `json:"guest"`
}

type MemberRow struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	// ChineseName / OAAccount 来自可选的姓名拆分列；上游不存在时为空。
	ChineseName    string    `json:"chinese_name,omitempty"`
	OAAccount      string    `json:"oa_account,omitempty"`
	Role           string    `json:"role"`
	OwnerSeats     int64     `json:"owner_seats"`
	AdminSeats     int64     `json:"admin_seats"`
	MemberSeats    int64     `json:"member_seats"`
	WorkspaceCount int64     `json:"workspace_count"`
	WorkspaceNames []string  `json:"workspace_names"`
	IssueCreated   int64     `json:"issue_created"`
	IssueDone      int64     `json:"issue_done"`
	TaskCount      int64     `json:"task_count"`
	TaskFailed     int64     `json:"task_failed"`
	CostUSD        float64   `json:"cost_usd"`
	CreatedAt      time.Time `json:"created_at"`
	Active         bool      `json:"active"`
}

type MemberList struct {
	ActiveWindowDays int              `json:"active_window_days"`
	Total            int64            `json:"total"`
	Active           int64            `json:"active"`
	Roles            MemberRoleCounts `json:"roles"`
	IssueCreated     int64            `json:"issue_created"`
	IssueDone        int64            `json:"issue_done"`
	Tasks            int64            `json:"tasks"`
	TaskFailed       int64            `json:"task_failed"`
	CostUSD          float64          `json:"cost_usd"`
	Items            []MemberRow      `json:"items"`
}

// MemberBoard 是单个成员展开后的任务仪表盘。任务对应 Multica 的 issue。
type MemberBoard struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	Total      int64         `json:"total"`
	Done       int64         `json:"done"`
	Open       int64         `json:"open"`
	Overdue    int64         `json:"overdue"`
	DoneBy     MemberDoneBy  `json:"done_by"`
	ByStatus   []NamedCount  `json:"by_status"`
	ByPriority []NamedCount  `json:"by_priority"`
	ByAgent    []MemberAgent `json:"by_agent"`
	Daily      []MemberDay   `json:"daily"`
	DueSoon    []MemberIssue `json:"due_soon"`
}

// MemberDoneBy 是已办结任务的执行者拆分，按 assignee 归因。
// 只用来回答「这些了结的事是谁动的手」，不参与任务数合计。
type MemberDoneBy struct {
	Self       int64 `json:"self"`
	Other      int64 `json:"other"`
	Unassigned int64 `json:"unassigned"`
}

// MemberAgent 是成员展开里的一个智能体及其窗口内运行次数。
// Scope：owned 是名下且仅自己可调用；public 是 permission_mode=public_to，别人也能调用。
type MemberAgent struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int64  `json:"count"`
	Scope string `json:"scope"`
}

type MemberDay struct {
	Date    string `json:"date"`
	Created int64  `json:"created"`
	Done    int64  `json:"done"`
}

type MemberIssue struct {
	Title    string `json:"title"`
	Status   string `json:"status"`
	Priority string `json:"priority"`
	DueDate  string `json:"due_date"`
}

type UsageReport struct {
	ActiveWindowDays int                   `json:"active_window_days"`
	Totals           UsageTotals           `json:"totals"`
	Previous         *UsageTotals          `json:"previous,omitempty"`
	GeneratedAt      time.Time             `json:"generated_at"`
	Daily            []DailyUsage          `json:"daily"`
	DailyModels      []DailyModelUsage     `json:"daily_models"`
	ByWorkspace      []NamedUsage          `json:"by_workspace"`
	ByAgent          []NamedUsage          `json:"by_agent"`
	ByUser           []NamedUsage          `json:"by_user"`
	ByModel          []NamedUsage          `json:"by_model"`
	ByProvider       []NamedUsage          `json:"by_provider"`
	ByProject        []NamedUsage          `json:"by_project"`
	BySquad          []NamedUsage          `json:"by_squad"`
	SquadMembers     []SquadMemberUsage    `json:"squad_members"`
	ByRuntime        []NamedUsage          `json:"by_runtime"`
	ByTask           []TaskUsageRow        `json:"by_task"`
	Issues           IssueTotals           `json:"issues"`
	UnmappedModels   []usage.UnmappedModel `json:"unmapped_models,omitempty"`
	PriceHits        []usage.RateMatch     `json:"price_hits,omitempty"`
	// ModelPriceStates 的键与 by_model 的名称同一口径（usage.GroupingName）。
	ModelPriceStates  map[string]string `json:"model_price_states,omitempty"`
	TasksWithoutUsage int64             `json:"tasks_without_usage"`
	Runtime           RuntimeFleet      `json:"runtime"`
	DurationBuckets   []DurationBucket  `json:"duration_buckets"`
}

// RunMonitor 是「运维 > 实时监控」：窗口内运行量、失败率、耗时分位与活跃面。
// 只数完成 + 失败的运行（与错误页同一口径），主动取消不算。
type RunMonitor struct {
	ActiveWindowDays int           `json:"active_window_days"`
	GeneratedAt      time.Time     `json:"generated_at"`
	Totals           MonitorTotals `json:"totals"`
	Daily            []MonitorDay  `json:"daily"`
}

type MonitorTotals struct {
	Runs       int64   `json:"runs"`
	Failed     int64   `json:"failed"`
	Agents     int64   `json:"agents"`
	Workspaces int64   `json:"workspaces"`
	P50Seconds float64 `json:"p50_seconds"`
	P95Seconds float64 `json:"p95_seconds"`
	AvgSeconds float64 `json:"avg_seconds"`
}

// MonitorDay 是某一天的运行质量；分位只在当天内计算，不跨天合并。
type MonitorDay struct {
	Date       string  `json:"date"`
	Runs       int64   `json:"runs"`
	Failed     int64   `json:"failed"`
	P50Seconds float64 `json:"p50_seconds"`
	P95Seconds float64 `json:"p95_seconds"`
}

// ErrorReport 是「错误」页的数据：失败运行的量、时间分布、原因构成和影响面。
// 只数完成 + 失败的运行；主动取消不是错误，既不计失败也不进失败率分母。
// SquadMemberUsage 是某个小队下成员智能体的用量与运行合计，用于排行榜展开小队成员消耗构成。
type SquadMemberUsage struct {
	SquadID           string  `json:"squad_id"`
	AgentID           string  `json:"agent_id"`
	AgentName         string  `json:"agent_name"`
	Workspace         string  `json:"workspace,omitempty"`
	TotalTokens       int64   `json:"total_tokens"`
	CostUSD           float64 `json:"cost_usd"`
	RunSeconds        int64   `json:"run_seconds"`
	Tasks             int64   `json:"tasks"`
	FailedTasks       int64   `json:"failed_tasks"`
	CancelledTasks    int64   `json:"cancelled_tasks"`
	TasksWithoutUsage int64   `json:"tasks_without_usage"`
	IsLeader          bool    `json:"is_leader"`
}

type ErrorReport struct {
	ActiveWindowDays int                  `json:"active_window_days"`
	GeneratedAt      time.Time            `json:"generated_at"`
	Totals           FailureTotals        `json:"totals"`
	Daily            []FailureDay         `json:"daily"`
	Classes          []FailureClassCount  `json:"classes"`
	Reasons          []FailureReasonCount `json:"reasons"`
	ByAgent          []AgentFailureRow    `json:"by_agent"`
	BySquad          []SquadFailureRow    `json:"by_squad"`
}

// FailureTotals 的 Total 是完成 + 失败（不含取消），作为失败率的分母。
type FailureTotals struct {
	Failed int64 `json:"failed"`
	Total  int64 `json:"total"`
}

// FailureDay 是某个自然日的失败情况；Classes 是失败次数按展示分类的拆分。
type FailureDay struct {
	Date    string           `json:"date"`
	Failed  int64            `json:"failed"`
	Total   int64            `json:"total"`
	Classes map[string]int64 `json:"classes"`
}

// FailureClassCount 是失败原因分类的合计，Name 用 Multica 的七类代码。
type FailureClassCount struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

// FailureReasonCount 是原始 failure_reason 的合计，Class 是它落在哪一类。
type FailureReasonCount struct {
	Name  string `json:"name"`
	Class string `json:"class"`
	Count int64  `json:"count"`
}

// AgentFailureRow 是一个智能体的失败情况：Failed 是失败次数，Total 是完成 + 失败，
// Classes 是该智能体失败原因的分类拆分（用于排行榜里的分段条）。
type AgentFailureRow struct {
	AgentID   string           `json:"agent_id"`
	AgentName string           `json:"agent_name"`
	Workspace string           `json:"workspace"`
	Failed    int64            `json:"failed"`
	Total     int64            `json:"total"`
	Classes   map[string]int64 `json:"classes"`
}

// SquadFailureRow 是一个小队的失败情况；Failed / Total / Classes 与 AgentFailureRow 同口径。
type SquadFailureRow struct {
	SquadID   string           `json:"squad_id"`
	SquadName string           `json:"squad_name"`
	Workspace string           `json:"workspace"`
	Failed    int64            `json:"failed"`
	Total     int64            `json:"total"`
	Classes   map[string]int64 `json:"classes"`
}

// TaskUsageRow 是单条 task 的用量与运行摘要，用于「按任务」列表。
// Provider/Model 取该 task 花费最多的 (provider, model)；空表示该 task 没有 task_usage 记录。
type TaskUsageRow struct {
	TaskID           string    `json:"task_id"`
	AgentID          string    `json:"agent_id"`
	AgentName        string    `json:"agent_name"`
	Workspace        string    `json:"workspace"`
	ProjectID        string    `json:"project_id,omitempty"`
	Project          string    `json:"project,omitempty"`
	Provider         string    `json:"provider"`
	Model            string    `json:"model"`
	InputTokens      int64     `json:"input_tokens"`
	OutputTokens     int64     `json:"output_tokens"`
	CacheReadTokens  int64     `json:"cache_read_tokens"`
	CacheWriteTokens int64     `json:"cache_write_tokens"`
	TotalTokens      int64     `json:"total_tokens"`
	CostTicks        int64     `json:"cost_usd_ticks"`
	CostUSD          float64   `json:"cost_usd"`
	RunSeconds       int64     `json:"run_seconds"`
	Status           string    `json:"status"`
	Failed           bool      `json:"failed"`
	StartedAt        time.Time `json:"started_at"`
	CompletedAt      time.Time `json:"completed_at"`
}

// RuntimeFleet 是 agent_runtime 舰队快照：在线情况和模式 / 供应商分布。
// CloudService 是 runtime_mode 为 cloud_service 的托管运行时。
type RuntimeFleet struct {
	Total int64 `json:"total"`
	// Registrations 是 agent_runtime 原始登记行数；Total/Online 等按守护进程+供应商去重。
	Registrations int64        `json:"registrations,omitempty"`
	Online        int64        `json:"online"`
	Offline       int64        `json:"offline"`
	Local         int64        `json:"local"`
	CloudService  int64        `json:"cloud_service"`
	Cloud         int64        `json:"cloud"`
	CacheHitRate  float64      `json:"cache_hit_rate"`
	ByProvider    []NamedCount `json:"by_provider"`
}

type NamedCount struct {
	Name         string  `json:"name"`
	Count        int64   `json:"count"`
	CacheHitRate float64 `json:"cache_hit_rate,omitempty"`
}

// RuntimeRow 是「运行时」页的一行：谁的哪台机器、现在是否在线、窗口内跑了多少。
// 运行数 / 耗时 / 失败数与统计页同一口径（已结束且启动过的运行）。
type RuntimeRow struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Hostname 是运行时名里的原始主机名，仅用于判定部署类型，不对外暴露。
	Hostname    string `json:"-"`
	WorkspaceID string `json:"workspace_id"`
	Workspace   string `json:"workspace"`
	OwnerID     string `json:"owner_id,omitempty"`
	Owner       string `json:"owner,omitempty"`
	Provider    string `json:"provider"`
	Mode        string `json:"mode"`
	// Deploy 是展示用部署类型：local / cloud_service / cloud。
	Deploy  string `json:"deploy"`
	Status  string `json:"status"`
	Device  string `json:"device,omitempty"`
	Version string `json:"version,omitempty"`
	// ToolVersion 是 agent 自己的 CLI 工具版本（Claude Code / Codex / Cursor…），
	// 每个 provider 各不相同；Version 是 Multica 守护进程版本，同机所有运行时相同。
	ToolVersion string `json:"tool_version,omitempty"`
	DaemonID    string `json:"daemon_id,omitempty"`
	// ProfileID 是自定义运行时配置（runtime_profile）的 ID；内置运行时为空。
	ProfileID string `json:"profile_id,omitempty"`
	// CustomDiyName 是运行时自定义名去掉所有者前缀后的显示名（可选扩展列，上游不存在时为空）。
	CustomDiyName string `json:"custom_diy_name,omitempty"`
	// SharedWith 是私有运行时额外共享的成员 ID；SharedWithNames 是对应姓名。
	SharedWith      []string `json:"shared_with,omitempty"`
	SharedWithNames []string `json:"shared_with_names,omitempty"`
	// MaxConcurrentTasks 是运行时级并发上限；0 表示不限。
	MaxConcurrentTasks int64 `json:"max_concurrent_tasks"`
	// RateLimits 是主服务 runtime_rate_limit 的最新订阅额度快照。
	RateLimits        *RuntimeRateLimits `json:"rate_limits,omitempty"`
	Visibility        string             `json:"visibility,omitempty"`
	LastSeenAt        *time.Time         `json:"last_seen_at"`
	CreatedAt         time.Time          `json:"created_at"`
	AgentCount        int64              `json:"agent_count"`
	TotalTokens       int64              `json:"total_tokens"`
	CostUSD           float64            `json:"cost_usd"`
	RunSeconds        int64              `json:"run_seconds"`
	Tasks             int64              `json:"tasks"`
	FailedTasks       int64              `json:"failed_tasks"`
	TasksWithoutUsage int64              `json:"tasks_without_usage"`
}

// SearchHit 是全局搜索的一条结果；Type 决定前端跳到哪一页。
type SearchHit struct {
	Type     string `json:"type"` // workspace | agent | member | project
	ID       string `json:"id"`
	Name     string `json:"name"`
	Subtitle string `json:"subtitle"`
}

// RuntimeSummary 是舰队概况（与总览的运行时卡同口径），外加窗口内有运行的台数。
type RuntimeSummary struct {
	Total         int64 `json:"total"`
	Registrations int64 `json:"registrations,omitempty"`
	Online        int64 `json:"online"`
	Offline       int64 `json:"offline"`
	Local         int64 `json:"local"`
	CloudService  int64 `json:"cloud_service"`
	Cloud         int64 `json:"cloud"`
	Active        int64 `json:"active"`
}

type RuntimeList struct {
	ActiveWindowDays int            `json:"active_window_days"`
	Summary          RuntimeSummary `json:"summary"`
	Items            []RuntimeRow   `json:"items"`
}

// HeatCell 是热力图的一格：某个自然日的费用与 Token。
type HeatCell struct {
	Date        string  `json:"date"`
	CostUSD     float64 `json:"cost_usd"`
	TotalTokens int64   `json:"total_tokens"`
}

// RuntimeDetail 是单个运行时的用量：窗口内每日趋势、26 周热力图、按智能体 / 模型分摊。
type RuntimeDetail struct {
	RuntimeRow
	CacheSavingsUSD float64 `json:"cache_savings_usd"`
	CacheHitRate    float64 `json:"cache_hit_rate"`
	// PrevCostUSD 是紧邻当前窗口之前的等长窗口费用，用于 KPI 环比。
	// 口径与上游一致（packages/views/runtimes/utils.ts 的 sliceWindow）：
	// 当前窗含今天共 days 天，上一窗取其前 days 天。
	// 上一窗为 0 时前端不显示涨跌幅（上游 pctChange 在 previous <= 0 时返回 null）。
	PrevCostUSD float64      `json:"prev_cost_usd"`
	Daily       []DailyUsage `json:"daily"`
	// DailyModels 是窗口内「日期 × 模型」明细，对应上游运行时详情的「每日明细表」。
	DailyModels []DailyModelUsage `json:"daily_models"`
	Heatmap     []HeatCell        `json:"heatmap"`
	ByAgent     []NamedUsage      `json:"by_agent"`
	ByModel     []NamedUsage      `json:"by_model"`
	// ByHour 是窗口内按 Asia/Shanghai 小时分布（固定 24 桶，无用量为 0）。
	ByHour []HourUsage `json:"by_hour"`
	// RunningTasks 是此刻已派发 / 运行中 / 等待本地目录的任务数，用于对照并发上限。
	RunningTasks int64 `json:"running_tasks"`
}

// DurationBucket 是窗口内 task 运行时长的分桶，用于分布图。
type DurationBucket struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Count   int64  `json:"count"`
	Seconds int64  `json:"seconds"`
}

type FeedbackQuery struct {
	Limit  int
	Offset int
	Q      string
	Status string
	// IncludeIDs / ExcludeIDs 是按受理状态筛出来的 feedback_id：
	// 库里查一次状态，过滤交给 SQL，别先取一批再在内存里截断。
	IncludeIDs []string
	ExcludeIDs []string
}

type FeedbackRow struct {
	ID          string           `json:"id"`
	UserID      string           `json:"user_id"`
	UserName    string           `json:"user_name"`
	UserEmail   string           `json:"user_email"`
	WorkspaceID string           `json:"workspace_id,omitempty"`
	Workspace   string           `json:"workspace,omitempty"`
	Message     string           `json:"message"`
	URL         string           `json:"url,omitempty"`
	Platform    string           `json:"platform,omitempty"`
	Version     string           `json:"version,omitempty"`
	OS          string           `json:"os,omitempty"`
	CreatedAt   time.Time        `json:"created_at"`
	Status      string           `json:"status,omitempty"`
	StatusLabel string           `json:"status_label,omitempty"`
	Handler     string           `json:"handler,omitempty"`
	Note        string           `json:"note,omitempty"`
	AcceptedAt  *time.Time       `json:"accepted_at,omitempty"`
	AcceptedBy  string           `json:"accepted_by,omitempty"`
	UpdatedAt   *time.Time       `json:"updated_at,omitempty"`
	UpdatedBy   string           `json:"updated_by,omitempty"`
	Actions     []FeedbackAction `json:"actions,omitempty"`
}

type FeedbackAction struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Status string `json:"status,omitempty"`
	Accept bool   `json:"accept,omitempty"`
	Kind   string `json:"kind,omitempty"`
}

type FeedbackStatus struct {
	Code     string `json:"code"`
	Label    string `json:"label"`
	Sort     int    `json:"sort"`
	Terminal bool   `json:"terminal"`
}

type FeedbackList struct {
	Items    []FeedbackRow    `json:"items"`
	Total    int64            `json:"total"`
	Limit    int              `json:"limit"`
	Offset   int              `json:"offset"`
	Statuses []FeedbackStatus `json:"statuses,omitempty"`
}

var durationBucketOrder = []DurationBucket{
	{Key: "lt1m", Label: "<1 分钟"},
	{Key: "1to5m", Label: "1–5 分钟"},
	{Key: "5to15m", Label: "5–15 分钟"},
	{Key: "15to60m", Label: "15–60 分钟"},
	{Key: "gt1h", Label: ">1 小时"},
}

func emptyDurationBuckets() []DurationBucket {
	out := make([]DurationBucket, len(durationBucketOrder))
	copy(out, durationBucketOrder)
	return out
}

func ClampFeedbackQuery(q FeedbackQuery) FeedbackQuery {
	if q.Limit <= 0 {
		q.Limit = 15
	}
	if q.Limit > 200 {
		q.Limit = 200
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	q.Q = strings.TrimSpace(q.Q)
	q.Status = strings.TrimSpace(q.Status)
	return q
}

// RunIssueRow 是「运行记录」页的一行：窗口内有运行记录的任务。
type RunIssueRow struct {
	IssueID    string    `json:"issue_id"`
	Identifier string    `json:"identifier"`
	Title      string    `json:"title"`
	Workspace  string    `json:"workspace"`
	Project    string    `json:"project,omitempty"`
	Agent      string    `json:"agent,omitempty"`
	Runs       int64     `json:"runs"`
	Failed     int64     `json:"failed"`
	Cancelled  int64     `json:"cancelled"`
	RunSeconds int64     `json:"run_seconds"`
	LastRunAt  time.Time `json:"last_run_at"`
}

// RunSummary 是窗口内全部任务运行的合计；列表最多返回 200 个任务，KPI 必须用这里的全量统计。
type RunSummary struct {
	Runs       int64 `json:"runs"`
	Failed     int64 `json:"failed"`
	Cancelled  int64 `json:"cancelled"`
	RunSeconds int64 `json:"run_seconds"`
	CleanTasks int64 `json:"clean_tasks"`
}

type RunList struct {
	ActiveWindowDays int           `json:"active_window_days"`
	Total            int64         `json:"total"`
	Summary          RunSummary    `json:"summary"`
	Items            []RunIssueRow `json:"items"`
}

// RunCost 是一次运行的估算费用拆分（美元）。
type RunCost struct {
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cache_read"`
	CacheWrite float64 `json:"cache_write"`
	Total      float64 `json:"total"`
}

// RunModelUsage 是一次运行里某个模型的用量与费用。
type RunModelUsage struct {
	Provider         string  `json:"provider"`
	Model            string  `json:"model"`
	InputTokens      int64   `json:"input_tokens"`
	OutputTokens     int64   `json:"output_tokens"`
	CacheReadTokens  int64   `json:"cache_read_tokens"`
	CacheWriteTokens int64   `json:"cache_write_tokens"`
	TotalTokens      int64   `json:"total_tokens"`
	CostUSD          float64 `json:"cost_usd"`
	Unpriced         bool    `json:"unpriced,omitempty"`
}

// TaskRun 是一次运行（agent_task_queue）的用量、费用与状态。
type TaskRun struct {
	RunID            string          `json:"run_id"`
	AgentID          string          `json:"agent_id,omitempty"`
	Agent            string          `json:"agent"`
	Status           string          `json:"status"`
	FailureReason    string          `json:"failure_reason,omitempty"`
	Trigger          string          `json:"trigger,omitempty"`
	StartedAt        time.Time       `json:"started_at"`
	CompletedAt      time.Time       `json:"completed_at"`
	RunSeconds       int64           `json:"run_seconds"`
	HasUsage         bool            `json:"has_usage"`
	InputTokens      int64           `json:"input_tokens"`
	OutputTokens     int64           `json:"output_tokens"`
	CacheReadTokens  int64           `json:"cache_read_tokens"`
	CacheWriteTokens int64           `json:"cache_write_tokens"`
	TotalTokens      int64           `json:"total_tokens"`
	CostUSD          float64         `json:"cost_usd"`
	Cost             RunCost         `json:"cost_breakdown"`
	CacheSavingsUSD  float64         `json:"cache_savings_usd"`
	CacheHitRate     float64         `json:"cache_hit_rate"`
	Models           []RunModelUsage `json:"models"`
	Unpriced         []string        `json:"unpriced_models,omitempty"`
}

// RunTotals 是一个任务在当前窗口内所有运行的合计。
type RunTotals struct {
	Runs             int64    `json:"runs"`
	Failed           int64    `json:"failed"`
	Cancelled        int64    `json:"cancelled"`
	RunsWithoutUsage int64    `json:"runs_without_usage"`
	RunSeconds       int64    `json:"run_seconds"`
	ElapsedSeconds   int64    `json:"elapsed_seconds"`
	InputTokens      int64    `json:"input_tokens"`
	OutputTokens     int64    `json:"output_tokens"`
	CacheReadTokens  int64    `json:"cache_read_tokens"`
	CacheWriteTokens int64    `json:"cache_write_tokens"`
	TotalTokens      int64    `json:"total_tokens"`
	CostUSD          float64  `json:"cost_usd"`
	Cost             RunCost  `json:"cost_breakdown"`
	CacheSavingsUSD  float64  `json:"cache_savings_usd"`
	CacheHitRate     float64  `json:"cache_hit_rate"`
	Unpriced         []string `json:"unpriced_models,omitempty"`
}

// IssueRunDetail 是单个任务在当前窗口内的运行记录。
type IssueRunDetail struct {
	IssueID    string    `json:"issue_id"`
	Identifier string    `json:"identifier"`
	Title      string    `json:"title"`
	Workspace  string    `json:"workspace"`
	Project    string    `json:"project,omitempty"`
	Totals     RunTotals `json:"totals"`
	Runs       []TaskRun `json:"runs"`
}

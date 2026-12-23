package store

import (
	"context"
	"errors"
)

// ErrNotFound 表示成员等单条资源不存在。
var ErrNotFound = errors.New("not found")

// Store 是看板只读数据源。Postgres 与 DEMO_MODE 共用同一接口。
type Store interface {
	Ping(ctx context.Context) error
	Overview(ctx context.Context, days int) (Overview, error)
	Workspaces(ctx context.Context, days int) ([]WorkspaceRow, error)
	Projects(ctx context.Context, days int) ([]ProjectRow, error)
	// ProjectProgress 是单个模块的进度详情：分布、52 周历史与完成日预测。
	ProjectProgress(ctx context.Context, id string) (ProjectProgressReport, error)
	Agents(ctx context.Context, days int) ([]AgentRow, error)
	Members(ctx context.Context, days int) (MemberList, error)
	MemberBoard(ctx context.Context, id string, days int) (MemberBoard, error)
	Usage(ctx context.Context, days int, filter ReportFilter) (UsageReport, error)
	Errors(ctx context.Context, days int, filter ReportFilter) (ErrorReport, error)
	Runtimes(ctx context.Context, days int) (RuntimeList, error)
	FilterOptions(ctx context.Context) (FilterOptions, error)
	RuntimeDetail(ctx context.Context, id string, days int) (RuntimeDetail, error)
	Feedback(ctx context.Context, q FeedbackQuery) (FeedbackList, error)
	// Ops 是运维视图的队列压力与数据新鲜度；实例健康来自 HTTP 探测，不在这个接口里。
	Ops(ctx context.Context) (OpsSnapshot, error)
	// Monitor 是运行监控页的运行质量趋势：运行量、失败率与耗时分位。
	Monitor(ctx context.Context, days int) (RunMonitor, error)
	// ClientUsage 是客户端活跃汇总（client_usage_daily），窗口按 UTC 自然日。
	ClientUsage(ctx context.Context, days int) (ClientUsageReport, error)
	// Search 是全局搜索：只读、按名称匹配，每类最多 limit 条。
	Search(ctx context.Context, q string, limit int) ([]SearchHit, error)
	// Runs 是窗口内有运行记录的任务列表；RunDetail 是单个任务的逐次运行与费用明细。
	Runs(ctx context.Context, days int) (RunList, error)
	RunDetail(ctx context.Context, id string, days int) (IssueRunDetail, error)
}

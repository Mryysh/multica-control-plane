package appdb

import (
	"context"
	"errors"
	"strings"
	"time"
)

var (
	ErrInvalidStatus = errors.New("unknown feedback status")
	ErrInvalidID     = errors.New("invalid feedback id")
	ErrInvalidEmail  = errors.New("invalid email")
)

const DefaultStatus = "pending"

type Status struct {
	Code     string `json:"code"`
	Label    string `json:"label"`
	Sort     int    `json:"sort"`
	Terminal bool   `json:"terminal"`
}

type Case struct {
	FeedbackID string     `json:"feedback_id"`
	Status     string     `json:"status"`
	Handler    string     `json:"handler,omitempty"`
	Note       string     `json:"note,omitempty"`
	AcceptedAt *time.Time `json:"accepted_at,omitempty"`
	AcceptedBy string     `json:"accepted_by,omitempty"`
	UpdatedAt  time.Time  `json:"updated_at"`
	UpdatedBy  string     `json:"updated_by,omitempty"`
}

type Event struct {
	ID         int64     `json:"id"`
	FeedbackID string    `json:"feedback_id"`
	FromStatus string    `json:"from_status,omitempty"`
	ToStatus   string    `json:"to_status"`
	Actor      string    `json:"actor"`
	Note       string    `json:"note,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// AccessUser 是控制台访问名单里的一条：哪个 OIDC 邮箱能进，谁在什么时候加的。
type AccessUser struct {
	Email     string    `json:"email"`
	Note      string    `json:"note,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy string    `json:"created_by,omitempty"`
}

type Patch struct {
	Status *string
	Note   *string
	Accept bool
	Actor  string
}

type Store interface {
	Ping(ctx context.Context) error
	Statuses(ctx context.Context) ([]Status, error)
	CasesByIDs(ctx context.Context, ids []string) (map[string]Case, error)
	Cases(ctx context.Context) (map[string]string, error)
	Apply(ctx context.Context, feedbackID string, patch Patch) (Case, error)
	Events(ctx context.Context, feedbackID string) ([]Event, error)
	AccessUsers(ctx context.Context) ([]AccessUser, error)
	AddAccessUser(ctx context.Context, email, note, actor string) (AccessUser, error)
	DeleteAccessUser(ctx context.Context, email string) error
	Prices(ctx context.Context, q string) ([]Price, error)
	UpsertPrice(ctx context.Context, p Price) (Price, error)
	DeletePrice(ctx context.Context, key string) error
	ImportPrices(ctx context.Context, prices []Price, actor string) (PriceImportResult, error)
	PriceAliases(ctx context.Context) ([]PriceAlias, error)
	UpsertPriceAlias(ctx context.Context, a PriceAlias) (PriceAlias, error)
	DeletePriceAlias(ctx context.Context, usageKey string) error
	PriceIgnores(ctx context.Context) ([]PriceIgnore, error)
	UpsertPriceIgnore(ctx context.Context, ignore PriceIgnore) (PriceIgnore, error)
	DeletePriceIgnore(ctx context.Context, usageKey string) error
	CreateSession(ctx context.Context, s Session) error
	SessionByID(ctx context.Context, id string) (Session, error)
	RevokeSession(ctx context.Context, id, actor string) error
	RevokeUserSessions(ctx context.Context, user, actor string) (int, error)
	AppendAudit(ctx context.Context, e AuditEntry) (AuditEntry, error)
	FinishAudit(ctx context.Context, id int64, out AuditOutcome) error
	AuditLog(ctx context.Context, q AuditQuery) (AuditPage, error)
	// RecordDaemonVersions 写入一天的守护进程版本快照；同一天重复写入是幂等的。
	RecordDaemonVersions(ctx context.Context, date time.Time, rows []DaemonVersionRow) (int, error)
	// RekeyDaemonVersionSnapshots 把历史快照里按运行时登记 id 存的台次归并到舰队实例键。
	RekeyDaemonVersionSnapshots(ctx context.Context, aliases map[string]string) (int, error)
	// DaemonVersions 读出窗口内按天的版本分布；只返回快照表里真实存在的天。
	DaemonVersions(ctx context.Context, days int) (DaemonVersionTimeline, error)
}

var DefaultStatuses = []Status{
	{Code: "pending", Label: "待处理", Sort: 10},
	{Code: "accepted", Label: "已受理", Sort: 20},
	{Code: "in_progress", Label: "处理中", Sort: 30},
	{Code: "resolved", Label: "已解决", Sort: 40, Terminal: true},
	{Code: "unresolved", Label: "未解决", Sort: 50, Terminal: true},
	{Code: "duplicate", Label: "重复", Sort: 60, Terminal: true},
	{Code: "wontfix", Label: "不予处理", Sort: 70, Terminal: true},
}

func LabelOf(code string) string {
	for _, s := range DefaultStatuses {
		if s.Code == code {
			return s.Label
		}
	}
	return code
}

// StrPtr 取字符串指针，写状态时用。
func StrPtr(v string) *string { return &v }

// ValidEmail 只做形状校验：有 @、没有空格、长度合理。是否允许由访问名单决定。
func ValidEmail(email string) bool {
	email = strings.TrimSpace(email)
	if email == "" || len(email) > 254 || strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 {
		return false
	}
	return strings.Contains(email[at+1:], ".")
}

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func ValidID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}

func knownStatus(code string, catalog []Status) bool {
	for _, s := range catalog {
		if s.Code == code {
			return true
		}
	}
	return false
}

package appdb

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrSessionNotFound 会话不存在、已过期或已被撤销。
var ErrSessionNotFound = errors.New("session not found")

// ErrAuditNotFound 回填审计时找不到那条 pending 记录。
var ErrAuditNotFound = errors.New("audit entry not found")

// Role 是看板内的最小角色集合：只读运营与平台管理员。
// 业务规则与权限判定仍归 Multica 主服务，这里只回答「这个看板会话能做什么」。
type Role string

const (
	RoleAdmin    Role = "admin"
	RoleOperator Role = "operator"
)

func (r Role) Valid() bool {
	return r == RoleAdmin || r == RoleOperator
}

func (r Role) Label() string {
	switch r {
	case RoleAdmin:
		return "平台管理员"
	case RoleOperator:
		return "只读运营"
	default:
		return string(r)
	}
}

// 会话的登录入口。审计里的「入口」直接复用这几个值。
const (
	EntryPassword = "password"
	EntryOIDC     = "oidc"
	EntryToken    = "token"
)

// 审计结果。拒绝（越权）与失败（执行报错）分开记，便于事后区分。
// pending 是写操作的「已记录意图、结果待回填」，卡在这里说明上游结果没能回写。
const (
	ResultPending = "pending"
	ResultSuccess = "success"
	ResultFailed  = "failed"
	ResultDenied  = "denied"
)

// Session 是服务端会话。ID 是随机串，浏览器 cookie 里只有它和签名。
// AccessToken 只存服务端（OIDC 会话不保存上游令牌），不下发浏览器。
type Session struct {
	ID          string     `json:"-"`
	User        string     `json:"user"`
	Role        Role       `json:"role"`
	Entry       string     `json:"entry"`
	AccessToken string     `json:"-"`
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   time.Time  `json:"expires_at"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
	RevokedBy   string     `json:"revoked_by,omitempty"`
	RemoteIP    string     `json:"remote_ip,omitempty"`
}

// Active 判断会话此刻还能不能用。
func (s Session) Active(now time.Time) bool {
	return s.ID != "" && s.RevokedAt == nil && now.Before(s.ExpiresAt)
}

// AuditEntry 是一条审计记录。Before/After 是任意可 JSON 化的状态快照。
type AuditEntry struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Actor     string    `json:"actor"`
	ActorRole Role      `json:"actor_role,omitempty"`
	Entry     string    `json:"entry,omitempty"`
	Action    string    `json:"action"`
	Object    string    `json:"object,omitempty"`
	Reason    string    `json:"reason,omitempty"`
	Before    any       `json:"before,omitempty"`
	After     any       `json:"after,omitempty"`
	Result    string    `json:"result"`
	Detail    string    `json:"detail,omitempty"`
	RequestID string    `json:"request_id,omitempty"`
	RemoteIP  string    `json:"remote_ip,omitempty"`
}

// AuditQuery 审计列表的筛选条件。Days ≤ 0 表示不限时间（由调用方决定上限）。
type AuditQuery struct {
	Days   int
	Action string
	Result string
	Actor  string
	Q      string
	Limit  int
	Offset int
}

// AuditOutcome 是一次写操作结束后的回填内容。
// 只更新结果相关字段，操作人、入口、request_id 等保持首次记录的原样。
type AuditOutcome struct {
	Object string
	Detail string
	Before any
	After  any
	Result string
}

// ValidateAuditResult 只接受已知结果，避免写入拼错的值。
func ValidateAuditResult(result string) error {
	switch result {
	case ResultPending, ResultSuccess, ResultFailed, ResultDenied:
		return nil
	default:
		return fmt.Errorf("unknown audit result %q", result)
	}
}

// AuditPage 是分页后的审计列表。
type AuditPage struct {
	Items  []AuditEntry `json:"items"`
	Total  int          `json:"total"`
	Limit  int          `json:"limit"`
	Offset int          `json:"offset"`
	// Counts 是当前时间/动作/关键词范围内按结果聚合的数量。
	// 结果筛选不参与聚合，避免点开“成功”后其他卡片全部归零。
	Counts map[string]int `json:"counts"`
}

// ClampAuditQuery 收敛分页与搜索条件，避免一次拉全表。
func ClampAuditQuery(q AuditQuery) AuditQuery {
	q.Q = strings.TrimSpace(q.Q)
	q.Action = strings.TrimSpace(q.Action)
	q.Result = strings.TrimSpace(q.Result)
	q.Actor = strings.TrimSpace(q.Actor)
	if q.Days < 0 {
		q.Days = 0
	}
	if q.Days > 180 {
		q.Days = 180
	}
	if q.Limit <= 0 {
		q.Limit = 50
	}
	if q.Limit > 200 {
		q.Limit = 200
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	return q
}

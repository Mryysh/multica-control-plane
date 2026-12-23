package api

import (
	"context"
	"errors"
	"fmt"

	"encoding/json"
	"net/http"

	"github.com/mryysh/multica-control-plane/internal/appdb"
	"github.com/mryysh/multica-control-plane/internal/applog"
)

func (s *Server) accessList(w http.ResponseWriter, r *http.Request) {
	items := []appdb.AccessUser{}
	if s.App != nil {
		got, err := s.App.AccessUsers(r.Context())
		if err != nil {
			writeErr(w, r, err)
			return
		}
		items = got
	}
	env := s.OIDCAllowed
	writeJSON(w, http.StatusOK, map[string]any{
		"items":        items,
		"env_emails":   env,
		"unrestricted": len(env) == 0 && len(items) == 0,
	})
}

func (s *Server) addAccess(w http.ResponseWriter, r *http.Request) {
	if s.App == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "看板数据服务未配置，暂时不能维护访问名单"})
		return
	}
	var body struct {
		Email string `json:"email"`
		Note  string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求内容格式不正确，请刷新页面后重试"})
		return
	}
	before, existed := s.accessUser(r.Context(), body.Email)
	item, err := s.App.AddAccessUser(r.Context(), body.Email, body.Note, actorFrom(r))
	if errors.Is(err, appdb.ErrInvalidEmail) {
		s.audit(r, appdb.AuditEntry{Action: ActionAccessAdd, Object: body.Email, Result: appdb.ResultFailed, Detail: "邮箱格式不正确"})
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "邮箱格式不对，请填写完整邮箱，例如 name@example.com"})
		return
	}
	if err != nil {
		s.audit(r, appdb.AuditEntry{Action: ActionAccessAdd, Object: body.Email, Result: appdb.ResultFailed, Detail: "操作记录保存失败"})
		writeErr(w, r, err)
		return
	}
	var beforeState any
	if existed {
		beforeState = before
	}
	s.audit(r, appdb.AuditEntry{
		Action: ActionAccessAdd,
		Object: item.Email,
		Before: beforeState,
		After:  item,
		Detail: "加入看板登录名单；下一次登录即可生效",
	})
	applog.From(r.Context()).Info("access added", "component", "access", "email", item.Email, "actor", actorFrom(r))
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) deleteAccess(w http.ResponseWriter, r *http.Request) {
	if s.App == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "看板数据服务未配置，暂时不能维护访问名单"})
		return
	}
	email := r.URL.Query().Get("email")
	before, existed := s.accessUser(r.Context(), email)
	if err := s.App.DeleteAccessUser(r.Context(), email); err != nil {
		if errors.Is(err, appdb.ErrInvalidEmail) {
			s.audit(r, appdb.AuditEntry{Action: ActionAccessDrop, Object: email, Result: appdb.ResultFailed, Detail: "邮箱格式不正确"})
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "邮箱格式不对，请刷新页面后重试"})
			return
		}
		s.audit(r, appdb.AuditEntry{Action: ActionAccessDrop, Object: email, Result: appdb.ResultFailed, Detail: "操作记录保存失败"})
		writeErr(w, r, err)
		return
	}
	// 移出名单后，该账号手里的旧会话立刻作废。
	revoked, err := s.App.RevokeUserSessions(r.Context(), appdb.NormalizeEmail(email), actorFrom(r))
	if err != nil {
		s.logger().Error("revoke sessions after access removal failed", "component", "access", "email", email, "err", err)
	}
	var beforeState any
	if existed {
		beforeState = before
	}
	detail := "移出看板登录名单，旧会话同时失效"
	if revoked > 0 {
		detail += fmt.Sprintf("（撤销 %d 个会话）", revoked)
	}
	s.audit(r, appdb.AuditEntry{Action: ActionAccessDrop, Object: appdb.NormalizeEmail(email), Before: beforeState, Detail: detail})
	applog.From(r.Context()).Info("access removed", "component", "access", "email", appdb.NormalizeEmail(email), "actor", actorFrom(r))
	writeJSON(w, http.StatusOK, map[string]string{"deleted": appdb.NormalizeEmail(email)})
}

// accessUser 取名单里的单条记录（写审计的前后状态用）。读不到时按「不存在」处理。
func (s *Server) accessUser(ctx context.Context, email string) (appdb.AccessUser, bool) {
	if s.App == nil || !appdb.ValidEmail(email) {
		return appdb.AccessUser{}, false
	}
	items, err := s.App.AccessUsers(ctx)
	if err != nil {
		return appdb.AccessUser{}, false
	}
	normalized := appdb.NormalizeEmail(email)
	for _, u := range items {
		if appdb.NormalizeEmail(u.Email) == normalized {
			return u, true
		}
	}
	return appdb.AccessUser{}, false
}

// emailAllowed 判定这个 OIDC 邮箱能不能进控制台。
// 名单读不到、或两边名单都为空，一律拒绝：控制面默认不对所有人开放，
// 要进必须显式加入名单（或由 OIDC_ALLOWED_EMAILS 做启动兜底）。
func (s *Server) emailAllowed(ctx context.Context, email string) (bool, error) {
	email = appdb.NormalizeEmail(email)
	env := s.OIDCAllowed
	items := []appdb.AccessUser{}
	if s.App != nil {
		got, err := s.App.AccessUsers(ctx)
		if err != nil {
			return false, err
		}
		items = got
	}
	if len(env) == 0 && len(items) == 0 {
		return false, nil
	}
	for _, e := range env {
		if appdb.NormalizeEmail(e) == email {
			return true, nil
		}
	}
	for _, u := range items {
		if appdb.NormalizeEmail(u.Email) == email {
			return true, nil
		}
	}
	return false, nil
}

// ── 模型价目 ───────────────────────────────────────────────

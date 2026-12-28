package api

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	"github.com/mryysh/multica-control-plane/internal/appdb"
	"github.com/mryysh/multica-control-plane/internal/applog"
)

func (s *Server) oidcRedirectURI(r *http.Request) string {
	if s.OIDC != nil && s.OIDC.Config().RedirectURI != "" {
		return s.OIDC.Config().RedirectURI
	}
	scheme := "http"
	if cookieSecure(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/api/auth/oidc/callback"
}

func (s *Server) oidcStart(w http.ResponseWriter, r *http.Request) {
	if s.OIDC == nil || !s.OIDC.Enabled() {
		http.Redirect(w, r, "/login?error=oidc_unconfigured", http.StatusSeeOther)
		return
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		http.Error(w, "cannot start login", http.StatusInternalServerError)
		return
	}
	state := base64.RawURLEncoding.EncodeToString(buf)
	next := safeNext(r.URL.Query().Get("next"))
	http.SetCookie(w, stateCookie(r, state+"|"+next, 10*time.Minute))
	authURL, err := s.OIDC.AuthURL(r.Context(), state, s.oidcRedirectURI(r))
	if err != nil {
		s.logger().Error("oidc auth url failed", "component", "auth", "err", err)
		http.Redirect(w, r, "/login?error=oidc_unavailable", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (s *Server) oidcCallback(w http.ResponseWriter, r *http.Request) {
	if s.OIDC == nil || !s.OIDC.Enabled() {
		http.Redirect(w, r, "/login?error=oidc_unconfigured", http.StatusSeeOther)
		return
	}
	q := r.URL.Query()
	code, state := strings.TrimSpace(q.Get("code")), strings.TrimSpace(q.Get("state"))
	cookie, err := r.Cookie(oidcStateCookie)
	if err != nil {
		http.Redirect(w, r, "/login?error=oidc_state", http.StatusSeeOther)
		return
	}
	parts := strings.SplitN(cookie.Value, "|", 2)
	next := "/"
	if len(parts) == 2 {
		next = safeNext(parts[1])
	}
	if code == "" || state == "" || len(parts) == 0 || parts[0] != state {
		s.audit(r, appdb.AuditEntry{Action: ActionLogin, Entry: appdb.EntryOIDC, Result: appdb.ResultFailed, Detail: "授权 state 校验未通过"})
		http.SetCookie(w, stateCookie(r, "", 0))
		http.Redirect(w, r, "/login?error=oidc_state", http.StatusSeeOther)
		return
	}
	http.SetCookie(w, stateCookie(r, "", 0))
	token, err := s.OIDC.Exchange(r.Context(), code, s.oidcRedirectURI(r))
	if err != nil {
		s.logger().Warn("oidc exchange failed", "err", err, "remote_ip", applog.ClientIP(r))
		s.audit(r, appdb.AuditEntry{Action: ActionLogin, Entry: appdb.EntryOIDC, Result: appdb.ResultFailed, Detail: "OIDC 授权码换取令牌失败"})
		http.Redirect(w, r, "/login?error=oidc_failed", http.StatusSeeOther)
		return
	}
	profile, err := s.OIDC.UserInfo(r.Context(), token)
	if err != nil {
		s.logger().Warn("oidc userinfo failed", "err", err)
		s.audit(r, appdb.AuditEntry{Action: ActionLogin, Entry: appdb.EntryOIDC, Result: appdb.ResultFailed, Detail: "OIDC 获取用户信息失败"})
		http.Redirect(w, r, "/login?error=oidc_failed", http.StatusSeeOther)
		return
	}
	user := profile.Email
	allowed, aerr := s.emailAllowed(r.Context(), user)
	if aerr != nil {
		s.logger().Error("access list unavailable", "component", "access", "err", aerr)
		http.Redirect(w, r, "/login?error=unavailable", http.StatusSeeOther)
		return
	}
	if !allowed {
		s.logger().Warn("oidc login denied", "component", "access", "user", user, "remote_ip", applog.ClientIP(r))
		s.audit(r, appdb.AuditEntry{Action: ActionLogin, Actor: user, Entry: appdb.EntryOIDC, Object: user, Result: appdb.ResultDenied, Detail: "不在访问权限名单内，已拒绝登录"})
		http.Redirect(w, r, "/login?error=denied", http.StatusSeeOther)
		return
	}
	role := s.roleFor(r.Context(), user, appdb.EntryOIDC)
	s.revokeCurrent(r, user)
	sessionValue, err := s.startSession(r, user, appdb.EntryOIDC, role, "")
	if err != nil {
		s.logger().Error("create oidc session failed", "component", "auth", "err", err)
		http.Redirect(w, r, "/login?error=unavailable", http.StatusSeeOther)
		return
	}
	s.logger().Info("oidc login succeeded", "user", user, "remote_ip", applog.ClientIP(r), "role", string(role))
	s.audit(r, appdb.AuditEntry{Action: ActionLogin, Actor: user, Entry: appdb.EntryOIDC, Object: user, Detail: "OIDC 登录，签发看板会话；角色：" + role.Label()})
	http.SetCookie(w, sessionCookie(r, sessionValue, int(s.sessionTTL().Seconds())))
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func sanitizeNext(next string) string {
	next = strings.TrimSpace(next)
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		return ""
	}
	return next
}

func safeNext(next string) string {
	if v := sanitizeNext(next); v != "" {
		return v
	}
	return "/"
}

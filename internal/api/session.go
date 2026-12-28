package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/mryysh/multica-control-plane/internal/appdb"
	"github.com/mryysh/multica-control-plane/internal/applog"
)

// 会话模型：浏览器 cookie 里只有随机会话号 + HMAC 签名，
// 真实会话（用户、角色、入口）只存控制面库。
// 退出、过期、被移出访问名单或降权都会让旧 cookie 立刻失效。

type sessionKey struct{}

func withSession(ctx context.Context, sess appdb.Session) context.Context {
	return context.WithValue(ctx, sessionKey{}, sess)
}

func sessionFrom(ctx context.Context) (appdb.Session, bool) {
	sess, ok := ctx.Value(sessionKey{}).(appdb.Session)
	return sess, ok
}

func roleFrom(ctx context.Context) appdb.Role {
	if sess, ok := sessionFrom(ctx); ok {
		return sess.Role
	}
	return ""
}

func entryFrom(ctx context.Context) string {
	if sess, ok := sessionFrom(ctx); ok {
		return sess.Entry
	}
	return ""
}

// db 返回看板库；测试或仅用令牌的部署没有独立库时退到内存实现，
// 保证会话与审计仍有确定行为（进程重启即失效）。
func (s *Server) db() appdb.Store {
	if s.App != nil {
		return s.App
	}
	s.fallbackOnce.Do(func() {
		s.fallback = appdb.NewMemory()
	})
	return s.fallback
}

func (s *Server) clock() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Server) sessionTTL() time.Duration {
	if s.SessionTTL > 0 {
		return s.SessionTTL
	}
	return 12 * time.Hour
}

// roleFor 按登录入口与当前配置算角色。每次请求都重算：
// 配置里把某人从管理员名单拿掉后，他手里的旧会话下一次请求就会被撤销。
func (s *Server) roleFor(ctx context.Context, user, entry string) appdb.Role {
	if entry == appdb.EntryOIDC {
		email := strings.ToLower(strings.TrimSpace(user))
		if _, ok := s.AdminEmails[email]; ok {
			return appdb.RoleAdmin
		}
		return appdb.RoleOperator
	}
	return appdb.RoleAdmin
}

func (s *Server) adminAccountExists(user string) bool {
	for _, a := range s.Admins {
		if a.Username == user {
			return true
		}
	}
	return false
}

// startSession 建服务端会话并返回写 cookie 的值。
func (s *Server) startSession(r *http.Request, user, entry string, role appdb.Role, accessToken string) (string, error) {
	id, err := newSessionID()
	if err != nil {
		return "", err
	}
	now := s.clock()
	sess := appdb.Session{
		ID:          id,
		User:        user,
		Role:        role,
		Entry:       entry,
		AccessToken: accessToken,
		CreatedAt:   now,
		ExpiresAt:   now.Add(s.sessionTTL()),
		RemoteIP:    applog.ClientIP(r),
	}
	if err := s.db().CreateSession(r.Context(), sess); err != nil {
		return "", err
	}
	return signSessionID(s.Secret, id), nil
}

func newSessionID() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func sessionMAC(secret []byte, id string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("session.v1."))
	mac.Write([]byte(id))
	return hex.EncodeToString(mac.Sum(nil))
}

func signSessionID(secret []byte, id string) string {
	return "v1." + id + "." + sessionMAC(secret, id)
}

// tokenFingerprint 让 token 登录会话在共享令牌轮换后立即失效，
// 同时不把令牌原文写进会话库。
func tokenFingerprint(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// parseSessionID 校验 cookie 形状与签名；签名不对的直接当没有会话。
func parseSessionID(secret []byte, value string) (string, bool) {
	rest, ok := strings.CutPrefix(value, "v1.")
	if !ok {
		return "", false
	}
	id, sig, ok := strings.Cut(rest, ".")
	if !ok || id == "" || sig == "" {
		return "", false
	}
	want := sessionMAC(secret, id)
	if subtle.ConstantTimeCompare([]byte(sig), []byte(want)) != 1 {
		return "", false
	}
	return id, true
}

// loadSession 读 cookie 并把会话从看板库取出来。
func (s *Server) loadSession(r *http.Request) (appdb.Session, error) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		return appdb.Session{}, appdb.ErrSessionNotFound
	}
	id, ok := parseSessionID(s.Secret, c.Value)
	if !ok {
		return appdb.Session{}, appdb.ErrSessionNotFound
	}
	return s.db().SessionByID(r.Context(), id)
}

// authenticate 校验请求身份。返回 false 时已经写好响应。
// 顺序：访问令牌（服务端配置）→ 会话 cookie → 入口、名单、角色与上游 token 复核。
func (s *Server) authenticate(w http.ResponseWriter, r *http.Request) (appdb.Session, bool) {
	if got := requestToken(r); got != "" && s.Token != "" && subtle.ConstantTimeCompare([]byte(got), []byte(s.Token)) == 1 {
		return appdb.Session{User: "token", Role: appdb.RoleAdmin, Entry: appdb.EntryToken}, true
	}

	sess, err := s.loadSession(r)
	if err != nil {
		if !isSessionMissing(err) {
			s.logger().Error("session lookup failed", "component", "auth", "err", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "登录状态暂时无法校验，请稍后重试；如果一直失败，请联系平台管理员。"})
			return appdb.Session{}, false
		}
		clearSessionCookie(w, r)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "需要登录"})
		return appdb.Session{}, false
	}

	now := s.clock()
	if !sess.Active(now) {
		s.revokeSession(r.Context(), sess.ID, "system")
		clearSessionCookie(w, r)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "登录已过期或已退出，请重新登录"})
		return appdb.Session{}, false
	}

	switch sess.Entry {
	case appdb.EntryPassword:
		// 账号从 ADMIN_ACCOUNTS 删掉后，旧会话跟着失效。
		if !s.adminAccountExists(sess.User) {
			return s.rejectSession(w, r, sess.ID, "账号已停用，请重新登录或联系平台管理员")
		}
	case appdb.EntryToken:
		if s.Token == "" {
			return s.rejectSession(w, r, sess.ID, "访问令牌已停用，请重新登录")
		}
		if subtle.ConstantTimeCompare([]byte(sess.AccessToken), []byte(tokenFingerprint(s.Token))) != 1 {
			return s.rejectSession(w, r, sess.ID, "访问令牌已轮换，请重新登录")
		}
	case appdb.EntryOIDC:
		if s.OIDC == nil || !s.OIDC.Enabled() {
			return s.rejectSession(w, r, sess.ID, "OIDC 登录已停用，请重新登录")
		}
		allowed, err := s.emailAllowed(r.Context(), sess.User)
		if err != nil {
			s.logger().Error("access list unavailable", "component", "access", "err", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "访问名单暂时读不到，请稍后重试；如果一直失败，请联系平台管理员。"})
			return appdb.Session{}, false
		}
		if !allowed {
			return s.rejectSession(w, r, sess.ID, "该账号已不在访问权限名单，无法继续使用；如仍需访问，请联系平台管理员重新加入名单")
		}
		if current := s.roleFor(r.Context(), sess.User, sess.Entry); current != sess.Role {
			return s.rejectSession(w, r, sess.ID, "账号权限已变更，请重新登录")
		}
	default:
		return s.rejectSession(w, r, sess.ID, "登录信息无法识别，请重新登录")
	}

	return sess, true
}

// rejectSession 撤销会话、清 cookie，并回 401。
func (s *Server) rejectSession(w http.ResponseWriter, r *http.Request, id, message string) (appdb.Session, bool) {
	s.revokeSession(r.Context(), id, "system")
	clearSessionCookie(w, r)
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": message})
	return appdb.Session{}, false
}

func (s *Server) revokeSession(ctx context.Context, id, actor string) {
	if id == "" {
		return
	}
	if err := s.db().RevokeSession(ctx, id, actor); err != nil {
		s.logger().Error("revoke session failed", "component", "auth", "session", id, "err", err)
	}
}

// revokeCurrent 在签发新会话前撤销同一浏览器手里的旧会话，避免旧 cookie 继续有效。
func (s *Server) revokeCurrent(r *http.Request, actor string) {
	sess, err := s.loadSession(r)
	if err != nil || sess.ID == "" {
		return
	}
	s.revokeSession(r.Context(), sess.ID, actor)
}

func isSessionMissing(err error) bool {
	return err == appdb.ErrSessionNotFound
}

// requestToken 取访问令牌：Bearer、X-Dashboard-Token 或旧 cookie。
func requestToken(r *http.Request) string {
	if got := bearer(r.Header.Get("Authorization")); got != "" {
		return got
	}
	if got := strings.TrimSpace(r.Header.Get("X-Dashboard-Token")); got != "" {
		return got
	}
	if c, err := r.Cookie("dashboard_token"); err == nil {
		return c.Value
	}
	return ""
}

// adminOnly 用于管理读接口：只读运营看不到名单、审计这类治理数据。
func (s *Server) adminOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if roleFrom(r.Context()) != appdb.RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "这个页面需要平台管理员权限。当前账号是只读运营，可以查看统计数据；如需管理权限，请联系平台管理员。"})
			return
		}
		h(w, r)
	}
}

// adminWrite 用于管理写接口：越权调用会被服务端拒绝，并留下审计记录。
func (s *Server) adminWrite(action string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if roleFrom(r.Context()) != appdb.RoleAdmin {
			s.audit(r, appdb.AuditEntry{
				Action: action,
				Object: r.URL.Path,
				Result: appdb.ResultDenied,
				Detail: "只读运营尝试调用管理写接口，已拒绝",
			})
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "当前账号是只读运营，不能执行这个操作。数据没有被修改；如需管理权限，请联系平台管理员。"})
			return
		}
		h(w, r)
	}
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, expiredCookie(sessionCookieName))
}

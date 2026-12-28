package api

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/mryysh/multica-control-plane/internal/appdb"
	"github.com/mryysh/multica-control-plane/internal/applog"
	"github.com/mryysh/multica-control-plane/internal/config"
	"github.com/mryysh/multica-control-plane/internal/i18n"
	"github.com/mryysh/multica-control-plane/internal/oidc"
	"github.com/mryysh/multica-control-plane/internal/store"
	"github.com/mryysh/multica-control-plane/internal/usage"
)

const (
	sessionCookieName = "dashboard_session"
	// oidcStateCookie 存一次性 OAuth state，回调时校验，防 CSRF。
	oidcStateCookie = "dashboard_oidc_oauth_state"
)

type Server struct {
	Store  store.Store
	App    appdb.Store
	Token  string
	Admins []config.AdminAccount
	// AdminEmails 是 OIDC 登录里的管理员邮箱；名单外的登录人是只读运营。
	AdminEmails map[string]struct{}
	// SessionTTL 是服务端会话有效期；0 时按 12 小时。
	SessionTTL time.Duration
	// Now 便于测试推进时间；生产不设置，走系统时钟。
	Now           func() time.Time
	Secret        []byte
	Demo          bool
	Log           *slog.Logger
	OIDC          *oidc.Client
	OIDCAllowed   []string
	MulticaAPIURL string

	stateOnce  sync.Once
	usage      *reportCache[store.UsageReport]
	errors     *reportCache[store.ErrorReport]
	runtimes   *reportCache[store.RuntimeList]
	runMonitor *reportCache[store.RunMonitor]
	runs       *reportCache[store.RunList]
	clients    *reportCache[store.ClientUsageReport]
	agentRows  *reportCache[[]store.AgentRow]
	limiter    *loginLimiter

	// 没有看板库时（测试或只用令牌的部署）会话与审计退到内存实现。
	fallbackOnce sync.Once
	fallback     appdb.Store
}

// state 惰性初始化进程内状态：Server 由 main 和各测试直接构造字面量。
func (s *Server) state() {
	s.stateOnce.Do(func() {
		s.usage = newReportCache[store.UsageReport]()
		s.errors = newReportCache[store.ErrorReport]()
		s.runtimes = newReportCache[store.RuntimeList]()
		s.runMonitor = newReportCache[store.RunMonitor]()
		s.runs = newReportCache[store.RunList]()
		s.clients = newReportCache[store.ClientUsageReport]()
		s.agentRows = newReportCache[[]store.AgentRow]()
		s.limiter = newLoginLimiter()
	})
}

func (s *Server) usageCache() *reportCache[store.UsageReport] {
	s.state()
	return s.usage
}

func (s *Server) errorCache() *reportCache[store.ErrorReport] {
	s.state()
	return s.errors
}

func (s *Server) runtimeCache() *reportCache[store.RuntimeList] {
	s.state()
	return s.runtimes
}

func (s *Server) runsCache() *reportCache[store.RunList] {
	s.state()
	return s.runs
}

func (s *Server) monitorCache() *reportCache[store.RunMonitor] {
	s.state()
	return s.runMonitor
}

func (s *Server) clientCache() *reportCache[store.ClientUsageReport] {
	s.state()
	return s.clients
}

func (s *Server) agentsCache() *reportCache[[]store.AgentRow] {
	s.state()
	return s.agentRows
}

func (s *Server) loginLimiter() *loginLimiter {
	s.state()
	return s.limiter
}

func (s *Server) logger() *slog.Logger {
	if s != nil && s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

func (s *Server) authEnabled() bool {
	return s.Token != "" || len(s.Admins) > 0 || (s.OIDC != nil && s.OIDC.Enabled())
}

func (s *Server) passwordAuth() bool {
	return s.Token != "" || len(s.Admins) > 0
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/auth/config", s.authConfig)
	mux.HandleFunc("GET /api/auth/oidc/start", s.oidcStart)
	mux.HandleFunc("GET /api/auth/oidc/callback", s.oidcCallback)
	mux.HandleFunc("GET /api/overview", s.overview)
	mux.HandleFunc("GET /api/workspaces", s.workspaces)
	mux.HandleFunc("GET /api/projects", s.projects)
	mux.HandleFunc("GET /api/projects/{id}/progress", s.projectProgress)
	mux.HandleFunc("GET /api/agents", s.agents)
	mux.HandleFunc("GET /api/members/{id}", s.memberBoard)
	mux.HandleFunc("GET /api/members", s.members)
	mux.HandleFunc("GET /api/filter-options", s.filterOptions)
	mux.HandleFunc("GET /api/usage", s.usageReport)
	mux.HandleFunc("GET /api/errors", s.errorsReport)
	mux.HandleFunc("GET /api/runtimes", s.runtimesList)
	mux.HandleFunc("GET /api/daemon-versions", s.daemonVersions)
	mux.HandleFunc("GET /api/clients", s.clientsReport)
	mux.HandleFunc("GET /api/search", s.searchAll)
	mux.HandleFunc("GET /api/runs", s.runsList)
	mux.HandleFunc("GET /api/runs/{id}", s.runDetail)
	mux.HandleFunc("GET /api/runtimes/{id}", s.runtimeDetail)
	mux.HandleFunc("GET /api/me", s.me)
	mux.HandleFunc("GET /api/access", s.adminOnly(s.accessList))
	mux.HandleFunc("POST /api/access", s.adminWrite(ActionAccessAdd, s.addAccess))
	mux.HandleFunc("DELETE /api/access", s.adminWrite(ActionAccessDrop, s.deleteAccess))
	// 价目与别名都是治理数据：读也限平台管理员，与 ARCHITECTURE.md 的接口约定一致，
	// 前端价目页本来就在管理员导航里。
	mux.HandleFunc("GET /api/prices", s.adminOnly(s.prices))
	mux.HandleFunc("POST /api/prices", s.adminWrite(ActionPriceUpsert, s.upsertPrice))
	mux.HandleFunc("POST /api/prices/import", s.adminWrite(ActionPriceImport, s.importPrices))
	mux.HandleFunc("DELETE /api/prices", s.adminWrite(ActionPriceDelete, s.deletePrice))
	mux.HandleFunc("GET /api/prices/aliases", s.adminOnly(s.priceAliases))
	mux.HandleFunc("POST /api/prices/aliases", s.adminWrite(ActionPriceAliasUpsert, s.upsertPriceAlias))
	mux.HandleFunc("DELETE /api/prices/aliases", s.adminWrite(ActionPriceAliasDelete, s.deletePriceAlias))
	mux.HandleFunc("GET /api/prices/ignored", s.adminOnly(s.priceIgnores))
	mux.HandleFunc("POST /api/prices/ignored", s.adminWrite(ActionPriceIgnoreAdd, s.upsertPriceIgnore))
	mux.HandleFunc("DELETE /api/prices/ignored", s.adminWrite(ActionPriceIgnoreDelete, s.deletePriceIgnore))
	mux.HandleFunc("GET /api/audit", s.adminOnly(s.auditList))
	mux.HandleFunc("GET /api/audit/export", s.adminOnly(s.auditExport))
	// 运行监控视图：实例健康、队列压力与数据新鲜度，只读，仅平台管理员可见。
	mux.HandleFunc("GET /api/ops", s.adminOnly(s.ops))
	mux.HandleFunc("GET /api/monitor", s.adminOnly(s.monitor))
	mux.HandleFunc("POST /api/exports", s.recordExport)
	// 平台访问管理：数据与规则都在 Multica，看板只转发与审计。
	// AI 资源管理：目录与版本读取转发 Multica；平台停发/解除停发的双状态规则也在 Multica。
	// 技能分类：目录读取 + 平台侧维护，写操作先记 pending 审计再调上游。
	return s.withLocalization(s.withAuth(withCORS(mux)))
}

// health 不鉴权，只回状态，不把数据库原始错误回显给匿名调用方。
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.Ping(r.Context()); err != nil {
		s.logger().Error("health check failed", "component", "health", "db", "multica", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "degraded", "demo": s.Demo})
		return
	}
	if s.App != nil {
		if err := s.App.Ping(r.Context()); err != nil {
			s.logger().Error("health check failed", "component", "health", "db", "dashboard", "err", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "degraded", "demo": s.Demo})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "demo": s.Demo})
}

func parseDays(r *http.Request) int {
	n, _ := strconv.Atoi(r.URL.Query().Get("days"))
	return usage.ClampDays(n)
}

func (s *Server) Login(w http.ResponseWriter, r *http.Request) {
	if !s.authEnabled() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	limiter := s.loginLimiter()
	ip := applog.ClientIP(r)
	if wait := limiter.blocked(ip, time.Now()); wait > 0 {
		s.logger().Warn("login blocked", "reason", "too_many_failures", "remote_ip", ip, "retry_after_s", int(wait.Seconds())+1)
		s.audit(r, appdb.AuditEntry{Action: ActionLogin, Result: appdb.ResultFailed, Detail: "尝试过于频繁，已被暂时拒绝"})
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeHTTPError(w, r, "登录尝试过于频繁，请稍后再试", http.StatusTooManyRequests)
		return
	}
	if err := r.ParseForm(); err != nil {
		s.logger().Warn("login rejected", "reason", "bad_form", "remote_ip", ip)
		writeHTTPError(w, r, "登录表单格式不正确，请返回登录页重试", http.StatusBadRequest)
		return
	}
	user := strings.TrimSpace(r.FormValue("username"))
	pass := r.FormValue("password")
	if pass == "" {
		pass = r.FormValue("token")
	}
	entry := appdb.EntryPassword
	accessToken := ""
	if s.Token != "" && subtle.ConstantTimeCompare([]byte(pass), []byte(s.Token)) == 1 {
		// 共享令牌登录不接收用户名：用户名不再用于转发或审计归属。
		user = "token"
		entry = appdb.EntryToken
		accessToken = tokenFingerprint(s.Token)
	} else if !s.credentialsOK(user, pass) {
		limiter.fail(ip, time.Now())
		s.logger().Warn("login failed", "user", user, "remote_ip", ip)
		s.audit(r, appdb.AuditEntry{Action: ActionLogin, Actor: user, Entry: entry, Result: appdb.ResultFailed, Detail: "账号或密码不正确"})
		http.Redirect(w, r, "/login?error=1", http.StatusSeeOther)
		return
	}
	limiter.reset(ip)
	s.revokeCurrent(r, user)
	cookie, err := s.startSession(r, user, entry, appdb.RoleAdmin, accessToken)
	if err != nil {
		s.logger().Error("create session failed", "component", "auth", "err", err)
		s.audit(r, appdb.AuditEntry{Action: ActionLogin, Actor: user, Entry: entry, Result: appdb.ResultFailed, Detail: "登录状态保存失败"})
		writeHTTPError(w, r, "登录没有完成，请稍后重试；如果一直失败，请把出现时间提供给平台管理员", http.StatusServiceUnavailable)
		return
	}
	_ = applog.WithUser(r.Context(), user)
	s.logger().Info("login succeeded", "user", user, "remote_ip", ip)
	s.audit(r, appdb.AuditEntry{Action: ActionLogin, Actor: user, Entry: entry, Object: user, Detail: "登录成功，签发看板会话"})
	http.SetCookie(w, sessionCookie(r, cookie, int(s.sessionTTL().Seconds())))
	http.Redirect(w, r, safeNext(r.FormValue("next")), http.StatusSeeOther)
}

func (s *Server) Logout(w http.ResponseWriter, r *http.Request) {
	sess, err := s.loadSession(r)
	user := "unknown"
	entry := ""
	if err == nil {
		user = sess.User
		entry = sess.Entry
		if sess.ID != "" {
			s.revokeSession(r.Context(), sess.ID, user)
		}
	} else if requestToken(r) != "" && s.Token != "" && subtle.ConstantTimeCompare([]byte(requestToken(r)), []byte(s.Token)) == 1 {
		user = "token"
		entry = appdb.EntryToken
	}
	_ = applog.WithUser(r.Context(), user)
	s.logger().Info("logout", "user", user, "remote_ip", applog.ClientIP(r))
	s.audit(r, appdb.AuditEntry{Action: ActionLogout, Actor: user, Entry: entry, Object: user, Detail: "退出登录，会话已撤销"})
	http.SetCookie(w, expiredCookie(sessionCookieName))
	http.SetCookie(w, expiredCookie("dashboard_token"))
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) credentialsOK(user, pass string) bool {
	if s.Token != "" && subtle.ConstantTimeCompare([]byte(pass), []byte(s.Token)) == 1 {
		return true
	}
	for _, a := range s.Admins {
		userOK := subtle.ConstantTimeCompare([]byte(user), []byte(a.Username)) == 1
		passOK := subtle.ConstantTimeCompare([]byte(pass), []byte(a.Password)) == 1
		if userOK && passOK {
			return true
		}
	}
	return false
}

func (s *Server) withAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") || isPublicAPI(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if !s.authEnabled() {
			// 失败关闭：没配登录方式就不发业务数据。
			// 只有演示模式（内存样例数据，不连真库）保留免登录预览。
			if s.Demo {
				ctx := withSession(r.Context(), appdb.Session{Role: appdb.RoleAdmin, Entry: "demo"})
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "看板还没有配置登录方式，暂时无法使用。请联系部署维护人完成登录配置后重启。"})
			return
		}
		sess, ok := s.authenticate(w, r)
		if !ok {
			return
		}
		// Cookie 会话是浏览器隐式凭证：写请求必须同源，防 CSRF。
		// Bearer 令牌请求（sess.ID 为空）不会被浏览器自动携带，跳过。
		if sess.ID != "" && !isSafeMethod(r.Method) && !sameOrigin(r) {
			s.logger().Warn("cross-site write rejected", "component", "auth", "method", r.Method, "path", r.URL.Path, "origin", r.Header.Get("Origin"), "referer", r.Header.Get("Referer"))
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "跨站请求被拒绝，请从控制台页面重新操作"})
			return
		}
		ctx := withSession(r.Context(), sess)
		if sess.User != "" {
			ctx = applog.WithUser(ctx, sess.User)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func isPublicAPI(path string) bool {
	switch path {
	case "/api/health", "/api/auth/config", "/api/auth/oidc/start", "/api/auth/oidc/callback":
		return true
	default:
		return false
	}
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}

// sameOrigin 校验浏览器发起的写请求是否同源：优先看 Origin，其次 Referer。
// 两者都没有时（脚本 / curl 等非浏览器客户端）放行，避免误伤自动化。
func sameOrigin(r *http.Request) bool {
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		return originMatchesHost(r, origin)
	}
	if referer := strings.TrimSpace(r.Header.Get("Referer")); referer != "" {
		return originMatchesHost(r, referer)
	}
	return true
}

func originMatchesHost(r *http.Request, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	scheme := "http"
	if cookieSecure(r) {
		scheme = "https"
	}
	if !strings.EqualFold(u.Scheme, scheme) {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	for _, host := range strings.Split(r.Header.Get("X-Forwarded-Host"), ",") {
		if host = strings.TrimSpace(host); host != "" && strings.EqualFold(u.Host, host) {
			return true
		}
	}
	return false
}

func (s *Server) authConfig(w http.ResponseWriter, r *http.Request) {
	oidcPub := map[string]any{"enabled": false}
	if s.OIDC != nil {
		oidcPub = map[string]any{"enabled": s.OIDC.Enabled()}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"password": s.passwordAuth(),
		"oidc":     oidcPub,
	})
}

func actorFrom(r *http.Request) string {
	return actorFromContext(r.Context())
}

func actorFromContext(ctx context.Context) string {
	if sess, ok := sessionFrom(ctx); ok && sess.User != "" {
		return sess.User
	}
	return "unknown"
}
func bearer(h string) string {
	const p = "Bearer "
	if strings.HasPrefix(h, p) {
		return strings.TrimSpace(h[len(p):])
	}
	return ""
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		// 数据时效：所有接口都报数据生成时刻；/api/usage 命中缓存时会改成缓存时间。
		w.Header().Set("X-Generated-At", time.Now().UTC().Format(time.RFC3339))
		next.ServeHTTP(w, r)
	})
}

// writeHTTPError 写纯文本错误；登录接口不走 /api 本地化中间件，这里按请求头翻译固定文案。
func writeHTTPError(w http.ResponseWriter, r *http.Request, message string, status int) {
	if i18n.FromAcceptLanguage(r.Header.Get("Accept-Language")) == i18n.En {
		message = translateResponseString(message, false)
	}
	http.Error(w, message, status)
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	// 原始错误只进服务日志；界面看到的是「发生了什么、下一步怎么办」。
	applog.From(r.Context()).Error("api error",
		"err", err,
		"method", r.Method,
		"path", r.URL.Path,
		"user", actorFrom(r),
	)
	writeJSON(w, http.StatusInternalServerError, map[string]string{
		"error":      "服务暂时不可用，请稍后重试；如果一直失败，请联系平台管理员。",
		"request_id": applog.RequestIDFrom(r.Context()),
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(v)
}

// cookieSecure 判断浏览器到服务这一跳是不是 HTTPS；反代后面看 X-Forwarded-Proto。
func cookieSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func sessionCookie(r *http.Request, value string, maxAge int) *http.Cookie {
	if maxAge <= 0 {
		maxAge = int((12 * time.Hour).Seconds())
	}
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   cookieSecure(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	}
}

// stateCookie 存 OIDC 授权 state；MaxAge 为 0 时表示立即清除。
func stateCookie(r *http.Request, value string, ttl time.Duration) *http.Cookie {
	maxAge := -1
	if ttl > 0 {
		maxAge = int(ttl.Seconds())
	}
	return &http.Cookie{
		Name:     oidcStateCookie,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   cookieSecure(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	}
}

func expiredCookie(name string) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	}
}

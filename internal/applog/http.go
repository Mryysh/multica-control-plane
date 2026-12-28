package applog

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
)

const requestIDHeader = "X-Request-ID"

type userKey struct{}
type scopeKey struct{}

// scope 让后续中间件写入的 user 能被外层访问日志读到（Request 被 Clone 后仍共享指针）。
type scope struct {
	user string
}

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(p)
	w.bytes += n
	return n, err
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// WithUser 把已认证用户写入 context，供访问日志带上 user 字段。
func WithUser(ctx context.Context, user string) context.Context {
	if user == "" {
		return ctx
	}
	if s, ok := ctx.Value(scopeKey{}).(*scope); ok && s != nil {
		s.user = user
	}
	return context.WithValue(ctx, userKey{}, user)
}

func UserFrom(ctx context.Context) string {
	if s, ok := ctx.Value(scopeKey{}).(*scope); ok && s != nil && s.user != "" {
		return s.user
	}
	s, _ := ctx.Value(userKey{}).(string)
	return s
}

// HTTP 注入 request_id、捕获 panic，并按状态码打访问日志。
func HTTP(logger *slog.Logger, next http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rid := incomingRequestID(r.Header.Get(requestIDHeader))
		reqLog := logger.With(
			"request_id", rid,
			"component", "http",
		)
		w.Header().Set(requestIDHeader, rid)
		// 基础安全响应头：禁止 MIME 嗅探、禁止页面被嵌入，跨站跳转不带完整 Referer。
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		ctx := With(r.Context(), reqLog, rid)
		ctx = context.WithValue(ctx, scopeKey{}, &scope{})
		r = r.WithContext(ctx)

		defer func() {
			if rec := recover(); rec != nil {
				reqLog.Error("panic recovered",
					"panic", rec,
					"method", r.Method,
					"path", r.URL.Path,
					"stack", string(debug.Stack()),
				)
				http.Error(sw, `{"error":"internal server error"}`, http.StatusInternalServerError)
			}
			logAccess(reqLog, r, sw.status, sw.bytes, time.Since(start))
		}()

		next.ServeHTTP(sw, r)
	})
}

func logAccess(logger *slog.Logger, r *http.Request, status, bytes int, d time.Duration) {
	attrs := []any{
		"method", r.Method,
		"path", r.URL.Path,
		"status", status,
		"duration_ms", d.Milliseconds(),
		"bytes", bytes,
		"remote_ip", ClientIP(r),
	}
	if user := UserFrom(r.Context()); user != "" {
		attrs = append(attrs, "user", user)
	}
	switch {
	case status >= 500:
		logger.Error("http request", attrs...)
	case status >= 400:
		logger.Warn("http request", attrs...)
	case quietPath(r.URL.Path):
		logger.Debug("http request", attrs...)
	default:
		logger.Info("http request", attrs...)
	}
}

func quietPath(path string) bool {
	switch path {
	case "/api/health", "/styles.css", "/app.js", "/favicon.ico":
		return true
	default:
		return false
	}
}

func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if i := strings.IndexByte(xff, ','); i >= 0 {
			return strings.TrimSpace(xff[:i])
		}
		return strings.TrimSpace(xff)
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func incomingRequestID(got string) string {
	got = strings.TrimSpace(got)
	if got == "" || len(got) > 128 {
		return newRequestID()
	}
	for _, c := range got {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			continue
		}
		return newRequestID()
	}
	return got
}

func newRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return hex.EncodeToString([]byte(time.Now().UTC().Format("150405.000000000")))
	}
	return hex.EncodeToString(b[:])
}

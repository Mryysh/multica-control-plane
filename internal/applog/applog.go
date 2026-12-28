// Package applog 提供看板进程的结构化运行时日志。
// 只用标准库 slog，便于本地 text 阅读和生产 JSON 采集。
package applog

import (
	"context"
	"io"
	"log/slog"
	"net/url"
	"os"
	"strings"
)

const ServiceName = "github.com/mryysh/multica-control-plane"

type ctxKey struct{}

type ctxValue struct {
	logger    *slog.Logger
	requestID string
}

// New 按级别和格式构造根 logger，并带上 service 字段。
func New(level, format string) *slog.Logger {
	return NewWriter(os.Stderr, level, format)
}

// NewWriter 便于测试注入缓冲区。
func NewWriter(w io.Writer, level, format string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: ParseLevel(level)}
	var h slog.Handler
	if strings.EqualFold(strings.TrimSpace(format), "json") {
		h = slog.NewJSONHandler(w, opts)
	} else {
		h = slog.NewTextHandler(w, opts)
	}
	return slog.New(h).With("service", ServiceName)
}

func ParseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// With 把 request 级 logger 放进 context。
func With(ctx context.Context, logger *slog.Logger, requestID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, ctxKey{}, ctxValue{logger: logger, requestID: requestID})
}

func From(ctx context.Context) *slog.Logger {
	if ctx != nil {
		if v, ok := ctx.Value(ctxKey{}).(ctxValue); ok && v.logger != nil {
			return v.logger
		}
	}
	return slog.Default()
}

func RequestIDFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(ctxKey{}).(ctxValue); ok {
		return v.requestID
	}
	return ""
}

// DSNTarget 只保留 user@host/db，去掉密码，供连接成功/失败日志使用。
func DSNTarget(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "invalid_dsn"
	}
	db := strings.TrimPrefix(u.Path, "/")
	if i := strings.IndexByte(db, '/'); i >= 0 {
		db = db[:i]
	}
	user := ""
	if u.User != nil {
		user = u.User.Username()
	}
	if user == "" {
		if db == "" {
			return u.Host
		}
		return u.Host + "/" + db
	}
	if db == "" {
		return user + "@" + u.Host
	}
	return user + "@" + u.Host + "/" + db
}

// RedactDSN 把 URL 密码替换成 ***，避免误把完整连接串打进日志。
func RedactDSN(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" {
		return "redacted"
	}
	if u.User != nil {
		if _, ok := u.User.Password(); ok {
			u.User = url.UserPassword(u.User.Username(), "redacted")
		}
	}
	return u.String()
}

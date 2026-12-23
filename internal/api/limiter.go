package api

import (
	"sync"
	"time"
)

// 账号密码登录的失败退避：同一 IP 在窗口内失败到上限后，先禁止再试。
const (
	loginFailureWindow = 10 * time.Minute
	maxLoginFailures   = 5
)

// loginLimiter 记录每个 IP 最近的失败时间，防口令被慢慢试。
type loginLimiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{failures: map[string][]time.Time{}}
}

// blocked 返回该 IP 还需等待多久才能再试；0 表示可以试。
func (l *loginLimiter) blocked(ip string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	kept := l.prune(ip, now)
	if len(kept) < maxLoginFailures {
		return 0
	}
	return kept[0].Add(loginFailureWindow).Sub(now)
}

func (l *loginLimiter) fail(ip string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failures[ip] = append(l.prune(ip, now), now)
}

func (l *loginLimiter) reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, ip)
}

// prune 丢掉窗口外的记录，返回窗口内的时间序列；表过大时整体清空，避免无界增长。
func (l *loginLimiter) prune(ip string, now time.Time) []time.Time {
	if len(l.failures) > 10000 {
		l.failures = map[string][]time.Time{}
		return nil
	}
	kept := make([]time.Time, 0, len(l.failures[ip]))
	for _, at := range l.failures[ip] {
		if now.Sub(at) < loginFailureWindow {
			kept = append(kept, at)
		}
	}
	if len(kept) == 0 {
		delete(l.failures, ip)
	} else {
		l.failures[ip] = kept
	}
	return kept
}

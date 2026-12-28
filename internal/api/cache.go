package api

import (
	"context"
	"sync"
	"time"
)

// reportCacheTTL 是 /api/usage 与 /api/errors 的进程内缓存时长：同一窗口 60 秒内复用同一份结果。
const reportCacheTTL = 60 * time.Second

// reportCache 按 days 缓存只读报表。同一 key 的并发请求在 entry 上排队，
// 后来者拿到前一个刚查好的结果，等于把并发合并成一次查询（singleflight）。
type reportCache[T any] struct {
	mu      sync.Mutex
	entries map[string]*reportEntry[T]
}

type reportEntry[T any] struct {
	mu   sync.Mutex
	at   time.Time
	data T
	ok   bool
}

func newReportCache[T any]() *reportCache[T] {
	return &reportCache[T]{entries: map[string]*reportEntry[T]{}}
}

// get 返回缓存命中或新查的报表，以及这份数据生成的时间。bypass 为真（顶栏刷新）时强制重查。
func (c *reportCache[T]) get(ctx context.Context, key string, bypass bool, load func(context.Context) (T, error)) (T, time.Time, error) {
	entry := c.entry(key)
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if !bypass && entry.ok && time.Since(entry.at) < reportCacheTTL {
		return entry.data, entry.at, nil
	}
	data, err := load(ctx)
	if err != nil {
		var zero T
		return zero, time.Time{}, err
	}
	at := time.Now()
	entry.data, entry.at, entry.ok = data, at, true
	return data, at, nil
}

// invalidate 让所有窗口的缓存失效。价目或别名写操作会改变费用估算与未映射清单，
// 其他人的页面不该再看到 60 秒前的旧结果。
func (c *reportCache[T]) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = map[string]*reportEntry[T]{}
}

func (c *reportCache[T]) entry(key string) *reportEntry[T] {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry := c.entries[key]
	if entry == nil {
		entry = &reportEntry[T]{}
		c.entries[key] = entry
	}
	return entry
}

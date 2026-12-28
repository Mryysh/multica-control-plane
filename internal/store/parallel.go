package store

import (
	"context"
	"sync"
)

// runParallel 并发执行互不依赖的查询，最多 limit 个同时进行（连接池 MaxConns=8，留出余量）。
// 首个错误即取消其余查询并返回该错误。
func runParallel(ctx context.Context, limit int, fns ...func(context.Context) error) error {
	if limit < 1 {
		limit = 1
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	sem := make(chan struct{}, limit)
	errs := make(chan error, len(fns))
	var wg sync.WaitGroup
	for _, fn := range fns {
		wg.Add(1)
		go func(fn func(context.Context) error) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			if err := fn(ctx); err != nil {
				errs <- err
				cancel()
			}
		}(fn)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		return err
	}
	return nil
}

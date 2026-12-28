package api

import (
	"context"
	"net/http"
	"time"

	"github.com/mryysh/multica-control-plane/internal/store"
)

// monitor 是运维页的实时监控：窗口内运行量、失败率与耗时分位。
// 默认 7 天（运维看的是近期质量），与统计页的 30 天默认分开。
func (s *Server) monitor(w http.ResponseWriter, r *http.Request) {
	days := 7
	if r.URL.Query().Get("days") != "" {
		days = parseDays(r)
	}
	bypass := r.URL.Query().Get("refresh") != ""
	data, at, err := s.monitorCache().get(r.Context(), daysCacheKey(days), bypass, func(ctx context.Context) (store.RunMonitor, error) {
		return s.Store.Monitor(ctx, days)
	})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	w.Header().Set("X-Generated-At", at.UTC().Format(time.RFC3339))
	writeJSON(w, http.StatusOK, data)
}

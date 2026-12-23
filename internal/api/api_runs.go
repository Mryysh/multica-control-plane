package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/mryysh/multica-control-plane/internal/store"
)

// runsList 是「运行记录」页的数据：窗口内有运行记录的任务列表。
func (s *Server) runsList(w http.ResponseWriter, r *http.Request) {
	days := parseDays(r)
	bypass := r.URL.Query().Get("refresh") != ""
	data, at, err := s.runsCache().get(r.Context(), daysCacheKey(days), bypass, func(ctx context.Context) (store.RunList, error) {
		return s.Store.Runs(ctx, days)
	})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	w.Header().Set("X-Generated-At", at.UTC().Format(time.RFC3339))
	writeJSON(w, http.StatusOK, data)
}

// runDetail 返回单个任务在窗口内的运行记录与费用明细；点开弹窗时才查。
func (s *Server) runDetail(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.RunDetail(r.Context(), r.PathValue("id"), parseDays(r))
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "任务不存在"})
		return
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

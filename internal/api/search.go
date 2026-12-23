package api

// 全局搜索：只读查询，走登录态，不碰业务写路径。

import (
	"net/http"
	"strings"

	"github.com/mryysh/multica-control-plane/internal/store"
)

// searchAll 供命令面板使用：按名称匹配，每类最多 5 条。
func (s *Server) searchAll(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"items": []store.SearchHit{}})
		return
	}
	items, err := s.Store.Search(r.Context(), q, 5)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

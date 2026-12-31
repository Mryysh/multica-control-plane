package api

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"net/http"

	"github.com/mryysh/multica-control-plane/internal/appdb"
	"github.com/mryysh/multica-control-plane/internal/store"
)

var reportUUIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// 工作区 ID：真实库为 UUID；演示数据使用 ws-* 标识。
var reportWorkspacePattern = regexp.MustCompile(`^(?:[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}|ws-[a-z0-9-]+)$`)

// parseReportFilter 读取并校验统计页的项目 / 归属筛选参数；非法值返回 400。
func parseReportFilter(w http.ResponseWriter, r *http.Request) (store.ReportFilter, bool) {
	q := r.URL.Query()
	f := store.ReportFilter{
		ProjectID:   strings.TrimSpace(q.Get("project_id")),
		SquadID:     strings.TrimSpace(q.Get("squad_id")),
		WorkspaceID: strings.TrimSpace(q.Get("workspace_id")),
	}
	if f.ProjectID != "" && !reportUUIDPattern.MatchString(f.ProjectID) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "项目参数无效"})
		return f, false
	}
	if f.SquadID != "" && f.SquadID != store.StandaloneSquad && !reportUUIDPattern.MatchString(f.SquadID) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "归属参数无效"})
		return f, false
	}
	if f.WorkspaceID != "" && !reportWorkspacePattern.MatchString(f.WorkspaceID) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "工作区参数无效"})
		return f, false
	}
	return f, true
}

func reportCacheKey(days int, filter store.ReportFilter) string {
	return fmt.Sprintf("%d|%s|%s|%s", days, filter.ProjectID, filter.SquadID, filter.WorkspaceID)
}

func daysCacheKey(days int) string { return fmt.Sprintf("%d", days) }

func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	days := parseDays(r)
	data, err := s.Store.Overview(r.Context(), days)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) workspaces(w http.ResponseWriter, r *http.Request) {
	days := parseDays(r)
	data, err := s.Store.Workspaces(r.Context(), days)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": data, "active_window_days": days})
}

func (s *Server) projects(w http.ResponseWriter, r *http.Request) {
	days := parseDays(r)
	data, err := s.Store.Projects(r.Context(), days)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": data, "active_window_days": days})
}

func (s *Server) projectProgress(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.ProjectProgress(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "项目不存在"})
		return
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// agents 是「智能体运营档案」页数据：基础信息 + 窗口内运行/费用指标 + 绑定资产。
// 与其它报表共用 60 秒进程内缓存，顶栏刷新时带 refresh 绕过。
func (s *Server) agents(w http.ResponseWriter, r *http.Request) {
	days := parseDays(r)
	bypass := r.URL.Query().Get("refresh") != ""
	data, at, err := s.agentsCache().get(r.Context(), daysCacheKey(days), bypass, func(ctx context.Context) ([]store.AgentRow, error) {
		return s.Store.Agents(ctx, days)
	})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	w.Header().Set("X-Generated-At", at.UTC().Format(time.RFC3339))
	writeJSON(w, http.StatusOK, map[string]any{"items": data, "active_window_days": days})
}

func (s *Server) members(w http.ResponseWriter, r *http.Request) {
	days := parseDays(r)
	data, err := s.Store.Members(r.Context(), days)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) memberBoard(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.MemberBoard(r.Context(), r.PathValue("id"), parseDays(r))
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "成员不存在"})
		return
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) usageReport(w http.ResponseWriter, r *http.Request) {
	days := parseDays(r)
	filter, ok := parseReportFilter(w, r)
	if !ok {
		return
	}
	cache := s.usageCache()
	bypass := r.URL.Query().Get("refresh") != ""
	data, at, err := cache.get(r.Context(), reportCacheKey(days, filter), bypass, func(ctx context.Context) (store.UsageReport, error) {
		return s.Store.Usage(ctx, days, filter)
	})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	// 数据时效：带缓存的接口要告诉看的人这份数据是什么时候算的。
	data.GeneratedAt = at
	w.Header().Set("X-Generated-At", at.UTC().Format(time.RFC3339))
	writeJSON(w, http.StatusOK, data)
}

// errorsReport 是「错误」页的数据；与 /api/usage 各自缓存，互不为对方多跑查询。
func (s *Server) errorsReport(w http.ResponseWriter, r *http.Request) {
	days := parseDays(r)
	filter, ok := parseReportFilter(w, r)
	if !ok {
		return
	}
	cache := s.errorCache()
	bypass := r.URL.Query().Get("refresh") != ""
	data, at, err := cache.get(r.Context(), reportCacheKey(days, filter), bypass, func(ctx context.Context) (store.ErrorReport, error) {
		return s.Store.Errors(ctx, days, filter)
	})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	data.GeneratedAt = at
	w.Header().Set("X-Generated-At", at.UTC().Format(time.RFC3339))
	writeJSON(w, http.StatusOK, data)
}

// filterOptions 返回用量 / 错误页顶部筛选的项目与小队列。
func (s *Server) filterOptions(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.FilterOptions(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// runtimesList 与统计页同一套窗口与缓存；单条详情不缓存，查询量小、时效要跟上。
func (s *Server) runtimesList(w http.ResponseWriter, r *http.Request) {
	days := parseDays(r)
	bypass := r.URL.Query().Get("refresh") != ""
	data, at, err := s.runtimeCache().get(r.Context(), daysCacheKey(days), bypass, func(ctx context.Context) (store.RuntimeList, error) {
		return s.Store.Runtimes(ctx, days)
	})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	w.Header().Set("X-Generated-At", at.UTC().Format(time.RFC3339))
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) runtimeDetail(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.RuntimeDetail(r.Context(), r.PathValue("id"), parseDays(r))
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "运行时不存在"})
		return
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// clientsReport 是「客户端」页数据：窗口内活跃成员、端与版本构成、成员活跃与探活情况。
func (s *Server) clientsReport(w http.ResponseWriter, r *http.Request) {
	days := parseDays(r)
	cache := s.clientCache()
	bypass := r.URL.Query().Get("refresh") != ""
	data, at, err := cache.get(r.Context(), daysCacheKey(days), bypass, func(ctx context.Context) (store.ClientUsageReport, error) {
		return s.Store.ClientUsage(ctx, days)
	})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	data.GeneratedAt = at
	w.Header().Set("X-Generated-At", at.UTC().Format(time.RFC3339))
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r.Context())
	role := sess.Role
	if role == "" {
		role = appdb.RoleOperator
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"user":       actorFrom(r),
		"role":       string(role),
		"role_label": role.Label(),
		"entry":      sess.Entry,
	})
}

// ── 访问名单 ───────────────────────────────────────────────
//
// 谁能进管理后台：
//   - Multica 平台管理员自动可进，不需要加入名单；
//   - 其余人按「只读访问名单」放行：环境变量 OIDC_ALLOWED_EMAILS（启动兜底）
//     ∪ 看板库 access_user（页面自助维护，登录时读库，改完即时生效）。
//
// 名单为空时默认拒绝 OIDC 登录——控制台默认不对外开放，必须先显式加入名单。
// 加人不重启服务。

package api

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mryysh/multica-control-plane/internal/appdb"
	"github.com/mryysh/multica-control-plane/internal/applog"
	"github.com/mryysh/multica-control-plane/internal/i18n"
)

// 统一审计的动作目录。前端筛选、文档和测试都用这一份，避免各写一套字符串。
const (
	ActionLogin             = "auth.login"
	ActionLogout            = "auth.logout"
	ActionExport            = "export.csv"
	ActionAccessAdd         = "access.add"
	ActionAccessDrop        = "access.remove"
	ActionPriceUpsert       = "price.upsert"
	ActionPriceDelete       = "price.delete"
	ActionPriceImport       = "price.import"
	ActionPriceAliasUpsert  = "price.alias.upsert"
	ActionPriceAliasDelete  = "price.alias.delete"
	ActionPriceIgnoreAdd    = "price.ignore.add"
	ActionPriceIgnoreDelete = "price.ignore.delete"
)

var auditActions = []map[string]string{
	{"code": ActionLogin, "label": "登录"},
	{"code": ActionLogout, "label": "退出登录"},
	{"code": ActionExport, "label": "导出数据"},
	{"code": ActionAccessAdd, "label": "加入访问名单"},
	{"code": ActionAccessDrop, "label": "移出访问名单"},
	{"code": ActionPriceUpsert, "label": "保存价目"},
	{"code": ActionPriceDelete, "label": "删除价目"},
	{"code": ActionPriceImport, "label": "导入价目"},
	{"code": ActionPriceAliasUpsert, "label": "保存价目别名"},
	{"code": ActionPriceAliasDelete, "label": "解除价目别名"},
	{"code": ActionPriceIgnoreAdd, "label": "标记不计价"},
	{"code": ActionPriceIgnoreDelete, "label": "恢复计价"},
}

// audit 写一条审计。调用方只填业务字段；操作人、入口、request_id、IP 从这里补齐。
// 审计写失败不影响已完成的业务操作，但必须留下错误日志。
func (s *Server) audit(r *http.Request, e appdb.AuditEntry) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
	defer cancel()

	e = s.auditDefaults(r, e)
	if _, err := s.db().AppendAudit(ctx, e); err != nil {
		s.logger().Error("append audit failed",
			"component", "audit",
			"action", e.Action,
			"actor", e.Actor,
			"request_id", e.RequestID,
			"err", err,
		)
	}
}

// auditDefaults 补齐审计里由请求上下文决定的字段：
// 真实操作人、角色、入口、request_id、来源 IP、原因与时间。
func (s *Server) auditDefaults(r *http.Request, e appdb.AuditEntry) appdb.AuditEntry {
	if e.Actor == "" {
		e.Actor = actorFromContext(r.Context())
	}
	if e.ActorRole == "" {
		e.ActorRole = roleFrom(r.Context())
	}
	if e.Entry == "" {
		e.Entry = entryFrom(r.Context())
	}
	if e.RequestID == "" {
		e.RequestID = applog.RequestIDFrom(r.Context())
	}
	if e.RemoteIP == "" {
		e.RemoteIP = applog.ClientIP(r)
	}
	if e.Reason == "" {
		e.Reason = auditReason(r)
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = s.clock()
	}
	if e.Result == "" {
		e.Result = appdb.ResultSuccess
	}
	return e
}

// auditReason 读可选的 X-Audit-Reason 头（管理操作填原因用），限长避免污染审计。
func auditReason(r *http.Request) string {
	raw := strings.TrimSpace(r.Header.Get("X-Audit-Reason"))
	if raw == "" {
		return ""
	}
	// 浏览器只能发送 ISO-8859-1 header；Dashboard 对中文原因做百分号编码。
	// 兼容旧客户端直接发送 UTF-8 的原始文本（解码失败时保留原值）。
	if decoded, err := url.PathUnescape(raw); err == nil {
		raw = decoded
	}
	if runes := []rune(raw); len(runes) > 200 {
		return string(runes[:200])
	}
	return raw
}

func auditQueryFrom(r *http.Request) appdb.AuditQuery {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	return appdb.ClampAuditQuery(appdb.AuditQuery{
		Days:   parseDays(r),
		Action: r.URL.Query().Get("action"),
		Result: r.URL.Query().Get("result"),
		Actor:  r.URL.Query().Get("actor"),
		Q:      r.URL.Query().Get("q"),
		Limit:  limit,
		Offset: offset,
	})
}

// auditList 是审计查询接口，只有平台管理员能看。
func (s *Server) auditList(w http.ResponseWriter, r *http.Request) {
	q := auditQueryFrom(r)
	page, err := s.db().AuditLog(r.Context(), q)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":   page.Items,
		"total":   page.Total,
		"limit":   page.Limit,
		"offset":  page.Offset,
		"counts":  page.Counts,
		"actions": auditActions,
	})
}

// auditExport 导出当前筛选条件下的全部审计，而不是当前分页窗口。
func (s *Server) auditExport(w http.ResponseWriter, r *http.Request) {
	q := auditQueryFrom(r)
	q.Limit = 200
	q.Offset = 0

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="audit-%s.csv"`, time.Now().UTC().Format("20060102")))
	_, _ = w.Write([]byte("\xEF\xBB\xBF"))
	headers := []string{"操作", "操作内容", "操作人", "操作入口", "IP 地址", "操作时间", "结果", "原因", "请求编号", "详情"}
	localize := i18n.FromContext(r.Context()) == i18n.En
	if localize {
		headers = []string{"Action", "Target", "Actor", "Entry point", "IP address", "Time", "Result", "Reason", "Request ID", "Detail"}
	}
	cw := csv.NewWriter(w)
	_ = cw.Write(headers)
	rows := 0
	for {
		page, err := s.db().AuditLog(r.Context(), q)
		if err != nil {
			// 已经写出的部分不能撤回；记录错误并停止继续写。
			s.logger().Error("audit export failed", "component", "audit", "offset", q.Offset, "err", err)
			break
		}
		for _, e := range page.Items {
			object, detail := e.Object, e.Detail
			if localize {
				object = translateResponseString(object, s.Demo)
				detail = translateResponseString(detail, s.Demo)
			}
			_ = cw.Write([]string{
				e.Action,
				object,
				e.Actor,
				e.Entry,
				e.RemoteIP,
				e.CreatedAt.Format(time.RFC3339),
				e.Result,
				e.Reason,
				e.RequestID,
				detail,
			})
			rows++
		}
		if len(page.Items) == 0 || q.Offset+len(page.Items) >= page.Total {
			break
		}
		q.Offset += len(page.Items)
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		s.logger().Error("audit export write failed", "component", "audit", "err", err)
		return
	}
	s.audit(r, appdb.AuditEntry{Action: ActionExport, Object: "操作日志", Detail: fmt.Sprintf("%d 行", rows)})
}

// recordExport 记录一次前端导出。CSV 在浏览器里生成，服务端只能采信这次上报；
// 能导出哪些数据仍由各读接口的权限决定，这里不改数据、不发文件。
func (s *Server) recordExport(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Page   string `json:"page"`
		Detail string `json:"detail"`
		Rows   int    `json:"rows"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "导出记录格式不正确"})
		return
	}
	target := truncateRunes(strings.TrimSpace(body.Page), 120)
	if target == "" {
		target = "未命名导出"
	}
	detail := truncateRunes(strings.TrimSpace(body.Detail), 200)
	if body.Rows > 0 {
		if detail != "" {
			detail += " · "
		}
		detail += fmt.Sprintf("%d 行", body.Rows)
	}
	s.audit(r, appdb.AuditEntry{
		Action: ActionExport,
		Object: target,
		Detail: detail,
		Result: appdb.ResultSuccess,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"recorded": true})
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

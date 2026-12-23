package api

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"encoding/json"
	"net/http"

	"github.com/mryysh/multica-control-plane/internal/appdb"
	"github.com/mryysh/multica-control-plane/internal/applog"
	"github.com/mryysh/multica-control-plane/internal/usage"
)

// LoadPriceOverlay 从看板库读取全部价目、别名与不计价清单并注入 usage 包。
// 启动时调用一次；每次价目、别名或不计价清单写操作后再次调用。
// 返回载入的价目条数，以及这次是否成功。App 为 nil 时清空 overlay，视为成功（0 条）。
func (s *Server) LoadPriceOverlay(ctx context.Context) (int, bool) {
	if s.App == nil {
		usage.SetPriceOverlay(usage.PriceOverlay{})
		return 0, true
	}
	prices, err := s.App.Prices(ctx, "")
	if err != nil {
		s.logger().Warn("load price overlay failed", "component", "prices", "err", err)
		return 0, false
	}
	aliases, err := s.App.PriceAliases(ctx)
	if err != nil {
		s.logger().Warn("load price aliases failed", "component", "prices", "err", err)
		return 0, false
	}
	ignores, err := s.App.PriceIgnores(ctx)
	if err != nil {
		s.logger().Warn("load price ignores failed", "component", "prices", "err", err)
		return 0, false
	}
	o := usage.PriceOverlay{
		Rates:   make(map[string]usage.Rate, len(prices)),
		Free:    map[string]struct{}{},
		Aliases: make(map[string]string, len(aliases)),
		Ignored: make(map[string]struct{}, len(ignores)),
	}
	for _, p := range prices {
		o.Rates[p.Key] = usage.Rate{Input: p.Input, Output: p.Output, CacheRead: p.CacheRead, CacheWrite: p.CacheWrite}
		if p.IsFree {
			o.Free[p.Key] = struct{}{}
		}
	}
	for _, a := range aliases {
		o.Aliases[a.UsageKey] = a.PriceKey
	}
	for _, g := range ignores {
		o.Ignored[g.UsageKey] = struct{}{}
	}
	usage.SetPriceOverlay(o)
	// 价目或别名变了，费用估算与未映射清单跟着变：让用量与智能体档案缓存失效。
	s.usageCache().invalidate()
	s.agentsCache().invalidate()
	s.logger().Info("price overlay loaded", "component", "prices", "entries", len(o.Rates), "free", len(o.Free), "aliases", len(o.Aliases), "ignored", len(o.Ignored))
	return len(o.Rates), true
}

func (s *Server) prices(w http.ResponseWriter, r *http.Request) {
	if s.App == nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []appdb.Price{}})
		return
	}
	// 界面已改为前端过滤，这里固定取全量：选别名目标与判断「同名价目行」都要看全表。
	items, err := s.App.Prices(r.Context(), "")
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) upsertPrice(w http.ResponseWriter, r *http.Request) {
	if s.App == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "看板数据服务未配置，暂时不能维护价目"})
		return
	}
	var p appdb.Price
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求内容格式不正确，请刷新页面后重试"})
		return
	}
	before, existed := s.priceByKey(r.Context(), p.Key)
	p.UpdatedBy = actorFrom(r)
	got, err := s.App.UpsertPrice(r.Context(), p)
	if errors.Is(err, appdb.ErrInvalidPriceKey) {
		s.audit(r, appdb.AuditEntry{Action: ActionPriceUpsert, Object: p.Key, Result: appdb.ResultFailed, Detail: "价目名称不合法"})
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "价目名称不合法：不能为空、不能包含换行等控制字符，长度不超过 128。"})
		return
	}
	if errors.Is(err, appdb.ErrInvalidPriceValue) {
		s.audit(r, appdb.AuditEntry{Action: ActionPriceUpsert, Object: p.Key, Result: appdb.ResultFailed, Detail: "价目数值不合法"})
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "单价必须是不小于 0 的数字，且不超过 10000（USD / 百万 Token）。请检查是否填了负数或单位。"})
		return
	}
	if errors.Is(err, appdb.ErrFreePriceNotZero) {
		s.audit(r, appdb.AuditEntry{Action: ActionPriceUpsert, Object: p.Key, Result: appdb.ResultFailed, Detail: "标了免费却填了非 0 单价"})
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "标了「免费」的行，四段单价必须都是 0。请取消勾选后再填单价。"})
		return
	}
	if err != nil {
		s.audit(r, appdb.AuditEntry{Action: ActionPriceUpsert, Object: p.Key, Result: appdb.ResultFailed, Detail: "操作记录保存失败"})
		writeErr(w, r, err)
		return
	}
	s.LoadPriceOverlay(r.Context())
	var beforeState any
	if existed {
		beforeState = before
	}
	s.audit(r, appdb.AuditEntry{
		Action: ActionPriceUpsert,
		Object: got.Key,
		Before: beforeState,
		After:  got,
		Detail: "保存模型价目；新的估算费用立即生效",
	})
	applog.From(r.Context()).Info("price upserted",
		"component", "prices", "key", got.Key, "actor", actorFrom(r))
	writeJSON(w, http.StatusOK, got)
}

func (s *Server) deletePrice(w http.ResponseWriter, r *http.Request) {
	if s.App == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "看板数据服务未配置，暂时不能维护价目"})
		return
	}
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	if !appdb.ValidPriceKey(key) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "价目名称不合法，请刷新页面后重试"})
		return
	}
	before, existed := s.priceByKey(r.Context(), key)
	if err := s.App.DeletePrice(r.Context(), key); err != nil {
		if errors.Is(err, appdb.ErrPriceInUse) {
			refs := 0
			if items, e := s.App.PriceAliases(r.Context()); e == nil {
				for _, a := range items {
					if a.PriceKey == key {
						refs++
					}
				}
			}
			s.audit(r, appdb.AuditEntry{Action: ActionPriceDelete, Object: key, Result: appdb.ResultFailed, Detail: "价目仍被别名引用，拒绝删除"})
			writeJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("有 %d 条别名指向「%s」，删掉这一行会让它们失去价目、费用掉回 0。请先在「别名映射」里解除或改绑。", refs, key)})
			return
		}
		s.audit(r, appdb.AuditEntry{Action: ActionPriceDelete, Object: key, Result: appdb.ResultFailed, Detail: "操作记录保存失败"})
		writeErr(w, r, err)
		return
	}
	s.LoadPriceOverlay(r.Context())
	var beforeState any
	if existed {
		beforeState = before
	}
	s.audit(r, appdb.AuditEntry{
		Action: ActionPriceDelete,
		Object: key,
		Before: beforeState,
		Detail: "删除模型价目；之后优先使用 Multica 官方价，其余型号按价目表估算",
	})
	applog.From(r.Context()).Info("price deleted",
		"component", "prices", "key", key, "actor", actorFrom(r))
	writeJSON(w, http.StatusOK, map[string]string{"deleted": key})
}

// priceByKey 取单条价目，写审计的前后状态用。读不到时按「不存在」处理。
func (s *Server) priceByKey(ctx context.Context, key string) (appdb.Price, bool) {
	key = strings.TrimSpace(key)
	if s.App == nil || key == "" {
		return appdb.Price{}, false
	}
	items, err := s.App.Prices(ctx, key)
	if err != nil {
		return appdb.Price{}, false
	}
	for _, p := range items {
		if p.Key == key {
			return p, true
		}
	}
	return appdb.Price{}, false
}

// importPrices 接受批量价目（JSON 数组或 {prices: [...]}），
// 用于导入离线生成的 OpenRouter 快照。
func (s *Server) importPrices(w http.ResponseWriter, r *http.Request) {
	if s.App == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "看板数据服务未配置，暂时不能导入价目"})
		return
	}
	var body struct {
		Prices []appdb.Price `json:"prices"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "导入内容格式不正确，请检查 JSON 后重试"})
		return
	}
	if len(body.Prices) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "导入内容里没有价目，请检查文件后重试"})
		return
	}
	beforeTotal := 0
	if items, err := s.App.Prices(r.Context(), ""); err == nil {
		beforeTotal = len(items)
	}
	res, err := s.App.ImportPrices(r.Context(), body.Prices, actorFrom(r))
	if err != nil {
		s.audit(r, appdb.AuditEntry{
			Action: ActionPriceImport,
			Result: appdb.ResultFailed,
			Detail: fmt.Sprintf("导入 %d 条价目失败，已回滚", len(body.Prices)),
		})
		writeErr(w, r, err)
		return
	}
	s.LoadPriceOverlay(r.Context())
	afterTotal := beforeTotal + res.Imported
	if items, err := s.App.Prices(r.Context(), ""); err == nil {
		afterTotal = len(items)
	}
	s.audit(r, appdb.AuditEntry{
		Action: ActionPriceImport,
		Object: fmt.Sprintf("%d 条价目", res.Imported),
		Before: map[string]int{"price_rows": beforeTotal},
		After:  map[string]int{"price_rows": afterTotal, "imported": res.Imported, "skipped": len(res.Skipped)},
		Detail: fmt.Sprintf("批量导入 %d 条，跳过 %d 条", res.Imported, len(res.Skipped)),
	})
	applog.From(r.Context()).Info("prices imported",
		"component", "prices", "count", res.Imported, "skipped", len(res.Skipped), "actor", actorFrom(r))
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) priceAliases(w http.ResponseWriter, r *http.Request) {
	if s.App == nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []appdb.PriceAlias{}})
		return
	}
	items, err := s.App.PriceAliases(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// upsertPriceAlias 把一个用量名绑到一条已经存在的价目行上（或改绑）。
// 绑定是人工决定：服务端不替管理员猜「这个名字大概是哪个型号」。
func (s *Server) upsertPriceAlias(w http.ResponseWriter, r *http.Request) {
	if s.App == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "看板数据服务未配置，暂时不能维护别名"})
		return
	}
	var a appdb.PriceAlias
	if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求内容格式不正确，请刷新页面后重试"})
		return
	}
	before, existed := s.priceAliasByUsageKey(r.Context(), a.UsageKey)
	a.CreatedBy = actorFrom(r)
	got, err := s.App.UpsertPriceAlias(r.Context(), a)
	switch {
	case errors.Is(err, appdb.ErrInvalidAlias):
		s.audit(r, appdb.AuditEntry{Action: ActionPriceAliasUpsert, Object: a.UsageKey, Result: appdb.ResultFailed, Detail: "别名两端不合法"})
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "别名不合法：用量名与价目名称都不能为空、不能包含换行等控制字符、长度不超过 128，且不能是同一个名字。"})
		return
	case errors.Is(err, appdb.ErrAliasTargetMissing):
		s.audit(r, appdb.AuditEntry{Action: ActionPriceAliasUpsert, Object: a.UsageKey, Result: appdb.ResultFailed, Detail: "别名指向的价目行不存在"})
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("价目「%s」还不存在，请先在价目表里新增这一行，再把它绑给用量名。", strings.TrimSpace(a.PriceKey))})
		return
	case errors.Is(err, appdb.ErrAliasSourcePriced):
		s.audit(r, appdb.AuditEntry{Action: ActionPriceAliasUpsert, Object: a.UsageKey, Result: appdb.ResultFailed, Detail: "用量名自己已经是价目行"})
		writeJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("「%s」自己已经是价目行，不需要别名；直接改那一行的单价即可。", strings.TrimSpace(a.UsageKey))})
		return
	case err != nil:
		s.audit(r, appdb.AuditEntry{Action: ActionPriceAliasUpsert, Object: a.UsageKey, Result: appdb.ResultFailed, Detail: "操作记录保存失败"})
		writeErr(w, r, err)
		return
	}
	s.LoadPriceOverlay(r.Context())
	var beforeState any
	if existed {
		beforeState = before
	}
	s.audit(r, appdb.AuditEntry{
		Action: ActionPriceAliasUpsert,
		Object: got.UsageKey,
		Before: beforeState,
		After:  got,
		Detail: fmt.Sprintf("把用量名绑到价目「%s」；新的估算费用立即生效", got.PriceKey),
	})
	applog.From(r.Context()).Info("price alias upserted",
		"component", "prices", "usage_key", got.UsageKey, "price_key", got.PriceKey, "actor", actorFrom(r))
	writeJSON(w, http.StatusOK, got)
}

func (s *Server) deletePriceAlias(w http.ResponseWriter, r *http.Request) {
	if s.App == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "看板数据服务未配置，暂时不能维护别名"})
		return
	}
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	if !appdb.ValidPriceKey(key) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "别名不合法，请刷新页面后重试"})
		return
	}
	before, existed := s.priceAliasByUsageKey(r.Context(), key)
	if err := s.App.DeletePriceAlias(r.Context(), key); err != nil {
		s.audit(r, appdb.AuditEntry{Action: ActionPriceAliasDelete, Object: key, Result: appdb.ResultFailed, Detail: "操作记录保存失败"})
		writeErr(w, r, err)
		return
	}
	s.LoadPriceOverlay(r.Context())
	var beforeState any
	if existed {
		beforeState = before
	}
	s.audit(r, appdb.AuditEntry{
		Action: ActionPriceAliasDelete,
		Object: key,
		Before: beforeState,
		Detail: "解除别名；之后优先使用 Multica 官方价，其余型号按价目表估算",
	})
	applog.From(r.Context()).Info("price alias deleted",
		"component", "prices", "usage_key", key, "actor", actorFrom(r))
	writeJSON(w, http.StatusOK, map[string]string{"deleted": key})
}

// priceAliasByUsageKey 取单条别名，写审计的前后状态用。读不到时按「不存在」处理。
func (s *Server) priceAliasByUsageKey(ctx context.Context, usageKey string) (appdb.PriceAlias, bool) {
	usageKey = strings.TrimSpace(usageKey)
	if s.App == nil || usageKey == "" {
		return appdb.PriceAlias{}, false
	}
	items, err := s.App.PriceAliases(ctx)
	if err != nil {
		return appdb.PriceAlias{}, false
	}
	for _, a := range items {
		if a.UsageKey == usageKey {
			return a, true
		}
	}
	return appdb.PriceAlias{}, false
}

func (s *Server) priceIgnores(w http.ResponseWriter, r *http.Request) {
	if s.App == nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []appdb.PriceIgnore{}})
		return
	}
	items, err := s.App.PriceIgnores(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// upsertPriceIgnore 把一条未映射用量标记为「不计价」：不再计入缺价目提醒，费用仍按 0 记。
// 已经补价或绑了别名的用量不需要也不允许再标不计价，避免同一用量两边互相矛盾。
func (s *Server) upsertPriceIgnore(w http.ResponseWriter, r *http.Request) {
	if s.App == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "看板数据服务未配置，暂时不能维护不计价清单"})
		return
	}
	var g appdb.PriceIgnore
	if err := json.NewDecoder(r.Body).Decode(&g); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求内容格式不正确，请刷新页面后重试"})
		return
	}
	g.UsageKey = strings.TrimSpace(g.UsageKey)
	if !appdb.ValidPriceKey(g.UsageKey) {
		s.audit(r, appdb.AuditEntry{Action: ActionPriceIgnoreAdd, Object: g.UsageKey, Result: appdb.ResultFailed, Detail: "用量名不合法"})
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "用量名不合法：不能为空、不能包含换行等控制字符，长度不超过 128。"})
		return
	}
	if p, ok := s.priceByKey(r.Context(), g.UsageKey); ok {
		s.audit(r, appdb.AuditEntry{Action: ActionPriceIgnoreAdd, Object: g.UsageKey, Result: appdb.ResultFailed, Detail: "用量名已经是价目行"})
		writeJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("「%s」已经是价目行，无需标记为不计价；若要停止计价，请先删除该价目行。", p.Key)})
		return
	}
	if a, ok := s.priceAliasByUsageKey(r.Context(), g.UsageKey); ok {
		s.audit(r, appdb.AuditEntry{Action: ActionPriceIgnoreAdd, Object: g.UsageKey, Result: appdb.ResultFailed, Detail: "用量名已绑定别名"})
		writeJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("「%s」已绑定别名价目「%s」，无需标记为不计价；若要停止计价，请先解除别名。", g.UsageKey, a.PriceKey)})
		return
	}
	before, existed := s.priceIgnoreByKey(r.Context(), g.UsageKey)
	g.CreatedBy = actorFrom(r)
	got, err := s.App.UpsertPriceIgnore(r.Context(), g)
	if errors.Is(err, appdb.ErrInvalidPriceKey) {
		s.audit(r, appdb.AuditEntry{Action: ActionPriceIgnoreAdd, Object: g.UsageKey, Result: appdb.ResultFailed, Detail: "用量名不合法"})
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "用量名不合法：不能为空、不能包含换行等控制字符，长度不超过 128。"})
		return
	}
	if err != nil {
		s.audit(r, appdb.AuditEntry{Action: ActionPriceIgnoreAdd, Object: g.UsageKey, Result: appdb.ResultFailed, Detail: "操作记录保存失败"})
		writeErr(w, r, err)
		return
	}
	s.LoadPriceOverlay(r.Context())
	var beforeState any
	if existed {
		beforeState = before
	}
	s.audit(r, appdb.AuditEntry{
		Action: ActionPriceIgnoreAdd,
		Object: got.UsageKey,
		Before: beforeState,
		After:  got,
		Detail: "标记为不计价；不再计入缺价目提醒，估算费用仍按 0 记",
	})
	applog.From(r.Context()).Info("price ignore added",
		"component", "prices", "usage_key", got.UsageKey, "actor", actorFrom(r))
	writeJSON(w, http.StatusOK, got)
}

func (s *Server) deletePriceIgnore(w http.ResponseWriter, r *http.Request) {
	if s.App == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "看板数据服务未配置，暂时不能维护不计价清单"})
		return
	}
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	if !appdb.ValidPriceKey(key) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "用量名不合法，请刷新页面后重试"})
		return
	}
	before, existed := s.priceIgnoreByKey(r.Context(), key)
	if err := s.App.DeletePriceIgnore(r.Context(), key); err != nil {
		s.audit(r, appdb.AuditEntry{Action: ActionPriceIgnoreDelete, Object: key, Result: appdb.ResultFailed, Detail: "操作记录保存失败"})
		writeErr(w, r, err)
		return
	}
	s.LoadPriceOverlay(r.Context())
	var beforeState any
	if existed {
		beforeState = before
	}
	s.audit(r, appdb.AuditEntry{
		Action: ActionPriceIgnoreDelete,
		Object: key,
		Before: beforeState,
		Detail: "恢复处理；重新计入缺价目提醒",
	})
	applog.From(r.Context()).Info("price ignore deleted",
		"component", "prices", "usage_key", key, "actor", actorFrom(r))
	writeJSON(w, http.StatusOK, map[string]string{"deleted": key})
}

// priceIgnoreByKey 取单条不计价标记，写审计的前后状态用。读不到时按「不存在」处理。
func (s *Server) priceIgnoreByKey(ctx context.Context, usageKey string) (appdb.PriceIgnore, bool) {
	usageKey = strings.TrimSpace(usageKey)
	if s.App == nil || usageKey == "" {
		return appdb.PriceIgnore{}, false
	}
	items, err := s.App.PriceIgnores(ctx)
	if err != nil {
		return appdb.PriceIgnore{}, false
	}
	for _, g := range items {
		if g.UsageKey == usageKey {
			return g, true
		}
	}
	return appdb.PriceIgnore{}, false
}

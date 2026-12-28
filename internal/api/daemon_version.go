package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/mryysh/multica-control-plane/internal/appdb"
	"github.com/mryysh/multica-control-plane/internal/store"
)

// DaemonVersionTimelineResponse 是版本分布时间线接口的响应。
//
// 当前快照与历史快照合并返回：snapshot_days 为 0 时前端知道「还没有历史」，
// 只能看当前分布，不能把单日数据读成趋势。
type DaemonVersionTimelineResponse struct {
	// Days 是按天分布，只包含快照表里真实存在的天。
	Days []appdb.DaemonVersionDay `json:"days"`
	// Versions 是时间线里出现过的全部版本，按首次出现顺序。
	Versions []string `json:"versions"`
	// SnapshotDays 是快照表里已有的天数。
	SnapshotDays int `json:"snapshot_days"`
	// Current 是当前快照（实时读 Multica 库），始终返回，保证上线即可用。
	Current []DaemonVersionCurrent `json:"current"`
	// CollectedAt 是最近一次成功采集的时间，零值表示还没采集过。
	CollectedAt *time.Time `json:"collected_at,omitempty"`
}

// DaemonVersionCurrent 是当前快照里的一个版本。
type DaemonVersionCurrent struct {
	Version string `json:"version"`
	Count   int64  `json:"count"`
	Active  int64  `json:"active"`
}

// daemonVersions 返回守护进程版本分布：历史快照 + 当前快照。
func (s *Server) daemonVersions(w http.ResponseWriter, r *http.Request) {
	days := parseDays(r)
	timeline, err := s.App.DaemonVersions(r.Context(), days)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	list, err := s.Store.Runtimes(r.Context(), 1)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	out := DaemonVersionTimelineResponse{
		Days:         timeline.Days,
		Versions:     timeline.Versions,
		SnapshotDays: timeline.Snapshots,
		Current:      daemonVersionCurrent(list.Items, s.now()),
	}
	writeJSON(w, http.StatusOK, out)
}

// daemonVersionCurrent 把运行时清单归并成版本分布。
//
// 台数按舰队实例去重（与运行时卡、版本时间线同口径）：同一个守护进程在多个
// 工作区各登记一行时只算一台，自定义运行时配置（profile_id）另算一台。
// 版本号归一：真实数据里同一个版本有带 v 前缀与不带两种上报写法
// （0.9.1-custom.0.1.0-Beta-V2 与 v0.9.1-custom.0.1.0-Beta-V2），不归一会把
// 同一版本拆成两行，台数被拆开，升级进度读不准。
func daemonVersionCurrent(items []store.RuntimeRow, now time.Time) []DaemonVersionCurrent {
	const activeWindow = 30 * 24 * time.Hour
	type acc struct {
		count  int64
		active int64
	}
	byVersion := map[string]*acc{}
	order := []string{}
	for _, it := range store.RuntimeInstances(items) {
		reported := trimVersion(it.Version)
		key := normalizeDaemonVersion(reported)
		if key == "" {
			key = "未上报"
		}
		a := byVersion[key]
		if a == nil {
			a = &acc{}
			byVersion[key] = a
			order = append(order, key)
		}
		a.count++
		if it.LastSeenAt != nil && now.Sub(*it.LastSeenAt) <= activeWindow {
			a.active++
		}
	}
	out := make([]DaemonVersionCurrent, 0, len(order))
	for _, key := range order {
		a := byVersion[key]
		out = append(out, DaemonVersionCurrent{Version: key, Count: a.count, Active: a.active})
	}
	return out
}

// CollectDaemonVersions 把 Multica 库里的当前版本写进看板库的按天快照。
//
// 只读 Multica、只写看板库，符合看板「统计直读、业务写不落业务库」的定位。
// 一天内多次调用是幂等的：同一实例只保留最后上报的版本，
// 所以台数不会因为多次采集而虚增。
func (s *Server) CollectDaemonVersions(ctx context.Context) (int, error) {
	list, err := s.Store.Runtimes(ctx, 1)
	if err != nil {
		return 0, err
	}
	// 旧快照按运行时登记 id 存；先原地归并到舰队实例键，历史天数才不会继续按登记数虚高。
	aliases := make(map[string]string, len(list.Items))
	for _, it := range list.Items {
		if it.ID == "" {
			continue
		}
		if key := store.RuntimeInstanceKey(it); key != it.ID {
			aliases[it.ID] = key
		}
	}
	if _, err := s.App.RekeyDaemonVersionSnapshots(ctx, aliases); err != nil {
		return 0, err
	}
	instances := store.RuntimeInstances(list.Items)
	rows := make([]appdb.DaemonVersionRow, 0, len(instances))
	for _, it := range instances {
		key := store.RuntimeInstanceKey(it)
		if key == "" {
			continue
		}
		rows = append(rows, appdb.DaemonVersionRow{
			InstanceKey: key,
			Version:     normalizeDaemonVersion(trimVersion(it.Version)),
		})
	}
	return s.App.RecordDaemonVersions(ctx, s.now(), rows)
}

func trimVersion(v string) string {
	return strings.TrimSpace(v)
}

// normalizeDaemonVersion 去掉前导 v，让同一版本的两种上报写法合并成一行。
func normalizeDaemonVersion(v string) string {
	if len(v) > 1 && (v[0] == 'v' || v[0] == 'V') && v[1] >= '0' && v[1] <= '9' {
		return v[1:]
	}
	return v
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

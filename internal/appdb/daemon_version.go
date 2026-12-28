package appdb

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// DaemonVersionPoint 是某一天某个版本的台数。
//
// 口径对齐 Cursor Analytics 的 Client Versions：一天一个运行时实例只记一个版本
// （当天最后一次上报的那个），所以同一天各版本 Count 之和 = 当天上报过的实例数。
type DaemonVersionPoint struct {
	Date    string `json:"date"`
	Version string `json:"version"`
	Count   int64  `json:"count"`
}

// DaemonVersionDay 是时间线上的一天：各版本台数，以及当天总数。
type DaemonVersionDay struct {
	Date     string               `json:"date"`
	Total    int64                `json:"total"`
	Versions []DaemonVersionPoint `json:"versions"`
}

// DaemonVersionTimeline 是版本分布随时间的变化。
type DaemonVersionTimeline struct {
	Days []DaemonVersionDay `json:"days"`
	// Versions 是时间线里出现过的全部版本，按首次出现的日期升序。
	// 前端用它决定图例顺序与堆叠顺序，两者必须一致。
	Versions []string `json:"versions"`
	// Snapshots 是快照表里已有的天数。前端据此判断「趋势是否可信」：
	// 刚上线时只有一两天，不能把「一天一个样」读成趋势。
	Snapshots int `json:"snapshots"`
}

// RecordDaemonVersions 写入一天的版本快照。
//
// 同一天重复调用是幂等的：UPSERT 只刷新 cli_version 与 seen_at，
// 不会把同一台机器在一天内的多次上报算成多台。
func (p *Postgres) RecordDaemonVersions(ctx context.Context, date time.Time, rows []DaemonVersionRow) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	day := date.Format("2006-01-02")
	batch := &pgx.Batch{}
	for _, r := range rows {
		batch.Queue(`
INSERT INTO daemon_version_snapshot (snapshot_date, runtime_id, cli_version, seen_at)
VALUES ($1::date, $2, $3, now())
ON CONFLICT (snapshot_date, runtime_id)
DO UPDATE SET cli_version = EXCLUDED.cli_version, seen_at = EXCLUDED.seen_at`,
			day, r.InstanceKey, r.Version)
	}
	br := p.pool.SendBatch(ctx, batch)
	defer br.Close()
	for range rows {
		if _, err := br.Exec(); err != nil {
			return 0, fmt.Errorf("record daemon versions: %w", err)
		}
	}
	return len(rows), nil
}

// DaemonVersionRow 是采集时的一行：一个舰队实例键上的当前版本。
type DaemonVersionRow struct {
	InstanceKey string
	Version     string
}

// RekeyDaemonVersionSnapshots 把旧口径（按 agent_runtime 登记 id）写入的版本快照
// 归并到舰队实例键（见 store.RuntimeInstanceKey），避免同一守护进程在多个工作区
// 登记的历史天数仍按登记数虚高。只在旧键仍存在时执行，重复调用是幂等的。
//
// runtime_id 列沿用旧名，存的是舰队实例键：没有 schema 变更，已有行按映射原地改写。
func (p *Postgres) RekeyDaemonVersionSnapshots(ctx context.Context, aliases map[string]string) (int, error) {
	if len(aliases) == 0 {
		return 0, nil
	}
	olds := make([]string, 0, len(aliases))
	for old := range aliases {
		olds = append(olds, old)
	}
	var exists bool
	if err := p.pool.QueryRow(ctx, `SELECT EXISTS (
	SELECT 1 FROM daemon_version_snapshot WHERE runtime_id = ANY($1)
)`, olds).Scan(&exists); err != nil {
		return 0, fmt.Errorf("check daemon version rekey: %w", err)
	}
	if !exists {
		return 0, nil
	}

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("rekey daemon versions: %w", err)
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
SELECT snapshot_date::text, runtime_id, cli_version, seen_at
FROM daemon_version_snapshot
WHERE runtime_id = ANY($1)`, olds)
	if err != nil {
		return 0, fmt.Errorf("read daemon version rekey: %w", err)
	}
	type snapRow struct {
		date    string
		key     string
		version string
		seenAt  time.Time
	}
	byKey := map[string]snapRow{}
	for rows.Next() {
		var date, oldID, version string
		var seenAt time.Time
		if err := rows.Scan(&date, &oldID, &version, &seenAt); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan daemon version rekey: %w", err)
		}
		k := date + "|" + aliases[oldID]
		if cur, ok := byKey[k]; !ok || seenAt.After(cur.seenAt) {
			byKey[k] = snapRow{date: date, key: aliases[oldID], version: version, seenAt: seenAt}
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, fmt.Errorf("read daemon version rekey: %w", err)
	}
	rows.Close()

	if _, err := tx.Exec(ctx, `DELETE FROM daemon_version_snapshot WHERE runtime_id = ANY($1)`, olds); err != nil {
		return 0, fmt.Errorf("delete legacy daemon versions: %w", err)
	}
	batch := &pgx.Batch{}
	for _, r := range byKey {
		batch.Queue(`
INSERT INTO daemon_version_snapshot (snapshot_date, runtime_id, cli_version, seen_at)
VALUES ($1::date, $2, $3, $4)
ON CONFLICT (snapshot_date, runtime_id)
DO UPDATE SET cli_version = EXCLUDED.cli_version, seen_at = EXCLUDED.seen_at
WHERE daemon_version_snapshot.seen_at < EXCLUDED.seen_at`,
			r.date, r.key, r.version, r.seenAt)
	}
	br := tx.SendBatch(ctx, batch)
	for range byKey {
		if _, err := br.Exec(); err != nil {
			br.Close()
			return 0, fmt.Errorf("write rekeyed daemon versions: %w", err)
		}
	}
	if err := br.Close(); err != nil {
		return 0, fmt.Errorf("close rekey batch: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit daemon version rekey: %w", err)
	}
	return len(byKey), nil
}

// DaemonVersionTimeline 读出窗口内的按天版本分布。
//
// 只返回快照表里真实存在的天，不补齐空缺日期：空缺意味着那天没采集，
// 画成 0 会被读成「那天没人用」，比留空更误导。
func (p *Postgres) DaemonVersions(ctx context.Context, days int) (DaemonVersionTimeline, error) {
	if days <= 0 {
		days = 7
	}
	rows, err := p.pool.Query(ctx, `
SELECT snapshot_date::text, cli_version, COUNT(*)::bigint
FROM daemon_version_snapshot
WHERE snapshot_date >= CURRENT_DATE - ($1::int - 1) * INTERVAL '1 day'
GROUP BY snapshot_date, cli_version
ORDER BY snapshot_date, cli_version`, days)
	if err != nil {
		return DaemonVersionTimeline{}, fmt.Errorf("read daemon version timeline: %w", err)
	}
	defer rows.Close()

	out := DaemonVersionTimeline{Days: []DaemonVersionDay{}, Versions: []string{}}
	seen := map[string]bool{}
	var cur *DaemonVersionDay
	for rows.Next() {
		var date, version string
		var count int64
		if err := rows.Scan(&date, &version, &count); err != nil {
			return DaemonVersionTimeline{}, fmt.Errorf("scan daemon version timeline: %w", err)
		}
		if cur == nil || cur.Date != date {
			out.Days = append(out.Days, DaemonVersionDay{Date: date, Versions: []DaemonVersionPoint{}})
			cur = &out.Days[len(out.Days)-1]
		}
		cur.Versions = append(cur.Versions, DaemonVersionPoint{Date: date, Version: version, Count: count})
		cur.Total += count
		if !seen[version] {
			seen[version] = true
			out.Versions = append(out.Versions, version)
		}
	}
	if err := rows.Err(); err != nil {
		return DaemonVersionTimeline{}, fmt.Errorf("read daemon version timeline: %w", err)
	}
	out.Snapshots = len(out.Days)
	return out, nil
}

// 编译期确认这些方法挂在 Postgres 上，重构时不会挂错类型。
var _ interface {
	RecordDaemonVersions(context.Context, time.Time, []DaemonVersionRow) (int, error)
	RekeyDaemonVersionSnapshots(context.Context, map[string]string) (int, error)
	DaemonVersions(context.Context, int) (DaemonVersionTimeline, error)
} = (*Postgres)(nil)

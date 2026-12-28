package appdb

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
)

type Memory struct {
	mu        sync.Mutex
	cases     map[string]Case
	events    []Event
	nextEvt   int64
	statuses  []Status
	prices    map[string]Price
	aliases   map[string]PriceAlias
	ignores   map[string]PriceIgnore
	access    map[string]AccessUser
	sessions  map[string]Session
	audits    []AuditEntry
	nextAudit int64
	// daemonVersions 是按天快照：key 为「日期|舰队实例键」，值是版本号。
	// 与 Postgres 同样的「一天一个实例一行」语义，重复写入只覆盖版本号。
	daemonVersions map[string]string
}

func NewMemory() *Memory {
	return &Memory{
		cases:          map[string]Case{},
		statuses:       append([]Status(nil), DefaultStatuses...),
		prices:         map[string]Price{},
		aliases:        map[string]PriceAlias{},
		ignores:        map[string]PriceIgnore{},
		access:         map[string]AccessUser{},
		sessions:       map[string]Session{},
		daemonVersions: map[string]string{},
	}
}

func (m *Memory) Ping(context.Context) error { return nil }

func (m *Memory) Statuses(context.Context) ([]Status, error) {
	out := append([]Status(nil), m.statuses...)
	return out, nil
}

func (m *Memory) CasesByIDs(_ context.Context, ids []string) (map[string]Case, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]Case, len(ids))
	for _, id := range ids {
		if c, ok := m.cases[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

func (m *Memory) Cases(context.Context) (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]string, len(m.cases))
	for id, c := range m.cases {
		out[id] = c.Status
	}
	return out, nil
}

func (m *Memory) Apply(_ context.Context, feedbackID string, patch Patch) (Case, error) {
	if !ValidID(feedbackID) {
		return Case{}, ErrInvalidID
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.cases[feedbackID]
	if !ok {
		cur = Case{FeedbackID: feedbackID, Status: DefaultStatus}
	}
	from := cur.Status
	if patch.Accept {
		now := time.Now().UTC()
		if cur.AcceptedAt == nil {
			cur.AcceptedAt = &now
			cur.AcceptedBy = patch.Actor
		}
		if cur.Handler == "" {
			cur.Handler = patch.Actor
		}
		if cur.Status == DefaultStatus {
			cur.Status = "accepted"
		}
	}
	if patch.Status != nil {
		if !knownStatus(*patch.Status, m.statuses) {
			return Case{}, ErrInvalidStatus
		}
		cur.Status = *patch.Status
	}
	if patch.Note != nil {
		cur.Note = *patch.Note
	}
	cur.UpdatedAt = time.Now().UTC()
	cur.UpdatedBy = patch.Actor
	cur.FeedbackID = feedbackID
	m.cases[feedbackID] = cur
	m.nextEvt++
	m.events = append(m.events, Event{
		ID:         m.nextEvt,
		FeedbackID: feedbackID,
		FromStatus: from,
		ToStatus:   cur.Status,
		Actor:      patch.Actor,
		Note:       cur.Note,
		CreatedAt:  cur.UpdatedAt,
	})
	return cur, nil
}

func (m *Memory) Events(_ context.Context, feedbackID string) ([]Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Event, 0)
	for _, e := range m.events {
		if e.FeedbackID == feedbackID {
			out = append(out, e)
		}
	}
	return out, nil
}

func (m *Memory) Prices(_ context.Context, q string) ([]Price, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := make([]Price, 0, len(m.prices))
	for _, p := range m.prices {
		items = append(items, roundPrice(p))
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Key < items[j].Key })
	return priceMatchQ(items, q), nil
}

func (m *Memory) UpsertPrice(_ context.Context, p Price) (Price, error) {
	if err := checkPrice(p); err != nil {
		return Price{}, err
	}
	p = normalizePrice(p)
	p.UpdatedAt = time.Now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prices[p.Key] = p
	// 补价后同名「不计价」标记自动失效，两者互斥。
	delete(m.ignores, p.Key)
	return p, nil
}

func (m *Memory) DeletePrice(_ context.Context, key string) error {
	key = strings.TrimSpace(key)
	m.mu.Lock()
	defer m.mu.Unlock()
	// 被别名引用的价目行不能删：删掉会让那些用量名静默失去价目、费用掉回 0。
	for _, a := range m.aliases {
		if a.PriceKey == key {
			return ErrPriceInUse
		}
	}
	delete(m.prices, key)
	return nil
}

func (m *Memory) PriceAliases(context.Context) ([]PriceAlias, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := make([]PriceAlias, 0, len(m.aliases))
	for _, a := range m.aliases {
		items = append(items, a)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].UsageKey < items[j].UsageKey })
	return items, nil
}

func (m *Memory) UpsertPriceAlias(_ context.Context, a PriceAlias) (PriceAlias, error) {
	a = normalizeAlias(a)
	if !ValidPriceAlias(a.UsageKey, a.PriceKey) {
		return PriceAlias{}, ErrInvalidAlias
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.prices[a.PriceKey]; !ok {
		return PriceAlias{}, ErrAliasTargetMissing
	}
	if _, ok := m.prices[a.UsageKey]; ok {
		return PriceAlias{}, ErrAliasSourcePriced
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	m.aliases[a.UsageKey] = a
	// 绑定别名后同名「不计价」标记自动失效。
	delete(m.ignores, a.UsageKey)
	return a, nil
}

func (m *Memory) DeletePriceAlias(_ context.Context, usageKey string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.aliases, strings.TrimSpace(usageKey))
	return nil
}

func (m *Memory) PriceIgnores(context.Context) ([]PriceIgnore, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := make([]PriceIgnore, 0, len(m.ignores))
	for _, g := range m.ignores {
		items = append(items, g)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].UsageKey < items[j].UsageKey })
	return items, nil
}

func (m *Memory) UpsertPriceIgnore(_ context.Context, g PriceIgnore) (PriceIgnore, error) {
	g.UsageKey = strings.TrimSpace(g.UsageKey)
	g.Note = strings.TrimSpace(g.Note)
	if !ValidPriceKey(g.UsageKey) {
		return PriceIgnore{}, ErrInvalidPriceKey
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	g.CreatedAt = time.Now().UTC()
	m.ignores[g.UsageKey] = g
	return g, nil
}

func (m *Memory) DeletePriceIgnore(_ context.Context, usageKey string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.ignores, strings.TrimSpace(usageKey))
	return nil
}

func (m *Memory) ImportPrices(_ context.Context, prices []Price, actor string) (PriceImportResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	res := PriceImportResult{Skipped: []PriceSkip{}}
	now := time.Now().UTC()
	for _, p := range prices {
		if err := checkPrice(p); err != nil {
			res.Skipped = append(res.Skipped, PriceSkip{Key: p.Key, Reason: skipReason(err)})
			continue
		}
		p = normalizePrice(p)
		// 快照里没有 is_free：原来人工标过「免费」且导入单价仍全为 0 时保留标记。
		if old, ok := m.prices[p.Key]; ok {
			p.IsFree = keepFreeOnImport(old.IsFree, p)
		}
		if p.UpdatedBy == "" {
			p.UpdatedBy = actor
		}
		p.UpdatedAt = now
		m.prices[p.Key] = p
		// 导入后同名「不计价」标记自动失效。
		delete(m.ignores, p.Key)
		res.Imported++
	}
	return res, nil
}

func (m *Memory) AccessUsers(context.Context) ([]AccessUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]AccessUser, 0, len(m.access))
	for _, u := range m.access {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Email < out[j].Email })
	return out, nil
}

func (m *Memory) AddAccessUser(_ context.Context, email, note, actor string) (AccessUser, error) {
	if !ValidEmail(email) {
		return AccessUser{}, ErrInvalidEmail
	}
	email = NormalizeEmail(email)
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.access[email]
	u.Email = email
	u.Note = strings.TrimSpace(note)
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now().UTC()
	}
	if actor != "" {
		u.CreatedBy = actor
	}
	m.access[email] = u
	return u, nil
}

func (m *Memory) DeleteAccessUser(_ context.Context, email string) error {
	if !ValidEmail(email) {
		return ErrInvalidEmail
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.access, NormalizeEmail(email))
	return nil
}

// RecordDaemonVersions 与 Postgres 同语义：一天一个实例一行，重复写只覆盖版本号。
func (m *Memory) RecordDaemonVersions(_ context.Context, date time.Time, rows []DaemonVersionRow) (int, error) {
	day := date.Format("2006-01-02")
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range rows {
		m.daemonVersions[day+"|"+r.InstanceKey] = r.Version
	}
	return len(rows), nil
}

// RekeyDaemonVersionSnapshots 与 Postgres 同语义：把登记 id 的快照键改写为舰队实例键，
// 同一实例同一天的重复登记合并为一条，未映射的行保持原样。
func (m *Memory) RekeyDaemonVersionSnapshots(_ context.Context, aliases map[string]string) (int, error) {
	if len(aliases) == 0 {
		return 0, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	next := make(map[string]string, len(m.daemonVersions))
	written := map[string]bool{}
	for key, version := range m.daemonVersions {
		sep := strings.Index(key, "|")
		if sep < 0 {
			next[key] = version
			continue
		}
		day, id := key[:sep], key[sep+1:]
		target, ok := aliases[id]
		if !ok {
			next[key] = version
			continue
		}
		targetKey := day + "|" + target
		next[targetKey] = version
		written[targetKey] = true
	}
	m.daemonVersions = next
	return len(written), nil
}

// DaemonVersions 按天聚合；只返回真实写入过的天，不补齐空缺日期。
func (m *Memory) DaemonVersions(_ context.Context, days int) (DaemonVersionTimeline, error) {
	if days <= 0 {
		days = 7
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -(days - 1)).Format("2006-01-02")
	m.mu.Lock()
	defer m.mu.Unlock()

	perDay := map[string]map[string]int64{}
	for key, version := range m.daemonVersions {
		sep := strings.Index(key, "|")
		if sep < 0 {
			continue
		}
		day := key[:sep]
		if day < cutoff {
			continue
		}
		if perDay[day] == nil {
			perDay[day] = map[string]int64{}
		}
		perDay[day][version]++
	}

	out := DaemonVersionTimeline{Days: []DaemonVersionDay{}, Versions: []string{}}
	days2 := make([]string, 0, len(perDay))
	for day := range perDay {
		days2 = append(days2, day)
	}
	sort.Strings(days2)
	seen := map[string]bool{}
	for _, day := range days2 {
		entry := DaemonVersionDay{Date: day, Versions: []DaemonVersionPoint{}}
		versions := make([]string, 0, len(perDay[day]))
		for v := range perDay[day] {
			versions = append(versions, v)
		}
		sort.Strings(versions)
		for _, v := range versions {
			n := perDay[day][v]
			entry.Versions = append(entry.Versions, DaemonVersionPoint{Date: day, Version: v, Count: n})
			entry.Total += n
			if !seen[v] {
				seen[v] = true
				out.Versions = append(out.Versions, v)
			}
		}
		out.Days = append(out.Days, entry)
	}
	out.Snapshots = len(out.Days)
	return out, nil
}

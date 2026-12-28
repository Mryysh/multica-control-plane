package store

// RuntimeInstanceKey 是运行时舰队实例的归并键。
//
// 同一台机器上的同一个守护进程会在多个工作区各登记一行 agent_runtime，
// 它们的 daemon_id、provider 相同；自定义运行时（profile_id 非空）在同一
// 守护进程上可以与内置运行时或其他配置并存，因此还要带上 profile_id。
// 缺少 daemon_id 的老数据按行 id 各自算一个实例。
func RuntimeInstanceKey(r RuntimeRow) string {
	return runtimeInstanceKey(r.ID, r.DaemonID, r.Provider, r.ProfileID)
}

func runtimeInstanceKey(id, daemonID, provider, profileID string) string {
	if daemonID == "" {
		return id
	}
	return "daemon:" + daemonID + "|" + provider + "|" + profileID
}

// RuntimeInstances 按实例键归并运行时登记，返回每个实例的一行代表。
// 代表取最近心跳（last_seen_at 最大）的那条登记：版本号、工具版本都以
// 最新上报为准；心跳为空的按 id 兜底保证结果稳定。
func RuntimeInstances(items []RuntimeRow) []RuntimeRow {
	byKey := make(map[string]RuntimeRow, len(items))
	order := make([]string, 0, len(items))
	for _, it := range items {
		key := RuntimeInstanceKey(it)
		if key == "" {
			continue
		}
		cur, ok := byKey[key]
		if !ok {
			order = append(order, key)
			byKey[key] = it
			continue
		}
		if newerRuntime(it, cur) {
			byKey[key] = it
		}
	}
	out := make([]RuntimeRow, 0, len(order))
	for _, key := range order {
		out = append(out, byKey[key])
	}
	return out
}

func newerRuntime(a, b RuntimeRow) bool {
	if a.LastSeenAt != nil && b.LastSeenAt == nil {
		return true
	}
	if a.LastSeenAt == nil && b.LastSeenAt != nil {
		return false
	}
	if a.LastSeenAt != nil && b.LastSeenAt != nil {
		if a.LastSeenAt.After(*b.LastSeenAt) {
			return true
		}
		if b.LastSeenAt.After(*a.LastSeenAt) {
			return false
		}
	}
	return a.ID > b.ID
}

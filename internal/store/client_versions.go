package store

import "strings"

// 客户端版本状态：latest = 窗口内观察到的最高可比较版本；outdated = 低于该版本；
// unknown = 未上报或无法解析版本号（如 dev），不参与比较、也不计入旧版本。
const (
	clientVersionStatusLatest   = "latest"
	clientVersionStatusOutdated = "outdated"
	clientVersionStatusUnknown  = "unknown"
)

// parseClientVersionTokens 提取版本号里的数字段：0.12.0-custom.0.1.4 -> [0,13,0,0,5,4]，
// release-0.7.2 / v0.6.0 前缀不影响；没有数字（dev、空值、(未知)）返回不可比较。
func parseClientVersionTokens(version string) ([]int, bool) {
	tokens := make([]int, 0, 6)
	cur, has := 0, false
	for _, r := range version {
		if r >= '0' && r <= '9' {
			cur = cur*10 + int(r-'0')
			has = true
			continue
		}
		if has {
			tokens = append(tokens, cur)
			cur, has = 0, false
		}
	}
	if has {
		tokens = append(tokens, cur)
	}
	if len(tokens) == 0 {
		return nil, false
	}
	return tokens, true
}

// compareClientVersions 按数字段比较版本；缺失的段按 0 补齐。数字段相同时用字典序兜底，
// 保证同批数据里的「最高版本」稳定唯一。
func compareClientVersions(a, b string) (int, bool) {
	ta, oka := parseClientVersionTokens(a)
	tb, okb := parseClientVersionTokens(b)
	if !oka || !okb {
		return 0, false
	}
	n := len(ta)
	if len(tb) > n {
		n = len(tb)
	}
	for i := 0; i < n; i++ {
		va, vb := 0, 0
		if i < len(ta) {
			va = ta[i]
		}
		if i < len(tb) {
			vb = tb[i]
		}
		if va < vb {
			return -1, true
		}
		if va > vb {
			return 1, true
		}
	}
	if a < b {
		return -1, true
	}
	if a > b {
		return 1, true
	}
	return 0, true
}

// annotateClientVersions 按客户端类型找出窗口内最高版本，并给每行标注状态；
// 返回各类型最高版本（仅含可比较的类型），供前端展示基线与判断旧版本。
func annotateClientVersions(rows []ClientVersionRow) map[string]string {
	latest := map[string]string{}
	for _, row := range rows {
		if _, ok := parseClientVersionTokens(row.Version); !ok {
			continue
		}
		cur, ok := latest[row.ClientType]
		if !ok {
			latest[row.ClientType] = row.Version
			continue
		}
		if cmp, ok := compareClientVersions(row.Version, cur); ok && cmp > 0 {
			latest[row.ClientType] = row.Version
		}
	}
	for i := range rows {
		if _, ok := parseClientVersionTokens(rows[i].Version); !ok {
			rows[i].Status = clientVersionStatusUnknown
			continue
		}
		if rows[i].Version == latest[rows[i].ClientType] {
			rows[i].Status = clientVersionStatusLatest
		} else {
			rows[i].Status = clientVersionStatusOutdated
		}
	}
	return latest
}

// clientVersionOutdated 判断单个成员最近使用的版本是否低于该端最高版本。
func clientVersionOutdated(version, latest string) bool {
	if version == "" || latest == "" {
		return false
	}
	if _, ok := parseClientVersionTokens(version); !ok {
		return false
	}
	cmp, ok := compareClientVersions(version, latest)
	return ok && cmp < 0
}

// clientVersionLabel 已知版本号统一去掉首尾空白，空版本落到「(未知)」桶。
func clientVersionLabel(version string) string {
	v := strings.TrimSpace(version)
	if v == "" {
		return "(未知)"
	}
	return v
}

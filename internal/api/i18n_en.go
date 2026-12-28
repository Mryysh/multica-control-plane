package api

import (
	"fmt"
	"regexp"
	"strings"
)

// backendEnglish 是服务端生成的界面文案（运行监控、后端提示等）的中文源 -> 英文映射；
// 仅作用于英文请求的 JSON 响应，默认中文请求不经过这里。
var backendEnglish = map[string]string{
	"暂时无法读取用量明细，请稍后重试。": "Unable to read usage details right now. Please try again later.",
	"Multica 主服务": "Multica main service",
	"尚未配置 MULTICA_API_URL，无法检测主服务；下方队列与数据更新情况仍可查看。": "MULTICA_API_URL is not configured, so the main service cannot be checked; the queue and data freshness below are still available.",
	"检测配置": "Check config",
	"需要部署维护人配置管理服务地址与凭证": "The deployment maintainer needs to configure the management service URL and credentials",
	"进程存活": "Process alive",
	"连不上主服务（网络不通或超时）": "Cannot reach the main service (network error or timeout)",
	"存活检查返回的内容无法识别":   "Liveness check returned an unrecognized response",
	"就绪": "Readiness",
	"存活检查结果无法识别，未做就绪检查":    "Liveness result was unrecognized; readiness check skipped",
	"进程不通，未做就绪检查":          "Process is unreachable; readiness check skipped",
	"就绪检查超时或连不上":           "Readiness check timed out or could not connect",
	"本看板":                  "This console",
	"Multica 数据源":          "Multica data source",
	"连接正常":                 "Connected",
	"连接失败，统计页读不到数据":        "Connection failed; statistics pages cannot read data",
	"看板数据源":                "Console data source",
	"没有配置看板数据源，登录会话与审计不可用": "Console data source is not configured; sign-in sessions and audit are unavailable",
	"连接失败，登录会话与审计不可用":      "Connection failed; sign-in sessions and audit are unavailable",
	"看板与 Multica 服务连接正常。":  "This console and the Multica service are connected.",
	"看板数据服务连接异常，页面可能出现空白或无法登录。": "Console data service connection failed; pages may be blank or sign-in may fail.",
	"看板有部分依赖没有配置，相关页面会给出部署提示。":  "Some console dependencies are not configured; affected pages show deployment hints.",
	"就绪检查没有通过":      "Readiness check did not pass",
	"数据服务":          "Data service",
	"迁移":            "Migrations",
	"数据服务与版本检查通过":   "Data service and version checks passed",
	"数据服务检查没有通过":    "Data service check did not pass",
	"迁移检查没有通过":      "Migrations check did not pass",
	"数据服务与迁移检查没有通过": "Data service and migrations checks did not pass",
	"进程存活、就绪检查通过，统计与任务请求可以正常处理。":               "Process is alive and readiness checks passed; statistics and task requests can be handled normally.",
	"连不上主服务，看板上的统计会停在最后一次成功查询。":                "Cannot reach the main service; console statistics will stay at the last successful query.",
	"进程还在，但就绪检查没有通过，数据查询可能失败。":                 "The process is running but readiness checks failed; data queries may fail.",
	"健康状态无法完全确认，请展开检查项查看细节。":                   "Health status could not be fully confirmed; expand the checks for details.",
	"队列状态暂时读不到，这里显示的不是实时情况。":                   "Queue status is temporarily unavailable; this is not real-time data.",
	"检查看板到 Multica 只读库的连接；恢复后刷新本页。":            "Check the console connection to the Multica read-only database; refresh this page after it recovers.",
	"没有任务在排队，运行中的任务由在线运行时正常领取。":                "No tasks are queued; running tasks are being picked up normally by online runtimes.",
	"在线运行时可能不够用；持续变长时检查是否有机器离线。":               "Online runtimes may be insufficient; if wait time keeps growing, check for offline machines.",
	"运行时已领取任务但尚未开始，检查对应运行时是否卡住或离线。":            "A runtime picked up the task but has not started it; check whether the runtime is stuck or offline.",
	"有机器恢复在线后，排队任务会自动被领走。":                     "Queued tasks will be picked up automatically once a machine comes back online.",
	"请检查对应智能体的运行时是否在线；若任务已不需要，可在 Multica 中取消。": "Check whether the agent's runtime is online; if the task is no longer needed, cancel it in Multica.",
	"未知智能体": "Unknown agent",
	"数据源状态暂时读不到，无法判断数据是不是最新的。":  "Data source status is temporarily unavailable; cannot tell whether data is current.",
	"没有可用的数据源状态，无法判断数据是否最新。":    "No data source status is available; cannot tell whether data is current.",
	"各数据源都在正常更新，页头显示的数据与源数据一致。": "All data sources are updating normally; data in the header matches the source data.",
	"数据更新比平时慢，可能还没落下最新的记录。":     "Data is updating slower than usual; the latest records may not have landed yet.",
	"用量汇总数据不可读，无法核对。":           "Usage rollup data is unreadable; cannot reconcile.",
	"运行明细不可读，无法核对。":             "Run detail data is unreadable; cannot reconcile.",
	"该时段无用量记录，暂无法核对。":           "No usage records in this period; cannot reconcile yet.",
	"用量明细不可读，无法核对。":             "Usage detail data is unreadable; cannot reconcile.",
	"按智能体":         "By agent",
	"按工作区":         "By workspace",
	"按模型":          "By model",
	"按模型供应商":       "By provider",
	"按成员":          "By member",
	"多计":           "overcounts",
	"少计":           "undercounts",
	"用量汇总":         "Usage rollup",
	"用量 / 错误 / 总览": "Usage / Errors / Overview",
	"读取用量汇总状态失败，请检查数据连接":          "Failed to read usage rollup status; check the data connection",
	"读不到用量明细，请检查数据连接":             "Cannot read usage details; check the data connection",
	"还没有上报过用量，用量页暂时是空的":           "No usage has been reported yet; Usage is empty for now",
	"当前版本暂未提供汇总数据，这里显示最近一条用量上报时间": "This version does not provide rollup data yet; showing the latest usage report time",
	"运行记录":             "Runs",
	"错误 / 运行时 / 用量":    "Errors / Runtimes / Usage",
	"读不到运行记录，请检查数据连接":  "Cannot read runs; check the data connection",
	"最近上报":             "Last reported",
	"运行时 / 智能体":        "Runtimes / Agents",
	"读不到运行时状态，请检查数据连接": "Cannot read runtime status; check the data connection",
	"还没有任何记录":          "No records yet",
}

// demoEnglish 只用于 DEMO_MODE：把样例数据里的中文实体名和说明翻成英文，
// 真实数据不会被这套映射改写。
var demoEnglish = map[string]string{
	"示例工作区 A": "Sample Workspace A",
	"示例工作区 B": "Sample Workspace B",
	"示例工作区 C": "Sample Workspace C",
	"示例工作区 D": "Sample Workspace D",
	"企业管理看板":  "Enterprise dashboard",
	"智能体编排":   "Agent orchestration",
	"研报摘要":    "Research digest",
	"旧试点":     "Legacy pilot",
	"李四":      "Li Si",
	"张三":      "Zhang San",
	"研报助手":    "Research assistant",
	"研报流水线小队": "Research pipeline squad",
	"后端":      "Backend",
	"前端":      "Frontend",
	"示例通用智能体": "Sample General Agent",
	"通用智能体":   "General agent",
	"通用助手模板":  "General assistant template",
	"通用":      "General",
	"生产":      "Production",
	"代码审查":    "Code review",
	"需求拆解":    "Requirement breakdown",
	"平台研发小队":  "Platform R&D squad",
	"代码审查员":   "Code reviewer",
	"代码审查模板":  "Code review template",
	"评审":      "Review",
	"研究":      "Research",
	"研报数据":    "Research data",
	"投研小队":    "Investment research squad",
	"试用智能体":   "Trial agent",
	"试用":      "Trial",
	"王五":      "Wang Wu",
	"赵六":      "Zhao Liu",
	"登录白屏还没关": "Login blank screen still unresolved",
	"用量导出":    "Usage export",
	"桌面端登录后白屏，刷新才恢复。": "Desktop app shows a blank screen after sign-in; refreshing fixes it.",
	"希望总览页能导出用量 CSV。": "Would like to export usage CSV from the Overview page.",
	"智能体有时会重复提交评论。":   "Agents sometimes post duplicate comments.",
	"量化回测":      "Quant backtest",
	"合规助手":      "Compliance assistant",
	"客服知识库":     "Support knowledge base",
	"研报流水线":     "Research pipeline",
	"数据标注":      "Data annotation",
	"工具空间":      "Tooling space",
	"归档沙箱":      "Archive sandbox",
	"空闲实验":      "Idle experiments",
	"运维协调员":     "Ops coordinator",
	"(未关联模块)":   "(No project)",
	"示例工作区 C小队": "Sample Workspace C squad",
	"(独立运行)":    "(Standalone run)",
	"<1 分钟":     "<1 min",
	"1–5 分钟":    "1–5 min",
	"5–15 分钟":   "5–15 min",
	"15–60 分钟":  "15–60 min",
	">1 小时":     ">1h",
	"核对本期报表数据":  "Verify current report data",
	"数据平台":      "Data platform",
	"生成接口文档":    "Generate API docs",
	"补充核对数据":    "Supplement verification data",
	"首次运行":      "First run",
	"最近一条记录在 2 分钟前；没有新记录不代表采集故障":   "Last record 2 min ago; no new records does not mean collection has failed",
	"最近一条记录在不到 1 分钟前；没有新记录不代表采集故障": "Last record less than 1 min ago; no new records does not mean collection has failed",
	"明细汇总 13.6M，页面显示 40.4M，多计 196%。原因为历史统计存在重复计算，算法调整后该时段未重新汇总，费用与 Token 高于实际值。需由 Multica 侧重新汇总该时段数据。": "Detail total 13.6M; page shows 40.4M, overcounting by 196%. Historical duplicate counting was not re-rolled up for this period after the algorithm change, so cost and tokens are higher than actual. Ask the Multica side to re-roll-up this period.",
	"五个分类汇总一致（5.7M Token）。": "All five dimension totals match (5.7M tokens).",
	"研报助手":    "Investment research assistant",
	"示例工作区 A":  "Sample R&D space",
	"示例工作区 C":    "Ops space",
	"示例工作区 D":    "Trial space",
	"孙七":      "Sun Qi",
	"周八":      "Zhou Ba",
	"吴九":      "Wu Jiu",
	"郑十":      "Zheng Shi",
	"示例工作区 A": "Sample Workspace A",
	"示例工作区 C小队":  "Ops on-call squad",
	"示例工作区 C":    "Ops on-call",
}

var opsSegmentEnglish = map[string]string{
	"还没有任何用量数据":          "No usage data yet",
	"采集任务报错，用量页会停在旧数据":   "Collection job failed; Usage will show stale data",
	"采集比平时的 5 分钟节奏慢，请关注": "Collection is slower than the usual 5-minute cadence; monitor it",
	"没有新记录不代表采集故障":       "no new records does not mean collection has failed",
}

type opsRule struct {
	re    *regexp.Regexp
	build func([]string) string
}

var (
	liveReturnedRule     = regexp.MustCompile(`^主服务存活检查返回 HTTP ([0-9]+)$`)
	liveCommitRunRule    = regexp.MustCompile(`^提交 (.+) · 已运行 (.+)$`)
	liveCommitRule       = regexp.MustCompile(`^提交 (.+)$`)
	liveRunRule          = regexp.MustCompile(`^已运行 (.+)$`)
	queueOKRule          = regexp.MustCompile(`^有 ([0-9]+) 个任务在排队，最久的等了 (.+)，在正常范围内。$`)
	queueSlowRule        = regexp.MustCompile(`^有 ([0-9]+) 个任务在排队，最久的等了 (.+)，比平时慢。$`)
	queueDispatchRule    = regexp.MustCompile(`^有 ([0-9]+) 个任务已派发但最久 (.+) 没有开始执行。$`)
	queueStaleBothRule   = regexp.MustCompile(`^有 ([0-9]+) 个任务排队超过 15 分钟仍未执行（最久已等待 (.+)），另外 ([0-9]+) 个任务在正常排队。$`)
	queueStaleOnlyRule   = regexp.MustCompile(`^当前没有新任务排队；有 ([0-9]+) 个任务排队超过 15 分钟仍未执行，最久的已等待 (.+)。$`)
	queueDispatchBad     = regexp.MustCompile(`^有 ([0-9]+) 个任务已派发但最久 (.+) 仍未开始执行。$`)
	queueWaitRule        = regexp.MustCompile(`^排队最久的任务已经等了 (.+)，通常说明没有可用的运行时在领任务。$`)
	queueOldestWithWS    = regexp.MustCompile(`^等待最久的是智能体「([^」]*)」（工作区「([^」]*)」）的任务；请检查该智能体对应的运行时是否在线；若任务已不需要，可在 Multica 中取消。$`)
	queueOldestRule      = regexp.MustCompile(`^等待最久的是智能体「([^」]*)」的任务；请检查该智能体对应的运行时是否在线；若任务已不需要，可在 Multica 中取消。$`)
	freshBadRule         = regexp.MustCompile(`^([0-9]+) 个数据源更新异常，相关页面的数字会停在旧数据。$`)
	freshUnknownRule     = regexp.MustCompile(`^([0-9]+) 个数据源读不到状态，无法确认数据是否最新。$`)
	consistencyRawRule   = regexp.MustCompile(`^明细无记录，页面显示 (.+) token。可能残留了已删除运行的汇总数据。$`)
	consistencyOkRule    = regexp.MustCompile(`^页面值与明细汇总一致，差异 ([0-9]+)%。$`)
	consistencyWarnRule  = regexp.MustCompile(`^页面值较明细汇总高 ([0-9]+)%，可能存在少量重复统计。$`)
	consistencyOverRule  = regexp.MustCompile(`^明细汇总 (.+)，页面显示 (.+)，多计 ([0-9]+)%。原因为历史统计存在重复计算，算法调整后该时段未重新汇总，费用与 Token 高于实际值。需由 Multica 侧重新汇总该时段数据。$`)
	consistencyUnderRule = regexp.MustCompile(`^明细汇总 (.+)，页面仅显示 (.+)，少计 ([0-9]+)%。可能为上次汇总未完成。需由 Multica 侧重新汇总该时段数据。$`)
	crossOkRule          = regexp.MustCompile(`^五个分类汇总一致（(.+) Token）。$`)
	crossBadRule         = regexp.MustCompile(`^与明细总量不一致：(.+)。$`)
	crossItemRule        = regexp.MustCompile(`^(按智能体|按工作区|按模型|按模型供应商|按成员)(多计|少计) (.+)$`)
	segmentLastRule      = regexp.MustCompile(`^最近一条记录在(.+)前$`)
	segmentCollectRule   = regexp.MustCompile(`^最近一次成功采集在(.+)前$`)
	segmentLatestRule    = regexp.MustCompile(`^最新用量数据在(.+)$`)
	segmentBadRunRule    = regexp.MustCompile(`^采集任务超过(.+)没有跑完，用量页会停在旧数据$`)
)

var opsRules = []opsRule{
	{liveReturnedRule, func(m []string) string { return fmt.Sprintf("Main service liveness check returned HTTP %s", m[1]) }},
	{liveCommitRunRule, func(m []string) string { return fmt.Sprintf("Commit %s · Uptime %s", m[1], enSpan(m[2])) }},
	{liveCommitRule, func(m []string) string { return fmt.Sprintf("Commit %s", m[1]) }},
	{liveRunRule, func(m []string) string { return fmt.Sprintf("Uptime %s", enSpan(m[1])) }},
	{queueOKRule, func(m []string) string {
		return fmt.Sprintf("%s tasks queued; oldest wait %s, within normal range.", m[1], enSpan(m[2]))
	}},
	{queueSlowRule, func(m []string) string {
		return fmt.Sprintf("%s tasks queued; oldest wait %s, slower than usual.", m[1], enSpan(m[2]))
	}},
	{queueDispatchRule, func(m []string) string {
		return fmt.Sprintf("%s tasks dispatched but the oldest has not started for %s.", m[1], enSpan(m[2]))
	}},
	{queueStaleBothRule, func(m []string) string {
		return fmt.Sprintf("%s tasks have been queued for over 15 minutes without running (oldest wait %s); %s more tasks are queued normally.", m[1], enSpan(m[2]), m[3])
	}},
	{queueStaleOnlyRule, func(m []string) string {
		return fmt.Sprintf("No new tasks are queued; %s tasks have been queued for over 15 minutes without running, oldest wait %s.", m[1], enSpan(m[2]))
	}},
	{queueDispatchBad, func(m []string) string {
		return fmt.Sprintf("%s tasks dispatched but none have started for %s.", m[1], enSpan(m[2]))
	}},
	{queueWaitRule, func(m []string) string {
		return fmt.Sprintf("The oldest queued task has waited %s, usually meaning no runtime is available to pick up tasks.", enSpan(m[1]))
	}},
	{queueOldestWithWS, func(m []string) string {
		return fmt.Sprintf("Oldest queued task belongs to agent \"%s\" (workspace \"%s\"); check whether that agent's runtime is online; if the task is no longer needed, cancel it in Multica.", m[1], m[2])
	}},
	{queueOldestRule, func(m []string) string {
		return fmt.Sprintf("Oldest queued task belongs to agent \"%s\"; check whether that agent's runtime is online; if the task is no longer needed, cancel it in Multica.", m[1])
	}},
	{freshBadRule, func(m []string) string {
		return fmt.Sprintf("%s data sources are not updating normally; numbers on affected pages will stay stale.", m[1])
	}},
	{freshUnknownRule, func(m []string) string {
		return fmt.Sprintf("Cannot read status for %s data sources; cannot confirm whether data is current.", m[1])
	}},
	{consistencyRawRule, func(m []string) string {
		return fmt.Sprintf("No detail records; the page shows %s tokens. Rollup data from deleted runs may remain.", m[1])
	}},
	{consistencyOkRule, func(m []string) string {
		return fmt.Sprintf("Page value matches the detail total (difference %s%%).", m[1])
	}},
	{consistencyWarnRule, func(m []string) string {
		return fmt.Sprintf("Page value is %s%% higher than the detail total; some duplicate counting may exist.", m[1])
	}},
	{consistencyOverRule, func(m []string) string {
		return fmt.Sprintf("Detail total %s; page shows %s, overcounting by %s%%. Historical duplicate counting was not re-rolled up for this period after the algorithm change, so cost and tokens are higher than actual. Ask the Multica side to re-roll-up this period.", m[1], m[2], m[3])
	}},
	{consistencyUnderRule, func(m []string) string {
		return fmt.Sprintf("Detail total %s; page shows only %s, undercounting by %s%%. The previous rollup may not have finished. Ask the Multica side to re-roll-up this period.", m[1], m[2], m[3])
	}},
	{crossOkRule, func(m []string) string {
		return fmt.Sprintf("All five dimension totals match (%s tokens).", m[1])
	}},
	{crossBadRule, func(m []string) string {
		return fmt.Sprintf("Inconsistent with detail total: %s.", translateCrossItems(m[1]))
	}},
}

var segmentRules = []opsRule{
	{segmentLastRule, func(m []string) string { return fmt.Sprintf("Last record %s ago", enAgo(m[1])) }},
	{segmentCollectRule, func(m []string) string { return fmt.Sprintf("Last successful collection %s ago", enAgo(m[1])) }},
	{segmentLatestRule, func(m []string) string { return fmt.Sprintf("Latest usage data at %s", m[1]) }},
	{segmentBadRunRule, func(m []string) string {
		return fmt.Sprintf("Collection job exceeded %s without finishing; Usage will show stale data", enAgo(m[1]))
	}},
}

var (
	spanRe   = regexp.MustCompile(`^([0-9]+(\.[0-9]+)?) (秒|分钟|小时|天)$`)
	agoRe    = regexp.MustCompile(`^([0-9]+(\.[0-9]+)?) (分钟|小时|天)$`)
	appendRe = regexp.MustCompile(`^ 另有 ([0-9]+) 个任务已派发但最久 (.+) 没有开始。$`)
)

func enSpan(s string) string {
	s = strings.TrimSpace(s)
	if m := spanRe.FindStringSubmatch(s); m != nil {
		unit := map[string]string{"秒": "s", "分钟": "m", "小时": "h", "天": "d"}[m[3]]
		return m[1] + unit
	}
	return s
}

func enAgo(s string) string {
	s = strings.TrimSpace(s)
	if s == "不到 1 分钟" {
		return "less than 1 min"
	}
	if m := agoRe.FindStringSubmatch(s); m != nil {
		unit := map[string]string{"分钟": " min", "小时": "h", "天": "d"}[m[3]]
		return m[1] + unit
	}
	return s
}

func translateCrossItems(s string) string {
	parts := strings.Split(s, "、")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		m := crossItemRule.FindStringSubmatch(part)
		if m == nil {
			out = append(out, part)
			continue
		}
		dim := map[string]string{"按智能体": "By agent", "按工作区": "By workspace", "按模型": "By model", "按模型供应商": "By provider", "按成员": "By member"}[m[1]]
		verb := map[string]string{"多计": "overcounts", "少计": "undercounts"}[m[2]]
		amount := strings.TrimSuffix(m[3], " Token") + " tokens"
		out = append(out, fmt.Sprintf("%s %s %s", dim, verb, amount))
	}
	return strings.Join(out, "; ")
}

func translateResponseString(s string, demo bool) string {
	if s == "" {
		return s
	}
	if v, ok := backendEnglish[s]; ok {
		return v
	}
	if v, ok := backendMessagesEnglish[s]; ok {
		return v
	}
	if demo {
		if v, ok := demoEnglish[s]; ok {
			return v
		}
	}
	if v, ok := translateOpsString(s); ok {
		return v
	}
	for _, rule := range backendMessageRules {
		if m := rule.re.FindStringSubmatch(s); m != nil {
			return rule.build(m)
		}
	}
	return s
}

func translateOpsString(s string) (string, bool) {
	if idx := strings.LastIndex(s, " 另有 "); idx > 0 {
		if m := appendRe.FindStringSubmatch(s[idx:]); m != nil {
			if head, ok := translateOpsString(s[:idx]); ok {
				return head + fmt.Sprintf(" Additionally, %s tasks were dispatched but the oldest has not started for %s.", m[1], enSpan(m[2])), true
			}
		}
	}
	if strings.Contains(s, "；") {
		parts := strings.Split(s, "；")
		out := make([]string, 0, len(parts))
		okAll := true
		for _, part := range parts {
			if v, ok := opsSegmentEnglish[part]; ok {
				out = append(out, v)
				continue
			}
			if v, ok := backendEnglish[part]; ok {
				out = append(out, v)
				continue
			}
			translated := false
			for _, rule := range segmentRules {
				if m := rule.re.FindStringSubmatch(part); m != nil {
					out = append(out, rule.build(m))
					translated = true
					break
				}
			}
			if !translated {
				okAll = false
				break
			}
		}
		if okAll {
			return strings.Join(out, "; "), true
		}
	}
	for _, rule := range opsRules {
		if m := rule.re.FindStringSubmatch(s); m != nil {
			return rule.build(m), true
		}
	}
	if idx := strings.Index(s, "；"); idx < 0 {
		// single-segment freshness details（「还没有任何用量数据」等）
		if v, ok := opsSegmentEnglish[s]; ok {
			return v, true
		}
		for _, rule := range segmentRules {
			if m := rule.re.FindStringSubmatch(s); m != nil {
				return rule.build(m), true
			}
		}
	}
	return "", false
}

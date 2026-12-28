package store

import "sort"

// 失败原因分类对齐 Multica 统计页（packages/core/dashboard/failure-class.ts）：
// agent_task_queue.failure_reason 有二十多个原始值，直接进图太碎，压成七类；
// 原始原因仍在 Reasons 里给出，点开「错误码」能看到全量。
//
// 顺序即图里的堆叠顺序：最该先处理的在前，兜底的「其他」在最后。
var failureClassOrder = []string{"auth", "rate_limit", "timeout", "provider", "runtime", "agent", "other"}

// reasonClass 把原始 failure_reason 映射到展示分类。
// 表里没有的值（后端比看板新）落到 other，保证分类合计等于失败总数。
var reasonClass = map[string]string{
	// 凭证 / 权限
	"agent_error.provider_auth_or_access": "auth",
	"agent_error.missing_config":          "auth",

	// 额度与限流：运营动作相同，都是「等一等或提额度」
	"agent_error.provider_capacity_or_rate_limit": "rate_limit",
	"agent_error.provider_quota_limit":            "rate_limit",

	// 跑太久：平台侧超时与智能体自身超时都读作「这次卡住了」
	"timeout":                   "timeout",
	"agent_error.agent_timeout": "timeout",
	"codex_semantic_inactivity": "timeout",

	// 模型服务报错或拒绝了请求
	"agent_error.provider_server_error":          "provider",
	"agent_error.provider_network":               "provider",
	"agent_error.model_not_found_or_unavailable": "provider",
	"api_invalid_request":                        "provider",

	// 执行环境：守护进程离线 / 重启、任务没人接、本地运行时缺可执行文件或版本过旧
	"runtime_offline":                         "runtime",
	"runtime_recovery":                        "runtime",
	"queued_expired":                          "runtime",
	"agent_error.runtime_missing_executable":  "runtime",
	"agent_error.runtime_version_unsupported": "runtime",
	"skill_bundle_unavailable":                "runtime",
	"runtime_cli_timeout":                     "runtime",
	"environment_prepare_failed":              "runtime",

	// 智能体自身产出失败
	"agent_error.process_failure":             "agent",
	"codex_resume_oversized":                  "agent",
	"agent_error.empty_or_unparseable_output": "agent",
	"agent_error.context_overflow":            "agent",
	"iteration_limit":                         "agent",
	"agent_blocked":                           "agent",

	// 兜底与历史粗粒度值
	"agent_error.unknown": "other",
	"agent_error":         "other",
	"manual":              "other",
	"unclassified":        "other",
}

// failureClassOf 把原始原因折成展示分类。空字符串是「成功」的占位，不应当传入；
// 真传进来也只会落到 other，不会悄悄污染分类合计。
func failureClassOf(reason string) string {
	if class, ok := reasonClass[reason]; ok {
		return class
	}
	return "other"
}

func failureClassRank(class string) int {
	for i, c := range failureClassOrder {
		if c == class {
			return i
		}
	}
	return len(failureClassOrder)
}

// emptyFailureClasses 给每一天准备七类全 0 的底图，前端不用做存在性判断。
func emptyFailureClasses() map[string]int64 {
	out := make(map[string]int64, len(failureClassOrder))
	for _, c := range failureClassOrder {
		out[c] = 0
	}
	return out
}

// failureBucket 是一条 (日期/智能体, 原始原因) 的计数，只在 store 内部流转。
type failureBucket struct {
	Date   string
	Reason string
	Count  int64
}

// failureBucketRows 是同一实体（某天或某个智能体）的聚合结果。
type failureBucketRows struct {
	Completed int64
	ByReason  map[string]int64
}

func (b *failureBucketRows) add(reason string, count int64) {
	if b.ByReason == nil {
		b.ByReason = map[string]int64{}
	}
	if reason == "" {
		// 空原因代表这条运行成功了，是分母的一部分，不进失败分类。
		b.Completed += count
		return
	}
	b.ByReason[reason] += count
}

func (b failureBucketRows) failed() int64 {
	var n int64
	for _, c := range b.ByReason {
		n += c
	}
	return n
}

func (b failureBucketRows) total() int64 { return b.Completed + b.failed() }

func (b failureBucketRows) classes() map[string]int64 {
	out := emptyFailureClasses()
	for reason, count := range b.ByReason {
		out[failureClassOf(reason)] += count
	}
	return out
}

// sortFailureClasses 输出非零分类，按次数降序、同类次数按固定顺序排，图里颜色稳定。
func sortFailureClasses(counts map[string]int64) []FailureClassCount {
	out := make([]FailureClassCount, 0, len(failureClassOrder))
	for class, count := range counts {
		if count > 0 {
			out = append(out, FailureClassCount{Name: class, Count: count})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return failureClassRank(out[i].Name) < failureClassRank(out[j].Name)
	})
	return out
}

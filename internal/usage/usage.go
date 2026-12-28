package usage

import (
	"math"
	"strings"
)

// TicksPerUSD is Multica 的权威成本单位：1 tick = 1e-10 USD。
// 见 server/migrations/213_task_usage_authoritative_cost.up.sql。
const TicksPerUSD = 1e10

// CostUSD 把 provider 上报的 cost_usd_ticks 转成美元。
func CostUSD(ticks int64) float64 {
	if ticks == 0 {
		return 0
	}
	return float64(ticks) / TicksPerUSD
}

// ClampDays 对齐 Multica 统计页可选范围：缺省 30 天，上限 365 天。
func ClampDays(days int) int {
	if days <= 0 {
		return 30
	}
	if days > 365 {
		return 365
	}
	return days
}

// TotalTokens 汇总四类 token。
func TotalTokens(input, output, cacheRead, cacheWrite int64) int64 {
	return input + output + cacheRead + cacheWrite
}

// CacheHitRate 是 prompt 缓存命中率：cache_read / (input + cache_read + cache_write)。
//
// 分母是「输入侧」的全部 token：三个桶（input / cacheRead / cacheWrite）互斥，
// 合起来就是一次请求的输入侧总量。output 不是输入侧流量，不进分母。
// 调用方必须先各自求和再调用，得到的是「和之比」而非「逐行百分比的平均」。
//
// 与上游 packages/views/runtimes/utils.ts 的 cacheHitRatePercent 保持一致：
// 分母含 cacheWrite。此前看板漏掉 cacheWrite，cacheWrite 越大两侧数字差异越大。
//
// 返回值语义：分母为 0（没有任何输入侧用量）时返回 -1，调用方据此显示「—」
// 而不是「0%」——「没有数据」与「命中率为零」是两件事。
// 其余情况返回 0–100 的百分数：普通值四舍五入到整数，恰好 100% 保留 100，
// 其余封顶 99（避免把四舍五入的 99.6% 误报成「完全命中」）。
func CacheHitRate(input, cacheRead, cacheWrite int64) float64 {
	den := input + cacheRead + cacheWrite
	if den <= 0 {
		return -1
	}
	percent := float64(cacheRead) / float64(den) * 100
	if percent >= 100 {
		return 100
	}
	rounded := math.Round(percent)
	if rounded > 99 {
		return 99
	}
	return rounded
}

// 运行时部署类型：按 agent_runtime.runtime_mode 归类。
// 上游目前上报 local / cloud；cloud_service 预留给托管运行时场景。
const (
	DeployLocal        = "local"
	DeployCloudService = "cloud_service"
	DeployCloud        = "cloud"
)

// RuntimeHostname 取运行时机器的展示主机名：优先运行时名括号里的部分
// （形如 "Claude (worker-01)"），否则取 device_info 在 " · " 之前的第一段。
func RuntimeHostname(name, device string) string {
	if i := strings.LastIndex(name, "("); i >= 0 {
		if j := strings.LastIndex(name, ")"); j > i+1 {
			if host := strings.TrimSpace(name[i+1 : j]); host != "" {
				return host
			}
		}
	}
	first := strings.TrimSpace(strings.SplitN(device, "·", 2)[0])
	return first
}

// DeployType 把 runtime_mode 归一为展示用部署类型。
func DeployType(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "cloud_service":
		return DeployCloudService
	case "cloud":
		return DeployCloud
	default:
		return DeployLocal
	}
}

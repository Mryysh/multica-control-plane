package appdb

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

// Price 是一条人工维护的模型价目（USD / 1M tokens）。
// Key 是用量侧上报的模型名：裸模型名（gpt-5.4）、vendor/model（cursor/auto）、
// 运行时自命名（custom-local:*），以及运行时原样上报的展示名
// （antigravity/Gemini 4 Neon (High)、demo/group/glm53-failover）。
type Price struct {
	Key        string  `json:"key"`
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cache_read"`
	CacheWrite float64 `json:"cache_write"`
	// IsFree 表示这一行是「已确认免费」，四段单价必须都是 0。
	// 不标这一位的 0 价行只说明「现在是 0」，可能是免费也可能是还没填价。
	IsFree    bool      `json:"is_free"`
	Source    string    `json:"source,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
	UpdatedBy string    `json:"updated_by,omitempty"`
}

// PriceAlias 是一条显式别名：把用量侧上报的用量标识（provider/model）人工绑到
// 一条已经存在的价目行，估算时按那一行计价。绑定是人工决定，不做模糊推断。
type PriceAlias struct {
	UsageKey  string    `json:"usage_key"`
	PriceKey  string    `json:"price_key"`
	Note      string    `json:"note,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy string    `json:"created_by,omitempty"`
}

// PriceIgnore 是一条「不计价」标记：用量名确认无需计价，不再计入缺价目提醒。
// 估算费用仍按 0 记，统计口径不变；与价目行、别名互斥——同名用量补价或绑定别名时自动清除。
type PriceIgnore struct {
	UsageKey  string    `json:"usage_key"`
	Note      string    `json:"note,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy string    `json:"created_by,omitempty"`
}

var (
	// ErrInvalidPriceKey 价目 key 不合法。
	ErrInvalidPriceKey = fmt.Errorf("invalid price key")
	// ErrInvalidPriceValue 价目数值不合法（负数、NaN、Inf 或超出上限）。
	ErrInvalidPriceValue = fmt.Errorf("invalid price value")
	// ErrFreePriceNotZero 标了免费却填了非 0 单价。
	ErrFreePriceNotZero = errors.New("free price must be zero")
	// ErrInvalidAlias 别名两端的 key 不合法，或两端是同一个名字。
	ErrInvalidAlias = errors.New("invalid price alias")
	// ErrAliasTargetMissing 别名指向的价目行不存在。
	ErrAliasTargetMissing = errors.New("alias target price not found")
	// ErrAliasSourcePriced 用量名自己已经是价目行，不需要别名。
	ErrAliasSourcePriced = errors.New("alias source already priced")
	// ErrPriceInUse 价目行仍被别名引用，不能删。
	ErrPriceInUse = errors.New("price referenced by aliases")
)

// maxPriceUSD 单价上限（USD / 百万 Token）。已知最贵的型号在 100 档，
// 10000 留足余量，同时挡掉单位填错（按每 token 填会得到百万倍数值）。
const maxPriceUSD = 10000

// ValidPriceKey 校验价目 key 的结构：非空、长度 ≤ 128、不含控制字符。
//
// 刻意不限制字符集：用量侧会原样上报带空格、括号与大写的展示名
// （antigravity/Gemini 4 Neon (High)），这些名字正是「未映射型号」药丸
// 填进表单的值。限制字符集会让系统自己产生的待补型号永远补不上价。
func ValidPriceKey(key string) bool {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 128 {
		return false
	}
	for _, r := range key {
		// 控制字符会让 key 在表格与 CSV 里错行，也会让删除时的 URL 参数难以核对。
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// validPriceValue 单价必须是非负的有限数，且不超过上限。
// 负单价会绕过 usage.CacheSavings 的 rate.Input <= rate.CacheRead 判断，
// 把缓存节省算成负数；NaN 会在 JSON 序列化时变成 null，被读成 0 价。
func validPriceValue(v float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	return v >= 0 && v <= maxPriceUSD
}

// ValidPriceValues 四段单价一起校验，返回第一处不合法的字段名。
func ValidPriceValues(p Price) (string, bool) {
	for _, f := range []struct {
		name string
		v    float64
	}{
		{"input", p.Input},
		{"output", p.Output},
		{"cache_read", p.CacheRead},
		{"cache_write", p.CacheWrite},
	} {
		if !validPriceValue(f.v) {
			return f.name, false
		}
	}
	return "", true
}

// PriceSkip 是一条被导入跳过的价目，Key 是原样上报的键，Reason 是稳定代码
// （key_invalid / value_invalid），界面负责翻成中文。
type PriceSkip struct {
	Key    string `json:"key"`
	Reason string `json:"reason"`
}

const (
	SkipKeyInvalid   = "key_invalid"
	SkipValueInvalid = "value_invalid"
	SkipFreeNotZero  = "free_not_zero"
)

// PriceImportResult 是批量导入的结果：写入条数与被跳过的明细。
// 以前只返回条数，跳过的记录只写进审计，界面上看不到——管理员会以为全量进去了。
type PriceImportResult struct {
	Imported int         `json:"imported"`
	Skipped  []PriceSkip `json:"skipped"`
}

// skipReason 把校验错误归成稳定代码，供界面展示与统计。
func skipReason(err error) string {
	switch {
	case errors.Is(err, ErrInvalidPriceKey):
		return SkipKeyInvalid
	case errors.Is(err, ErrInvalidPriceValue):
		return SkipValueInvalid
	case errors.Is(err, ErrFreePriceNotZero):
		return SkipFreeNotZero
	default:
		return "unknown"
	}
}

// checkPrice 在归一化之前校验，避免 roundPrice 把 NaN / Inf 先收成 0
// 而让校验形同虚设。返回不合法的原因，供 API 层翻成中文与导入明细使用。
func checkPrice(p Price) error {
	if !ValidPriceKey(p.Key) {
		return fmt.Errorf("%w: %q", ErrInvalidPriceKey, p.Key)
	}
	if field, ok := ValidPriceValues(p); !ok {
		return fmt.Errorf("%w: %s", ErrInvalidPriceValue, field)
	}
	// 标了免费就必须四段都是 0：让「免费」与「非 0 单价」同时成立，界面上会自相矛盾。
	if p.IsFree && (p.Input != 0 || p.Output != 0 || p.CacheRead != 0 || p.CacheWrite != 0) {
		return fmt.Errorf("%w: %q", ErrFreePriceNotZero, p.Key)
	}
	return nil
}

// allZeroPrice 四段单价都是 0。
func allZeroPrice(p Price) bool {
	return p.Input == 0 && p.Output == 0 && p.CacheRead == 0 && p.CacheWrite == 0
}

// keepFreeOnImport 决定批量导入后这一行还算不算「已确认免费」。
// 导入自己标了免费就按导入；没标但原来标过、且导入的单价仍全是 0 时保留原标记
// （价目快照里没有 is_free 字段，不保留就会把人工确认静默抹掉）；
// 导入的单价非 0 说明不再免费，按导入取消标记。
func keepFreeOnImport(existingFree bool, p Price) bool {
	if p.IsFree {
		return true
	}
	return existingFree && allZeroPrice(p)
}

// ValidPriceAlias 两端 key 都要过价目 key 的结构校验，且不能指向自己。
func ValidPriceAlias(usageKey, priceKey string) bool {
	usageKey = strings.TrimSpace(usageKey)
	priceKey = strings.TrimSpace(priceKey)
	return ValidPriceKey(usageKey) && ValidPriceKey(priceKey) && usageKey != priceKey
}

func normalizeAlias(a PriceAlias) PriceAlias {
	a.UsageKey = strings.TrimSpace(a.UsageKey)
	a.PriceKey = strings.TrimSpace(a.PriceKey)
	a.Note = strings.TrimSpace(a.Note)
	return a
}

func normalizePrice(p Price) Price {
	p.Key = strings.TrimSpace(p.Key)
	p = roundPrice(p)
	if p.Source == "" {
		p.Source = "manual"
	}
	return p
}

// roundPrice 读出时也收一遍，库里已有的二进制尾巴不用等重新导入。
func roundPrice(p Price) Price {
	p.Input = usage.RoundMoney(p.Input)
	p.Output = usage.RoundMoney(p.Output)
	p.CacheRead = usage.RoundMoney(p.CacheRead)
	p.CacheWrite = usage.RoundMoney(p.CacheWrite)
	return p
}

// memory 实现在 memory.go 里追加（保持单文件职责清晰这里只放公共类型）。

// priceFilterQ 过滤辅助：按 key 子串匹配。
func priceMatchQ(items []Price, q string) []Price {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return items
	}
	out := make([]Price, 0, len(items))
	for _, p := range items {
		if strings.Contains(strings.ToLower(p.Key), q) {
			out = append(out, p)
		}
	}
	return out
}

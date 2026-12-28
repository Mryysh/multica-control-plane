package usage

import (
	"strconv"
	"sync"
	"testing"
)

// 价目懒加载缓存必须是并发安全的：/api/usage 在多个 goroutine 里折日聚合，
// 普通 map 并发读写会直接 fatal（concurrent map read and map write）。
func TestCanonicalCandidatesConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = canonicalCandidates("vendor/model-" + strconv.Itoa(i%8))
		}(i)
	}
	wg.Wait()
}

func TestEstimateCostCursorAuto(t *testing.T) {
	got := EstimateCost(Priceable{
		Provider: "cursor", Model: "auto",
		InputTokens: 1_000_000, OutputTokens: 1_000_000,
		CacheReadTokens: 1_000_000, CacheWriteTokens: 1_000_000,
	})
	want := 1.25 + 6 + 0.25
	if diff := got - want; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("cursor/auto = %v, want %v", got, want)
	}
}

func TestUnknownSuffixStaysUnpriced(t *testing.T) {
	// 官方价不做前缀模糊匹配：gpt-5.6-sol-ultra 没有单独价目，保持未计价；
	// 只有看板 model_price 里显式维护的兜底行才会命中（见 pricing_fallback_test.go）。
	if IsPriced("gpt-5.6-sol-ultra", "cursor") {
		t.Fatal("gpt-5.6-sol-ultra 不应按前缀借用官方价")
	}
	if got := EstimateCost(Priceable{Provider: "cursor", Model: "gpt-5.6-sol-ultra", InputTokens: 1_000_000}); got != 0 {
		t.Fatalf("unpriced cost = %v, want 0", got)
	}
}

func TestEstimateCostAuthoritativePlusUncosted(t *testing.T) {
	uncIn := int64(1_000_000)
	uncOut := int64(1_000_000)
	zero := int64(0)
	got := EstimateCost(Priceable{
		Model:                    "gpt-5.4",
		InputTokens:              2_000_000,
		OutputTokens:             2_000_000,
		CostTicks:                1e10, // $1 authoritative
		UncostedInputTokens:      &uncIn,
		UncostedOutputTokens:     &uncOut,
		UncostedCacheReadTokens:  &zero,
		UncostedCacheWriteTokens: &zero,
	})
	// $1 + 1M*$2.50 + 1M*$15 = $18.5
	want := 1 + 2.50 + 15
	if diff := got - want; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("mixed cost = %v, want %v", got, want)
	}
}

func TestEstimateCostAuthoritativeWithoutSplitDoesNotDoubleCharge(t *testing.T) {
	got := EstimateCost(Priceable{
		Model:       "gpt-5.4",
		InputTokens: 1_000_000,
		CostTicks:   2e10, // $2, no uncosted_* → do not also estimate
	})
	if got != 2 {
		t.Fatalf("got %v, want 2", got)
	}
}

func TestAnthropicDotDashAndContextTag(t *testing.T) {
	if !IsPriced("claude-opus-4.7", "") {
		t.Fatal("dot form should resolve")
	}
	if !IsPriced("claude-opus-4-7[1m]", "") {
		t.Fatal("context tag should resolve")
	}
}

func TestGenericAutoScopedByProvider(t *testing.T) {
	if EstimateCost(Priceable{Provider: "acme", Model: "auto", InputTokens: 1_000_000}) != 0 {
		t.Fatal("acme/auto must not inherit cursor/auto")
	}
	if !IsPriced("auto", "cursor") {
		t.Fatal("cursor/auto should be priced")
	}
}

func TestEstimateCostBreakdownSplitsCategories(t *testing.T) {
	got := EstimateCostBreakdown(Priceable{
		Provider: "cursor", Model: "auto",
		InputTokens: 1_000_000, OutputTokens: 1_000_000,
		CacheReadTokens: 1_000_000, CacheWriteTokens: 1_000_000,
	})
	if diff := got.Input - 1.25; abs(diff) > 1e-9 {
		t.Fatalf("input = %v, want 1.25", got.Input)
	}
	if diff := got.Output - 6; abs(diff) > 1e-9 {
		t.Fatalf("output = %v, want 6", got.Output)
	}
	if diff := got.CacheRead - 0.25; abs(diff) > 1e-9 {
		t.Fatalf("cacheRead = %v, want 0.25", got.CacheRead)
	}
	if got.CacheWrite != 0 {
		t.Fatalf("cacheWrite = %v, want 0 (cursor/auto write rate is 0)", got.CacheWrite)
	}
	if diff := got.Total() - EstimateCost(Priceable{
		Provider: "cursor", Model: "auto",
		InputTokens: 1_000_000, OutputTokens: 1_000_000,
		CacheReadTokens: 1_000_000, CacheWriteTokens: 1_000_000,
	}); abs(diff) > 1e-9 {
		t.Fatalf("breakdown total %v != EstimateCost", got.Total())
	}
}

func TestEstimateCostBreakdownSpreadsAuthoritative(t *testing.T) {
	got := EstimateCostBreakdown(Priceable{
		Model:       "gpt-5.4",
		InputTokens: 1_000_000, OutputTokens: 1_000_000,
		CostTicks: 2e10, // $2, no uncosted split → shape by rates
	})
	// rates 2.50 / 15 → 17.5 shape, scale = 2/17.5
	wantIn := 2.50 * (2 / 17.5)
	wantOut := 15 * (2 / 17.5)
	if abs(got.Input-wantIn) > 1e-9 || abs(got.Output-wantOut) > 1e-9 {
		t.Fatalf("got %+v, want input=%v output=%v", got, wantIn, wantOut)
	}
	if abs(got.Total()-2) > 1e-9 {
		t.Fatalf("total = %v, want 2", got.Total())
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func TestRoundMoneyDropsBinaryTail(t *testing.T) {
	// 0.00000086 美元/token × 1e6，不收口会变成 0.8599999999999999。
	got := strconv.FormatFloat(RoundMoney(0.00000086*1e6), 'f', -1, 64)
	if got != "0.86" {
		t.Fatalf("per-token scale = %s", got)
	}
	if strconv.FormatFloat(RoundMoney(0.0000008*1e6), 'f', -1, 64) != "0.8" {
		t.Fatal("0.8 tail")
	}
	if RoundMoney(0) != 0 {
		t.Fatal("zero")
	}
}

func TestCollectUnmapped(t *testing.T) {
	// cursor/auto 命中官方价；带未知后缀的 gpt-5.6-sol-ultra 与 acme/auto 都算缺价。
	got := CollectUnmapped([]Priceable{
		{Provider: "cursor", Model: "auto", InputTokens: 10},
		{Provider: "cursor", Model: "gpt-5.6-sol-ultra", InputTokens: 10},
		{Provider: "acme", Model: "auto", InputTokens: 10},
	})
	if len(got) != 2 || got[0].Key != "acme/auto" || got[1].Key != "cursor/gpt-5.6-sol-ultra" {
		t.Fatalf("got %#v", got)
	}
}

// 未映射分类：待补价型号、模型名未上报、网关路由分组分开，界面才能把无法自动计价的单独归类。
func TestUnmappedKind(t *testing.T) {
	cases := map[string]string{
		"antigravity/gemini-pro-orchestrator": UnmappedKindModel,
		"codebuddy/model-std":                 UnmappedKindModel,
		"mcode/unknown":                       UnmappedKindUnreported,
		"opencode/unknown":                    UnmappedKindUnreported,
		"cursor/auto":                         UnmappedKindUnreported,
		"unknown":                             UnmappedKindUnreported,
		"":                                    UnmappedKindUnreported,
		"demo/group/custom-failover":          UnmappedKindGateway,
		"demo/group/research-failover":        UnmappedKindGateway,
		"group/glm53-failover":                UnmappedKindGateway,
	}
	for key, want := range cases {
		if got := UnmappedKind(key); got != want {
			t.Errorf("UnmappedKind(%q) = %q, want %q", key, got, want)
		}
	}
	got := CollectUnmapped([]Priceable{
		{Provider: "antigravity", Model: "gemini-pro-orchestrator", InputTokens: 100},
		{Provider: "mcode", Model: "unknown", InputTokens: 50},
		{Provider: "demo", Model: "group/custom-failover", InputTokens: 30},
	})
	wantKinds := map[string]string{
		"antigravity/gemini-pro-orchestrator": UnmappedKindModel,
		"mcode/unknown":                       UnmappedKindUnreported,
		"demo/group/custom-failover":          UnmappedKindGateway,
	}
	if len(got) != len(wantKinds) {
		t.Fatalf("got %#v", got)
	}
	for _, m := range got {
		if wantKinds[m.Key] != m.Kind {
			t.Errorf("%s kind = %q, want %q", m.Key, m.Kind, wantKinds[m.Key])
		}
	}
}

// 缺价目清单按未报价 Token 量排序：先补最贵的那个。
func TestCollectUnmappedSortsByTokens(t *testing.T) {
	got := CollectUnmapped([]Priceable{
		{Provider: "acme", Model: "small", InputTokens: 1_000},
		{Provider: "acme", Model: "big", InputTokens: 5_000_000},
		{Provider: "acme", Model: "big", OutputTokens: 1_000_000},
	})
	if len(got) != 2 || got[0].Key != "acme/big" || got[0].Tokens != 6_000_000 || got[1].Key != "acme/small" {
		t.Fatalf("got %#v", got)
	}
}

// 显式别名：三段名这类推导层够不到的写法，靠人工绑定命中价目行。
func TestAliasBindsUsageKeyToPriceRow(t *testing.T) {
	SetPriceOverlay(PriceOverlay{
		Rates:   map[string]Rate{"z-ai/glm-5.3": {Input: 1.5, Output: 4.5}},
		Aliases: map[string]string{"demo/group/glm53-failover": "z-ai/glm-5.3"},
	})
	defer SetPriceOverlay(PriceOverlay{})

	m, ok := Explain("group/glm53-failover", "demo")
	if !ok || m.How != HowAlias || m.CatalogKey != "z-ai/glm-5.3" || m.Input != 1.5 {
		t.Fatalf("别名未生效: %+v ok=%v", m, ok)
	}
	if !IsPriced("group/glm53-failover", "demo") {
		t.Fatal("别名绑定的用量名应算已定价")
	}
	if got := CollectUnmapped([]Priceable{{Provider: "demo", Model: "group/glm53-failover", InputTokens: 10}}); len(got) != 0 {
		t.Fatalf("别名绑定后不应再算缺价: %#v", got)
	}
	// 人工绑定要出现在「自动补上的型号」表里，管理员才看得到它按哪一行算。
	matches := CollectMatches([]Priceable{{Provider: "demo", Model: "group/glm53-failover", InputTokens: 10}})
	if len(matches) != 1 || matches[0].How != HowAlias {
		t.Fatalf("matches = %+v", matches)
	}
}

// 别名优先于模糊匹配：模糊会挑「最长的前后缀」，人工绑定指向哪一行就按哪一行算。
func TestAliasOverridesFuzzyMatch(t *testing.T) {
	SetPriceOverlay(PriceOverlay{
		Rates: map[string]Rate{
			"x-ai/grok-4.7":        {Input: 3, Output: 15},
			"vendor/grok-4.7-fast": {Input: 9, Output: 9},
		},
		Aliases: map[string]string{"acme/grok-4.7-xhigh-fast": "vendor/grok-4.7-fast"},
	})
	defer SetPriceOverlay(PriceOverlay{})

	m, ok := Explain("grok-4.7-xhigh-fast", "acme")
	if !ok || m.How != HowAlias || m.CatalogKey != "vendor/grok-4.7-fast" || m.Input != 9 {
		t.Fatalf("别名应优先于模糊匹配: %+v ok=%v", m, ok)
	}
}

// 别名指向的价目行不存在时不算已定价：宁可继续挂在缺价目清单里，也不按别的行猜。
func TestAliasWithMissingTargetDoesNotResolve(t *testing.T) {
	SetPriceOverlay(PriceOverlay{Aliases: map[string]string{"codebuddy/model-std": "demo-catalog/model"}})
	defer SetPriceOverlay(PriceOverlay{})

	if IsPriced("model-std", "codebuddy") {
		t.Fatal("别名目标不存在时不应算已定价")
	}
}

// 内置价目里已有这个名字时，精确命中优先于别名：别名不会生效。
// 写入别名时只查看板价目表（appdb），查不到代码内置表，所以这种情况界面上标不出来，
// 只在别名卡的说明里写明「用量名自己已经是价目行时别名不生效」。
func TestAliasShadowedByBuiltinExactHit(t *testing.T) {
	SetPriceOverlay(PriceOverlay{
		Rates:   map[string]Rate{"demo-catalog/model": {Input: 0.8, Output: 2.5}},
		Aliases: map[string]string{"claude-sonnet-5": "demo-catalog/model"},
	})
	defer SetPriceOverlay(PriceOverlay{})

	m, ok := Explain("claude-sonnet-5", "")
	if !ok || m.How != HowBuiltin || m.CatalogKey != "claude-sonnet-5" {
		t.Fatalf("内置精确命中应优先于别名: %+v ok=%v", m, ok)
	}
}

// 已确认免费：费用 0、Token 照算、不再算缺价，命中结果带出免费标记。
func TestFreeFlagTravelsWithMatch(t *testing.T) {
	SetPriceOverlay(PriceOverlay{
		Rates:   map[string]Rate{"vendor/free-model": {}},
		Free:    map[string]struct{}{"vendor/free-model": {}},
		Aliases: map[string]string{"codebuddy/model-flash-free": "vendor/free-model"},
	})
	defer SetPriceOverlay(PriceOverlay{})

	m, ok := Explain("model-flash-free", "codebuddy")
	if !ok || !m.Free || m.How != HowAlias {
		t.Fatalf("免费标记应随命中带出: %+v ok=%v", m, ok)
	}
	if got := EstimateCost(Priceable{Provider: "codebuddy", Model: "model-flash-free", InputTokens: 1_000_000}); got != 0 {
		t.Fatalf("cost = %v, want 0", got)
	}
	if got := CollectUnmapped([]Priceable{{Provider: "codebuddy", Model: "model-flash-free", InputTokens: 1_000_000}}); len(got) != 0 {
		t.Fatalf("已确认免费的型号不应算缺价: %#v", got)
	}
}

// 候选建议：只提议不套用，按相似度排序，不相干的不给。
func TestSuggestPriceKeys(t *testing.T) {
	SetPriceOverlay(PriceOverlay{Rates: map[string]Rate{
		"demo-catalog/model":       {Input: 0.8, Output: 2.5},
		"demo-catalog/model-flash": {Input: 0.3, Output: 1},
		"zai/glm-5.3":              {Input: 1.5, Output: 4.5},
	}})
	defer SetPriceOverlay(PriceOverlay{})

	got := SuggestPriceKeys("codebuddy/model-flash-free", 3)
	if len(got) != 1 || got[0].PriceKey != "demo-catalog/model-flash" || got[0].Why != WhyContains {
		t.Fatalf("应只建议 demo-catalog/model-flash: %+v", got)
	}
	// 未映射清单要带上候选，界面上才能一键采用。
	un := CollectUnmapped([]Priceable{{Provider: "codebuddy", Model: "model-std", InputTokens: 10}})
	if len(un) != 1 || len(un[0].Candidates) == 0 || un[0].Candidates[0].PriceKey != "demo-catalog/model" {
		t.Fatalf("未映射清单应带候选: %+v", un)
	}
	// 只差几个字符的近邻要排在「只是同厂商」的候选前面（真实数据里踩过这个坑）。
	SetPriceOverlay(PriceOverlay{Rates: map[string]Rate{
		"deepseek/deepseek-v4-flash": {Input: 0.1},
		"deepseek/deepseek-r1":       {Input: 0.5},
		"deepseek/deepseek-chat":     {Input: 0.2},
	}})
	near := SuggestPriceKeys("codebuddy/custom-local:deepseek-flash", 3)
	if len(near) == 0 || near[0].PriceKey != "deepseek/deepseek-v4-flash" || near[0].Why != WhySimilar {
		t.Fatalf("近邻应排第一: %+v", near)
	}
	if unknown := SuggestPriceKeys("codex/unknown", 3); len(unknown) != 0 {
		t.Fatalf("泛化名不该有候选: %+v", unknown)
	}
	if unrelated := SuggestPriceKeys("acme/totally-unrelated", 3); len(unrelated) != 0 {
		t.Fatalf("不相干的名字不该有候选: %+v", unrelated)
	}

}

// 价格状态按分组名给出：未定价 / 已确认免费 / 已计价，三者要能分开。
func TestCollectPriceStates(t *testing.T) {
	SetPriceOverlay(PriceOverlay{
		Rates:   map[string]Rate{"vendor/free-model": {}},
		Free:    map[string]struct{}{"vendor/free-model": {}},
		Aliases: map[string]string{"codebuddy/model-flash-free": "vendor/free-model"},
	})
	defer SetPriceOverlay(PriceOverlay{})

	got := CollectPriceStates([]Priceable{
		{Provider: "openai", Model: "gpt-5.4", InputTokens: 10},
		{Provider: "codebuddy", Model: "model-flash-free", InputTokens: 10},
		{Provider: "acme", Model: "mystery", InputTokens: 10},
	})
	if got["gpt-5.4"] != PriceStatePriced {
		t.Fatalf("内置精确命中应为 priced: %+v", got)
	}
	if got["codebuddy/model-flash-free"] != PriceStateFree {
		t.Fatalf("别名命中免费行应为 free: %+v", got)
	}
	if got["acme/mystery"] != PriceStateUnpriced {
		t.Fatalf("缺价目应为 unpriced: %+v", got)
	}
}

// 「不计价」标记只影响提醒口径：仍在未映射清单里，但带 ignored 标记；清空覆盖后恢复正常。
func TestCollectUnmappedMarksIgnored(t *testing.T) {
	SetPriceOverlay(PriceOverlay{
		Ignored: map[string]struct{}{"demo/group/research-failover": {}},
	})
	defer SetPriceOverlay(PriceOverlay{})

	got := CollectUnmapped([]Priceable{
		{Provider: "demo", Model: "group/research-failover", InputTokens: 100},
		{Provider: "codebuddy", Model: "model-std", InputTokens: 50},
	})
	if len(got) != 2 {
		t.Fatalf("got %#v", got)
	}
	byKey := map[string]UnmappedModel{}
	for _, m := range got {
		byKey[m.Key] = m
	}
	if !byKey["demo/group/research-failover"].Ignored {
		t.Fatalf("已标记不计价的用量应带 ignored: %+v", byKey)
	}
	if byKey["codebuddy/model-std"].Ignored {
		t.Fatalf("未标记的用量不应带 ignored: %+v", byKey)
	}
	if !IsIgnored("demo/group/research-failover") || IsIgnored("codebuddy/model-std") {
		t.Fatal("IsIgnored 结果不对")
	}
}

// 官方价优先：Multica 主仓 MODEL_PRICING 的单价与候选解析在看板同样生效，
// 看板 model_price 仅在官方未收录的型号上兜底。
func TestOfficialPricingParity(t *testing.T) {
	SetPriceOverlay(PriceOverlay{Rates: map[string]Rate{
		"deepseek/deepseek-v4.1-flash": {Input: 0.05, Output: 0.48, CacheRead: 0.018, CacheWrite: 0},
	}})
	defer SetPriceOverlay(PriceOverlay{})

	m, ok := Explain("deepseek-v4.1-flash", "codebuddy")
	if !ok || m.Source != SourceBuiltin || m.CatalogKey != "deepseek-v4.1-flash" {
		t.Fatalf("deepseek-v4.1-flash 应命中官方价而非 overlay: %+v ok=%v", m, ok)
	}
	if m.Input != 0.30 || m.Output != 1.20 || m.CacheRead != 0.006 || m.CacheWrite != 0.30 {
		t.Fatalf("官方 deepseek-v4.1-flash 单价不对: %+v", m)
	}
	for _, model := range []string{"deepseek/deepseek-v4-flash", "deepseek-chat", "deepseek-reasoner", "deepseek-v4.1-flash-1017"} {
		r, ok := ResolveRate(model, "")
		if !ok || r.Input != 0.30 || r.Output != 1.20 || r.CacheRead != 0.006 {
			t.Fatalf("%s 官方单价 = %+v ok=%v", model, r, ok)
		}
	}
	r, ok := ResolveRate("glm-4.5-flash", "")
	if !ok || r.Input != 0 || r.Output != 0 {
		t.Fatalf("glm-4.5-flash 免费档 = %+v ok=%v", r, ok)
	}
}

// 上游解析规则的看板对应：嵌套前缀、Bedrock、Cursor 变体/Fast、Antigravity 展示名与
// 未知变体保持未计价。逐项与 packages/views/runtimes/utils.test.ts 的同名场景对齐。
func TestOfficialPricingResolverParity(t *testing.T) {
	cases := []struct {
		model, provider string
		ok              bool
		how, catalog    string
		input, output   float64
	}{
		{"custom:anthropic/claude-opus-4.7", "hermes", true, HowBuiltin, "claude-opus-4-7", 5, 25},
		{"us.anthropic.claude-sonnet-5", "claude", true, HowBuiltin, "claude-sonnet-5", 2, 10},
		{"us.anthropic.claude-sonnet-4-5-20250929-v1:0", "claude", true, HowBuiltin, "claude-sonnet-4-5", 3, 15},
		{"auto", "cursor", true, HowBuiltin, "cursor/auto", 1.25, 6},
		{"claude-opus-5-5-high", "cursor", true, HowBuiltin, "cursor/claude-opus-5-5", 4, 20},
		{"gpt-5.6-sol-medium-fast", "cursor", true, HowBuiltin, "cursor/gpt-5.6-sol-fast", 10, 60},
		{"Claude Opus 5.5 (High)", "antigravity", true, HowBuiltin, "claude-opus-5-5", 4, 20},
		{"Gemini 4 Neon (High)", "antigravity", true, HowBuiltin, "gemini-4-neon", 3, 15},
		{"gpt-oss-120b-medium", "antigravity", true, HowBuiltin, "antigravity/gpt-oss-120b", 0.09, 0.36},
		{"claude-sonnet-5-5-high-fast", "cursor", false, "", "", 0, 0},
		{"kimi-k3-fast", "cursor", false, "", "", 0, 0},
		{"glm-5.3-flashx", "", false, "", "", 0, 0},
		{"qwen3.7-plus-extra", "", false, "", "", 0, 0},
		{"k3.1-pro", "acme", false, "", "", 0, 0},
		{"auto", "acme", false, "", "", 0, 0},
	}
	for _, c := range cases {
		m, ok := Explain(c.model, c.provider)
		if ok != c.ok {
			t.Errorf("Explain(%q, %q) ok = %v, want %v (%+v)", c.model, c.provider, ok, c.ok, m)
			continue
		}
		if !ok {
			continue
		}
		if m.How != c.how || m.Source != SourceBuiltin || m.CatalogKey != c.catalog || m.Input != c.input || m.Output != c.output {
			t.Errorf("Explain(%q, %q) = %+v, want how=%s source=builtin catalog=%s input=%v output=%v", c.model, c.provider, m, c.how, c.catalog, c.input, c.output)
		}
	}
}

package usage

import "testing"

// 官方价优先：看板 model_price 只对官方未收录的型号兜底，不能覆盖官方价。
func TestOfficialRatePrecedesOverlay(t *testing.T) {
	SetPriceOverlay(PriceOverlay{Rates: map[string]Rate{
		"gpt-5.4":      {Input: 99, Output: 99},
		"acme/mystery": {Input: 7, Output: 8},
	}})
	defer SetPriceOverlay(PriceOverlay{})

	r, ok := ResolveRate("gpt-5.4", "")
	if !ok || r.Input != 2.50 {
		t.Fatalf("官方价应优先于 overlay: %+v ok=%v", r, ok)
	}
	m, ok := Explain("gpt-5.4", "")
	if !ok || m.Source != SourceBuiltin || m.How != HowBuiltin {
		t.Fatalf("gpt-5.4 应命中官方内置价: %+v ok=%v", m, ok)
	}
	// 官方未收录的型号由 model_price 兜底。
	r, ok = ResolveRate("mystery", "acme")
	if !ok || r.Input != 7 {
		t.Fatalf("官方未收录时应由 overlay 兜底: %+v ok=%v", r, ok)
	}
	m, ok = Explain("mystery", "acme")
	if !ok || m.Source != SourceOverlay || m.How != HowOverlay {
		t.Fatalf("overlay 兜底命中信息不对: %+v ok=%v", m, ok)
	}
	// 清空 overlay 后兜底消失。
	SetPriceOverlay(PriceOverlay{})
	if IsPriced("mystery", "acme") {
		t.Fatal("清空 overlay 后官方未收录的型号不应再算已定价")
	}
}

// 批量导入的价目快照用 vendor/model 键；用量行是裸模型名或带运行时
// provider 前缀时，应通过「裸名 → 唯一 overlay 键」命中（模型价目兜底）。
func TestOverlayBareNameBridge(t *testing.T) {
	SetPriceOverlay(PriceOverlay{Rates: map[string]Rate{
		"moonshotai/kimi-k3-1": {Input: 1, Output: 4, CacheRead: 0.17, CacheWrite: 1},
		"z-ai/glm-9":           {Input: 2, Output: 8, CacheRead: 0.3, CacheWrite: 2},
	}})
	defer SetPriceOverlay(PriceOverlay{})

	r, ok := ResolveRate("kimi-k3-1", "codebuddy")
	if !ok || r.Input != 1 {
		t.Fatalf("裸名未命中 overlay: %+v ok=%v", r, ok)
	}
	if _, ok := ResolveRate("codebuddy/kimi-k3-1", "codebuddy"); !ok {
		t.Fatal("codebuddy/kimi-k3-1 应通过裸名桥接命中 overlay")
	}
	// 同一裸名出现在多个 overlay 键下时不做歧义猜测。
	SetPriceOverlay(PriceOverlay{Rates: map[string]Rate{
		"a/model-x":  {Input: 1, Output: 1},
		"b/model-x":  {Input: 2, Output: 2},
		"z-ai/glm-9": {Input: 2, Output: 8, CacheRead: 0.3, CacheWrite: 2},
	}})
	if _, ok := ResolveRate("model-x", "acme"); ok {
		t.Fatal("歧义裸名不应命中 overlay")
	}
	if r, ok := ResolveRate("glm-9", "codebuddy"); !ok || r.Input != 2 {
		t.Fatalf("唯一裸名应命中: %+v ok=%v", r, ok)
	}
}

// 模型价目兜底的匹配层：网关前缀 / 连字符 / 前后缀，仅在官方未收录时生效；
// 官方已收录的型号仍按官方价。
func TestOverlayFallbackMatchLayers(t *testing.T) {
	SetPriceOverlay(PriceOverlay{Rates: map[string]Rate{
		"z-ai/glm-5.3":               {Input: 1.5, Output: 4.5},
		"z-ai/glm-5.1":               {Input: 1, Output: 3},
		"z-ai/glm-5.3-flash":         {Input: 0.2, Output: 0.8},
		"z-ai/glm-5.3-flashx":        {Input: 0.3, Output: 1},
		"moonshotai/kimi-k3":         {Input: 2, Output: 6},
		"deepseek/deepseek-v4-flash": {Input: 0.14, Output: 0.28},
		"x-ai/grok-4.7":              {Input: 3, Output: 15},
		"demo-catalog/model-preview":        {Input: 0.8, Output: 3.2},
		"cursor/grok-4.7-high":       {Input: 99, Output: 99},
	}})
	defer SetPriceOverlay(PriceOverlay{})

	hits := []struct {
		model, provider string
		input           float64
	}{
		{"demo/external-glm-5.3", "demo", 1.5},
		{"claude/external-glm-5.1", "claude", 1},
		{"demo/external-glm-5.3-flash", "demo", 0.2},
		{"demo/external-kimi-k3", "demo", 2},
		{"codebuddy/custom-local-external-kimi-k3", "codebuddy", 2},
		{"codebuddy/custom-local-external-deepseek-v4-flash", "codebuddy", 0.14},
		{"codebuddy/glm-5.3-flash-x", "codebuddy", 0.3},
		{"grok-4.7-high", "cursor", 2},
		{"grok-4.7-xhigh-fast", "cursor", 4},
		{"codebuddy/model-preview-f", "codebuddy", 0.8},
		{"codebuddy/custom-local-kimi-k3", "codebuddy", 2},
		{"demo/external-deepseek-v4-flash-thinking-max", "demo", 0.14},
	}
	for _, c := range hits {
		r, ok := ResolveRate(c.model, c.provider)
		if !ok || r.Input != c.input {
			t.Errorf("ResolveRate(%q, %q) = %+v ok=%v, want input %v", c.model, c.provider, r, ok, c.input)
		}
	}

	misses := []struct{ model, provider string }{
		{"codes/unknown", "codes"},
		{"opencode/unknown", "opencode"},
		{"codebuddy/custom-local:MinMax-M3.1-Flash-Preview", "codebuddy"},
		{"codebuddy/custom-local-deepseek-M3", "codebuddy"},
	}
	for _, c := range misses {
		if IsPriced(c.model, c.provider) {
			t.Errorf("IsPriced(%q, %q) = true, want false", c.model, c.provider)
		}
		if _, ok := Explain(c.model, c.provider); ok {
			t.Errorf("Explain(%q, %q) should miss", c.model, c.provider)
		}
	}

	checks := []struct {
		model, provider, how, source, catalog string
	}{
		{"codebuddy/custom-local-kimi-k3", "codebuddy", HowFuzzySuffix, SourceOverlay, "moonshotai/kimi-k3"},
		{"custom-local:kimi-k3", "codebuddy", HowBuiltin, SourceBuiltin, "kimi-k3"},
		{"custom-local:external-kimi-k3", "codebuddy", HowGateway, SourceOverlay, "moonshotai/kimi-k3"},
		{"codebuddy/glm-5.3-flash-x", "codebuddy", HowCompact, SourceOverlay, "z-ai/glm-5.3-flashx"},
		{"demo/external-glm-5.3", "demo", HowGateway, SourceOverlay, "z-ai/glm-5.3"},
		{"grok-4.7-xhigh-fast", "cursor", HowBuiltin, SourceBuiltin, "cursor/grok-4.7-fast"},
		{"demo/external-deepseek-v4-flash-thinking-max", "demo", HowFuzzyPrefix, SourceOverlay, "deepseek/deepseek-v4-flash"},
	}
	for _, c := range checks {
		m, ok := Explain(c.model, c.provider)
		if !ok || m.How != c.how || m.CatalogKey != c.catalog || m.Source != c.source {
			t.Errorf("Explain(%q) = %+v ok=%v, want how=%s catalog=%s source=%s", c.model, m, ok, c.how, c.catalog, c.source)
		}
	}
	got := CollectMatches([]Priceable{
		{Provider: "codebuddy", Model: "custom-local-kimi-k3", InputTokens: 1000},
		{Provider: "codebuddy", Model: "custom-local-kimi-k3", OutputTokens: 500},
		{Provider: "cursor", Model: "grok-4.7-high", InputTokens: 9},
		{Provider: "codes", Model: "unknown", InputTokens: 9},
	})
	if len(got) != 1 || got[0].UsageKey != "codebuddy/custom-local-kimi-k3" || got[0].Tokens != 1500 || got[0].CatalogKey != "moonshotai/kimi-k3" {
		t.Fatalf("matches = %+v", got)
	}
}

// 官方未收录、模型价目也没有时保持未计价（不再有内置公开价镜像兜底）。
func TestUnpricedModelsStayUnmapped(t *testing.T) {
	for _, c := range []struct{ model, provider string }{
		{"totally-made-up-model", "acme"},
		{"auto", "acme"},
		{"glm-5.3-flashx", ""},
		{"claude-sonnet-5-5-high-fast", "cursor"},
		{"kimi-k3-fast", "cursor"},
		{"qwen3.7-plus-extra", ""},
	} {
		if IsPriced(c.model, c.provider) {
			t.Errorf("IsPriced(%q, %q) = true, want false", c.model, c.provider)
		}
	}
	key := UnmappedKey(Priceable{Provider: "acme", Model: "totally-made-up", InputTokens: 1})
	if key != "acme/totally-made-up" {
		t.Fatalf("unmapped key = %q", key)
	}
}

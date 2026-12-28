package appdb

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"
)

func TestMemoryPricesCRUD(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()

	// upsert
	got, err := m.UpsertPrice(ctx, Price{Key: " cursor/grok-4.6-high-fast ", Input: 3, Output: 9, CacheRead: 0.5, CacheWrite: 3})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if got.Key != "cursor/grok-4.6-high-fast" || got.Source != "manual" {
		t.Fatalf("normalized price = %+v", got)
	}

	// 查询（含子串过滤）
	items, err := m.Prices(ctx, "grok")
	if err != nil || len(items) != 1 {
		t.Fatalf("prices(grok) = %v, %v", items, err)
	}
	if items[0].Input != 3 || items[0].Output != 9 {
		t.Fatalf("price fields = %+v", items[0])
	}

	// 重复 upsert 覆盖
	if _, err := m.UpsertPrice(ctx, Price{Key: "cursor/grok-4.6-high-fast", Input: 3.5}); err != nil {
		t.Fatalf("re-upsert: %v", err)
	}
	items, _ = m.Prices(ctx, "")
	if len(items) != 1 || items[0].Input != 3.5 {
		t.Fatalf("after re-upsert: %+v", items)
	}

	// delete
	if err := m.DeletePrice(ctx, "cursor/grok-4.6-high-fast"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	items, _ = m.Prices(ctx, "")
	if len(items) != 0 {
		t.Fatalf("after delete: %+v", items)
	}
}

func TestUpsertRoundsBinaryPriceTail(t *testing.T) {
	m := NewMemory()
	got, err := m.UpsertPrice(context.Background(), Price{
		Key:       "z-ai/glm-5.3-flash",
		Input:     0.000000036 * 1e6,
		Output:    0.00000086 * 1e6,
		CacheRead: 0.00000001125 * 1e6,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strconv.FormatFloat(got.Output, 'f', -1, 64) != "0.86" {
		t.Fatalf("output = %s", strconv.FormatFloat(got.Output, 'f', -1, 64))
	}
	if strconv.FormatFloat(got.Input, 'f', -1, 64) != "0.036" || strconv.FormatFloat(got.CacheRead, 'f', -1, 64) != "0.01125" || got.CacheWrite != 0 {
		t.Fatalf("other fields = %+v", got)
	}
}

func TestMemoryPriceKeyValidation(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	// 只拒结构性不合法：空、超长、控制字符。带空格与括号的运行时展示名必须能存。
	for _, bad := range []string{"", "   ", "a\nb", "a\tb", strings.Repeat("x", 129)} {
		if _, err := m.UpsertPrice(ctx, Price{Key: bad}); err == nil {
			t.Fatalf("key %q should be rejected", bad)
		}
	}
	for _, ok := range []string{
		"gpt-5.4",
		"cursor/auto",
		"custom-local:GLM-5.3",
		"a_b.c",
		"antigravity/Gemini 4 Neon (High)",
		"demo/group/glm53-failover",
		"traecli/Doubao-Seed-2.1-pro/high",
	} {
		if _, err := m.UpsertPrice(ctx, Price{Key: ok}); err != nil {
			t.Fatalf("key %q should be accepted: %v", ok, err)
		}
	}
}

func TestMemoryPriceValueValidation(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	for _, bad := range []Price{
		{Key: "neg", Input: -1},
		{Key: "neg-out", Output: -0.01},
		{Key: "neg-cache-read", CacheRead: -1},
		{Key: "neg-cache-write", CacheWrite: -1},
		{Key: "nan", Input: math.NaN()},
		{Key: "inf", Output: math.Inf(1)},
		{Key: "too-big", Input: maxPriceUSD + 1},
	} {
		if _, err := m.UpsertPrice(ctx, bad); !errors.Is(err, ErrInvalidPriceValue) {
			t.Fatalf("price %+v should be rejected with ErrInvalidPriceValue, got %v", bad, err)
		}
	}
	// 0 是合法价（免费模型与自托管本地模型都按 0 记）。
	if _, err := m.UpsertPrice(ctx, Price{Key: "free", Input: 0, Output: 0}); err != nil {
		t.Fatalf("zero price should be accepted: %v", err)
	}
	if _, err := m.UpsertPrice(ctx, Price{Key: "edge", Input: maxPriceUSD}); err != nil {
		t.Fatalf("price at upper bound should be accepted: %v", err)
	}
}

func TestMemoryImportPricesSkipsInvalid(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	res, err := m.ImportPrices(ctx, []Price{
		{Key: "openai/gpt-5", Input: 1.25, Output: 10},
		{Key: "a\nb", Input: 1, Output: 2},
		{Key: "zai/glm-5.3", Input: 1.5, Output: 4.5, Source: "openrouter"},
		{Key: "neg-price", Input: -1},
	}, "tester")
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if res.Imported != 2 {
		t.Fatalf("imported = %d, want 2", res.Imported)
	}
	// 跳过明细必须给出 key 与原因，否则管理员不知道少了哪条。
	if len(res.Skipped) != 2 {
		t.Fatalf("skipped = %+v, want 2 entries", res.Skipped)
	}
	if res.Skipped[0].Key != "a\nb" || res.Skipped[0].Reason != SkipKeyInvalid {
		t.Fatalf("first skip = %+v, want key_invalid for a\\nb", res.Skipped[0])
	}
	if res.Skipped[1].Key != "neg-price" || res.Skipped[1].Reason != SkipValueInvalid {
		t.Fatalf("second skip = %+v, want value_invalid for neg-price", res.Skipped[1])
	}
	items, _ := m.Prices(ctx, "")
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
	for _, p := range items {
		if p.Key == "openai/gpt-5" && p.UpdatedBy != "tester" {
			t.Fatalf("actor not recorded: %+v", p)
		}
	}
}

func TestMemoryFreePriceMustBeZero(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	// 「免费」与「非 0 单价」不能同时成立：界面上会自相矛盾。
	if _, err := m.UpsertPrice(ctx, Price{Key: "vendor/free", IsFree: true, Input: 1}); !errors.Is(err, ErrFreePriceNotZero) {
		t.Fatalf("标了免费又填单价应报 ErrFreePriceNotZero, got %v", err)
	}
	got, err := m.UpsertPrice(ctx, Price{Key: "vendor/free", IsFree: true})
	if err != nil || !got.IsFree {
		t.Fatalf("free price = %+v, %v", got, err)
	}
	items, _ := m.Prices(ctx, "vendor/free")
	if len(items) != 1 || !items[0].IsFree {
		t.Fatalf("读回应保留 is_free: %+v", items)
	}
	// 导入同样跳过并给出原因，不让「免费」悄悄变成有价。
	res, err := m.ImportPrices(ctx, []Price{{Key: "bad-free", IsFree: true, Output: 2}}, "tester")
	if err != nil || res.Imported != 0 || len(res.Skipped) != 1 || res.Skipped[0].Reason != SkipFreeNotZero {
		t.Fatalf("import = %+v, %v", res, err)
	}
}

func TestMemoryPriceAliasCRUD(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	for _, key := range []string{"demo-catalog/model", "demo-catalog/model-flash"} {
		if _, err := m.UpsertPrice(ctx, Price{Key: key, Input: 0.8, Output: 2.5}); err != nil {
			t.Fatal(err)
		}
	}
	// 目标价目行不存在：不绑定，也不替管理员猜。
	if _, err := m.UpsertPriceAlias(ctx, PriceAlias{UsageKey: "codebuddy/model-std", PriceKey: "demo-catalog/model-std"}); !errors.Is(err, ErrAliasTargetMissing) {
		t.Fatalf("目标不存在应报 ErrAliasTargetMissing, got %v", err)
	}
	// 两端同一个名字没有意义。
	if _, err := m.UpsertPriceAlias(ctx, PriceAlias{UsageKey: "demo-catalog/model", PriceKey: "demo-catalog/model"}); !errors.Is(err, ErrInvalidAlias) {
		t.Fatalf("自指别名应报 ErrInvalidAlias, got %v", err)
	}
	got, err := m.UpsertPriceAlias(ctx, PriceAlias{UsageKey: " codebuddy/model-std ", PriceKey: " demo-catalog/model ", Note: " 业务确认 "})
	if err != nil {
		t.Fatalf("upsert alias: %v", err)
	}
	if got.UsageKey != "codebuddy/model-std" || got.PriceKey != "demo-catalog/model" || got.Note != "业务确认" {
		t.Fatalf("normalized alias = %+v", got)
	}
	// 用量名自己已经是价目行时不需要别名。
	if _, err := m.UpsertPriceAlias(ctx, PriceAlias{UsageKey: "demo-catalog/model", PriceKey: "demo-catalog/model-flash"}); !errors.Is(err, ErrAliasSourcePriced) {
		t.Fatalf("源已是价目行应报 ErrAliasSourcePriced, got %v", err)
	}
	// 被引用的价目行不能删：删掉会让绑在它上面的用量名静默失去价目。
	if err := m.DeletePrice(ctx, "demo-catalog/model"); !errors.Is(err, ErrPriceInUse) {
		t.Fatalf("被引用的价目行应拒绝删除, got %v", err)
	}
	items, err := m.PriceAliases(ctx)
	if err != nil || len(items) != 1 || items[0].UsageKey != "codebuddy/model-std" {
		t.Fatalf("aliases = %+v, %v", items, err)
	}
	if err := m.DeletePriceAlias(ctx, "codebuddy/model-std"); err != nil {
		t.Fatalf("delete alias: %v", err)
	}
	if err := m.DeletePrice(ctx, "demo-catalog/model"); err != nil {
		t.Fatalf("解除别名后应能删除: %v", err)
	}
}

func TestMemoryImportKeepsFreeMark(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	if _, err := m.UpsertPrice(ctx, Price{Key: "vendor/free", IsFree: true}); err != nil {
		t.Fatal(err)
	}
	// 快照不带 is_free、单价仍全为 0：人工标的「免费」不能被一次导入静默抹掉。
	if _, err := m.ImportPrices(ctx, []Price{{Key: "vendor/free", Source: "openrouter"}}, "tester"); err != nil {
		t.Fatal(err)
	}
	items, _ := m.Prices(ctx, "vendor/free")
	if len(items) != 1 || !items[0].IsFree {
		t.Fatalf("导入全 0 单价后应保留免费标记: %+v", items)
	}
	// 单价非 0 说明不再免费：按导入取消标记。
	if _, err := m.ImportPrices(ctx, []Price{{Key: "vendor/free", Input: 1, Output: 2}}, "tester"); err != nil {
		t.Fatal(err)
	}
	items, _ = m.Prices(ctx, "vendor/free")
	if len(items) != 1 || items[0].IsFree || items[0].Input != 1 {
		t.Fatalf("导入非 0 单价后应取消免费标记: %+v", items)
	}
	// 导入自己标了免费：按导入。
	if _, err := m.ImportPrices(ctx, []Price{{Key: "vendor/other", IsFree: true}}, "tester"); err != nil {
		t.Fatal(err)
	}
	items, _ = m.Prices(ctx, "vendor/other")
	if len(items) != 1 || !items[0].IsFree {
		t.Fatalf("导入标了免费应生效: %+v", items)
	}
}

func TestMemoryPriceIgnoreCRUD(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	if _, err := m.UpsertPriceIgnore(ctx, PriceIgnore{UsageKey: "bad\nkey"}); !errors.Is(err, ErrInvalidPriceKey) {
		t.Fatalf("非法用量名应报 ErrInvalidPriceKey, got %v", err)
	}
	got, err := m.UpsertPriceIgnore(ctx, PriceIgnore{UsageKey: " demo/group/research-failover ", Note: " 业务确认无需计价 ", CreatedBy: "admin"})
	if err != nil {
		t.Fatalf("upsert ignore: %v", err)
	}
	if got.UsageKey != "demo/group/research-failover" || got.Note != "业务确认无需计价" || got.CreatedAt.IsZero() {
		t.Fatalf("normalized ignore = %+v", got)
	}
	// 补价后同名不计价格记自动清除：已计价的用量不应继续挂在忽略清单里。
	if _, err := m.UpsertPrice(ctx, Price{Key: "demo/group/research-failover", Input: 1, Output: 2}); err != nil {
		t.Fatal(err)
	}
	if items, err := m.PriceIgnores(ctx); err != nil || len(items) != 0 {
		t.Fatalf("补价后应清除不计价格记: %+v, %v", items, err)
	}
	// 绑定别名同样清除。
	if _, err := m.UpsertPriceIgnore(ctx, PriceIgnore{UsageKey: "codebuddy/model-std"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.UpsertPriceAlias(ctx, PriceAlias{UsageKey: "codebuddy/model-std", PriceKey: "demo/group/research-failover"}); err != nil {
		t.Fatal(err)
	}
	if items, _ := m.PriceIgnores(ctx); len(items) != 0 {
		t.Fatalf("绑定别名后应清除不计价格记: %+v", items)
	}
	// 导入价目同样清除。
	if _, err := m.UpsertPriceIgnore(ctx, PriceIgnore{UsageKey: "vendor/imported"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.ImportPrices(ctx, []Price{{Key: "vendor/imported", Input: 1, Output: 2}}, "admin"); err != nil {
		t.Fatal(err)
	}
	if items, _ := m.PriceIgnores(ctx); len(items) != 0 {
		t.Fatalf("导入价目后应清除不计价格记: %+v", items)
	}
	// 列表按用量名排序，删除后消失。
	for _, key := range []string{"zeta/group/a-failover", "alpha/group/b-failover"} {
		if _, err := m.UpsertPriceIgnore(ctx, PriceIgnore{UsageKey: key}); err != nil {
			t.Fatal(err)
		}
	}
	items, err := m.PriceIgnores(ctx)
	if err != nil || len(items) != 2 || items[0].UsageKey != "alpha/group/b-failover" || items[1].UsageKey != "zeta/group/a-failover" {
		t.Fatalf("ignores = %+v, %v", items, err)
	}
	if err := m.DeletePriceIgnore(ctx, "alpha/group/b-failover"); err != nil {
		t.Fatal(err)
	}
	if items, _ := m.PriceIgnores(ctx); len(items) != 1 || items[0].UsageKey != "zeta/group/a-failover" {
		t.Fatalf("delete ignore = %+v", items)
	}
}

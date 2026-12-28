package store

import (
	"testing"
	"time"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

func TestMergeDailyMetricsCombinesUsageAndRuntimeByDate(t *testing.T) {
	usageRows := []DailyUsage{
		{
			Date:             "2026-08-24",
			InputTokens:      70,
			OutputTokens:     20,
			CacheReadTokens:  5,
			CacheWriteTokens: 5,
			TotalTokens:      100,
			CostUSD:          1.25,
		},
	}
	runtimeRows := []DailyUsage{
		{Date: "2026-08-25", RunSeconds: 120, Tasks: 2, FailedTasks: 1},
		{Date: "2026-08-24", RunSeconds: 60, Tasks: 1},
	}

	got := mergeDailyMetrics(usageRows, runtimeRows)

	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].Date != "2026-08-24" || got[0].TotalTokens != 100 || got[0].RunSeconds != 60 || got[0].Tasks != 1 {
		t.Fatalf("unexpected first row: %+v", got[0])
	}
	if got[1].Date != "2026-08-25" || got[1].TotalTokens != 0 || got[1].RunSeconds != 120 || got[1].FailedTasks != 1 {
		t.Fatalf("unexpected second row: %+v", got[1])
	}
}

func TestMergeRankMetricsKeepsRowsWithOnlyRuntimeData(t *testing.T) {
	usageRows := []NamedUsage{
		{ID: "a-1", Name: "Agent A", TotalTokens: 200, CostUSD: 2.5},
	}
	runtimeRows := []NamedUsage{
		{ID: "a-2", Name: "Agent B", RunSeconds: 90, Tasks: 3, FailedTasks: 1},
		{ID: "a-1", Name: "Agent A", RunSeconds: 30, Tasks: 1},
	}

	got := mergeRankMetrics(usageRows, runtimeRows)

	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].ID != "a-1" || got[0].TotalTokens != 200 || got[0].RunSeconds != 30 {
		t.Fatalf("unexpected merged row: %+v", got[0])
	}
	if got[1].ID != "a-2" || got[1].Tasks != 3 || got[1].FailedTasks != 1 {
		t.Fatalf("unexpected runtime-only row: %+v", got[1])
	}
}

func TestFillDailyWindowPadsMissingDates(t *testing.T) {
	loc := shanghaiLoc()
	today := time.Now().In(loc).Format("2006-01-02")
	rows := []DailyUsage{{Date: today, TotalTokens: 10, CostUSD: 1.5}}
	got := fillDailyWindow(rows, 7)
	if len(got) != 7 {
		t.Fatalf("len = %d, want 7", len(got))
	}
	if got[6].Date != today || got[6].TotalTokens != 10 {
		t.Fatalf("today row = %+v", got[6])
	}
	if got[0].TotalTokens != 0 {
		t.Fatalf("padded day should be zero: %+v", got[0])
	}
}

func TestWindowSinceUsesShanghaiCalendarDays(t *testing.T) {
	loc := shanghaiLoc()
	now := time.Date(2026, 10, 13, 13, 45, 0, 0, loc)
	since := WindowSince(now, 1)
	want := time.Date(2026, 10, 13, 0, 0, 0, 0, loc)
	if !since.Equal(want) {
		t.Fatalf("1d since = %s, want %s", since, want)
	}
	since7 := WindowSince(now, 7)
	want7 := time.Date(2026, 10, 7, 0, 0, 0, 0, loc)
	if !since7.Equal(want7) {
		t.Fatalf("7d since = %s, want %s", since7, want7)
	}
	// 滚动 24 小时会含进 10-12 13:45 之后；自然日窗口不应包含那天。
	rolling := now.AddDate(0, 0, -1)
	if !since.After(rolling) {
		t.Fatalf("calendar cutoff %s should be after rolling start %s", since, rolling)
	}
}

func TestReconcileTotalsDropsDayOutsideChart(t *testing.T) {
	totals := UsageTotals{
		InputTokens: 2_900_000_000, TotalTokens: 2_900_000_000,
		UncostedTokens: 2_500_000_000, CostUSD: 280, Tasks: 200, RunSeconds: 90000,
	}
	daily := []DailyUsage{{
		Date: "2026-10-13", InputTokens: 8_700_000, OutputTokens: 2_000_000,
		CacheReadTokens: 352_400_000, TotalTokens: 363_100_000,
		UncostedTokens: 0, Tasks: 106, RunSeconds: 55800,
	}}
	got := reconcileTotals(totals, daily)
	if got.TotalTokens != 363_100_000 {
		t.Fatalf("total = %d, want chart sum", got.TotalTokens)
	}
	if got.InputTokens != 8_700_000 || got.Tasks != 106 || got.RunSeconds != 55800 {
		t.Fatalf("reconciled = %+v", got)
	}
	if got.UncostedTokens != 0 {
		t.Fatalf("uncosted = %d, want 0", got.UncostedTokens)
	}
}

func TestFoldDailyEstimatesUncostedTokens(t *testing.T) {
	unc := int64(1_000_000)
	rows := []modelBucket{
		{
			Date: "2026-08-25", Provider: "cursor", Model: "auto",
			InputTokens: 1_000_000, HasUncostedSplit: true,
			UncostedInputTokens: unc,
		},
		{
			Date: "2026-08-25", Provider: "cursor", Model: "gpt-5.6-sol-medium",
			InputTokens: 500_000, HasUncostedSplit: true,
			UncostedInputTokens: 500_000,
		},
	}
	totals, daily, _, unmapped := foldDaily(rows)
	// cursor/auto 1M input @ $1.25/M + gpt-5.6-sol-medium 500K @ $5/M = 1.25 + 2.5
	if totals.CostUSD < 3.7 || totals.CostUSD > 3.8 {
		t.Fatalf("cost = %v, want ~3.75", totals.CostUSD)
	}
	if len(daily) != 1 || daily[0].CostUSD < 3.7 {
		t.Fatalf("daily = %+v", daily)
	}
	// 两个模型现在都有价目，不应再有 unmapped / 未估算 token。
	if len(unmapped) != 0 {
		t.Fatalf("unmapped = %#v, want empty", unmapped)
	}
	if totals.UncostedTokens != 0 {
		t.Fatalf("uncosted remaining = %d, want 0", totals.UncostedTokens)
	}
	// 两个模型的 uncosted token 都只有输入段：cursor/auto 1M @ $1.25/M +
	// gpt-5.6-sol-medium 500K @ $5/M（override 只定义了输入价）= $3.75
	if daily[0].CostInputUSD < 3.7 || daily[0].CostInputUSD > 3.8 {
		t.Fatalf("cost_input_usd = %v, want ~3.75", daily[0].CostInputUSD)
	}
	sumParts := daily[0].CostInputUSD + daily[0].CostOutputUSD + daily[0].CostCacheReadUSD + daily[0].CostCacheWriteUSD
	if diff := sumParts - daily[0].CostUSD; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("segment sum %v != cost_usd %v", sumParts, daily[0].CostUSD)
	}
}

func TestFoldDailyFillsModelPriceStates(t *testing.T) {
	rows := []modelBucket{{Date: "2026-10-13", Provider: "acme", Model: "mystery-model", InputTokens: 1_000}}
	totals, _, _, unmapped := foldDaily(rows)
	if len(unmapped) != 1 {
		t.Fatalf("unmapped = %#v", unmapped)
	}
	if totals.ModelPriceStates["acme/mystery-model"] != usage.PriceStateUnpriced {
		t.Fatalf("states = %+v", totals.ModelPriceStates)
	}
}

// 价格状态的键必须与「按模型」维度的名称同一口径，否则前端按名称查不到状态。
func TestModelPriceStatesKeysMatchByModelNames(t *testing.T) {
	rows := []modelBucket{
		{Date: "2026-10-13", Provider: "openai", Model: "gpt-5.4", InputTokens: 1_000},
		{Date: "2026-10-13", Provider: "acme", Model: "mystery", InputTokens: 1_000},
	}
	totals, _, _, _ := foldDaily(rows)
	for _, n := range foldNamed(rows) {
		if _, ok := totals.ModelPriceStates[n.Name]; !ok {
			t.Fatalf("按模型名称 %q 在 model_price_states 里没有状态: %+v", n.Name, totals.ModelPriceStates)
		}
	}
}

func TestFoldDailyCacheSavings(t *testing.T) {
	unc := int64(1_000_000)
	rows := []modelBucket{{
		Date: "2026-10-13", Provider: "openai", Model: "gpt-5.4",
		CacheReadTokens: unc, HasUncostedSplit: true,
		UncostedCacheReadTokens: unc,
	}}
	totals, daily, models, _ := foldDaily(rows)
	// gpt-5.4：输入 $2.50/M，缓存读 $0.25/M，100 万缓存读节省 $2.25。
	if totals.CacheSavingsUSD < 2.2 || totals.CacheSavingsUSD > 2.3 {
		t.Fatalf("savings = %v, want ~2.25", totals.CacheSavingsUSD)
	}
	if len(daily) != 1 || daily[0].CacheSavingsUSD < 2.2 {
		t.Fatalf("daily savings = %+v", daily)
	}
	if len(models) != 1 || models[0].Model == "" || models[0].CacheReadTokens != unc {
		t.Fatalf("models = %+v", models)
	}
}

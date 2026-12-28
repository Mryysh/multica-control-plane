package store

import (
	"sort"
	"time"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

// modelBucket 是保留 (provider, model) 维度的用量行，供价目估算（官方价优先、模型价目兜底）。
type modelBucket struct {
	Date                     string
	ID                       string
	Name                     string
	Workspace                string
	Provider                 string
	Model                    string
	InputTokens              int64
	OutputTokens             int64
	CacheReadTokens          int64
	CacheWriteTokens         int64
	CostTicks                int64
	UncostedInputTokens      int64
	UncostedOutputTokens     int64
	UncostedCacheReadTokens  int64
	UncostedCacheWriteTokens int64
	HasUncostedSplit         bool
	Tasks                    int64
}

func (b modelBucket) priceable() usage.Priceable {
	p := usage.Priceable{
		Provider:         b.Provider,
		Model:            b.Model,
		InputTokens:      b.InputTokens,
		OutputTokens:     b.OutputTokens,
		CacheReadTokens:  b.CacheReadTokens,
		CacheWriteTokens: b.CacheWriteTokens,
		CostTicks:        b.CostTicks,
	}
	if b.HasUncostedSplit {
		p.UncostedInputTokens = usage.Int64(b.UncostedInputTokens)
		p.UncostedOutputTokens = usage.Int64(b.UncostedOutputTokens)
		p.UncostedCacheReadTokens = usage.Int64(b.UncostedCacheReadTokens)
		p.UncostedCacheWriteTokens = usage.Int64(b.UncostedCacheWriteTokens)
	}
	return p
}

func (b modelBucket) totalTokens() int64 {
	return usage.TotalTokens(b.InputTokens, b.OutputTokens, b.CacheReadTokens, b.CacheWriteTokens)
}

func (b modelBucket) uncostedTotal() int64 {
	if b.HasUncostedSplit {
		return usage.TotalTokens(b.UncostedInputTokens, b.UncostedOutputTokens, b.UncostedCacheReadTokens, b.UncostedCacheWriteTokens)
	}
	if b.CostTicks > 0 {
		return 0
	}
	return b.totalTokens()
}

func foldDaily(rows []modelBucket) (UsageTotals, []DailyUsage, []DailyModelUsage, []usage.UnmappedModel) {
	type acc struct {
		DailyUsage
		ticks int64
	}
	byDate := map[string]*acc{}
	byModel := map[string]*DailyModelUsage{}
	modelOrder := make([]string, 0)
	var totals UsageTotals
	priced := make([]usage.Priceable, 0, len(rows))
	for _, row := range rows {
		p := row.priceable()
		priced = append(priced, p)
		parts := usage.EstimateCostBreakdown(p)
		cost := parts.Total()
		save := usage.CacheSavings(p)
		day := byDate[row.Date]
		if day == nil {
			day = &acc{DailyUsage: DailyUsage{Date: row.Date}}
			byDate[row.Date] = day
		}
		day.InputTokens += row.InputTokens
		day.OutputTokens += row.OutputTokens
		day.CacheReadTokens += row.CacheReadTokens
		day.CacheWriteTokens += row.CacheWriteTokens
		day.TotalTokens += row.totalTokens()
		day.CostUSD += cost
		day.CostInputUSD += parts.Input
		day.CostOutputUSD += parts.Output
		day.CostCacheReadUSD += parts.CacheRead
		day.CostCacheWriteUSD += parts.CacheWrite
		day.CacheSavingsUSD += save
		day.ticks += row.CostTicks

		totals.InputTokens += row.InputTokens
		totals.OutputTokens += row.OutputTokens
		totals.CacheReadTokens += row.CacheReadTokens
		totals.CacheWriteTokens += row.CacheWriteTokens
		totals.CostUSD += cost
		totals.CacheSavingsUSD += save
		totals.CostTicks += row.CostTicks
		if usage.UnmappedKey(p) != "" {
			n := row.uncostedTotal()
			totals.UncostedTokens += n
			day.UncostedTokens += n
		}
		if row.totalTokens() > 0 {
			name := usage.GroupingName(row.Model, row.Provider)
			key := row.Date + "\x00" + name
			item := byModel[key]
			if item == nil {
				item = &DailyModelUsage{Date: row.Date, Model: name}
				byModel[key] = item
				modelOrder = append(modelOrder, key)
			}
			item.InputTokens += row.InputTokens
			item.OutputTokens += row.OutputTokens
			item.CacheReadTokens += row.CacheReadTokens
			item.CacheWriteTokens += row.CacheWriteTokens
			item.TotalTokens += row.totalTokens()
			item.CostUSD += cost
		}
	}
	totals.TotalTokens = usage.TotalTokens(totals.InputTokens, totals.OutputTokens, totals.CacheReadTokens, totals.CacheWriteTokens)
	totals.UnmappedModels = usage.CollectUnmapped(priced)
	totals.PriceHits = usage.CollectMatches(priced)
	totals.ModelPriceStates = usage.CollectPriceStates(priced)

	daily := make([]DailyUsage, 0, len(byDate))
	for _, day := range byDate {
		daily = append(daily, day.DailyUsage)
	}
	sort.Slice(daily, func(i, j int) bool { return daily[i].Date < daily[j].Date })
	models := make([]DailyModelUsage, 0, len(modelOrder))
	for _, key := range modelOrder {
		models = append(models, *byModel[key])
	}
	return totals, daily, models, totals.UnmappedModels
}

// clipModelDays 只保留趋势图可见日期里的模型行，按日期新到旧、用量从高到低。
func clipModelDays(rows []DailyModelUsage, daily []DailyUsage) []DailyModelUsage {
	visible := make(map[string]struct{}, len(daily))
	for _, d := range daily {
		visible[d.Date] = struct{}{}
	}
	out := make([]DailyModelUsage, 0, len(rows))
	for _, row := range rows {
		if _, ok := visible[row.Date]; ok && row.TotalTokens > 0 {
			out = append(out, row)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date > out[j].Date
		}
		return out[i].TotalTokens > out[j].TotalTokens
	})
	const capN = 400
	if len(out) > capN {
		out = out[:capN]
	}
	return out
}

func foldNamed(rows []modelBucket) []NamedUsage {
	type acc struct {
		NamedUsage
		ticks int64
	}
	byID := map[string]*acc{}
	order := make([]string, 0)
	for _, row := range rows {
		id := row.ID
		if id == "" {
			id = usage.GroupingName(row.Model, row.Provider)
		}
		item := byID[id]
		if item == nil {
			name := row.Name
			if name == "" {
				name = usage.GroupingName(row.Model, row.Provider)
			}
			item = &acc{NamedUsage: NamedUsage{ID: id, Name: name, Workspace: row.Workspace}}
			byID[id] = item
			order = append(order, id)
		}
		item.TotalTokens += row.totalTokens()
		item.CostUSD += usage.EstimateCost(row.priceable())
		item.Tasks += row.Tasks
		item.ticks += row.CostTicks
	}
	out := make([]NamedUsage, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id].NamedUsage)
	}
	return out
}

func shanghaiLoc() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}

// fillDailyWindow 把窗口内缺失日期补成 0，避免趋势图只剩几天宽柱。
func fillDailyWindow(rows []DailyUsage, days int) []DailyUsage {
	if days <= 0 {
		return rows
	}
	loc := shanghaiLoc()
	today := time.Now().In(loc)
	byDate := make(map[string]DailyUsage, len(rows))
	for _, row := range rows {
		byDate[row.Date] = row
	}
	out := make([]DailyUsage, 0, days)
	for i := days - 1; i >= 0; i-- {
		d := today.AddDate(0, 0, -i).Format("2006-01-02")
		row := byDate[d]
		row.Date = d
		out = append(out, row)
	}
	return out
}

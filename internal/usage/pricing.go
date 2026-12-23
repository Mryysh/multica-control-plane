package usage

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Rate 是每百万 Token 的美元价，字段与 Multica MODEL_PRICING 一致。
type Rate struct {
	Input      float64
	Output     float64
	CacheRead  float64
	CacheWrite float64
}

// RoundMoney 去掉「每 token 美元 × 1e6」留下的二进制尾巴，保留 6 位有效数字。
// 0.8599999999999999 收成 0.86。已是整洁小数时不变。
func RoundMoney(v float64) float64 {
	if v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	s := strconv.FormatFloat(v, 'g', 6, 64)
	out, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return out
}

const (
	SourceOverlay = "overlay"
	SourceBuiltin = "builtin"

	HowOverlay     = "overlay"
	HowBuiltin     = "builtin"
	HowBare        = "bare"
	HowGateway     = "gateway"
	HowCompact     = "compact"
	HowFuzzyPrefix = "fuzzy_prefix"
	HowFuzzySuffix = "fuzzy_suffix"
	HowAlias       = "alias"
)

// RateMatch 说明一次价目命中。How / Source 是稳定代码，界面负责中文。
// 用量名和价目表 key 不同时，就是「缺失型号被某一行快照补上」。
type RateMatch struct {
	UsageKey   string  `json:"usage_key"`
	CatalogKey string  `json:"catalog_key"`
	How        string  `json:"how"`
	Source     string  `json:"source"`
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cache_read"`
	CacheWrite float64 `json:"cache_write"`
	// Free 表示命中的价目行被人工标为「已确认免费」：费用本来就是 0，
	// 界面据此把它和「缺价目」区分开。
	Free   bool  `json:"free"`
	Tokens int64 `json:"tokens"`
}

// 未映射用量的性质分类：界面据此把可补价的型号与无法自动计价的用量分开。
const (
	// UnmappedKindModel 是正常的模型标识：可以选价目绑定、补价或确认免费。
	UnmappedKindModel = "model"
	// UnmappedKindUnreported 是客户端没有上报模型名（unknown / auto / 空），
	// 价目表无法判断对应哪个模型，只能等对应工具修复上报。
	UnmappedKindUnreported = "unreported"
	// UnmappedKindGateway 是网关或路由分组名（group/...、*-failover），不是具体模型；
	// 需要业务确认整组实际路由到哪个模型后才能定价。
	UnmappedKindGateway = "gateway"
)

// UnmappedModel 是一个缺价目的用量标识，以及它名下仍未报价的 Token 量。
type UnmappedModel struct {
	Key    string `json:"key"`
	Tokens int64  `json:"tokens"`
	// Kind 是未映射的性质（model / unreported / gateway），见 UnmappedKind。
	Kind string `json:"kind"`
	// Candidates 是机器提议的候选价目行，按相似度从高到低；
	// 只提议不套用，管理员确认后才写别名。
	Candidates []PriceSuggestion `json:"candidates,omitempty"`
	// Ignored 表示这一条已被管理员标记为「不计价」：仍在未映射清单里留痕，
	// 但不计入缺价目提醒（总览 / 用量页的提示）。
	Ignored bool `json:"ignored,omitempty"`
}

// UnmappedKind 按用量标识判断未映射的性质。
//
// 只做名称层面的判断，不猜测实际模型：
//   - provider/unknown、provider/auto 或空模型名 → 模型名未上报（unreported）；
//   - 包含 group/ 或带 -failover 后缀 → 网关路由分组（gateway）；
//   - 其余 → 普通型号（model）。
func UnmappedKind(usageKey string) string {
	key := strings.ToLower(strings.TrimSpace(usageKey))
	if key == "" {
		return UnmappedKindUnreported
	}
	model := key
	if i := strings.IndexByte(key, '/'); i >= 0 {
		model = key[i+1:]
	}
	switch model {
	case "", "unknown", "auto":
		return UnmappedKindUnreported
	}
	if strings.HasPrefix(key, "group/") || strings.HasPrefix(model, "group/") ||
		strings.Contains(model, "/group/") || strings.HasSuffix(model, "-failover") {
		return UnmappedKindGateway
	}
	return UnmappedKindModel
}

// Priceable 是一条可计价的 (provider, model) 用量。
type Priceable struct {
	Provider                 string
	Model                    string
	InputTokens              int64
	OutputTokens             int64
	CacheReadTokens          int64
	CacheWriteTokens         int64
	CostTicks                int64
	UncostedInputTokens      *int64
	UncostedOutputTokens     *int64
	UncostedCacheReadTokens  *int64
	UncostedCacheWriteTokens *int64
}

var (
	dateSuffixRe     = regexp.MustCompile(`-(20\d{2}-\d{2}-\d{2}|20\d{6}|latest)$`)
	contextTagRe     = regexp.MustCompile(`\[[^\]]+\]$`)
	providerSegRe    = regexp.MustCompile(`(?i)^[a-z][a-z0-9_-]*$`)
	bedrockPrefixRe  = regexp.MustCompile(`^(?:(?:us|eu|apac|global)\.)?anthropic\.(claude-)`)
	bedrockVersionRe = regexp.MustCompile(`-v\d+:\d+(\[[^\]]+\])?$`)
	geminiDisplayRe  = regexp.MustCompile(`(?i)^gemini (\d+(?:\.\d+)?) (flash(?:-lite)?|pro|argon|carbon|hydrogen|neon)(?: \((?:minimal|low|medium|high|extra)\))?$`)
	geminiSlugRe     = regexp.MustCompile(`(?i)^(gemini-\d+(?:\.\d+)?-(?:flash(?:-lite)?|pro|argon|carbon|hydrogen|neon))(?:-(?:minimal|low|medium|high|xhigh))?$`)
	// Cursor 的 catalog id 由基础模型加若干变体后缀组成，顺序不固定。
	cursorVariantSuffixRe = regexp.MustCompile(`-(?:fast|thinking|none|minimal|low|medium|high|xhigh|extra-high|max)$`)
	cursorParamsRe        = regexp.MustCompile(`\[([^\]]*)\]$`)
	cursorFastParamRe     = regexp.MustCompile(`(?:^|,)[ \t]*fast[ \t]*=[ \t]*true[ \t]*(?:,|$)`)
	// Antigravity 的展示名/effort 后缀归到同一官方 SKU。
	antigravityClaudeDisplayRe = regexp.MustCompile(`(?i)^(?:[a-z][a-z0-9_-]*[/:])*claude (opus|sonnet|haiku|fable) (\d+(?:[.-]\d+)?)(?: \((?:minimal|low|medium|high|thinking)\))?$`)
	antigravityClaudeEffortRe  = regexp.MustCompile(`(?i)^(?:[a-z][a-z0-9_-]*[/:])*(claude-(?:opus|sonnet|haiku|fable)-\d+(?:[.-]\d+)?)-(?:minimal|low|medium|high|thinking)$`)
	antigravityGPTOSSRe        = regexp.MustCompile(`(?i)^(?:[a-z][a-z0-9_-]*[/:])*gpt-oss(?:-120b(?:-(?:low|medium|high))?| 120b(?: \((?:low|medium|high)\))?)$`)
	// canonicalCache 是懒加载缓存：/api/usage 在多个 goroutine 里折日聚合，
	// 普通 map 并发读写会直接 fatal（concurrent map read and map write），用 sync.Map。
	canonicalCache sync.Map // map[string][]string
)

func normalizeProvider(p string) string {
	return strings.ToLower(strings.TrimSpace(p))
}

func qualify(provider, key string) string {
	if strings.HasPrefix(key, provider+"/") {
		return key
	}
	return provider + "/" + key
}

// PricingKey 是诊断展示用的 key：有 provider 时写成 provider/model。
func PricingKey(model, provider string) string {
	p := normalizeProvider(provider)
	if p == "" {
		return model
	}
	return qualify(p, model)
}

// stripProvider 迭代剥掉路由前缀：vendor/model、provider:model 与嵌套形式
// （custom:anthropic/claude-opus-4.7）都剥到剩下的第一段不再是 provider 形状为止。
func stripProvider(s string) string {
	out := s
	for {
		i := strings.IndexByte(out, '/')
		j := strings.IndexByte(out, ':')
		sep := i
		if sep == -1 || (j != -1 && j < sep) {
			sep = j
		}
		if sep <= 0 || !providerSegRe.MatchString(out[:sep]) {
			break
		}
		out = out[sep+1:]
	}
	return out
}

func canonAnthropic(s string) string {
	if strings.HasPrefix(s, "claude-") {
		return strings.ReplaceAll(s, ".", "-")
	}
	return s
}

func canonGemini(s string) string {
	if m := geminiDisplayRe.FindStringSubmatch(s); m != nil {
		return strings.ToLower("gemini-" + m[1] + "-" + m[2])
	}
	if m := geminiSlugRe.FindStringSubmatch(s); m != nil {
		return strings.ToLower(m[1])
	}
	return s
}

// stripBedrock 只改写带 anthropic 前缀的 Bedrock 形态：us.anthropic.claude-… 与推理配置版本后缀。
func stripBedrock(s string) string {
	if !bedrockPrefixRe.MatchString(s) {
		return s
	}
	out := bedrockPrefixRe.ReplaceAllString(s, "$1")
	return bedrockVersionRe.ReplaceAllString(out, "$1")
}

func canonicalCandidates(model string) []string {
	if cached, ok := canonicalCache.Load(model); ok {
		return cached.([]string)
	}
	seen := map[string]struct{}{}
	var out []string
	push := func(s string) {
		if s == "" {
			return
		}
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	raw := model
	noProvider := stripProvider(raw)
	dashed := canonAnthropic(noProvider)
	noTag := contextTagRe.ReplaceAllString(dashed, "")
	bedrock := canonAnthropic(contextTagRe.ReplaceAllString(stripBedrock(noProvider), ""))
	push(raw)
	push(noProvider)
	push(dashed)
	push(noTag)
	push(bedrock)
	push(dateSuffixRe.ReplaceAllString(raw, ""))
	push(dateSuffixRe.ReplaceAllString(noProvider, ""))
	push(dateSuffixRe.ReplaceAllString(dashed, ""))
	push(dateSuffixRe.ReplaceAllString(noTag, ""))
	push(dateSuffixRe.ReplaceAllString(bedrock, ""))
	push(canonGemini(noTag))
	push(canonGemini(dateSuffixRe.ReplaceAllString(noTag, "")))
	canonicalCache.Store(model, out)
	return out
}

func cursorBaseModel(model string) (string, bool) {
	id := strings.ToLower(strings.TrimSpace(model))
	fast := false
	if loc := cursorParamsRe.FindStringSubmatchIndex(id); loc != nil {
		fast = cursorFastParamRe.MatchString(id[loc[2]:loc[3]])
		id = id[:loc[0]]
	}
	for {
		loc := cursorVariantSuffixRe.FindStringIndex(id)
		if loc == nil {
			break
		}
		if id[loc[0]:loc[1]] == "-fast" {
			fast = true
		}
		id = id[:loc[0]]
	}
	return strings.TrimPrefix(id, "cursor-"), fast
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// cursorPricingCandidates 与上游一致：Fast 变体只能用精确行或 cursor/<base>-fast，
// 标准变体依次尝试 provider 限定、cursor/<base>、裸基名与规范候选。
func cursorPricingCandidates(model string, canonical []string) []string {
	base, fast := cursorBaseModel(model)
	if fast {
		return []string{qualify("cursor", model), "cursor/" + base + "-fast"}
	}
	qualified := make([]string, 0, len(canonical))
	for _, c := range canonical {
		qualified = append(qualified, qualify("cursor", c))
	}
	if base == "" {
		return dedupeStrings(append(qualified, canonical...))
	}
	out := append([]string{}, qualified...)
	out = append(out, "cursor/"+base, base)
	out = append(out, canonical...)
	return dedupeStrings(out)
}

func antigravityBaseModel(model string) string {
	id := contextTagRe.ReplaceAllString(strings.TrimSpace(model), "")
	if m := antigravityClaudeDisplayRe.FindStringSubmatch(id); m != nil {
		return strings.ToLower("claude-" + m[1] + "-" + strings.ReplaceAll(m[2], ".", "-"))
	}
	if m := antigravityClaudeEffortRe.FindStringSubmatch(id); m != nil {
		return strings.ToLower(strings.ReplaceAll(m[1], ".", "-"))
	}
	if antigravityGPTOSSRe.MatchString(id) {
		return "gpt-oss-120b"
	}
	return ""
}

func antigravityPricingCandidates(model string, base []string, provider string) []string {
	resolved := antigravityBaseModel(model)
	qualified := make([]string, 0, len(base))
	for _, c := range base {
		qualified = append(qualified, qualify(provider, c))
	}
	if resolved == "" {
		return append(qualified, base...)
	}
	out := append(qualified, provider+"/"+resolved)
	out = append(out, base...)
	out = append(out, resolved)
	return out
}

func pricingCandidates(model, provider string) []string {
	base := canonicalCandidates(model)
	p := normalizeProvider(provider)
	if p == "" {
		return base
	}
	switch p {
	case "cursor":
		return cursorPricingCandidates(model, base)
	case "antigravity":
		return antigravityPricingCandidates(model, base, p)
	}
	out := make([]string, 0, len(base)*2)
	for _, c := range base {
		out = append(out, qualify(p, c))
	}
	out = append(out, base...)
	return out
}

// ResolveRate 查找价目。
// 查找顺序：先 Multica 官方价（model_pricing.go，最高优先级）；官方未收录时
// 用看板库 model_price 与显式别名兜底，再往下做网关别名、连字符与模糊匹配。
func ResolveRate(model, provider string) (Rate, bool) {
	m, ok := Explain(model, provider)
	if !ok {
		return Rate{}, false
	}
	return Rate{Input: m.Input, Output: m.Output, CacheRead: m.CacheRead, CacheWrite: m.CacheWrite}, true
}

// Explain 与 ResolveRate 同一条梯子，另外返回命中的价目 key 和方式。
//
// 查找顺序：先 Multica 官方内置价目（与主仓 MODEL_PRICING / resolvePricing 同口径，
// 包含 Cursor / Antigravity / Bedrock 等候选规则）；官方未收录时才用看板库
// model_price 与显式别名兜底（含裸名 / 网关 / 连字符 / 前后缀推导匹配）。
func Explain(model, provider string) (RateMatch, bool) {
	if model == "" {
		return RateMatch{}, false
	}
	usageKey := PricingKey(model, provider)
	candidates := pricingCandidates(model, provider)
	// 1. Multica 官方价：官方已收录的型号不再被看板 model_price 覆盖。
	for _, c := range candidates {
		if r, ok := modelPricing[c]; ok {
			return newMatch(usageKey, c, HowBuiltin, SourceBuiltin, r), true
		}
	}
	// 2. 看板 model_price 兜底：只对官方未收录的型号生效。
	for _, c := range candidates {
		if r, ok := lookupRateOverlay(c); ok {
			return newMatch(usageKey, c, HowOverlay, SourceOverlay, r), true
		}
	}
	// 显式别名：人工把用量标识绑到某一条价目行（官方未收录的用量名用它兜底）。
	if key, ok := lookupAlias(usageKey); ok {
		if r, ok := lookupRateOverlay(key); ok {
			return newMatch(usageKey, key, HowAlias, SourceOverlay, r), true
		}
	}
	// overlay 裸名兜底：批量导入的 OpenRouter 快照用 vendor/model 键，
	// 让官方未收录的裸模型名也能命中。
	for _, c := range canonicalCandidates(model) {
		if strings.Contains(c, "/") {
			continue
		}
		if r, key, ok := lookupRateOverlayBare(c); ok {
			return newMatch(usageKey, key, HowBare, SourceOverlay, r), true
		}
	}
	// 网关别名：external- / custom-local-external- 后面才是公开型号。
	for _, bare := range gatewayAliasBares(model) {
		if r, key, source, ok := lookupBareAnywhere(bare); ok {
			return newMatch(usageKey, key, HowGateway, source, r), true
		}
	}
	// 只差连字符：glm-5.3-flash-x 与 glm-5.3-flashx。同名多条时不猜。
	for _, c := range canonicalCandidates(model) {
		if strings.Contains(c, "/") || !strings.Contains(c, "-") {
			continue
		}
		if r, key, source, ok := lookupCompact(c); ok {
			return newMatch(usageKey, key, HowCompact, source, r), true
		}
	}
	// 模糊：公开型号是运行时裸名的前缀或后缀，且以 - 分界。取最长的一条；同长度多条不猜。
	for _, bare := range fuzzyBares(model) {
		if r, key, how, source, ok := lookupFuzzy(bare); ok {
			return newMatch(usageKey, key, how, source, r), true
		}
	}
	return RateMatch{}, false
}

func newMatch(usageKey, catalogKey, how, source string, r Rate) RateMatch {
	return RateMatch{
		UsageKey:   usageKey,
		CatalogKey: catalogKey,
		How:        how,
		Source:     source,
		Input:      RoundMoney(r.Input),
		Output:     RoundMoney(r.Output),
		CacheRead:  RoundMoney(r.CacheRead),
		CacheWrite: RoundMoney(r.CacheWrite),
		Free:       source == SourceOverlay && isFreeKey(catalogKey),
	}
}

// fuzzyBares 是拿去和价目表比前后缀的裸名：原裸名，以及去掉网关包装后的名字。
func fuzzyBares(model string) []string {
	seen := map[string]struct{}{}
	var out []string
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" || s == "unknown" || s == "auto" || len(s) < 6 {
			return
		}
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	for _, c := range canonicalCandidates(model) {
		if strings.Contains(c, "/") {
			continue
		}
		add(c)
	}
	for _, bare := range gatewayAliasBares(model) {
		add(bare)
	}
	return out
}

func boundaryAffix(catalog, runtime string, prefix bool) bool {
	if catalog == "" || catalog == runtime {
		return false
	}
	if prefix {
		if !strings.HasPrefix(runtime, catalog) || len(runtime) == len(catalog) {
			return false
		}
		return isNameBoundary(runtime[len(catalog)])
	}
	if !strings.HasSuffix(runtime, catalog) || len(runtime) == len(catalog) {
		return false
	}
	return isNameBoundary(runtime[len(runtime)-len(catalog)-1])
}

// isNameBoundary 是型号分段符。codebuddy 的自托管名用冒号：custom-local:kimi-k3。
func isNameBoundary(b byte) bool {
	return b == '-' || b == ':'
}

// fuzzyBest 在唯一裸名索引里找最长的前缀；没有前缀再找最长的后缀。
// 第二个返回值表示命中的是前缀。
func fuzzyBest(runtime string, catalog map[string]string) (string, bool, bool) {
	best := func(prefix bool) (string, bool) {
		bestLen := 0
		bestKey := ""
		ambiguous := false
		for catBare, key := range catalog {
			cat := strings.ToLower(catBare)
			if len(cat) < 6 || !boundaryAffix(cat, runtime, prefix) {
				continue
			}
			if len(cat) > bestLen {
				bestLen = len(cat)
				bestKey = key
				ambiguous = false
				continue
			}
			if len(cat) == bestLen && key != bestKey {
				ambiguous = true
			}
		}
		if bestKey == "" || ambiguous {
			return "", false
		}
		return bestKey, true
	}
	if key, ok := best(true); ok {
		return key, true, true
	}
	key, ok := best(false)
	return key, false, ok
}

func fuzzyHow(prefix bool) string {
	if prefix {
		return HowFuzzyPrefix
	}
	return HowFuzzySuffix
}

func lookupFuzzy(bare string) (Rate, string, string, string, bool) {
	if key, prefix, ok := fuzzyBest(bare, overlayBareCopy()); ok {
		if r, ok := lookupRateOverlay(key); ok {
			return r, key, fuzzyHow(prefix), SourceOverlay, true
		}
	}
	return Rate{}, "", "", "", false
}

func overlayBareCopy() map[string]string {
	priceOverlayMu.RLock()
	defer priceOverlayMu.RUnlock()
	out := make(map[string]string, len(overlayBare))
	for k, v := range overlayBare {
		out[k] = v
	}
	return out
}

// gatewayPrefixes 是运行时包在公开型号外面的前缀，长的放前面。
// 连字符和冒号两种都有：custom-local-external-kimi-k3、custom-local:kimi-k3。
var gatewayPrefixes = []string{
	"custom-local:external-",
	"custom-local-external-",
	"custom-local:",
	"external-",
}

func gatewayAliasBares(model string) []string {
	seen := map[string]struct{}{}
	var out []string
	add := func(s string) {
		if s == "" || s == "unknown" || s == "auto" {
			return
		}
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	for _, c := range canonicalCandidates(model) {
		base := c
		if i := strings.LastIndexByte(base, '/'); i >= 0 {
			base = base[i+1:]
		}
		lower := strings.ToLower(strings.TrimSpace(base))
		for _, p := range gatewayPrefixes {
			if strings.HasPrefix(lower, p) && len(lower) > len(p) {
				add(lower[len(p):])
			}
		}
	}
	return out
}

func compactBare(s string) string {
	return strings.ReplaceAll(strings.ToLower(s), "-", "")
}

// uniqueLastSegmentIndex 把「规范后的裸名 → 完整 key」收成索引。同一规范名对应多条 key 时不收录。
func uniqueLastSegmentIndex(keys []string, norm func(string) string) map[string]string {
	grouped := map[string][]string{}
	for _, k := range keys {
		i := strings.LastIndexByte(k, '/')
		if i <= 0 || i >= len(k)-1 {
			continue
		}
		n := norm(k[i+1:])
		if n == "" {
			continue
		}
		grouped[n] = append(grouped[n], k)
	}
	out := make(map[string]string, len(grouped))
	for n, ks := range grouped {
		if len(ks) == 1 {
			out[n] = ks[0]
		}
	}
	return out
}

func lookupBareAnywhere(bare string) (Rate, string, string, bool) {
	if r, key, ok := lookupRateOverlayBare(bare); ok {
		return r, key, SourceOverlay, true
	}
	if r, ok := lookupRateOverlay(bare); ok {
		return r, bare, SourceOverlay, true
	}
	return Rate{}, "", "", false
}

func lookupCompact(bare string) (Rate, string, string, bool) {
	low := strings.ToLower(strings.TrimSpace(bare))
	if low == "" || low == "unknown" || low == "auto" || !strings.Contains(low, "-") {
		return Rate{}, "", "", false
	}
	folded := compactBare(low)
	if r, key, ok := lookupOverlayCompact(folded); ok {
		return r, key, SourceOverlay, true
	}
	return Rate{}, "", "", false
}

// PriceOverlay 是运行时注入的价目覆盖（来自看板独立库 model_price / model_price_alias）。
// 由 api 层在启动与每次价目写操作后整体替换。
type PriceOverlay struct {
	// Rates 是价目行：key → 四段单价。键规则与 modelPricing 一致。
	Rates map[string]Rate
	// Free 是被人工标为「已确认免费」的价目 key；这些行四段单价都是 0。
	Free map[string]struct{}
	// Aliases 是人工绑定的别名：用量标识（provider/model）→ 价目 key。
	Aliases map[string]string
	// Ignored 是被标记为「不计价」的用量标识；只影响提醒口径，不改变费用估算。
	Ignored map[string]struct{}
}

var (
	priceOverlayMu sync.RWMutex
	rateOverlay    map[string]Rate
	overlayFree    map[string]struct{}
	overlayAliases map[string]string
	overlayIgnored map[string]struct{}
	overlayBare    map[string]string // 裸名 → 唯一 overlay 键（同名多键不收录）
	overlayCompact map[string]string // 去掉连字符后的裸名 → 唯一 overlay 键
)

// SetPriceOverlay 整体替换运行时价目覆盖；零值清空。
func SetPriceOverlay(o PriceOverlay) {
	byBare := map[string][]string{}
	keys := make([]string, 0, len(o.Rates))
	for k := range o.Rates {
		keys = append(keys, k)
		if i := strings.LastIndexByte(k, '/'); i > 0 && i < len(k)-1 {
			byBare[k[i+1:]] = append(byBare[k[i+1:]], k)
		}
	}
	idx := make(map[string]string, len(byBare))
	for name, ks := range byBare {
		if len(ks) == 1 {
			idx[name] = ks[0]
		}
	}
	priceOverlayMu.Lock()
	rateOverlay = o.Rates
	overlayFree = o.Free
	overlayAliases = o.Aliases
	overlayIgnored = o.Ignored
	overlayBare = idx
	overlayCompact = uniqueLastSegmentIndex(keys, compactBare)
	priceOverlayMu.Unlock()
}

func lookupRateOverlay(key string) (Rate, bool) {
	priceOverlayMu.RLock()
	r, ok := rateOverlay[key]
	priceOverlayMu.RUnlock()
	return r, ok
}

func lookupRateOverlayBare(bare string) (Rate, string, bool) {
	priceOverlayMu.RLock()
	key, ok := overlayBare[bare]
	var r Rate
	if ok {
		r = rateOverlay[key]
	}
	priceOverlayMu.RUnlock()
	return r, key, ok
}

func lookupOverlayCompact(folded string) (Rate, string, bool) {
	priceOverlayMu.RLock()
	key, ok := overlayCompact[folded]
	var r Rate
	if ok {
		r = rateOverlay[key]
	}
	priceOverlayMu.RUnlock()
	return r, key, ok
}

// lookupAlias 按用量标识精确查别名。不做大小写或前缀推断：
// 绑定的是界面上显示的那个名字，换一种写法就是另一条用量行。
func lookupAlias(usageKey string) (string, bool) {
	priceOverlayMu.RLock()
	key, ok := overlayAliases[usageKey]
	priceOverlayMu.RUnlock()
	return key, ok
}

func isFreeKey(key string) bool {
	priceOverlayMu.RLock()
	_, ok := overlayFree[key]
	priceOverlayMu.RUnlock()
	return ok
}

// IsIgnored 判断某个用量标识是否被标记为「不计价」。
func IsIgnored(usageKey string) bool {
	priceOverlayMu.RLock()
	_, ok := overlayIgnored[usageKey]
	priceOverlayMu.RUnlock()
	return ok
}

// IsPriced 该 (model, provider) 是否有公开价目。
func IsPriced(model, provider string) bool {
	_, ok := ResolveRate(model, provider)
	return ok
}

type tokenSplit struct {
	Input, Output, CacheRead, CacheWrite int64
}

func uncostedTokens(u Priceable) tokenSplit {
	if u.UncostedInputTokens == nil {
		if u.CostTicks > 0 {
			return tokenSplit{}
		}
		return tokenSplit{u.InputTokens, u.OutputTokens, u.CacheReadTokens, u.CacheWriteTokens}
	}
	out := tokenSplit{Input: *u.UncostedInputTokens}
	if u.UncostedOutputTokens != nil {
		out.Output = *u.UncostedOutputTokens
	}
	if u.UncostedCacheReadTokens != nil {
		out.CacheRead = *u.UncostedCacheReadTokens
	}
	if u.UncostedCacheWriteTokens != nil {
		out.CacheWrite = *u.UncostedCacheWriteTokens
	}
	return out
}

func (s tokenSplit) total() int64 {
	return s.Input + s.Output + s.CacheRead + s.CacheWrite
}

// EstimateCost = 供应商回报的权威费用 + 未报价 Token 按公开价目估算。
func EstimateCost(u Priceable) float64 {
	return EstimateCostBreakdown(u).Total()
}

// CacheSavings 对齐自托管 Multica：缓存读若按输入价计费会花多少，减去按缓存读价实际花费。
// 没有公开价目时无法比较，返回 0。
func CacheSavings(u Priceable) float64 {
	rate, ok := ResolveRate(u.Model, u.Provider)
	if !ok || u.CacheReadTokens <= 0 || rate.Input <= rate.CacheRead {
		return 0
	}
	would := float64(u.CacheReadTokens) * rate.Input / 1_000_000
	actual := float64(u.CacheReadTokens) * rate.CacheRead / 1_000_000
	return would - actual
}

// CostBreakdown 是费用按 Token 类别的拆分，对应 Multica DailyCostChart 四段。
type CostBreakdown struct {
	Input      float64
	Output     float64
	CacheRead  float64
	CacheWrite float64
}

func (b CostBreakdown) Total() float64 {
	return b.Input + b.Output + b.CacheRead + b.CacheWrite
}

// EstimateCostBreakdown 镜像 packages/views/runtimes/utils.ts 的 estimateCostBreakdown。
// 估算部分按价目自然拆；权威费用按「该行已报价 Token 的价目形状」摊到四段，
// 使堆叠柱合计与 KPI 总费用一致。
func EstimateCostBreakdown(u Priceable) CostBreakdown {
	rate, ok := ResolveRate(u.Model, u.Provider)
	if !ok {
		return CostBreakdown{Input: CostUSD(u.CostTicks)}
	}
	unc := uncostedTokens(u)
	b := CostBreakdown{
		Input:      float64(unc.Input) * rate.Input / 1_000_000,
		Output:     float64(unc.Output) * rate.Output / 1_000_000,
		CacheRead:  float64(unc.CacheRead) * rate.CacheRead / 1_000_000,
		CacheWrite: float64(unc.CacheWrite) * rate.CacheWrite / 1_000_000,
	}
	authoritative := CostUSD(u.CostTicks)
	if authoritative <= 0 {
		return b
	}
	shape := CostBreakdown{
		Input:      float64(u.InputTokens-unc.Input) * rate.Input / 1_000_000,
		Output:     float64(u.OutputTokens-unc.Output) * rate.Output / 1_000_000,
		CacheRead:  float64(u.CacheReadTokens-unc.CacheRead) * rate.CacheRead / 1_000_000,
		CacheWrite: float64(u.CacheWriteTokens-unc.CacheWrite) * rate.CacheWrite / 1_000_000,
	}
	shapeTotal := shape.Total()
	if shapeTotal <= 0 {
		b.Input += authoritative
		return b
	}
	scale := authoritative / shapeTotal
	return CostBreakdown{
		Input:      b.Input + shape.Input*scale,
		Output:     b.Output + shape.Output*scale,
		CacheRead:  b.CacheRead + shape.CacheRead*scale,
		CacheWrite: b.CacheWrite + shape.CacheWrite*scale,
	}
}

// UnmappedKey 若该行仍有未报价 Token 且没有价目，返回诊断 key。
func UnmappedKey(u Priceable) string {
	if u.Model == "" || IsPriced(u.Model, u.Provider) {
		return ""
	}
	if uncostedTokens(u).total() == 0 && u.CostTicks > 0 {
		return ""
	}
	return PricingKey(u.Model, u.Provider)
}

// CollectMatches 收集「用量名自己不是价目行，但套用了某一行单价」的型号。
// 同名手填、代码内置精确命中不在这里：那些已经能在价目表或内置表里直接看到。
func CollectMatches(rows []Priceable) []RateMatch {
	type acc struct {
		match  RateMatch
		tokens int64
		ok     bool
	}
	order := make([]string, 0)
	byKey := map[string]*acc{}
	for _, r := range rows {
		if r.Model == "" {
			continue
		}
		key := PricingKey(r.Model, r.Provider)
		item := byKey[key]
		if item == nil {
			m, ok := Explain(r.Model, r.Provider)
			item = &acc{match: m, ok: ok && derivedHow(m.How)}
			byKey[key] = item
			if item.ok {
				order = append(order, key)
			}
		}
		if item.ok {
			item.tokens += TotalTokens(r.InputTokens, r.OutputTokens, r.CacheReadTokens, r.CacheWriteTokens)
		}
	}
	out := make([]RateMatch, 0, len(order))
	for _, key := range order {
		m := byKey[key].match
		m.Tokens = byKey[key].tokens
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tokens != out[j].Tokens {
			return out[i].Tokens > out[j].Tokens
		}
		return out[i].UsageKey < out[j].UsageKey
	})
	return out
}

func derivedHow(how string) bool {
	switch how {
	case HowBare, HowGateway, HowCompact, HowFuzzyPrefix, HowFuzzySuffix, HowAlias:
		return true
	default:
		return false
	}
}

// CollectUnmapped 返回缺价目的用量标识，按未报价 Token 量从多到少排。
// 排序是为了让管理员先补最贵的那个：同样尚未匹配价目，10 亿 Token 和 1 万 Token 不是一回事。
func CollectUnmapped(rows []Priceable) []UnmappedModel {
	tokens := map[string]int64{}
	for _, r := range rows {
		if k := UnmappedKey(r); k != "" {
			tokens[k] += uncostedTokens(r).total()
		}
	}
	out := make([]UnmappedModel, 0, len(tokens))
	for k, n := range tokens {
		out = append(out, UnmappedModel{Key: k, Tokens: n, Kind: UnmappedKind(k), Candidates: SuggestPriceKeys(k, 3), Ignored: IsIgnored(k)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tokens != out[j].Tokens {
			return out[i].Tokens > out[j].Tokens
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// 价格状态：按「按模型」维度的分组名说明这一行是怎么算出来的。
const (
	PriceStatePriced   = "priced"
	PriceStateFree     = "free"
	PriceStateUnpriced = "unpriced"
)

var priceStateRank = map[string]int{PriceStatePriced: 0, PriceStateFree: 1, PriceStateUnpriced: 2}

// CollectPriceStates 按 GroupingName（与「按模型」维度同一口径）给出每个分组名的价格状态：
// 仍有未报价 Token 且没有价目 → unpriced；命中的价目行被人工标为免费 → free；其余 priced。
// 同一分组名里只要有一行还缺价目就按 unpriced 算，保守一点，不把有缺口的分组显示成「免费」。
func CollectPriceStates(rows []Priceable) map[string]string {
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		if r.Model == "" {
			continue
		}
		name := GroupingName(r.Model, r.Provider)
		state := PriceStatePriced
		if UnmappedKey(r) != "" {
			state = PriceStateUnpriced
		} else if m, ok := Explain(r.Model, r.Provider); ok && m.Free {
			state = PriceStateFree
		}
		if prev, ok := out[name]; !ok || priceStateRank[state] > priceStateRank[prev] {
			out[name] = state
		}
	}
	return out
}

// PriceSuggestion 是一个未映射用量名的候选价目行。
// 机器只提议，管理员点「采用」才写别名：宽匹配自动套用会静默错价。
type PriceSuggestion struct {
	PriceKey string  `json:"price_key"`
	Why      string  `json:"why"`
	Score    float64 `json:"score"`
}

const (
	WhyContains = "contains" // 一方归一化后包含另一方
	WhySimilar  = "similar"  // 只差几个字符
)

// suggestMinScore 低于这个相似度就不提议，避免给出一堆不相干的候选。
const suggestMinScore = 0.4

// suggestForm 把一个名字收成可比较的形式：去掉 provider 前缀、网关包装、
// 日期后缀与上下文标签，只留字母数字。
func suggestForm(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = contextTagRe.ReplaceAllString(s, "")
	s = dateSuffixRe.ReplaceAllString(s, "")
	s = stripProvider(s)
	for _, p := range gatewayPrefixes {
		if strings.HasPrefix(s, p) && len(s) > len(p) {
			s = s[len(p):]
			break
		}
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// suggestScore 给两个归一化名字打相似度，并说明理由。
// 包含关系与编辑距离取高者：只差几个字符的近邻（deepseek-flash ↔ deepseek-v4-flash）
// 要排在「只是同厂商」的候选前面，最长公共片段做不到这一点。
func suggestScore(a, b string) (float64, string) {
	if a == "" || b == "" {
		return 0, ""
	}
	if a == b {
		return 1, WhyContains
	}
	best, why := 0.0, ""
	short, long := a, b
	if len(short) > len(long) {
		short, long = long, short
	}
	if strings.Contains(long, short) {
		best, why = float64(len(short))/float64(len(long)), WhyContains
	}
	// 两者相等时保留「名称包含」：它对管理员更有信息量。
	if s := 1 - float64(levenshtein(a, b))/float64(max(len(a), len(b))); s > best+1e-9 {
		best, why = s, WhySimilar
	}
	if best < suggestMinScore {
		return 0, ""
	}
	return best, why
}

// levenshtein 是编辑距离：插入、删除、替换各算一次。名字都很短，直接动态规划。
func levenshtein(a, b string) int {
	if a == b {
		return 0
	}
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			v := cur[j-1] + 1
			if prev[j]+1 < v {
				v = prev[j] + 1
			}
			if prev[j-1]+cost < v {
				v = prev[j-1] + cost
			}
			cur[j] = v
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// SuggestPriceKeys 为一个未映射的用量标识在看板价目表里找候选行，按相似度从高到低。
// 只看看板价目表：别名目标必须是已存在的价目行，内置与公开价不能当目标。
func SuggestPriceKeys(usageKey string, limit int) []PriceSuggestion {
	priceOverlayMu.RLock()
	keys := make([]string, 0, len(rateOverlay))
	for k := range rateOverlay {
		keys = append(keys, k)
	}
	priceOverlayMu.RUnlock()

	form := suggestForm(usageKey)
	// unknown / auto 这类泛化名不猜：猜出来的候选没有意义。
	if form == "" || form == "unknown" || form == "auto" {
		return nil
	}
	out := make([]PriceSuggestion, 0, 4)
	for _, k := range keys {
		if k == usageKey {
			continue
		}
		score, why := suggestScore(form, suggestForm(k))
		if score < suggestMinScore {
			continue
		}
		out = append(out, PriceSuggestion{PriceKey: k, Why: why, Score: math.Round(score*100) / 100})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].PriceKey < out[j].PriceKey
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Int64 方便构造 *int64。
func Int64(v int64) *int64 { return &v }

// GroupingName 自解析 SKU 用裸名，泛型 id 用 provider/model。
func GroupingName(model, provider string) string {
	if model == "" {
		if p := normalizeProvider(provider); p != "" {
			return p
		}
		return "(unknown)"
	}
	if IsPriced(model, "") {
		return model
	}
	return PricingKey(model, provider)
}

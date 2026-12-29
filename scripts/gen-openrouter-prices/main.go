// Command gen-openrouter-prices fetches https://openrouter.ai/api/v1/models and
// writes a JSON price snapshot for the console's model-price import.
//
// Multica's built-in official pricing (internal/usage) takes precedence. Prices
// imported into the console's model_price overlay are used only as a fallback
// for models not covered by the official catalogue.
//
// Usage:
//
//	go run ./scripts/gen-openrouter-prices -o prices.json
//	go run ./scripts/gen-openrouter-prices -vendors openai,anthropic -o prices.json
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

const defaultModelsURL = "https://openrouter.ai/api/v1/models"

type modelPricing struct {
	Prompt          string `json:"prompt"`
	Completion      string `json:"completion"`
	InputCacheRead  string `json:"input_cache_read"`
	InputCacheWrite string `json:"input_cache_write"`
}

type model struct {
	ID      string       `json:"id"`
	Pricing modelPricing `json:"pricing"`
}

type apiResponse struct {
	Data []model `json:"data"`
}

type rate struct {
	Input, Output, CacheRead, CacheWrite float64
}

type snapshotPrice struct {
	Key        string  `json:"key"`
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cache_read"`
	CacheWrite float64 `json:"cache_write"`
	Source     string  `json:"source"`
}

type snapshot struct {
	Prices []snapshotPrice `json:"prices"`
}

func main() {
	outPath := flag.String("o", "", "write snapshot to file (default stdout)")
	vendors := flag.String("vendors", "", "comma-separated vendor allowlist (e.g. openai,anthropic,google); empty exports all")
	flag.Parse()
	if err := run(context.Background(), http.DefaultClient, defaultModelsURL, *vendors, *outPath); err != nil {
		fmt.Fprintln(os.Stderr, "gen-openrouter-prices:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, client *http.Client, modelsURL, vendors, outPath string) error {
	body, err := fetch(ctx, client, modelsURL)
	if err != nil {
		return err
	}
	snap, err := buildSnapshot(body, vendors)
	if err != nil {
		return err
	}
	buf, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	buf = append(buf, '\n')
	if outPath == "" {
		_, err = os.Stdout.Write(buf)
		return err
	}
	return os.WriteFile(outPath, buf, 0o644)
}

func buildSnapshot(body []byte, vendors string) (snapshot, error) {
	var resp apiResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return snapshot{}, fmt.Errorf("decode: %w", err)
	}
	allowed := parseVendorFilter(vendors)
	rates := make(map[string]rate, len(resp.Data))
	for _, m := range resp.Data {
		id := strings.TrimSpace(m.ID)
		slash := strings.IndexByte(id, '/')
		if slash <= 0 || slash == len(id)-1 {
			// Bare IDs without a vendor prefix are skipped to avoid colliding
			// with the console's bare-name lookup.
			continue
		}
		if allowed != nil && !allowed[id[:slash]] {
			continue
		}
		r, ok := toRate(m.Pricing)
		if !ok {
			continue
		}
		rates[id] = r
	}
	keys := make([]string, 0, len(rates))
	for key := range rates {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	snap := snapshot{Prices: make([]snapshotPrice, 0, len(keys))}
	for _, key := range keys {
		r := rates[key]
		snap.Prices = append(snap.Prices, snapshotPrice{
			Key:        key,
			Input:      r.Input,
			Output:     r.Output,
			CacheRead:  r.CacheRead,
			CacheWrite: r.CacheWrite,
			Source:     "openrouter",
		})
	}
	return snap, nil
}

func parseVendorFilter(s string) map[string]bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	out := map[string]bool{}
	for _, vendor := range strings.Split(s, ",") {
		if vendor = strings.TrimSpace(vendor); vendor != "" {
			out[vendor] = true
		}
	}
	return out
}

func fetch(ctx context.Context, client *http.Client, modelsURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "multica-control-plane/gen-openrouter-prices")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("fetch: status %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// toRate converts OpenRouter's per-token USD strings to USD per 1M tokens.
// Missing or malformed fields remain zero.
func toRate(p modelPricing) (rate, bool) {
	in, okIn := parseUSD(p.Prompt)
	out, okOut := parseUSD(p.Completion)
	cr, okCR := parseUSD(p.InputCacheRead)
	cw, okCW := parseUSD(p.InputCacheWrite)
	if !okIn && !okOut && !okCR && !okCW {
		return rate{}, false
	}
	return rate{
		Input:      usage.RoundMoney(in * 1e6),
		Output:     usage.RoundMoney(out * 1e6),
		CacheRead:  usage.RoundMoney(cr * 1e6),
		CacheWrite: usage.RoundMoney(cw * 1e6),
	}, true
}

func parseUSD(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildSnapshotFiltersAndConverts(t *testing.T) {
	body := []byte(`{"data":[
		{"id":"openai/gpt-5","pricing":{"prompt":"0.00000125","completion":"0.00001","input_cache_read":"0.000000125"}},
		{"id":"anthropic/claude-x","pricing":{"prompt":"0.000003","completion":"0.000015","input_cache_write":"0.00000375"}},
		{"id":"no-vendor","pricing":{"prompt":"0.000001","completion":"0.000001"}},
		{"id":"vendor/empty","pricing":{}},
		{"id":"vendor/negative","pricing":{"prompt":"-1"}}
	]}`)
	snap, err := buildSnapshot(body, "openai")
	if err != nil {
		t.Fatalf("buildSnapshot: %v", err)
	}
	if len(snap.Prices) != 1 {
		t.Fatalf("got %d prices, want 1: %+v", len(snap.Prices), snap.Prices)
	}
	p := snap.Prices[0]
	if p.Key != "openai/gpt-5" || p.Input != 1.25 || p.Output != 10 || p.CacheRead != 0.125 || p.CacheWrite != 0 || p.Source != "openrouter" {
		t.Fatalf("unexpected price: %+v", p)
	}
}

func TestRunWritesJSONFromHTTP(t *testing.T) {
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/json" {
			t.Errorf("Accept = %q", r.Header.Get("Accept"))
		}
		_, _ = w.Write([]byte(`{"data":[
			{"id":"zai/glm-5","pricing":{"prompt":"0.0000005","completion":"0.000001"}},
			{"id":"openai/gpt-5","pricing":{"prompt":"0.00000125","completion":"0.00001"}}
		]}`))
	}))
	defer svc.Close()
	out := filepath.Join(t.TempDir(), "prices.json")
	if err := run(context.Background(), svc.Client(), svc.URL, "", out); err != nil {
		t.Fatalf("run: %v", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	var snap snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if len(snap.Prices) != 2 || snap.Prices[0].Key != "openai/gpt-5" || snap.Prices[1].Key != "zai/glm-5" {
		t.Fatalf("unexpected snapshot: %+v", snap.Prices)
	}
	if snap.Prices[1].Input != 0.5 || snap.Prices[1].Output != 1 {
		t.Fatalf("unexpected zai rate: %+v", snap.Prices[1])
	}
}

func TestParseVendorFilter(t *testing.T) {
	if parseVendorFilter(" ") != nil {
		t.Fatal("blank filter should be nil")
	}
	got := parseVendorFilter(" openai, anthropic ,, ")
	if len(got) != 2 || !got["openai"] || !got["anthropic"] {
		t.Fatalf("unexpected filter: %+v", got)
	}
}

func TestParseUSD(t *testing.T) {
	cases := []struct {
		in   string
		want float64
		ok   bool
	}{
		{"", 0, false}, {"abc", 0, false}, {"-1", 0, false}, {"0", 0, true}, {"0.000001", 0.000001, true},
	}
	for _, tc := range cases {
		got, ok := parseUSD(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseUSD(%q) = (%v, %v), want (%v, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

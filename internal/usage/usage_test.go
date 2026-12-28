package usage

import "testing"

func TestCostUSD(t *testing.T) {
	if got := CostUSD(0); got != 0 {
		t.Fatalf("CostUSD(0) = %v", got)
	}
	if got := CostUSD(1e10); got != 1 {
		t.Fatalf("CostUSD(1e10) = %v, want 1", got)
	}
	if got := CostUSD(25e8); got != 0.25 {
		t.Fatalf("CostUSD(25e8) = %v, want 0.25", got)
	}
}

func TestClampDays(t *testing.T) {
	cases := []struct {
		in, want int
	}{
		{0, 30},
		{-3, 30},
		{1, 1},
		{30, 30},
		{90, 90},
		{180, 180},
		{365, 365},
		{366, 365},
	}
	for _, c := range cases {
		if got := ClampDays(c.in); got != c.want {
			t.Fatalf("ClampDays(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestTotalTokens(t *testing.T) {
	if got := TotalTokens(10, 20, 3, 7); got != 40 {
		t.Fatalf("TotalTokens = %d, want 40", got)
	}
}

// 口径与上游 packages/views/runtimes/utils.ts 的 cacheHitRatePercent 对齐：
// 分母含 cacheWrite，无数据返回 null（这里用 -1 表示），恰好 100% 保留、其余封顶 99。
func TestCacheHitRate(t *testing.T) {
	cases := []struct {
		name                         string
		input, cacheRead, cacheWrite int64
		want                         float64
	}{
		{"无输入侧用量返回 -1", 0, 0, 0, -1},
		{"只有 output 不影响分母", 0, 0, 0, -1},
		{"分母含 cacheWrite", 60, 20, 20, 20}, // 20/(60+20+20) = 20%
		{"四舍五入", 60, 40, 0, 40},            // 40/100 = 40%
		{"恰好完全命中保留 100", 0, 50, 0, 100},
		{"接近 100 但非完全命中封顶 99", 1, 999, 0, 99}, // 99.9% → 99
		{"四舍五入到 100 也封顶 99", 1, 1999, 0, 99},  // 99.95% → 99
		{"零命中", 100, 0, 0, 0},
	}
	for _, c := range cases {
		if got := CacheHitRate(c.input, c.cacheRead, c.cacheWrite); got != c.want {
			t.Errorf("%s: CacheHitRate(%d,%d,%d) = %v, want %v",
				c.name, c.input, c.cacheRead, c.cacheWrite, got, c.want)
		}
	}
}

func TestRuntimeHostname(t *testing.T) {
	cases := []struct{ name, device, want string }{
		{"Claude (worker-01)", "", "worker-01"},
		{"Codebuddy (worker-02)", "worker-02 · 2.138.0", "worker-02"},
		{"Codebuddy Desktop", "Ubuntu 22.04 (x86_64) · demo-laptop-01", "Ubuntu 22.04 (x86_64)"},
		{"", "", ""},
	}
	for _, c := range cases {
		if got := RuntimeHostname(c.name, c.device); got != c.want {
			t.Fatalf("RuntimeHostname(%q,%q) = %q, want %q", c.name, c.device, got, c.want)
		}
	}
}

func TestDeployType(t *testing.T) {
	cases := []struct{ mode, want string }{
		{"local", DeployLocal},
		{"cloud", DeployCloud},
		{"cloud_service", DeployCloudService},
		{" CLOUD ", DeployCloud},
		{"", DeployLocal},
	}
	for _, c := range cases {
		if got := DeployType(c.mode); got != c.want {
			t.Fatalf("DeployType(%q) = %q, want %q", c.mode, got, c.want)
		}
	}
}

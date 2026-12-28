package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mryysh/multica-control-plane/internal/appdb"
	"github.com/mryysh/multica-control-plane/internal/store"
)

var hanRe = regexp.MustCompile(`[\p{Han}\x{3000}-\x{303F}\x{FF00}-\x{FFEF}]`)

func hasHan(s string) bool { return hanRe.MatchString(s) }

func TestTranslationMapsAreEnglish(t *testing.T) {
	maps := map[string]map[string]string{
		"backendEnglish":         backendEnglish,
		"backendMessagesEnglish": backendMessagesEnglish,
		"demoEnglish":            demoEnglish,
		"opsSegmentEnglish":      opsSegmentEnglish,
	}
	for name, m := range maps {
		for zh, en := range m {
			if en == "" || en == zh {
				t.Errorf("%s[%q] has no English translation", name, zh)
			}
			if hasHan(en) {
				t.Errorf("%s[%q] = %q still contains Chinese", name, zh, en)
			}
		}
	}
}

func TestTranslateResponseString(t *testing.T) {
	static := []string{
		"平台管理员", "只读运营", "需要登录", "任务不存在", "项目参数无效", "运行时不存在",
		"登录", "退出登录", "导出数据", "加入访问名单", "保存价目别名", "恢复计价",
		"账号或密码不正确", "操作日志", "未命名导出", "导出记录格式不正确",
		"待处理", "处理中", "不予处理", "开始处理", "重新打开",
		"未上报", "首次运行", "对话触发", "定时触发", "重新运行", "评论触发",
		"<1 分钟", "1–5 分钟", ">1 小时", "(未知)", "(未命名项目)", "(未命名小队)",
		"(独立运行)", "(已删除智能体)", "(已删除的运行时)", "未知成员",
	}
	for _, in := range static {
		out := translateResponseString(in, false)
		if out == in || hasHan(out) {
			t.Errorf("translateResponseString(%q) = %q, want English", in, out)
		}
	}

	dynamic := []string{
		fmt.Sprintf("有 %d 条别名指向「%s」，删掉这一行会让它们失去价目、费用掉回 0。请先在「别名映射」里解除或改绑。", 2, "gpt-4o"),
		"导入 3 条价目失败，已回滚",
		"2 条价目",
		"批量导入 5 条，跳过 1 条",
		"价目「gpt-4o」还不存在，请先在价目表里新增这一行，再把它绑给用量名。",
		"「gpt-4o」自己已经是价目行，不需要别名；直接改那一行的单价即可。",
		"把用量名绑到价目「gpt-4o」；新的估算费用立即生效",
		"「gpt-4o」已经是价目行，无需标记为不计价；若要停止计价，请先删除该价目行。",
		"「gpt-4o」已绑定别名价目「openai/gpt-4o」，无需标记为不计价；若要停止计价，请先解除别名。",
		"移出看板登录名单，旧会话同时失效（撤销 3 个会话）",
		"12 行",
		"Usage export · 12 行",
		"OIDC 登录，签发看板会话；角色：平台管理员",
		"OIDC 登录，签发看板会话；角色：只读运营",
	}
	for _, in := range dynamic {
		out := translateResponseString(in, false)
		if out == in || hasHan(out) {
			t.Errorf("translateResponseString(%q) = %q, want English", in, out)
		}
	}

	ops := []string{
		"有 2 个任务在排队，最久的等了 2 分钟，在正常范围内。",
		"有 1 个任务在排队，最久的等了 1 小时，比平时慢。",
		"等待最久的是智能体「Research assistant」（工作区「Sample Workspace A」）的任务；请检查该智能体对应的运行时是否在线；若任务已不需要，可在 Multica 中取消。",
		"最近一条记录在 4 分钟前；最新用量数据在2026-12-28 10:00",
		"明细汇总 13.6M，页面显示 40.4M，多计 196%。原因为历史统计存在重复计算，算法调整后该时段未重新汇总，费用与 Token 高于实际值。需由 Multica 侧重新汇总该时段数据。",
		"与明细总量不一致：按智能体多计 1.2M Token、按工作区少计 0.3M Token。",
		"五个分类汇总一致（5.7M Token）。",
	}
	for _, in := range ops {
		out := translateResponseString(in, false)
		if out == in || hasHan(out) {
			t.Errorf("translateResponseString(%q) = %q, want English", in, out)
		}
	}

	// 演示样例只在 DEMO_MODE 下翻译，真实数据里的普通词不能被改写。
	if got := translateResponseString("示例工作区 A", false); got != "示例工作区 A" {
		t.Errorf("demo string rewritten outside demo mode: %q", got)
	}
	if got := translateResponseString("生产", false); got != "生产" {
		t.Errorf("ordinary word rewritten outside demo mode: %q", got)
	}
	if got := translateResponseString("示例工作区 A", true); got != "Sample Workspace A" {
		t.Errorf("demo string not translated in demo mode: %q", got)
	}
}

func TestTranslateJSONBodyPreservesNumbers(t *testing.T) {
	raw := []byte(`{"count":9007199254740993,"note":"操作日志","items":["示例工作区 A","0 行"],"nested":{"label":"平台管理员"}}`)
	out, ok := translateJSONBody(raw, true)
	if !ok {
		t.Fatal("translateJSONBody returned not ok")
	}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	dec.UseNumber()
	var v map[string]any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if v["count"] != json.Number("9007199254740993") {
		t.Errorf("large number changed: %v", v["count"])
	}
	if v["note"] != "Audit log" {
		t.Errorf("note = %v, want Audit log", v["note"])
	}
	items, _ := v["items"].([]any)
	if len(items) != 2 || items[0] != "Sample Workspace A" || items[1] != "0 rows" {
		t.Errorf("items = %v", items)
	}
	nested, _ := v["nested"].(map[string]any)
	if nested["label"] != "Platform admin" {
		t.Errorf("nested label = %v", nested["label"])
	}
}

func TestLocalizationMiddleware(t *testing.T) {
	payload := `{"ok":true,"label":"平台管理员","demo_name":"示例工作区 A"}`
	h := func(demo bool) http.Handler {
		s := &Server{Demo: demo}
		return s.withLocalization(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = w.Write([]byte(payload))
		}))
	}

	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	rec := httptest.NewRecorder()
	h(false).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Platform admin") || strings.Contains(body, "平台管理员") {
		t.Errorf("english response = %q", body)
	}
	if !strings.Contains(body, "示例工作区 A") {
		t.Errorf("non-demo response should keep user data: %q", body)
	}
	if got := rec.Header().Get("Content-Length"); got != strconv.Itoa(len(body)) {
		t.Errorf("Content-Length = %q, want %d", got, len(body))
	}

	reqDemo := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	reqDemo.Header.Set("Accept-Language", "en")
	recDemo := httptest.NewRecorder()
	h(true).ServeHTTP(recDemo, reqDemo)
	if body := recDemo.Body.String(); !strings.Contains(body, "Sample Workspace A") || hasHan(body) {
		t.Errorf("demo english response = %q", body)
	}

	reqZh := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	recZh := httptest.NewRecorder()
	h(false).ServeHTTP(recZh, reqZh)
	if body := recZh.Body.String(); !strings.Contains(body, "平台管理员") {
		t.Errorf("default zh response = %q", body)
	}
}

func TestLoginPlainTextErrorLocalized(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	rec := httptest.NewRecorder()
	writeHTTPError(rec, req, "登录尝试过于频繁，请稍后再试", http.StatusTooManyRequests)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d", rec.Code)
	}
	if body := rec.Body.String(); hasHan(body) || !strings.Contains(body, "Too many sign-in attempts") {
		t.Errorf("english error body = %q", body)
	}

	reqZh := httptest.NewRequest(http.MethodPost, "/login", nil)
	recZh := httptest.NewRecorder()
	writeHTTPError(recZh, reqZh, "登录尝试过于频繁，请稍后再试", http.StatusTooManyRequests)
	if body := recZh.Body.String(); !strings.Contains(body, "登录尝试过于频繁") {
		t.Errorf("default error body = %q", body)
	}
}

func demoEndpoints() []string {
	return []string{
		"/api/me",
		"/api/overview?days=30",
		"/api/workspaces?days=30",
		"/api/projects?days=30",
		"/api/projects/p-1/progress",
		"/api/agents?days=30",
		"/api/members?days=30",
		"/api/members/u-1",
		"/api/filter-options",
		"/api/usage?days=30",
		"/api/errors?days=30",
		"/api/runtimes?days=30",
		"/api/runtimes/rt-1",
		"/api/daemon-versions",
		"/api/clients?days=30",
		"/api/search?q=Zhang",
		"/api/runs?days=30",
		"/api/runs/demo-issue-1?days=30",
		"/api/access",
		"/api/prices",
		"/api/prices/aliases",
		"/api/prices/ignored",
		"/api/audit?days=7",
		"/api/ops",
		"/api/monitor",
	}
}

func walkStrings(v any, path string, out *[]string) {
	switch x := v.(type) {
	case string:
		*out = append(*out, path+"="+x)
	case []any:
		for i, item := range x {
			walkStrings(item, fmt.Sprintf("%s[%d]", path, i), out)
		}
	case map[string]any:
		for k, item := range x {
			walkStrings(item, path+"."+k, out)
		}
	}
}

func TestDemoAPIEnglishHasNoChinese(t *testing.T) {
	srv := &Server{Store: store.DemoStore{}, App: appdb.NewMemory(), Demo: true}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	client := ts.Client()
	for _, ep := range demoEndpoints() {
		req, err := http.NewRequest(http.MethodGet, ts.URL+ep, nil)
		if err != nil {
			t.Fatalf("new request %s: %v", ep, err)
		}
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", ep, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s status = %d, body = %s", ep, resp.StatusCode, body)
			continue
		}
		var v any
		if err := json.Unmarshal(body, &v); err != nil {
			t.Errorf("GET %s invalid JSON: %v", ep, err)
			continue
		}
		var values []string
		walkStrings(v, "$", &values)
		for _, s := range values {
			if hasHan(s) {
				t.Errorf("GET %s still has Chinese: %s", ep, s)
			}
		}
	}

	// 未带语言头时保持中文原文。
	resp, err := client.Get(ts.URL + "/api/me")
	if err != nil {
		t.Fatalf("GET /api/me zh: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "平台管理员") {
		t.Errorf("default zh /api/me = %s", body)
	}

	resp, err = client.Get(ts.URL + "/api/audit?days=7")
	if err != nil {
		t.Fatalf("GET /api/audit zh: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "加入访问名单") {
		t.Errorf("default zh /api/audit missing Chinese action label: %s", body)
	}
}

func TestAuditExportLocalized(t *testing.T) {
	srv := &Server{Store: store.DemoStore{}, App: appdb.NewMemory(), Demo: true}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	client := ts.Client()

	cases := []struct {
		lang   string
		prefix string
	}{
		{"", "\xEF\xBB\xBF操作,操作内容,操作人,操作入口,IP 地址,操作时间,结果,原因,请求编号,详情"},
		{"en-US,en;q=0.9", "\xEF\xBB\xBFAction,Target,Actor,Entry point,IP address,Time,Result,Reason,Request ID,Detail"},
	}
	for _, tc := range cases {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/audit/export?days=30", nil)
		if tc.lang != "" {
			req.Header.Set("Accept-Language", tc.lang)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("export: %v", err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("export status = %d, body = %s", resp.StatusCode, body)
		}
		if !strings.HasPrefix(string(body), tc.prefix) {
			t.Errorf("export lang=%q prefix = %q, want %q", tc.lang, string(body[:minInt(len(body), len(tc.prefix)+20)]), tc.prefix)
		}
	}

	// 英文导出后留下的审计记录中，服务端生成的文案也要能按英文返回。
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/audit?days=30", nil)
	req.Header.Set("Accept-Language", "en")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("audit list: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if hasHan(string(body)) {
		t.Errorf("audit list still has Chinese after export: %s", body)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

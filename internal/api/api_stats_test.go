package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mryysh/multica-control-plane/internal/store"
)

func TestParseReportFilterWorkspace(t *testing.T) {
	for _, id := range []string{"", "ws-1", "11111111-2222-3333-4444-555555555555"} {
		req := httptest.NewRequest(http.MethodGet, "/api/usage?workspace_id="+id, nil)
		rec := httptest.NewRecorder()
		f, ok := parseReportFilter(rec, req)
		if !ok || f.WorkspaceID != id {
			t.Fatalf("workspace_id %q: ok=%v filter=%+v code=%d", id, ok, f, rec.Code)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/api/usage?workspace_id=bad", nil)
	rec := httptest.NewRecorder()
	if _, ok := parseReportFilter(rec, req); ok || rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid workspace_id should be rejected: ok=%v code=%d", ok, rec.Code)
	}
}

func TestReportCacheKeyIncludesWorkspace(t *testing.T) {
	base := reportCacheKey(7, store.ReportFilter{WorkspaceID: "ws-1"})
	other := reportCacheKey(7, store.ReportFilter{WorkspaceID: "ws-2"})
	if base == other || base != "7|||ws-1" {
		t.Fatalf("cache keys: base=%q other=%q", base, other)
	}
}

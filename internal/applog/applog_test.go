package applog

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDSNTargetRedactsPassword(t *testing.T) {
	raw := "postgres://control:s3cret@127.0.0.1:5434/control?sslmode=disable"
	got := DSNTarget(raw)
	if got != "control@127.0.0.1:5434/control" {
		t.Fatalf("DSNTarget = %q", got)
	}
	if strings.Contains(got, "s3cret") {
		t.Fatal("password leaked in DSNTarget")
	}
	redacted := RedactDSN(raw)
	if strings.Contains(redacted, "s3cret") || !strings.Contains(redacted, "redacted") {
		t.Fatalf("RedactDSN = %q", redacted)
	}
}

func TestParseLevel(t *testing.T) {
	if ParseLevel("DEBUG") != slog.LevelDebug {
		t.Fatal("debug")
	}
	if ParseLevel("warning") != slog.LevelWarn {
		t.Fatal("warn")
	}
	if ParseLevel("nope") != slog.LevelInfo {
		t.Fatal("default info")
	}
}

func TestHTTPAccessLogAndRequestID(t *testing.T) {
	var buf bytes.Buffer
	logger := NewWriter(&buf, "info", "json")
	h := HTTP(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if From(r.Context()) == slog.Default() {
			t.Fatal("expected request logger in context")
		}
		if RequestIDFrom(r.Context()) == "" {
			t.Fatal("missing request id")
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	}))

	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.Header.Set("X-Request-ID", "req-test-1")
	req.RemoteAddr = "10.1.2.3:4444"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Header().Get("X-Request-ID") != "req-test-1" {
		t.Fatalf("response request id = %q", rec.Header().Get("X-Request-ID"))
	}

	var row map[string]any
	if err := json.Unmarshal(buf.Bytes(), &row); err != nil {
		t.Fatalf("json: %v body=%s", err, buf.String())
	}
	if row["msg"] != "http request" || row["path"] != "/login" || row["status"] != float64(201) {
		t.Fatalf("log row: %v", row)
	}
	if row["request_id"] != "req-test-1" || row["remote_ip"] != "10.1.2.3" {
		t.Fatalf("ids: %v", row)
	}
	if strings.Contains(buf.String(), "password") {
		t.Fatal("unexpected secret in log")
	}
}

func TestHealthIsDebug(t *testing.T) {
	var buf bytes.Buffer
	logger := NewWriter(&buf, "info", "json")
	h := HTTP(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	h.ServeHTTP(httptest.NewRecorder(), req)
	if buf.Len() != 0 {
		t.Fatalf("health should be quiet at info: %s", buf.String())
	}
}

func TestRecoverPanic(t *testing.T) {
	var buf bytes.Buffer
	logger := NewWriter(&buf, "info", "json")
	h := HTTP(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/overview", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(buf.String(), "panic recovered") {
		t.Fatalf("missing panic log: %s", buf.String())
	}
}

func TestWithUserVisibleToOuterRequest(t *testing.T) {
	var buf bytes.Buffer
	logger := NewWriter(&buf, "info", "json")
	h := HTTP(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.WithContext(WithUser(r.Context(), "admin"))
		w.WriteHeader(http.StatusOK)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/me", nil))
	if !strings.Contains(buf.String(), `"user":"admin"`) {
		t.Fatalf("user missing in access log: %s", buf.String())
	}
}

func TestWithUserRoundTrip(t *testing.T) {
	ctx := WithUser(context.Background(), "admin")
	if UserFrom(ctx) != "admin" {
		t.Fatal(UserFrom(ctx))
	}
}

func TestHTTPSecurityHeaders(t *testing.T) {
	h := HTTP(nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	cases := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "same-origin",
	}
	for k, want := range cases {
		if got := rec.Header().Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}

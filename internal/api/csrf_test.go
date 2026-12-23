package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mryysh/multica-control-plane/internal/appdb"
	"github.com/mryysh/multica-control-plane/internal/config"
)

func TestSameOrigin(t *testing.T) {
	cases := []struct {
		name    string
		origin  string
		referer string
		https   bool
		xfh     string
		want    bool
	}{
		{name: "same origin", origin: "http://cp.example.com:8091", want: true},
		{name: "cross origin", origin: "http://evil.example", want: false},
		{name: "scheme mismatch", origin: "https://cp.example.com:8091", want: false},
		{name: "opaque origin", origin: "null", want: false},
		{name: "no origin or referer", want: true},
		{name: "same site referer", referer: "http://cp.example.com:8091/agents", want: true},
		{name: "cross site referer", referer: "http://evil.example/page", want: false},
		{name: "forwarded host and https", origin: "https://cp.example.com", https: true, xfh: "cp.example.com, proxy.internal", want: true},
		{name: "forwarded host cross origin", origin: "https://evil.example", https: true, xfh: "cp.example.com", want: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "http://cp.example.com:8091/api/exports", nil)
			if c.origin != "" {
				r.Header.Set("Origin", c.origin)
			}
			if c.referer != "" {
				r.Header.Set("Referer", c.referer)
			}
			if c.https {
				r.Header.Set("X-Forwarded-Proto", "https")
			}
			if c.xfh != "" {
				r.Header.Set("X-Forwarded-Host", c.xfh)
			}
			if got := sameOrigin(r); got != c.want {
				t.Fatalf("sameOrigin() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestWithAuthRejectsCrossSiteCookieWrites(t *testing.T) {
	srv := &Server{
		Token:  "test-token",
		Admins: []config.AdminAccount{{Username: "admin", Password: "secret"}},
		Secret: []byte("csrf-test-secret"),
	}
	h := srv.Handler()
	seed := httptest.NewRequest(http.MethodGet, "http://cp.example.com:8091/", nil)
	cookieVal, err := srv.startSession(seed, "admin", appdb.EntryPassword, appdb.RoleAdmin, "")
	if err != nil {
		t.Fatalf("startSession: %v", err)
	}
	cookie := &http.Cookie{Name: sessionCookieName, Value: cookieVal}

	post := func(origin, auth string, withCookie bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "http://cp.example.com:8091/api/exports", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		if withCookie {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	if rec := post("http://evil.example", "", true); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site cookie POST = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	if rec := post("http://cp.example.com:8091", "", true); rec.Code == http.StatusForbidden {
		t.Fatalf("same-origin cookie POST was rejected: %s", rec.Body.String())
	}
	if rec := post("", "", true); rec.Code == http.StatusForbidden {
		t.Fatalf("cookie POST without Origin was rejected: %s", rec.Body.String())
	}
	if rec := post("http://evil.example", "test-token", false); rec.Code == http.StatusForbidden {
		t.Fatalf("Bearer POST must not be subject to CSRF check: %s", rec.Body.String())
	}

	get := httptest.NewRequest(http.MethodGet, "http://cp.example.com:8091/api/access", nil)
	get.Header.Set("Origin", "http://evil.example")
	get.AddCookie(cookie)
	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, get)
	if getRec.Code != http.StatusOK {
		t.Fatalf("cross-site cookie GET = %d, want 200", getRec.Code)
	}
}

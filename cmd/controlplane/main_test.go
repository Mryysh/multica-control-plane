package main

import (
	"testing"

	"github.com/mryysh/multica-control-plane/internal/config"
)

func TestPublicURL(t *testing.T) {
	cases := map[string]string{
		":8091":          "http://localhost:8091",
		"0.0.0.0:8091":   "http://localhost:8091",
		"127.0.0.1:8091": "http://127.0.0.1:8091",
	}
	for in, want := range cases {
		if got := publicURL(in); got != want {
			t.Fatalf("publicURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAuthSummary(t *testing.T) {
	got := authSummary(config.Config{})
	if got != "未开启，打开即可进入" {
		t.Fatalf("authSummary empty = %q", got)
	}
}

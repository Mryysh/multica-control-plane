package i18n

import (
	"context"
	"testing"
)

func TestFromAcceptLanguage(t *testing.T) {
	cases := []struct {
		header string
		want   Lang
	}{
		{"", ZhCN},
		{"zh-CN,zh;q=0.9,en;q=0.8", ZhCN},
		{"zh-TW", ZhCN},
		{"en-US,en;q=0.9", En},
		{"EN-gb", En},
		{"fr-FR, en;q=0.5", En},
		{"fr-FR", ZhCN},
	}
	for _, tc := range cases {
		if got := FromAcceptLanguage(tc.header); got != tc.want {
			t.Errorf("FromAcceptLanguage(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}
}

func TestContextLang(t *testing.T) {
	if got := FromContext(context.Background()); got != ZhCN {
		t.Fatalf("default context lang = %q, want %q", got, ZhCN)
	}
	if got := FromContext(WithLang(context.Background(), En)); got != En {
		t.Fatalf("en context lang = %q, want %q", got, En)
	}
	ctx := WithLang(context.Background(), En)
	if got := FromContext(WithLang(ctx, ZhCN)); got != ZhCN {
		t.Fatalf("override context lang = %q, want %q", got, ZhCN)
	}
}

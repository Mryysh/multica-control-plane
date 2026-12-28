package i18n

import (
	"context"
	"strings"
)

// Lang 是界面请求语言。源语言为简体中文；当前只支持简体中文与英文。
type Lang string

const (
	ZhCN Lang = "zh-CN"
	En   Lang = "en"
)

type langKey struct{}

func WithLang(ctx context.Context, lang Lang) context.Context {
	return context.WithValue(ctx, langKey{}, lang)
}

func FromContext(ctx context.Context) Lang {
	if ctx != nil {
		if lang, ok := ctx.Value(langKey{}).(Lang); ok && lang == En {
			return En
		}
	}
	return ZhCN
}

// FromAcceptLanguage 解析浏览器/客户端传来的 Accept-Language；默认中文。
func FromAcceptLanguage(header string) Lang {
	for _, part := range strings.Split(header, ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		switch {
		case tag == "en" || strings.HasPrefix(tag, "en-"):
			return En
		case tag == "zh" || strings.HasPrefix(tag, "zh-"):
			return ZhCN
		}
	}
	return ZhCN
}

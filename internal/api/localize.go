package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/mryysh/multica-control-plane/internal/i18n"
)

// localizingWriter 缓存 /api/* 的 JSON 响应，在英文请求下翻译服务端生成的文案。
// 翻译发生在响应边界：进程内缓存仍保存中文原始数据，不会因语言切换串语种。
type localizingWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	body        bytes.Buffer
	demo        bool
}

func (w *localizingWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
}

func (w *localizingWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.status = http.StatusOK
		w.wroteHeader = true
	}
	return w.body.Write(p)
}

func (w *localizingWriter) finish() {
	status := w.status
	if status == 0 {
		status = http.StatusOK
	}
	body := w.body.Bytes()
	if strings.HasPrefix(strings.ToLower(w.Header().Get("Content-Type")), "application/json") && len(body) > 0 {
		if out, ok := translateJSONBody(body, w.demo); ok {
			body = out
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		}
	}
	w.ResponseWriter.WriteHeader(status)
	if len(body) > 0 {
		_, _ = w.ResponseWriter.Write(body)
	}
}

// withLocalization 把请求语言放进 context，并在英文请求下本地化 API JSON 文案。
func (s *Server) withLocalization(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang := i18n.FromAcceptLanguage(r.Header.Get("Accept-Language"))
		r = r.WithContext(i18n.WithLang(r.Context(), lang))
		if lang != i18n.En || !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		lw := &localizingWriter{ResponseWriter: w, demo: s.Demo}
		next.ServeHTTP(lw, r)
		lw.finish()
	})
}

func translateJSONBody(raw []byte, demo bool) ([]byte, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	v = translateJSONValue(v, demo)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, false
	}
	out = append(out, '\n')
	return out, true
}

func translateJSONValue(v any, demo bool) any {
	switch x := v.(type) {
	case string:
		return translateResponseString(x, demo)
	case []any:
		for i := range x {
			x[i] = translateJSONValue(x[i], demo)
		}
		return x
	case map[string]any:
		for k, val := range x {
			x[k] = translateJSONValue(val, demo)
		}
		return x
	default:
		return v
	}
}

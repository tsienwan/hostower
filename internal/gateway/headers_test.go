package gateway

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// 跨窗口头只对给别的应用开启 Hermes 接口服务的那一页放开，别的页面（包括它的子路径、接口）照旧切断 opener。
func TestHeadersOpenerPolicy(t *testing.T) {
	s := &Server{}
	h := s.headers(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for path, want := range map[string]string{
		"/":                  "same-origin",
		"/apps":              "same-origin",
		"/link/hermes":       "unsafe-none",
		"/link/hermes/x":     "same-origin",
		"/link/hermesx":      "same-origin",
		"/api/v1/appsecrets": "same-origin",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if got := rec.Header().Get("Cross-Origin-Opener-Policy"); got != want {
			t.Errorf("%s：Cross-Origin-Opener-Policy = %q，应该是 %q", path, got, want)
		}
		if rec.Header().Get("X-Frame-Options") != "DENY" || rec.Header().Get("Content-Security-Policy") == "" {
			t.Errorf("%s：别的安全头不能少", path)
		}
	}
}

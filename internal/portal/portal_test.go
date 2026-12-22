package portal

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestPortal(t *testing.T) {
	var got *http.Request
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(r.Context())
		w.Write([]byte("authelia " + r.URL.Path))
	}))
	defer up.Close()
	files := fstest.MapFS{
		"portal.html":        {Data: []byte("<!doctype html>portal")},
		"assets/app-1.js":    {Data: []byte("js")},
		"assets/app-1.js.br": {Data: []byte("BR-JS")},
		"index.html":         {Data: []byte("panel")},
		"assets/secret-dir":  {Mode: 0o755 | 1<<31},
	}
	cfgPath := filepath.Join(t.TempDir(), "portal.json")
	s, err := New(up.URL, files, cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path string, hdr map[string]string) (*http.Response, string) {
		req := httptest.NewRequest(method, path, nil)
		req.RemoteAddr = "192.0.2.7:5555"
		for k, v := range hdr {
			if k == "Host" {
				req.Host = v
				continue
			}
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		b, _ := io.ReadAll(w.Result().Body)
		return w.Result(), string(b)
	}

	// 没有设置文件：全部原样转给 Authelia，用它自带的界面。
	if _, body := do("GET", "/", nil); body != "authelia /" {
		t.Fatalf("没启用时应该转给 Authelia：%q", body)
	}

	os.WriteFile(cfgPath, []byte(`{"enabled":true,"brand":"example.com","passkey":true}`), 0o644)
	s.cfgAt = s.cfgAt.AddDate(-1, 0, 0)
	for _, p := range []string{"/", "/2fa/one-time-password", "/settings", "/settings/two-factor-authentication", "/logout", "/consent/openid/decision", "/revoke/one-time-code", "/authenticated"} {
		res, body := do("GET", p+"?rd=https%3A%2F%2Fxui.example.com%2F", nil)
		if body != "<!doctype html>portal" || !strings.Contains(res.Header.Get("Content-Security-Policy"), "script-src 'self'") {
			t.Errorf("%s 应该返回登录界面：%q", p, body)
		}
	}
	if res, body := do("GET", "/assets/app-1.js", nil); body != "js" || !strings.Contains(res.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("静态文件：%q %v", body, res.Header)
	}
	if res, body := do("GET", "/assets/app-1.js", map[string]string{"Accept-Encoding": "gzip, br"}); body != "BR-JS" || res.Header.Get("Content-Encoding") != "br" || res.Header.Get("Content-Security-Policy") == "" {
		t.Errorf("静态文件应该发压缩好的那一份：%q %v", body, res.Header)
	}
	if _, body := do("GET", "/hostower-portal.json", nil); !strings.Contains(body, `"brand":"example.com"`) || !strings.Contains(body, `"passkey":true`) {
		t.Errorf("设置：%q", body)
	}
	for _, p := range []string{"/assets/../index.html", "/assets/nope.js", "/index.html"} {
		if _, body := do("GET", p, nil); body == "panel" {
			t.Errorf("%s 不该返回面板的页面", p)
		}
	}
	// 接口、OIDC、别的路径和非 GET 请求都转给 Authelia，并保留前面反向代理带来的转发头。
	for _, p := range []string{"/api/state", "/api/oidc/authorization", "/.well-known/openid-configuration", "/jwks.json", "/static/x.js", "/settingsx"} {
		if _, body := do("GET", p, nil); body != "authelia "+p {
			t.Errorf("%s 应该转给 Authelia：%q", p, body)
		}
	}
	if _, body := do("POST", "/", nil); body != "authelia /" {
		t.Errorf("POST 应该转给 Authelia：%q", body)
	}
	do("GET", "/api/authz/forward-auth", map[string]string{
		"X-Forwarded-Proto": "https", "X-Forwarded-Host": "xui.example.com", "X-Forwarded-Uri": "/panel",
		"X-Forwarded-Method": "GET", "X-Forwarded-For": "203.0.113.9", "Host": "auth.example.com",
	})
	if got == nil || got.Header.Get("X-Forwarded-Proto") != "https" || got.Header.Get("X-Forwarded-Host") != "xui.example.com" ||
		got.Header.Get("X-Forwarded-Uri") != "/panel" || got.Header.Get("X-Forwarded-For") != "203.0.113.9, 192.0.2.7" || got.Host != "auth.example.com" {
		t.Errorf("转发头没保留：%+v host=%s", got.Header, got.Host)
	}

	// 关掉以后又回到 Authelia 自带的界面。
	os.WriteFile(cfgPath, []byte(`{"enabled":false}`), 0o644)
	s.cfgAt = s.cfgAt.AddDate(-1, 0, 0)
	if _, body := do("GET", "/", nil); body != "authelia /" {
		t.Errorf("关掉后应该转给 Authelia：%q", body)
	}
	if _, err := New("ftp://x", files, cfgPath); err == nil {
		t.Error("上游地址要是 http(s)")
	}
}

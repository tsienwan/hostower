package gateway

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// gzServer 起一个真的 HTTP 服务（压缩、断开连接、先送出响应这些，假的 ResponseWriter 试不出来），返回发请求的函数。
func gzServer(t *testing.T, h http.Handler) func(method, path, accept, body string, set ...string) *http.Response {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := &http.Client{Transport: &http.Transport{DisableCompression: true}, Timeout: 10 * time.Second}
	return func(method, path, accept, body string, set ...string) *http.Response {
		t.Helper()
		r, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if accept != "" {
			r.Header.Set("Accept-Encoding", accept)
		}
		for i := 0; i+1 < len(set); i += 2 {
			r.Header.Set(set[i], set[i+1])
		}
		res, err := c.Do(r)
		if err != nil {
			t.Fatal(method, path, err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}
}

func gzBody(t *testing.T, res *http.Response) string {
	t.Helper()
	var r io.Reader = res.Body
	if res.Header.Get("Content-Encoding") == "gzip" {
		z, err := gzip.NewReader(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		r = z
	}
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// 接口返回的大段 JSON 压缩后再发，解开和原来一字不差；小的、对方不要的、不是 JSON 的都原样发。
func TestGzipJSON(t *testing.T) {
	s := &Server{}
	big := map[string]any{"text": strings.Repeat("主机 web-1 一切正常。<b>", 400)}
	raw, _ := json.Marshal(big)
	want := string(raw) + "\n"
	mux := http.NewServeMux()
	add := func(p string, h http.HandlerFunc) { mux.Handle(p, s.guard(h, authNone, 1<<20)) }
	add("GET /big", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, big) })
	add("GET /bad", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 409, big) })
	add("GET /small", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, map[string]any{"ok": true}) })
	add("GET /secret", func(w http.ResponseWriter, _ *http.Request) { writeSecret(w, 200, big) })
	add("GET /none", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	add("GET /silent", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(202)
	})
	add("GET /pieces", func(w http.ResponseWriter, _ *http.Request) { // 分几次写、不先写状态码
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, want[:2000])
		io.WriteString(w, want[2000:2003])
		io.WriteString(w, want[2003:])
	})
	add("GET /file", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", "5000")
		io.WriteString(w, strings.Repeat("x", 5000))
	})
	add("GET /export", func(w http.ResponseWriter, _ *http.Request) { // 当文件下载的 JSON
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", "attachment")
		w.Header().Set("Content-Length", "5000")
		io.WriteString(w, strings.Repeat("x", 5000))
	})
	get := gzServer(t, mux)
	for _, x := range []struct {
		path, accept string
		status       int
		zipped       bool
		body         string
	}{
		{"/big", "gzip, deflate, br", 200, true, want},
		{"/bad", "gzip", 409, true, want},
		{"/pieces", "gzip", 200, true, want},
		{"/big", "", 200, false, want},
		{"/big", "br", 200, false, want},
		{"/big", "gzip;q=0, br", 200, false, want},
		{"/small", "gzip", 200, false, `{"ok":true}` + "\n"},
		{"/secret", "gzip", 200, false, want},
		{"/none", "gzip", 204, false, ""},
		{"/silent", "gzip", 202, false, ""},
		{"/file", "gzip", 200, false, strings.Repeat("x", 5000)},
		{"/export", "gzip", 200, false, strings.Repeat("x", 5000)},
	} {
		res := get("GET", x.path, x.accept, "")
		zipped := res.Header.Get("Content-Encoding") == "gzip"
		if res.StatusCode != x.status || zipped != x.zipped {
			t.Errorf("%s（%s）：%d，压缩 %v", x.path, x.accept, res.StatusCode, zipped)
		}
		if got := gzBody(t, res); got != x.body {
			t.Errorf("%s（%s）：内容不一样，%d 字节，应该是 %d", x.path, x.accept, len(got), len(x.body))
		}
		if x.zipped && (res.Header.Get("Vary") != "Accept-Encoding" || res.ContentLength >= int64(len(x.body))) {
			t.Errorf("%s：压缩以后的头不对：%v", x.path, res.Header)
		}
	}
}

// 请求体超过上限时照旧报错，并且断开连接，不去收剩下的。
func TestGzipKeepsBodyLimit(t *testing.T) {
	s := &Server{origins: map[string]bool{"https://hostower.example.com": true}}
	do := gzServer(t, s.guard(func(w http.ResponseWriter, r *http.Request) {
		var v map[string]any
		if readJSON(w, r, &v) {
			writeJSON(w, 200, v)
		}
	}, authNone, 1000))
	res := do("POST", "/", "gzip", `{"a":"`+strings.Repeat("x", 20<<10)+`"}`, "Origin", "https://hostower.example.com", "X-Hostower", "1")
	if body := gzBody(t, res); res.StatusCode != 400 || !strings.Contains(body, "请求格式错误") || !res.Close {
		t.Fatalf("%d %s，断开 %v", res.StatusCode, body, res.Close)
	}
}

// 重启接口要先把响应送出去再停服务：处理函数还没返回，浏览器就已经收到完整的响应头。大的、压缩过的也一样。
func TestGzipFlush(t *testing.T) {
	s := &Server{}
	for name, v := range map[string]any{"小的": map[string]any{"ok": true}, "大的": map[string]any{"text": strings.Repeat("一切正常。", 2000)}} {
		got := make(chan struct{})
		get := gzServer(t, s.guard(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, 202, v)
			f, ok := w.(http.Flusher)
			if !ok {
				t.Error("少了 Flush，重启接口的响应送不出去")
				return
			}
			f.Flush()
			select {
			case <-got:
			case <-time.After(5 * time.Second):
				t.Errorf("%s：响应没有先送出去", name)
			}
		}, authNone, 1000))
		res := get("GET", "/", "gzip", "")
		close(got)
		raw, _ := json.Marshal(v)
		if body := gzBody(t, res); res.StatusCode != 202 || body != string(raw)+"\n" {
			t.Errorf("%s：%d，%d 字节", name, res.StatusCode, len(body))
		}
	}
}

// 登录以后走真的接口：应用目录压缩，实时连接照常连上，刚签发的令牌、动态码密钥不压缩。
func TestGzipRealAPI(t *testing.T) {
	s := withHub(t, appSetup(t))
	do := gzServer(t, s.Handler())
	const site = "https://hostower.example.com"
	res := do("POST", "/api/v1/auth/dev", "gzip", `{"token":"`+s.Auth.SetupToken()+`"}`, "Origin", site, "X-Hostower", "1")
	if res.StatusCode != 200 || len(res.Cookies()) != 1 {
		t.Fatalf("登录不了：%d", res.StatusCode)
	}
	cookie := cookieName + "=" + res.Cookies()[0].Value
	plain, zipped := do("GET", "/api/v1/apps", "", "", "Cookie", cookie), do("GET", "/api/v1/apps", "gzip", "", "Cookie", cookie)
	if zipped.Header.Get("Content-Encoding") != "gzip" || plain.Header.Get("Content-Encoding") != "" {
		t.Fatalf("应用目录该压缩：%v", zipped.Header)
	}
	if a, b := gzBody(t, plain), gzBody(t, zipped); a != b || len(a) < 10000 {
		t.Fatalf("解开以后不一样：%d %d", len(a), len(b))
	}
	for _, x := range [][2]string{{"/api/v1/mcp/tokens", `{"name":"` + strings.Repeat("a", 40) + `","days":30}`}, {"/api/v1/metrics-token", "{}"}, {"/api/v1/auth/totp/begin", "{}"}} {
		res := do("POST", x[0], "gzip", x[1], "Origin", site, "X-Hostower", "1", "Cookie", cookie)
		if body := gzBody(t, res); res.Header.Get("Content-Encoding") != "" {
			t.Errorf("%s 不该压缩：%d %.80s", x[0], res.StatusCode, body)
		}
	}

	u := strings.Replace(res.Request.URL.String(), "/api/v1/auth/dev", "/api/v1/stream", 1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, u, &websocket.DialOptions{HTTPHeader: http.Header{"Cookie": {cookie}, "Accept-Encoding": {"gzip"}}})
	if err != nil {
		t.Fatal("实时连接连不上：", err)
	}
	c.CloseNow()
}

// 主机上的文件常常就是带着密码的配置，读出来的内容不压缩。
func TestGzipSkipsFileContent(t *testing.T) {
	s := appSetup(t)
	w := httptest.NewRecorder()
	g := &gzipJSON{ResponseWriter: w}
	s.readFile(g, asOwner(httptest.NewRequest("GET", "/api/v1/files/content?host=web-1&path=/etc/hostname", nil)))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "web-1") || !g.plain {
		t.Fatalf("%d %s，不压缩 %v", w.Code, w.Body, g.plain)
	}
}

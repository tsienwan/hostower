package searchrelay

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func token() string {
	var b [32]byte
	rand.Read(b[:])
	return "aleph_res_" + base64.RawURLEncoding.EncodeToString(b[:])
}

func entry(name, key string) string { return fmt.Sprintf("%s:%x", name, sha256.Sum256([]byte(key))) }

func TestGrantValidation(t *testing.T) {
	up, k1, k2 := token(), token(), token()
	valid := entry("video-1", k1)
	// 摘要不同但应用密钥引用的短指纹相同。
	collision := "other:" + strings.TrimPrefix(valid, "video-1:")[:16] + strings.Repeat("0", 48)
	for _, bad := range []string{
		valid + "," + collision,
		valid + ",", "," + valid, " " + valid, entry("-a", k1), entry("A", k1), entry("a_a", k1),
		entry(strings.Repeat("a", 32), k1), entry("a", up), entry("a", k1) + "," + entry("a", k2),
		valid + "," + entry("video-2", k1), "a:" + k1, "a:" + strings.Repeat("A", 64), valid[:len(valid)-1],
	} {
		if _, err := newRelay(up, bad); err != errConfig {
			t.Fatal("未拒绝错误的授权表")
		}
	}
	for _, bad := range []string{"", up + " ", " " + up, up[1:], up[:len(up)-1] + "=", strings.Repeat("a", 32)} {
		if _, err := newRelay(bad, valid); err != errConfig {
			t.Fatal("未拒绝错误的上游密钥")
		}
	}
	var raw []string
	for i := range 33 {
		raw = append(raw, entry(fmt.Sprintf("h-%d", i), token()))
	}
	if _, err := newRelay(up, strings.Join(raw[:32], ",")); err != nil {
		t.Fatal(err)
	}
	if _, err := newRelay(up, strings.Join(raw, ",")); err != errConfig {
		t.Fatal("超过授权上限")
	}
	if err := Run([]string{"-upstream", "http://example.com"}); err == nil {
		t.Fatal("不支持自定义上游")
	}
}

const listing = `{"jsonrpc":"2.0","id":1,"result":{"_meta":{"aleph":{"mode":"search","id":"0123456789abcdef","limit":10}},"tools":[{"name":"find_resources","annotations":{"readOnlyHint":true},"inputSchema":{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}}]}}`
const search = `{"jsonrpc":"2.0","method":"tools/call","id":"client-1","params":{"name":"find_resources","arguments":{"query":"Example"},"_meta":{"progressToken":3}}}`

// 只把测试实例的 HTTP 拨号器指向本机假服务，实际请求目标仍须使用固定回环地址。
func fixture(t *testing.T, raw string, serve http.HandlerFunc) *relay {
	t.Helper()
	r, err := newRelay(token(), raw)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(serve)
	t.Cleanup(ts.Close)
	t.Cleanup(r.client.CloseIdleConnections)
	r.client.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != "127.0.0.1:8661" {
			t.Error("访问了非固定上游")
			return nil, errConfig
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp", ts.Listener.Addr().String())
	}
	return r
}

func requestFor(key, body string) *http.Request {
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Authorization", "Bearer "+key)
	return req
}

func deliver(t *testing.T, r *relay, req *http.Request, want int) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("状态码 %d，预期 %d", w.Code, want)
	}
	if strings.Contains(w.Body.String(), "aleph_res_") || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" {
		t.Fatal("不应在响应中包含凭据或上游响应头")
	}
	return w
}

func TestRelayGrants(t *testing.T) {
	a, b := token(), token()
	raw := entry("one", a) + "," + entry("two", b)
	var r *relay
	r = fixture(t, raw, func(w http.ResponseWriter, q *http.Request) {
		if q.Method != "POST" || q.URL.Path != path || q.Host != "127.0.0.1:8661" || q.Header.Get("Authorization") != "Bearer "+r.token ||
			q.Header.Get("Cookie") != "" || q.Header.Get("X-Forwarded-For") != "" || q.Header.Get("Mcp-Session-Id") != "" {
			t.Error("上游请求没有隔离")
		}
		buf, _ := io.ReadAll(q.Body)
		if strings.Contains(string(buf), "client-1") || strings.Contains(string(buf), "progressToken") {
			t.Error("不应转发会话元数据")
		}
		w.Header().Set("Set-Cookie", "test=1")
		switch decode(buf)["method"] {
		case "tools/list":
			io.WriteString(w, listing)
		case "tools/call":
			io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"示例结果"}],"extra":"`+r.token+`"}}`)
		case "initialize":
			io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"capabilities":{"tools":{}},"protocolVersion":"2025-06-18","serverInfo":{"name":"aleph-resources","version":"1"}}}`)
		case "ping":
			io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{}}`)
		case "notifications/initialized":
			w.WriteHeader(202)
		default:
			t.Error("请求方法不在白名单")
		}
	})
	var ids []string
	for _, k := range []string{a, b, a} {
		req := requestFor(k, probe)
		req.Header.Set("Cookie", "test=1")
		req.Header.Set("X-Forwarded-For", "192.0.2.1")
		req.Header.Set("Mcp-Session-Id", "one")
		w := deliver(t, r, req, 200)
		var out struct {
			Result struct {
				Meta struct {
					Aleph struct {
						ID, Mode string
						Limit    int
					}
				} `json:"_meta"`
				Tools []struct{ Name string }
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		g := out.Result.Meta.Aleph
		if g.Mode != "search" || g.Limit != 10 || !grantID.MatchString(g.ID) || g.ID == "0123456789abcdef" ||
			len(out.Result.Tools) != 1 || out.Result.Tools[0].Name != "find_resources" {
			t.Fatal("工具清单或授权编号错误")
		}
		ids = append(ids, g.ID)
	}
	if ids[0] == ids[1] || ids[2] != ids[0] {
		t.Fatal("授权编号重复或不稳定")
	}
	after, err := newRelay(token(), entry("one", token())+","+entry("two", b))
	if err != nil {
		t.Fatal(err)
	}
	if after.grants[1].id != ids[1] || after.grants[0].id == ids[0] {
		t.Fatal("换钥影响了其他授权")
	}
	deliver(t, after, requestFor(a, probe), 401)
	w := deliver(t, r, requestFor(b, search), 200)
	if !strings.Contains(w.Body.String(), "示例结果") || decode(w.Body.Bytes())["id"] != "client-1" {
		t.Fatal("搜索回复无效")
	}
	deliver(t, r, requestFor(a, strings.Replace(probe, "tools/list", "initialize", 1)), 200)
	deliver(t, r, requestFor(a, strings.Replace(probe, "tools/list", "ping", 1)), 200)
	deliver(t, r, requestFor(a, `{"jsonrpc":"2.0","method":"notifications/initialized"}`), 202)
}

func TestDeniedRequestsDoNotReachAdapter(t *testing.T) {
	k := token()
	r := fixture(t, entry("one", k), func(w http.ResponseWriter, q *http.Request) { t.Error("拒绝的请求到达上游") })
	for _, secret := range []string{token(), r.token, r.healthKey, "", k + " " + k} {
		deliver(t, r, requestFor(secret, probe), 401)
	}
	for _, uri := range []string{"/", "/healthz", path + "/", path + "?", path + "?key=hidden", "/%61gent-resources"} {
		req := requestFor(k, probe)
		req.RequestURI = uri
		deliver(t, r, req, 404)
	}
	for _, method := range []string{"GET", "PUT", "OPTIONS", "DELETE"} {
		req := requestFor(k, probe)
		req.Method = method
		deliver(t, r, req, 405)
	}
	for _, h := range []string{"Authorization", "Content-Type", "Origin", "Content-Encoding"} {
		req := requestFor(k, probe)
		req.Header.Add(h, "Bearer "+k)
		status := 400
		if h == "Authorization" {
			status = 401
		}
		deliver(t, r, req, status)
	}
	for _, body := range []string{"", probe + probe, "[" + probe + "]", strings.Replace(probe, `"id":1`, `"id":{} `, 1),
		strings.Replace(probe, `"method"`, `"method":"other","method"`, 1),
		strings.Replace(probe, `"method"`, `"Method":"other","method"`, 1),
		strings.Replace(probe, "tools/list", "resources/read", 1),
		strings.Replace(search, "find_resources", "save_resource", 1),
		strings.Replace(search, "find_resources", "list_downloads", 1),
		strings.Replace(search, `"name"`, `"n\u0061me":"save_resource","name"`, 1),
		strings.Replace(search, `"query"`, `"url":"q","query"`, 1),
		strings.Replace(search, "Example", "https://example.com", 1),
		strings.Replace(search, "Example", "magnet:?xt=", 1),
		strings.Replace(search, `"query"`, `"query":"a","query"`, 1),
		strings.Replace(search, `"query"`, `"QUERY"`, 1),
		strings.Repeat("[", 25) + strings.Repeat("]", 25),
	} {
		deliver(t, r, requestFor(k, body), 400)
	}
	deliver(t, r, requestFor(k, strings.Repeat(" ", maxRequest+1)), 413)
	for range cap(r.busy) {
		r.busy <- struct{}{}
	}
	deliver(t, r, requestFor(k, probe), 429)
}

func TestRejectUnsafeAdapter(t *testing.T) {
	k := token()
	for _, data := range []string{
		strings.Replace(listing, "search", "auto", 1),
		strings.Replace(listing, "true", "false", 1),
		strings.Replace(listing, "find_resources", "save_resource", 1),
		strings.Replace(listing, `"tools":[`, `"tools":[{"name":"save_resource"},`, 1),
		strings.Replace(listing, `"result":{`, `"result":{"nextCursor":"extra",`, 1),
		strings.Replace(listing, `"id":1`, `"id":2`, 1),
		strings.Replace(listing, `"limit":10`, `"limit":11`, 1),
		strings.Replace(listing, `"mode":`, `"mode":"auto","mode":`, 1),
		listing + strings.Repeat(" ", maxResponse),
	} {
		r := fixture(t, entry("one", k), func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, data) })
		deliver(t, r, requestFor(k, probe), 502)
	}
	for _, text := range []string{token(), "magnet:?xt=test", "http://example.com/private"} {
		r := fixture(t, entry("one", k), func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"`+text+`"}]}}`)
		})
		w := deliver(t, r, requestFor(k, search), 200)
		result := decode(w.Body.Bytes())["result"].(object)
		if result["isError"] != true || strings.Contains(w.Body.String(), text) || !strings.Contains(w.Body.String(), "已隐藏") {
			t.Fatal("敏感内容应被安全的工具错误替代")
		}
	}
	var calls atomic.Int32
	r := fixture(t, entry("one", k), func(w http.ResponseWriter, req *http.Request) {
		calls.Add(1)
		http.Redirect(w, req, path, 307)
	})
	deliver(t, r, requestFor(k, probe), 502)
	if calls.Load() != 1 {
		t.Fatal("跟随了上游跳转")
	}
}

func TestReadinessWithoutGrants(t *testing.T) {
	var ready atomic.Bool
	r := fixture(t, "", func(w http.ResponseWriter, _ *http.Request) {
		if !ready.Swap(true) {
			w.WriteHeader(503)
			return
		}
		io.WriteString(w, listing)
	})
	loopback(t, r)
	deliver(t, r, requestFor(r.healthKey, probe), 401)
	internal := requestFor(r.healthKey, search)
	internal.RemoteAddr = "127.0.0.1:12345"
	deliver(t, r, internal, 400)
	if err := r.check(); err != nil {
		t.Fatal(err)
	}
}

func loopback(t *testing.T, r *relay) {
	t.Helper()
	localServer := httptest.NewServer(r)
	t.Cleanup(localServer.Close)
	tr := r.client.Transport.(*http.Transport)
	dial := tr.DialContext
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr == "127.0.0.1:8660" {
			return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", localServer.Listener.Addr().String())
		}
		return dial(ctx, network, addr)
	}
}

// 同时占满普通请求和上游传输连接，避免只测了信号量却在连接池中继续排队。
func TestReadinessWhileBusy(t *testing.T) {
	k := token()
	searching, probing := make(chan struct{}, maxActive), make(chan struct{}, 2)
	finish, reply := make(chan struct{}), make(chan struct{})
	var unsafe atomic.Bool
	r := fixture(t, entry("reader", k), func(w http.ResponseWriter, q *http.Request) {
		data, _ := io.ReadAll(q.Body)
		switch decode(data)["method"] {
		case "tools/call":
			searching <- struct{}{}
			<-finish
			io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"示例结果"}]}}`)
		case "tools/list":
			if unsafe.Load() {
				io.WriteString(w, strings.Replace(listing, "find_resources", "save_resource", 1))
				return
			}
			probing <- struct{}{}
			<-reply
			io.WriteString(w, listing)
		default:
			t.Error("意外方法")
		}
	})
	loopback(t, r)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	// 失败时也释放假服务，避免测试清理过程等待连接。
	finishSearch := sync.OnceFunc(func() { close(finish) })
	replyProbe := sync.OnceFunc(func() { close(reply) })
	defer finishSearch()
	defer replyProbe()
	done := make(chan int, maxActive)
	for range maxActive {
		go func() {
			status, _ := r.post(ctx, local, k, []byte(search))
			done <- status
		}()
	}
	for range maxActive {
		select {
		case <-searching:
		case <-ctx.Done():
			t.Fatal("未能占满普通请求")
		}
	}
	// 同样来自回环，普通授权和伪造的探针不能绕过限制。
	if status, _ := r.post(ctx, local, k, []byte(probe)); status != 429 {
		t.Fatal("普通授权超额")
	}
	if status, _ := r.post(ctx, local, r.healthKey, []byte(search)); status != 400 {
		t.Fatal("探针不能查询资源")
	}
	deliver(t, r, requestFor(r.healthKey, probe), 401)
	checked := make(chan error, 2)
	for range 2 {
		go func() { checked <- r.check() }()
	}
	for range 2 {
		select {
		case <-probing:
		case <-time.After(2 * time.Second):
			t.Fatal("探针没有独立的上游连接")
		}
	}
	replyProbe()
	for range 2 {
		if err := <-checked; err != nil {
			t.Fatal(err)
		}
	}
	if len(r.busy) != maxActive {
		t.Fatal("探针不应释放普通名额")
	}
	unsafe.Store(true)
	if status, _ := r.post(ctx, local, r.healthKey, []byte(probe)); status != 502 {
		t.Fatal("不应为非只读服务报告健康")
	}
	finishSearch()
	for range maxActive {
		if status := <-done; status != 200 {
			t.Fatalf("在途搜索失败：%d", status)
		}
	}
}

func TestGrantSources(t *testing.T) {
	t.Setenv("ALEPH_SEARCH_TOKEN", token())
	t.Setenv("SEARCH_GRANTS_FILE", grantsPath)
	t.Setenv("SEARCH_GRANTS", "")
	if _, err := fromEnvironment(); err != errConfig {
		t.Fatal("不能同时提供文件和环境授权")
	}
	if err := os.Unsetenv("SEARCH_GRANTS"); err != nil {
		t.Fatal(err)
	}
	s, err := fromEnvironment()
	if err != nil || s.grantsFile != grantsPath {
		t.Fatal("未使用指定挂载点")
	}
	for _, path := range []string{"", "grants", "/run/other/grants", grantsPath + "/../grants"} {
		t.Setenv("SEARCH_GRANTS_FILE", path)
		if _, err := fromEnvironment(); err != errConfig {
			t.Fatal("不允许指定其他路径")
		}
	}
	if err := os.Unsetenv("SEARCH_GRANTS_FILE"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SEARCH_GRANTS", entry("default", token()))
	s, err = fromEnvironment()
	if err != nil || s.grantsFile != "" || len(s.grants) != 1 {
		t.Fatal("环境变量模式失效")
	}
}

func TestLiveGrants(t *testing.T) {
	a, b, c := token(), token(), token()
	r := fixture(t, "", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, listing) })
	dir := t.TempDir()
	r.grantsFile = filepath.Join(dir, "grants")
	set := func(raw string) {
		t.Helper()
		tmp := filepath.Join(dir, "next")
		if err := os.WriteFile(tmp, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, r.grantsFile); err != nil {
			t.Fatal(err)
		}
	}
	health := func(status int) {
		t.Helper()
		q := requestFor(r.healthKey, probe)
		q.RemoteAddr = "127.0.0.1:21000"
		deliver(t, r, q, status)
	}
	health(401)
	set(entry("first", a) + "," + entry("second", b) + "\n")
	health(204)
	deliver(t, r, requestFor(a, probe), 200)
	initial := deliver(t, r, requestFor(b, probe), 200).Body.String()
	set(entry("first", c) + "," + entry("second", b))
	deliver(t, r, requestFor(a, probe), 401)
	deliver(t, r, requestFor(c, probe), 200)
	if deliver(t, r, requestFor(b, probe), 200).Body.String() != initial {
		t.Fatal("未变更的授权受到影响")
	}
	for _, bad := range []string{entry("first", c) + "\n\n", entry("first", c) + "\r\n", entry("first", c) + "\n" + entry("other", b), entry("first", c) + ",broken", strings.Repeat("a", maxGrantsBytes+1)} {
		set(bad)
		health(401)
		deliver(t, r, requestFor(c, probe), 401)
	}
	var full []string
	for i := range 32 {
		full = append(full, entry(fmt.Sprintf("a%030d", i), token()))
	}
	set(strings.Join(full, ",") + "\n")
	health(204)
	for _, empty := range []string{"", "\n"} {
		set(empty)
		health(204)
		deliver(t, r, requestFor(c, probe), 401)
	}
	set(entry("first", a))
	if err := os.Remove(r.grantsFile); err != nil {
		t.Fatal(err)
	}
	deliver(t, r, requestFor(a, probe), 401)
	health(401)
	r.grantsFile = dir
	health(401)
}

package gateway

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/auth"
)

// 登录和验证身份的限制。

// webCall 从 ip 发一个本站页面的写请求，走完整的 Handler。
func webCall(s *Server, path, cookie, ip, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "https://hostower.example.com/api/v1"+path, strings.NewReader(body))
	r.RemoteAddr = net.JoinHostPort(ip, "1234")
	r.Header.Set("Origin", "https://hostower.example.com")
	r.Header.Set("X-Hostower", "1")
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: cookieName, Value: cookie})
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

// ownerSetup 建好所有者，返回服务和初始密码。
func ownerSetup(t *testing.T) (*Server, string) {
	t.Helper()
	s := withHub(t, appSetup(t))
	dir := t.TempDir()
	s.Auth.SetDataDir(dir)
	if _, err := s.Auth.EnsureOwner(""); err != nil {
		t.Fatal(err)
	}
	pw, err := os.ReadFile(filepath.Join(dir, auth.InitialPasswordFile))
	if err != nil {
		t.Fatal(err)
	}
	return s, strings.TrimSpace(string(pw))
}

// 从页面的接口走一遍：别人在登录页输错、把那个来源的次数用完，已登录的会话照样能验证身份，平时用的网段照样能登录。
func TestLoginAttackKeepsOwner(t *testing.T) {
	s, pw := ownerSetup(t)
	good, bad := `{"name":"admin","password":"`+pw+`"}`, `{"name":"admin","password":"wrong password!"}`
	w := webCall(s, "/auth/password/login", "", "192.0.2.5", good)
	if w.Code != 200 {
		t.Fatalf("登录不了：%d %s", w.Code, w.Body)
	}
	cookie := w.Result().Cookies()[0].Value
	for range 25 { // 用完这个来源每分钟的次数，也输错了 5 次以上
		w = webCall(s, "/auth/password/login", "", "203.0.113.9", bad)
	}
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("同一个来源一直试应该 429：%d %s", w.Code, w.Body)
	}
	if w := webCall(s, "/auth/password/login", "", "198.51.100.7", good); w.Code == 200 {
		t.Fatal("没登录过的网段这时候应该要等")
	}
	if w := webCall(s, "/auth/password/login", "", "192.0.2.77", good); w.Code != 200 {
		t.Errorf("登录过的网段应该照样能登录：%d %s", w.Code, w.Body)
	}
	if w := webCall(s, "/auth/verify/password", cookie, "192.0.2.5", `{"password":"`+pw+`"}`); w.Code != 200 {
		t.Errorf("已登录的会话应该照样能验证身份：%d %s", w.Code, w.Body)
	}
	// 分不出来源时（前面的代理没把真实地址带过来，大家看着都是同一个地址），登录页的次数用完了也不能连带挡住会话。
	if w := webCall(s, "/auth/verify/password", cookie, "203.0.113.9", `{"password":"`+pw+`"}`); w.Code != 200 {
		t.Errorf("会话按会话算次数，不和登录页的来源算在一起：%d %s", w.Code, w.Body)
	}
	for range 25 {
		w = webCall(s, "/auth/verify/password", cookie, "192.0.2.5", `{"password":"wrong password!"}`)
	}
	if w.Code != http.StatusTooManyRequests {
		t.Errorf("会话自己也有每分钟的上限：%d %s", w.Code, w.Body)
	}
}

// IPv6 一家就有一个 /64，按单个地址限速等于没限。
func TestLimitBySourceNet(t *testing.T) {
	s, _ := mcpSetup(t)
	s.limiter = newLimiter(3, time.Minute)
	open := s.limited(func(w http.ResponseWriter, r *http.Request) {})
	login := func(ip string) int {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = net.JoinHostPort(ip, "1234")
		w := httptest.NewRecorder()
		open(w, r)
		return w.Code
	}
	bearer := func(method, path string) func(ip string) int {
		return func(ip string) int {
			r := httptest.NewRequest(method, path, strings.NewReader("{}"))
			r.RemoteAddr = net.JoinHostPort(ip, "1234")
			r.Header.Set("Authorization", "Bearer nope")
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, r)
			return w.Code
		}
	}
	for name, call := range map[string]func(string) int{"登录": login, "MCP": bearer("POST", "/mcp"), "会话入口": bearer("GET", "/chatlink/v1/agents"), "指标": bearer("GET", "/metrics")} {
		for i := range 4 {
			if got := call(fmt.Sprintf("2001:db8:0:1::%x", i+1)); (got == 429) != (i == 3) {
				t.Errorf("%s：同一个 /64 的第 %d 个地址得到 %d", name, i+1, got)
			}
		}
		if got := call("2001:db8:0:2::1"); got == 429 {
			t.Errorf("%s：隔壁的 /64 不该受影响", name)
		}
		for i := range 4 { // IPv4 还是一个地址一份
			if got := call(fmt.Sprintf("192.0.2.%d", i+1)); got == 429 {
				t.Errorf("%s：IPv4 各算各的，第 %d 个地址得到 429", name, i+1)
			}
		}
	}
}

func TestSourceKey(t *testing.T) {
	for ip, want := range map[string]string{
		"192.0.2.9": "192.0.2.9", "::ffff:192.0.2.9": "192.0.2.9",
		"2001:db8:0:1::9": "2001:db8:0:1::/64", "2001:db8:0:1:ffff::9": "2001:db8:0:1::/64",
		"": "", "unknown": "unknown",
	} {
		if got := sourceKey(ip); got != want {
			t.Errorf("%q → %q，应该是 %q", ip, got, want)
		}
	}
}

// 限速表大了以后，过期的隔一阵才清一次，不在每个请求里把整张表过一遍。
func TestLimiterSweep(t *testing.T) {
	l := newLimiter(3, time.Minute)
	fill := func() {
		for i := range 10001 {
			l.hits[fmt.Sprint(i)] = &hit{n: 1, reset: time.Now().Add(-time.Second)}
		}
	}
	fill()
	if l.allow("a"); len(l.hits) != 1 {
		t.Fatalf("过期的应该清掉，还剩 %d", len(l.hits))
	}
	fill()
	if l.allow("b"); len(l.hits) < 10000 {
		t.Fatal("刚清过，不该马上又过一遍")
	}
	l.sweep = time.Now().Add(-time.Second)
	if l.allow("c"); len(l.hits) != 3 {
		t.Fatalf("到时间应该再清一次，还剩 %d", len(l.hits))
	}
}

func TestBusyIs429(t *testing.T) {
	w := httptest.NewRecorder()
	fail(w, auth.ErrBusy)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
}

// 反向代理把来源另起一行写时，对方自己带来的那一行不能当成来源，不然每次换一个就等于不限速。
func TestClientIPTwoLines(t *testing.T) {
	s := &Server{Options: Options{TrustProxy: true}}
	for _, c := range []struct {
		lines []string
		want  string
	}{
		{[]string{"203.0.113.9"}, "203.0.113.9"},
		{[]string{"198.51.100.1, 203.0.113.9"}, "203.0.113.9"},
		{[]string{"198.51.100.1", "203.0.113.9"}, "203.0.113.9"},
		{[]string{"198.51.100.1, 198.51.100.2", "203.0.113.9"}, "203.0.113.9"},
		{nil, "192.0.2.7"},
		{[]string{""}, "192.0.2.7"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = "192.0.2.7:4000"
		for _, l := range c.lines {
			r.Header.Add("X-Forwarded-For", l)
		}
		if got := s.clientIP(r); got != c.want {
			t.Errorf("%q：得到 %s，应该是 %s", c.lines, got, c.want)
		}
	}
}

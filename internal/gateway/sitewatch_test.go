package gateway

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/netcfg"
	"github.com/tsienwan/hostower/internal/notify"
)

func TestSiteTargets(t *testing.T) {
	got := siteTargets(netcfg.Status{Sites: []netcfg.Site{
		{Address: "app.example.com", TLS: "auto", Target: "127.0.0.1:3000", Down: true},
		{Address: "app.example.com", TLS: "auto"},     // 重复
		{Address: "192.0.2.10:8443", TLS: "internal"}, // IP
		{Address: "localhost", TLS: "http"},           // 不是域名
		{Address: "*.example.com", TLS: "custom"},     // 通配
		{Address: "x.example.com/../a", TLS: "auto"},  // 带路径
		{Address: "u:p@b.example.com", TLS: "auto"},   // 带账号
		{Address: "in.example.com:8443", TLS: "internal"},
		{Address: "plain.example.com:8080", TLS: "http"},
	}})
	want := []siteTarget{
		{Address: "app.example.com", URL: "https://app.example.com", Down: "127.0.0.1:3000"},
		{Address: "in.example.com:8443", URL: "https://in.example.com:8443", SelfTLS: true},
		{Address: "plain.example.com:8080", URL: "http://plain.example.com:8080"},
	}
	if len(got) != len(want) {
		t.Fatalf("得到 %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("第 %d 个：得到 %+v，应该是 %+v", i, got[i], want[i])
		}
	}
}

func TestProbeSite(t *testing.T) {
	var reqs []*http.Request
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqs = append(reqs, r)
		name, _, _ := strings.Cut(r.Host, ".")
		switch {
		case name == "gone":
			w.WriteHeader(502)
		case name == "login":
			w.WriteHeader(401)
		case name == "away":
			http.Redirect(w, r, "https://other.example.net/", 302)
		case name == "port":
			http.Redirect(w, r, "https://port.example.com:22/", 302)
		case name == "here" && r.URL.Path == "/":
			http.SetCookie(w, &http.Cookie{Name: "a", Value: "b"})
			http.Redirect(w, r, "/app", 302)
		case name == "here":
			w.WriteHeader(503)
		case name == "loop":
			http.Redirect(w, r, "/", 302)
		}
	})
	srv := httptest.NewTLSServer(h)
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	var dialed []string
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		dialed = append(dialed, addr)
		return (&net.Dialer{}).DialContext(ctx, network, u.Host)
	}
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	probe := func(host string, trusted, self bool) siteResult {
		reqs, dialed = nil, nil
		conf := &tls.Config{RootCAs: x509.NewCertPool()}
		if trusted {
			conf = &tls.Config{RootCAs: pool, ServerName: "example.com"}
		}
		return probeWith(context.Background(), siteTarget{Address: host, URL: "https://" + host, SelfTLS: self}, dial, conf)
	}
	for _, c := range []struct {
		host    string
		problem string
		code    int
		hops    int
	}{
		{"ok.example.com", "", 200, 1},
		{"login.example.com", "", 401, 1}, // 4xx 算正常
		{"gone.example.com", notify.SiteHTTP, 502, 1},
		{"away.example.com", "", 302, 1}, // 跳到别的域名：不跟
		{"port.example.com", "", 302, 1}, // 跳到别的端口：不跟
		{"here.example.com", notify.SiteHTTP, 503, 2},
		{"loop.example.com", "", 302, siteMaxHops},
	} {
		got := probe(c.host, true, false)
		if got.Problem != c.problem || got.Code != c.code || len(reqs) != c.hops || got.At == 0 {
			t.Errorf("%s：得到 %+v，请求了 %d 次", c.host, got, len(reqs))
		}
		for _, r := range reqs {
			if r.Method != "GET" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
				t.Errorf("%s：不该带凭据：%v", c.host, r.Header)
			}
		}
	}
	if got := probe("ok.example.com", false, false); got.Problem != notify.SiteCert || got.Error == "" || len(reqs) != 0 {
		t.Errorf("证书不受信任：%+v", got)
	}
	if got := probe("ok.example.com", false, true); got.Problem != "" || got.Code != 200 {
		t.Errorf("本来就是自签的不看证书：%+v", got)
	}
	srv.Close()
	if got := probe("ok.example.com", true, false); got.Problem != notify.SiteConnect || strings.Contains(got.Error, "Get ") {
		t.Errorf("连不上：%+v", got)
	}
}

// 真正用的拨号只连公网地址：指到本机、内网的域名不连，也不当成故障。
func TestProbeSitePrivate(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer srv.Close()
	if got := probeSite(context.Background(), siteTarget{Address: "a", URL: srv.URL}); got.Problem != sitePrivate || got.bad() || hit {
		t.Fatalf("连了本机地址：%+v", got)
	}
}

// 没有启用的渠道订阅时不检查。
func TestSiteWatchOn(t *testing.T) {
	s := withHub(t, appSetup(t))
	if s.siteWatchOn() {
		t.Fatal("没有通知渠道就不该检查")
	}
	c, err := s.Notify.Save(notify.Channel{Name: "Ops", Kind: "discord", Lang: "zh-CN", Enabled: true, Events: notify.DefaultEvents()}, notify.Secret{Webhook: "https://discord.com/api/webhooks/123456/abcdefghijklmnopqrstuvwxyz"})
	if err != nil {
		t.Fatal(err)
	}
	if !s.siteWatchOn() {
		t.Fatal("默认订阅了就要检查")
	}
	c.Enabled = false
	if _, err := s.Notify.Save(*c, notify.Secret{}); err != nil {
		t.Fatal(err)
	}
	if s.siteWatchOn() {
		t.Fatal("渠道停用以后不该检查")
	}
}

func TestSiteWatchOnce(t *testing.T) {
	s := withHub(t, appSetup(t))
	ctx := context.Background()
	st := func(addrs ...string) netcfg.Status {
		var out netcfg.Status
		for _, a := range addrs {
			out.Sites = append(out.Sites, netcfg.Site{Server: "caddy", Address: a, TLS: "auto"})
		}
		return out
	}
	now := time.Now()
	for _, h := range s.Kernel.Inventory().Hosts() {
		s.sites.remember(h.Name, st(), now)
	}
	s.sites.remember("web-1", st("a.example.com", "b.example.com"), now)
	bad := map[string]string{"a.example.com": notify.SiteConnect}
	var asked []string
	run := func() {
		asked = nil
		ch := make(chan string, 10)
		s.siteWatchOnce(ctx, func(inventory.Host) siteProbe {
			return func(_ context.Context, t siteTarget) siteResult {
				ch <- t.Address
				return siteResult{At: 1, Problem: bad[t.Address], MS: 5}
			}
		})
		close(ch)
		for a := range ch {
			asked = append(asked, a)
		}
	}
	run()
	v := s.siteChecks(ctx, "web-1")
	if len(asked) != 2 || v["a.example.com"].Problem != notify.SiteConnect || v["b.example.com"].Problem != "" || v["b.example.com"].At != 1 {
		t.Fatalf("结果不对：%v %+v", asked, v)
	}
	// 关掉一个：不再检查，结果也清掉；写了审计；没有批准权限的不能改；不认识的站点不收。
	body := `{"address":"a.example.com","on":false}`
	if w := as("operator", s.siteCheckSwitch, "PUT", body, "name", "web-1"); w.Code != 403 {
		t.Fatalf("操作员不能改：%d", w.Code)
	}
	if w := as("owner", s.siteCheckSwitch, "PUT", `{"address":"zzz.example.com","on":false}`, "name", "web-1"); w.Code != 404 {
		t.Fatalf("不认识的站点：%d", w.Code)
	}
	if w := as("owner", s.siteCheckSwitch, "PUT", body, "name", "web-1"); w.Code != 200 {
		t.Fatalf("关不掉：%d %s", w.Code, w.Body)
	}
	if a := lastAudit(t, s); !strings.Contains(a, "site.check") || !strings.Contains(a, "a.example.com") {
		t.Fatalf("没写审计：%s", a)
	}
	run()
	if v := s.siteChecks(ctx, "web-1"); len(asked) != 1 || !v["a.example.com"].Off || v["a.example.com"].At != 0 {
		t.Fatalf("关掉以后还在检查：%v %+v", asked, v)
	}
	if w := as("ops", s.siteCheckSwitch, "PUT", strings.Replace(body, "false", "true", 1), "name", "web-1"); w.Code != 200 {
		t.Fatalf("恢复不了：%d", w.Code)
	}
	run()
	if len(asked) != 2 {
		t.Fatalf("恢复以后要检查：%v", asked)
	}
	// 第二次打不开时会重新看一遍站点列表：模拟主机上其实没有这些站点，就当撤下了，不再检查。
	run()
	if got, _ := s.sites.targets("web-1"); len(got) != 0 {
		t.Fatalf("快要通知时要重新看一遍列表：%+v", got)
	}
}

// 两台主机的站点全都连不上：当成面板自己断网，不记结果。
func TestSiteWatchPanelOffline(t *testing.T) {
	s := withHub(t, appSetup(t))
	hosts := s.Kernel.Inventory().Hosts()
	if len(hosts) < 2 {
		t.Skip("测试清单里只有一台主机")
	}
	for i, h := range hosts {
		st := netcfg.Status{}
		if i < 2 {
			st.Sites = []netcfg.Site{{Address: "s.example.com", TLS: "auto"}}
		}
		s.sites.remember(h.Name, st, time.Now())
	}
	problem := notify.SiteConnect
	run := func() {
		s.siteWatchOnce(context.Background(), func(inventory.Host) siteProbe {
			return func(context.Context, siteTarget) siteResult { return siteResult{At: 1, Problem: problem} }
		})
	}
	run()
	if v := s.siteChecks(context.Background(), hosts[0].Name); v["s.example.com"].At != 0 {
		t.Fatalf("全都连不上时不该记结果：%+v", v)
	}
	problem = notify.SiteHTTP
	run()
	if v := s.siteChecks(context.Background(), hosts[0].Name); v["s.example.com"].At != 1 {
		t.Fatalf("有回应就照常记：%+v", v)
	}
}

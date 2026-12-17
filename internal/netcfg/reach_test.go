package netcfg

import (
	"strings"
	"testing"
)

func TestSiteDown(t *testing.T) {
	st := Parse(ubuntuOut, 0)
	if len(st.Sites) != 1 || !st.Sites[0].Down {
		t.Fatalf("3001 没有程序在听，站点应标成连不上：%+v", st.Sites)
	}
	up := Parse(strings.Replace(ubuntuOut, "== docker", "LISTEN 0 4096 127.0.0.1:3001 0.0.0.0:*\n== docker", 1), 0)
	if up.Sites[0].Down {
		t.Errorf("3001 在听，不该标成连不上")
	}
	// 只听隧道地址：转发到 127.0.0.1 连不上。
	wg := Parse(strings.Replace(ubuntuOut, "== docker", "LISTEN 0 4096 192.0.2.7:3001 0.0.0.0:*\n== docker", 1), 0)
	if !wg.Sites[0].Down {
		t.Errorf("服务只听 192.0.2.7 时，转发到 127.0.0.1 应连不上")
	}
	// 看不到监听情况时什么也不标。
	blind := Parse(strings.NewReplacer("LISTEN 0      4096   0.0.0.0:2222      0.0.0.0:*\n", "", "LISTEN 0      4096   127.0.0.1:9443    0.0.0.0:*\n", "",
		"LISTEN 0      4096   [::]:443          [::]:*\n", "", "LISTEN 0      4096   *:8443            *:*\n", "").Replace(ubuntuOut), 0)
	if blind.Sites[0].Down {
		t.Errorf("ss 没有输出时不该标")
	}
}

func TestUnreachable(t *testing.T) {
	st := Parse(ubuntuOut, 0)
	cases := []struct {
		bind string
		port int
		n    int
	}{
		{"127.0.0.1", 3001, 0},
		{"0.0.0.0", 3001, 0},
		{"192.0.2.7", 3001, 1}, // 改成只听隧道地址
		{"127.0.0.1", 3002, 1}, // 换了端口
	}
	for _, c := range cases {
		if got := st.Unreachable(3001, c.bind, c.port); len(got) != c.n {
			t.Errorf("改成 %s:%d：应有 %d 个站点连不上，得到 %+v", c.bind, c.port, c.n, got)
		}
	}
	if got := st.Unreachable(4000, "192.0.2.7", 4000); len(got) != 0 {
		t.Errorf("别的端口不相干：%+v", got)
	}
}

func TestRetarget(t *testing.T) {
	st := Parse(ubuntuOut, 0)
	cmd, s, err := RetargetCommand(st, "kuma.example.com", "192.0.2.7", 3001)
	if err != nil {
		t.Fatal(err)
	}
	if s.Target != "192.0.2.7:3001" || !strings.Contains(cmd, "reverse_proxy 192.0.2.7:3001") {
		t.Errorf("应改成转发到隧道地址：%+v\n%s", s, cmd)
	}
	if _, _, err := RetargetCommand(st, "nope.example.com", "192.0.2.7", 3001); err == nil {
		t.Errorf("没有的站点应报错")
	}
	custom := Parse(strings.Replace(ubuntuOut, "127.0.0.1:3001", "127.0.0.1:3001 kind=proxy tls=custom", 1), 0)
	if _, _, err := RetargetCommand(custom, "kuma.example.com", "192.0.2.7", 3001); err == nil {
		t.Errorf("用已有证书的站点还原不出来，应报错")
	}
}

func TestFirewallNeed(t *testing.T) {
	st := Parse(ubuntuOut, 0) // ufw 放行了 22/tcp 和 443
	need := st.FirewallNeed(Site{Server: "caddy", Address: "app.example.com", Kind: "proxy", TLS: "auto"})
	if len(need) != 1 || need[0].Port != 80 {
		t.Fatalf("443 已放行，只差 80：%+v", need)
	}
	if n := st.FirewallNeed(Site{Server: "caddy", Address: "app.example.com:8443", Kind: "proxy", TLS: "auto"}); len(n) != 1 || n[0].Port != 8443 {
		t.Errorf("非 443 端口只要那个端口：%+v", n)
	}
	if n := st.FirewallNeed(Site{Server: "caddy", Address: "app.example.com", Public: "app.example.com", TLS: "auto"}); n != nil {
		t.Errorf("经 nginx 分流的站点不用放行：%+v", n)
	}
	st.Firewall.Rules = []string{"80,443/tcp"}
	if n := st.FirewallNeed(Site{Server: "caddy", Address: "app.example.com", Kind: "proxy", TLS: "auto"}); len(n) != 0 {
		t.Errorf("80,443/tcp 应算放行：%+v", n)
	}
	st.Firewall.Rules = []string{"8000:9000/tcp"}
	if !st.portOpen(8443) || st.portOpen(443) {
		t.Errorf("端口范围判断不对")
	}
	off := Parse(strings.Replace(ubuntuOut, "Status: active", "Status: inactive", 1), 0)
	if n := off.FirewallNeed(Site{Server: "caddy", Address: "app.example.com", TLS: "auto"}); len(n) != 0 {
		t.Errorf("防火墙没开时不用放行：%+v", n)
	}
	cmd, _, err := SiteAddCommand(st, SiteRequest{Address: "app.example.com", Kind: "proxy", Port: 3001, TLS: "auto", OpenFirewall: true})
	if err != nil {
		t.Fatal(err)
	}
	if i, j := strings.Index(cmd, "ufw allow 80/tcp"), strings.Index(cmd, "/etc/caddy/sites.d/"); i < 0 || j < 0 || i > j {
		t.Errorf("应先放行 80、443 再写站点：\n%s", cmd)
	}
}

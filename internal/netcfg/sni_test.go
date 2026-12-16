package netcfg

import (
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// sniOut：443 由 nginx 的 stream 按域名分流，列出来的域名转给本机 Caddy 的 8443，其余转给别的程序。
const sniOut = `== sni
-- /etc/nginx/stream.d/edge.conf
1:map $ssl_preread_server_name $edge_backend {
2:    hostnames;
3:    panel.example.com   127.0.0.1:8443;
4:    files.example.com   127.0.0.1:8443;
5:    default             127.0.0.1:4443;
6:}
7:
8:server {
9:    listen 443;
10:    listen [::]:443;
11:    proxy_pass $edge_backend;
12:    ssl_preread on;
13:    proxy_protocol on;
14:}
== listen
LISTEN 0 511 0.0.0.0:443 0.0.0.0:* users:(("nginx",pid=10,fd=6))
LISTEN 0 4096 *:8443 *:* users:(("caddy",pid=20,fd=7))
`

func sniStatus(t *testing.T) Status {
	t.Helper()
	out := strings.Replace(ubuntuOut, "== listen\n", sniOut, 1)
	st := Parse(out, 22)
	st.Caddy.Installed, st.Caddy.Active = true, true
	st.Sites = append(st.Sites, Site{Server: "caddy", Address: "panel.example.com:8443", Kind: "proxy", Target: "127.0.0.1:8080", TLS: "auto"})
	st.summarizeSNI()
	return st
}

func TestSNIParse(t *testing.T) {
	st := sniStatus(t)
	if len(st.SNI) != 1 {
		t.Fatalf("应认出一张分流表：%+v", st.SNI)
	}
	m := st.SNI[0]
	if m.File != "/etc/nginx/stream.d/edge.conf" || m.Var != "edge_backend" || m.Default != "127.0.0.1:4443" || len(m.Entries) != 2 || m.after != 4 {
		t.Errorf("分流表解析不对：%+v", m)
	}
	if len(m.Ports) != 1 || m.Ports[0] != 443 {
		t.Errorf("应认出分流监听 443：%v", m.Ports)
	}
	r := st.SNIRoute
	if r == nil || r.Port != 443 || r.Caddy != 8443 || len(r.Names) != 2 {
		t.Fatalf("应认出 443 分流给 Caddy 的 8443：%+v", r)
	}
	if st.Sites[len(st.Sites)-1].Public != "panel.example.com" {
		t.Errorf("经分流对外的站点应带上对外地址：%+v", st.Sites)
	}
	// 没有转给 Caddy 的分流表不算。
	plain := Parse(strings.Replace(ubuntuOut, "== listen\n", strings.ReplaceAll(sniOut, "127.0.0.1:8443", "127.0.0.1:9000"), 1), 22)
	if plain.SNIRoute != nil {
		t.Errorf("分流表里没有转给 Caddy 的域名时不该给出这条路：%+v", plain.SNIRoute)
	}
}

func TestSNISiteAdd(t *testing.T) {
	e := risk.New()
	st := sniStatus(t)
	// 不勾“经分流”时照旧拒绝 443。
	if _, _, err := SiteAddCommand(st, SiteRequest{Address: "app.example.com", Port: 9120}); err == nil || !strings.Contains(err.Error(), "443 端口已经被 nginx 占用") {
		t.Errorf("443 被 nginx 占着时应拒绝，得到 %v", err)
	}
	cmd, site, err := SiteAddCommand(st, SiteRequest{Address: "App.example.com", Port: 9120, Upstream: "web-2", ViaSNI: true})
	if err != nil {
		t.Fatal(err)
	}
	if site.Address != "app.example.com:8443" || site.Public != "app.example.com" || site.Server != "caddy" {
		t.Errorf("站点应放在 Caddy 的 8443 上：%+v", site)
	}
	for _, s := range []string{
		"sed -n 4p /etc/nginx/stream.d/edge.conf; fi | grep -qxF -- '    files.example.com   127.0.0.1:8443;'",
		"cp -p /etc/nginx/stream.d/edge.conf /etc/nginx/stream.d/edge.conf.hostower-prev",
		`sed -i '4a\    app.example.com  127.0.0.1:8443;  # hostower' /etc/nginx/stream.d/edge.conf`,
		"nginx -t", "systemctl reload nginx",
		"mv -f /etc/nginx/stream.d/edge.conf.hostower-prev /etc/nginx/stream.d/edge.conf",
		"app.example.com_8443.caddy.rejected",
	} {
		if !strings.Contains(cmd, s) {
			t.Errorf("命令里缺少 %q：\n%s", s, cmd)
		}
	}
	if strings.Index(cmd, "edge.conf.hostower-prev") < strings.Index(cmd, "caddy validate") {
		t.Error("先加好 Caddy 站点，再改分流表")
	}
	if got := e.Classify(cmd).Level; got != risk.L1 {
		t.Errorf("经分流添加站点应是 L1，得到 %s：%+v", got, e.Classify(cmd).Findings)
	}
	// 主人已经写了这个域名、转给同一个端口：不再加行。
	cmd, _, err = SiteAddCommand(st, SiteRequest{Address: "files.example.com", Port: 9120, ViaSNI: true})
	if err != nil || strings.Contains(cmd, "hostower-prev") {
		t.Errorf("表里已有的域名不该再加一行：%v\n%s", err, cmd)
	}
	// 表里的域名转去别处：拒绝，不去改主人写的行。
	st.SNI[0].Entries = append(st.SNI[0].Entries, SNIEntry{Name: "vpn.example.com", Target: "127.0.0.1:4443"})
	if _, _, err := SiteAddCommand(st, SiteRequest{Address: "vpn.example.com", Port: 9120, ViaSNI: true}); err == nil || !strings.Contains(err.Error(), "先在那里改掉它") {
		t.Errorf("域名已经转去别处时应拒绝：%v", err)
	}
	for _, bad := range []SiteRequest{
		{Address: "app.example.com:9443", Port: 1, ViaSNI: true},
		{Address: "app.example.com", Port: 1, TLS: "http", ViaSNI: true},
		{Address: "app.example.com", Port: 1, Server: "nginx", ViaSNI: true},
	} {
		if _, _, err := SiteAddCommand(st, bad); err == nil {
			t.Errorf("应拒绝 %+v", bad)
		}
	}
	// 没有分流表的主机不能勾这一项。
	if _, _, err := SiteAddCommand(Parse(ubuntuOut, 22), SiteRequest{Address: "app.example.com", Port: 1, ViaSNI: true}); err == nil {
		t.Error("没有分流表时应拒绝")
	}
}

func TestSNISiteRemove(t *testing.T) {
	e := risk.New()
	st := sniStatus(t)
	st.SNI[0].Entries = append(st.SNI[0].Entries, SNIEntry{Name: "app.example.com", Target: "127.0.0.1:8443", Ours: true})
	st.Sites = append(st.Sites, Site{Server: "caddy", Address: "app.example.com:8443", Kind: "proxy", Target: "127.0.0.1:9120", TLS: "auto"})
	st.summarizeSNI()
	cmd, err := SiteRemoveCommand(st, "app.example.com:8443")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cmd, `sed -i '/^[[:space:]]*app\.example\.com[[:space:]].*# hostower[[:space:]]*$/d' /etc/nginx/stream.d/edge.conf`) {
		t.Errorf("撤下站点应删掉 Hostower 加的那一行：\n%s", cmd)
	}
	if got := e.Classify(cmd).Level; got != risk.L1 {
		t.Errorf("撤下站点应是 L1，得到 %s：%+v", got, e.Classify(cmd).Findings)
	}
	// 主人自己写的行不动。
	cmd, err = SiteRemoveCommand(st, "panel.example.com:8443")
	if err != nil || strings.Contains(cmd, "edge.conf") {
		t.Errorf("主人写的分流行不该删：%v\n%s", err, cmd)
	}
}

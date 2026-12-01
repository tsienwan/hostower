package netcfg

import (
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 站点的“需要登录”：Caddy 用 forward_auth、Nginx 用 auth_request；不用登录的路径单独放行；
// 客户端自己带的用户信息头一律去掉；只能用在 HTTPS 的域名上。
func TestSiteAuth(t *testing.T) {
	st := Status{Root: true}
	st.Caddy.Installed, st.Caddy.Active, st.Caddy.Imported = true, true, true
	st.Nginx.Installed, st.Nginx.Active = true, true
	e := risk.New()

	req := SiteRequest{Server: "caddy", Address: "xui.example.com", Kind: "proxy", Port: 2053, KeepHTTP: true,
		Auth: true, AuthUpstream: "192.0.2.20", AuthPort: 9091, Bypass: []string{"/sub/", " /json ", "/sub/"}}
	cmd, site, err := SiteAddCommand(st, req)
	if err != nil {
		t.Fatal(err)
	}
	if site.Auth != "192.0.2.20:9091" || strings.Join(site.Bypass, ",") != "/sub/,/json" || site.KeepHTTP {
		t.Fatalf("站点不对：%+v", site)
	}
	for _, want := range []string{
		"@hostower_auth not path /sub/* /json /json/*",
		"\troute {\n\t\trequest_header -Remote-User\n",
		"forward_auth @hostower_auth 192.0.2.20:9091 {",
		"uri /api/authz/forward-auth",
		"copy_headers Remote-User Remote-Groups Remote-Email Remote-Name",
		"\t\treverse_proxy 127.0.0.1:2053\n\t}\n}",
	} {
		if !strings.Contains(cmd, want) {
			t.Errorf("Caddy 配置里应该有 %q：\n%s", want, cmd)
		}
	}
	if lvl := e.Classify(cmd).Level; lvl != risk.L1 {
		t.Errorf("添加需要登录的站点应是 L1，得到 %s", lvl)
	}
	if got, ok := parseSite("caddy", site.marker()); !ok || got.Auth != site.Auth || strings.Join(got.Bypass, ",") != "/sub/,/json" {
		t.Fatalf("标记行读不回来：%+v", got)
	}

	// Nginx：内部的认证地址、放行的路径（去掉用户信息头）、主路径先认证再转发。
	req.Server, req.TLS, req.Cert, req.Key, req.AuthUpstream = "nginx", "custom", "/etc/ssl/x.pem", "/etc/ssl/x.key", ""
	cmd, site, err = SiteAddCommand(st, req)
	if err != nil || site.Auth != "127.0.0.1:9091" {
		t.Fatalf("Nginx：%v %+v", err, site)
	}
	for _, want := range []string{
		"location = /__hostower_authz {\n        internal;\n        proxy_pass http://127.0.0.1:9091/api/authz/auth-request;",
		"location ^~ /sub/ {\n        proxy_pass http://127.0.0.1:2053;",
		"location = /json {", "location ^~ /json/ {",
		"proxy_set_header Remote-User \"\";",
		"location / {\n        auth_request /__hostower_authz;",
		"error_page 401 =302 $hostower_login;",
		"proxy_set_header Remote-User $hostower_user;",
	} {
		if !strings.Contains(cmd, want) {
			t.Errorf("Nginx 配置里应该有 %q：\n%s", want, cmd)
		}
	}
	// 静态目录也能要求登录。
	if cmd, _, err := SiteAddCommand(st, SiteRequest{Server: "caddy", Address: "docs.example.com", Kind: "static", Dir: "/srv/docs", Auth: true, AuthPort: 9091}); err != nil ||
		!strings.Contains(cmd, "forward_auth 127.0.0.1:9091 {") || !strings.Contains(cmd, "\t\tfile_server\n\t}\n}") {
		t.Fatalf("静态目录：%v\n%s", err, cmd)
	}
	// 不打开时配置和原来一样。
	if cmd, _, _ := SiteAddCommand(st, SiteRequest{Server: "caddy", Address: "a.example.com", Kind: "proxy", Port: 3001}); strings.Contains(cmd, "forward_auth") || strings.Contains(cmd, "route {") {
		t.Fatalf("没打开“需要登录”时不该有认证：\n%s", cmd)
	}

	for name, bad := range map[string]SiteRequest{
		"跳转":      {Server: "caddy", Address: "r.example.com", Kind: "redirect", URL: "https://example.com", Auth: true, AuthPort: 9091},
		"只用 HTTP": {Server: "caddy", Address: "h.example.com", Kind: "proxy", Port: 80, TLS: "http", Auth: true, AuthPort: 9091},
		"IP":      {Server: "caddy", Address: "192.0.2.10:8443", Kind: "proxy", Port: 80, Auth: true, AuthPort: 9091},
		"端口":      {Server: "caddy", Address: "p.example.com", Kind: "proxy", Port: 80, Auth: true},
		"地址":      {Server: "caddy", Address: "p.example.com", Kind: "proxy", Port: 80, Auth: true, AuthPort: 9091, AuthUpstream: "a;b"},
		"路径":      {Server: "caddy", Address: "p.example.com", Kind: "proxy", Port: 80, Auth: true, AuthPort: 9091, Bypass: []string{"sub"}},
		"路径空格":    {Server: "caddy", Address: "p.example.com", Kind: "proxy", Port: 80, Auth: true, AuthPort: 9091, Bypass: []string{"/a b"}},
		"路径花括号":   {Server: "caddy", Address: "p.example.com", Kind: "proxy", Port: 80, Auth: true, AuthPort: 9091, Bypass: []string{"/{x}"}},
		"上一级":     {Server: "caddy", Address: "p.example.com", Kind: "proxy", Port: 80, Auth: true, AuthPort: 9091, Bypass: []string{"/a/../b"}},
		"整站":      {Server: "caddy", Address: "p.example.com", Kind: "proxy", Port: 80, Auth: true, AuthPort: 9091, Bypass: []string{"/"}},
	} {
		if _, _, err := SiteAddCommand(st, bad); err == nil {
			t.Errorf("%s：应该被拒绝", name)
		}
	}
}

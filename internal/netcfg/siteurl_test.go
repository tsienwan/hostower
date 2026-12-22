package netcfg

import "testing"

func TestSiteURL(t *testing.T) {
	plain := Status{Listen: []Listen{{Port: 443, Proc: "caddy"}}, Sites: []Site{{Server: "caddy"}}}
	fronted := Status{Listen: []Listen{{Port: 22, Proc: "sshd"}, {Port: 443, Proc: "nginx"}}, Sites: []Site{{Server: "caddy"}}}
	both := Status{Listen: []Listen{{Port: 443, Proc: "nginx"}}, Sites: []Site{{Server: "caddy"}, {Server: "nginx"}}}
	unseen := Status{Listen: []Listen{{Port: 443}}, Sites: []Site{{Server: "caddy"}}}
	for _, c := range []struct {
		name string
		st   Status
		s    Site
		want string
	}{
		{"普通域名", plain, Site{Server: "caddy", Address: "app.example.com", TLS: "auto"}, "https://app.example.com"},
		{"不用 HTTPS", fronted, Site{Server: "caddy", Address: "app.example.com:8080", TLS: "http"}, "http://app.example.com:8080"},
		{"自己占着 443", plain, Site{Server: "caddy", Address: "app.example.com:8443", TLS: "auto"}, "https://app.example.com:8443"},
		{"按域名分流进来", fronted, Site{Server: "caddy", Address: "app.example.com:8443", TLS: "auto"}, "https://app.example.com"},
		{"检测到了分流", plain, Site{Server: "caddy", Address: "app.example.com:8443", TLS: "auto", Public: "app.example.com"}, "https://app.example.com"},
		{"占着 443 的也是网站", both, Site{Server: "caddy", Address: "app.example.com:8443", TLS: "auto"}, "https://app.example.com:8443"},
		{"看不到是谁占着", unseen, Site{Server: "caddy", Address: "app.example.com:8443", TLS: "auto"}, "https://app.example.com:8443"},
		{"IP 地址", fronted, Site{Server: "caddy", Address: "192.0.2.10:8443", TLS: "internal"}, "https://192.0.2.10:8443"},
	} {
		if got := c.st.SiteURL(c.s); got != c.want {
			t.Errorf("%s：得到 %s，应该是 %s", c.name, got, c.want)
		}
	}
}

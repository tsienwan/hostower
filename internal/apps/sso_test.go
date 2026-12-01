package apps

import (
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func TestSSO(t *testing.T) {
	c := catalog(t)
	a, ok := c.Get("authelia")
	if !ok || !a.SSO {
		t.Fatal("目录里应该有统一登录服务 authelia")
	}
	rec := Record{App: "authelia", Type: TypeCompose, Instance: "authelia", Version: a.Version, Params: map[string]string{"domain": "auth.example.com"}}
	// 旧版本（还没有登录界面那个容器）要先更新。
	old := rec
	old.Version = "4.39.28"
	if _, err := a.PlanSSO(old, SSOConfig{Policy: SSOTwoFactor}); err == nil || !strings.Contains(err.Error(), "更新") {
		t.Errorf("旧版本应该先更新：%v", err)
	}

	// 没设过时是默认值。
	if d := ParseSSO(rec); d.Policy != SSOTwoFactor || d.Passkey || len(d.Clients) != 0 {
		t.Fatalf("默认设置不对：%+v", d)
	}

	cfg := SSOConfig{Policy: SSOTwoFactor, Passkey: true, Clients: []SSOClient{
		{ID: "hostower", Name: "Hostower", Redirects: []string{"https://hostower.example.com/api/v1/auth/oidc/callback"}, Auth: "none", Secret: "ignored"},
		{ID: "open-list", Name: "OpenList", Redirects: []string{" https://files.example.com/api/auth/sso_callback "}, Auth: "client_secret_post", Secret: "openlist-oidc"},
	}}
	p, err := a.PlanSSO(rec, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Secrets) != 1 || p.Secrets["OIDC_OPEN_LIST"] != "openlist-oidc" {
		t.Fatalf("只有用密钥的客户端要送密钥进去：%v", p.Secrets)
	}
	for _, want := range []string{
		`domain: ["example.com", "*.example.com"]`,
		"policy: two_factor",
		"enable_passkey_login: true",
		`client_id: "hostower"`, "public: true", "require_pkce: true", `token_endpoint_auth_method: "none"`,
		`client_secret: "{{ secret "/config/secrets/open-list" }}"`, `token_endpoint_auth_method: "client_secret_post"`,
		`redirect_uris: ["https://files.example.com/api/auth/sso_callback"]`,
		"authelia config validate", "docker restart authelia-authelia", "/app/healthcheck.sh",
		`{"enabled":true,"brand":"example.com","passkey":true}`, "chmod 644 /config/portal/portal.json.new",
		`\"open-list\"`, // 设置记进 config.json
	} {
		if !strings.Contains(p.Command, want) {
			t.Errorf("命令里应该有 %q：\n%s", want, p.Command)
		}
	}
	if strings.Contains(p.Command, "ignored") {
		t.Error("公开客户端不该带密钥")
	}
	// 判级只升不降：网关再按 L2 声明提交；命令本身不能超出 L2 的范围（比如被当成 L3）。
	if lvl := risk.New().Classify(p.Command).Level; lvl > risk.L2 {
		t.Errorf("命令判成了 %s", lvl)
	}
	// 没有带密钥的客户端时，容器里的脚本不读标准输入。
	p2, _ := a.PlanSSO(rec, SSOConfig{Policy: SSOOneFactor, AutheliaUI: true})
	if !strings.Contains(p2.Command, `{"enabled":false,`) {
		t.Errorf("选了 Authelia 自带的界面时应该关掉 Hostower 的登录界面：\n%s", p2.Command)
	}
	if !strings.Contains(p2.Command, "' </dev/null ||") || strings.Contains(p2.Command, "identity_providers") || !strings.Contains(p2.Command, "policy: one_factor") {
		t.Errorf("没有接入的应用时不对：\n%s", p2.Command)
	}

	// 记下的设置能读回来。
	rec.Config = map[string]string{"sso": `{"policy":"one_factor","passkey":true,"clients":[{"id":"x1","name":"X","redirects":["https://x.example.com/cb"],"auth":"none"}]}`}
	if got := ParseSSO(rec); got.Policy != SSOOneFactor || !got.Passkey || len(got.Clients) != 1 {
		t.Fatalf("读不回来：%+v", got)
	}

	bad := func(name string, f func(c *SSOConfig)) {
		c := SSOConfig{Policy: SSOTwoFactor, Clients: []SSOClient{{ID: "app", Name: "App", Redirects: []string{"https://app.example.com/cb"}, Auth: "client_secret_basic", Secret: "s1"}}}
		f(&c)
		if _, err := a.PlanSSO(rec, c); err == nil {
			t.Errorf("%s：应该被拒绝", name)
		}
	}
	bad("登录要求", func(c *SSOConfig) { c.Policy = "bypass" })
	bad("编号", func(c *SSOConfig) { c.Clients[0].ID = "App_1" })
	bad("编号重复", func(c *SSOConfig) { c.Clients = append(c.Clients, c.Clients[0]) })
	bad("显示名的模板", func(c *SSOConfig) { c.Clients[0].Name = `{{ env "X" }}` })
	bad("显示名的引号", func(c *SSOConfig) { c.Clients[0].Name = `a"b` })
	bad("http 回调", func(c *SSOConfig) { c.Clients[0].Redirects = []string{"http://app.example.com/cb"} })
	bad("回调带查询串", func(c *SSOConfig) { c.Clients[0].Redirects = []string{"https://app.example.com/cb?x=1"} })
	bad("回调带花括号", func(c *SSOConfig) { c.Clients[0].Redirects = []string{"https://app.example.com/{{x}}"} })
	bad("没有回调", func(c *SSOConfig) { c.Clients[0].Redirects = nil })
	bad("缺密钥", func(c *SSOConfig) { c.Clients[0].Secret = "" })
	bad("换令牌的方式", func(c *SSOConfig) { c.Clients[0].Auth = "private_key_jwt" })
	if _, err := a.PlanSSO(Record{App: "authelia", Type: TypeCompose, Instance: "authelia", Version: a.Version, Params: map[string]string{"domain": "x"}}, SSOConfig{Policy: SSOTwoFactor}); err == nil {
		t.Error("登录页域名不对时应该拒绝")
	}
	other, _ := c.Get("openlist")
	if _, err := other.PlanSSO(Record{App: "openlist", Type: TypeCompose, Instance: "openlist"}, SSOConfig{Policy: SSOTwoFactor}); err == nil {
		t.Error("别的应用没有统一登录的设置")
	}
}

func TestParentDomain(t *testing.T) {
	for in, want := range map[string]string{"auth.example.com": "example.com", "a.b.example.co.uk": "b.example.co.uk", "example.com": "example.com", "x": "x"} {
		if got := ParentDomain(in); got != want {
			t.Errorf("%s → %s，期望 %s", in, got, want)
		}
	}
}

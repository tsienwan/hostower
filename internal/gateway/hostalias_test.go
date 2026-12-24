package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/hostalias"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/metrics"
)

// withAliases 按正式装配的样子接上别名簿。
func withAliases(t *testing.T, s *Server, aliases map[string]string) {
	t.Helper()
	var err error
	s.Aliases, err = hostalias.New(s.DB, func() []string {
		var out []string
		for _, h := range s.Kernel.Inventory().Hosts() {
			out = append(out, h.Name)
		}
		return out
	})
	if err != nil {
		t.Fatal(err)
	}
	for h, a := range aliases {
		if _, err := s.Aliases.Set(context.Background(), h, a, func(string, string) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	s.Sampler = metrics.NewSampler(s.Kernel, time.Second, s.DB)
	s.Sampler.Alias = s.Aliases.Of
}

func TestHostAlias(t *testing.T) {
	s := appSetup(t)
	withAliases(t, s, nil)
	put := func(host, alias, role string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]string{"alias": alias})
		r := httptest.NewRequest("PUT", "/x", strings.NewReader(string(b)))
		r.Header.Set("Content-Type", "application/json")
		r.SetPathValue("name", host)
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, &auth.Session{User: &auth.User{ID: "u1", Name: "x", Role: role}}))
		w := httptest.NewRecorder()
		s.saveHostAlias(w, r)
		return w
	}
	if w := put("nope", "a", "owner"); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := put("web-1", "a", "viewer"); w.Code != 403 || s.Aliases.Of("web-1") != "" {
		t.Fatal("只有所有者能改", w.Code)
	}
	for _, a := range []string{"web-2", "WEB-2", "a\u202eb", "a\nb", strings.Repeat("a", 33)} {
		if w := put("web-1", a, "owner"); w.Code != 400 {
			t.Errorf("%q 应该拒绝：%d", a, w.Code)
		}
	}
	if w := put("web-1", " 法兰克福 ", "owner"); w.Code != 200 || w.Body.String() != `{"alias":"法兰克福"}`+"\n" {
		t.Fatal(w.Code, w.Body)
	}
	if w := put("web-2", "法兰克福", "owner"); w.Code != 400 || !strings.Contains(w.Body.String(), "web-1") {
		t.Fatal("两台不能用同一个别名", w.Code, w.Body)
	}
	if auditCount(t, s, "host.alias.updated") != 1 {
		t.Fatal("改了一次应该有一条审计")
	}
	list, _ := s.Kernel.Audit().List(context.Background(), 0, 1)
	if b := string(list[0].Body); !strings.Contains(b, `"from":""`) || !strings.Contains(b, `"to":"法兰克福"`) || !strings.Contains(b, `"host":"web-1"`) {
		t.Fatal(b)
	}
	// 列表里带着别名，真名不变。
	w := httptest.NewRecorder()
	s.hosts(w, asOwner(httptest.NewRequest("GET", "/x", nil)))
	var out struct {
		Hosts []struct{ Name, Alias string }
	}
	if json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Hosts) != 2 || out.Hosts[0].Name != "web-1" || out.Hosts[0].Alias != "法兰克福" || out.Hosts[1].Alias != "" {
		t.Fatal(w.Body)
	}
	// 新接入的主机不能用已有的别名当名字：在生成密钥之前就拦下。
	inv, err := inventory.Parse([]byte(strings.Replace(appInventory, "web-2:", "db-9:", 1)))
	if err != nil {
		t.Fatal(err)
	}
	s.Kernel.SetInventory(inv)
	if w := put("web-1", "Edge", "owner"); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	s.SSHCert = struct{ executor.CertAdmin }{} // 不该用到它
	r := asOwner(httptest.NewRequest("POST", "/x", strings.NewReader(`{"name":"edge","addr":"192.0.2.30","password":"x"}`)))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	s.onboardHost(w, r)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "别名") || auditCount(t, s, "secret.generated") != 0 {
		t.Fatal(w.Code, w.Body)
	}
	// 写不进审计就不改。
	if _, err := s.DB.Exec(`CREATE TRIGGER audit_full BEFORE INSERT ON audit BEGIN SELECT RAISE(ABORT, 'disk full'); END`); err != nil {
		t.Fatal(err)
	}
	if w := put("web-1", "", "owner"); w.Code != http.StatusInternalServerError || s.Aliases.Of("web-1") != "Edge" {
		t.Fatal("审计写不进去时不应该改", w.Code, s.Aliases.Of("web-1"))
	}
	s.DB.Exec(`DROP TRIGGER audit_full`)
	if w := put("web-1", "", "owner"); w.Code != 200 || s.Aliases.Of("web-1") != "" {
		t.Fatal(w.Code, w.Body)
	}
}

func TestAliasForgotten(t *testing.T) {
	s := appSetup(t)
	withAliases(t, s, map[string]string{"web-1": "法兰克福", "web-2": "东京"})
	if got := s.forgetHost(context.Background(), "web-1"); len(got) != 1 || got[0] != "别名" {
		t.Fatal(got)
	}
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM host_aliases`).Scan(&n)
	if s.Aliases.Of("web-1") != "" || s.Aliases.Of("web-2") != "东京" || n != 1 {
		t.Fatal("只清掉删除的那一台", n)
	}
}

func TestPromAlias(t *testing.T) {
	out := promText("1.2.3", map[string]metrics.Status{"web-1": {Alias: `法兰克福 "a\b"`}, "web-2": {}})
	if !strings.Contains(out, `hostower_host_alias{host="web-1",alias="法兰克福 \"a\\b\""} 1`+"\n") {
		t.Fatal(out)
	}
	if strings.Contains(out, `hostower_host_alias{host="web-2"`) || !strings.Contains(out, `hostower_host_up{host="web-1"} 0`) {
		t.Fatal("没设别名的不输出，别的指标还是真名", out)
	}
}

func TestLinkAliases(t *testing.T) {
	s, tok := linkSetup(t)
	withAliases(t, s, nil)
	get := func(path string) map[string]string {
		t.Helper()
		w := link(s, tok, "GET", path, nil)
		var out struct{ Aliases map[string]string }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Aliases == nil {
			t.Fatal(path, w.Code, w.Body)
		}
		return out.Aliases
	}
	if a, c := get("/chatlink/v1/agents"), get("/chatlink/v1/chats"); len(a) != 0 || len(c) != 0 {
		t.Fatal(a, c)
	}
	withAliases(t, s, map[string]string{"web-1": "法兰克福", "web-2": "东京"})
	s.link.boxes = map[string]string{} // web-2 上没有助手
	if a, c := get("/chatlink/v1/agents"), get("/chatlink/v1/chats"); len(a) != 1 || a["web-1"] != "法兰克福" || len(c) != 0 {
		t.Fatal("只给用得上的主机", a, c)
	}
	// 自己的会话里涉及到的主机也带上；别人的会话不算。
	for _, u := range []string{"u1", "u2"} {
		host := map[string]string{"u1": "web-1", "u2": "web-2"}[u]
		if _, err := s.DB.Exec(`INSERT INTO agent_chats (id, user, updated_at, open, brief, body) VALUES (?, ?, 1, 0, ?, '{}')`, "c-"+u, u,
			`{"id":"c-`+u+`","title":"x","peers":[{"host":"`+host+`","kind":"claude"}],"at":"2026-01-01T00:00:00Z","open":[]}`); err != nil {
			t.Fatal(err)
		}
	}
	if c := get("/chatlink/v1/chats"); len(c) != 1 || c["web-1"] != "法兰克福" {
		t.Fatal(c)
	}
}

func TestAliasInChat(t *testing.T) {
	s, f := chatSetup(t)
	withAliases(t, s, map[string]string{"web-1": "法兰克福 主力"})
	pair(s, "ABCDEFGH")
	say(s, f, owner, "/bind ABCDEFGH")
	out := say(s, f, owner, "/run 法兰克福 主力 df -h")
	if len(out) != 1 || !strings.Contains(out[0], "[法兰克福 主力] ") {
		t.Fatal(out)
	}
	list := s.Kernel.List(1)
	if len(list) != 1 || len(list[0].Targets) != 1 || list[0].Targets[0].Host != "web-1" || list[0].Targets[0].Command != "df -h" {
		t.Fatalf("应该在 web-1 上执行 df -h：%+v", list)
	}
	say(s, f, owner, "/run web-1,法兰克福 主力 systemctl restart nginx")
	if r := s.Kernel.List(1)[0]; len(r.Targets) != 1 || r.Targets[0].Host != "web-1" || r.Targets[0].Command != "systemctl restart nginx" {
		t.Fatalf("同一台主机写了两次只算一次：%+v", r.Targets)
	}
	if out := say(s, f, owner, "/pending"); len(out) != 1 || !strings.Contains(out[0], "法兰克福 主力（web-1）") {
		t.Fatal("等着批准的要写明真名", out)
	}
	if out := say(s, f, owner, "/run 东京 df -h"); len(out) != 1 || !strings.Contains(out[0], "东京") {
		t.Fatal("不认识的名字要报出来", out)
	}
}

func TestAliasInMCP(t *testing.T) {
	s, tok := mcpSetup(t)
	withAliases(t, s, map[string]string{"web-1": "法兰克福"})
	hosts, e := call(t, s, tok, "list_hosts", map[string]any{})
	if e != "" {
		t.Fatal(e)
	}
	if h := hosts["hosts"].([]any)[0].(map[string]any); h["name"] != "web-1" || h["alias"] != "法兰克福" {
		t.Fatal(h)
	}
	if _, e := call(t, s, tok, "host_metrics", map[string]any{"host": "法兰克福"}); e == "" {
		t.Fatal("工具的参数只认真名")
	}
}

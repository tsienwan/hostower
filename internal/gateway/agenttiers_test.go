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
	"github.com/tsienwan/hostower/internal/kernel"
)

// 按助手设档位：只有所有者能改，助手必须是现有的 MCP 令牌；表里给出每个助手在每台主机上实际生效的档位；吊销令牌时清掉它的设定。
func TestAgentTiersAPI(t *testing.T) {
	s := appSetup(t)
	if _, err := s.DB.Exec("INSERT INTO users (id, name, role, created_at) VALUES ('u1', 'owner', 'owner', '2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	_, tok, err := s.Auth.CreateMCPToken("u1", "web-1.codex", 30)
	if err != nil {
		t.Fatal(err)
	}
	call := func(role string, h http.HandlerFunc, method, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/x", strings.NewReader(body))
		sess := &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: role}, CreatedAt: time.Now(), Dev: true}
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess))
		w := httptest.NewRecorder()
		h(w, r)
		return w
	}
	const body = `{"changes":[{"agent":"web-1.codex","tier":"auto"},{"agent":"web-1.codex","host":"web-2","tier":"ask"}]}`
	if w := call("ops", s.setAgentTiers, "PUT", body); w.Code != 403 {
		t.Fatalf("不是所有者应 403：%d", w.Code)
	}
	if w := call("owner", s.setAgentTiers, "PUT", `{"changes":[{"agent":"nobody","tier":"auto"}]}`); w.Code != 400 {
		t.Fatalf("没有这个令牌应 400：%d %s", w.Code, w.Body)
	}
	w := call("owner", s.setAgentTiers, "PUT", body)
	if w.Code != 200 {
		t.Fatalf("设置失败：%d %s", w.Code, w.Body)
	}
	var out struct {
		Agents []struct {
			Name  string                     `json:"name"`
			Hosts map[string]kernel.HostTier `json:"hosts"`
		} `json:"agents"`
	}
	json.Unmarshal(w.Body.Bytes(), &out)
	if len(out.Agents) != 1 || out.Agents[0].Hosts["web-1"].Source != "agent" || out.Agents[0].Hosts["web-1"].Tier != kernel.TierAuto ||
		out.Agents[0].Hosts["web-2"].Source != "agent-host" || out.Agents[0].Hosts["web-2"].Tier != kernel.TierAsk {
		t.Fatalf("表不对：%s", w.Body)
	}
	r := httptest.NewRequest("DELETE", "/x", nil)
	r.SetPathValue("id", tok.ID)
	sess := &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: "owner"}, CreatedAt: time.Now(), Dev: true}
	r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess))
	s.mcpTokenRevoke(httptest.NewRecorder(), r)
	if n := len(s.Kernel.AgentTiers()); n != 0 {
		t.Fatalf("吊销后应清掉它的档位，还剩 %d 项", n)
	}
}

// 表里认得出每一行是谁：会话令牌带标记，签发给智能体的带它的名字和头像。
func TestAgentTierRowsTellWho(t *testing.T) {
	s := appSetup(t)
	if _, err := s.DB.Exec("INSERT INTO users (id, name, role, created_at) VALUES ('u1', 'owner', 'owner', '2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	bot := agentCard{V: 1, Host: "web-1", Kind: "hermes", Name: "读书搭子", Role: "general", Profile: "bot-1a2b3c", botCard: botCard{Face: "cloud.blue", Ready: true}}
	b, _ := json.Marshal(bot)
	if _, err := s.DB.Exec("INSERT INTO agent_cards (host, kind, profile, body) VALUES (?, ?, ?, ?)", bot.Host, bot.Kind, bot.Profile, string(b)); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"web-1.codex", botTokenName("web-1", "bot-1a2b3c")} {
		if _, _, err := s.Auth.CreateMCPToken("u1", n, 30); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.Auth.CreateChatToken("u1", "my-app", 30); err != nil {
		t.Fatal(err)
	}
	got := map[string]agentTierRow{}
	for _, r := range s.agentTierRows(nil) {
		got[r.Name] = r
	}
	if len(got) != 3 {
		t.Fatalf("应有三行：%+v", got)
	}
	if r := got["web-1.codex"]; r.Chat || r.Bot != "" || r.Face != "" {
		t.Errorf("普通 MCP 令牌不该带别的：%+v", r)
	}
	if r := got["my-app"]; !r.Chat || r.Bot != "" {
		t.Errorf("会话令牌没认出来：%+v", r)
	}
	if r := got[botTokenName("web-1", "bot-1a2b3c")]; r.Chat || r.Bot != "读书搭子" || r.Face != "cloud.blue" {
		t.Errorf("智能体没认出来：%+v", r)
	}
}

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

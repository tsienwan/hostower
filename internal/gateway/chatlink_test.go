package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/kernel"
)

// linkSetup：web-1 上登记了 Claude Code（可以改文件）和 Codex（审查，只读），web-2 上装了容器版 Hermes、没登记。
func linkSetup(t *testing.T) (*Server, string) {
	t.Helper()
	s := appSetup(t)
	if _, err := s.DB.Exec("INSERT INTO users (id, name, role, created_at) VALUES ('u1', 'owner', 'owner', '2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{
		`{"v":1,"host":"web-1","kind":"claude","name":"小克","duty":"写代码","role":"code","dir":"/srv/app"}`,
		`{"v":1,"host":"web-1","kind":"codex","name":"审查员","role":"review","dir":"/srv/app"}`,
	} {
		var k struct{ Host, Kind string }
		json.Unmarshal([]byte(c), &k)
		if _, err := s.DB.Exec(`INSERT INTO agent_cards (host, kind, body) VALUES (?, ?, ?)`, k.Host, k.Kind, c); err != nil {
			t.Fatal(err)
		}
	}
	s.link.boxes, s.link.until = map[string]string{"web-2/hermes": "hermes-docker"}, time.Now().Add(time.Hour)
	tok, _, err := s.Auth.CreateChatToken("u1", "aleph", 30)
	if err != nil {
		t.Fatal(err)
	}
	return s, tok
}

// link 走完整的 Handler（包括 apiLink 的认证和来源校验）。
func link(s *Server, token, method, path string, body any) *httptest.ResponseRecorder {
	var b []byte
	if body != nil {
		b, _ = json.Marshal(body)
	}
	r := httptest.NewRequest(method, path, strings.NewReader(string(b)))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

type linkChatRes struct {
	ID    string
	Title string
	Lead  bool
	Turns []struct {
		Text, Via string
		Replies   []chatReply
	}
	Waiting []linkWait
	Mine    bool
}

func linkSay(t *testing.T, s *Server, token string, body any) linkChatRes {
	t.Helper()
	w := link(s, token, "POST", "/chatlink/v1/chats", body)
	var out struct{ Chat linkChatRes }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Chat.ID == "" {
		t.Fatalf("发消息：%d %s", w.Code, w.Body)
	}
	return out.Chat
}

func approveIt(t *testing.T, s *Server, id string) {
	t.Helper()
	q, err := s.Kernel.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	chatApprove(t, s, []*kernel.Request{q})
}

func auditCount(t *testing.T, s *Server, typ string) int {
	t.Helper()
	list, err := s.Kernel.Audit().List(context.Background(), 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range list {
		if strings.Contains(string(r.Body), `"type":"`+typ+`"`) {
			n++
		}
	}
	return n
}

// 令牌只认会话入口，会话入口也只认会话令牌；网页的 Cookie、别的站点都进不来。
func TestChatLinkAuth(t *testing.T) {
	s, tok := linkSetup(t)
	mcp, _, err := s.Auth.CreateMCPToken("u1", "codex", 30)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Auth.CreateMCPToken("u1", "aleph", 30); err != auth.ErrMCPTokenExists {
		t.Fatalf("两种令牌不能重名：%v", err)
	}
	for name, x := range map[string]string{"没有令牌": "", "乱写的": "htc_nope", "MCP 令牌": mcp} {
		if w := link(s, x, "GET", "/chatlink/v1/chats", nil); w.Code != 401 {
			t.Errorf("%s：%d", name, w.Code)
		}
	}
	if w := link(s, tok, "GET", "/chatlink/v1/chats", nil); w.Code != 200 || w.Body.String() != `{"aliases":{},"chats":[],"groups":{}}`+"\n" {
		t.Fatalf("会话令牌：%d %s", w.Code, w.Body)
	}
	// 会话令牌进不了别的地方。
	for _, p := range []string{"/api/v1/agents/chats", "/api/v1/requests", "/api/v1/hosts", "/metrics"} {
		if w := link(s, tok, "GET", p, nil); w.Code != 401 {
			t.Errorf("%s 应 401：%d", p, w.Code)
		}
	}
	if w, _ := mcpPost(t, s, tok, "", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); w.Code != 401 {
		t.Errorf("/mcp 不该认会话令牌：%d", w.Code)
	}
	r := httptest.NewRequest("GET", "/chatlink/v1/chats", nil)
	r.AddCookie(&http.Cookie{Name: cookieName, Value: "whatever"})
	w := httptest.NewRecorder()
	if s.Handler().ServeHTTP(w, r); w.Code != 401 {
		t.Errorf("只带 Cookie 应 401：%d", w.Code)
	}
	r = httptest.NewRequest("GET", "/chatlink/v1/chats", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	r.Header.Set("Origin", "https://evil.example.net")
	w = httptest.NewRecorder()
	if s.Handler().ServeHTTP(w, r); w.Code != 403 {
		t.Errorf("别的站点应 403：%d", w.Code)
	}
	// 会话令牌当不了主 Agent，也不出现在 MCP 令牌里。
	if x, _ := s.findMCPToken("aleph"); x != nil {
		t.Error("会话令牌不该当成 MCP 令牌")
	}
	// 签发人不再是所有者，令牌马上不能用。
	s.DB.Exec(`UPDATE users SET role = 'ops' WHERE id = 'u1'`)
	if w := link(s, tok, "GET", "/chatlink/v1/chats", nil); w.Code != 401 {
		t.Errorf("签发人不是所有者了应 401：%d", w.Code)
	}
}

// 助手清单：登记过的和容器版；主 Agent 排第一；不给出工作目录和容器名。
func TestChatLinkAgents(t *testing.T) {
	s, tok := linkSetup(t)
	if err := s.writeCrewMain(crewMain{Name: mcpTokenNameFor("web-2", "hermes-docker")}, "owner"); err != nil {
		t.Fatal(err)
	}
	w := link(s, tok, "GET", "/chatlink/v1/agents", nil)
	var out struct{ Agents []linkAgent }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Agents) != 3 {
		t.Fatalf("清单：%d %s", w.Code, w.Body)
	}
	a := out.Agents
	if a[0].Host != "web-2" || a[0].Kind != "hermes" || !a[0].Lead || !a[0].Boxed || a[0].CanWrite ||
		a[1].Name != "小克" || !a[1].CanWrite || a[1].Lead || a[2].Name != "审查员" || a[2].CanWrite {
		t.Fatalf("清单不对：%s", w.Body)
	}
	if b := w.Body.String(); strings.Contains(b, "/srv/app") || strings.Contains(b, "hermes-docker") {
		t.Fatalf("不该给出目录和容器名：%s", b)
	}
	if w := link(s, tok, "GET", "/chatlink/v1/models?host=web-1&kind=claude", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"caps":null`) || !strings.Contains(w.Body.String(), `"high"`) {
		t.Fatalf("模型：%d %s", w.Code, w.Body)
	}
	if w := link(s, tok, "GET", "/chatlink/v1/models?host=web-1&kind=agy", nil); w.Code != 404 {
		t.Fatalf("不在清单里的应 404：%d", w.Code)
	}
	if n := len(s.Kernel.List(10)); n != 0 {
		t.Fatalf("只是看，不该提交请求：%d", n)
	}
}

// 发出去的消息就是普通请求：AI 发起、不能批准、要等人；网页上看到的是同一个会话，两边都能接着说；只能停自己发的。
func TestChatLinkTalk(t *testing.T) {
	s, tok := linkSetup(t)
	ctx := context.Background()
	c := linkSay(t, s, tok, map[string]any{"agents": []string{"web-1/claude"}, "text": "看看这台主机的负载"})
	if len(c.Waiting) != 1 || !c.Mine || c.Turns[0].Via != "aleph" || c.Turns[0].Replies[0].State != "pending" {
		t.Fatalf("刚发出的样子不对：%+v", c)
	}
	q, err := s.Kernel.Get(c.Waiting[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if a := q.Actor; a.Kind != kernel.AI || a.Entry != "chatlink" || a.Name != "aleph" || a.ID != "u1" || a.CanApprove {
		t.Fatalf("发起人不对：%+v", a)
	}
	if !strings.HasPrefix(q.Targets[0].Command, "cd /srv/app && ") {
		t.Fatalf("目录应该用卡片上的：%s", q.Targets[0].Command)
	}
	if n := auditCount(t, s, "chatlink.send"); n != 1 {
		t.Fatalf("每次发送都要写审计：%d", n)
	}
	// 拿着这个身份批准不了。
	if _, err := s.Kernel.Approve(ctx, q.ID, q.Actor, kernel.Proof{Digest: q.Digest, Reauthed: true}); err == nil {
		t.Fatal("会话入口的发起人不能批准")
	}
	// 没答完时不能接着发，也不会多写一条发送记录。
	if w := link(s, tok, "POST", "/chatlink/v1/chats", map[string]any{"chat": c.ID, "text": "再看看"}); w.Code != 409 {
		t.Fatalf("没答完应 409：%d", w.Code)
	}
	approveIt(t, s, q.ID)
	if got := chatRead(t, s, c.ID); got.Turns[0].Replies[0].State != "ok" || got.Turns[0].Via != "aleph" {
		t.Fatalf("网页上应该是同一个会话：%+v", got.Turns[0])
	}
	// 网页上接着说：对方看得到，但停不了。
	w, res := chatPost(s, map[string]any{"chat": c.ID, "text": "再看看内存"})
	if w.Code != 200 || res.Chat.Turns[1].Via != "" {
		t.Fatalf("网页上接着说：%d %s", w.Code, w.Body)
	}
	var seen linkChatRes
	w = link(s, tok, "GET", "/chatlink/v1/chats/"+c.ID, nil)
	json.Unmarshal(w.Body.Bytes(), &seen)
	if len(seen.Turns) != 2 || seen.Mine || len(seen.Waiting) != 1 {
		t.Fatalf("对方看到的不对：%s", w.Body)
	}
	if w := link(s, tok, "POST", "/chatlink/v1/chats/"+c.ID+"/stop", nil); w.Code != 403 {
		t.Fatalf("不是它发的应 403：%d", w.Code)
	}
	if q, _ := s.Kernel.Get(res.Requests[0].ID); q.State != kernel.StatePending {
		t.Fatalf("不该被停掉：%s", q.State)
	}
	chatApprove(t, s, res.Requests)
	// 自己发的停得掉。
	c = linkSay(t, s, tok, map[string]any{"chat": c.ID, "text": "再看看磁盘"})
	w = link(s, tok, "POST", "/chatlink/v1/chats/"+c.ID+"/stop", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"cancelled"`) {
		t.Fatalf("停止：%d %s", w.Code, w.Body)
	}
	// 能给自己的会话和群改名，和网页上是同一个名字；别人的会话改不了。
	if w := link(s, tok, "PUT", "/chatlink/v1/chats/"+c.ID+"/title", map[string]any{"title": " 看看  磁盘 "}); w.Code != 200 || w.Body.String() != `{"title":"看看 磁盘"}`+"\n" || chatRead(t, s, c.ID).Title != "看看 磁盘" {
		t.Fatalf("改会话名：%d %s", w.Code, w.Body)
	}
	other := agentChat{V: 1, ID: "ch-00000000000000fe", Title: "别人的", Peers: peers("web-1/claude"), Turns: []chatTurn{}}
	if err := s.chatSave("u2", &other); err != nil {
		t.Fatal(err)
	}
	if w := link(s, tok, "PUT", "/chatlink/v1/chats/"+other.ID+"/title", map[string]any{"title": "x"}); w.Code != 404 {
		t.Fatalf("别人的会话应 404：%d", w.Code)
	}
	if w := link(s, tok, "PUT", "/chatlink/v1/groups", map[string]any{"name": "巡检组", "peers": []map[string]string{{"host": "web-1", "kind": "codex"}, {"host": "web-1", "kind": "claude"}}}); w.Code != 200 {
		t.Fatalf("改群名：%d %s", w.Code, w.Body)
	}
	if w := link(s, tok, "GET", "/chatlink/v1/chats", nil); !strings.Contains(w.Body.String(), `"groups":{"web-1/claude+web-1/codex":"巡检组"}`) {
		t.Fatalf("列表里的群名：%s", w.Body)
	}
	// 列表里还是一个会话。
	if w := link(s, tok, "GET", "/chatlink/v1/chats", nil); strings.Count(w.Body.String(), `"id"`) != 1 {
		t.Fatalf("列表：%s", w.Body)
	}
}

// 选不了清单外的助手，只读的放不开，也没有别的口子。
func TestChatLinkLimits(t *testing.T) {
	s, tok := linkSetup(t)
	for name, body := range map[string]any{
		"没登记的助手":  map[string]any{"agents": []string{"web-2/claude"}, "text": "x"},
		"没有的主机":   map[string]any{"agents": []string{"db-9/claude"}, "text": "x"},
		"没选助手":    map[string]any{"text": "x"},
		"只读的要改文件": map[string]any{"agents": []string{"web-1/codex"}, "text": "x", "write": true},
		"空的":      map[string]any{"agents": []string{"web-1/claude"}, "text": "  "},
		"自己指定目录":  map[string]any{"agents": []string{"web-1/claude"}, "text": "x", "peers": []map[string]string{{"host": "web-1", "kind": "claude", "dir": "/"}}},
	} {
		if w := link(s, tok, "POST", "/chatlink/v1/chats", body); w.Code != 400 {
			t.Errorf("%s 应 400：%d %s", name, w.Code, w.Body)
		}
	}
	if n, m := len(s.Kernel.List(10)), auditCount(t, s, "chatlink.send"); n != 0 || m != 0 {
		t.Fatalf("没发成的不该留下请求和记录：%d %d", n, m)
	}
	c := linkSay(t, s, tok, map[string]any{"agents": []string{"web-1/claude"}, "text": "x"})
	if w := link(s, tok, "DELETE", "/chatlink/v1/chats/"+c.ID, nil); w.Code == 200 || w.Code == 204 {
		t.Fatalf("不能删会话：%d", w.Code)
	}
	if chatRead(t, s, c.ID).ID == "" {
		t.Fatal("会话还在")
	}
	// 别人的会话看不到。
	s.DB.Exec(`UPDATE agent_chats SET user = 'u2'`)
	if w := link(s, tok, "GET", "/chatlink/v1/chats/"+c.ID, nil); w.Code != 404 {
		t.Fatalf("别人的会话应 404：%d", w.Code)
	}
}

// 文件只能取回复里提到的，每次都写审计；私钥照样拒绝。
func TestChatLinkFile(t *testing.T) {
	s, tok := linkSetup(t)
	c := linkSay(t, s, tok, map[string]any{"agents": []string{"web-1/claude"}, "text": "截个图"})
	approveIt(t, s, c.Waiting[0].ID)
	full, _ := s.chatNow("u1", c.ID)
	full.Turns[0].Replies[0].Text = "在 /tmp/home-page.png"
	s.chatSave("u1", full)
	get := func(p string) *httptest.ResponseRecorder {
		return link(s, tok, "GET", "/chatlink/v1/chats/"+c.ID+"/file?turn=0&host=web-1&kind=claude&path="+url.QueryEscape(p), nil)
	}
	n := auditCount(t, s, "file.read")
	if w := get("/tmp/home-page.png"); w.Code != 200 || !strings.HasPrefix(w.Body.String(), "\x89PNG") {
		t.Fatalf("取图片：%d %.60s", w.Code, w.Body)
	}
	if m := auditCount(t, s, "file.read"); m != n+1 {
		t.Fatalf("读文件要写审计：%d → %d", n, m)
	}
	if w := get("/etc/hostname"); w.Code != 404 {
		t.Fatalf("没提到的应 404：%d", w.Code)
	}
}

// 签发要当场验证；按名称设的档位对它有效：“自动”档下 L1 按策略放行；吊销后连不上，档位也清掉。
func TestChatLinkTokens(t *testing.T) {
	s, _ := linkSetup(t)
	web := func(h http.HandlerFunc, role string, dev bool, method, id, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/x", strings.NewReader(body))
		r.SetPathValue("id", id)
		sess := &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: role}, CreatedAt: time.Now().Add(-24 * time.Hour), Dev: dev}
		w := httptest.NewRecorder()
		h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess)))
		return w
	}
	const body = `{"name":"phone","days":0}`
	if w := web(s.chatTokenCreate, "ops", true, "POST", "", body); w.Code != 403 {
		t.Fatalf("不是所有者应 403：%d", w.Code)
	}
	if w := web(s.chatTokenCreate, "owner", false, "POST", "", body); w.Code != 403 {
		t.Fatalf("没验证身份应 403：%d", w.Code)
	}
	w := web(s.chatTokenCreate, "owner", true, "POST", "", body)
	var made struct {
		Token string
		Info  auth.MCPToken
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &made) != nil || !strings.HasPrefix(made.Token, auth.ChatTokenPrefix) {
		t.Fatalf("签发：%d %s", w.Code, w.Body)
	}
	if w := web(s.chatTokens, "owner", true, "GET", "", ""); strings.Contains(w.Body.String(), made.Token) || !strings.Contains(w.Body.String(), `"phone"`) {
		t.Fatalf("列表里不能有令牌本体：%s", w.Body)
	}
	if w := web(s.setAgentTiers, "owner", true, "PUT", "", `{"changes":[{"agent":"phone","tier":"auto"}]}`); w.Code != 200 {
		t.Fatalf("设档位：%d %s", w.Code, w.Body)
	}
	c := linkSay(t, s, made.Token, map[string]any{"agents": []string{"web-1/claude"}, "text": "看看负载"})
	if len(c.Waiting) != 0 {
		t.Fatalf("“自动”档下 L1 应该直接执行：%+v", c)
	}
	waitState(t, s, c.Turns[0].Replies[0].Request, kernel.StateDone)
	if auditCount(t, s, "approval.policy") != 1 {
		t.Fatal("按策略放行要写明")
	}
	// 固定 L2 的（容器外的 Hermes 之类）和别的令牌不受影响。
	if w := web(s.chatTokenRevoke, "owner", true, "DELETE", made.Info.ID, ""); w.Code != 200 {
		t.Fatalf("吊销：%d", w.Code)
	}
	if w := link(s, made.Token, "GET", "/chatlink/v1/chats", nil); w.Code != 401 {
		t.Fatalf("吊销后应 401：%d", w.Code)
	}
	if n := len(s.Kernel.AgentTiers()); n != 0 {
		t.Fatalf("吊销后应清掉档位，还剩 %d 项", n)
	}
}

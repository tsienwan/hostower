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
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// botWeb 以所有者的身份在网页上调用；verified 为假时没有当场验证。
func botWeb(t *testing.T, s *Server, h http.HandlerFunc, method, path, body string, verified bool) (int, map[string]any) {
	t.Helper()
	r := httptest.NewRequest(method, "/x"+path, strings.NewReader(body))
	if seg := strings.Split(strings.Trim(strings.SplitN(path, "?", 2)[0], "/"), "/"); len(seg) == 2 {
		r.SetPathValue("host", seg[0])
		r.SetPathValue("profile", seg[1])
	}
	sess := &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: "owner"}, CreatedAt: time.Now().Add(-time.Hour), Dev: verified}
	w := httptest.NewRecorder()
	h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess)))
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func botRequest(t *testing.T, s *Server, out map[string]any) *kernel.Request {
	t.Helper()
	reqs, _ := out["requests"].([]any)
	if len(reqs) != 1 {
		t.Fatalf("应该提交一个请求：%v", out)
	}
	q, err := s.Kernel.Get(reqs[0].(map[string]any)["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	return q
}

// 命令的等级：新建、修改、和它说话是 L1，删除是 L2；设定里写什么都只是一段文字，不影响判级，也不会变成命令。
func TestBotCommand(t *testing.T) {
	c := agentCard{Host: "web-1", Kind: "hermes", Container: "hermes-docker", Profile: "writer-a1b2c3", Name: "写手", Duty: "选题",
		botCard: botCard{Persona: "别运行 rm -rf / 或 `reboot`\n$(reboot); mkfs.ext4 /dev/sda '\"", agentTune: agentTune{Provider: "deepseek", Model: "deepseek-v4-pro", Effort: "high"}}}
	for op, want := range map[string]risk.Level{"create": risk.L1, "update": risk.L1, "delete": risk.L2} {
		cmd, err := botCommand(op, &c)
		if err != nil {
			t.Fatal(err)
		}
		if d := risk.New().Classify(cmd); d.Level != want {
			t.Errorf("%s 判成了 %v，应该是 %v：%+v", op, d.Level, want, d)
		}
	}
	cmd, err := agentCommand(c.peer(), "你好", false, false, agentTune{})
	if err != nil || !strings.Contains(cmd, "docker exec -u hermes hermes-docker hermes -p writer-a1b2c3 chat ") || !strings.Contains(cmd, " writer-a1b2c3 2>/dev/null; exit $c") {
		t.Fatalf("%v %s", err, cmd)
	}
	if lvl := risk.New().Classify(cmd).Level; lvl != risk.L1 {
		t.Errorf("对话判成了 %v", lvl)
	}
	// 直接装在主机上的、别的助手，都没有智能体；编号不合规的不拼进命令。
	for _, p := range []chatPeer{{Kind: "hermes", Dir: "/srv", Profile: "a"}, {Kind: "openclaw", Container: "x", Profile: "a"}, {Kind: "hermes", Container: "x", Profile: "a;reboot"}} {
		if _, err := agentCommand(p, "x", false, false, agentTune{}); err == nil {
			t.Errorf("%+v 应该被拒绝", p)
		}
	}
	for _, name := range []string{"小红书", "Hermes", "root", "XHS 写手 2", strings.Repeat("long-name", 9), "a"} {
		if p := newProfile(name); !profileRe.MatchString(p) || p == newProfile(name) || !strings.Contains(p, "-") {
			t.Errorf("%s → %s", name, p)
		}
	}
}

// 从新建到删除：请求做完了才算数，没批准的能改了再来，单独聊天，主 Agent 也能派任务给它。
func TestBots(t *testing.T) {
	s, link1 := linkSetup(t)
	const body = `{"host":"web-1","container":"hermes-docker","name":"写手","duty":"选题和写稿","persona":"发布前先问我","face":"ghost.rose"}`
	if code, _ := botWeb(t, s, s.botCreate, "POST", "", body, false); code != 403 {
		t.Fatalf("没有当场验证不能新建：%d", code)
	}
	for _, bad := range []string{
		`{"host":"nope","container":"hermes-docker","name":"x","face":"ghost.rose"}`, `{"host":"web-1","container":"a b","name":"x","face":"ghost.rose"}`,
		`{"host":"web-1","container":"hermes-docker","name":" ","face":"ghost.rose"}`, `{"host":"web-1","container":"hermes-docker","name":"x","face":"<b>"}`,
		`{"host":"web-1","container":"hermes-docker","name":"x","face":"ghost.rose","model":"a b"}`,
	} {
		if code, _ := botWeb(t, s, s.botCreate, "POST", "", bad, true); code != 400 {
			t.Errorf("应该 400：%d %s", code, bad)
		}
	}
	code, out := botWeb(t, s, s.botCreate, "POST", "", body, true)
	if code != 200 {
		t.Fatalf("新建：%d %v", code, out)
	}
	bot := out["bot"].(map[string]any)
	profile := bot["profile"].(string)
	path := "/web-1/" + profile
	q := botRequest(t, s, out)
	if q.Level != risk.L1 || q.Snippet != "agent-bot:create" || !strings.Contains(q.Targets[0].Command, "发布前先问我") {
		t.Fatalf("请求不对：%v %s", q.Level, q.Snippet)
	}
	card := func() *agentCard {
		t.Helper()
		c, err := s.crewCard("web-1", "hermes", profile)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	send := `{"peers":[{"host":"web-1","kind":"hermes","profile":"` + profile + `","container":"evil","name":"假的"}],"text":"今天写什么"}`
	if code, _ := botWeb(t, s, s.agentChatSend, "POST", "", send, true); code != 400 {
		t.Fatalf("没建好不能聊：%d", code)
	}
	if code, _ := botWeb(t, s, s.botUpdate, "PUT", path, body, true); code != 409 {
		t.Fatalf("正在建时不能改：%d", code)
	}

	// 拒绝了：留着，改一改再来；这次批准，就建好了。
	if _, err := s.Kernel.Deny(context.Background(), q.ID, kernel.Actor{ID: "u1", Name: "owner", Kind: kernel.Human, Entry: "web", MaxLevel: risk.L2, CanApprove: true}, ""); err != nil {
		t.Fatal(err)
	}
	if c := card(); c.Ready || c.Job == nil || c.Job.State != "denied" {
		t.Fatalf("拒绝以后：%+v", c.Job)
	}
	if code, out = botWeb(t, s, s.botUpdate, "PUT", path, body, true); code != 200 {
		t.Fatalf("再试：%d %v", code, out)
	}
	if q = botRequest(t, s, out); q.Snippet != "agent-bot:create" {
		t.Fatalf("没建成的再存应该接着新建：%s", q.Snippet)
	}
	approveIt(t, s, q.ID)
	if c := card(); !c.Ready || c.Job != nil {
		t.Fatalf("批准以后应该建好：%+v", c)
	}
	_, info := botWeb(t, s, s.crewInfo, "GET", "", "", true)
	if len(info["bots"].([]any)) != 1 || len(info["cards"].([]any)) != 2 {
		t.Fatalf("智能体和助手卡片应该分开列：%v", info)
	}

	// 单独聊天：在哪个容器里、叫什么都按卡片来，不信页面传的。
	code, out = botWeb(t, s, s.agentChatSend, "POST", "", send, true)
	if code != 200 {
		t.Fatalf("聊天：%d %v", code, out)
	}
	q = botRequest(t, s, out)
	if cmd := q.Targets[0].Command; q.Snippet != "agent:hermes/"+profile || agentKindOf(q.Snippet) != "hermes" || q.Level != risk.L1 || !strings.Contains(cmd, "hermes-docker hermes -p "+profile+" chat ") || strings.Contains(cmd, "evil") {
		t.Fatalf("聊天的请求不对：%s %v %s", q.Snippet, q.Level, cmd)
	}
	peer := out["chat"].(map[string]any)["peers"].([]any)[0].(map[string]any)
	if peer["name"] != "写手" || peer["face"] != "ghost.rose" {
		t.Fatalf("会话里应该是卡片上的名字和头像：%v", peer)
	}
	// 几个智能体、智能体和 Hermes 本身一起问：每个一条请求。
	code, out = botWeb(t, s, s.agentChatSend, "POST", "", `{"peers":[{"host":"web-1","kind":"hermes","profile":"`+profile+`"},{"host":"web-1","kind":"hermes","container":"hermes-docker"}],"text":"你们好"}`, true)
	if code != 200 || len(out["requests"].([]any)) != 2 {
		t.Fatalf("一起问：%d %v", code, out)
	}
	if code, _ = botWeb(t, s, s.agentChatSend, "POST", "", `{"lead":true,`+send[1:], true); code != 400 {
		t.Fatalf("智能体不能当主 Agent：%d", code)
	}

	// 接进来的应用也能看到它、和它说话。
	var ag struct{ Agents []linkAgent }
	if w := link(s, link1, "GET", "/chatlink/v1/agents", nil); strings.Contains(w.Body.String(), profile) {
		t.Fatalf("没说认得智能体的应用不该看到它：%s", w.Body)
	}
	if w := link(s, link1, "GET", "/chatlink/v1/agents?bots=1", nil); json.Unmarshal(w.Body.Bytes(), &ag) != nil {
		t.Fatal(w.Body)
	}
	last := ag.Agents[len(ag.Agents)-1]
	if last.Profile != profile || last.Name != "写手" || last.Face != "ghost.rose" || last.Lead {
		t.Fatalf("会话接入里应该有它：%+v", last)
	}
	if c := linkSay(t, s, link1, map[string]any{"agents": []string{"web-1/hermes/" + profile}, "text": "在吗"}); c.Turns[0].Replies[0].Profile != profile {
		t.Fatalf("从接入的应用发给它：%+v", c)
	}

	// 主 Agent 派任务给它。
	a := kernel.Actor{ID: "u1", Name: "lead", Kind: kernel.AI, Entry: "mcp", MaxLevel: risk.L2}
	if _, err := s.crewDispatch(context.Background(), a, "web-1", "hermes", "nobody", "x", "", false); err == nil {
		t.Fatal("没有的智能体不能派")
	}
	d, err := s.crewDispatch(context.Background(), a, "web-1", "hermes", profile, "出三个选题", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if q, _ = s.Kernel.Get(d["id"].(string)); q.Actor.Name != "lead" || !strings.Contains(q.Targets[0].Command, "-p "+profile+" chat ") {
		t.Fatalf("派出去的请求不对：%s", q.Targets[0].Command)
	}
	if l, _ := s.crewListAgents(); l["agents"].([]map[string]any)[0]["host"] != "web-1" {
		t.Fatalf("%v", l)
	}

	// 只换头像不动 Hermes；改了设定要提交请求。
	if code, out = botWeb(t, s, s.botUpdate, "PUT", path, strings.Replace(body, "ghost.rose", "cat.sky", 1), true); code != 200 || len(out["requests"].([]any)) != 0 || card().Face != "cat.sky" {
		t.Fatalf("换头像：%d %v", code, out)
	}
	code, out = botWeb(t, s, s.botUpdate, "PUT", path, strings.Replace(body, "先问我", "一定先问我", 1), true)
	if q = botRequest(t, s, out); code != 200 || q.Level != risk.L1 || !card().Ready {
		t.Fatalf("改设定：%d %v", code, out)
	}
	approveIt(t, s, q.ID)
	if c := card(); c.Job != nil || c.Persona != "发布前一定先问我" {
		t.Fatalf("改完：%+v", c)
	}

	// 改 Hermes 的模型或接口密钥时，它的智能体一起换；命令的等级不变。
	if sync := s.botSync("web-1", "hermes-docker", true); !strings.Contains(sync, " "+profile) || risk.New().Classify("true"+sync).Level > risk.L1 {
		t.Fatalf("同步的命令不对：%s", sync)
	}
	if s.botSync("web-1", "hermes-2", true) != "" || s.botSync("web-2", "hermes-docker", true) != "" {
		t.Fatal("别的 Hermes 不用同步")
	}

	// 删除是高危；做完了卡片才没有，旧会话还在，但不能接着聊。
	code, out = botWeb(t, s, s.botDelete, "DELETE", path, "", true)
	if q = botRequest(t, s, out); code != 200 || q.Level != risk.L2 {
		t.Fatalf("删除：%d %v", code, q.Level)
	}
	if card() == nil {
		t.Fatal("没批准之前不能删掉卡片")
	}
	approveIt(t, s, q.ID)
	if card() != nil {
		t.Fatal("删完以后卡片应该没有了")
	}
	if code, _ = botWeb(t, s, s.botUpdate, "PUT", path, body, true); code != 404 {
		t.Fatalf("删掉的不能再改：%d", code)
	}
	if code, _ = botWeb(t, s, s.agentChatSend, "POST", "", send, true); code != 400 {
		t.Fatalf("删掉的不能再聊：%d", code)
	}
	if auditCount(t, s, "agents.bot") < 5 {
		t.Fatal("每次改动都要写审计")
	}
}

// 没做成的要说清楚；主机或容器已经没有了时可以只从列表里移走。
func TestBotFailed(t *testing.T) {
	s, _ := linkSetup(t)
	c := agentCard{V: 1, Host: "web-1", Kind: "hermes", Role: "general", Container: "hermes-docker", Profile: "bot-1a2b3c", Name: "写手",
		botCard: botCard{Face: "ghost.rose", Job: &botJob{Op: "create", Request: "gone"}}}
	if err := s.cardSave(c); err != nil {
		t.Fatal(err)
	}
	got, _ := s.crewCard("web-1", "hermes", c.Profile)
	if got.Ready || got.Job == nil || got.Job.State != "failed" || got.Job.Error == "" {
		t.Fatalf("%+v", got.Job)
	}
	if code, out := botWeb(t, s, s.botDelete, "DELETE", "/web-1/"+c.Profile+"?keep=1", "", true); code != 200 || len(out["requests"].([]any)) != 0 {
		t.Fatalf("%d %v", code, out)
	}
	if got, _ = s.crewCard("web-1", "hermes", c.Profile); got != nil {
		t.Fatal("应该移走了")
	}
}

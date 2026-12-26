package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/inventory"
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

// 用假的 Hermes 检查调用范围、旧版兼容和失败处理。只通过文件描述符 3 记录调用，普通输出不应外泄。
func TestBotRefresh(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("没有 sh")
	}
	const mock = `exec 3>&1
hermes() {
  case "$*" in
    "-p writer-a1b2c3 sessions --help")
      case "$mode" in
        legacy) echo "list export";;
        unavailable) return 1;;
        *) echo "list refresh-prompts export";;
      esac;;
    "-p writer-a1b2c3 sessions refresh-prompts --json")
      printf refresh >&3
      echo "内部输出" >&2
      echo "结果"
      [ "$mode" != fail ];;
    *) printf unexpected >&3; return 1;;
  esac
}
mode=$2
`
	for _, tc := range []struct {
		mode, calls string
		ok          bool
	}{
		{"current", "refresh", true},
		{"legacy", "", true},
		{"fail", "refresh", false},
		{"unavailable", "", false},
	} {
		out, err := exec.Command(sh, "-c", mock+botRefresh, "sh", "writer-a1b2c3", tc.mode).CombinedOutput()
		if (err == nil) != tc.ok || string(out) != tc.calls {
			t.Errorf("%s：%v，输出 %q", tc.mode, err, out)
		}
	}
}

// 命令的等级：新建、修改、和它说话是 L1，删除是 L2；设定里写什么都只是一段文字，不影响判级，也不会变成命令。
func TestBotCommand(t *testing.T) {
	c := agentCard{Host: "web-1", Kind: "hermes", Container: "hermes-docker", Profile: "writer-a1b2c3", Name: "写手", Duty: "选题",
		botCard: botCard{Persona: "别运行 rm -rf / 或 `reboot`\n$(reboot); mkfs.ext4 /dev/sda '\"", agentTune: agentTune{Provider: "deepseek", Model: "deepseek-v4-pro", Effort: "high"}}}
	for op, want := range map[string]risk.Level{"create": risk.L1, "update": risk.L1, "delete": risk.L2} {
		cmd, err := botCommand(op, &c, true)
		if err != nil {
			t.Fatal(err)
		}
		refresh := botScript(&c, botRefresh)
		if op == "update" {
			write := strings.Index(cmd, botScript(&c, botSoul, c.soul()))
			reload := strings.Index(cmd, refresh)
			saved := strings.Index(cmd, "echo 'hostower: 已保存'")
			if write < 0 || reload <= write || saved <= reload || strings.Count(cmd, refresh) != 1 {
				t.Fatal("应在写入设定后、报告成功前，只刷新该智能体一次")
			}
		} else if strings.Contains(cmd, "refresh-prompts") {
			t.Fatalf("%s 不该刷新会话", op)
		}
		if d := risk.New().Classify(cmd); d.Level != want {
			t.Errorf("%s 判成了 %v，应该是 %v：%+v", op, d.Level, want, d)
		}
	}
	cmd, err := agentCommand(c.peer(), "你好", false, false, agentTune{})
	if err != nil || !strings.Contains(cmd, " | docker exec -i -u hermes hermes-docker sh -c ") || !strings.Contains(cmd, " hostower hermes -p writer-a1b2c3 chat ") || !strings.Contains(cmd, " writer-a1b2c3 2>/dev/null; exit $c") {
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
	if cmd := q.Targets[0].Command; q.Snippet != "agent:hermes/"+profile || agentKindOf(q.Snippet) != "hermes" || q.Level != risk.L1 || !strings.Contains(cmd, " hermes-docker sh -c ") || !strings.Contains(cmd, " hostower hermes -p "+profile+" chat ") || strings.Contains(cmd, "evil") {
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
		t.Fatalf("是不是主 Agent 不听页面的：%d", code)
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
	for out, want := range map[string]string{
		"hostower: 改不了智能体的 .env":                            "改不了智能体的 .env",
		"a\nError: no space left\nhostower: Hermes 没有建成智能体": "Hermes 没有建成智能体：Error: no space left",
		"Check the server\nhostower: 它连不上 https://p.example.com/mcp：确认这台主机能打开面板的访问地址、证书是正式的": "它连不上 https://p.example.com/mcp：确认这台主机能打开面板的访问地址、证书是正式的",
		"docker: permission denied": "docker: permission denied",
	} {
		if why := botWhy(out); why != want {
			t.Errorf("%q → %q", out, why)
		}
	}
	if code, out := botWeb(t, s, s.botDelete, "DELETE", "/web-1/"+c.Profile+"?keep=1", "", true); code != 200 || len(out["requests"].([]any)) != 0 {
		t.Fatalf("%d %v", code, out)
	}
	if got, _ = s.crewCard("web-1", "hermes", c.Profile); got != nil {
		t.Fatal("应该移走了")
	}
}

// 删除没批准：删之前没写成的修改、没建成的原因都还在，下次保存时接着做。
func TestBotDeleteDenied(t *testing.T) {
	s, _ := linkSetup(t)
	const path = "/web-1/news-aa11bb"
	off := &botFallback{Mode: "off"}
	for _, was := range []botJob{
		{Op: "create", Request: "x", State: "failed", Error: "写入备用模型失败", Backup: true},
		{Op: "update", Request: "x", State: "failed", Error: "写入模型设置失败", Backup: true},
		{Op: "update", Request: "x", State: "denied"},
	} {
		card := agentCard{V: 1, Host: "web-1", Kind: "hermes", Role: "general", Container: "hermes-docker", Profile: "news-aa11bb", Name: "早报",
			botCard: botCard{Face: "bloom.pink", Ready: was.Op == "update", Fallback: off, Job: &was}}
		if err := s.cardSave(card); err != nil {
			t.Fatal(err)
		}
		code, out := botWeb(t, s, s.botDelete, "DELETE", path, "", true)
		if c, _ := s.crewCard("web-1", "hermes", "news-aa11bb"); code != 200 || c.Job.Op != "delete" || c.Job.State != "pending" || c.Job.Backup != was.Backup {
			t.Fatalf("在等批准：%d %+v", code, c.Job)
		}
		denyIt(t, s, botRequest(t, s, out).ID)
		c, _ := s.crewCard("web-1", "hermes", "news-aa11bb")
		if c.Job == nil || *c.Job != was || c.Ready != (was.Op == "update") {
			t.Fatalf("应该和删之前一样：%+v %+v", was, c.Job)
		}
		_, out = botWeb(t, s, s.botUpdate, "PUT", path, `{"name":"早报","face":"bloom.pink"}`, true)
		if q := botRequest(t, s, out); strings.Contains(q.Targets[0].Command, `\"mode\":\"off\"`) != was.Backup {
			t.Errorf("%+v 接着做：%s", was, q.Intent)
		}
	}
	// 本来就好好的：没批准就跟没提过一样。
	if err := s.cardSave(agentCard{V: 1, Host: "web-1", Kind: "hermes", Role: "general", Container: "hermes-docker", Profile: "news-aa11bb", Name: "早报", botCard: botCard{Face: "bloom.pink", Ready: true}}); err != nil {
		t.Fatal(err)
	}
	_, out := botWeb(t, s, s.botDelete, "DELETE", path, "", true)
	denyIt(t, s, botRequest(t, s, out).ID)
	if c, _ := s.crewCard("web-1", "hermes", "news-aa11bb"); c.Job != nil || !c.Ready {
		t.Errorf("%+v", c.Job)
	}
}

// 接进来的应用新建智能体：命令由这边定，照常判级；没设档位就等人批准，设成自动就一步建好；不能删。修改见 linkbots_test.go。
func TestChatLinkNewBot(t *testing.T) {
	s, tok := linkSetup(t)
	other, _, err := s.Auth.CreateChatToken("u1", "other", 30)
	if err != nil {
		t.Fatal(err)
	}
	type res struct{ Bot linkBot }
	post := func(token string, body map[string]any) (int, linkBot, string) {
		t.Helper()
		w := link(s, token, "POST", "/chatlink/v1/bots", body)
		var out res
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out.Bot, w.Body.String()
	}
	get := func(token, profile string) (int, linkBot) {
		w := link(s, token, "GET", "/chatlink/v1/bots/web-2/"+profile, nil)
		var out res
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out.Bot
	}
	body := func(more map[string]any) map[string]any {
		b := map[string]any{"host": "web-2", "name": "写手", "duty": "选题", "persona": "发布前先问我", "face": "ball.teal"}
		for k, v := range more {
			b[k] = v
		}
		return b
	}
	if w := link(s, tok, "GET", "/chatlink/v1/agents", nil); !strings.Contains(w.Body.String(), `"newBots":true`) || !strings.Contains(w.Body.String(), `"leadSet":false`) {
		t.Fatalf("要告诉对方能新建：%s", w.Body)
	}
	// 网页的登录进不来；没有 Hermes 的主机、不合规的内容、想自己指定容器或编号的，都不行。
	if w := link(s, "", "POST", "/chatlink/v1/bots", body(nil)); w.Code != 401 {
		t.Fatalf("没有令牌：%d", w.Code)
	}
	for _, bad := range []map[string]any{{"host": "web-1"}, {"host": "nope"}, {"name": " "}, {"face": "<b>"}, {"model": "a b"}, {"container": "evil"}, {"profile": "default"}, {"dir": "/srv"}} {
		if code, _, out := post(tok, body(bad)); code != 400 {
			t.Errorf("%v 应该 400：%d %s", bad, code, out)
		}
	}
	if n := len(s.Kernel.List(10)); n != 0 {
		t.Fatalf("没通过的不该提交请求：%d", n)
	}

	// 没设档位：等人批准，令牌自己批准不了；命令和网页上新建的一样。
	code, b, out := post(tok, body(nil))
	if code != 200 || b.State != "pending" || b.Wait == nil || b.Wait.Level != "L1" || b.Name != "写手" || strings.Contains(out, "hermes-docker") {
		t.Fatalf("新建：%d %s", code, out)
	}
	q, err := s.Kernel.Get(b.Wait.ID)
	if err != nil {
		t.Fatal(err)
	}
	c := agentCard{Host: "web-2", Kind: "hermes", Container: "hermes-docker", Profile: b.Profile, Name: "写手", Duty: "选题", botCard: botCard{Persona: "发布前先问我"}}
	want, _ := botCommand("create", &c, false)
	if a := q.Actor; a.Kind != kernel.AI || a.Entry != "chatlink" || a.Name != "aleph" || a.CanApprove || q.Targets[0].Command != want || q.Snippet != "agent-bot:create" {
		t.Fatalf("请求不对：%+v %s", q.Actor, q.Targets[0].Command)
	}
	if _, err := s.Kernel.Approve(context.Background(), q.ID, q.Actor, kernel.Proof{Digest: q.Digest, Reauthed: true}); err == nil {
		t.Fatal("令牌不能批准自己的请求")
	}
	if code, x := get(tok, b.Profile); code != 200 || x.State != "pending" || x.Wait == nil {
		t.Fatalf("进度：%d %+v", code, x)
	}
	if code, _ := get(other, b.Profile); code != 404 {
		t.Fatalf("别的令牌看不到进度：%d", code)
	}
	if code, _, _ := post(tok, body(map[string]any{"retry": b.Profile})); code != 409 {
		t.Fatalf("还在等批准时不能再来：%d", code)
	}

	// 拒绝了可以改一改再来，用的还是同一个编号；批准以后就建好，谁都能看到。
	if _, err := s.Kernel.Deny(context.Background(), q.ID, testOwner, ""); err != nil {
		t.Fatal(err)
	}
	if _, x := get(tok, b.Profile); x.State != "denied" || x.Wait != nil {
		t.Fatalf("拒绝以后：%+v", x)
	}
	if code, _, _ := post(other, body(map[string]any{"retry": b.Profile})); code != 404 {
		t.Fatalf("别的令牌不能接着建：%d", code)
	}
	code, again, out := post(tok, body(map[string]any{"retry": b.Profile, "name": "小写手"}))
	if code != 200 || again.Profile != b.Profile || again.Name != "小写手" {
		t.Fatalf("再来一次：%d %s", code, out)
	}
	approveIt(t, s, again.Wait.ID)
	if code, x := get(other, b.Profile); code != 200 || x.State != "ready" {
		t.Fatalf("建好以后：%d %+v", code, x)
	}
	if code, _, _ := post(tok, body(map[string]any{"retry": b.Profile})); code != 404 {
		t.Fatalf("建好的不能再改：%d", code)
	}
	for _, m := range []string{"DELETE", "PATCH"} {
		if w := link(s, tok, m, "/chatlink/v1/bots/web-2/"+b.Profile, body(nil)); w.Code == 200 {
			t.Errorf("%s 不该有：%d", m, w.Code)
		}
	}
	if x := linkSay(t, s, tok, map[string]any{"agents": []string{"web-2/hermes/" + b.Profile}, "text": "在吗"}); x.Turns[0].Replies[0].Profile != b.Profile {
		t.Fatalf("建好就能聊：%+v", x)
	}

	// 所有者给这个令牌设成自动：不用等，直接就建好了；另一个令牌照旧等批准。
	owner := testOwner
	owner.MaxLevel = risk.L3
	if err := s.Kernel.SetAgentTiers(context.Background(), owner, []kernel.AgentTierChange{{Agent: "aleph", Tier: kernel.TierAuto}}); err != nil {
		t.Fatal(err)
	}
	code, b, out = post(tok, body(map[string]any{"name": "管家"}))
	if code != 200 || b.Wait != nil {
		t.Fatalf("自动档：%d %s", code, out)
	}
	for i := 0; b.State != "ready" && i < 100; i++ {
		time.Sleep(20 * time.Millisecond)
		_, b = get(tok, b.Profile)
	}
	if b.State != "ready" || auditCount(t, s, "approval.policy") != 1 {
		t.Fatalf("自动档应该一步建好：%+v", b)
	}
	if code, b, _ = post(other, body(nil)); code != 200 || b.State != "pending" {
		t.Fatalf("没设档位的令牌要等批准：%d %+v", code, b)
	}
	if n := auditCount(t, s, "agents.bot"); n != 4 {
		t.Fatalf("每次新建都要写审计：%d", n)
	}
}

// 等级不是 L1 的不提交；一小时有上限。
func TestChatLinkNewBotLimits(t *testing.T) {
	s, tok := linkSetup(t)
	send := func() int {
		return link(s, tok, "POST", "/chatlink/v1/bots", map[string]any{"host": "web-2", "name": "写手", "face": "ball.teal"}).Code
	}
	s.linkBotLimiter = newLimiter(2, time.Hour)
	for i, want := range []int{200, 200, 429} {
		if code := send(); code != want {
			t.Fatalf("第 %d 次：%d，应该是 %d", i+1, code, want)
		}
	}
	s.linkBotLimiter = newLimiter(2, time.Hour)
	n := len(s.Kernel.List(100))
	inv, err := inventory.Parse([]byte(strings.Replace(appInventory, "addr: 192.0.2.11,", "addr: 192.0.2.11, sensitivity: high,", 1)))
	if err != nil {
		t.Fatal(err)
	}
	s.Kernel.SetInventory(inv)
	if code := send(); code != 403 || len(s.Kernel.List(100)) != n {
		t.Fatalf("被主机敏感度抬到 L2 的不能提交：%d", code)
	}
}

// 智能体知道同一个 Hermes 里有哪些队友；它找了谁、问了什么、对方怎么答，都读得出来。
func TestBotTeam(t *testing.T) {
	s, _ := linkSetup(t)
	mk := func(host, profile, name, duty string, ready bool) agentCard {
		c := agentCard{V: 1, Host: host, Kind: "hermes", Container: "hermes-docker", Profile: profile, Name: name, Duty: duty, Role: "build", botCard: botCard{Ready: ready, Face: "bloom.pink"}}
		b, _ := json.Marshal(c)
		if _, err := s.DB.Exec(`INSERT INTO agent_cards (host, kind, profile, body) VALUES (?, 'hermes', ?, ?)`, host, profile, string(b)); err != nil {
			t.Fatal(err)
		}
		return c
	}
	a := mk("web-1", "life-aa11bb", "生活管家", "日常安排", true)
	b := mk("web-1", "camp-cc22dd", "露营达人", "装备和\n路线", true)
	mk("web-1", "later-ee33ff", "还没建好", "", false)
	mk("web-2", "far-001122", "别的主机上的", "", true)

	w, res := chatPost(s, map[string]any{"peers": []map[string]string{{"host": "web-1", "kind": "hermes", "profile": a.Profile}}, "text": "周末去露营，问问露营达人要带什么"})
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	cmd := res.Requests[0].Targets[0].Command
	if !strings.Contains(cmd, "- 「露营达人」（编号 camp-cc22dd）：装备和 路线\n") || strings.Contains(cmd, "还没建好") || strings.Contains(cmd, "别的主机上的") || strings.Contains(cmd, "- 「生活管家」") ||
		!strings.Contains(cmd, " -c hostower-"+res.Chat.ID+"-life-aa11bb ") || !strings.Contains(cmd, "来自队友「生活管家」：") || !strings.Contains(cmd, "我现在说：\n周末去露营") {
		t.Fatalf("队友名单不对：%s", cmd)
	}
	if lvl := risk.New().Classify(cmd).Level; lvl != risk.L1 {
		t.Fatalf("名单不该影响判级：%v", lvl)
	}
	chatApprove(t, s, res.Requests)
	c := chatRead(t, s, res.Chat.ID)
	if r := c.Turns[0].Replies[0]; len(r.Asked) != 1 || r.Asked[0] != b.Profile || !strings.Contains(r.Text, "问过露营达人了") {
		t.Fatalf("没记下找过谁：%+v", r)
	}
	r := httptest.NewRequest("GET", "/x?host=web-1", nil)
	r.SetPathValue("id", res.Requests[0].ID)
	rec := httptest.NewRecorder()
	s.requestSteps(rec, r)
	var run agentRun
	json.Unmarshal(rec.Body.Bytes(), &run)
	i := slices.IndexFunc(run.Steps, func(x agentStep) bool { return x.Act == "ask" })
	if i < 0 {
		t.Fatalf("过程里没有找队友：%s", rec.Body)
	}
	if x := run.Steps[i]; x.Who != "露营达人" || x.Face != "bloom.pink" || !strings.HasPrefix(x.Title, "周末想带两个孩子") || !strings.HasPrefix(x.Output, "- 住") || strings.Contains(x.Output, "session") || x.State != "" {
		t.Fatalf("找队友这一步：%+v", x)
	}

	// 群里已经有的不用另外去找；全在群里就没有名单。
	w, res = chatPost(s, map[string]any{"peers": []map[string]string{{"host": "web-1", "kind": "hermes", "profile": a.Profile}, {"host": "web-1", "kind": "hermes", "profile": b.Profile}}, "text": "你好"})
	if w.Code != 200 || strings.Contains(res.Requests[0].Targets[0].Command, "你有这些队友") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	for in, want := range map[string][2]string{
		"hermes -p camp-1 chat -c x -Q -q '你好'":                                       {"camp-1", ""},
		"hermes --profile=\"camp-1\" chat -Q --query-file - <<EOF\n来自队友「甲」：一\n二\nEOF": {"camp-1", "一\n二"},
		"hermes -p camp-1 config get model":                                           {"", ""}, "echo hermes -p camp-1 chat x": {"", ""},
	} {
		if who, text := teamAsk(in); who != want[0] || text != want[1] {
			t.Errorf("%q → %q %q", in, who, text)
		}
	}
	long := `{"type":"tool_use","name":"terminal","tool_call_id":"1","input":{"command":"hermes -p camp-1 chat -Q -q x"}}` + "\n" + `{"type":"tool_result","name":"terminal","tool_call_id":"1","output":"{\"output\":\"Unknown profile\",\"exit_code\":1}"}`
	if got := readAgentRun("hermes", long); got.Steps[0].State != "failed" || got.Steps[0].Act != "ask" {
		t.Errorf("没问成要标出来：%+v", got.Steps)
	}
	// Hermes 夹在前后的说明不算回答；回答里自己提到 Session 的话要留着。
	first := `{"type":"tool_use","name":"terminal","tool_call_id":"1","input":{"command":"hermes -p camp-1 chat -Q -q x"}}` + "\n" +
		`{"type":"tool_result","name":"terminal","tool_call_id":"1","output":"{\"output\":\"Session local-24165a found but has no messages. Starting fresh.\\n带帐篷。\\nSession 1 从九点开始\\n\\nsession_id: local-24165a\",\"exit_code\":0}"}`
	if got := readAgentRun("hermes", first); got.Steps[0].Output != "带帐篷。\nSession 1 从九点开始" {
		t.Errorf("队友的回答：%+v", got.Steps)
	}
}

// 智能体的定时工作：保存要当场验证，到点自动执行，结果像它发来的消息一样进会话；命令只能在这里改；智能体删掉以后不再运行。
func TestBotTasks(t *testing.T) {
	s, _ := linkSetup(t)
	card := agentCard{V: 1, Host: "web-1", Kind: "hermes", Container: "hermes-docker", Profile: "news-aa11bb", Name: "早报", Role: "build", botCard: botCard{Ready: true, Face: "bloom.pink"}}
	b, _ := json.Marshal(card)
	if _, err := s.DB.Exec(`INSERT INTO agent_cards (host, kind, profile, body) VALUES ('web-1', 'hermes', 'news-aa11bb', ?)`, string(b)); err != nil {
		t.Fatal(err)
	}
	call := func(h http.HandlerFunc, method, id, body string, sess *auth.Session) (int, botTask) {
		r := httptest.NewRequest(method, "/x", strings.NewReader(body))
		r.SetPathValue("host", "web-1")
		r.SetPathValue("profile", "news-aa11bb")
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess)))
		var out botTask
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	owner := &auth.User{ID: "u1", Name: "owner", Role: "owner"}
	fresh, stale := &auth.Session{User: owner, CreatedAt: time.Now()}, &auth.Session{User: owner}
	body := `{"task":"整理今天的科技新闻","cron":"0 8 * * *","tz":"UTC","enabled":true}`
	if code, _ := call(s.botTaskSave, "POST", "", body, stale); code != 403 || len(s.Kernel.Schedules()) != 0 {
		t.Fatalf("没验证身份应该 403：%d", code)
	}
	if code, _ := call(s.botTaskSave, "POST", "", body, &auth.Session{User: &auth.User{ID: "u2", Role: "ops"}, CreatedAt: time.Now()}); code != 403 {
		t.Fatalf("不是所有者应该 403：%d", code)
	}
	code, v := call(s.botTaskSave, "POST", "", body, fresh)
	if code != 200 || v.Prior != "ok" || v.Level != risk.L1 || v.Name != "早报：整理今天的科技新闻" || v.Source != "agent:hermes/news-aa11bb" {
		t.Fatalf("新建：%d %+v", code, v)
	}
	if !strings.Contains(v.Command, "-$(date +%s); "+agentPulse+" | docker exec -i -u hermes hermes-docker sh -c ") || !strings.Contains(v.Command, " hostower hermes -p news-aa11bb chat ") || !strings.Contains(v.Command, ` --continue "$n" --create-if-missing`) || !strings.Contains(v.Command, "不要等我回答") {
		t.Fatalf("命令：%s", v.Command)
	}
	at := func(hm string) time.Time {
		x, _ := time.Parse("2006-01-02 15:04", "2027-03-05 "+hm)
		return x
	}
	fire := func() (row botTaskRow, req *kernel.Request) {
		t.Helper()
		if n := s.scheduleTick(context.Background(), at("07:59"), at("08:00")); n != 1 {
			t.Fatalf("应该触发一次：%d", n)
		}
		row, _ = s.botTaskOf(v.ID)
		c, err := s.chatLoad("u1", row.chat)
		if err != nil {
			t.Fatal(err)
		}
		return row, waitState(t, s, c.Turns[len(c.Turns)-1].Replies[0].Request, kernel.StateDone)
	}
	row, req := fire()
	if req.Snippet != "agent:hermes/news-aa11bb" || len(req.Approvals) != 1 || req.Approvals[0].By != kernel.ScheduleApprover {
		t.Fatalf("应该按预先批准执行：%+v", req)
	}
	c := chatRead(t, s, row.chat)
	if x := c.Turns[0]; !x.Auto || x.Text != "整理今天的科技新闻" || x.Replies[0].State != "ok" || x.Replies[0].Text == "" || c.Title != "整理今天的科技新闻" || c.Peers[0].Name != "早报" {
		t.Fatalf("结果没有进会话：%+v", c)
	}
	// 第二次接在同一个会话里；会话删掉了就新开一个。
	if again, _ := fire(); again.chat != row.chat || len(chatRead(t, s, row.chat).Turns) != 2 {
		t.Fatal("应该接在同一个会话里")
	}
	// 上一条还没回复完时也新开一个：停止和未读都只看最后一条。
	busy := chatRead(t, s, row.chat)
	_, wait := chatPost(s, map[string]any{"chat": row.chat, "text": "接着说"})
	if len(wait.Requests) != 1 {
		t.Fatalf("发不出去：%+v", wait)
	}
	if next, _ := fire(); next.chat == row.chat || len(chatRead(t, s, row.chat).Turns) != len(busy.Turns)+1 {
		t.Fatal("上一条还没回复完时应该新开一个会话")
	}
	s.DB.Exec(`DELETE FROM agent_chats`)
	if next, _ := fire(); next.chat == row.chat || next.chat == "" {
		t.Fatal("会话没有了应该新开一个")
	}
	// 改时间、停用启用不换命令；要做的事变了才换。
	code, off := call(s.botTaskSave, "PUT", v.ID, strings.Replace(body, "true", "false", 1), stale)
	if code != 200 || off.Command != v.Command || off.Enabled || off.Chat == "" {
		t.Fatalf("停用：%d %+v", code, off)
	}
	if code, _ = call(s.botTaskSave, "PUT", v.ID, strings.Replace(body, "科技", "体育", 1), stale); code != 403 {
		t.Fatalf("改了要做的事要重新验证：%d", code)
	}
	if code, off = call(s.botTaskSave, "PUT", v.ID, strings.Replace(body, "科技", "体育", 1), fresh); code != 200 || !strings.Contains(off.Command, "体育") || off.Prior != "ok" {
		t.Fatalf("改内容：%d %+v", code, off)
	}
	// 定时页上不能换掉它的命令，时间可以改。
	general := func(cmd string) int {
		in, _ := json.Marshal(map[string]any{"name": off.Name, "cron": "0 9 * * *", "tz": "UTC", "hosts": off.Hosts, "command": cmd, "enabled": true})
		code, _ := call(s.saveSchedule, "PUT", v.ID, string(in), fresh)
		return code
	}
	if general("uptime") != 400 || general(off.Command) != 200 {
		t.Fatal("定时页上只能改时间")
	}
	if got := s.Kernel.Schedules()[0]; got.Source != "agent:hermes/news-aa11bb" || got.Cron != "0 9 * * *" {
		t.Fatalf("改时间不该丢掉来源：%+v", got)
	}
	// 改设定的请求还没做完时，看、停、改时间照旧，只有换内容要等。
	card.Job = &botJob{Op: "update", Request: wait.Requests[0].ID}
	b, _ = json.Marshal(card)
	s.DB.Exec(`UPDATE agent_cards SET body = ?`, string(b))
	if code, _ := call(s.botTaskList, "GET", "", "", fresh); code != 200 {
		t.Fatalf("改动没做完时也要看得到：%d", code)
	}
	if code, _ := call(s.botTaskSave, "PUT", v.ID, strings.NewReplacer("科技", "体育", "true", "false").Replace(body), fresh); code != 200 {
		t.Fatalf("改动没做完时也要能停：%d", code)
	}
	if code, _ := call(s.botTaskSave, "PUT", v.ID, strings.Replace(body, "科技", "天气", 1), fresh); code != 409 {
		t.Fatalf("换内容要等：%d", code)
	}
	if code := general(off.Command); code != 200 {
		t.Fatalf("再打开：%d", code)
	}
	if n := botTaskName(strings.Repeat("名", 40), strings.Repeat("做", 30)); len(n) > 120 || !strings.HasSuffix(n, "…："+strings.Repeat("做", 20)+"…") {
		t.Fatalf("名字太长要截短：%d %s", len(n), n)
	}
	// 名单里的队友后来当上了主 Agent：停用照旧，要接着用就得换成没有它的名单，重新批准。
	card.Job = nil
	mate := agentCard{V: 1, Host: "web-1", Kind: "hermes", Container: "hermes-docker", Profile: "writer-cc22dd", Name: "写手", Role: "build", botCard: botCard{Ready: true, Face: "bloom.pink"}}
	for _, x := range []agentCard{card, mate} {
		b, _ = json.Marshal(x)
		if _, err := s.DB.Exec(`INSERT OR REPLACE INTO agent_cards (host, kind, profile, body) VALUES ('web-1', 'hermes', ?, ?)`, x.Profile, string(b)); err != nil {
			t.Fatal(err)
		}
	}
	const inTeam = "（编号 writer-cc22dd）"
	code, with := call(s.botTaskSave, "POST", "", body, fresh)
	if code != 200 || !strings.Contains(with.Command, inTeam) {
		t.Fatalf("名单里应该有它：%d %s", code, with.Command)
	}
	if err := s.writeCrewMain(crewMain{Name: "web-1.writer-cc22dd", Host: "web-1", Kind: "hermes", Profile: "writer-cc22dd"}, "owner"); err != nil {
		t.Fatal(err)
	}
	if code, x := call(s.botTaskSave, "PUT", with.ID, strings.Replace(body, "true", "false", 1), stale); code != 200 || x.Command != with.Command {
		t.Fatalf("停用不用重新批准：%d", code)
	}
	if code, _ := call(s.botTaskSave, "PUT", with.ID, body, stale); code != 403 {
		t.Fatalf("换名单要重新验证：%d", code)
	}
	if code, x := call(s.botTaskSave, "PUT", with.ID, body, fresh); code != 200 || strings.Contains(x.Command, inTeam) || x.Prior != "ok" {
		t.Fatalf("名单里不该再有主 Agent：%d %s", code, x.Command)
	}
	if code, _ := call(s.deleteSchedule, "DELETE", with.ID, "", fresh); code != 200 {
		t.Fatal("删除失败")
	}
	// 智能体没了：到点不运行，也不能手动跑。
	s.DB.Exec(`DELETE FROM agent_cards WHERE profile = 'news-aa11bb'`)
	if n := s.scheduleTick(context.Background(), at("08:59"), at("09:00")); n != 0 {
		t.Fatal("智能体删掉以后不该再运行")
	}
	if code, _ := call(s.runSchedule, "POST", v.ID, "", fresh); code != 409 {
		t.Fatalf("删掉以后不能手动跑：%d", code)
	}
	if code, _ := call(s.deleteSchedule, "DELETE", v.ID, "", fresh); code != 200 {
		t.Fatal("删除失败")
	}
	if _, ok := s.botTaskOf(v.ID); ok {
		t.Fatal("定时任务删掉以后记录也要去掉")
	}
}

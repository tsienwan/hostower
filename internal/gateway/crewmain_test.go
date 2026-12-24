package gateway

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/secrets"
)

// readyBot 放一个已经建好的智能体。
func readyBot(t *testing.T, s *Server, profile, name string) agentCard {
	t.Helper()
	c := agentCard{V: 1, Host: "web-1", Kind: "hermes", Role: "general", Container: "hermes-docker", Profile: profile, Name: name, botCard: botCard{Face: "ghost.rose", Ready: true}}
	if err := s.cardSave(c); err != nil {
		t.Fatal(err)
	}
	return c
}

// mainSetup 在 linkSetup 上加一个凭据存储：令牌要存成凭据，执行时才取得出来。
func mainSetup(t *testing.T) (*Server, string) {
	t.Helper()
	s, tok := linkSetup(t)
	s.Secrets = secrets.New(s.DB, make([]byte, 32))
	k, err := kernel.New(kernel.Config{DataDir: t.TempDir(), Secret: s.Secrets.Get}, s.DB, risk.New(), audit.Open(s.DB, nil), executor.Registry{"sim": executor.NewSim()}, s.Kernel.Inventory())
	if err != nil {
		t.Fatal(err)
	}
	s.Kernel = k
	return s, tok
}

// approveFail 批准一个会失败的请求，等它结束。
func approveFail(t *testing.T, s *Server, id string) {
	t.Helper()
	q, err := s.Kernel.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Kernel.Approve(context.Background(), id, testOwner, kernel.Proof{Digest: q.Digest, Reauthed: true}); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, id, kernel.StateFailed)
}

func setMain(t *testing.T, s *Server, body string) (int, map[string]any) {
	t.Helper()
	return botWeb(t, s, s.crewSetMain, "PUT", "", body, true)
}

func tokenNames(t *testing.T, s *Server) string {
	t.Helper()
	all, err := s.Auth.MCPTokens()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, x := range all {
		out = append(out, x.Name)
	}
	return strings.Join(out, " ")
}

func denyIt(t *testing.T, s *Server, id string) {
	t.Helper()
	if _, err := s.Kernel.Deny(context.Background(), id, testOwner, ""); err != nil {
		t.Fatal(err)
	}
}

// 接一个智能体当主 Agent 的命令：L1；令牌只走标准输入，命令里没有；试连不上会撤掉。
func TestBotLinkCommand(t *testing.T) {
	c := agentCard{Host: "web-1", Kind: "hermes", Container: "hermes-docker", Profile: "writer-a1b2c3", Name: "写手"}
	cmd, err := botLinkCommand(&c, "https://hostower.example.com/mcp", false)
	if err != nil {
		t.Fatal(err)
	}
	// 重新接一次现在的主 Agent：用的是它原来的令牌，没接上也不能清掉。
	if again, _ := botLinkCommand(&c, "https://hostower.example.com/mcp", true); strings.Contains(again, "config unset") || risk.New().Classify(again).Level != risk.L1 {
		t.Errorf("重新接时不撤：%s", again)
	}
	if lvl := risk.New().Classify(containerUp(c.Container) + cmd).Level; lvl != risk.L1 {
		t.Errorf("判成了 %v：%s", lvl, cmd)
	}
	create, _ := botCommand("create", &c, false)
	if lvl := risk.New().Classify(create + "; " + cmd).Level; lvl != risk.L1 {
		t.Errorf("新建时一起接的判成了 %v", lvl)
	}
	for _, want := range []string{"docker exec -i -u hermes hermes-docker sh -c ", "hermes -p writer-a1b2c3 config set mcp_servers.hostower.url 'https://hostower.example.com/mcp'",
		"'Bearer ${HOSTOWER_MCP_TOKEN}'", "timeout 90 docker exec -u hermes hermes-docker hermes -p writer-a1b2c3 mcp test hostower ", "config unset mcp_servers.hostower"} {
		if !strings.Contains(cmd, want) {
			t.Errorf("少了 %s", want)
		}
	}
	if strings.Contains(cmd, "docker restart") || strings.Contains(cmd, "--yes") {
		t.Error("不用重启容器，也不打断它正在进行的回答")
	}
	// 试连通过以后要单独重新载入它，不然常驻进程里还是 Hermes 本身的令牌。
	if a, b := strings.Index(cmd, " mcp test "), strings.Index(cmd, "hermes -p writer-a1b2c3 gateway restart "); b < 0 || a > b {
		t.Errorf("要先试连、再重新载入：%s", cmd)
	}
	for _, bad := range []string{"", "javascript:x", "https://a'b/mcp", "https://x/mcp?a=$(id)"} {
		if _, err := botLinkCommand(&c, bad, false); err == nil {
			t.Errorf("%q 不能当地址", bad)
		}
	}
	for _, x := range [][3]string{{"web-1", "writer-a1b2c3", "web-1.writer-a1b2c3"}, {"very-long-host-name-in-tokyo-region-01", "some-long-profile-name-a1b2c3", "very-long-.some-long-profile-name-a1b2c3"},
		{"a", strings.Repeat("b", 39), "." + strings.Repeat("b", 39)}} {
		if got := botTokenName(x[0], x[1]); got != x[2] || len(got) > 40 {
			t.Errorf("%s %s → %s", x[0], x[1], got)
		}
	}
}

// 选智能体当主 Agent：接好了才换；没批准、接不上都收回令牌、不换；换走时吊销它的令牌、清掉按它设的档位。
func TestBotAsMain(t *testing.T) {
	s, tok := mainSetup(t)
	a, b := readyBot(t, s, "writer-a1b2c3", "写手"), readyBot(t, s, "offline-d4e5f6", "断网的")
	if _, _, err := s.Auth.CreateMCPToken("u1", "web-1.hermes-docker", 0); err != nil {
		t.Fatal(err)
	}
	if code, _ := setMain(t, s, `{"name":"web-1.hermes-docker","host":"web-1","kind":"hermes"}`); code != 200 {
		t.Fatal(code)
	}
	pick := func(profile string) string { return `{"host":"web-1","kind":"hermes","profile":"` + profile + `"}` }
	if code, _ := botWeb(t, s, s.crewSetMain, "PUT", "", pick(a.Profile), false); code != 403 {
		t.Fatalf("要当场验证：%d", code)
	}
	if code, _ := setMain(t, s, pick("nobody-000000")); code != 404 {
		t.Fatalf("没有的智能体：%d", code)
	}

	// 等批准时主 Agent 不变；没批准就收回令牌。
	code, out := setMain(t, s, pick(a.Profile))
	q := botRequest(t, s, out)
	if code != 200 || q.Level != risk.L1 || q.Snippet != "agent-bot:link" || q.Actor.Kind != kernel.Human || q.State != kernel.StatePending {
		t.Fatalf("接入的请求不对：%d %+v", code, q)
	}
	if n := out["next"].(map[string]any); n["profile"] != a.Profile || n["state"] != "pending" || s.crewMainNow().Profile != "" {
		t.Fatalf("还在等批准：%v", out["next"])
	}
	if !strings.Contains(tokenNames(t, s), "web-1.writer-a1b2c3") {
		t.Fatal("应该签发了令牌")
	}
	if code, _ := botWeb(t, s, s.botUpdate, "PUT", "/web-1/"+a.Profile, `{"name":"写手","face":"cat.sky"}`, true); code != 409 {
		t.Fatalf("正在接时不能改：%d", code)
	}
	// Hermes 只在接上的那一刻读一次工具清单，所以正在接时清单里就要有派任务的那几样；真要用，得等换过去。
	body, err := s.Secrets.Get(mcpSecretName(s.crewNextNow().Token))
	if err != nil {
		t.Fatal(err)
	}
	if w, _ := mcpPost(t, s, string(body), "", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); !strings.Contains(w.Body.String(), `"dispatch_task"`) {
		t.Fatalf("正在接时读到的清单：%s", w.Body)
	}
	if w, _ := mcpPost(t, s, string(body), "", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_agents","arguments":{}}}`); !strings.Contains(w.Body.String(), "主 Agent") || strings.Contains(w.Body.String(), "小克") {
		t.Fatalf("还没换过去就能用了：%s", w.Body)
	}
	denyIt(t, s, q.ID)
	s.crewSettle(context.Background())
	if n := s.crewNextNow(); n.State != "denied" || s.crewMainNow().Name != "web-1.hermes-docker" || strings.Contains(tokenNames(t, s), "writer") {
		t.Fatalf("没批准：%+v %s", n, tokenNames(t, s))
	}

	// 接不上：说清楚原因，不换。
	_, out = setMain(t, s, pick(b.Profile))
	approveFail(t, s, botRequest(t, s, out).ID)
	s.crewSettle(context.Background())
	if n := s.crewNextNow(); n.State != "failed" || !strings.Contains(n.Error, "连不上") || s.crewMainNow().Profile != "" || strings.Contains(tokenNames(t, s), "offline") {
		t.Fatalf("没接上：%+v", n)
	}
	if code, out := botWeb(t, s, s.crewNextDrop, "DELETE", "", "", true); code != 200 || out["next"] != nil {
		t.Fatalf("收起说明：%d %v", code, out["next"])
	}

	// 接上了就换，不用等人打开页面；原来的 Hermes 的令牌是它自己接 Hostower 用的，留着。
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go s.RunCrewMain(ctx)
	_, out = setMain(t, s, pick(a.Profile))
	approveIt(t, s, botRequest(t, s, out).ID)
	// 先存下新的主 Agent，再清掉“正在接”：两样都好了才算换完，不然正好在中间去看会误报。
	for i := 0; (s.crewMainNow().Profile == "" || s.crewNextNow() != nil && s.crewNextNow().open()) && i < 500; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	m := s.crewMainNow()
	if m.Profile != a.Profile || m.Name != "web-1.writer-a1b2c3" || m.By != "owner" || s.crewNextNow() != nil && s.crewNextNow().open() {
		t.Fatalf("应该换过去了：%+v", m)
	}
	if names := tokenNames(t, s); !strings.Contains(names, "web-1.hermes-docker") || !strings.Contains(names, m.Name) {
		t.Fatalf("令牌：%s", names)
	}
	s.crewSettle(context.Background())
	if n := auditCount(t, s, "agents.main"); n != 2 {
		t.Fatalf("换一次写一条审计：%d", n)
	}

	// 它现在有派任务的工具；名单里没有它自己，也不能派给自己；别的智能体的队友里也没有它。
	mt, _ := s.findMCPToken(m.Name)
	if !s.isMain(mt) {
		t.Fatal("它应该是主 Agent")
	}
	l, _ := s.crewListAgents()
	for _, x := range l["agents"].([]map[string]any) {
		if x["profile"] == a.Profile {
			t.Fatal("名单里不该有它自己")
		}
	}
	ai := kernel.Actor{ID: "u1", Name: m.Name, Kind: kernel.AI, Entry: "mcp", MaxLevel: risk.L2}
	if _, err := s.crewDispatch(context.Background(), ai, "web-1", "hermes", a.Profile, "x", "", false); err == nil || !strings.Contains(err.Error(), "你自己") {
		t.Fatalf("不能派给自己：%v", err)
	}
	if note := s.teamNote(b.peer(), "「断网的」", "x", nil); strings.Contains(note, a.Profile) {
		t.Fatalf("别的智能体不能回头找主 Agent：%s", note)
	}

	// 和它聊天：前面带主 Agent 的说明，也带队友名单。
	w, res := chatPost(s, map[string]any{"peers": []map[string]string{{"host": "web-1", "kind": "hermes", "profile": a.Profile}}, "text": "看看磁盘"})
	if w.Code != 200 || !res.Chat.Lead {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if cmd := res.Requests[0].Targets[0].Command; !strings.Contains(cmd, "你是 Hostower 的主 Agent") || !strings.Contains(cmd, "（编号 "+b.Profile+"）") || !strings.Contains(cmd, "我现在说：\n看看磁盘") {
		t.Fatalf("主 Agent 的提示不对：%s", cmd)
	}
	if w := link(s, tok, "GET", "/chatlink/v1/agents?bots=1", nil); !strings.HasPrefix(w.Body.String(), `{"agents":[{"host":"web-1","kind":"hermes","profile":"`+a.Profile+`"`) {
		t.Fatalf("接进来的应用里它排第一：%s", w.Body)
	}

	// 不能删；装着它的 Hermes 不能卸载；改设定时令牌留着。
	if code, _ := botWeb(t, s, s.botDelete, "DELETE", "/web-1/"+a.Profile, "", true); code != 409 {
		t.Fatalf("主 Agent 不能删：%d", code)
	}
	if code, _ := botWeb(t, s, s.botDelete, "DELETE", "/web-1/"+a.Profile+"?keep=1", "", true); code != 409 {
		t.Fatalf("主 Agent 不能移走：%d", code)
	}
	ha := hostApps{Host: "web-1", Installed: make([]installedView, 2)}
	ha.Installed[0].Instance, ha.Installed[1].Instance = "hermes-docker", "hermes-test"
	if !s.mainInstance(ha, "hermes-docker", "hermes-docker") || s.mainInstance(ha, "hermes-test", "hermes-docker") {
		t.Fatal("只拦它住的那个 Hermes")
	}
	edit := func(c agentCard) string {
		t.Helper()
		_, out := botWeb(t, s, s.botUpdate, "PUT", "/web-1/"+c.Profile, `{"name":"`+c.Name+`","duty":"新的介绍","face":"cat.sky"}`, true)
		q := botRequest(t, s, out)
		approveIt(t, s, q.ID)
		return q.Targets[0].Command
	}
	if cmd := edit(a); strings.Contains(cmd, "mcp_servers.hostower") {
		t.Fatalf("主 Agent 改设定时不能清掉它的令牌：%s", cmd)
	}

	// 换回 Hermes：马上生效，智能体的令牌吊销，按它设的档位清掉；再改它的设定时顺手清掉留下的配置。
	owner := testOwner
	owner.MaxLevel = risk.L3
	if err := s.Kernel.SetAgentTiers(context.Background(), owner, []kernel.AgentTierChange{{Agent: m.Name, Tier: kernel.TierAuto}}); err != nil {
		t.Fatal(err)
	}
	if code, out := setMain(t, s, `{"name":"web-1.hermes-docker","host":"web-1","kind":"hermes"}`); code != 200 || s.crewMainNow().Profile != "" {
		t.Fatalf("换回去：%d %v", code, out)
	}
	h, _ := s.Kernel.Inventory().Host("web-1")
	if strings.Contains(tokenNames(t, s), "writer") || s.Kernel.TierFor(m.Name, h).Source == "agent" {
		t.Fatal("令牌和档位都要收回")
	}
	if cmd := edit(a); !strings.Contains(cmd, "mcp_servers.hostower") || risk.New().Classify(cmd).Level != risk.L1 {
		t.Fatalf("不当了以后要清掉留下的配置：%s", cmd)
	}
}

// 新建的时候就选了当主 Agent：一个请求做完；建好了但没接上的，智能体照样算建好。
func TestBotCreateAsMain(t *testing.T) {
	s, _ := mainSetup(t)
	mk := func(name string) (string, *kernel.Request) {
		t.Helper()
		code, out := botWeb(t, s, s.botCreate, "POST", "", `{"host":"web-1","container":"hermes-docker","name":"`+name+`","face":"ghost.rose","main":true}`, true)
		if code != 200 {
			t.Fatalf("%d %v", code, out)
		}
		return out["bot"].(map[string]any)["profile"].(string), botRequest(t, s, out)
	}
	p, q := mk("offline")
	if q.Level != risk.L1 || q.Snippet != "agent-bot:create" || !strings.Contains(q.Intent, "当主 Agent") || strings.Contains(q.Targets[0].Command, "htm_") {
		t.Fatalf("%v %s %s", q.Level, q.Intent, q.Targets[0].Command)
	}
	approveFail(t, s, q.ID)
	s.crewSettle(context.Background())
	if c, _ := s.crewCard("web-1", "hermes", p); !c.Ready || c.Job != nil || s.crewMainNow() != nil || s.crewNextNow().State != "failed" {
		t.Fatalf("建好了但没接上：%+v %+v", c, s.crewNextNow())
	}
	p, q = mk("Assistant")
	approveIt(t, s, q.ID)
	s.crewSettle(context.Background())
	if c, _ := s.crewCard("web-1", "hermes", p); !c.Ready || s.crewMainNow() == nil || s.crewMainNow().Profile != p || s.crewNextNow() != nil {
		t.Fatalf("应该建好、当上主 Agent：%+v %+v", c, s.crewMainNow())
	}
	// 正在新建时不能换别的：新建和接入是同一个请求，换了会把新建一起取消。
	p, q = mk("Later")
	other := readyBot(t, s, "writer-a1b2c3", "写手")
	for i, try := range []func() (int, map[string]any){
		func() (int, map[string]any) { return botWeb(t, s, s.crewNextDrop, "DELETE", "", "", true) },
		func() (int, map[string]any) {
			return setMain(t, s, `{"host":"web-1","kind":"hermes","profile":"`+other.Profile+`"}`)
		},
		func() (int, map[string]any) {
			return botWeb(t, s, s.botCreate, "POST", "", `{"host":"web-1","container":"hermes-docker","name":"x","face":"ghost.rose","main":true}`, true)
		},
	} {
		if code, out := try(); code != 409 || !strings.Contains(out["error"].(string), "正在新建 Later") {
			t.Fatalf("%d：%d %v", i, code, out)
		}
	}
	if x, _ := s.Kernel.Get(q.ID); x.State != kernel.StatePending {
		t.Fatalf("新建的请求不该动：%v", x.State)
	}
	// 没批准：什么都没有，令牌收回；接着建时照样可以选。
	denyIt(t, s, q.ID)
	s.crewSettle(context.Background())
	if n := s.crewNextNow(); n.State != "denied" || strings.Contains(tokenNames(t, s), p) {
		t.Fatalf("%+v %s", n, tokenNames(t, s))
	}
	if code, _ := botWeb(t, s, s.botDelete, "DELETE", "/web-1/"+p, "", true); code != 200 || s.crewNextNow() != nil {
		t.Fatalf("移走没建成的，说明也收起：%d %+v", code, s.crewNextNow())
	}
}

// 等着接的时候改主意、令牌被吊销、面板重启，都不会换过去，也不会留下没人管的令牌。
func TestBotMainInterrupted(t *testing.T) {
	s, _ := mainSetup(t)
	a, b := readyBot(t, s, "writer-a1b2c3", "写手"), readyBot(t, s, "life-d4e5f6", "管家")
	pick := func(p string) string { return `{"host":"web-1","kind":"hermes","profile":"` + p + `"}` }
	_, out := setMain(t, s, pick(a.Profile))
	first := botRequest(t, s, out)
	// 又选了另一个：前一个的请求取消、令牌收回。
	_, out = setMain(t, s, pick(b.Profile))
	if q, _ := s.Kernel.Get(first.ID); q.State != kernel.StateCancelled || strings.Contains(tokenNames(t, s), "writer") {
		t.Fatalf("前一个没有作废：%v %s", q.State, tokenNames(t, s))
	}
	// 在设置里吊销了它的令牌：做完了也不换。
	n := s.crewNextNow()
	revoke := func(w http.ResponseWriter, r *http.Request) {
		r.SetPathValue("id", n.Token)
		s.mcpTokenRevoke(w, r)
	}
	if code, _ := botWeb(t, s, revoke, "DELETE", "", "", true); code != 200 || tokenNames(t, s) != "" {
		t.Fatal(code)
	}
	approveFail(t, s, botRequest(t, s, out).ID)
	s.crewSettle(context.Background())
	if n = s.crewNextNow(); n.State != "failed" || s.crewMainNow() != nil {
		t.Fatalf("%+v", n)
	}
	// 签发了令牌、请求还没交上去面板就停了；请求做到一半面板停了：都收回令牌。
	for _, req := range []string{"", "gone"} {
		_, tk, err := s.Auth.CreateMCPToken("u1", "web-1.writer-a1b2c3", 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.crewNextSave(&crewNext{Host: "web-1", Kind: "hermes", Profile: a.Profile, Name: tk.Name, Token: tk.ID, Request: req, By: "owner", ByID: "u1"}); err != nil {
			t.Fatal(err)
		}
		s.crewSettle(context.Background())
		if n = s.crewNextNow(); n.State != "failed" || n.Error != "没有做完就中断了" || tokenNames(t, s) != "" {
			t.Fatalf("%+v %s", n, tokenNames(t, s))
		}
	}
	// 执行到一半重启的，没记下开始时间：批准过的不能说成“没有批准”。
	q := &kernel.Request{State: kernel.StateInterrupted, Approvals: []kernel.Approval{{}}, Targets: []*kernel.Target{{}}}
	if ok, state, _ := jobResult(q, nil); ok || state != "failed" {
		t.Fatalf("%s", state)
	}
}

// 对现在的主 Agent 重新接一次：用的还是它原来的令牌，没批准、没接上都不影响它。
func TestBotMainAgain(t *testing.T) {
	s, _ := mainSetup(t)
	b := readyBot(t, s, "offline-d4e5f6", "断网的")
	tk, body, err := func() (string, string, error) {
		tok, x, err := s.Auth.CreateMCPToken("u1", botTokenName(b.Host, b.Profile), 0)
		return x.ID, tok, err
	}()
	if err != nil || s.Secrets.Put(mcpSecretName(tk), []byte(body)) != nil || s.writeCrewMain(crewMain{Name: botTokenName(b.Host, b.Profile), Host: b.Host, Kind: b.Kind, Profile: b.Profile}, "owner") != nil {
		t.Fatal(err)
	}
	works := func(when string) {
		t.Helper()
		if w, _ := mcpPost(t, s, body, "", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_agents","arguments":{}}}`); !strings.Contains(w.Body.String(), "小克") {
			t.Fatalf("%s，原来的令牌要照常能用：%s", when, w.Body)
		}
	}
	works("没动过")
	pick := `{"host":"web-1","kind":"hermes","profile":"` + b.Profile + `"}`
	_, out := setMain(t, s, pick)
	q := botRequest(t, s, out)
	if strings.Contains(q.Targets[0].Command, "config unset") {
		t.Fatalf("没接上也不能清掉它的令牌：%s", q.Targets[0].Command)
	}
	works("等批准时")
	denyIt(t, s, q.ID)
	s.crewSettle(context.Background())
	if n := s.crewNextNow(); n.State != "denied" {
		t.Fatalf("%+v", n)
	}
	works("没批准")
	_, out = setMain(t, s, pick)
	approveFail(t, s, botRequest(t, s, out).ID)
	s.crewSettle(context.Background())
	if n := s.crewNextNow(); n.State != "failed" || s.crewMainNow().Profile != b.Profile {
		t.Fatalf("%+v", n)
	}
	works("没接上")
	if n := auditCount(t, s, "mcp.token.revoked"); n != 0 {
		t.Fatalf("不该吊销：%d", n)
	}
}

// 面板停在半路留下的令牌，下次启动时收回；页面在收回的时候关掉，审计和档位也要做完。
func TestBotIdleTokens(t *testing.T) {
	s, _ := mainSetup(t)
	a := readyBot(t, s, "writer-a1b2c3", "写手")
	name := botTokenName(a.Host, a.Profile)
	_, tk, err := s.Auth.CreateMCPToken("u1", name, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Auth.CreateMCPToken("u1", "web-1.hermes-docker", 0); err != nil {
		t.Fatal(err)
	}
	owner := testOwner
	owner.MaxLevel = risk.L3
	if err := s.Kernel.SetAgentTiers(context.Background(), owner, []kernel.AgentTierChange{{Agent: name, Tier: kernel.TierAuto}}); err != nil {
		t.Fatal(err)
	}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.dropIdleBots(gone, kernel.Actor{}); err != nil {
		t.Fatal(err)
	}
	h, _ := s.Kernel.Inventory().Host("web-1")
	if names := tokenNames(t, s); names != "web-1.hermes-docker" || s.Kernel.TierFor(name, h).Source == "agent" || auditCount(t, s, "mcp.token.revoked") != 1 {
		t.Fatalf("只收智能体的：%s，审计 %d 条，令牌 %s", names, auditCount(t, s, "mcp.token.revoked"), tk.ID)
	}
	// 正在接的不收。
	if code, _ := setMain(t, s, `{"host":"web-1","kind":"hermes","profile":"`+a.Profile+`"}`); code != 200 {
		t.Fatal(code)
	}
	if err := s.dropIdleBots(context.Background(), owner); err != nil || !strings.Contains(tokenNames(t, s), name) {
		t.Fatalf("正在接的收掉了：%v", err)
	}
}

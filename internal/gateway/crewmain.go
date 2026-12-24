package gateway

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
)

// 智能体当主 Agent。
//
// 主 Agent 就是当前被指定的那个 MCP 令牌，而智能体平时没有令牌。所以选它的时候要先给它一个自己的：
//   - 所有者在网页上当场验证后选它，网关签发一个只给它用的 MCP 令牌（按“主机.编号”命名），存成凭据，
//     再提交一个普通请求，把令牌从标准输入写进它自己的 .env、把 MCP 地址写进它自己的配置，最后试连一次。
//     这个请求照常判级、审批、写审计；同一个 Hermes 里的别的智能体、Hermes 本身的配置都不动，也不用重启容器。
//   - 接的这段时间，这个令牌读到的工具清单里已经有主 Agent 的那几样（mayLead），但还不能用（mcpCall 只认 isMain）：
//     Hermes 只在接上的那一刻读一次清单，等换过去再给，它就一直看不到。
//   - 请求做成了才换主 Agent（crewSettle）。没做成、没批准、过期、中途重启，都收回这个令牌，主 Agent 还是原来的。
//   - 对现在的主 Agent 重新接一次，用的还是它原来的令牌：没批准、没接上都不影响它。
//   - 换走一个当主 Agent 的智能体时，吊销它的令牌、清掉按它设的档位（dropIdleBots）。
//   - 正在接的这一个记在设置项 agents.main.next 里，同时最多一个；读改都在 crewMu 里。

const crewNextKey = "agents.main.next"

// crewNext 是正在接成主 Agent 的智能体，或者上次没接成的那个。
type crewNext struct {
	V       int    `json:"v"`
	Host    string `json:"host"`
	Kind    string `json:"kind"`
	Profile string `json:"profile"`
	// Name、Token 是给它签发的令牌的名字和编号（不是令牌本体）。
	Name    string `json:"name"`
	Token   string `json:"token"`
	Request string `json:"request,omitempty"`
	// Keep 表示用的是它原来就有的令牌（现在的主 Agent 重新接一次）：没接成也不收回。
	Keep bool `json:"keep,omitempty"`
	// State 空的是还没做完；denied 没有批准，failed 没做成，Error 是原因。
	State string    `json:"state,omitempty"`
	Error string    `json:"error,omitempty"`
	By    string    `json:"by"`
	ByID  string    `json:"byId"`
	At    time.Time `json:"at"`
}

func (n *crewNext) open() bool { return n != nil && n.State == "" }

// isBot 看这一条说的是不是这个智能体。
func (n *crewNext) isBot(host, profile string) bool {
	return n != nil && n.Host == host && n.Profile == profile
}

func (s *Server) crewNextNow() *crewNext {
	var b string
	if err := s.DB.QueryRow(`SELECT value FROM settings WHERE key = ?`, crewNextKey).Scan(&b); err != nil {
		return nil
	}
	var n crewNext
	if json.Unmarshal([]byte(b), &n) != nil || n.V != 1 || n.Profile == "" {
		return nil
	}
	return &n
}

func (s *Server) crewNextSave(n *crewNext) error {
	n.V = 1
	b, _ := json.Marshal(n)
	_, err := s.DB.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, crewNextKey, string(b))
	return err
}

func (s *Server) crewNextClear() {
	if _, err := s.DB.Exec(`DELETE FROM settings WHERE key = ?`, crewNextKey); err != nil {
		s.Log.Error("清掉正在接的主 Agent 失败", "err", err)
	}
}

// ownerActor 按编号重新取一次用户，现在仍是所有者才算数：后台把主 Agent 换过去时，用的是当时当场验证过的那个人。
func (s *Server) ownerActor(id string) (kernel.Actor, bool) {
	u, err := s.Auth.User(id)
	if err != nil || u.Role != "owner" {
		return kernel.Actor{}, false
	}
	return actor(&auth.Session{User: u}), true
}

// dropBotToken 吊销给智能体签发的令牌，删掉存着的本体；name 不空时再清掉按它设的档位。令牌已经没有了时只做后两件。
// 审计写不进就不吊销，返回错误，由调用方留着以后再试。页面在这时关掉也要做完，所以不跟着请求取消。
func (s *Server) dropBotToken(ctx context.Context, by kernel.Actor, id, name, why string) error {
	ctx = context.WithoutCancel(ctx)
	all, err := s.Auth.MCPTokens()
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(all, func(t auth.MCPToken) bool { return t.ID == id }); i >= 0 {
		if _, err := s.Kernel.Audit().Append(ctx, audit.Entry{Type: "mcp.token.revoked", Actor: by.Name, Entry: by.Entry, Message: "吊销 MCP 令牌 " + all[i].Name,
			Detail: map[string]any{"id": id, "reason": why}}); err != nil {
			return errors.New("写审计失败，没有修改")
		}
		if _, err := s.Auth.RevokeMCPToken(id); err != nil {
			return err
		}
	}
	s.forgetMCPSecret(id)
	if name == "" {
		return nil
	}
	if err := s.Kernel.ForgetAgentTiers(ctx, by, name); err != nil {
		s.Log.Warn("清除助手的档位失败", "agent", name, "err", err)
	}
	return nil
}

// mayLead 看这个令牌的工具清单里要不要有主 Agent 的那几样：现在的主 Agent，或者正在接成主 Agent 的。
// 正在接的还不能用，见 mcpCall。
func (s *Server) mayLead(t *auth.MCPToken) bool {
	if s.isMain(t) {
		return true
	}
	n := s.crewNextNow()
	return t != nil && n.open() && n.Token == t.ID
}

// crewMaking 看是不是正在新建一个要当主 Agent 的智能体：新建和接入是同一个请求，这时换别的会连新建一起取消。
// 返回不能换的说明，能换时是空的。调用方拿着 crewMu。
func (s *Server) crewMaking(ctx context.Context) string {
	s.crewSettleNow(ctx) // 可能刚好做完
	n := s.crewNextNow()
	if !n.open() || n.Request == "" {
		return ""
	}
	q, err := s.chatRequest(n.Request)
	if err != nil || q.Snippet != "agent-bot:create" {
		return ""
	}
	name := n.Profile
	if c, err := s.crewCard(n.Host, n.Kind, n.Profile); err == nil && c != nil {
		name = c.Name
	}
	return "正在新建 " + name + "，等它建好再换主 Agent"
}

// crewStart 给智能体签发令牌，记下“正在接它”。调用方已经当场验证过所有者、拿着 crewMu，接着提交请求再把编号交给 crewSent。
// 返回的 input 从标准输入把令牌交给命令；请求里只有引用。
func (s *Server) crewStart(r *http.Request, c *agentCard) (*crewNext, *kernel.Input, error) {
	by := actor(sessionOf(r))
	if err := s.crewDropNext(r.Context(), by); err != nil {
		return nil, nil, err
	}
	n := &crewNext{Host: c.Host, Kind: c.Kind, Profile: c.Profile, Name: botTokenName(c.Host, c.Profile), By: by.Name, ByID: by.ID, At: time.Now().UTC()}
	label := c.Name + " 的 MCP 令牌"
	old, err := s.findMCPToken(n.Name)
	if err != nil {
		return nil, nil, err
	}
	m := s.crewMainNow()
	again := m != nil && m.Name == n.Name
	if again && old != nil && s.hasMCPSecret(old.ID) {
		n.Token, n.Keep = old.ID, true
		return n, mcpInput(old.ID, label), s.crewNextSave(n)
	}
	if old != nil {
		if err := s.dropBotToken(r.Context(), by, old.ID, "", "reconnect"); err != nil {
			return nil, nil, err
		}
	}
	if !again {
		s.forgetAgentTiers(r, n.Name) // 从头开始：不沿用以前同名的令牌留下的档位
	}
	// 没有到期时间：到期了主 Agent 会悄悄失去工具。它只在这个智能体和面板里，换掉主 Agent 时就吊销。
	t, input, err := s.issueMCPToken(r, n.Name, 0, label, map[string]any{"host": c.Host, "instance": c.Container, "profile": c.Profile})
	if err != nil {
		return nil, nil, err
	}
	n.Token = t.ID
	if err := s.crewNextSave(n); err != nil {
		s.crewDropNextToken(r.Context(), by, n, "submit-failed")
		return nil, nil, err
	}
	return n, input, nil
}

// crewSent 记下请求编号；没交上去就收回令牌。
func (s *Server) crewSent(r *http.Request, n *crewNext, reqs []*kernel.Request, err error) {
	if err != nil || len(reqs) == 0 {
		if err := s.crewDropNextToken(r.Context(), actor(sessionOf(r)), n, "submit-failed"); err == nil { // 收不回的留着，crewSettle 接着收
			s.crewNextClear()
		}
		return
	}
	n.Request = reqs[0].ID
	if err := s.crewNextSave(n); err != nil {
		s.Log.Error("记正在接的主 Agent 失败", "err", err)
	}
	s.botChanged()
}

// crewDropNext 作废正在接的那一个：取消请求、收回令牌。上次没接成留下的说明也一起清掉。
// 正在新建的不动，返回说明。调用方拿着 crewMu。
func (s *Server) crewDropNext(ctx context.Context, by kernel.Actor) error {
	if why := s.crewMaking(ctx); why != "" {
		return errors.New(why)
	}
	n := s.crewNextNow()
	if n == nil {
		return nil
	}
	if n.open() {
		if n.Request != "" {
			if _, err := s.Kernel.Cancel(ctx, n.Request, by); err != nil {
				s.Log.Warn("取消接入主 Agent 的请求失败", "request", n.Request, "err", err)
			}
		}
		if err := s.crewDropNextToken(ctx, by, n, "cancelled"); err != nil {
			return err
		}
	}
	s.crewNextClear()
	s.botChanged()
	return nil
}

// crewDropNextToken 收回给它签发的令牌；用的是它原来的令牌时不收。它本来就是主 Agent 时，按它设的档位留着。
func (s *Server) crewDropNextToken(ctx context.Context, by kernel.Actor, n *crewNext, why string) error {
	if n.Keep {
		return nil
	}
	name := n.Name
	if m := s.crewMainNow(); m != nil && m.Name == name {
		name = ""
	}
	return s.dropBotToken(ctx, by, n.Token, name, why)
}

// crewSettle 看正在接的那一个接好没有：接好了就换主 Agent，没接成就收回令牌、记下原因。可以重复调用。
func (s *Server) crewSettle(ctx context.Context) {
	if s.Auth == nil || !s.crewNextNow().open() {
		return
	}
	s.crewMu.Lock()
	defer s.crewMu.Unlock()
	s.crewSettleNow(ctx)
}

func (s *Server) crewSettleNow(ctx context.Context) {
	ctx = context.WithoutCancel(ctx) // 常由打开页面触发：页面这时关掉也要做完
	n := s.crewNextNow()
	if !n.open() {
		return
	}
	by, owner := s.ownerActor(n.ByID)
	stop := func(state, why string) {
		if !owner {
			by = kernel.Actor{Name: n.By, Entry: "web"}
		}
		if err := s.crewDropNextToken(ctx, by, n, "not-connected"); err != nil {
			s.Log.Error("收回令牌失败，下次再试", "err", err)
			return
		}
		n.State, n.Error = state, why
		if err := s.crewNextSave(n); err != nil {
			s.Log.Error("记主 Agent 没接成失败", "err", err)
		}
		s.botChanged()
	}
	if n.Request == "" { // 签发了令牌，请求还没交上去面板就停了
		stop("failed", "没有做完就中断了")
		return
	}
	req, err := s.chatRequest(n.Request)
	if err == nil && (req.State == kernel.StatePending || req.State == kernel.StateRunning) {
		return
	}
	if ok, state, why := jobResult(req, err); !ok {
		stop(state, why)
		return
	}
	t, err := s.findMCPToken(n.Name)
	if err != nil {
		return // 读库出错：下次再看
	}
	if !owner || t == nil || t.ID != n.Token {
		stop("failed", "给它的令牌已经吊销了")
		return
	}
	c, err := s.crewCard(n.Host, n.Kind, n.Profile)
	if err != nil {
		return
	}
	if c == nil {
		stop("failed", "这个智能体已经删掉了")
		return
	}

	old := s.crewMainNow()
	if old == nil || old.Name != n.Name { // 已经是它的：重新接了一次，或者上次换到一半面板停了
		next := crewMain{Name: n.Name, Host: n.Host, Kind: n.Kind, Profile: n.Profile}
		// 先写审计，写不进就不换，下次再试。
		if _, err := s.Kernel.Audit().Append(ctx, audit.Entry{Type: "agents.main", Actor: n.By, Entry: "web", RequestID: n.Request,
			Message: "主 Agent：" + s.mainLabel(old) + " → " + s.mainLabel(&next),
			Detail:  map[string]any{"from": s.mainLabel(old), "to": n.Name, "host": n.Host, "kind": n.Kind, "profile": n.Profile}}); err != nil {
			s.Log.Error("写审计失败，没有换主 Agent", "err", err)
			return
		}
		if err := s.writeCrewMain(next, n.By); err != nil {
			s.Log.Error("保存主 Agent 失败", "err", err)
			return
		}
	}
	if err := s.dropIdleBots(ctx, by); err != nil {
		s.Log.Error("收回令牌失败，下次再试", "err", err)
		return
	}
	s.crewNextClear()
	s.botChanged()
}

// dropIdleBots 收回不当主 Agent 的智能体手里的令牌，清掉按它们设的档位。智能体只有当主 Agent 时才有令牌，
// 所以除了现在的主 Agent 和正在接的那一个，都是换下来的，或者面板停在半路留下的。别的助手的令牌是它们自己接 Hostower 用的，不动。
// by 空着时，用签发那个令牌的所有者的名义。调用方拿着 crewMu。
func (s *Server) dropIdleBots(ctx context.Context, by kernel.Actor) error {
	cards, err := s.crewCards()
	if err != nil {
		return err
	}
	all, err := s.Auth.MCPTokens()
	if err != nil {
		return err
	}
	m, n := s.crewMainNow(), s.crewNextNow()
	for _, c := range cards {
		if c.Profile == "" {
			continue
		}
		name := botTokenName(c.Host, c.Profile)
		if m != nil && m.Name == name || n.open() && n.Name == name {
			continue
		}
		i, who, id := slices.IndexFunc(all, func(t auth.MCPToken) bool { return t.Name == name }), by, ""
		if i >= 0 {
			id = all[i].ID
			if who.ID == "" {
				who, _ = s.ownerActor(all[i].UserID)
			}
		}
		if who.ID == "" {
			continue
		}
		if err := s.dropBotToken(ctx, who, id, name, "main-replaced"); err != nil {
			return err
		}
	}
	return nil
}

// mainLabel 是审计里说的主 Agent。
func (s *Server) mainLabel(m *crewMain) string {
	switch {
	case m == nil:
		return "没有"
	case m.Host == "":
		return m.Name
	case m.Profile == "":
		return m.Name + "（" + m.Host + " · " + agentSpecs[m.Kind].title + "）"
	}
	name := m.Profile
	if c, err := s.crewCard(m.Host, m.Kind, m.Profile); err == nil && c != nil {
		name = c.Name
	}
	return name + "（" + m.Host + " · 智能体 " + m.Profile + "）"
}

// RunCrewMain 盯着正在接的主 Agent：请求一结束就换过去，不用等有人打开页面。
// 启动时先补一次；事件可能丢，另外每半分钟看一次。
func (s *Server) RunCrewMain(ctx context.Context) {
	events, unsubscribe := s.Kernel.Subscribe()
	defer unsubscribe()
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	s.crewSettle(ctx)
	if s.Auth != nil {
		s.crewMu.Lock()
		if err := s.dropIdleBots(ctx, kernel.Actor{}); err != nil {
			s.Log.Error("收回令牌失败", "err", err)
		}
		s.crewMu.Unlock()
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.crewSettle(ctx)
		case ev := <-events:
			q, ok := ev.Data.(*kernel.Request)
			if !ok || ev.Type != "request" || q.State == kernel.StatePending || q.State == kernel.StateRunning {
				continue
			}
			if strings.HasPrefix(q.Snippet, "agent-bot:") {
				s.crewSettle(ctx)
			}
			s.capsStale(q)
		}
	}
}

// crewSetBot 选一个智能体当主 Agent：给它令牌、提交接入的请求，做成了才换。调用方已经当场验证过所有者。
func (s *Server) crewSetBot(w http.ResponseWriter, r *http.Request, host, profile string) {
	s.crewMu.Lock()
	defer s.crewMu.Unlock()
	c, err := s.crewCard(host, "hermes", profile)
	switch {
	case err != nil:
		writeErr(w, 500, "读取助手卡片失败")
		return
	case c == nil || c.Profile == "":
		writeErr(w, 404, "没有这个智能体")
		return
	case !c.Ready:
		writeErr(w, 400, c.Name+" 还没建好")
		return
	case c.Job.open():
		writeErr(w, 409, "上一次的改动还没做完，等它结束再改")
		return
	}
	if why := s.crewMaking(r.Context()); why != "" {
		writeErr(w, 409, why)
		return
	}
	n, input, err := s.crewStart(r, c)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	cmd, err := botLinkCommand(c, s.PublicURL+"/mcp", n.Keep)
	if err != nil {
		s.crewSent(r, n, nil, err)
		writeErr(w, 400, err.Error())
		return
	}
	reqs, err := s.submitPlanned(r.Context(), actor(sessionOf(r)), []plannedTarget{{host: c.Host, command: containerUp(c.Container) + cmd, input: input}}, kernel.Strategy{},
		func(int) string { return "让智能体 " + c.Name + " 当主 Agent" }, "agent-bot:link")
	s.crewSent(r, n, reqs, err)
	if err != nil {
		fail(w, err)
		return
	}
	out, err := s.crewView()
	if err != nil {
		writeErr(w, 500, "读取助手卡片失败")
		return
	}
	out["requests"] = reqs
	writeJSON(w, 200, out)
}

// crewNextDrop 不换了：取消正在接的那一个；上次没接成的，收起那条说明。
func (s *Server) crewNextDrop(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	s.crewMu.Lock()
	err := s.crewDropNext(r.Context(), actor(sessionOf(r)))
	s.crewMu.Unlock()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	s.crewInfo(w, r)
}

// jobResult 看一个已经结束的请求做成了没有。没做成的 state 是 denied（什么都没动过）或 failed，why 是原因。err 是读这个请求时的错误。
func jobResult(req *kernel.Request, err error) (ok bool, state, why string) {
	if err != nil || len(req.Targets) == 0 {
		return false, "failed", "没有做完就中断了"
	}
	t := req.Targets[0]
	if t.State == "ok" {
		return true, "", ""
	}
	// 执行到一半面板重启的，没记下开始时间：批准过的就当动过。
	if t.StartedAt == nil && (req.State != kernel.StateInterrupted || len(req.Approvals) == 0) {
		return false, "denied", ""
	}
	if out := strings.TrimSpace(ansiRe.ReplaceAllString(t.Output, "")); out != "" {
		return false, "failed", botWhy(out)
	}
	return false, "failed", cmp.Or(t.Error, "没有做完就中断了")
}

// botTokenName 是智能体当主 Agent 时用的令牌名：主机名.编号，最长 40 个字符。放不下时截主机名，编号要留全。
func botTokenName(host, profile string) string {
	h, room := strings.TrimSuffix(mcpTokenNameFor(host, ""), "."), 40-1-len(profile)
	return h[:min(len(h), max(room, 0))] + "." + profile
}

// botTokens 是签发给智能体的令牌各是谁的（令牌名 → 智能体的名字）：令牌名里只有编号，页面上要写它叫什么。
func (s *Server) botTokens() map[string]string {
	m := map[string]string{}
	for name, c := range s.botsByToken() {
		m[name] = c.Name
	}
	return m
}

// botsByToken 按令牌名称找是哪个智能体。
func (s *Server) botsByToken() map[string]agentCard {
	cards, err := s.crewCards()
	if err != nil {
		return nil
	}
	m := map[string]agentCard{}
	for _, c := range cards {
		if c.Profile != "" {
			m[botTokenName(c.Host, c.Profile)] = c
		}
	}
	return m
}

// 在容器里运行的两段脚本，$1 是智能体的编号。
const (
	// botToken 从标准输入换掉它自己 .env 里 Hostower 的令牌，别的行不动。
	botToken = `umask 077; e="/opt/data/profiles/$1/.env"; [ -d "${e%/*}" ] || { echo "hostower: Hermes 里没有这个智能体，可能在别处删掉了"; exit 4; }; touch "$e" && ` +
		`{ grep -v "^` + apps.MCPEnv + `=" "$e"; cat; } > "$e.hostower" && mv -f "$e.hostower" "$e"`
	// botLinked 看它的 .env 里有没有 Hostower 的令牌。
	botLinked = `grep -q "^` + apps.MCPEnv + `=" "/opt/data/profiles/$1/.env" 2>/dev/null`
)

// botLinkCommand 渲染把一个智能体接到 Hostower 的 MCP 入口的命令，标准输入是一行令牌。试连不上就撤掉刚写的，当作没接过。
// 最后要让 Hermes 单独重新载入这个智能体（别的智能体和正在进行的回答不受影响）：智能体是照 Hermes 本身的样子建的，
// 常驻进程在建的那一刻就让它沿用了 Hermes 本身的 MCP 连接，写了自己的令牌也不会换，会一直用别人的令牌说话；
// mcp test 是另开的进程，查不出这件事。没有确认重新载入就不算接上。
// keep 表示写进去的就是它原来的令牌：没接上也留着，不撤。
// 接在 containerUp 后面用。
func botLinkCommand(c *agentCard, endpoint string, keep bool) (string, error) {
	if err := apps.ValidMCPEndpoint(endpoint); err != nil {
		return "", err
	}
	if c.Kind != "hermes" || !profileRe.MatchString(c.Profile) || !apps.InstanceRe.MatchString(c.Container) {
		return "", errBotID
	}
	hermes := botExec(c) + "hermes -p " + c.Profile + " "
	set := func(key, v string) string {
		return hermes + "config set mcp_servers." + apps.MCPServerName + "." + key + " '" + v + "' >/dev/null </dev/null"
	}
	undo := botUnlink(c)
	if keep {
		undo = ""
	}
	return botScriptIn(c, botToken) + " || { echo 'hostower: 没能把令牌写给它'; exit 1; }; " +
		"{ " + set("url", endpoint) + " && " + set("headers.Authorization", "Bearer ${"+apps.MCPEnv+"}") + "; } || { " + undo + "echo 'hostower: 写入 MCP 配置失败'; exit 1; }; " +
		"if ! out=$(timeout 90 " + hermes + "mcp test " + apps.MCPServerName + " 2>&1 </dev/null); then " + undo + `printf '%s\n' "$out" | tail -n 8; ` +
		"echo 'hostower: 它连不上 " + endpoint + "：确认这台主机能打开面板的访问地址、证书是正式的'; exit 1; fi; " +
		"if out=$(timeout 90 " + hermes + `gateway restart 2>&1 </dev/null) && printf '%s' "$out" | grep -q 'restarted by the host gateway'; then echo 'hostower: 已接上 Hostower'; else ` + undo +
		`printf '%s\n' "$out" | tail -n 4; case "$out" in *'would be interrupted'*) echo 'hostower: 它正在回答：等它说完再试';; *) echo 'hostower: Hermes 没能重新载入它：先把这个 Hermes 更新到最新版再试';; esac; exit 1; fi`, nil
}

// botUnlink 渲染去掉一个智能体的 Hostower 令牌和配置的命令，没接过也不算错。
func botUnlink(c *agentCard) string {
	return botScript(c, botClean) + "; " + botExec(c) + "hermes -p " + c.Profile + " config unset mcp_servers." + apps.MCPServerName + " >/dev/null 2>&1 </dev/null; "
}

// keepsLink 看这个智能体的 Hostower 令牌要不要留着：它是主 Agent，或者正在接。
func (s *Server) keepsLink(c *agentCard) bool {
	return s.crewMainNow().is(c.Host, c.Kind, c.Profile, c.Container) || s.crewNextNow().open() && s.crewNextNow().isBot(c.Host, c.Profile)
}

// leads 看这个会话是不是在和主 Agent 说话：只有它一个，而且它现在就是。换了主 Agent，旧会话接着聊时也按现在的算。
func (s *Server) leads(peers []chatPeer) bool {
	return len(peers) == 1 && s.crewMainNow().is(peers[0].Host, peers[0].Kind, peers[0].Profile, peers[0].Container)
}

// notMain 去掉名单里的主 Agent：交任务时不能交给它自己。
func (s *Server) notMain(cards []agentCard) []agentCard {
	m := s.crewMainNow()
	return slices.DeleteFunc(cards, func(c agentCard) bool { return m.is(c.Host, c.Kind, c.Profile, c.Container) })
}

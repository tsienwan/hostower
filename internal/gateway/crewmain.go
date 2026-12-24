package gateway

import (
	"cmp"
	"context"
	"encoding/json"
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
//   - 请求做成了才换主 Agent（crewSettle）。没做成、没批准、过期、中途重启，都收回这个令牌，主 Agent 还是原来的。
//   - 换走一个当主 Agent 的智能体时，吊销它的令牌、清掉按它设的档位。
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

// dropBotToken 吊销给智能体签发的令牌，删掉存着的本体，清掉按它设的档位。令牌已经没有了时只做后两件。
func (s *Server) dropBotToken(ctx context.Context, by kernel.Actor, id, name, why string) {
	if t, err := s.Auth.RevokeMCPToken(id); err == nil {
		if _, err := s.Kernel.Audit().Append(ctx, audit.Entry{Type: "mcp.token.revoked", Actor: by.Name, Entry: by.Entry, Message: "吊销 MCP 令牌 " + t.Name,
			Detail: map[string]any{"id": t.ID, "reason": why}}); err != nil {
			s.Log.Error("写审计失败", "err", err)
		}
	}
	s.forgetMCPSecret(id)
	if name == "" {
		return
	}
	if err := s.Kernel.ForgetAgentTiers(ctx, by, name); err != nil {
		s.Log.Warn("清除助手的档位失败", "agent", name, "err", err)
	}
}

// crewStart 给智能体签发令牌，记下“正在接它”。调用方已经当场验证过所有者、拿着 crewMu，接着提交请求再把编号交给 crewSent。
// 返回的 input 从标准输入把令牌交给命令；请求里只有引用。
func (s *Server) crewStart(r *http.Request, c *agentCard) (*crewNext, *kernel.Input, error) {
	by := actor(sessionOf(r))
	s.crewDropNext(r.Context(), by)
	name := botTokenName(c.Host, c.Profile)
	old, err := s.findMCPToken(name)
	if err != nil {
		return nil, nil, err
	}
	m := s.crewMainNow()
	again := m != nil && m.Name == name
	if old != nil {
		if err := s.dropMCPToken(r, *old, "reconnect"); err != nil {
			return nil, nil, err
		}
	}
	if !again {
		s.forgetAgentTiers(r, name) // 从头开始：不沿用以前同名的令牌留下的档位
	}
	// 没有到期时间：到期了主 Agent 会悄悄失去工具。它只在这个智能体和面板里，换掉主 Agent 时就吊销。
	t, input, err := s.issueMCPToken(r, name, 0, c.Name+" 的 MCP 令牌", map[string]any{"host": c.Host, "instance": c.Container, "profile": c.Profile})
	if err != nil {
		return nil, nil, err
	}
	n := &crewNext{Host: c.Host, Kind: c.Kind, Profile: c.Profile, Name: name, Token: t.ID, By: by.Name, ByID: by.ID, At: time.Now().UTC()}
	if err := s.crewNextSave(n); err != nil {
		s.dropBotToken(r.Context(), by, t.ID, "", "submit-failed")
		return nil, nil, err
	}
	return n, input, nil
}

// crewSent 记下请求编号；没交上去就收回令牌。
func (s *Server) crewSent(r *http.Request, n *crewNext, reqs []*kernel.Request, err error) {
	if err != nil || len(reqs) == 0 {
		s.dropBotToken(r.Context(), actor(sessionOf(r)), n.Token, "", "submit-failed")
		s.crewNextClear()
		return
	}
	n.Request = reqs[0].ID
	if err := s.crewNextSave(n); err != nil {
		s.Log.Error("记正在接的主 Agent 失败", "err", err)
	}
	s.botChanged()
}

// crewDropNext 作废正在接的那一个：取消请求、收回令牌。上次没接成留下的说明也一起清掉。调用方拿着 crewMu。
func (s *Server) crewDropNext(ctx context.Context, by kernel.Actor) {
	n := s.crewNextNow()
	if n == nil {
		return
	}
	if n.open() {
		s.crewSettleNow(ctx) // 可能刚好做完
		if n = s.crewNextNow(); n == nil {
			return
		}
	}
	if n.open() {
		if n.Request != "" {
			if _, err := s.Kernel.Cancel(ctx, n.Request, by); err != nil {
				s.Log.Warn("取消接入主 Agent 的请求失败", "request", n.Request, "err", err)
			}
		}
		s.crewDropNextToken(ctx, by, n, "cancelled")
	}
	s.crewNextClear()
	s.botChanged()
}

// crewDropNextToken 收回给它签发的令牌。它本来就是主 Agent（重新接一次没成）时，按它设的档位留着。
func (s *Server) crewDropNextToken(ctx context.Context, by kernel.Actor, n *crewNext, why string) {
	name := n.Name
	if m := s.crewMainNow(); m != nil && m.Name == name {
		name = ""
	}
	s.dropBotToken(ctx, by, n.Token, name, why)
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
	n := s.crewNextNow()
	if !n.open() {
		return
	}
	by, owner := s.ownerActor(n.ByID)
	stop := func(state, why string) {
		if !owner {
			by = kernel.Actor{Name: n.By, Entry: "web"}
		}
		s.crewDropNextToken(ctx, by, n, "not-connected")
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
	if old != nil && old.Name == n.Name { // 本来就是它，只是重新接了一次
		s.crewNextClear()
		s.botChanged()
		return
	}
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
	s.dropOldMain(ctx, by, old, n.Name)
	s.crewNextClear()
	s.botChanged()
}

// dropOldMain 收回换下来的主 Agent 的令牌：只有智能体的要收，别的助手的令牌是它自己接 Hostower 用的。now 是新的主 Agent 的令牌名。
func (s *Server) dropOldMain(ctx context.Context, by kernel.Actor, old *crewMain, now string) {
	if old == nil || old.Profile == "" || old.Name == now {
		return
	}
	if t, err := s.findMCPToken(old.Name); err != nil {
		s.Log.Error("读取 MCP 令牌失败", "err", err)
	} else if t != nil {
		s.dropBotToken(ctx, by, t.ID, old.Name, "main-replaced")
	}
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
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.crewSettle(ctx)
		case ev := <-events:
			if q, ok := ev.Data.(*kernel.Request); ok && ev.Type == "request" && strings.HasPrefix(q.Snippet, "agent-bot:") &&
				q.State != kernel.StatePending && q.State != kernel.StateRunning {
				s.crewSettle(ctx)
			}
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
	cmd, err := botLinkCommand(c, s.PublicURL+"/mcp")
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	n, input, err := s.crewStart(r, c)
	if err != nil {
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
	s.crewDropNext(r.Context(), actor(sessionOf(r)))
	s.crewMu.Unlock()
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
	cards, err := s.crewCards()
	if err != nil {
		return nil
	}
	m := map[string]string{}
	for _, c := range cards {
		if c.Profile != "" {
			m[botTokenName(c.Host, c.Profile)] = c.Name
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
// 接在 containerUp 后面用。
func botLinkCommand(c *agentCard, endpoint string) (string, error) {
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
	return botScriptIn(c, botToken) + " || { echo 'hostower: 没能把令牌写给它'; exit 1; }; " +
		"{ " + set("url", endpoint) + " && " + set("headers.Authorization", "Bearer ${"+apps.MCPEnv+"}") + "; } || { " + botUnlink(c) + "echo 'hostower: 写入 MCP 配置失败'; exit 1; }; " +
		"if ! out=$(timeout 90 " + hermes + "mcp test " + apps.MCPServerName + " 2>&1 </dev/null); then " + botUnlink(c) + `printf '%s\n' "$out" | tail -n 8; ` +
		"echo 'hostower: 它连不上 " + endpoint + "：确认这台主机能打开面板的访问地址、证书是正式的'; exit 1; fi; " +
		"if out=$(timeout 90 " + hermes + `gateway restart 2>&1 </dev/null) && printf '%s' "$out" | grep -q 'restarted by the host gateway'; then echo 'hostower: 已接上 Hostower'; else ` + botUnlink(c) +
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

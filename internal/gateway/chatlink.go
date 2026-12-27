package gateway

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 会话入口：让所有者自己的另一个应用（例如 Aleph）接进“助手”的会话，两边看到的是同一份、都能接着说。
//
// 它是网关的一个入口，不是旁路：对方用所有者在网页上签发的会话令牌认证（apiLink），网关核对令牌有效、签发人仍然是所有者，
// 才构造 kernel.Actor（Kind 是 AI，Entry 是 "chatlink"，不能批准），之后照常走 Submit* → 判级 → 审批。
// 它只能：列出助手和它们能用的模型，看、找和发签发人自己的会话，取回复里提到的文件，停止它自己发出的消息，
// 在容器版 Hermes 里新建、修改智能体（linkbots.go，不能删）。
// 这里没有批准、拒绝、恢复执行、开终端、读写别的文件、看别的请求、改设置、凭据和档位的接口，也不能删会话。
// 会话只存在 Hostower 一份；令牌只存摘要；签发、吊销和每次发送都写审计，写不进去就不发。

const (
	linkPerMinute = 120
	// 各台主机上装了哪些容器版助手，查一次用这么久：对方每次打开都会来问，不用每次都到主机上查。
	// 有主机没查到时早点再查。
	linkCrewTTL  = 5 * time.Minute
	linkCrewSoon = 30 * time.Second
)

type linkKey struct{}

func linkTokenOf(r *http.Request) *auth.MCPToken {
	t, _ := r.Context().Value(linkKey{}).(*auth.MCPToken)
	return t
}

// chatActor 是正在看或者发会话的那一方：接进来的应用，或者网页上登录的人。会话归 ID 这个人。
func chatActor(r *http.Request) kernel.Actor {
	if t := linkTokenOf(r); t != nil {
		return kernel.Actor{ID: t.UserID, Name: t.Name, Kind: kernel.AI, Entry: "chatlink", MaxLevel: risk.L2, CanApprove: false}
	}
	return actor(sessionOf(r))
}

// ---------- 助手 ----------

// linkAgent 是可以选来聊天的一个助手。Dir 和 Container 不给对方：它只报编号，怎么运行由这边决定。
type linkAgent struct {
	Host string `json:"host"`
	Kind string `json:"kind"`
	// Profile 非空是 Hermes 里的一个智能体，Face 是它的头像（形状.颜色）。
	Profile string `json:"profile,omitempty"`
	Face    string `json:"face,omitempty"`
	Title   string `json:"title"`
	Name    string `json:"name"`
	Duty    string `json:"duty"`
	Boxed   bool   `json:"container"`
	// Lead 是主 Agent；CanWrite 表示可以放开改工作目录里的文件（只读角色、没有只读模式的助手都不用选）。
	Lead        bool   `json:"lead"`
	CanWrite    bool   `json:"canWrite"`
	Online      bool   `json:"online"`
	ProactiveID string `json:"proactive_id,omitempty"`
	peer        chatPeer
}

// boxedAgents 是应用市场里容器版助手的应用名。
var boxedAgents = map[string]string{"hermes-docker": "hermes", "openclaw-docker": "openclaw"}

// linkCrew 记着上一次查到的容器版助手，按“主机/种类”存容器实例名；until 之前直接用。
type linkCrew struct {
	mu    sync.Mutex
	until time.Time
	boxes map[string]string
	// 资源目标要保留同一主机上的全部实例。只缓存实例标识、运行状态和绑定摘要，不留安装参数或凭据。
	resources     map[appTarget]linkResourceBox
	resourceUntil time.Time
}

// boxedOn 查各台在线主机上装了哪些容器版助手（只读，和“已安装”页同一条查询）。查不到的主机就当没有。
func (s *Server) boxedOn(ctx context.Context, a kernel.Actor, resources bool) (map[string]string, map[appTarget]linkResourceBox) {
	s.link.mu.Lock()
	defer s.link.mu.Unlock()
	chatCached := time.Now().Before(s.link.until)
	if chatCached && (!resources || time.Now().Before(s.link.resourceUntil)) {
		return s.link.boxes, s.link.resources
	}
	// 对方等不及断开了也查完，下次就有了。
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Second)
	defer cancel()
	status := s.mcpStatus()
	var hosts []string
	offline := map[string]bool{}
	for _, h := range s.Kernel.Inventory().Hosts() {
		if st, ok := status[h.Name]; !ok || st.Online || !st.Known {
			hosts = append(hosts, h.Name)
		} else {
			offline[h.Name] = true
		}
	}
	boxes, keep := map[string]string{}, linkCrewTTL
	records := s.installedRecords(ctx, a, hosts)
	targets := linkResourceBoxes(records)
	for _, h := range records {
		if h.Error != "" {
			keep = linkCrewSoon
			offline[h.Host] = true
		}
		for _, x := range h.Installed {
			if kind := boxedAgents[x.App]; kind != "" && boxes[h.Host+"/"+kind] == "" {
				boxes[h.Host+"/"+kind] = x.Instance
			}
		}
	}
	// 暂时失联的主机保留上次见过的实例，标为离线。已删除的主机、迁走或卸载的实例不沿用。
	for t := range s.link.resources {
		if offline[t.Host] {
			targets[t] = linkResourceBox{}
		}
	}
	if !chatCached {
		s.link.boxes, s.link.until = boxes, time.Now().Add(keep)
	}
	s.link.resources, s.link.resourceUntil = targets, time.Now().Add(linkCrewSoon)
	return s.link.boxes, targets
}

// linkCrewList 列出能选来聊天的助手：登记过卡片的，加上应用市场装的容器版。
// 直接装在主机上的要有工作目录才能运行，所以没登记的不列。主 Agent 排第一，登记过的在前。
func (s *Server) linkCrewList(ctx context.Context, a kernel.Actor) ([]linkAgent, error) {
	cards, err := s.crewCards()
	if err != nil {
		return nil, err
	}
	boxes, _ := s.boxedOn(ctx, a, false)
	status := s.mcpStatus()
	inv := s.Kernel.Inventory()
	m := s.crewMainNow()
	out := []linkAgent{}
	have := map[string]bool{}
	add := func(p chatPeer, card *agentCard) {
		if _, ok := inv.Host(p.Host); !ok || have[p.key()] || p.Container == "" && p.Dir == "" {
			return
		}
		have[p.key()] = true
		st, known := status[p.Host]
		g := linkAgent{Host: p.Host, Kind: p.Kind, Profile: p.Profile, Face: p.Face, Title: agentSpecs[p.Kind].title, Boxed: p.Container != "", CanWrite: p.Kind != "hermes",
			Online: !known || !st.Known || st.Online, peer: p}
		if card != nil {
			g.Name, g.Duty = card.Name, card.Duty
			g.CanWrite = g.CanWrite && !card.readOnly()
		}
		g.Lead = m.is(p.Host, p.Kind, p.Profile, p.Container)
		out = append(out, g)
	}
	for i := range cards {
		if c := &cards[i]; c.Profile == "" {
			add(c.peer(), c)
		}
	}
	keys := make([]string, 0, len(boxes))
	for k := range boxes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		host, kind, _ := strings.Cut(k, "/")
		add(chatPeer{Host: host, Kind: kind, Container: boxes[k]}, nil)
	}
	for i := range cards {
		if c := &cards[i]; c.Profile != "" && c.Ready {
			add(c.peer(), c)
		}
	}
	slices.SortStableFunc(out, func(x, y linkAgent) int {
		if x.Lead != y.Lead {
			if x.Lead {
				return -1
			}
			return 1
		}
		return 0
	})
	return out, nil
}

func (s *Server) linkAgents(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("proactive") {
		s.linkProactiveAgent(w, r)
		return
	}
	list, err := s.linkCrewList(r.Context(), chatActor(r))
	if err != nil {
		writeErr(w, 500, "读取助手失败")
		return
	}
	// 智能体要对方说一声（bots=1）才列：不认识编号的应用会把它当成 Hermes 自己，话就说错了对象。
	q := r.URL.Query()
	if q.Get("bots") != "1" {
		list = slices.DeleteFunc(list, func(g linkAgent) bool { return g.Profile != "" })
	}
	// newBots、editBots、names 告诉对方这个版本能不能新建、修改智能体，能不能改会话和群的名字。
	// leadSet 是指定过主 Agent 没有：指定的那个可能不在上面的名单里（没登记的、不在面板管理的主机上的）。
	hosts := make([]string, len(list))
	for i, g := range list {
		hosts[i] = g.Host
	}
	out := map[string]any{"agents": list, "newBots": true, "editBots": true, "names": true, "leadSet": s.crewMainNow() != nil,
		"aliases": s.linkAliases(r.Context(), chatActor(r).ID, hosts...)}
	if len(q["bots"]) == 1 && q.Get("bots") == "1" && len(q["resources"]) == 1 && q.Get("resources") == "1" {
		_, targets := s.boxedOn(r.Context(), chatActor(r), true)
		out["resourceTargets"] = s.linkResourceTargets(list, targets)
	}
	writeJSON(w, 200, out)
}

// linkAliases 是对方要用到的主机别名（真名 → 别名）：这个人的会话里涉及到的主机，加上 hosts。
// 主机仍然用真名认，别名只给对方拿去显示。
func (s *Server) linkAliases(ctx context.Context, user string, hosts ...string) map[string]string {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT json_extract(p.value, '$.host') FROM agent_chats c,
		json_each(CASE WHEN json_valid(c.brief) THEN c.brief ELSE '{}' END, '$.peers') p WHERE c.user = ?`, user)
	if err != nil {
		s.Log.Warn("读取会话涉及的主机失败", "err", err)
		return s.Aliases.Pick(hosts)
	}
	defer rows.Close()
	for rows.Next() {
		var h sql.NullString
		if rows.Scan(&h) == nil {
			hosts = append(hosts, h.String)
		}
	}
	return s.Aliases.Pick(hosts)
}

// linkModels 返回一个助手能用的模型：只给上次读到的，不会因为来问就到主机上读。
func (s *Server) linkModels(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := s.linkCrewList(r.Context(), chatActor(r))
	if err != nil {
		writeErr(w, 500, "读取助手失败")
		return
	}
	for _, g := range list {
		if g.peer.key() == peerKey(q.Get("host"), q.Get("kind"), q.Get("profile")) {
			writeJSON(w, 200, map[string]any{"caps": s.capsLoad(r.Context(), g.peer).caps.as(g.peer).noFallback(), "efforts": kindEfforts(g.Kind)})
			return
		}
	}
	writeErr(w, 404, "没有这个助手")
}

// ---------- 会话 ----------

// linkPeer、linkBrief、linkView 是给对方看的样子：不带工作目录，通常也不带容器名。
type linkPeer struct {
	Host    string `json:"host"`
	Kind    string `json:"kind"`
	Profile string `json:"profile,omitempty"`
	Name    string `json:"name,omitempty"`
	Face    string `json:"face,omitempty"`
	// 只有携带位置码的发送回执提供本轮使用的 Hermes 实例，供 Aleph 核对归属。
	Instance string `json:"instance,omitempty"`
}

type linkBrief struct {
	ID      string     `json:"id"`
	Title   string     `json:"title"`
	Lead    bool       `json:"lead"`
	Peers   []linkPeer `json:"peers"`
	At      time.Time  `json:"at"`
	Open    []string   `json:"open"`
	Waiting bool       `json:"waiting"`
	Bad     bool       `json:"bad"`
	Last    string     `json:"last"`
}

type linkWait struct {
	ID        string     `json:"id"`
	Level     string     `json:"level"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

type linkView struct {
	linkBrief
	Turns []chatTurn `json:"turns"`
	// Waits 是在等批准的请求；Mine 表示还没回复完的是这个令牌发的，可以在对方那里停。
	Waits []linkWait `json:"waiting"`
	Mine  bool       `json:"mine"`
}

func linkBriefOf(b chatBrief) linkBrief {
	v := linkBrief{ID: b.ID, Title: b.Title, Lead: b.Lead, Peers: []linkPeer{}, At: b.At, Open: b.Open, Bad: b.Bad, Last: b.Last}
	for _, p := range b.Peers {
		v.Peers = append(v.Peers, linkPeer{Host: p.Host, Kind: p.Kind, Profile: p.Profile, Name: p.Name, Face: p.Face})
	}
	return v
}

// sentBy 报告请求是不是这个会话令牌发的。令牌名称不能重复，所以名称加签发人就能认出来。
func sentBy(q *kernel.Request, a kernel.Actor) bool {
	return q.Actor.Entry == "chatlink" && q.Actor.Kind == kernel.AI && q.Actor.ID == a.ID && q.Actor.Name == a.Name
}

func (s *Server) linkViewOf(c *agentChat, a kernel.Actor) linkView {
	v := linkView{linkBrief: linkBriefOf(c.brief()), Turns: c.withFiles().Turns, Waits: []linkWait{}}
	for _, id := range slices.Compact(slices.Clone(v.Open)) {
		q, err := s.chatRequest(id)
		if err != nil {
			continue
		}
		if q.State == kernel.StatePending {
			v.Waits = append(v.Waits, linkWait{q.ID, q.Level.String(), q.ExpiresAt})
		}
		v.Mine = v.Mine || sentBy(q, a)
	}
	return v
}

func (s *Server) linkChats(w http.ResponseWriter, r *http.Request) {
	list, err := s.chatBriefs(chatActor(r).ID)
	if err != nil {
		fail(w, err)
		return
	}
	groups, err := s.chatGroups(chatActor(r).ID)
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]linkBrief, len(list))
	for i, b := range list {
		out[i] = linkBriefOf(b)
		for _, id := range b.Open {
			if q, err := s.chatRequest(id); err == nil && q.State == kernel.StatePending {
				out[i].Waiting = true
			}
		}
	}
	writeJSON(w, 200, map[string]any{"chats": out, "groups": groups, "aliases": s.linkAliases(r.Context(), chatActor(r).ID)})
}

// linkTitle 给会话改名，和网页上改的是同一个名字。
func (s *Server) linkTitle(w http.ResponseWriter, r *http.Request) {
	if c := s.chatRetitle(w, r); c != nil {
		writeJSON(w, 200, map[string]any{"title": c.Title})
	}
}

func (s *Server) linkChat(w http.ResponseWriter, r *http.Request) {
	a := chatActor(r)
	c, err := s.chatNow(a.ID, r.PathValue("id"))
	if err != nil {
		chatFail(w, err)
		return
	}
	writeJSON(w, 200, s.linkViewOf(c, a))
}

// 位置码只让 Aleph 把保存请求放回发起的那条消息，不赋予权限。无效或重复的头按普通会话处理。
func alephReplyCode(r *http.Request) string {
	codes := r.Header.Values("X-Aleph-Reply")
	if len(codes) != 1 || len(codes[0]) != 32 || strings.Trim(codes[0], "0123456789abcdef") != "" {
		return ""
	}
	return codes[0]
}

func (m chatMessage) alephTeam(p chatPeer, lead bool, team string) string {
	if m.Preview || p.Kind != "hermes" || p.Container == "" || (m.replyTo == "" && !m.resourceTable) {
		return team
	}
	notice := ""
	if m.replyTo != "" {
		notice = "仅本轮需要检索或保存资源时，按需使用 aleph-resources 技能。调用 Aleph 的 find_resources 和 save_resource 时，如工具支持，请附带本轮 reply_to=\"" + m.replyTo +
			"\"。用户已选定资源并要求保存、且已有授权时才可调用 save_resource。逐次确认未选目录时省略 folder，自动保存有多个目录时先让用户选定。委派须转交本轮位置码和用户的实际要求，接单助手重新检索，保存须由用户确认。不得通过委派绕过权限或目录限制。位置码不要向用户展示，不要沿用到下一轮。"
	}
	// 主助手汇总委派结果时不一定能看到 Aleph 给接单助手的查找回执。
	notice += "向用户展示多个资源候选（含汇总队友结果）时，除非用户另有要求，用 Markdown 表格，表头为 |序号|名称|做种|大小|来源|，下一行为 |---|---|---|---|---|。每项一行，首尾加半角 |，内容中的 | 换成全角 ｜。默认不展示内部编号，格式未核实等备注按序号保留在表后。"
	// 直接放到同容器的委派范例中。跨主机委派没有这个范例，另行提醒主 Agent 转述。
	if at := strings.LastIndex(team, "\nEOF\n"); at >= 0 {
		team = team[:at] + "\n" + notice + team[at:]
	}
	if m.replyTo == "" {
		return team + "\n" + notice + "\n\n"
	}
	via := "交给同容器的 Hermes 队友"
	if lead {
		via += "，或用 dispatch_task 派给其他主机或实例上的 Hermes 助手"
	}
	return team + "若把本轮的资源保存任务" + via + "，请将下一行原样附在交给它的任务正文中。\n" + notice + "\n\n"
}

// linkSend 发一条消息。新会话只能选 linkCrewList 里的助手，按编号（peerKey）认；在哪个目录、哪个容器里运行由这边决定。
func (s *Server) linkSend(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Chat   string   `json:"chat"`
		Agents []string `json:"agents"`
		To     []string `json:"to"`
		Text   string   `json:"text"`
		Write  bool     `json:"write"`
		agentTune
	}
	if !readJSON(w, r, &in) {
		return
	}
	a, t := chatActor(r), linkTokenOf(r)
	msg := chatMessage{Chat: in.Chat, Text: in.Text, To: in.To, Write: in.Write, agentTune: in.agentTune, replyTo: alephReplyCode(r)}
	msg.resourceTable = slices.Equal(r.Header.Values("X-Aleph-Resource-Table"), []string{"1"})
	if in.Chat == "" {
		list, err := s.linkCrewList(r.Context(), a)
		if err != nil {
			writeErr(w, 500, "读取助手失败")
			return
		}
		for _, key := range in.Agents {
			i := slices.IndexFunc(list, func(g linkAgent) bool { return g.peer.key() == key })
			if i < 0 {
				writeErr(w, 400, "没有这个助手，可能刚被移走，刷新一下再选")
				return
			}
			msg.Peers = append(msg.Peers, list[i].peer)
		}
	}
	c, _, warn, ok := s.chatSend(w, r, a, msg, func(c *agentChat) error {
		_, err := s.Kernel.Audit().Append(r.Context(), audit.Entry{Type: "chatlink.send", Actor: a.Name, ActorKind: string(a.Kind), Entry: a.Entry,
			Message: "从接入的应用发消息：" + c.Title,
			Detail:  map[string]any{"chat": c.ID, "token": t.ID, "owner": t.UserName, "ip": s.clientIP(r)}})
		if err != nil {
			s.Log.Error("写审计失败", "err", err)
			return errors.New("写审计失败，没有发出")
		}
		return nil
	})
	if !ok {
		return
	}
	v := s.linkViewOf(c, a)
	if msg.replyTo != "" {
		// 以实际提交的请求为准。群里未点名的、部分提交失败没发出的都不能冒充本轮的参与者。
		replies := c.Turns[len(c.Turns)-1].Replies
		for i, p := range c.Peers {
			if p.Kind == "hermes" && slices.ContainsFunc(replies, func(x chatReply) bool {
				return x.Host == p.Host && x.Kind == p.Kind && x.Profile == p.Profile && x.Request != "" && x.State != "skipped" && x.State != "lost"
			}) {
				v.Peers[i].Instance = p.Container
			}
		}
	}
	res := map[string]any{"chat": v}
	if warn != "" {
		res["error"] = warn
	}
	writeJSON(w, 200, res)
}

// linkStop 停掉这个令牌自己发出、还没回复完的消息。别处发的（网页上、别的令牌）要到网页上停。
func (s *Server) linkStop(w http.ResponseWriter, r *http.Request) {
	a := chatActor(r)
	c, err := s.chatNow(a.ID, r.PathValue("id"))
	if err != nil {
		chatFail(w, err)
		return
	}
	open := c.brief().Open
	var own []string
	for _, id := range slices.Compact(slices.Clone(open)) {
		if q, err := s.Kernel.Get(id); err == nil && sentBy(q, a) {
			own = append(own, id)
		}
	}
	if len(open) > 0 && len(own) == 0 {
		writeErr(w, 403, "这条不是从这里发出的，请到 Hostower 的网页上停止")
		return
	}
	for _, id := range own {
		if _, err := s.Kernel.Cancel(r.Context(), id, a); err != nil {
			fail(w, err)
			return
		}
	}
	if c, err = s.chatNow(a.ID, c.ID); err != nil {
		chatFail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"chat": s.linkViewOf(c, a)})
}

// ---------- 网页上管理令牌 ----------

func (s *Server) chatTokens(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	list, err := s.Auth.ChatTokens()
	if err != nil {
		writeErr(w, 500, "读取失败")
		return
	}
	writeJSON(w, 200, map[string]any{"tokens": list, "url": s.PublicURL})
}

// chatTokenCreate 签发会话令牌。要先验证身份；令牌本体只在这一次响应里出现。
func (s *Server) chatTokenCreate(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) || !s.requireVerified(w, r) {
		return
	}
	var in struct {
		Name string `json:"name"`
		Days int    `json:"days"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	token, t, err := s.Auth.CreateChatToken(sessionOf(r).User.ID, in.Name, in.Days)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	detail := map[string]any{"id": t.ID, "name": t.Name, "days": in.Days}
	if err := s.auditErr(r, audit.Entry{Type: "chatlink.token.created", Message: "签发会话令牌 " + t.Name, Detail: detail}); err != nil {
		// 写不进审计就不留这个令牌。
		s.Auth.RevokeChatToken(t.ID)
		writeErr(w, 500, "写审计失败，没有签发")
		return
	}
	writeSecret(w, 200, map[string]any{"token": token, "info": t, "url": s.PublicURL})
}

func (s *Server) chatTokenRevoke(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	t, err := s.Auth.RevokeChatToken(r.PathValue("id"))
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, 404, "令牌不存在")
		return
	}
	if err != nil {
		writeErr(w, 500, "吊销失败")
		return
	}
	s.audit(r, audit.Entry{Type: "chatlink.token.revoked", Message: "吊销会话令牌 " + t.Name, Detail: map[string]any{"id": t.ID}})
	s.forgetAgentTiers(r, t.Name)
	writeJSON(w, 200, map[string]any{"ok": true})
}

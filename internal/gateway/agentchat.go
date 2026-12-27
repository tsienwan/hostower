package gateway

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tsienwan/hostower/internal/kernel"
)

// 和助手的会话：网页上的“派任务”以聊天的样子显示，可以接着聊。
//   - 会话只是显示用的记录：谁和哪几个助手说了什么、每条回复对应哪个请求。它没有自己的执行通道，
//     每发一条消息就是一个（或几个）普通的命令请求，照常走 Submit*、判级、审批、审计。
//   - 几个助手在一起就是群聊：@ 了谁就只交给谁（to），没 @ 就都回答；每个人都看得到前面各人说了什么。
//     每一条回复都来自你发的那条消息；同一个 Hermes 里的智能体回答时可以自己去找队友帮忙（bots.go 的“队友”），
//     别的主机、别的助手之间要分工就交给主 Agent。
//   - 接着聊时，把之前的往来放在新消息前面一起交给助手（助手每次都是非交互地新跑一遍，自己不记得上一句）。
//     命令里能看到带了哪些前文，也一起进请求的摘要。
//   - 回复取自请求的输出，去掉助手自己打印的会话编号、用量这些行；执行完以后存一份在会话里。
//   - 会话按用户分开，只能看到自己的；每人最多留 maxChats 个，超过时删掉最久没聊的。删会话只删这份记录，请求和审计都还在。

const (
	maxChats      = 300
	maxChatTurns  = 100
	maxChatPeers  = 20
	maxReplyBytes = 32 << 10
	maxChatTitle  = 80
	// 带给助手的前文：每条和总共的上限（字节）。整条命令是一个参数，Linux 上单个参数最长 128 KB，要留出余量。
	maxPastEach  = 6 << 10
	maxPastTotal = 24 << 10
)

// chatPeer 是会话里的一个助手。
type chatPeer struct {
	Host      string `json:"host"`
	Kind      string `json:"kind"`
	Dir       string `json:"dir,omitempty"`
	Container string `json:"container,omitempty"`
	// Profile 非空是 Hermes 里的一个智能体。名字、头像和在哪个容器里都从它的卡片取（chatPeers），
	// 记在会话里，智能体删掉以后旧会话还认得出是谁。
	Profile string    `json:"profile,omitempty"`
	Name    string    `json:"name,omitempty"`
	Face    string    `json:"face,omitempty"`
	own     agentTune // 智能体自己选定的模型；空表示和 Hermes 一样
	timed   bool      // 渲染的是定时任务的命令，见 hermesRun
}

// peerKey 是助手的编号：主机/种类，智能体再加上 /profile。
func peerKey(host, kind, profile string) string {
	if profile != "" {
		return host + "/" + kind + "/" + profile
	}
	return host + "/" + kind
}

func (p chatPeer) key() string { return peerKey(p.Host, p.Kind, p.Profile) }

// title 是写进请求和提示里的叫法。
func (p chatPeer) title() string {
	if p.Profile != "" {
		return p.Name
	}
	return agentSpecs[p.Kind].title
}

// agentSource 是运行助手的请求的来源标记（agentKindOf 反过来认）。
func agentSource(kind, profile string) string {
	if profile != "" {
		return "agent:" + kind + "/" + profile
	}
	return "agent:" + kind
}

// chatReply 是一个助手对一条消息的回复。State 在请求结束前是 pending、running，结束后是最后的结果。
type chatReply struct {
	Host    string     `json:"host"`
	Kind    string     `json:"kind"`
	Profile string     `json:"profile,omitempty"`
	Request string     `json:"request"`
	State   string     `json:"state"`
	Text    string     `json:"text,omitempty"`
	Start   *time.Time `json:"start,omitempty"`
	End     *time.Time `json:"end,omitempty"`
	// Files 是回复里提到的图片和文档（replyFiles 现取，不存），页面据此显示图片和文件卡片。
	Files []string `json:"files,omitempty"`
	// 这次运行有没有思考的内容、用了几次工具；具体的过程要看的时候再取（requestSteps）。
	Think bool `json:"think,omitempty"`
	Tools int  `json:"tools,omitempty"`
	// Asked 是这次运行里它找过哪些队友（智能体的编号）。
	Asked []string `json:"asked,omitempty"`
	// Switch 写明这条不是用选定的模型答的；没换过是空的。
	Switch *modelSwitch `json:"switch,omitempty"`
}

func (r chatReply) open() bool { return r.State == "pending" || r.State == "running" }

type chatTurn struct {
	At    time.Time `json:"at"`
	Text  string    `json:"text"`
	Write bool      `json:"write,omitempty"`
	// 这一条用的模型和思考强度；空表示跟随助手自己的设置。
	agentTune
	// Summary：这一条是让一个助手汇总上一条里各个助手的回复。
	Summary bool `json:"summary,omitempty"`
	// To 是群聊里点了名的那几个（peerKey），空表示都回答。
	To []string `json:"to,omitempty"`
	// Auto 是定时工作或助手主动发的；主动消息没有用户发言。
	Auto      bool `json:"auto,omitempty"`
	Proactive bool `json:"proactive,omitempty"`
	// Via 是从哪个接入的应用发出的（会话令牌的名称）；空表示在网页上发的。
	Via     string      `json:"via,omitempty"`
	Replies []chatReply `json:"replies"`
}

type agentChat struct {
	V     int        `json:"v"`
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Lead  bool       `json:"lead,omitempty"` // 交给主 Agent 的会话
	Peers []chatPeer `json:"peers"`
	At    time.Time  `json:"at"`
	Turns []chatTurn `json:"turns"`
}

// ---------- 存储 ----------

var errNoChat = errors.New("会话不存在")

func (s *Server) chatLoad(user, id string) (*agentChat, error) {
	var b string
	err := s.DB.QueryRow(`SELECT body FROM agent_chats WHERE id = ? AND user = ?`, id, user).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNoChat
	}
	if err != nil {
		return nil, err
	}
	var c agentChat
	if err := json.Unmarshal([]byte(b), &c); err != nil || c.V != 1 {
		return nil, errNoChat
	}
	return &c, nil
}

func (s *Server) chatSave(user string, c *agentChat) error {
	return s.chatSaveContext(context.Background(), user, c)
}

func (s *Server) chatSaveContext(ctx context.Context, user string, c *agentChat) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	br := c.brief()
	head, err := json.Marshal(br)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO agent_chats (id, user, updated_at, open, brief, body) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET updated_at = excluded.updated_at, open = excluded.open, brief = excluded.brief, body = excluded.body`,
		c.ID, user, br.At.UnixMilli(), len(br.Open) > 0, string(head), string(b))
	return err
}

// chatBrief 是会话列表里的一条，单独存一列：列表不用把每个会话的全文都读出来。
type chatBrief struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Lead  bool       `json:"lead,omitempty"`
	Peers []chatPeer `json:"peers"`
	At    time.Time  `json:"at"`
	// Open 是还没回复完的请求；页面据此显示“正在思考”“等你批准”。
	Open []string `json:"open"`
	// Bad 表示最后一条里有出错的回复（自己停掉、拒绝的不算）。
	Bad bool `json:"bad,omitempty"`
	// Last 是最后一句：有回复就是回复的开头，没有就是发出去的那句。
	Last string `json:"last"`
}

const maxLast = 200 // Last 最长多少个字

func (t chatTurn) last() string {
	for _, r := range t.Replies {
		if r.State == "ok" && r.Text != "" {
			return clipText(r.Text, maxLast)
		}
	}
	return clipText(t.Text, maxLast)
}

func (c *agentChat) brief() chatBrief {
	b := chatBrief{ID: c.ID, Title: c.Title, Lead: c.Lead, Peers: c.Peers, At: c.At, Open: []string{}}
	if n := len(c.Turns); n > 0 {
		b.At, b.Last = c.Turns[n-1].At, c.Turns[n-1].last()
		for _, r := range c.Turns[n-1].Replies {
			switch {
			case r.open():
				b.Open = append(b.Open, r.Request)
			case r.State == "failed" || r.State == "error" || r.State == "rejected" || r.State == "interrupted" || r.State == "lost":
				b.Bad = true
			}
		}
	}
	return b
}

// chatRequest 取一个请求的现状。面板重启后内核只带回最近的请求，更早的从库里读（只读，不放回内核）。
func (s *Server) chatRequest(id string) (*kernel.Request, error) {
	if q, err := s.Kernel.Get(id); err == nil {
		return q, nil
	}
	var b string
	if err := s.DB.QueryRow(`SELECT body FROM requests WHERE id = ?`, id).Scan(&b); err != nil {
		return nil, err
	}
	var q kernel.Request
	if err := json.Unmarshal([]byte(b), &q); err != nil {
		return nil, err
	}
	if q.State == kernel.StatePending || q.State == kernel.StateRunning {
		return nil, errors.New("请求没有结束就丢了")
	}
	return &q, nil
}

// settle 把还没定下来的回复更新成请求现在的状态，返回有没有变化。
func (s *Server) settle(c *agentChat) bool {
	changed := false
	for i := range c.Turns {
		for j := range c.Turns[i].Replies {
			r := &c.Turns[i].Replies[j]
			if !r.open() {
				continue
			}
			req, err := s.chatRequest(r.Request)
			if err != nil {
				r.State, changed = "lost", true
				continue
			}
			if next := replyOf(*r, req); next.State != r.State || next.Text != r.Text {
				*r, changed = next, true
			}
		}
	}
	return changed
}

// replyOf 从请求里取出一个助手的回复。
func replyOf(r chatReply, req *kernel.Request) chatReply {
	var t *kernel.Target
	for _, x := range req.Targets {
		if x.Host == r.Host {
			t = x
		}
	}
	switch {
	case t == nil:
		r.State = "lost"
		return r
	case req.State == kernel.StatePending:
		r.State = "pending"
		return r
	case req.State == kernel.StateRunning:
		// 同一个请求里别的主机可能还没跑完，这一台先完成的先显示。
		if t.State != "ok" && t.State != "failed" && t.State != "error" && t.State != "skipped" {
			r.State, r.Start = "running", t.StartedAt
			return r
		}
	case t.State == "waiting" || t.State == "running" || t.State == "":
		// 没轮到它就结束了：拒绝、过期、取消、中断，用请求的状态。
		r.State = string(req.State)
		return r
	case req.State == kernel.StateCancelled || req.State == kernel.StateInterrupted:
		if t.State != "ok" {
			r.State = string(req.State)
			return r
		}
	}
	r.State, r.Start, r.End = t.State, t.StartedAt, t.EndedAt
	run := readAgentRun(r.Kind, t.Output)
	r.Text, r.Think, r.Tools, r.Asked, r.Switch = run.Answer, run.Think, run.Tools, run.Asked, run.Switch
	if r.Text == "" {
		r.Text = t.Error
	}
	return r
}

var (
	ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	// sessionIDRe 是 Hermes 在标准错误里打印的会话编号，不算回复。
	sessionIDRe = regexp.MustCompile(`(?i)^\s*session(?:[_ ]id)?:\s*\S+\s*$`)
)

// clipBytes 按字节截短，不在多字节字符中间切开。
func clipBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "\n…（后面太长，省略了）"
}

// unfinished 是跑了一半没成功的状态：接着聊时也告诉助手上次到了哪里。没有执行过的（拒绝、过期）不提。
var unfinished = map[string]bool{"failed": true, "error": true, "cancelled": true, "interrupted": true}

// chatPrompt 把之前的往来放在新消息前面。从最近的开始放，放不下的更早的就省略。
// 群聊里各人说的都放进去，并写明是谁；names 是各个成员（按 peerKey）在群里叫什么。
func chatPrompt(c *agentChat, p chatPeer, text string, names map[string]string) string {
	each, intro := maxPastEach, ""
	if len(c.Peers) > 1 {
		each = min(each, max(maxPastTotal/2/len(c.Peers), 1<<10))
		all := make([]string, len(c.Peers))
		for i, x := range c.Peers {
			all[i] = names[x.key()]
		}
		intro = "这是一个群聊，成员有：" + strings.Join(all, "、") + "。你是" + names[p.key()] + "。大家都看得到彼此说的话。"
	}
	var past []string
	total, cut := 0, false
	for i := len(c.Turns) - 1; i >= 0; i-- {
		t := c.Turns[i]
		said := ""
		for _, r := range t.Replies {
			key := peerKey(r.Host, r.Kind, r.Profile)
			mine := key == p.key()
			if r.State != "ok" && (!mine || !unfinished[r.State]) {
				continue
			}
			who := "你"
			if !mine {
				who = names[key]
			}
			if t.Summary && !mine {
				who += "的汇总"
			}
			if r.State != "ok" {
				who += "（没有答完就中断了）"
			}
			said += who + "：" + clipBytes(r.Text, each) + "\n"
		}
		if said == "" {
			continue
		}
		s := said
		if !t.Proactive {
			s = "我" + toWhom(t.To, names) + "：" + clipBytes(t.Text, maxPastEach) + "\n\n" + said
		}
		if total+len(s) > maxPastTotal {
			cut = true
			break
		}
		total += len(s)
		past = append(past, s)
	}
	if len(past) == 0 {
		if intro != "" {
			return intro + "\n\n我现在说：\n" + text
		}
		return text
	}
	var b strings.Builder
	b.WriteString(intro)
	if intro != "" {
		b.WriteString("下面是之前的对话，请接着往下聊，用我最后这句话的语言回复。\n\n")
	} else {
		b.WriteString("下面是我们之前的对话，请接着往下聊，用我最后这句话的语言回复。\n\n")
	}
	if cut {
		b.WriteString("（更早的省略了）\n\n")
	}
	for i := len(past) - 1; i >= 0; i-- {
		b.WriteString(past[i] + "\n")
	}
	b.WriteString("我现在说：\n" + text)
	return b.String()
}

// toWhom 是“（对某某说）”；没点名就是空的。
func toWhom(to []string, names map[string]string) string {
	if len(to) == 0 {
		return ""
	}
	who := make([]string, len(to))
	for i, k := range to {
		who[i] = names[k]
	}
	return "（对" + strings.Join(who, "、") + "说）"
}

// chatNames 是会话里各个助手在群里的叫法：智能体和登记过的用名字，别的写它是哪一种、在哪台主机。
func (s *Server) chatNames(list []chatPeer) map[string]string {
	out := map[string]string{}
	for _, p := range list {
		name := p.title()
		if p.Profile == "" {
			if card, err := s.crewCard(p.Host, p.Kind, ""); err == nil && card != nil {
				name = card.Name
			} else {
				name += "（" + p.Host + "）"
			}
		}
		out[p.key()] = "「" + name + "」"
	}
	return out
}

// summaryPrompt 把上一条里各个助手的回复按主机分段，交给其中一个助手汇总。
func summaryPrompt(c *agentChat, t chatTurn, text string) string {
	var b strings.Builder
	b.WriteString(text + "\n\n任务原文：" + clipBytes(t.Text, maxPastEach) + "\n")
	each := maxPastTotal / len(t.Replies)
	for _, r := range t.Replies {
		title := agentSpecs[r.Kind].title
		if p, ok := c.peerOf(r.Host, r.Kind, r.Profile); ok {
			title = p.title()
		}
		b.WriteString("\n## " + r.Host + "（" + title)
		if r.State != "ok" {
			b.WriteString("，没有成功")
		}
		b.WriteString("）\n\n" + clipBytes(r.Text, each) + "\n")
	}
	return b.String()
}

// ---------- 接口 ----------

func (s *Server) agentChatList(w http.ResponseWriter, r *http.Request) {
	user := sessionOf(r).User.ID
	out, err := s.chatBriefs(user)
	if err != nil {
		fail(w, err)
		return
	}
	groups, err := s.chatGroups(user)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"chats": out, "groups": groups})
}

// chatBriefs 列出一个人的会话，还没回复完的先更新成现在的状态。
func (s *Server) chatBriefs(user string) ([]chatBrief, error) {
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	rows, err := s.DB.Query(`SELECT id, open, brief FROM agent_chats WHERE user = ? ORDER BY updated_at DESC LIMIT ?`, user, maxChats)
	if err != nil {
		return nil, err
	}
	out := []chatBrief{}
	var open []int // 还没回复完的，读完列表再更新（库只有一个连接）
	for rows.Next() {
		var id, b string
		var o bool
		var c chatBrief
		if rows.Scan(&id, &o, &b) != nil || json.Unmarshal([]byte(b), &c) != nil {
			continue
		}
		if o {
			open = append(open, len(out))
		}
		out = append(out, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for _, i := range open {
		if c, err := s.chatLoad(user, out[i].ID); err == nil && s.settle(c) {
			s.chatSave(user, c)
			out[i] = c.brief()
		}
	}
	return out, nil
}

func (s *Server) agentChatGet(w http.ResponseWriter, r *http.Request) {
	c, err := s.chatNow(sessionOf(r).User.ID, r.PathValue("id"))
	if err != nil {
		chatFail(w, err)
		return
	}
	writeJSON(w, 200, c.withFiles())
}

// chatNow 取一个会话，还没回复完的先更新成现在的状态。
func (s *Server) chatNow(user, id string) (*agentChat, error) {
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	c, err := s.chatLoad(user, id)
	if err == nil && s.settle(c) {
		s.chatSave(user, c)
	}
	return c, err
}

func chatFail(w http.ResponseWriter, err error) {
	if errors.Is(err, errNoChat) {
		writeErr(w, 404, err.Error())
		return
	}
	fail(w, err)
}

func (s *Server) agentChatTitle(w http.ResponseWriter, r *http.Request) {
	if c := s.chatRetitle(w, r); c != nil {
		writeJSON(w, 200, c.withFiles())
	}
}

// chatRetitle 给会话改名，网页和会话入口共用；没改成时已经回了原因，返回 nil。只是显示用的，不动请求和审计。
func (s *Server) chatRetitle(w http.ResponseWriter, r *http.Request) *agentChat {
	var in struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &in) {
		return nil
	}
	in.Title = strings.Join(strings.Fields(in.Title), " ")
	if in.Title == "" || utf8.RuneCountInString(in.Title) > maxChatTitle {
		writeErr(w, 400, "名字不能为空，最长 "+strconv.Itoa(maxChatTitle)+" 个字")
		return nil
	}
	user := chatActor(r).ID
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	c, err := s.chatLoad(user, r.PathValue("id"))
	if err != nil {
		chatFail(w, err)
		return nil
	}
	c.Title = in.Title
	if err := s.chatSave(user, c); err != nil {
		fail(w, err)
		return nil
	}
	return c
}

func (s *Server) agentChatDelete(w http.ResponseWriter, r *http.Request) {
	user := sessionOf(r).User.ID
	s.chatMu.Lock()
	c, err := s.chatLoad(user, r.PathValue("id"))
	if err == nil {
		if !s.mustAudit(w, r, "agents.chat", "删除和助手的会话："+c.Title, map[string]any{"chat": c.ID, "turns": len(c.Turns)}) {
			s.chatMu.Unlock()
			return
		}
		_, err = s.DB.Exec(`DELETE FROM agent_chats WHERE id = ? AND user = ?`, c.ID, user)
	}
	s.chatMu.Unlock()
	if err != nil {
		chatFail(w, err)
		return
	}
	s.dropGroupName(user, c.Peers)
	w.WriteHeader(http.StatusNoContent)
}

// chatPeers 核对会话里的助手：主机存在、种类认识、不重复。
// 智能体的名字、头像、容器和模型换成卡片上现在的，不用传进来的。
func (s *Server) chatPeers(in []chatPeer) error {
	if len(in) == 0 || len(in) > maxChatPeers {
		return errors.New("至少选一个助手，最多 " + strconv.Itoa(maxChatPeers) + " 个")
	}
	seen := map[string]bool{}
	for i, p := range in {
		in[i].Name, in[i].Face = "", ""
		if _, ok := agentSpecs[p.Kind]; !ok {
			return errors.New("不认识的 AI 编程助手")
		}
		if _, ok := s.Kernel.Inventory().Host(p.Host); !ok {
			return errors.New("主机 " + p.Host + " 不存在")
		}
		if seen[p.key()] {
			return errors.New("同一个助手选了两次")
		}
		seen[p.key()] = true
		if p.Profile == "" {
			continue
		}
		c, err := s.crewCard(p.Host, p.Kind, p.Profile)
		switch {
		case err != nil:
			return err
		case c == nil:
			return errors.New("这个智能体已经删掉了")
		case !c.Ready:
			return errors.New(c.Name + " 还没建好")
		}
		in[i] = c.peer()
	}
	return nil
}

// chatMessage 是发一条消息：没有 Chat 时新开一个会话，有就接着聊。
type chatMessage struct {
	Chat  string     `json:"chat"`
	Peers []chatPeer `json:"peers"`
	Text  string     `json:"text"`
	Write bool       `json:"write"`
	// To 是群聊里点了名的那几个（peerKey）；空表示都回答。
	To []string `json:"to"`
	agentTune
	// Summary 是让哪个助手（按编号认）汇总上一条里各个助手的回复。
	Summary       string `json:"summary"`
	Preview       bool   `json:"preview"`
	replyTo       string // 仅 linkSend 从本次请求头核对后填写，不写进用户原话和后续会话。
	resourceTable bool   // 只提示排版，不触发保存回执。
}

func (s *Server) agentChatSend(w http.ResponseWriter, r *http.Request) {
	var in chatMessage
	if !readJSON(w, r, &in) {
		return
	}
	c, reqs, warn, ok := s.chatSend(w, r, actor(sessionOf(r)), in, nil)
	if !ok {
		return
	}
	res := map[string]any{"chat": c.withFiles(), "requests": reqs}
	if warn != "" {
		res["error"] = warn
	}
	writeJSON(w, 200, res)
}

// chatSend 把一条消息变成请求提交上去，记进会话。会话归 a.ID 这个人；before 不为空时在提交之前调用，返回错误就不提交。
// 没有发成（或者只是预览）时已经写好了回应，ok 是假；warn 是发出去了但有一部分没成的说明。
func (s *Server) chatSend(w http.ResponseWriter, r *http.Request, a kernel.Actor, in chatMessage, before func(c *agentChat) error) (chat *agentChat, sent []*kernel.Request, warn string, ok bool) {
	if !validPrompt(in.Text) {
		writeErr(w, 400, "任务不能为空，最长 "+strconv.Itoa(maxAgentPrompt)+" 个字")
		return
	}
	text := strings.TrimSpace(in.Text)
	user := a.ID
	s.chatMu.Lock()
	defer s.chatMu.Unlock()

	var c *agentChat
	if in.Chat != "" {
		var err error
		if c, err = s.chatLoad(user, in.Chat); err != nil {
			chatFail(w, err)
			return
		}
		s.settle(c)
		if len(c.Turns) >= maxChatTurns {
			writeErr(w, 400, "这个会话太长了，请新开一个")
			return
		}
		for _, x := range c.Turns[len(c.Turns)-1].Replies {
			if x.open() {
				writeErr(w, 409, "上一条还没回复完，等它结束再发")
				return
			}
		}
	} else {
		id := make([]byte, 8)
		rand.Read(id)
		c = &agentChat{V: 1, ID: "ch-" + hex.EncodeToString(id), Title: promptHead(text), Peers: in.Peers, At: time.Now().UTC()}
	}
	if err := s.chatPeers(c.Peers); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	c.Lead = s.leads(c.Peers)

	turn := chatTurn{At: time.Now().UTC(), Text: text, Write: in.Write, agentTune: in.agentTune, Summary: in.Summary != ""}
	if a.Entry == "chatlink" {
		turn.Via = a.Name
	}
	to := c.Peers
	if len(in.To) > 0 && !turn.Summary {
		to = nil
		for _, p := range c.Peers {
			if slices.Contains(in.To, p.key()) {
				to, turn.To = append(to, p), append(turn.To, p.key())
			}
		}
		if len(to) != len(in.To) {
			writeErr(w, 400, "点名的助手不在这个群聊里")
			return
		}
		if len(to) == len(c.Peers) {
			turn.To = nil
		}
	}
	if turn.Summary {
		to = nil
		for _, p := range c.Peers {
			if p.key() == in.Summary {
				to = []chatPeer{p}
			}
		}
		if to == nil || len(c.Turns) == 0 || len(c.Turns[len(c.Turns)-1].Replies) < 2 {
			writeErr(w, 400, "没有可以汇总的回复")
			return
		}
		turn.Write = false
	}
	// 各种助手的模型名互不相通，几种一起问时只能各用各的。
	if in.Model != "" && slices.ContainsFunc(to, func(p chatPeer) bool { return p.Kind != to[0].Kind }) {
		writeErr(w, 400, "选了不同种类的助手，不能指定同一个模型")
		return
	}
	names := s.chatNames(c.Peers)

	// 同一种助手并成一个请求，每台主机上的命令按它自己的前文和工作目录渲染。
	// 容器版和直接装在主机上的分开：两种命令的等级可能不一样，不要互相拉高。
	// 每个智能体各是一个请求：几个智能体可以在同一台主机上，而一个请求里每台主机只有一条命令。
	type group struct {
		kind    string
		boxed   bool
		profile string
	}
	var order []group
	titles := map[group]string{}
	plans := map[group][]plannedTarget{}
	for _, p := range to {
		if turn.Write {
			card, err := s.crewCard(p.Host, p.Kind, p.Profile)
			if err != nil {
				fail(w, err)
				return
			}
			if card != nil && card.readOnly() {
				writeErr(w, 400, card.Name+" 是只读的助手，不能放开改文件")
				return
			}
		}
		if err := s.checkTune(r.Context(), p, turn.agentTune); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		prompt := chatPrompt(c, p, text, names)
		team := s.teamNote(p, names[p.key()], c.ID, c.Peers)
		prompt = withTeam(in.alephTeam(p, c.Lead, team), prompt)
		if turn.Summary {
			prompt = summaryPrompt(c, c.Turns[len(c.Turns)-1], text)
		}
		cmd, err := agentCommand(p, prompt, turn.Write, c.Lead, turn.agentTune)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		g := group{p.Kind, p.Container != "", p.Profile}
		titles[g] = p.title()
		if _, ok := plans[g]; !ok {
			order = append(order, g)
		}
		plans[g] = append(plans[g], plannedTarget{host: p.Host, command: cmd})
	}

	if in.Preview {
		var all []plannedTarget
		for _, g := range order {
			all = append(all, plans[g]...)
		}
		s.submitPlan(w, r, all, true, kernel.Strategy{}, nil, "")
		return
	}

	if before != nil {
		if err := before(c); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	var reqs []*kernel.Request
	var failed error
	for _, g := range order {
		title := titles[g]
		intent := func(n int) string {
			switch {
			case turn.Summary:
				return "汇总各个助手的回复（" + title + "）"
			case g.profile != "":
				return "和智能体 " + title + " 对话：" + promptHead(text)
			case c.Lead:
				return "交给主 Agent（" + title + "）：" + promptHead(text)
			case n > 1:
				return "Agent 任务（" + title + "）：" + promptHead(text) + "（" + strconv.Itoa(n) + " 台主机）"
			}
			return "Agent 任务（" + title + "）：" + promptHead(text)
		}
		got, err := s.submitPlanned(r.Context(), a, plans[g], kernel.Strategy{}, intent, agentSource(g.kind, g.profile))
		for _, q := range got {
			reqs = append(reqs, q)
			for _, t := range plans[g] {
				turn.Replies = append(turn.Replies, replyOf(chatReply{Host: t.host, Kind: g.kind, Profile: g.profile, Request: q.ID}, q))
			}
		}
		if err != nil {
			failed = err
			break
		}
	}
	if len(reqs) == 0 {
		fail(w, failed)
		return
	}
	c.Turns = append(c.Turns, turn)
	if failed != nil {
		// 前面的请求已经提交了：和这次的错误一起告诉页面。
		warn = failed.Error()
	}
	if err := s.chatSave(user, c); err != nil {
		s.Log.Error("存会话失败", "err", err)
		warn = "任务已经提交，但会话没存下来，到“活动”里看结果"
	} else {
		s.DB.Exec(`DELETE FROM agent_chats WHERE user = ? AND id NOT IN (SELECT id FROM agent_chats WHERE user = ? ORDER BY updated_at DESC LIMIT ?)`, user, user, maxChats)
		s.Kernel.Publish(kernel.Event{Type: "system", Data: map[string]any{"chats": true}}) // 别的设备、别的应用发的，开着的页面也要马上看到
	}
	return c, reqs, warn, true
}

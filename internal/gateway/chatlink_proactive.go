package gateway

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/snippet"
)

// 会话入口的主动消息分两步。接入的应用只能选时间和话题，不能提供提示词、模型、
// 上下文或待发送的正文。先让容器内的模型判断，应用复核免打扰等设置后再确认。
// 和普通消息一样由会话令牌发起，走内核判级、审批和审计，不创建定时任务。
type proactiveDraft struct {
	token, id, chat, request, text string
	turns                          int
	cardAt                         time.Time
	expires                        time.Time
}

type proactiveMessage struct {
	Chat  string `json:"chat,omitempty"`
	Proof string `json:"proof"`
	Text  string `json:"text"`
	Topic string `json:"topic"`
}

type proactiveLine struct {
	Role string    `json:"role"`
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

// 容器更新会换 ID，但 Hermes 的身份随 /opt/data 数据卷保留。摘要绑定主机、
// 实例、智能体和数据卷的创建时间；同名新卷不能沿用旧设置或接收旧上下文。
// 容器 ID 另用于锁定单次命令，避免查完到运行前被同名容器替换。
type proactiveBox struct {
	id      string
	created time.Time
	cardAt  time.Time
}

func proactiveID(p chatPeer, created time.Time) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(p.Host+"\x00"+p.Container+"\x00"+p.Profile+"\x00"+created.UTC().Format(time.RFC3339Nano))))
}

const inspectProactive = `docker inspect --type container -f '{{.Id}} {{.Name}} {{.State.Running}} {{index .Config.Labels "com.hostower.app"}} {{index .Config.Labels "com.docker.compose.service"}} {{range .Mounts}}{{if eq .Destination "/opt/data"}}{{.Type}} {{.Name}}{{end}}{{end}}' `
const inspectProactiveVolume = `docker volume inspect -f '{{.Name}} {{.CreatedAt}} {{index .Labels "com.docker.compose.project"}} {{index .Labels "com.docker.compose.volume"}}' `

func (s *Server) proactiveBox(ctx context.Context, a kernel.Actor, p chatPeer) proactiveBox {
	if !apps.InstanceRe.MatchString(p.Container) {
		return proactiveBox{}
	}
	volume := p.Container + "_data"
	out, code, err := s.Kernel.Query(ctx, a, p.Host, inspectProactive+p.Container+" && "+inspectProactiveVolume+volume)
	f := strings.Fields(out)
	if err != nil || code != 0 || len(f) != 11 || !validContainerID(f[0]) || f[1] != "/"+p.Container ||
		f[2] != "true" || f[3] != p.Container || f[4] != "hermes" || f[5] != "volume" || f[6] != volume || f[7] != volume ||
		f[9] != p.Container || f[10] != "data" {
		return proactiveBox{}
	}
	created, err := time.Parse(time.RFC3339Nano, f[8])
	if err != nil || created.IsZero() || created.After(time.Now()) {
		return proactiveBox{}
	}
	return proactiveBox{id: f[0], created: created}
}

func validContainerID(id string) bool {
	return len(id) == 64 && strings.Trim(id, "0123456789abcdef") == ""
}

func (s *Server) proactiveAllowed(a kernel.Actor, host string) bool {
	if a.Entry != "chatlink" || a.Kind != kernel.AI || s.Kernel.Paused() {
		return false
	}
	h, ok := s.Kernel.Inventory().Host(host)
	if !ok || h.Sensitivity == risk.SensHigh {
		return false
	}
	tier := s.Kernel.TierFor(a.Name, h).Tier
	return tier == kernel.TierAuto || tier == kernel.TierFull
}

// 仅查询选定主机。和普通会话一样，已登记的默认助手优先，否则取该主机上
// 第一个容器版 Hermes。主机版、未建成、变更中或不受管的实例不能替代目标。
func (s *Server) proactiveTarget(ctx context.Context, a kernel.Actor, host, profile string) (chatPeer, proactiveBox) {
	var no chatPeer
	if !s.proactiveAllowed(a, host) || profile != "" && (!profileRe.MatchString(profile) || profile == "default") {
		return no, proactiveBox{}
	}
	card, err := s.crewCard(host, "hermes", profile)
	if err != nil || profile != "" && (card == nil || !card.Ready) || card != nil && (card.Container == "" || card.Job.open()) {
		return no, proactiveBox{}
	}
	if st := s.mcpStatus()[host]; st.Known && !st.Online {
		return no, proactiveBox{}
	}
	ha := s.installedRecords(ctx, a, []string{host})[0]
	if ha.Error != "" {
		return no, proactiveBox{}
	}
	p := chatPeer{Host: host, Kind: "hermes"}
	if card != nil {
		p = card.peer()
	} else {
		for _, x := range ha.Installed {
			if boxedAgents[x.App] == "hermes" {
				p.Container = x.Instance
				break
			}
		}
	}
	if p.Host != host || p.Kind != "hermes" || p.Profile != profile || !usableHermes(findInstalled(ha, p.Container)) {
		return no, proactiveBox{}
	}
	box := s.proactiveBox(ctx, a, p)
	if card != nil {
		// 智能体重建时会分配新编号。卡片时间在编辑时也会改变，只用于复核本次提议。
		box.cardAt = card.At
	}
	return p, box
}

// 仅专门询问时才核对数据卷，普通助手列表不增加主机查询。应用每次检查前
// 先取一次编号，这里只短时保留编号对应的目标；检查和发送时都重新验证。
func (s *Server) linkProactiveAgent(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if !slices.Equal(q["bots"], []string{"1"}) || !slices.Equal(q["proactive"], []string{"1"}) || len(q["host"]) != 1 || len(q["profile"]) > 1 {
		writeErr(w, 400, "请求格式错误")
		return
	}
	list := []linkAgent{}
	a := chatActor(r)
	p, box := s.proactiveTarget(r.Context(), a, q.Get("host"), q.Get("profile"))
	if box.id != "" {
		id := proactiveID(p, box.created)
		target := &chatPeer{Host: p.Host, Profile: p.Profile}
		key := linkTokenOf(r).ID + "/" + id
		s.proactiveBoxes.Store(key, target)
		time.AfterFunc(3*time.Minute, func() { s.proactiveBoxes.CompareAndDelete(key, target) })
		list = append(list, linkAgent{Host: p.Host, Kind: p.Kind, Profile: p.Profile, Boxed: true, Online: true, ProactiveID: id})
	}
	writeJSON(w, 200, map[string]any{"agents": list})
}

func (s *Server) proactivePeer(ctx context.Context, a kernel.Actor, token, id string) (chatPeer, proactiveBox, bool) {
	v, ok := s.proactiveBoxes.Load(token + "/" + id)
	if !ok {
		return chatPeer{}, proactiveBox{}, false
	}
	t := v.(*chatPeer)
	p, box := s.proactiveTarget(ctx, a, t.Host, t.Profile)
	return p, box, box.id != "" && proactiveID(p, box.created) == id
}

// 调用方持有 chatMu。只看这个人和这个助手的最新单聊，即使不适合也不改找别的会话。
// 最近一轮须为用户主动交谈并已成功结束，不能让主动消息或定时工作触发下一轮。
func (s *Server) proactiveChat(ctx context.Context, user string, p chatPeer, created time.Time) (*agentChat, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM agent_chats WHERE user = ?
		AND json_array_length(brief, '$.peers') = 1
		AND json_extract(brief, '$.peers[0].host') = ? AND json_extract(brief, '$.peers[0].kind') = 'hermes'
		AND coalesce(json_extract(brief, '$.peers[0].profile'), '') = ?
		AND json_extract(brief, '$.peers[0].container') = ?
		ORDER BY updated_at DESC, id DESC LIMIT 1`, user, p.Host, p.Profile, p.Container).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c, err := s.chatLoad(user, id)
	if err != nil {
		return nil, err
	}
	// 主动消息也占一轮。至少给用户留一轮，免得看完消息就不能在原话题接着聊。
	if len(c.Peers) != 1 || c.Peers[0].key() != p.key() || c.Peers[0].Container != p.Container ||
		len(c.Turns) == 0 || len(c.Turns) >= maxChatTurns-1 {
		return nil, nil
	}
	s.settle(c)
	last := c.Turns[len(c.Turns)-1]
	if last.At.Before(created) || last.Auto || last.Proactive || last.Text == "" || len(last.Replies) != 1 || last.Replies[0].State != "ok" || last.Replies[0].Text == "" {
		return nil, nil
	}
	at := last.At
	if end := last.Replies[0].End; end != nil && end.After(at) {
		at = *end
	}
	if age := time.Since(at); age < 15*time.Minute || age > 14*24*time.Hour {
		return nil, nil
	}
	return c, nil
}

// 不带工具、文件、定时工作的提示词或其他会话。最后八句话保持原先顺序。
func proactiveHistory(c *agentChat, loc *time.Location, created time.Time) []proactiveLine {
	lines := make([]proactiveLine, 0, 8)
	add := func(role, text string, at time.Time) bool {
		text = strings.TrimSpace(text)
		if text == "" || len(lines) >= 8 || strings.ContainsRune(text, 0) || kernel.Redact(text) != text {
			return false
		}
		if utf8.RuneCountInString(text) > 500 {
			text = clipText(text, 499)
		}
		lines = append(lines, proactiveLine{role, text, at.In(loc)})
		return true
	}
	for i := len(c.Turns) - 1; i >= 0 && len(lines) < 8; i-- {
		t := c.Turns[i]
		if t.At.Before(created) {
			break
		}
		if len(t.Replies) != 1 || t.Auto && !t.Proactive || t.Replies[0].State != "ok" {
			break
		}
		r := t.Replies[0]
		if peerKey(r.Host, r.Kind, r.Profile) != c.Peers[0].key() {
			break
		}
		at := t.At
		if r.End != nil {
			at = *r.End
		}
		if !add("assistant", r.Text, at) || !t.Proactive && !add("user", t.Text, t.At) {
			break
		}
	}
	slices.Reverse(lines)
	return lines
}

// 这里不用 hermes chat，防止执行工具、启动插件或保存推理会话。输入走内核已支持的
// 上传文件标准输入，摘要随请求一起核对；对话不进入命令行或审计，任务结束即清理。
// 断开连接时会取消内核请求；容器内另有限时，防止 docker exec 断开后继续占用模型。
func proactiveCommand(p chatPeer, containerID string) string {
	home := "/opt/data"
	if p.Profile != "" {
		home += "/profiles/" + p.Profile
	}
	return apps.ManagedHermesCheck(p.Container) +
		"docker exec -i -u hermes -w /opt/hermes " + containerID +
		" /usr/bin/env -i PATH=/opt/hermes/.venv/bin:/usr/bin:/bin LANG=C.UTF-8 HOME=" + home + " HERMES_HOME=" + home +
		" /usr/bin/timeout -k 1 48 /opt/hermes/.venv/bin/python3 -I -B -c " + snippet.Quote(apps.AlephProactivePy)
}

func (s *Server) proactiveRun(ctx context.Context, a kernel.Actor, p chatPeer, containerID string, data []byte) (*kernel.Request, error) {
	failed := errors.New("主动消息检查失败")
	h, ok := s.Kernel.Inventory().Host(p.Host)
	if !ok || !s.proactiveAllowed(a, p.Host) || !validContainerID(containerID) || p.Kind != "hermes" ||
		!apps.InstanceRe.MatchString(p.Container) || p.Profile != "" && (p.Profile == "default" || !profileRe.MatchString(p.Profile)) {
		return nil, failed
	}
	cmd := proactiveCommand(p, containerID)
	if level, _ := s.Kernel.Assess(h, cmd, risk.L1); level != risk.L1 {
		return nil, failed
	}
	in := &kernel.Input{Kind: "upload", Label: "主动消息上下文", Upload: randomHex(16), Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}
	path, err := s.Kernel.UploadPath(in.Upload)
	if err != nil || os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return nil, failed
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, failed
	}
	defer os.Remove(path)
	_, err = f.Write(data)
	if f.Close() != nil || err != nil || ctx.Err() != nil {
		return nil, failed
	}
	q, err := s.Kernel.SubmitCommand(ctx, a, kernel.CommandSpec{
		Hosts: []string{p.Host}, Commands: map[string]string{p.Host: cmd}, Intent: "检查是否适合主动发消息",
		Declared: risk.L1, Timeout: 50 * time.Second, Input: in,
	})
	if err != nil {
		return nil, failed
	}
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for q.State == kernel.StateRunning && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-ticker.C:
			q, err = s.Kernel.Get(q.ID)
			if err != nil {
				return nil, failed
			}
		}
	}
	if q.State == kernel.StatePending || q.State == kernel.StateRunning {
		// 档位在提交前变了、写策略审计失败或调用方断开，都不留下待批准的命令。
		s.Kernel.Cancel(context.WithoutCancel(ctx), q.ID, a)
	}
	if ctx.Err() != nil || q.State != kernel.StateDone || len(q.Targets) != 1 || q.Targets[0].State != "ok" ||
		q.Targets[0].Truncated || q.Level != risk.L1 || !sentBy(q, a) {
		return nil, failed
	}
	return q, nil
}

func validProactiveTopics(topics []string) bool {
	if len(topics) == 0 || len(topics) > 3 {
		return false
	}
	for i, t := range topics {
		if t != "followup" && t != "recommend" && t != "chat" || slices.Contains(topics[:i], t) {
			return false
		}
	}
	return true
}

func (s *Server) linkProactive(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     string    `json:"proactive_id"`
		Now    time.Time `json:"now"`
		Topics []string  `json:"topics"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.ID) != 64 || time.Since(in.Now).Abs() > 5*time.Minute || !validProactiveTopics(in.Topics) {
		writeErr(w, 400, "请求格式错误")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()
	a, token := chatActor(r), linkTokenOf(r)
	// 先确认令牌确实查询过这个助手，再拦下同一助手的并发检查，避免重复查询主机。
	if _, ok := s.proactiveBoxes.Load(token.ID + "/" + in.ID); !ok {
		writeErr(w, 409, "主动消息已失效")
		return
	}
	if _, busy := s.proactiveRunning.LoadOrStore(in.ID, struct{}{}); busy {
		writeJSON(w, 200, proactiveMessage{})
		return
	}
	defer s.proactiveRunning.Delete(in.ID)
	p, box, ok := s.proactivePeer(ctx, a, token.ID, in.ID)
	if !ok {
		writeErr(w, 409, "主动消息已失效")
		return
	}
	s.chatMu.Lock()
	c, err := s.proactiveChat(ctx, a.ID, p, box.created)
	s.chatMu.Unlock()
	if err != nil {
		writeErr(w, 500, "读取失败")
		return
	}
	if c == nil {
		writeJSON(w, 200, proactiveMessage{})
		return
	}
	// 最后一轮不完整或涉及凭据就静默，不能改用更早的问答。静默不占模型检查额度。
	history := proactiveHistory(c, in.Now.Location(), box.created)
	if n := len(history); n < 2 || history[n-2].Role != "user" || history[n-1].Role != "assistant" {
		writeJSON(w, 200, proactiveMessage{})
		return
	}
	if !s.proactiveLimit.allow(token.ID) {
		writeErr(w, 429, "尝试过于频繁，请稍后再试")
		return
	}
	data, err := json.Marshal(map[string]any{"now": in.Now, "topics": in.Topics, "history": history})
	if err != nil {
		writeErr(w, 400, "请求格式错误")
		return
	}
	q, err := s.proactiveRun(ctx, a, p, box.id, data)
	if err != nil {
		writeErr(w, 502, "主动消息检查失败")
		return
	}
	var answer map[string]*string
	if json.Unmarshal([]byte(q.Targets[0].Output), &answer) != nil || len(answer) != 2 || answer["text"] == nil || answer["topic"] == nil {
		writeErr(w, 502, "主动消息检查失败")
		return
	}
	result := proactiveMessage{Text: *answer["text"], Topic: *answer["topic"]}
	if (result.Text == "") != (result.Topic == "") || result.Text != "" && (!slices.Contains(in.Topics, result.Topic) ||
		utf8.RuneCountInString(result.Text) > 300 || strings.TrimSpace(result.Text) != result.Text || strings.IndexFunc(result.Text, unicode.IsControl) >= 0 ||
		kernel.Redact(result.Text) != result.Text || strings.ContainsAny(result.Text, "<>") || strings.Contains(result.Text, "](")) {
		writeErr(w, 502, "主动消息检查失败")
		return
	}
	if result.Text != "" {
		result.Chat = c.ID
		result.Proof = randomHex(32)
		d := &proactiveDraft{token: token.ID, id: in.ID, chat: c.ID, request: q.ID, text: result.Text, turns: len(c.Turns), cardAt: box.cardAt, expires: time.Now().Add(time.Minute)}
		s.proactive.Store(result.Proof, d)
		time.AfterFunc(time.Minute, func() { s.proactive.CompareAndDelete(result.Proof, d) })
	}
	writeJSON(w, 200, result)
}

func (s *Server) linkProactiveSend(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID    string    `json:"proactive_id"`
		Proof string    `json:"proof"`
		Until time.Time `json:"until"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	a, token := chatActor(r), linkTokenOf(r)
	raw, ok := s.proactive.Load(in.Proof)
	if !ok || time.Until(in.Until) > 10*time.Second || !in.Until.After(time.Now()) {
		writeErr(w, 409, "主动消息已失效")
		return
	}
	d := raw.(*proactiveDraft)
	if d.token != token.ID || d.id != in.ID || !s.proactive.CompareAndDelete(in.Proof, d) {
		writeErr(w, 409, "主动消息已失效")
		return
	}
	until := in.Until
	if d.expires.Before(until) {
		until = d.expires
	}
	ctx, cancel := context.WithDeadline(r.Context(), until)
	defer cancel()
	p, box, ok := s.proactivePeer(ctx, a, token.ID, in.ID)
	if !ok || !box.cardAt.Equal(d.cardAt) || ctx.Err() != nil {
		writeErr(w, 409, "主动消息已失效")
		return
	}
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	c, err := s.proactiveChat(ctx, a.ID, p, box.created)
	if err != nil || c == nil || c.ID != d.chat || len(c.Turns) != d.turns || !s.proactiveAllowed(a, p.Host) || ctx.Err() != nil {
		writeErr(w, 409, "主动消息已失效")
		return
	}
	if _, err := s.Kernel.Audit().Append(ctx, audit.Entry{Type: "chatlink.send", Actor: a.Name, ActorKind: string(a.Kind), Entry: a.Entry,
		RequestID: d.request, Host: p.Host, Message: "准备投递助手主动消息", Detail: map[string]any{
			"container": p.Container, "profile": p.Profile, "chat": c.ID, "token": token.ID, "owner": token.UserName, "ip": s.clientIP(r),
		}}); err != nil {
		writeErr(w, 500, "写审计失败，没有发出")
		return
	}
	now := time.Now().UTC()
	if !now.Before(until) || ctx.Err() != nil {
		writeErr(w, 409, "主动消息已失效")
		return
	}
	c.Turns = append(c.Turns, chatTurn{At: now, Auto: true, Proactive: true, Via: a.Name,
		Replies: []chatReply{{Host: p.Host, Kind: p.Kind, Profile: p.Profile, Request: d.request, State: "ok", Text: d.text, End: &now}}})
	if err := s.chatSaveContext(ctx, a.ID, c); err != nil {
		writeErr(w, 500, "保存失败")
		return
	}
	s.Kernel.Publish(kernel.Event{Type: "system", Data: map[string]any{"chats": true}})
	writeJSON(w, 200, map[string]string{"chat": c.ID})
}

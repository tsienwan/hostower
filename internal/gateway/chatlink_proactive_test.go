package gateway

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

const proactivePath = "/chatlink/v1/proactive"

// 普通安装查询仍走模拟主机。只对主动消息的固定命令扮演模型并收集标准输入。
type proactiveSim struct {
	*executor.Sim
	containerID string
	created     time.Time
	inspects    atomic.Int32
	input       chan string
	result      string
}

func (m *proactiveSim) Exec(ctx context.Context, h inventory.Host, cmd string, out io.Writer) (int, error) {
	if strings.HasPrefix(cmd, inspectProactive) {
		m.inspects.Add(1)
		instance, _, _ := strings.Cut(strings.TrimPrefix(cmd, inspectProactive), " && ")
		_, err := io.WriteString(out, m.containerID+" /"+instance+" true "+instance+" hermes volume "+instance+"_data\n"+instance+"_data "+m.created.Format(time.RFC3339Nano)+" "+instance+" data\n")
		return 0, err
	}
	return m.Sim.Exec(ctx, h, cmd, out)
}

func (m *proactiveSim) ExecStdin(ctx context.Context, h inventory.Host, cmd string, stdin io.Reader, out io.Writer) (int, error) {
	if !strings.Contains(cmd, " /usr/bin/env -i ") {
		return m.Sim.ExecStdin(ctx, h, cmd, stdin, out)
	}
	b, err := io.ReadAll(stdin)
	if err != nil {
		return 1, err
	}
	m.input <- string(b)
	_, err = io.WriteString(out, m.result)
	return 0, err
}

func proactiveSetup(t *testing.T) (*Server, string, *proactiveSim, *agentChat) {
	t.Helper()
	s, tok := linkEditSetup(t)
	m := &proactiveSim{Sim: executor.NewSim(), input: make(chan string, 10), result: `{"topic":"chat","text":"上次说的展览，想好哪天去了吗？"}`}
	m.containerID, m.created = randomHex(32), time.Now().Add(-24*time.Hour)
	k, err := kernel.New(kernel.Config{DataDir: t.TempDir()}, s.DB, risk.New(), audit.Open(s.DB, nil), executor.Registry{"sim": m}, s.Kernel.Inventory())
	if err != nil {
		t.Fatal(err)
	}
	s.Kernel = k
	p := newsCard(t, s).peer()
	installAs(t, s, p.Host, "hermes-docker", p.Container)
	at := time.Now().Add(-time.Hour)
	c := &agentChat{V: 1, ID: "ch-" + randomHex(8), At: at, Peers: []chatPeer{p}, Turns: []chatTurn{{At: at, Text: "周末想去看展览", Replies: []chatReply{{Host: p.Host, Kind: p.Kind, Profile: p.Profile, State: "ok", Text: "你喜欢什么类型？"}}}}}
	if err := s.chatSave("u1", c); err != nil {
		t.Fatal(err)
	}
	return s, tok, m, c
}

func TestChatLinkProactive(t *testing.T) {
	s, tok, m, c := proactiveSetup(t)
	p := c.Peers[0]
	id := proactiveID(p, m.created)
	check := fields{"proactive_id": id, "topics": []string{"chat"}, "now": time.Now().In(time.FixedZone("UTC+8", 8*3600))}
	agents := func() string {
		return link(s, tok, "GET", "/chatlink/v1/agents?bots=1&proactive=1&host="+p.Host+"&profile="+p.Profile, nil).Body.String()
	}
	if strings.Contains(agents(), "proactive_id") || link(s, tok, "POST", proactivePath, check).Code != 409 || link(s, "", "POST", proactivePath, check).Code != 401 {
		t.Fatal("没有令牌或需要人工审批时不能主动发消息")
	}
	setTier(t, s, "aleph", kernel.TierAuto)
	if got := agents(); !strings.Contains(got, `"proactive_id":"`+id+`"`) || strings.Contains(got, p.Container) {
		t.Fatal("只有摘要可以离开助手名单", got)
	}
	h, _ := s.Kernel.Inventory().Host(p.Host)
	cmd := proactiveCommand(p, m.containerID)
	if level, why := s.Kernel.Assess(h, cmd, risk.L1); level != risk.L1 {
		t.Fatal("固定命令判级应为 L1", level, why)
	}
	for _, bad := range []fields{
		{"proactive_id": id, "topics": []string{"chat", "chat"}, "now": time.Now()},
		{"proactive_id": id, "topics": []string{"chat"}, "now": time.Now(), "text": "代发正文"},
		{"proactive_id": id, "topics": []string{"chat"}, "now": time.Now(), "history": []string{}},
		{"proactive_id": id, "topics": []string{"chat"}, "now": time.Now().Add(-time.Hour)},
		{"proactive_id": id, "topics": []string{"other"}, "now": time.Now()},
	} {
		if w := link(s, tok, "POST", proactivePath, bad); w.Code != 400 {
			t.Fatal(w.Code, w.Body)
		}
	}
	w := link(s, tok, "POST", proactivePath, check)
	var msg proactiveMessage
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &msg) != nil || len(msg.Proof) != 64 || msg.Topic != "chat" || msg.Text == "" || msg.Chat != c.ID {
		t.Fatalf("检查结果 %d %s", w.Code, w.Body)
	}
	draft, _ := s.proactive.Load(msg.Proof)
	q, err := s.Kernel.Get(draft.(*proactiveDraft).request)
	if err != nil || q.State != kernel.StateDone || q.Actor.Entry != "chatlink" || q.Actor.Kind != kernel.AI || q.Actor.CanApprove ||
		q.Level != risk.L1 || len(q.Approvals) != 1 || q.Approvals[0].By != kernel.PolicyApprover || q.Input == nil || q.Input.Kind != "upload" {
		t.Fatal("没有按策略放行普通命令", err)
	}
	command := q.Targets[0].Command
	if command != cmd || strings.Contains(cmd, c.Turns[0].Text) || strings.Contains(cmd, "hermes chat") || !strings.Contains(cmd, "HERMES_HOME=/opt/data/profiles/"+p.Profile+" ") {
		t.Fatal("实际执行的命令、目录或输入错误")
	}
	path, _ := s.Kernel.UploadPath(q.Input.Upload)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("执行后没有清理标准输入文件")
	}
	data := <-m.input
	if !strings.Contains(data, c.Turns[0].Text) || !strings.Contains(data, "+08:00") || strings.Contains(data, id) {
		t.Fatal("标准输入应只有本助手的上下文", data)
	}
	if got, err := s.chatLoad("u1", c.ID); err != nil || len(got.Turns) != 1 || auditCount(t, s, "chatlink.send") != 0 {
		t.Fatal("只做判断时不应出现任何会话消息")
	}
	other, _, _ := s.Auth.CreateChatToken("u1", "another", 30)
	send := fields{"proactive_id": id, "proof": msg.Proof, "until": time.Now().UTC().Add(9 * time.Second)}
	post := func(token string, body fields, want int) string {
		t.Helper()
		w := link(s, token, "POST", proactivePath+"/send", body)
		if w.Code != want {
			t.Fatalf("确认发送预期 %d，实际 %d %s", want, w.Code, w.Body)
		}
		return w.Body.String()
	}
	post(other, send, 409)
	post(tok, fields{"proactive_id": id, "proof": msg.Proof, "until": time.Now().Add(time.Minute)}, 409)
	post(tok, fields{"proactive_id": id, "proof": msg.Proof, "until": time.Now().Add(-time.Second)}, 409)
	post(tok, fields{"proactive_id": id, "proof": msg.Proof, "until": send["until"], "text": "另一个正文"}, 400)
	post(tok, fields{"proactive_id": id, "proof": msg.Proof, "until": send["until"], "chat": c.ID}, 400)
	post(tok, fields{"proactive_id": randomHex(32), "proof": msg.Proof, "until": send["until"]}, 409)
	if !strings.Contains(post(tok, send, 200), c.ID) {
		t.Fatal("未返回原单聊")
	}
	post(tok, send, 409)
	got, err := s.chatLoad("u1", c.ID)
	if err != nil || len(got.Turns) != 2 || !got.Turns[1].Proactive || !got.Turns[1].Auto || got.Turns[1].Text != "" || got.Turns[1].Replies[0].Text != msg.Text || got.brief().Last != msg.Text {
		t.Fatal("未正确写入主动消息")
	}
	if s := chatPrompt(got, p, "想好了", nil); !strings.Contains(s, "你："+msg.Text) || strings.Contains(s, "我：\n") {
		t.Fatal("接着聊时主动消息不能冒充用户", s)
	}
	record := linkAudit(t, s, "chatlink.send")
	var e audit.Entry
	if auditCount(t, s, "chatlink.send") != 1 || json.Unmarshal([]byte(record), &e) != nil ||
		e.Message != "准备投递助手主动消息" || e.Host != p.Host || e.Detail["container"] != p.Container || e.Detail["profile"] != p.Profile ||
		strings.Contains(record, msg.Proof) || strings.Contains(record, id) || strings.Contains(record, tok) || strings.Contains(record, msg.Text) {
		t.Fatal("投递前审计只标识目标和投递意图，不能记录凭证或正文")
	}
	if w = link(s, tok, "POST", proactivePath, check); w.Code != 200 || !strings.Contains(w.Body.String(), `"proof":""`) || len(m.input) != 0 {
		t.Fatal("主动消息未获回应不能再次检查", w.Code, w.Body)
	}
}

func TestChatLinkProactiveInstanceAndCard(t *testing.T) {
	s, tok, m, c := proactiveSetup(t)
	setTier(t, s, "aleph", kernel.TierAuto)
	p := c.Peers[0]
	id := proactiveID(p, m.created)
	link(s, tok, "GET", "/chatlink/v1/agents?bots=1&proactive=1&host="+p.Host+"&profile="+p.Profile, nil)
	// 同一主机上另一个同名助手的单聊更新，不能盖住目标实例或成为它的上下文。
	other := *c
	other.ID = "ch-" + randomHex(8)
	other.Peers = []chatPeer{p}
	other.Peers[0].Container = "different"
	other.Turns = []chatTurn{c.Turns[0]}
	other.Turns[0].At, other.Turns[0].Text = time.Now().Add(-30*time.Minute), "另一实例的上下文"
	if err := s.chatSave("u1", &other); err != nil {
		t.Fatal(err)
	}
	check := fields{"proactive_id": id, "topics": []string{"chat"}, "now": time.Now()}
	// 重复检查在访问主机之前就结束，不能抢走有效请求的额度。
	s.proactiveLimit = newLimiter(2, time.Hour)
	s.proactiveRunning.Store(id, struct{}{})
	before := m.inspects.Load()
	if w := link(s, tok, "POST", proactivePath, check); w.Code != 200 || !strings.Contains(w.Body.String(), `"proof":""`) || m.inspects.Load() != before {
		t.Fatal("并发检查触发了重复的主机查询")
	}
	s.proactiveRunning.Delete(id)
	// 卡片在提议后被替换，本次提议立即失效；后续检查仍可使用当前助手。
	for _, want := range []int{409, 200} {
		w := link(s, tok, "POST", proactivePath, check)
		var msg proactiveMessage
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &msg) != nil || msg.Chat != c.ID || msg.Proof == "" || len(m.input) != 1 {
			t.Fatal("未找到目标实例的单聊", w.Code, w.Body)
		}
		if data := <-m.input; strings.Contains(data, other.Turns[0].Text) || !strings.Contains(data, c.Turns[0].Text) {
			t.Fatal("上下文没有按实例隔离")
		}
		if want == 409 {
			card := newsCard(t, s)
			card.At = time.Now()
			if err := s.cardSave(*card); err != nil {
				t.Fatal(err)
			}
		}
		send := fields{"proactive_id": id, "proof": msg.Proof, "until": time.Now().Add(8 * time.Second)}
		if w = link(s, tok, "POST", proactivePath+"/send", send); w.Code != want {
			t.Fatal("未复核提议时的卡片或会话", w.Code, w.Body)
		}
	}
	if got, err := s.chatLoad("u1", other.ID); err != nil || len(got.Turns) != 1 {
		t.Fatal("不应写入其他实例的会话")
	}
}

func TestChatLinkProactiveQuiet(t *testing.T) {
	s, tok, m, c := proactiveSetup(t)
	setTier(t, s, "aleph", kernel.TierAuto)
	p := c.Peers[0]
	link(s, tok, "GET", "/chatlink/v1/agents?bots=1&proactive=1&host="+p.Host+"&profile="+p.Profile, nil)
	check := fields{"proactive_id": proactiveID(p, m.created), "topics": []string{"chat"}, "now": time.Now()}
	save := func(c *agentChat) {
		if err := s.chatSave("u1", c); err != nil {
			t.Fatal(err)
		}
	}
	for _, change := range []func(c *agentChat){
		func(c *agentChat) { c.Turns[0].At = time.Now().Add(-time.Minute) },
		func(c *agentChat) { c.Turns[0].At = time.Now().Add(-15 * 24 * time.Hour) },
		func(c *agentChat) { c.Turns[0].Auto = true },
		func(c *agentChat) { c.Turns[0].Proactive = true },
		func(c *agentChat) { c.Turns[0].Replies[0].State = "pending" },
		func(c *agentChat) { c.Turns[0].Replies[0].Profile = "other" },
		func(c *agentChat) {
			c.Turns = append(c.Turns, c.Turns[0])
			c.Turns[1].Text = "token=" + randomHex(16)
		},
		func(c *agentChat) {
			c.Turns = append(c.Turns, c.Turns[0])
			c.Turns[1].Replies = []chatReply{c.Turns[0].Replies[0]}
			c.Turns[1].Replies[0].Text = "  "
		},
		func(c *agentChat) { c.Peers = append(c.Peers, chatPeer{Host: p.Host, Kind: "codex"}) },
		func(c *agentChat) { c.Peers[0].Container = "different" },
	} {
		buf, _ := json.Marshal(c)
		var test agentChat
		json.Unmarshal(buf, &test)
		change(&test)
		save(&test)
		w := link(s, tok, "POST", proactivePath, check)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"proof":""`) || len(m.input) != 0 {
			t.Fatal("应静默跳过", w.Code, w.Body)
		}
	}
	save(c)
	m.result = `{"text":"","topic":""}`
	if w := link(s, tok, "POST", proactivePath, check); w.Code != 200 || !strings.Contains(w.Body.String(), `"proof":""`) || len(m.input) != 1 {
		t.Fatal("模型决定静默", w.Code, w.Body)
	}
	m.result = `{"text":"收到","topic":"recommend"}`
	if w := link(s, tok, "POST", proactivePath, check); w.Code != 502 {
		t.Fatal("未选择的话题也能发出", w.Code, w.Body)
	}
	m.result = `{"text":"收到","topic":"chat"}`
	w := link(s, tok, "POST", proactivePath, check)
	var got proactiveMessage
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Proof == "" {
		t.Fatal(w.Code, w.Body)
	}
	c.Turns = append(c.Turns, c.Turns[0])
	save(c)
	if w := link(s, tok, "POST", proactivePath+"/send", fields{"proactive_id": proactiveID(p, m.created), "proof": got.Proof, "until": time.Now().Add(8 * time.Second)}); w.Code != 409 {
		t.Fatal("确认期间有新的用户消息，应取消", w.Code, w.Body)
	}
	if got, err := s.chatLoad("u1", c.ID); err != nil || len(got.Turns) != 2 {
		t.Fatal("静默、失败和取消都不写会话")
	}
}

func TestChatLinkProactiveLeavesRoomForReply(t *testing.T) {
	s, tok, m, c := proactiveSetup(t)
	setTier(t, s, "aleph", kernel.TierAuto)
	p := c.Peers[0]
	id := proactiveID(p, m.created)
	link(s, tok, "GET", "/chatlink/v1/agents?bots=1&proactive=1&host="+p.Host+"&profile="+p.Profile, nil)
	check := fields{"proactive_id": id, "topics": []string{"chat"}, "now": time.Now()}
	for len(c.Turns) < maxChatTurns-1 {
		c.Turns = append(c.Turns, c.Turns[0])
	}
	if err := s.chatSave("u1", c); err != nil {
		t.Fatal(err)
	}
	if w := link(s, tok, "POST", proactivePath, check); w.Code != 200 || !strings.Contains(w.Body.String(), `"proof":""`) || len(m.input) != 0 {
		t.Fatal("只剩最后一轮时应静默，不调用模型", w.Code, w.Body)
	}

	c.Turns = c.Turns[:maxChatTurns-2]
	if err := s.chatSave("u1", c); err != nil {
		t.Fatal(err)
	}
	w := link(s, tok, "POST", proactivePath, check)
	var msg proactiveMessage
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &msg) != nil || msg.Proof == "" {
		t.Fatal("还剩两轮时可以主动发消息", w.Code, w.Body)
	}
	send := fields{"proactive_id": id, "proof": msg.Proof, "until": time.Now().Add(8 * time.Second)}
	if w = link(s, tok, "POST", proactivePath+"/send", send); w.Code != 200 {
		t.Fatal("未能发送主动消息", w.Code, w.Body)
	}
	if w = link(s, tok, "POST", "/chatlink/v1/chats", fields{"chat": c.ID, "text": "想好了"}); w.Code != 200 {
		t.Fatal("用户应能在原话题回复", w.Code, w.Body)
	}
	got, err := s.chatLoad("u1", c.ID)
	if err != nil || len(got.Turns) != maxChatTurns || !got.Turns[maxChatTurns-2].Proactive || got.Turns[maxChatTurns-1].Text != "想好了" {
		t.Fatal("最后两轮应分别是主动消息和用户回复", err)
	}
}

func TestChatLinkProactiveVolume(t *testing.T) {
	s, tok, m, c := proactiveSetup(t)
	setTier(t, s, "aleph", kernel.TierAuto)
	p := c.Peers[0]
	id := proactiveID(p, m.created)
	agents := func() string {
		return link(s, tok, "GET", "/chatlink/v1/agents?bots=1&proactive=1&host="+p.Host+"&profile="+p.Profile, nil).Body.String()
	}
	check := fields{"proactive_id": id, "topics": []string{"chat"}, "now": time.Now()}
	if !strings.Contains(agents(), id) || strings.Contains(link(s, tok, "GET", "/chatlink/v1/agents?bots=1", nil).Body.String(), "proactive_id") {
		t.Fatal("应仅在查询目标助手的能力时给出绑定标识")
	}
	// 重建容器但保留数据卷，仍可以按原授权推理。替换数据卷则在确认时作废。
	m.containerID = randomHex(32)
	w := link(s, tok, "POST", proactivePath, check)
	var msg proactiveMessage
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &msg) != nil || msg.Proof == "" || !strings.Contains(agents(), id) {
		t.Fatal("更新容器不应作废绑定", w.Code, w.Body)
	}
	m.created = time.Now().Add(-20 * time.Minute)
	if w = link(s, tok, "POST", proactivePath+"/send", fields{"proactive_id": id, "proof": msg.Proof, "until": time.Now().Add(8 * time.Second)}); w.Code != 409 {
		t.Fatal("更换数据卷后不能发旧消息", w.Code, w.Body)
	}
	if w = link(s, tok, "POST", proactivePath, check); w.Code != 409 || strings.Contains(agents(), id) {
		t.Fatal("重建数据卷后不能沿用旧授权")
	}
	check["proactive_id"] = proactiveID(p, m.created)
	if w = link(s, tok, "POST", proactivePath, check); w.Code != 200 || !strings.Contains(w.Body.String(), `"proof":""`) || len(m.input) != 1 {
		t.Fatal("不能把旧卷的聊天历史送进新卷", w.Code, w.Body)
	}
}

func TestProactiveHistory(t *testing.T) {
	p := chatPeer{Host: "web-1", Kind: "hermes", Container: "books", Profile: "reader"}
	c := agentChat{Peers: []chatPeer{p}}
	for i := 0; i < 10; i++ {
		c.Turns = append(c.Turns, chatTurn{At: time.Now(), Text: strings.Repeat("我", 510), Replies: []chatReply{{Host: p.Host, Kind: p.Kind, Profile: p.Profile, State: "ok", Text: "回答"}}})
	}
	lines := proactiveHistory(&c, time.UTC, time.Time{})
	if len(lines) != 8 || lines[0].Role != "user" || utf8.RuneCountInString(lines[0].Text) != 500 || lines[7].Role != "assistant" {
		t.Fatal("上下文过长或次序不对")
	}
	c.Turns[0].Proactive = true
	c.Turns[0].Replies[0].Text = "/srv/报告.pdf"
	if len(c.withFiles().Turns[0].Replies[0].Files) != 0 {
		t.Fatal("不应从主动消息取文件")
	}
}

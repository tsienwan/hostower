package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

const linkBotPath = "/chatlink/v1/bots/web-2/news-aa11bb"

// linkEditSetup：web-2 的 Hermes 里有一个建好的智能体，每一项都填过。
func linkEditSetup(t *testing.T) (*Server, string) {
	t.Helper()
	s, tok := linkSetup(t)
	err := s.cardSave(agentCard{V: 1, Host: "web-2", Kind: "hermes", Role: "general", Container: "hermes-docker", Profile: "news-aa11bb", Name: "早报", Duty: "看新闻", At: time.Now().Add(-time.Hour),
		botCard: botCard{Ready: true, Face: "bloom.pink", Persona: "只说重点", agentTune: agentTune{Provider: "deepseek", Model: "deepseek-v4-pro", Effort: "high"}}})
	if err != nil {
		t.Fatal(err)
	}
	return s, tok
}

// readCaps 读一次 web-2 上的 Hermes 能用哪些模型。
func readCaps(t *testing.T, s *Server) {
	t.Helper()
	w := httptest.NewRecorder()
	s.agentModelsRead(w, asOwner(httptest.NewRequest("POST", "/x", strings.NewReader(`{"peers":[{"host":"web-2","kind":"hermes","container":"hermes-docker"}]}`))))
	var got struct{ Requests []*kernel.Request }
	if json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Requests) != 1 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	chatApprove(t, s, got.Requests)
}

type fields = map[string]any

func linkEditCall(t *testing.T, s *Server, token, method string, body any) (int, linkBot, string) {
	t.Helper()
	w := link(s, token, method, linkBotPath, body)
	var out struct{ Bot linkBot }
	json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code == 200 && out.Bot.Edit == nil {
		t.Fatalf("建好了的要带 edit：%s", w.Body)
	}
	return w.Code, out.Bot, w.Body.String()
}

func newsCard(t *testing.T, s *Server) *agentCard {
	t.Helper()
	c, err := s.crewCard("web-2", "hermes", "news-aa11bb")
	if err != nil || c == nil {
		t.Fatal(err)
	}
	return c
}

// linkAudit 是最近一条这种类型的审计。
func linkAudit(t *testing.T, s *Server, typ string) string {
	t.Helper()
	list, err := s.Kernel.Audit().List(context.Background(), 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range list {
		if strings.Contains(string(r.Body), `"type":"`+typ+`"`) {
			return string(r.Body)
		}
	}
	return ""
}

func setTier(t *testing.T, s *Server, agent string, tier kernel.Tier) {
	t.Helper()
	owner := testOwner
	owner.MaxLevel = risk.L3
	if err := s.Kernel.SetAgentTiers(context.Background(), owner, []kernel.AgentTierChange{{Agent: agent, Tier: tier}}); err != nil {
		t.Fatal(err)
	}
}

// 接进来的应用改一个智能体：没设档位就等人批准，批准之前什么都不变；没批准的不留痕迹；做完了才换。
func TestChatLinkEditBot(t *testing.T) {
	s, tok := linkEditSetup(t)
	other, _, err := s.Auth.CreateChatToken("u1", "other", 30)
	if err != nil {
		t.Fatal(err)
	}
	if w := link(s, tok, "GET", "/chatlink/v1/agents", nil); !strings.Contains(w.Body.String(), `"editBots":true`) {
		t.Fatalf("要告诉对方能改：%s", w.Body)
	}
	_, b, out := linkEditCall(t, s, tok, "GET", nil)
	want := `"edit":{"duty":"看新闻","persona":"只说重点","provider":"deepseek","model":"deepseek-v4-pro","effort":"high","fallback":{"mode":"follow","list":[]},"hermes":null,"maxFallback":3}`
	if b.State != "ready" || !strings.Contains(out, want) || strings.Contains(out, "hermes-docker") {
		t.Fatalf("现在的内容：%s", out)
	}
	readCaps(t, s)
	if _, _, out := linkEditCall(t, s, tok, "GET", nil); !strings.Contains(out, `"hermes":{"provider":"openai-codex","model":"gpt-6.2-sol","fallback":[{"provider":"deepseek","model":"deepseek-flash"}]}`) {
		t.Fatalf("Hermes 自己用的：%s", out)
	}
	n := len(s.Kernel.List(100))
	for _, bad := range []fields{{"name": " "}, {"face": "<b>"}, {"duty": strings.Repeat("长", crewMaxDuty+1)}, {"tune": fields{"provider": "deepseek", "model": "nope"}}, {"tune": fields{"provider": "deepseek", "model": "deepseek-v4-pro", "effort": "xhigh"}},
		{"container": "evil"}, {"host": "web-1"}, {"profile": "default"}, {"main": true}, {"role": "review"}, {"notes": "x"}, {"dir": "/srv"}, {"ready": false}, {"job": fields{}}} {
		if code, _, out := linkEditCall(t, s, tok, "PUT", bad); code != 400 {
			t.Errorf("%v 应该 400：%d %s", bad, code, out)
		}
	}

	// 什么都没变：不提交，也不写审计。
	for _, same := range []fields{{}, {"name": " 早报 "}, {"duty": "看新闻", "persona": "只说重点", "face": "bloom.pink"}, {"tune": fields{"provider": "deepseek", "model": "deepseek-v4-pro", "effort": "high"}, "fallback": fields{"mode": "follow"}}} {
		if code, _, out := linkEditCall(t, s, tok, "PUT", same); code != 200 || len(s.Kernel.List(100)) != n || auditCount(t, s, "agents.bot") != 0 {
			t.Errorf("%v 没变，不该提交：%d %s", same, code, out)
		}
	}

	// 等批准：卡片、名单、别的助手看到的都还是原来的；谁都不能再改；别的令牌只看得到状态。
	code, b, out := linkEditCall(t, s, tok, "PUT", fields{"name": "晚报", "duty": "看晚上的新闻"})
	if code != 200 || b.Name != "早报" || b.Edit.Duty != "看新闻" || b.Edit.Job == nil || b.Edit.Job.State != "pending" || b.Edit.Job.Wait == nil || b.Edit.Job.Wait.Level != "L1" {
		t.Fatalf("等批准：%d %s", code, out)
	}
	q, err := s.Kernel.Get(b.Edit.Job.Wait.ID)
	if err != nil {
		t.Fatal(err)
	}
	if q.Actor.Kind != kernel.AI || q.Actor.Entry != "chatlink" || q.Actor.Name != "aleph" || q.Actor.CanApprove || q.Snippet != "agent-bot:update" || q.Intent != "修改智能体 早报，改了：名字（晚报） · 介绍" {
		t.Fatalf("请求不对：%+v %s", q.Actor, q.Intent)
	}
	next := *newsCard(t, s)
	next.Name, next.Duty = "晚报", "看晚上的新闻"
	if cmd, _ := s.botRender("update", &next, false); q.Targets[0].Command != cmd || !strings.Contains(cmd, "只说重点") {
		t.Fatalf("和网页上改的应该是同一条命令：%s", q.Targets[0].Command)
	}
	if w := link(s, tok, "GET", "/chatlink/v1/agents?bots=1", nil); !strings.Contains(w.Body.String(), "早报") || strings.Contains(w.Body.String(), "晚") {
		t.Fatalf("没批准之前名单不变：%s", w.Body)
	}
	if note := s.teamNote(chatPeer{Host: "web-2", Kind: "hermes", Container: "hermes-docker"}, "Hermes", "x", nil); !strings.Contains(note, "早报") || strings.Contains(note, "晚") {
		t.Fatalf("没批准的介绍不能给别的助手看：%s", note)
	}
	if code, _, _ := linkEditCall(t, s, tok, "PUT", fields{"face": "cat.sky"}); code != 409 {
		t.Fatalf("上一次还没做完：%d", code)
	}
	if code, _ := botWeb(t, s, s.botUpdate, "PUT", "/web-2/news-aa11bb", `{"name":"早报","face":"cat.sky"}`, true); code != 409 {
		t.Fatalf("网页上这时也不能改：%d", code)
	}
	if _, _, out := linkEditCall(t, s, other, "GET", nil); !strings.Contains(out, `"job":{"state":"pending"}`) {
		t.Fatalf("别的令牌只看得到状态：%s", out)
	}

	// 没批准：卡片上还是原来的，下一次改别的也不会把它带上。
	denyIt(t, s, q.ID)
	if _, b, out := linkEditCall(t, s, tok, "GET", nil); b.Name != "早报" || b.Edit.Duty != "看新闻" || b.Edit.Job.State != "denied" || b.Edit.Job.Wait != nil {
		t.Fatalf("没批准：%s", out)
	}
	n = len(s.Kernel.List(100))
	if code, _, _ := linkEditCall(t, s, tok, "PUT", fields{}); code != 200 || len(s.Kernel.List(100)) != n {
		t.Fatalf("没批准的什么都没动过，不用重做：%d", code)
	}

	// 一项一项地改：别的都不动。只换头像也要提交、等批准。
	card := *newsCard(t, s)
	for _, x := range []struct {
		body fields
		note string
		set  func(*agentCard)
	}{
		{fields{"face": "cat.sky"}, "，改了：头像", func(c *agentCard) { c.Face = "cat.sky" }},
		{fields{"name": "晚报"}, "，改了：名字（晚报）", func(c *agentCard) { c.Name = "晚报" }},
		{fields{"duty": ""}, "，改了：介绍", func(c *agentCard) { c.Duty = "" }},
		{fields{"persona": "慢慢说\r\n说清楚"}, "，改了：设定", func(c *agentCard) { c.Persona = "慢慢说\n说清楚" }},
		{fields{"tune": fields{"provider": "deepseek", "model": "deepseek-v4-pro", "effort": "low"}}, "，改了：思考强度（low）", func(c *agentCard) { c.Effort = "low" }},
		{fields{"tune": fields{"provider": "openai-codex", "model": "gpt-6-luna"}}, "，改了：模型（gpt-6-luna） · 思考强度（跟着 Hermes）", func(c *agentCard) { c.agentTune = agentTune{Provider: "openai-codex", Model: "gpt-6-luna"} }},
		{fields{"tune": fields{}}, "，改了：模型（跟着 Hermes）", func(c *agentCard) { c.agentTune = agentTune{} }},
		{fields{"fallback": fields{"mode": "off"}}, "，备用模型：不用备用", func(c *agentCard) { c.Fallback = &botFallback{Mode: "off"} }},
	} {
		code, b, out := linkEditCall(t, s, tok, "PUT", x.body)
		if code != 200 || b.Edit.Job == nil || b.Edit.Job.Wait == nil {
			t.Fatalf("%v：%d %s", x.body, code, out)
		}
		if q, _ := s.Kernel.Get(b.Edit.Job.Wait.ID); q.Intent != "修改智能体 "+card.Name+x.note || q.Level != risk.L1 {
			t.Errorf("%v：%s", x.body, q.Intent)
		}
		if a := linkAudit(t, s, "agents.bot"); !strings.Contains(a, "从接入的应用修改智能体 "+card.Name+"（web-2 上的 hermes-docker）"+x.note) {
			t.Errorf("%v 的审计：%s", x.body, a)
		}
		if now := newsCard(t, s); now.Face != card.Face || now.Name != card.Name {
			t.Errorf("%v 还没批准就变了", x.body)
		}
		approveIt(t, s, b.Edit.Job.Wait.ID)
		x.set(&card)
		now := *newsCard(t, s)
		if now.Job != nil || !now.At.After(card.At) || now.By != "owner" {
			t.Errorf("%v 做完以后：%+v", x.body, now)
		}
		card.At, card.By, card.Job = now.At, now.By, nil
		if x.body["fallback"] != nil { // 只有这一项要记下写进去的时间
			card.Wrote = now.Wrote
		}
		if !reflect.DeepEqual(now, card) {
			t.Errorf("%v 动了别的：\n%+v\n%+v", x.body, now, card)
		}
	}
	if _, _, out := linkEditCall(t, s, other, "GET", nil); strings.Contains(out, `"job"`) || !strings.Contains(out, `"fallback":{"mode":"off","list":[]}`) {
		t.Fatalf("做成了就没有 job：%s", out)
	}
}

// 备用模型：三种都能改，核对和网页上的一样；请求说明和审计写明改成了什么。
func TestChatLinkEditFallback(t *testing.T) {
	s, tok := linkEditSetup(t)
	flash, qwen := modelRef{"deepseek", "deepseek-flash"}, modelRef{"custom", "qwen3-coder:30b"}
	own := func(list ...modelRef) fields {
		return fields{"fallback": fields{"mode": "own", "list": append([]modelRef{}, list...)}}
	}
	refuse := func(body fields, why string) {
		t.Helper()
		n := len(s.Kernel.List(100))
		if code, _, out := linkEditCall(t, s, tok, "PUT", body); code != 400 || !strings.Contains(out, why) || len(s.Kernel.List(100)) != n {
			t.Errorf("%v 应该说“%s”：%d %s", body, why, code, out)
		}
	}
	refuse(own(flash), "先读取一次") // 还没读到过清单
	readCaps(t, s)
	refuse(own(), "还没选备用模型")
	refuse(own(modelRef{"deepseek", "nope"}), "现在用不了 nope")
	refuse(own(flash, flash), "重复了")
	refuse(own(modelRef{"deepseek", "deepseek-v4-pro"}), "已经是默认模型")
	refuse(own(modelRef{"nous", "openai/gpt-5.5"}), "登录过期了")
	refuse(own(flash, qwen, modelRef{"openai-codex", "gpt-6-luna"}, modelRef{"openai-codex", "gpt-6.3-astra"}), "最多 3 个")
	refuse(fields{"fallback": fields{"mode": "else"}}, "选项不对")
	refuse(fields{"fallback": fields{"mode": "own", "list": []fields{{"provider": "custom", "model": "qwen3-coder:30b", "base_url": "https://llm.example.com/v1"}}}}, "请求格式错误")

	setTier(t, s, "aleph", kernel.TierAuto)
	for _, x := range []struct {
		body       fields
		note, edit string
	}{
		{own(qwen, flash), "qwen3-coder:30b (custom) → deepseek-flash (deepseek)", `{"mode":"own","list":[{"provider":"custom","model":"qwen3-coder:30b"},{"provider":"deepseek","model":"deepseek-flash"}]}`},
		{fields{"fallback": fields{"mode": "off", "list": []modelRef{flash}}}, "不用备用", `{"mode":"off","list":[]}`},
		{fields{"fallback": fields{"mode": "follow"}}, "跟着 Hermes", `{"mode":"follow","list":[]}`},
		{own(flash), "deepseek-flash (deepseek)", `{"mode":"own","list":[{"provider":"deepseek","model":"deepseek-flash"}]}`},
	} {
		if code, _, out := linkEditCall(t, s, tok, "PUT", x.body); code != 200 {
			t.Fatalf("%v：%d %s", x.body, code, out)
		}
		for i := 0; newsCard(t, s).Job != nil && i < 200; i++ {
			time.Sleep(10 * time.Millisecond)
		}
		if q := s.Kernel.List(1)[0]; q.Intent != "修改智能体 早报，备用模型："+x.note {
			t.Errorf("请求说明：%s", q.Intent)
		}
		if a := linkAudit(t, s, "agents.bot"); !strings.Contains(a, "备用模型："+x.note) || !strings.Contains(a, `"changed":["fallback"]`) {
			t.Errorf("审计：%s", a)
		}
		if _, _, out := linkEditCall(t, s, tok, "GET", nil); !strings.Contains(out, `"fallback":`+x.edit) || strings.Contains(out, `"job"`) {
			t.Errorf("改完：%s", out)
		}
	}
	// 选的就是现在这几个：不提交。
	n := len(s.Kernel.List(100))
	if code, _, _ := linkEditCall(t, s, tok, "PUT", own(flash)); code != 200 || len(s.Kernel.List(100)) != n {
		t.Fatalf("备用模型没变，不该提交：%d", code)
	}

	// 显示哪几个和网页上（Fallback.tsx 的 botFallback）一致：以读到的为准，还没写进去、写进去以前读的才按卡片上的。
	c := newsCard(t, s)
	wrote := c.Wrote
	if wrote.IsZero() {
		t.Fatal("写进去的时间没记下")
	}
	chain := func(list ...capRef) *capChain { return newChain(list) }
	inOwn, late := &botFallback{Mode: "own", List: []modelRef{flash}}, chain(capRef{modelRef: qwen})
	late.Late = true
	for _, x := range []struct {
		f      *botFallback
		now    *capChain
		at     time.Duration // 比上次写进去晚多久读的
		job    *botJob
		want   string
		behind bool
	}{
		{nil, nil, time.Minute, nil, "跟着 Hermes", false},
		{nil, chain(capRef{modelRef: flash}), time.Minute, nil, "跟着 Hermes", false},
		{nil, chain(capRef{modelRef: qwen}), time.Minute, nil, "qwen3-coder:30b (custom)", false},
		{nil, chain(), time.Minute, nil, "跟着 Hermes", true},
		{nil, late, time.Minute, nil, "跟着 Hermes", true},
		{inOwn, chain(capRef{modelRef: qwen}), time.Minute, nil, "qwen3-coder:30b (custom)", false},
		{inOwn, chain(capRef{modelRef: qwen}), -time.Minute, nil, "deepseek-flash (deepseek)", false},
		{inOwn, chain(capRef{modelRef: qwen}), time.Minute, &botJob{Op: "update", State: "failed", Backup: true}, "deepseek-flash (deepseek)", false},
		{inOwn, chain(capRef{modelRef: qwen}), time.Minute, &botJob{Op: "update", State: "pending", Want: &botWant{Backup: true}}, "qwen3-coder:30b (custom)", false},
		{inOwn, chain(), time.Minute, nil, "不用备用", false},
	} {
		c.Fallback, c.Job = x.f, x.job
		row := capsRow{caps: &agentCaps{Fallback: chain(capRef{modelRef: flash}), Bots: map[string]*capChain{}}, at: wrote.Add(x.at)}
		if x.now != nil {
			row.caps.Bots[c.Profile] = x.now
		}
		if f, behind := c.fallbackShown(row); f.text() != x.want || behind != x.behind {
			t.Errorf("%v %+v：%s %v", x.f, x.now, f.text(), behind)
		}
	}

	// 没带备用模型就不写它：用命令另外设过的看得到，改别的时候不会把它换掉，也不会写回卡片上记着的。
	readBots(t, s, `{"news-aa11bb":{"list":[{"provider":"custom","model":"qwen3-coder:30b"}]}}`)
	if _, _, out := linkEditCall(t, s, tok, "GET", nil); !strings.Contains(out, `"fallback":{"mode":"own","list":[{"provider":"custom","model":"qwen3-coder:30b"}]}`) {
		t.Fatalf("要看得到用命令设的：%s", out)
	}
	edit := func(body fields, note, mode string) {
		t.Helper()
		if code, _, out := linkEditCall(t, s, tok, "PUT", body); code != 200 {
			t.Fatalf("%d %s", code, out)
		}
		if q := s.Kernel.List(1)[0]; q.Intent != "修改智能体 早报"+note || !strings.Contains(q.Targets[0].Command, `\"mode\":\"`+mode+`\"`) || strings.Contains(q.Targets[0].Command, "qwen3-coder:30b") || strings.Contains(q.Targets[0].Command, "deepseek-flash") {
			t.Fatalf("%s %s", q.Intent, q.Targets[0].Command)
		}
		for i := 0; newsCard(t, s).Job != nil && i < 200; i++ {
			time.Sleep(10 * time.Millisecond)
		}
	}
	edit(fields{"duty": "新的介绍"}, "，改了：介绍", "keep")
	if c := newsCard(t, s); !c.Wrote.Equal(wrote) {
		t.Fatalf("这次没写备用模型：%v %v", c.Wrote, wrote)
	}
	// 说好跟着 Hermes、它那里还是以前的那几个：改别的时候一起补上，和网页上一样。
	c = newsCard(t, s)
	c.Fallback = nil
	if err := s.cardSave(*c); err != nil {
		t.Fatal(err)
	}
	readBots(t, s, `{"news-aa11bb":{"list":[{"provider":"custom","model":"qwen3-coder:30b"}],"late":true}}`)
	n = len(s.Kernel.List(100))
	if code, _, _ := linkEditCall(t, s, tok, "PUT", fields{}); code != 200 || len(s.Kernel.List(100)) != n {
		t.Fatalf("什么都没改，不该提交：%d", code)
	}
	edit(fields{"duty": "再改一次"}, "，改了：介绍，备用模型：跟着 Hermes", "follow")
	if c := newsCard(t, s); c.Fallback.text() != "跟着 Hermes" || !c.Wrote.After(wrote) {
		t.Fatalf("%+v", c)
	}

	// 要写备用模型却做到一半的：再存一次，不管这次带了什么都接着写；没批准的不用。
	setTier(t, s, "aleph", "")
	_, b, _ := linkEditCall(t, s, tok, "PUT", fields{"fallback": fields{"mode": "off"}})
	denyIt(t, s, b.Edit.Job.Wait.ID)
	if c := newsCard(t, s); c.Fallback.Mode != "follow" || c.Job.Backup {
		t.Fatalf("没批准的什么都没动：%+v %+v", c.Fallback, c.Job)
	}
	_, b, _ = linkEditCall(t, s, tok, "PUT", fields{"fallback": fields{"mode": "off"}})
	failIt(t, s, b.Edit.Job.Wait.ID, "", "")
	if c := newsCard(t, s); c.Fallback.Mode != "off" || !c.Job.Backup {
		t.Fatalf("可能做到一半，要记着接着写：%+v %+v", c.Fallback, c.Job)
	}
	_, b, _ = linkEditCall(t, s, tok, "PUT", fields{"duty": "改介绍"})
	if q, _ := s.Kernel.Get(b.Edit.Job.Wait.ID); q.Intent != "修改智能体 早报，改了：介绍 · 上次没做成的改动，备用模型：不用备用" || !strings.Contains(q.Targets[0].Command, `\"mode\":\"off\"`) {
		t.Fatalf("%s %s", q.Intent, q.Targets[0].Command)
	}
	denyIt(t, s, b.Edit.Job.Wait.ID) // 这次没批准：上次没写成的还记着
	if c := newsCard(t, s); !c.Job.Backup || !c.behind() || c.Duty != "再改一次" {
		t.Fatalf("%+v", c.Job)
	}
	_, b, _ = linkEditCall(t, s, tok, "PUT", fields{})
	approveIt(t, s, b.Edit.Job.Wait.ID)
	if c := newsCard(t, s); c.Job != nil || c.Fallback.Mode != "off" {
		t.Fatalf("%+v %+v", c.Fallback, c.Job)
	}
}

// readBots 当成刚读过一次清单，它的智能体现在各自的备用模型是 bots。
func readBots(t *testing.T, s *Server, bots string) {
	t.Helper()
	if _, err := s.DB.Exec(`UPDATE agent_models SET at = ?, body = json_set(body, '$.bots', json(?)) WHERE host = 'web-2'`, time.Now().Add(time.Minute).UnixMilli(), bots); err != nil {
		t.Fatal(err)
	}
}

// 名字特殊、面板上改不了的只说有几个，它自己的和 Hermes 的分开说；没有就不带。只给看：修改时带上一律不收。
func TestChatLinkEditOdd(t *testing.T) {
	s, tok := linkEditSetup(t)
	readCaps(t, s)
	if _, _, out := linkEditCall(t, s, tok, "GET", nil); strings.Contains(strings.ToLower(out), "odd") {
		t.Fatalf("没有就不带：%s", out)
	}
	const flash = `{"provider":"deepseek","model":"deepseek-flash"}`
	readBots(t, s, `{"news-aa11bb":{"list":[`+flash+`],"odd":2},"else-cc22dd":{"list":[],"odd":7}}`)
	if _, err := s.DB.Exec(`UPDATE agent_models SET body = json_set(body, '$.fallback.odd', 1) WHERE host = 'web-2'`); err != nil {
		t.Fatal(err)
	}
	_, _, out := linkEditCall(t, s, tok, "GET", nil)
	for _, want := range []string{`"fallback":{"mode":"own","list":[` + flash + `],"odd":2}`, `"fallback":[` + flash + `],"fallbackOdd":1}`} {
		if !strings.Contains(out, want) {
			t.Errorf("少了 %s：%s", want, out)
		}
	}
	n := len(s.Kernel.List(100))
	for body, code := range map[string]int{
		`{"fallback":{"mode":"own","list":[` + flash + `],"odd":2}}`: 400, `{"fallback":{"mode":"follow","odd":0}}`: 400,
		`{"fallback":{"mode":"own","list":[` + flash + `]}}`: 200, // 就是现在这几个，不用提交
	} {
		if got, _, out := linkEditCall(t, s, tok, "PUT", json.RawMessage(body)); got != code || len(s.Kernel.List(100)) != n {
			t.Errorf("%s 应该是 %d：%d %s", body, code, got, out)
		}
	}
	// 全是名字特殊的：不是“不用备用”。
	readBots(t, s, `{"news-aa11bb":{"list":[],"odd":1}}`)
	if _, _, out := linkEditCall(t, s, tok, "GET", nil); !strings.Contains(out, `"fallback":{"mode":"own","list":[],"odd":1}`) {
		t.Errorf("只有名字特殊的：%s", out)
	}
}

// 修改没写成，接着又没删掉（批准了、命令失败）：没写成的还是没写成，从应用里原样再存一次也要做。
func TestChatLinkEditAfterDelete(t *testing.T) {
	s, tok := linkEditSetup(t)
	readCaps(t, s)
	_, b, out := linkEditCall(t, s, tok, "PUT", fields{"persona": "换一份"})
	if b.Edit.Job == nil || b.Edit.Job.Wait == nil {
		t.Fatal(out)
	}
	failIt(t, s, b.Edit.Job.Wait.ID, "hostower: 写入设定失败", "")
	for range 2 { // 删两次都没删掉也一样
		_, gone := botWeb(t, s, s.botDelete, "DELETE", "/web-2/news-aa11bb", "", true)
		failIt(t, s, botRequest(t, s, gone).ID, "hostower: 没有删掉", "")
	}
	if c := newsCard(t, s); c.Persona != "换一份" || c.Job == nil || c.Job.Op != "delete" || c.Job.State != "failed" {
		t.Fatalf("%q %+v", c.Persona, c.Job)
	}
	if _, b, out = linkEditCall(t, s, tok, "PUT", fields{"persona": "换一份"}); b.Edit.Job == nil || b.Edit.Job.Wait == nil {
		t.Fatalf("该提交的没提交：%s", out)
	}
	approveIt(t, s, b.Edit.Job.Wait.ID)
	if c := newsCard(t, s); c.Job != nil || c.Persona != "换一份" {
		t.Errorf("%q %+v", c.Persona, c.Job)
	}
	// 本来好好的、只是没删掉：没什么要做的就不提交。
	_, gone := botWeb(t, s, s.botDelete, "DELETE", "/web-2/news-aa11bb", "", true)
	failIt(t, s, botRequest(t, s, gone).ID, "hostower: 没有删掉", "")
	n := len(s.Kernel.List(100))
	if code, _, out := linkEditCall(t, s, tok, "PUT", fields{"persona": "换一份"}); code != 200 || len(s.Kernel.List(100)) != n {
		t.Errorf("不该提交：%d %s", code, out)
	}
}

// failIt 把一个等批准的请求换成批准过、做到一半失败的。output 是它的输出，why 是连不上主机这类没有输出的原因。
func failIt(t *testing.T, s *Server, id, output, why string) {
	t.Helper()
	q, err := s.Kernel.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	q.State, q.FinishedAt = kernel.StateFailed, &now
	q.Targets[0].State, q.Targets[0].StartedAt, q.Targets[0].Output, q.Targets[0].Error = "failed", &now, output, why
	b, _ := json.Marshal(q)
	if _, err := s.DB.Exec(`UPDATE requests SET state = 'failed', body = ? WHERE id = ?`, string(b), id); err != nil {
		t.Fatal(err)
	}
	restart(t, s, 0)
}

// restart 相当于重启面板。ttl 是请求等批准的最长时间，0 是默认的。
func restart(t *testing.T, s *Server, ttl time.Duration) {
	t.Helper()
	k, err := kernel.New(kernel.Config{DataDir: t.TempDir(), PendingTTL: ttl}, s.DB, risk.New(), audit.Open(s.DB, nil), executor.Registry{"sim": executor.NewSim()}, s.Kernel.Inventory())
	if err != nil {
		t.Fatal(err)
	}
	s.Kernel = k
}

// 做到一半失败的：看得到原因（不带网址），原样再存一次就接着做；网页上改的失败了，别的令牌只看得到状态。
func TestChatLinkEditFailed(t *testing.T) {
	s, tok := linkEditSetup(t)
	_, b, _ := linkEditCall(t, s, tok, "PUT", fields{"name": "晚报"})
	failIt(t, s, b.Edit.Job.Wait.ID, "POST https://llm.example.com/v1?api_key=sk-secret 不通\nhostower: 写入模型设置失败\n", "")
	c := newsCard(t, s)
	if c.Name != "晚报" || c.Job.State != "failed" || c.Job.Want != nil {
		t.Fatalf("可能做到一半，写上要改成的：%+v %+v", c, c.Job)
	}
	// 新建没建成的也一样。
	w := link(s, tok, "POST", "/chatlink/v1/bots", fields{"host": "web-2", "name": "自己建的", "face": "ball.teal"})
	var made struct{ Bot linkBot }
	json.Unmarshal(w.Body.Bytes(), &made)
	failIt(t, s, made.Bot.Wait.ID, "", "dial tcp 192.0.2.11:22: i/o timeout")
	if w = link(s, tok, "GET", "/chatlink/v1/bots/web-2/"+made.Bot.Profile, nil); !strings.Contains(w.Body.String(), `"error":"dial tcp …: i/o timeout"`) {
		t.Errorf("原因里不能有主机的地址：%s", w.Body)
	}
	for why, want := range map[string]string{
		c.Job.Error: "写入模型设置失败：POST … 不通",
		"Hermes 没有建成智能体：Error: no space left":                                                 "Hermes 没有建成智能体：Error: no space left",
		"改不了智能体的 .env":                                                                        "改不了智能体的 .env",
		"dial tcp: lookup web-1.example.com on [2001:db8::53]:53: no such host":               "dial tcp: lookup … on …: no such host",
		"x：HTTPConnectionPool(host='llm.internal', port=80): timed out":                       "x：HTTPConnectionPool(…, port=80): timed out",
		`x：{"provider": "custom", "base_url": "http://192.0.2.9:11434/v1", "api_key": "abc"}`: `x：{"provider": "custom", "base_url": "…", …}`,
		"x：invalid key sk-abcdefghijkl":                                                       "x：invalid key …",
		"写入备用模型失败：Hermes Agent 的 config.yaml 打不开，什么都没改：先把它修好，再存一次":                            "写入备用模型失败：Hermes Agent 的 config.yaml 打不开，什么都没改：先把它修好，再存一次",
		"x：config.yaml.example.com、llm.config.yaml:80":                                        "x：…、…",
		`x：{"provider": "custom", "api_key": "被截断的`:                                           `x：{"provider": "custom", …`,
	} {
		c.Job.Error = why
		if err := s.cardSave(*c); err != nil {
			t.Fatal(err)
		}
		if _, b, _ := linkEditCall(t, s, tok, "GET", nil); b.Edit.Job.State != "failed" || b.Edit.Job.Error != want {
			t.Errorf("原因里不能有地址和 Key：%q → %q", why, b.Edit.Job.Error)
		}
	}
	c.Job.Request = "web"
	if err := s.cardSave(*c); err != nil {
		t.Fatal(err)
	}
	if _, _, out := linkEditCall(t, s, tok, "GET", nil); !strings.Contains(out, `"job":{"state":"failed"}`) {
		t.Fatalf("不是它发起的只给状态：%s", out)
	}
	code, b, out := linkEditCall(t, s, tok, "PUT", fields{})
	if code != 200 || b.Edit.Job.Wait == nil {
		t.Fatalf("原样再存一次要接着做：%d %s", code, out)
	}
	if q, _ := s.Kernel.Get(b.Edit.Job.Wait.ID); q.Intent != "修改智能体 晚报，改了：上次没做成的改动" {
		t.Fatalf("%s", q.Intent)
	}
	denyIt(t, s, b.Edit.Job.Wait.ID) // 这次没批准，要接着做的还在
	if code, b, out = linkEditCall(t, s, tok, "PUT", fields{"name": "晚报"}); code != 200 || b.Edit.Job.Wait == nil {
		t.Fatalf("还要接着做：%d %s", code, out)
	}
	approveIt(t, s, b.Edit.Job.Wait.ID)
	if c = newsCard(t, s); c.Name != "晚报" || c.Job != nil {
		t.Fatalf("%+v", c)
	}
}

// 没批准就过期、面板重启的，名字和介绍都还是原来的。重启时只带回最近 300 个请求，更早的找不到了，也不能当成批准过。
func TestChatLinkEditLost(t *testing.T) {
	for name, x := range map[string]struct {
		ttl   time.Duration
		end   func(*Server, string)
		state string
	}{
		"过期": {time.Millisecond, func(s *Server, id string) {
			q, _ := s.Kernel.Get(id)
			time.Sleep(5 * time.Millisecond)
			if _, err := s.Kernel.Approve(context.Background(), id, testOwner, kernel.Proof{Digest: q.Digest, Reauthed: true}); err == nil {
				t.Error("过期了不能再批准")
			}
		}, "denied"},
		"重启": {0, func(s *Server, _ string) { restart(t, s, 0) }, "denied"},
		"找不到了": {0, func(s *Server, _ string) {
			for i := range 300 {
				if _, err := s.DB.Exec(`INSERT INTO requests (id, created_at, state, body) VALUES (?, ?, 'done', '{"state":"done"}')`, "rq_"+strconv.Itoa(i), time.Now().Add(time.Minute).UTC().Format(time.RFC3339Nano)); err != nil {
					t.Fatal(err)
				}
			}
			restart(t, s, 0)
		}, "failed"},
	} {
		s, tok := linkEditSetup(t)
		restart(t, s, x.ttl)
		_, b, _ := linkEditCall(t, s, tok, "PUT", fields{"name": "晚报", "duty": "看晚上的新闻"})
		x.end(s, b.Edit.Job.Wait.ID)
		if c := newsCard(t, s); c.Name != "早报" || c.Duty != "看新闻" || c.Job == nil || c.Job.State != x.state {
			t.Errorf("%s：没批准的不能写到卡片上：%s %s %+v", name, c.Name, c.Duty, c.Job)
			continue
		}
		n := auditCount(t, s, "agents.bot")
		code, _, out := linkEditCall(t, s, tok, "PUT", fields{})
		if again := auditCount(t, s, "agents.bot") - n; code != 200 || again != map[string]int{"denied": 0, "failed": 1}[x.state] {
			t.Errorf("%s：说不准做过没有的，再存一次要写回去；没动过的不用：%d %s", name, code, out)
		}
	}
}

// 填什么都只是一段文字：引号、换行、$() 不会变成命令，写进 SOUL.md 的和卡片上的一字不差；控制字符和看不见的字符去掉，
// 批准的人看到的就是要写进去的。
func TestChatLinkEditText(t *testing.T) {
	s, tok := linkEditSetup(t)
	for in, want := range map[string]string{"晚\x1b[31m报": "晚[31m报", "晚\u202e报\u200b": "晚报", " \u3164晚报\ufeff ": "晚报", "👩\u200d💻": "👩\u200d💻", "晚\r报": "", "晚\u2028报": "", "\u200b\u3164": ""} {
		code, b, out := linkEditCall(t, s, tok, "PUT", fields{"name": in})
		if want == "" {
			if code != 400 {
				t.Errorf("名字 %q 应该 400：%d %s", in, code, out)
			}
			continue
		}
		if q := s.Kernel.List(1)[0]; code != 200 || q.Intent != "修改智能体 早报，改了：名字（"+want+"）" {
			t.Errorf("名字 %q：%d %q", in, code, q.Intent)
		}
		denyIt(t, s, b.Edit.Job.Wait.ID)
	}
	old := newsCard(t, s) // 早先存的不顺手改
	if old.Persona = "只说\u200b重点"; s.cardSave(*old) != nil {
		t.Fatal("没存上")
	}
	_, b, _ := linkEditCall(t, s, tok, "PUT", fields{"face": "cat.sky"})
	if q := s.Kernel.List(1)[0]; q.Intent != "修改智能体 早报，改了：头像" || !strings.Contains(q.Targets[0].Command, old.Persona) {
		t.Errorf("没带的不能动：%s", q.Intent)
	}
	denyIt(t, s, b.Edit.Job.Wait.ID)

	sh, err := exec.LookPath("sh")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("没有 sh")
	}
	dir := t.TempDir()
	bin, data := filepath.Join(dir, "bin"), filepath.Join(dir, "data")
	soul := filepath.Join(data, "profiles", "news-aa11bb", "SOUL.md")
	for _, d := range []string{bin, filepath.Dir(soul), filepath.Join(dir, ".hostower", "apps", "hermes-docker")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// 假的 docker 把“在容器里运行”换成直接运行，假的 hermes 和它的 Python（写备用模型的）什么也不做。
	for name, body := range map[string]string{
		"docker": `[ "$1" != inspect ] || { echo true; exit; }; shift; while :; do case "$1" in -i) shift;; -u) shift 2;; *) break;; esac; done; shift; exec "$@"`,
		"hermes": `[ "$3" != get ] || echo '{"default":"m","provider":"p"}'`, "python3": "cat", "hermes-python": "cat >/dev/null",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range []fields{
		{"name": "'; touch pwned; '", "duty": "$(touch pwned) `touch pwned` '\"\\", "persona": "第一行 '\"`$(touch pwned)`\n; touch pwned #\n\\n%s%d \\ ${HOME} $1 !!\nEOF\n--yes"},
		{"name": "-n", "duty": "", "persona": "-e \\x41 \r\n一\r二\x07\u202e三\U000e0041"},
		{"name": "%s", "persona": strings.Repeat("'", botMaxPersona)},
	} {
		code, b, out := linkEditCall(t, s, tok, "PUT", x)
		if code != 200 {
			t.Fatalf("%v：%d %s", x, code, out)
		}
		q, _ := s.Kernel.Get(b.Edit.Job.Wait.ID)
		if q.Level != risk.L1 {
			t.Errorf("%v 判成了 %v", x, q.Level)
		}
		c := exec.Command(sh, "-c", strings.NewReplacer("/opt/data", data, "/opt/hermes/.venv/bin/python", filepath.Join(bin, "hermes-python")).Replace(q.Targets[0].Command))
		c.Dir, c.Env = dir, append(os.Environ(), "HOME="+dir, "PATH="+bin+":"+os.Getenv("PATH"))
		if out, err := c.CombinedOutput(); err != nil || string(out) != "hostower: 已保存\n" {
			t.Fatalf("%v：%v %s", x, err, out)
		}
		approveIt(t, s, q.ID)
		if got, _ := os.ReadFile(soul); string(got) != newsCard(t, s).soul()+"\n" {
			t.Errorf("写进去的和卡片上的不一样：%q", got)
		}
		if _, err := os.Stat(filepath.Join(dir, "pwned")); err == nil {
			t.Fatalf("%v 变成命令了", x)
		}
		if c := newsCard(t, s); c.Name == "-n" && c.Persona != "-e \\x41 \n一\n二三" {
			t.Errorf("看不见的字符没去掉：%q", c.Persona)
		}
	}
}

// 改不了的：没建好的、没有编号的那张卡片、别的助手、不存在的；会话令牌以外的都进不来；也不能删。
func TestChatLinkEditRefused(t *testing.T) {
	s, tok := linkEditSetup(t)
	mcp, _, err := s.Auth.CreateMCPToken("u1", "codex", 30)
	if err != nil {
		t.Fatal(err)
	}
	for name, x := range map[string]string{"没有令牌": "", "MCP 令牌": mcp} {
		if w := link(s, x, "PUT", linkBotPath, fields{"name": "x"}); w.Code != 401 {
			t.Errorf("%s：%d", name, w.Code)
		}
	}
	session, _, err := s.Auth.DevLogin(s.Auth.SetupToken())
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("PUT", linkBotPath, strings.NewReader(`{"name":"x"}`))
	r.AddCookie(&http.Cookie{Name: cookieName, Value: session})
	r.Header.Set("Origin", s.origin)
	r.Header.Set("X-Hostower", "1")
	w := httptest.NewRecorder()
	if s.Handler().ServeHTTP(w, r); w.Code != 401 {
		t.Errorf("网页的登录进不来：%d", w.Code)
	}

	// 容器版 Hermes 本身登记过卡片；另有一个别处正在建的，和它自己正在建的。
	if err := s.cardSave(agentCard{V: 1, Host: "web-2", Kind: "hermes", Role: "general", Container: "hermes-docker", Name: "Hermes 本身"}); err != nil {
		t.Fatal(err)
	}
	_, out := botWeb(t, s, s.botCreate, "POST", "", `{"host":"web-2","container":"hermes-docker","name":"网页上建的","face":"ghost.rose"}`, true)
	web := out["bot"].(map[string]any)["profile"].(string)
	var mine struct{ Bot linkBot }
	json.Unmarshal(link(s, tok, "POST", "/chatlink/v1/bots", fields{"host": "web-2", "name": "自己建的", "face": "ball.teal"}).Body.Bytes(), &mine)
	if mine.Bot.Edit != nil || mine.Bot.State != "pending" {
		t.Fatalf("没建好的没有 edit：%+v", mine.Bot)
	}
	n, m := len(s.Kernel.List(100)), auditCount(t, s, "agents.bot")
	for _, p := range []string{"web-2/", "web-2/%20", "web-2/hermes", "web-2/default", "web-1/claude", "web-1/codex", "web-1/news-aa11bb", "nope/news-aa11bb", "web-2/" + web, "web-2/" + mine.Bot.Profile} {
		if w := link(s, tok, "PUT", "/chatlink/v1/bots/"+p, fields{"name": "改掉"}); w.Code == 200 || strings.Count(p, "/") == 1 && !strings.HasSuffix(p, "/") && w.Code != 404 {
			t.Errorf("%s 应该 404：%d %s", p, w.Code, w.Body)
		}
	}
	if w := link(s, tok, "DELETE", linkBotPath, nil); w.Code == 200 {
		t.Errorf("不能删：%d", w.Code)
	}
	cards, _ := s.crewCards()
	for _, c := range cards {
		if c.Name == "改掉" || c.Job != nil && c.Job.Want != nil {
			t.Errorf("不该动这张卡片：%+v", c)
		}
	}
	if len(s.Kernel.List(100)) != n || auditCount(t, s, "agents.bot") != m {
		t.Error("改不了的不该提交，也不写审计")
	}
}

// 档位“自动”时直接做；一小时有上限；等级不是 L1 的不提交；审计写不进去就不改。
func TestChatLinkEditLimits(t *testing.T) {
	s, tok := linkEditSetup(t)
	setTier(t, s, "aleph", kernel.TierAuto)
	put := func(name string) int {
		t.Helper()
		for i := 0; newsCard(t, s).Job != nil && i < 200; i++ {
			time.Sleep(10 * time.Millisecond)
		}
		w := link(s, tok, "PUT", linkBotPath, fields{"name": name})
		if w.Code == 429 && w.Header().Get("Retry-After") == "" {
			t.Error("要写明多久以后再来")
		}
		return w.Code
	}
	if code := put("晚报"); code != 200 {
		t.Fatal(code)
	}
	for i := 0; newsCard(t, s).Job != nil && i < 200; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if c := newsCard(t, s); c.Name != "晚报" || auditCount(t, s, "approval.policy") != 1 {
		t.Fatalf("自动档应该直接改好：%+v", c)
	}
	a := linkAudit(t, s, "agents.bot")
	for _, want := range []string{`"actor":"aleph"`, `"entry":"chatlink"`, "从接入的应用修改智能体 早报", `"token":"`, `"owner":"owner"`, `"changed":["name"]`, `"previous":{"name":"早报"}`, `"name":"晚报"`, `"profile":"news-aa11bb"`} {
		if !strings.Contains(a, want) {
			t.Errorf("审计里少了 %s：%s", want, a)
		}
	}

	// 审计写不进去：不提交，卡片也不动。
	n := len(s.Kernel.List(100))
	if _, err := s.DB.Exec(`CREATE TRIGGER audit_full BEFORE INSERT ON audit BEGIN SELECT RAISE(ABORT, 'disk full'); END`); err != nil {
		t.Fatal(err)
	}
	if code := put("午报"); code != 500 || len(s.Kernel.List(100)) != n || newsCard(t, s).Name != "晚报" || newsCard(t, s).Job != nil {
		t.Fatalf("审计写不进去就不改：%d", code)
	}
	s.DB.Exec(`DROP TRIGGER audit_full`)

	s.linkEditLimiter = newLimiter(2, time.Hour)
	for i, want := range []int{200, 200, 429, 200} { // 最后一次什么都没变，不算
		name := []string{"一", "二", "三", "二"}[i]
		if code := put(name); code != want {
			t.Fatalf("第 %d 次：%d，应该是 %d", i+1, code, want)
		}
	}

	s.linkEditLimiter = newLimiter(2, time.Hour)
	inv, err := inventory.Parse([]byte(strings.Replace(appInventory, "addr: 192.0.2.11,", "addr: 192.0.2.11, sensitivity: high,", 1)))
	if err != nil {
		t.Fatal(err)
	}
	s.Kernel.SetInventory(inv)
	n, m := len(s.Kernel.List(100)), auditCount(t, s, "agents.bot")
	if code := put("四"); code != 403 || len(s.Kernel.List(100)) != n || auditCount(t, s, "agents.bot") != m || newsCard(t, s).Name != "二" {
		t.Fatalf("被主机敏感度抬到 L2 的不能提交：%d", code)
	}
}

// 没给令牌单独设过档位时看主机的；单独设成“审批”的，主机是“自动”也要等人批准。
func TestChatLinkEditTier(t *testing.T) {
	s, tok := linkEditSetup(t)
	owner := testOwner
	owner.MaxLevel = risk.L3
	if err := s.Kernel.SetHostTier(context.Background(), owner, "web-2", kernel.TierAuto); err != nil {
		t.Fatal(err)
	}
	setTier(t, s, "aleph", kernel.TierAsk)
	if _, b, out := linkEditCall(t, s, tok, "PUT", fields{"name": "晚报"}); b.Edit.Job == nil || b.Edit.Job.Wait == nil {
		t.Fatalf("给令牌设的先算：%s", out)
	} else {
		denyIt(t, s, b.Edit.Job.Wait.ID)
	}
	setTier(t, s, "aleph", "")
	if _, _, out := linkEditCall(t, s, tok, "PUT", fields{"name": "晚报"}); strings.Contains(out, `"wait"`) || !strings.Contains(linkAudit(t, s, "approval.policy"), "web-2：自动") {
		t.Fatalf("没单独设过就看主机的，审计里写明依据：%s %s", out, linkAudit(t, s, "approval.policy"))
	}
}

// 同时来的改动只有一个算数，网页上的也算在内；没建成的重来也一样。存不进卡片时说清楚是这边的问题，不是填错了。
func TestChatLinkEditRace(t *testing.T) {
	s, tok := linkEditSetup(t)
	w := link(s, tok, "POST", "/chatlink/v1/bots", fields{"host": "web-2", "name": "自己建的", "face": "ball.teal"})
	var made struct{ Bot linkBot }
	json.Unmarshal(w.Body.Bytes(), &made)
	denyIt(t, s, made.Bot.Wait.ID)
	for name, send := range map[string]func(i int) int{
		"修改": func(i int) int {
			if i%2 == 0 {
				code, _ := botWeb(t, s, s.botUpdate, "PUT", "/web-2/news-aa11bb", `{"name":"网页上改的","face":"cat.sky"}`, true)
				return code
			}
			return link(s, tok, "PUT", linkBotPath, fields{"name": "应用里改的"}).Code
		},
		"重建": func(int) int {
			return link(s, tok, "POST", "/chatlink/v1/bots", fields{"host": "web-2", "name": "自己建的", "face": "ball.teal", "retry": made.Bot.Profile}).Code
		},
	} {
		n, codes := len(s.Kernel.List(100)), make([]int, 8)
		var wg sync.WaitGroup
		for i := range codes {
			wg.Go(func() { codes[i] = send(i) })
		}
		wg.Wait()
		slices.Sort(codes)
		if len(s.Kernel.List(100)) != n+1 || codes[0] != 200 || codes[1] != 409 {
			t.Errorf("同时%s：%v，提交了 %d 个", name, codes, len(s.Kernel.List(100))-n)
		}
	}

	s, tok = linkEditSetup(t)
	if _, err := s.DB.Exec(`CREATE TRIGGER card_full BEFORE UPDATE ON agent_cards BEGIN SELECT RAISE(ABORT, 'disk full'); END`); err != nil {
		t.Fatal(err)
	}
	if w := link(s, tok, "PUT", linkBotPath, fields{"name": "晚报"}); w.Code != 500 {
		t.Errorf("存不进卡片：%d %s", w.Code, w.Body)
	}
}

// 主 Agent 是智能体时同样能改；它还是主 Agent，令牌、工具和档位都不变。
func TestChatLinkEditMain(t *testing.T) {
	s, tok := mainSetup(t)
	a := readyBot(t, s, "writer-a1b2c3", "写手")
	_, out := setMain(t, s, `{"host":"web-1","kind":"hermes","profile":"`+a.Profile+`"}`)
	linking := botRequest(t, s, out)
	path := "/chatlink/v1/bots/web-1/" + a.Profile
	if w := link(s, tok, "PUT", path, fields{"name": "主笔"}); w.Code != 409 {
		t.Fatalf("正在接成主 Agent 时不能改：%d %s", w.Code, w.Body)
	}
	approveIt(t, s, linking.ID)
	s.crewSettle(context.Background())
	m := s.crewMainNow()
	if m == nil || m.Profile != a.Profile {
		t.Fatalf("应该当上了：%+v", m)
	}
	setTier(t, s, m.Name, kernel.TierAuto)
	h, _ := s.Kernel.Inventory().Host("web-1")
	names, tier, token := tokenNames(t, s), s.Kernel.TierFor(m.Name, h), func() string { x, _ := s.findMCPToken(m.Name); return x.ID }
	id := token()

	w := link(s, tok, "PUT", path, fields{"name": "主笔", "persona": "你不是主 Agent", "tune": fields{"provider": "deepseek", "model": "deepseek-v4-pro"}})
	var res struct{ Bot linkBot }
	if json.Unmarshal(w.Body.Bytes(), &res); w.Code != 200 || res.Bot.Edit.Job.Wait == nil {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	q, _ := s.Kernel.Get(res.Bot.Edit.Job.Wait.ID)
	if strings.Contains(q.Targets[0].Command, "mcp_servers.hostower") || strings.Contains(q.Targets[0].Command, "HOSTOWER_MCP_TOKEN") {
		t.Fatalf("不能动它的令牌：%s", q.Targets[0].Command)
	}
	approveIt(t, s, q.ID)
	s.crewSettle(context.Background())
	if c, _ := s.crewCard("web-1", "hermes", a.Profile); c.Name != "主笔" || c.Model != "deepseek-v4-pro" || c.Job != nil {
		t.Fatalf("改完：%+v", c)
	}
	if now := s.crewMainNow(); !reflect.DeepEqual(now, m) || tokenNames(t, s) != names || token() != id || s.Kernel.TierFor(m.Name, h) != tier {
		t.Fatalf("主 Agent、令牌、档位都不能变：%+v %s", now, tokenNames(t, s))
	}
	if mt, _ := s.findMCPToken(m.Name); !s.isMain(mt) {
		t.Fatal("它还是主 Agent")
	}
	if w := link(s, tok, "GET", "/chatlink/v1/agents?bots=1", nil); !strings.Contains(w.Body.String(), `"name":"主笔","duty":"","container":true,"lead":true`) {
		t.Fatalf("名单里还是主 Agent：%s", w.Body)
	}
}

package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

type capsView struct {
	Caps    *agentCaps
	Request string
	State   kernel.State
	Error   string
	Efforts []string
}

func capsGet(t *testing.T, s *Server, host, kind string) capsView {
	t.Helper()
	w := httptest.NewRecorder()
	s.agentModels(w, asOwner(httptest.NewRequest("GET", "/api/v1/agents/models?host="+url.QueryEscape(host)+"&kind="+kind, nil)))
	var v capsView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatalf("读记录：%d %s", w.Code, w.Body.String())
	}
	return v
}

func capsRead(t *testing.T, s *Server, list ...string) []*kernel.Request {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"peers": peers(list...)})
	w := httptest.NewRecorder()
	s.agentModelsRead(w, asOwner(httptest.NewRequest("POST", "/api/v1/agents/models", bytes.NewReader(b))))
	var res struct{ Requests []*kernel.Request }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &res) != nil {
		t.Fatalf("去读：%d %s", w.Code, w.Body.String())
	}
	return res.Requests
}

func capsText(c *agentCaps) string {
	var b strings.Builder
	for _, p := range c.Providers {
		b.WriteString("[" + p.ID)
		if p.Expired {
			b.WriteString("!")
		}
		b.WriteString("]")
		for _, m := range p.Models {
			b.WriteString(" " + m.ID + "=" + strings.Join(m.Efforts, ","))
			if m.Efforts == nil {
				b.WriteString("?")
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

// 每种助手的读取命令：都是 L1，不碰存凭据的文件，不把账号邮箱和 Key 打印出来。
func TestCapsCommand(t *testing.T) {
	for _, c := range [][2]string{{"claude", ""}, {"codex", ""}, {"agy", ""}, {"openclaw", ""}, {"hermes", ""}, {"openclaw", "claw"}, {"hermes", "hermes-1"}} {
		cmd, err := capsCommand(c[0], c[1])
		if err != nil {
			t.Fatal(err)
		}
		if v := risk.New().Classify(cmd); v.Level != risk.L1 {
			t.Errorf("%v 判成了 %v：%+v", c, v.Level, v.Findings)
		}
		for _, bad := range []string{"auth.json", ".credentials", ".env", "email"} {
			if strings.Contains(cmd, bad) {
				t.Errorf("%v 的命令里不该有 %s", c, bad)
			}
		}
	}
	if _, err := capsCommand("claude", "x"); err == nil {
		t.Error("Claude Code 没有容器版")
	}
	if _, err := capsCommand("hermes", "x;reboot"); err == nil {
		t.Error("容器名要核对")
	}
}

// 读一次：提交一个普通请求，批准以后才有清单；读的过程中再点不会重复提交；发消息时按清单核对。
func TestCapsFlow(t *testing.T) {
	s := appSetup(t)
	if v := capsGet(t, s, "web-1", "codex"); v.Caps != nil || v.State != "" || len(v.Efforts) != 7 {
		t.Fatalf("没读过：%+v", v)
	}
	reqs := capsRead(t, s, "web-1/codex", "web-2/codex", "web-1/hermes")
	if len(reqs) != 2 || len(reqs[0].Targets) != 2 || reqs[0].Level != risk.L1 || reqs[0].State != kernel.StatePending || reqs[0].Snippet != "agent-models:codex" {
		t.Fatalf("请求不对：%+v", reqs)
	}
	if again := capsRead(t, s, "web-1/codex"); len(again) != 1 || again[0].ID != reqs[0].ID {
		t.Fatalf("正在读的不该重复提交：%+v", again)
	}
	if v := capsGet(t, s, "web-2", "codex"); v.State != kernel.StatePending || v.Request != reqs[0].ID {
		t.Fatalf("等批准：%+v", v)
	}
	chatApprove(t, s, reqs)

	v := capsGet(t, s, "web-2", "codex")
	if v.Caps == nil || v.Error != "" || v.State != "" || v.Caps.Login != "in" || v.Caps.Account != "ChatGPT" || v.Caps.Model != "gpt-6.2-sol" || v.Caps.Open {
		t.Fatalf("Codex：%+v %+v", v, v.Caps)
	}
	if got := capsText(v.Caps); !strings.Contains(got, "gpt-6-luna=low,medium,high,xhigh,max\n") || strings.Contains(got, "auto-review") || strings.Contains(got, "persistent") ||
		strings.Join(v.Caps.Follow, ",") != "low,medium,high,xhigh,max,ultra" {
		t.Fatalf("Codex 清单：%s %v", got, v.Caps.Follow)
	}
	h := capsGet(t, s, "web-1", "hermes").Caps
	if h == nil || h.Providers[0].ID != "openai-codex" || !strings.Contains(capsText(h), "[nous!]") || strings.Join(h.Follow, ",") != "low,medium,high,xhigh,max" {
		t.Fatalf("Hermes：%+v", h)
	}

	send := func(body map[string]any) (int, string) {
		w, _ := chatPost(s, body)
		return w.Code, w.Body.String()
	}
	for _, c := range []struct {
		peer, provider, model, effort string
		code                          int
		has                           string
	}{
		{"web-1/codex", "", "gpt-6-luna", "max", 200, "-m gpt-6-luna -c model_reasoning_effort=max"},
		{"web-1/codex", "", "gpt-6-luna", "ultra", 400, "没有这一档思考强度"},
		{"web-1/codex", "", "gpt-9", "", 400, "现在用不了模型 gpt-9"},
		{"web-1/codex", "", "", "ultra", 200, "model_reasoning_effort=ultra"},
		{"web-1/codex", "", "", "minimal", 400, "没有这一档思考强度"},
		{"web-1/hermes", "deepseek", "deepseek-flash", "high", 200, "-m deepseek-flash --provider deepseek --reasoning high"},
		{"web-1/hermes", "openai-codex", "deepseek-flash", "", 400, "现在用不了模型"},
		{"web-1/hermes", "custom", "qwen3-coder:30b", "low", 400, "没有这一档思考强度"},
		{"web-1/hermes", "nous", "openai/gpt-5.5", "", 400, "现在用不了模型"}, // 登录过期
		// 没读过清单的只按种类核对。
		{"web-2/hermes", "", "anything", "max", 200, "-m anything --reasoning max"},
	} {
		code, body := send(map[string]any{"peers": peers(c.peer), "text": "hi", "provider": c.provider, "model": c.model, "effort": c.effort, "preview": true})
		if code != c.code || !strings.Contains(body, c.has) {
			t.Errorf("%+v：%d %s", c, code, body)
		}
	}

	// 改过供应商或模型以后要重新读；删主机时一并清掉。
	s.capsForget("web-1", "codex")
	if capsGet(t, s, "web-1", "codex").Caps != nil || capsGet(t, s, "web-2", "codex").Caps == nil {
		t.Fatal("只该丢掉这一台的")
	}
	if got := s.forgetHost(context.Background(), "web-2"); !strings.Contains(strings.Join(got, ","), "助手能用的模型") {
		t.Fatalf("删主机没清掉：%v", got)
	}
}

// 群聊里有同一台主机上两个 Hermes 容器的智能体时各读各的，不共用一个请求。
func TestCapsTwoContainers(t *testing.T) {
	s := appSetup(t)
	var list []chatPeer
	for _, x := range [][3]string{{"web-1", "hermes-a", "bot-1a2b3c"}, {"web-1", "hermes-b", "bot-4d5e6f"}, {"web-2", "hermes-a", "bot-7a8b9c"}} {
		if err := s.cardSave(agentCard{V: 1, Host: x[0], Kind: "hermes", Role: "general", Container: x[1], Profile: x[2], Name: x[2], botCard: botCard{Face: "ghost.rose", Ready: true}}); err != nil {
			t.Fatal(err)
		}
		list = append(list, chatPeer{Host: x[0], Kind: "hermes", Container: x[1], Profile: x[2]})
	}
	in, err := json.Marshal(map[string]any{"peers": list})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.agentModelsRead(w, asOwner(httptest.NewRequest("POST", "/api/v1/agents/models", bytes.NewReader(in))))
	var out struct{ Requests []*kernel.Request }
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 || len(out.Requests) != 2 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	for i, name := range []string{"hermes-a", "hermes-b"} {
		if got := out.Requests[i].Targets[0].Command; !strings.Contains(got, name) {
			t.Errorf("第 %d 个请求该读 %s：%s", i+1, name, got)
		}
		if row := s.capsLoad(context.Background(), chatPeer{Host: "web-1", Kind: "hermes", Container: name}); row.request != out.Requests[i].ID {
			t.Errorf("%s 记的是 %s，应该是 %s", name, row.request, out.Requests[i].ID)
		}
	}
	if len(out.Requests[0].Targets) != 2 {
		t.Errorf("两台主机上的照旧合成一个请求：%+v", out.Requests[0].Targets)
	}
}

// 没批准、没读成时留着上一次的清单，并记下原因。
func TestCapsKeepsLast(t *testing.T) {
	s := appSetup(t)
	chatApprove(t, s, capsRead(t, s, "web-1/agy"))
	q := capsRead(t, s, "web-1/agy")[0]
	if _, err := s.Kernel.Deny(context.Background(), q.ID, testOwner, "不读了"); err != nil {
		t.Fatal(err)
	}
	v := capsGet(t, s, "web-1", "agy")
	if v.Caps == nil || v.Error == "" || v.Request != "" {
		t.Fatalf("该留着上一次的：%+v", v)
	}
	if got := capsText(v.Caps); got != "[] gemini-4-neon=low,medium,high,xhigh gemini-4-carbon=low,medium,high gemini-pro-orchestrator= claude-opus-5-5=low,medium,high\n" {
		t.Fatalf("Antigravity：%s", got)
	}
	if strings.Join(v.Caps.Follow, ",") != "low,medium,high" {
		t.Fatalf("说不准用的哪个模型时，只给都认的：%v", v.Caps.Follow)
	}
}

// 各种登录和配置情况下的解析。目录给出每个模型的档位。
func TestCapsParse(t *testing.T) {
	s := appSetup(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{
		 "anthropic":{"models":{
		   "a":{"id":"claude-opus-9","release_date":"2026-11-01","tool_call":true,"reasoning_options":[{"type":"effort","values":["low","high","max"]}]},
		   "b":{"id":"claude-haiku-4-5","release_date":"2025-10-01","tool_call":true,"reasoning_options":[{"type":"toggle"},{"type":"budget_tokens"}]}}},
		 "deepseek":{"models":{
		   "c":{"id":"deepseek-v4-pro","release_date":"2026-08-01","tool_call":true,"reasoning_options":[{"type":"toggle"},{"type":"effort","values":["low","high","max"]}]},
		   "d":{"id":"deepseek-chat","release_date":"2025-08-01","tool_call":true}}},
		 "openrouter":{"models":{"e":{"id":"z-ai/glm-5.3","release_date":"2026-08-01","tool_call":true,"reasoning_options":[{"type":"effort","values":["low","high","max"]}]}}}}`))
	}))
	defer srv.Close()
	s.appModels.URL, s.appModels.Client = srv.URL, srv.Client()
	parse := func(kind, out string) *agentCaps {
		t.Helper()
		c, err := s.parseCaps(context.Background(), kind, out)
		if err != nil {
			t.Fatalf("%s：%v", kind, err)
		}
		return c
	}
	auth := func(in string) string {
		return "@model\n@auth\n\"loggedIn\": " + in + "\n\"subscriptionType\": \"max\"\n"
	}

	c := parse("claude", auth("true"))
	if got := capsText(c); !c.Open || c.Login != "in" || c.Account != "max" || !strings.HasPrefix(got, "[anthropic] opus=low,high,max ") || !strings.Contains(got, " claude-haiku-4-5=\n") || strings.Join(c.Follow, ",") != "low,high,max" {
		t.Errorf("Claude 订阅：%+v %s", c, got)
	}
	if c = parse("claude", auth("false")); c.Login != "out" {
		t.Errorf("Claude 没登录：%+v", c)
	}
	// 面板上配了别家供应商：只列那一家的，思考强度调不了。
	c = parse("claude", `{"instance":"claude-code","config":{"provider":"deepseek","model":"deepseek-v4-pro"}}`+"\n"+auth("true"))
	if got := capsText(c); c.Model != "deepseek-v4-pro" || c.Account != "" || !strings.HasPrefix(got, "[deepseek] deepseek-v4-pro= ") || strings.Contains(got, "claude") || len(c.Follow) != 0 || c.Providers[0].Auth != "key" {
		t.Errorf("Claude 接 DeepSeek：%+v %s", c, got)
	}

	c = parse("codex", "@model\n@auth\nNot logged in\n@models\n\"slug\":\"gpt-6-luna\"\n\"effort\":\"low\"\n\"visibility\":\"list\"\n")
	if c.Login != "out" || capsText(c) != "[openai] gpt-6-luna=low\n" {
		t.Errorf("Codex 没登录：%+v", c)
	}
	c = parse("codex", "@model\n@auth\nLogged in using an API key \n@models\n\"slug\":\"gpt-6-luna\"\n\"visibility\":\"list\"\n")
	if c.Login != "in" || c.Account != "" || c.Providers[0].Auth != "key" {
		t.Errorf("Codex 用 API Key 登录：%+v", c)
	}

	// Hermes 报的是它自己认的全部档位：目录里写明了的收窄，目录里没有的照它说的。
	all := `["none","minimal","low","medium","high","xhigh","max"]`
	c = parse("hermes", `noise
@caps {"provider":"custom","model":"my-model","providers":[
`+"\n"+`@caps {"provider":"custom","model":"my-model","providers":[{"id":"deepseek","name":"DeepSeek","auth":"key","models":[{"id":"deepseek-v4-pro","efforts":`+all+`},{"id":"deepseek-chat","efforts":`+all+`}]},{"id":"openrouter","name":"OpenRouter","auth":"<b>","models":[{"id":"z-ai/glm-5.3","efforts":`+all+`},{"id":"bad name","efforts":[]}]},{"id":"custom","name":"Custom","auth":"own","models":[{"id":"my-model","efforts":null}]},{"id":"nous","name":"Nous · free tier","auth":"free","models":[{"id":"nous/welcome","efforts":[]}]}]}
1 loop, best of 1: 2.97 sec per loop`)
	if got := capsText(c); got != "[custom] my-model=?\n[deepseek] deepseek-v4-pro=none,low,high,max deepseek-chat=\n[openrouter] z-ai/glm-5.3=none,low,high,max\n[nous] nous/welcome=\n" {
		t.Errorf("Hermes：%s", got)
	}
	if got := c.Providers[0].Auth + "," + c.Providers[1].Auth + "," + c.Providers[2].Auth + "," + c.Providers[3].Auth; got != "own,key,,free" {
		t.Errorf("怎么接上的：%s", got)
	}
	if c = parse("hermes", `@caps {"provider":"","model":"","providers":[]}`); c.Login != "out" || c.Providers == nil || c.Follow == nil {
		t.Errorf("Hermes 没登录：%+v", c)
	}

	c = parse("openclaw", `{"instance":"openclaw","config":{"provider":"zai","model":"glm-5.4"}}
@caps [{"key":"hostower/glm-5.4","name":"glm-5.4","efforts":[],"on":true},{"key":"openai/gpt-6-luna","name":"GPT-6 Luna","efforts":["off","low","adaptive"],"on":false}]`)
	if c.Providers[0].Name != "Z.ai（智谱国际）" || c.Model != "hostower/glm-5.4" || capsText(c) != "[hostower] hostower/glm-5.4=\n[openai] openai/gpt-6-luna=none,low\n" {
		t.Errorf("OpenClaw：%+v", c)
	}
	if _, err := s.parseCaps(context.Background(), "agy", "Please sign in"); err == nil {
		t.Error("没有清单时该报错")
	}
}

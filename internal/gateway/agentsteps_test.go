package gateway

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel"
)

// showSteps 把过程写成一行一步，方便比较。
func showSteps(r agentRun) string {
	var b strings.Builder
	for _, s := range r.Steps {
		switch {
		case s.Kind != "tool":
			fmt.Fprintf(&b, "%s %s\n", s.Kind, s.Text)
		default:
			fmt.Fprintf(&b, "tool %s/%s [%s] {%s} (%s) %s %d\n", s.Act, s.Tool, s.Title, s.Args, s.Output, s.State, s.Ms)
		}
	}
	return b.String()
}

// 各种助手真实的输出格式（字段照实测的写，内容换成示例）：回复和过程都读得出来。
func TestReadAgentRun(t *testing.T) {
	const claude = `{"type":"system","subtype":"init","cwd":"/srv/app","tools":["Read","Bash"]}
{"type":"system","subtype":"thinking_tokens","estimated_tokens":9}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"thinking","thinking":"先看配置。","signature":"c2ln"}]},"parent_tool_use_id":null}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"我看一下。"}]},"parent_tool_use_id":null}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"/srv/app/app.conf","limit":20}}]},"parent_tool_use_id":null}
{"type":"user","message":{"role":"user","content":[{"tool_use_id":"t1","type":"tool_result","content":"1\tport=8080"}]},"parent_tool_use_id":null}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"ls /nope","description":"List a folder"}}]},"parent_tool_use_id":null}
{"type":"user","message":{"role":"user","content":[{"tool_use_id":"t2","type":"tool_result","is_error":true,"content":[{"type":"text","text":"没有这个目录"}]}]},"parent_tool_use_id":null}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"端口是 **8080**。"}]},"parent_tool_use_id":null}
`
	const codex = `Reading additional input from stdin...
{"type":"thread.started","thread_id":"x"}
{"type":"item.completed","item":{"id":"item_0","type":"error","message":"Codex is ignoring 1 unrecognized configuration setting."}}
{"type":"turn.started"}
{"type":"item.completed","item":{"id":"item_1","type":"reasoning","text":"**看配置**"}}
{"type":"item.started","item":{"id":"item_3","type":"command_execution","command":"/bin/bash -lc 'cat app.conf'","aggregated_output":"","exit_code":null,"status":"in_progress"}}
2026-12-23T06:43:15Z  WARN codex_mcp_startup: MCP server unavailable
{"type":"item.completed","item":{"id":"item_3","type":"command_execution","command":"/bin/bash -lc 'cat app.conf'","aggregated_output":"port=8080\n","exit_code":0,"status":"completed"}}
{"type":"item.completed","item":{"id":"item_4","type":"mcp_tool_call","server":"hostower","tool":"list_agents","arguments":{},"result":null,"error":{"message":"连不上"},"status":"failed"}}
{"type":"item.completed","item":{"id":"item_5","type":"file_change","changes":[{"path":"/srv/app/a.txt","kind":"update"}],"status":"completed"}}
{"type":"item.started","item":{"id":"item_6","type":"web_search","query":""}}
{"type":"item.completed","item":{"id":"item_6","type":"web_search","query":"nginx port","action":{"type":"search"}}}
{"type":"item.completed","item":{"id":"item_7","type":"agent_message","text":"8080","phase":"final_answer"}}
{"type":"turn.completed","usage":{"output_tokens":63}}
`
	const agy = `{"event":"init","init":{"cwd":"/srv/app","tools":["read_file"]}}
{"event":"step_update","step_update":{"step_index":0,"state":"DONE","step_type":"user_input"}}
{"event":"step_update","step_update":{"step_index":1,"state":"DONE","step_type":"agent_response","duration_seconds":7.1}}
{"event":"step_update","step_update":{"step_index":2,"state":"ACTIVE","step_type":"tool","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"/srv/app/app.conf"}}}}
{"event":"step_update","step_update":{"step_index":2,"state":"DONE","step_type":"tool","tool_name":"read_file","duration_seconds":1.05,"tool_info":{"name":"read_file","parameters":{"Path":"/srv/app/app.conf"},"output":"2 lines, 20 bytes"}}}
{"event":"step_update","step_update":{"step_index":5,"state":"ACTIVE","step_type":"agent_response","text_delta":"端口是"}}
{"event":"step_update","step_update":{"step_index":5,"state":"DONE","step_type":"agent_response","text_delta":" 8080。\n"}}
{"event":"result","result":{"status":"SUCCESS","response":"端口是 8080。\n","num_turns":1}}
`
	const hermes = `{"type": "system", "subtype": "init", "model": "m", "session_id": ""}
{"type": "text", "text": "我先看"}
{"type": "text", "text": "一下。"}
{"type": "tool_use", "name": "read_file", "tool_call_id": "call_1", "input": {"path": "/tmp/w/app.conf"}}
{"type": "tool_result", "name": "read_file", "tool_call_id": "call_1", "output": "{\"content\": \"1|port=8080\", \"total_lines\": 1}", "duration_ms": 88, "is_error": false}
{"type": "text", "text": "\n\n端口是 "}
{"type": "text", "text": "**8080**。"}
{"type": "result", "session_id": "local-1", "exit_code": 0, "text": "端口是 **8080**。"}
Session: local-1

session_id: local-1
{"type": "reasoning", "ids": ["call_1"], "text": "先读文件。"}
{"type": "reasoning", "ids": [], "text": "可以回答了。"}
`
	const claw = `[state/agent-db] agent database clean-close receipt: written; agent=main
{
  "ok": true,
  "status": "ok",
  "final": "端口是 8080。",
  "payloads": [{ "text": "端口是 8080。" }],
  "toolSummary": { "calls": 3, "tools": ["read", "web_fetch"], "totalToolTimeMs": 48 }
}
[openclaw] log file append failed
`
	for name, c := range map[string]struct {
		kind, out, answer, steps string
		tools                    int
		think                    bool
	}{
		"claude": {"claude", claude + `{"type":"result","subtype":"success","is_error":false,"result":"端口是 **8080**。"}`, "端口是 **8080**。",
			"think 先看配置。\nsay 我看一下。\ntool read/Read [/srv/app/app.conf] {limit: 20} (1\tport=8080)  0\ntool run/Bash [ls /nope] {} (没有这个目录) failed 0\n", 2, true},
		"claude 结果那一行被截断了": {"claude", claude + `{"type":"result","subtype":"succ`, "端口是 **8080**。",
			"think 先看配置。\nsay 我看一下。\ntool read/Read [/srv/app/app.conf] {limit: 20} (1\tport=8080)  0\ntool run/Bash [ls /nope] {} (没有这个目录) failed 0\n", 2, true},
		"claude 没登录":  {"claude", `{"type":"result","subtype":"success","is_error":true,"result":"Not logged in · Please run /login"}`, "Not logged in · Please run /login", "", 0, false},
		"claude 轮数用完": {"claude", `{"type":"result","subtype":"error_max_turns","is_error":true}`, "error_max_turns", "", 0, false},
		"codex": {"codex", codex, "8080", "think **看配置**\ntool run/command_execution [cat app.conf] {} (port=8080)  0\n" +
			"tool /mcp__hostower__list_agents [] {} (连不上) failed 0\ntool edit/file_change [/srv/app/a.txt] {} ()  0\ntool web/web_search [nginx port] {} ()  0\n", 4, true},
		"codex 出错":     {"codex", `{"type":"turn.failed","error":{"message":"usage limit reached"}}`, "usage limit reached", "", 0, false},
		"agy":          {"agy", agy, "端口是 8080。", "tool read/read_file [/srv/app/app.conf] {} (2 lines, 20 bytes)  1050\n", 1, false},
		"hermes":       {"hermes", hermes, "端口是 **8080**。", "think 先读文件。\nsay 我先看一下。\ntool read/read_file [/tmp/w/app.conf] {} (1|port=8080)  88\nthink 可以回答了。\n", 1, true},
		"hermes 出错":    {"hermes", `{"type": "result", "exit_code": 1, "text": "", "error": "Gateway inaccessible"}` + "\nError: Gateway inaccessible\n\nsession_id: \n", "Gateway inaccessible", "", 0, false},
		"openclaw":     {"openclaw", claw, "端口是 8080。", "tool read/read [] {} ()  0\ntool web/web_fetch [] {} ()  0\n", 3, false},
		"openclaw 出错":  {"openclaw", "[state] x\n{\n  \"ok\": false,\n  \"status\": \"error\",\n  \"final\": \"\",\n  \"error\": {\"message\": \"No model is configured.\"}\n}\nNo model is configured.\n", "No model is configured.", "", 0, false},
		"不是 JSON 的原样给": {"claude", "\x1b[1mbash: claude: command not found\x1b[0m\r\n", "bash: claude: command not found", "", 0, false},
		"只有会话编号":       {"hermes", "session_id: 2026_ab\n", "", "", 0, false},
	} {
		r := readAgentRun(c.kind, c.out)
		if r.Answer != c.answer {
			t.Errorf("%s：回复是 %q，要 %q", name, r.Answer, c.answer)
		}
		if got := showSteps(r); got != c.steps {
			t.Errorf("%s：过程是\n%s要\n%s", name, got, c.steps)
		}
		if r.Tools != c.tools || r.Think != c.think {
			t.Errorf("%s：工具 %d 次、思考 %v", name, r.Tools, r.Think)
		}
	}
	// 运行到一半：正在做的那一步标出来，还没有回复。
	half := strings.SplitAfter(claude, "\n")[:5]
	if got := showSteps(readAgentRun("claude", strings.Join(half, ""))); !strings.HasSuffix(got, "[/srv/app/app.conf] {limit: 20} () running 0\n") {
		t.Errorf("运行到一半：%s", got)
	}
}

// 太长的都有上限：回复、一次的结果、步数，截断不切开汉字。
func TestReadAgentRunLimits(t *testing.T) {
	line := func(v any) string { b, _ := json.Marshal(v); return string(b) + "\n" }
	var b strings.Builder
	for i := range maxSteps + 50 {
		b.WriteString(line(map[string]any{"type": "tool_use", "name": "terminal", "tool_call_id": fmt.Sprint(i), "input": map[string]any{"command": "true"}}))
		b.WriteString(line(map[string]any{"type": "tool_result", "name": "terminal", "tool_call_id": fmt.Sprint(i), "output": strings.Repeat("字", maxStepOut)}))
	}
	b.WriteString(line(map[string]any{"type": "result", "text": strings.Repeat("字", maxReplyBytes)}))
	r := readAgentRun("hermes", b.String())
	if len(r.Steps) != maxSteps || !r.Cut || r.Tools != maxSteps+50 {
		t.Errorf("步数 %d，省略 %v，工具 %d", len(r.Steps), r.Cut, r.Tools)
	}
	if s := r.Steps[0].Output; len(s) > maxStepOut+16 || strings.ContainsRune(s, '\uFFFD') {
		t.Errorf("一次的结果留了 %d 字节", len(s))
	}
	if len(r.Answer) > maxReplyBytes+64 || !strings.HasSuffix(r.Answer, "省略了）") || strings.ContainsRune(r.Answer, '\uFFFD') {
		t.Errorf("太长的回复没有截好：%d", len(r.Answer))
	}
}

func TestUnwrapShell(t *testing.T) {
	for in, want := range map[string]string{
		`/bin/bash -lc 'cat app.conf'`:          "cat app.conf",
		`bash -lc "grep \"a b\" x && echo \$X"`: `grep "a b" x && echo $X`,
		`/bin/zsh -lc 'echo '\''hi'\'''`:        `echo 'hi'`,
		"bash -lc ls":                           "ls",
		"cat a.sh -c x":                         "cat a.sh -c x",
	} {
		if got := unwrapShell(in); got != want {
			t.Errorf("%s → %q，要 %q", in, got, want)
		}
	}
}

// 会话里记下有没有思考、用了几次工具；过程按请求和主机取，别的请求取不到。
func TestRequestSteps(t *testing.T) {
	s := appSetup(t)
	for _, kind := range []string{"claude", "codex", "agy", "openclaw", "hermes"} {
		w, res := chatPost(s, map[string]any{"peers": []chatPeer{{Host: "web-1", Kind: kind, Dir: "/srv/app"}}, "text": "看看这台主机"})
		if w.Code != 200 {
			t.Fatalf("%s：%d %s", kind, w.Code, w.Body)
		}
		id := res.Chat.Turns[0].Replies[0].Request
		chatApprove(t, s, res.Requests)
		req, _ := s.Kernel.Get(id)
		rep := replyOf(chatReply{Host: "web-1", Kind: kind}, req)
		if rep.State != "ok" || !strings.Contains(rep.Text, "web-1 整体正常") || strings.Contains(rep.Text, `{"`) || rep.Tools != 3 || rep.Think != (kind != "agy" && kind != "openclaw") {
			t.Errorf("%s 的回复：%+v", kind, rep)
		}
		get := func(host string) (*httptest.ResponseRecorder, agentRun) {
			r := asOwner(httptest.NewRequest("GET", "/api/v1/requests/"+id+"/steps?host="+host, nil))
			r.SetPathValue("id", id)
			w := httptest.NewRecorder()
			s.requestSteps(w, r)
			var run agentRun
			json.Unmarshal(w.Body.Bytes(), &run)
			return w, run
		}
		if w, run := get("web-1"); w.Code != 200 || run.Tools != 3 || len(run.Steps) < 2 {
			t.Errorf("%s 的过程：%d %s", kind, w.Code, w.Body)
		}
		if w, _ := get("web-2"); w.Code != 404 {
			t.Errorf("没有这台主机应该是 404：%d", w.Code)
		}
		// 给 AI 和聊天入口看的只有回复，没有一行行的事件。
		v := mcpRequestView(req, true)["targets"].([]map[string]any)[0]["output"].(string)
		if !strings.Contains(v, "整体正常") || strings.Contains(v, `{"`) {
			t.Errorf("%s 给 AI 的结果不对：%s", kind, v)
		}
	}
	if agentKindOf("agent:nope") != "" || agentKindOf("disk@1") != "" || agentKindOf("agent:codex") != "codex" {
		t.Error("请求的来源标记认错了")
	}
}

// 取思考内容的脚本真的能从 Hermes 的会话库里读出来（只建用到的几列）；没有库时安静地失败。
func TestHermesThoughts(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("没有 python3")
	}
	home := t.TempDir()
	run := func(code string, args ...string) (string, error) {
		c := exec.Command(py, append([]string{"-c", code}, args...)...)
		c.Env = append(c.Environ(), "HERMES_HOME="+home, "PYTHONUTF8=1")
		out, err := c.Output()
		return string(out), err
	}
	if out, err := run(hermesThoughts, "hostower-1"); err == nil || out != "" {
		t.Fatalf("没有库：%q %v", out, err)
	}
	if out, err := run(`import os, sqlite3
db = sqlite3.connect(os.environ["HERMES_HOME"] + "/state.db")
db.executescript("""create table sessions (id text, title text, model text, billing_provider text, billing_base_url text, model_config text); create table messages (id integer primary key, session_id text, role text, tool_calls text, reasoning text, reasoning_content text);
insert into sessions (id, title) values ('s1','hostower-1'),('s2','别的');
insert into messages (session_id, role, tool_calls, reasoning, reasoning_content) values ('s1','user',null,null,null),('s1','assistant','[{"id":"call_1"}]','先读文件。','先读文件。'),
 ('s1','tool',null,null,null),('s1','assistant',null,null,'可以回答了。'),('s2','assistant',null,'不该出现',null);""")`); err != nil {
		t.Fatal(out, err)
	}
	out, err := run(hermesThoughts, "hostower-1")
	if err != nil {
		t.Fatal(err)
	}
	r := readAgentRun("hermes", `{"type":"tool_use","name":"read_file","tool_call_id":"call_1","input":{}}`+"\n"+`{"type":"result","text":"好"}`+"\n"+out)
	if got := showSteps(r); got != "think 先读文件。\ntool read/read_file [] {} () running 0\nthink 可以回答了。\n" {
		t.Errorf("过程：%s", got)
	}
}

// 换了备用模型：从会话记录里认出来，原因只取日志里这次会话、选定的那个模型的状态码。
func TestHermesSwitch(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("没有 python3")
	}
	home := t.TempDir()
	run := func(code string, args ...string) string {
		c := exec.Command(py, append([]string{"-c", code}, args...)...)
		c.Env = append(c.Environ(), "HERMES_HOME="+home, "PYTHONUTF8=1")
		out, err := c.Output()
		if err != nil {
			t.Fatal(err, string(out))
		}
		return string(out)
	}
	os.MkdirAll(filepath.Join(home, "profiles", "news-1", "logs"), 0o755)
	const build = `import json, os, sqlite3, sys
db = sqlite3.connect(os.environ["HERMES_HOME"] + "/profiles/news-1/state.db")
db.executescript("create table sessions (id text, title text, model text, billing_provider text, billing_base_url text, model_config text); create table messages (id integer primary key, session_id text, tool_calls text, reasoning text, reasoning_content text)")
first = "https://u:secret@llm.example.com"
def add(n, model, provider, asked, active, url="https://b.example.com/v1/", at=first, frm="x"): db.execute("insert into sessions values (?,?,?,?,?,?)", ("sid-" + n, n, model, provider, url, json.dumps({"gateway_runtime": {"provider": frm, "base_url": at, "model": asked, "fallback_active": active}})))
for n in ("limit", "busy", "login", "missing", "net", "odd", "quiet"): add(n, "backup-a", "beta", "main-x", True)
add("same", "main-x", "x", "main-x", False)
add("once", "main-x", "custom", "main-x", True, first + "/")  # 试过别的又回来了：地址一样，供应商的写法会不一样
add("noaddr", "main-x", "custom:x", "main-x", True, None)
add("vendor", "main-x", "custom:beta", "main-x", True, frm="custom:gamma")
add("addr", "main-x", "custom", "main-x", True, frm="custom")
add("zh", "[官转] gpt x", "relay", "main-x", True)
db.execute("insert into sessions values ('sid-none','none','main-x','x','',null)")
db.commit()`
	run(build)
	line := func(sid, model, rest string) string {
		return "2026-12-24 06:17:15,169 WARNING [sid-" + sid + "] agent.conversation_loop: API call failed (attempt 1/3) " + rest + " provider=custom base_url=https://u:secret@llm.example.com model=" + model + " summary="
	}
	log := line("limit", "main-x", "error_type=InternalServerError") + "HTTP 503: x\n" + line("limit", "main-x", "error_type=RateLimitError") + "HTTP 429: secret text\n" +
		line("limit", "backup-0", "error_type=NotFoundError") + "HTTP 404: x\n" + line("other", "main-x", "error_type=NotFoundError") + "HTTP 404: x\n" +
		line("busy", "main-x", "error_type=InternalServerError") + "HTTP 529: x\n" + line("login", "main-x", "error_type=AuthenticationError") + "HTTP 401: x\n" +
		line("missing", "main-x", "error_type=NotFoundError") + "HTTP 404: x\n" + line("net", "main-x", "error_type=APIConnectionError") + "Connection error.\n" +
		line("odd", "main-x", "error_type=BadRequestError") + "HTTP 400: x\n" + line("vendor", "main-x", "error_type=RateLimitError") + "HTTP 429: x\n" +
		strings.Replace(line("vendor", "main-x", "error_type=NotFoundError"), "u:secret@llm", "b", 1) + "HTTP 404: x\n"
	if err := os.WriteFile(filepath.Join(home, "profiles", "news-1", "logs", "agent.log"), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	sw := func(why string) modelSwitch {
		return modelSwitch{From: "main-x", FromProvider: "x", Model: "backup-a", Provider: "beta", Why: why}
	}
	for title, want := range map[string]modelSwitch{"limit": sw("limit"), "busy": sw("busy"), "login": sw("login"), "missing": sw("missing"), "net": sw("net"), "odd": sw(""), "quiet": sw(""),
		// 同一个模型名、换了供应商或者接口地址；原因只看选定的那个接口的。
		"vendor": {From: "main-x", FromProvider: "gamma", Model: "main-x", Provider: "beta", Why: "limit"},
		"addr":   {From: "main-x", FromProvider: "custom", Model: "main-x", Provider: "custom"},
		"zh":     {From: "main-x", FromProvider: "x", Model: "[官转] gpt x", Provider: "relay"}} {
		out := run(hermesThoughts, title, "news-1")
		r := readAgentRun("hermes", `{"type":"result","text":"好"}`+"\n"+out)
		if r.Switch == nil || *r.Switch != want || r.Answer != "好" {
			t.Errorf("%s：%+v %s", title, r.Switch, out)
		}
		if strings.Contains(out, "secret") {
			t.Errorf("%s 带出了不该带的：%s", title, out)
		}
	}
	for _, title := range []string{"same", "once", "noaddr", "none"} {
		if out := run(hermesThoughts, title, "news-1"); out != "" {
			t.Errorf("%s 没换过：%s", title, out)
		}
	}
	// 会话里的回复带着它；没有名字的不要。
	req := &kernel.Request{State: kernel.StateDone, Targets: []*kernel.Target{{Host: "web-1", State: "ok", Output: `{"type":"result","text":"好"}` + "\n" + run(hermesThoughts, "limit", "news-1")}}}
	if r := replyOf(chatReply{Host: "web-1", Kind: "hermes"}, req); r.Switch == nil || r.Switch.Why != "limit" || r.Text != "好" {
		t.Errorf("回复：%+v", r)
	}
	if r := readAgentRun("hermes", `{"type":"switch","model":" ","from":"a"}`); r.Switch != nil {
		t.Errorf("%+v", r.Switch)
	}
}

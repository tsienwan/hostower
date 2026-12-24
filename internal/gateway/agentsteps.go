package gateway

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/tsienwan/hostower/internal/kernel"
)

// 助手的一次运行：命令让各种助手按 JSON 输出过程（见 agents.go），这里统一读成“回复 + 一步一步的过程”。
// 过程里有思考、中途说的话、用过的工具（参数和结果）。各家给的不一样：
//   - Claude Code、Codex、Hermes 有思考（Claude 和 Codex 给的是摘要，Hermes 的在它自己的会话记录里，执行完才有）；
//   - Antigravity 只有工具；OpenClaw 只说用过哪些工具、用了几次。
//
// 过程不另外存：要看的时候从请求的输出里现读，会话里只记“有没有思考、用了几次工具”。

const (
	maxSteps     = 400
	maxStepText  = 12 << 10 // 一段思考、一次的参数
	maxStepOut   = 8 << 10  // 一次的结果：留开头和结尾
	maxStepTitle = 2 << 10
)

// agentStep 是过程里的一步。
type agentStep struct {
	Kind string `json:"kind"`           // think 思考；say 中途说的话；tool 用了一次工具
	Text string `json:"text,omitempty"` // think、say 的正文
	// 下面只有 tool 有。Act 是归好类的动作（见 toolActs），页面据此选图标和说法；认不出的留空，显示工具自己的名字。
	Act    string `json:"act,omitempty"`
	Tool   string `json:"tool,omitempty"`
	Title  string `json:"title,omitempty"` // 这一次做的是什么：命令、路径、搜索的词
	Args   string `json:"args,omitempty"`  // 其余的参数
	Output string `json:"output,omitempty"`
	Ms     int64  `json:"ms,omitempty"`
	State  string `json:"state,omitempty"` // running、failed；空表示做完了
	// Who、Face 只有找队友（Act 是 ask）才有：找的是哪个智能体。这时 Tool 是它的编号，Title 是问的话，Output 是它的回答。
	Who  string `json:"who,omitempty"`
	Face string `json:"face,omitempty"`

	id string
}

// agentRun 是一次运行读出来的结果。
type agentRun struct {
	Answer string      `json:"-"`
	Steps  []agentStep `json:"steps"`
	Tools  int         `json:"tools"`           // 用了几次工具
	Think  bool        `json:"think"`           // 有没有思考的内容
	Cut    bool        `json:"cut,omitempty"`   // 过程太长，中间省略了
	Asked  []string    `json:"asked,omitempty"` // 找过哪些队友（智能体的编号）
	// Switch 只有换了备用模型才有。
	Switch *modelSwitch `json:"switch,omitempty"`
}

// modelSwitch 说明一次回复不是用选定的模型答的：From 是选定的，Model 是最后答的那个（Hermes 的会话记录里写的）。
// 两个可能是同一个模型名、不同的供应商，所以各带着供应商。
type modelSwitch struct {
	From         string `json:"from"`
	FromProvider string `json:"fromProvider,omitempty"`
	Model        string `json:"model"`
	Provider     string `json:"provider,omitempty"`
	// Why 是选定的那个为什么没用上：limit 限流或额度用完、busy 服务出错或过载、login 登录或 Key 用不了、
	// missing 没有这个模型、net 连不上；空表示不知道。
	Why string `json:"why,omitempty"`
}

// switchWhy 把服务返回的状态码归成几类；归不进去的不说原因，不猜。
func switchWhy(code string) string {
	switch {
	case code == "net":
		return "net"
	case code == "429" || code == "402":
		return "limit"
	case code == "401" || code == "403":
		return "login"
	case code == "404":
		return "missing"
	case len(code) == 3 && code[0] == '5':
		return "busy"
	}
	return ""
}

// agentAnswer 从一次运行的输出里取出回复正文。认不出格式时原样返回，不丢内容。
func agentAnswer(kind, out string) string { return readAgentRun(kind, out).Answer }

// readAgentRun 读一次运行的输出。没运行完的也能读：读到哪里算哪里。
func readAgentRun(kind, out string) agentRun {
	out = strings.ReplaceAll(ansiRe.ReplaceAllString(out, ""), "\r\n", "\n")
	p := &runParser{ids: map[string]int{}, texts: map[string]int{}}
	if kind == "openclaw" {
		p.openclaw(out)
	} else {
		read := map[string]func([]byte){"claude": p.claude, "codex": p.codex, "agy": p.agy, "hermes": p.hermes}[kind]
		for _, line := range strings.Split(out, "\n") {
			if t := strings.TrimSpace(line); strings.HasPrefix(t, `{"`) && read != nil {
				// 太长被截断的半行读不出来，跳过。
				if json.Valid([]byte(t)) {
					read([]byte(t))
				}
				continue
			}
			p.raw = append(p.raw, line)
		}
	}
	return p.done()
}

type runParser struct {
	steps  []agentStep
	ids    map[string]int // 工具调用的编号 → 第几步
	texts  map[string]int // 一段分几次来的文字的编号 → 第几步
	answer string         // 最终的回复
	fail   []string       // 助手自己报的错
	raw    []string       // 不是 JSON 的行：没登录、找不到命令这些
	tools  int            // OpenClaw 自己报的次数
	cut    bool
	swap   *modelSwitch
}

func (p *runParser) add(s agentStep) int {
	if s.id != "" {
		p.ids[s.id] = len(p.steps)
	}
	p.steps = append(p.steps, s)
	return len(p.steps) - 1
}

// text 加一段思考或说的话。id 相同的接在一起（一段话分成很多小块来）。
func (p *runParser) text(kind, id, s string) {
	if i, ok := p.texts[id]; ok && id != "" && i == len(p.steps)-1 {
		p.steps[i].Text += s
		return
	}
	if strings.TrimSpace(s) != "" {
		p.texts[id] = p.add(agentStep{Kind: kind, Text: s})
	}
}

// use 是开始用一个工具，result 是它的结果。
func (p *runParser) use(id, name string, args any) {
	if _, ok := p.ids[id]; ok && id != "" {
		return
	}
	s := agentStep{Kind: "tool", Tool: name, Act: toolAct(name), State: "running", id: id}
	s.Title, s.Args = describeArgs(args)
	p.add(s)
}

func (p *runParser) result(id, out string, ms int64, failed bool) {
	i, ok := p.ids[id]
	if !ok {
		return
	}
	s := &p.steps[i]
	s.Output, s.Ms, s.State = out, ms, ""
	if failed {
		s.State = "failed"
	}
}

// done 收尾：最后说的那段话就是回复，不在过程里再出现一遍；太长的截短。
func (p *runParser) done() agentRun {
	last := func() *agentStep {
		if n := len(p.steps); n > 0 && p.steps[n-1].Kind == "say" {
			return &p.steps[n-1]
		}
		return nil
	}
	answer := strings.TrimSpace(p.answer)
	if s := last(); s != nil && answer == "" && len(p.fail) == 0 {
		answer = strings.TrimSpace(s.Text)
	}
	if s := last(); s != nil && answer != "" && strings.HasSuffix(squash(answer), squash(s.Text)) {
		p.steps = p.steps[:len(p.steps)-1]
	}
	if answer == "" {
		answer = strings.TrimSpace(strings.Join(p.fail, "\n"))
	}
	if answer == "" {
		lines := slices.DeleteFunc(p.raw, func(l string) bool { return sessionIDRe.MatchString(l) })
		answer = strings.TrimSpace(strings.Join(lines, "\n"))
	}
	r := agentRun{Answer: clipBytes(answer, maxReplyBytes), Steps: []agentStep{}, Tools: p.tools, Cut: p.cut, Switch: p.swap}
	for _, s := range p.steps {
		s.Text, s.Args = clipStep(s.Text), clipStep(s.Args)
		s.Title, s.Output = clipMiddle(s.Title, maxStepTitle), clipMiddle(strings.Trim(s.Output, "\n"), maxStepOut)
		if s.Kind == "tool" && p.tools == 0 {
			r.Tools++
		}
		r.Think = r.Think || s.Kind == "think"
		if s.Act == "ask" && !slices.Contains(r.Asked, s.Tool) {
			r.Asked = append(r.Asked, s.Tool)
		}
		r.Steps = append(r.Steps, s)
	}
	if n := len(r.Steps); n > maxSteps {
		r.Steps, r.Cut = slices.Delete(r.Steps, maxSteps/2, n-maxSteps/2), true
	}
	return r
}

// ---------- 各家的格式 ----------

// decodeEvent 读一行事件。个别字段的类型和这里写的不一样时照样用读得出来的部分，不丢掉整行。
func decodeEvent(line []byte, e any) bool {
	err := json.Unmarshal(line, e)
	var wrong *json.UnmarshalTypeError
	return err == nil || errors.As(err, &wrong)
}

// claude -p --output-format stream-json --verbose：一行一个事件。助手的每一块内容（思考、文字、用工具）单独一行，
// 工具的结果在 user 那一行里，最后一行 result 是回复。
func (p *runParser) claude(line []byte) {
	var e struct {
		Type, Subtype string
		Message       struct {
			Content json.RawMessage
		}
		Parent  string `json:"parent_tool_use_id"`
		Result  string
		IsError bool `json:"is_error"`
		Errors  []string
	}
	if !decodeEvent(line, &e) {
		return
	}
	if e.Type == "result" {
		p.answer = e.Result
		if e.Result == "" {
			p.fail = append(p.fail, e.Errors...)
			if len(e.Errors) == 0 && e.IsError {
				p.fail = append(p.fail, e.Subtype)
			}
		}
		return
	}
	var blocks []struct {
		Type, Thinking, Text, ID, Name string
		Input                          map[string]any
		ToolUseID                      string `json:"tool_use_id"`
		Content                        json.RawMessage
		IsError                        bool `json:"is_error"`
	}
	if (e.Type != "assistant" && e.Type != "user") || json.Unmarshal(e.Message.Content, &blocks) != nil {
		return
	}
	for _, b := range blocks {
		switch {
		case b.Type == "tool_result":
			p.result(b.ToolUseID, contentText(b.Content), 0, b.IsError)
		case e.Type != "assistant":
		case b.Type == "thinking":
			p.text("think", "", b.Thinking)
		case b.Type == "text" && e.Parent == "": // 子助手说的话在它那次调用的结果里
			p.text("say", "", b.Text)
		case b.Type == "tool_use":
			p.use(b.ID, b.Name, b.Input)
		}
	}
}

// codex exec --json：item.started、item.completed 各带一项内容，最后一条 agent_message 是回复。
func (p *runParser) codex(line []byte) {
	var e struct {
		Type    string
		Message string
		Error   struct{ Message string }
		Item    struct {
			ID, Type, Text, Command, Status, Server, Tool, Query, Message string
			Output                                                        string `json:"aggregated_output"`
			ExitCode                                                      *int   `json:"exit_code"`
			Arguments                                                     any
			Result                                                        struct{ Content json.RawMessage }
			Error                                                         *struct{ Message string }
			Action                                                        struct{ Query, URL string }
			Changes                                                       []struct{ Path, Kind string }
			Items                                                         []struct {
				Text      string
				Completed bool
			}
		}
	}
	if !decodeEvent(line, &e) {
		return
	}
	it := &e.Item
	switch {
	case e.Type == "turn.failed":
		p.fail = append(p.fail, e.Error.Message)
	case e.Type == "error":
		p.fail = append(p.fail, e.Message)
	}
	if !strings.HasPrefix(e.Type, "item.") {
		return
	}
	end := e.Type == "item.completed"
	failed := it.Status == "failed" || it.Status == "declined"
	switch it.Type {
	case "reasoning":
		if end {
			p.text("think", "", it.Text)
		}
	case "agent_message":
		if end {
			p.text("say", "", it.Text)
		}
	case "command_execution":
		p.use(it.ID, "command_execution", map[string]any{"command": unwrapShell(it.Command)})
		if end {
			p.result(it.ID, it.Output, 0, failed)
		}
	case "file_change":
		var paths []string
		for _, c := range it.Changes {
			paths = append(paths, c.Path)
		}
		p.use(it.ID, "file_change", map[string]any{"path": strings.Join(paths, "\n")})
		if end {
			p.result(it.ID, "", 0, failed)
		}
	case "mcp_tool_call":
		p.use(it.ID, "mcp__"+it.Server+"__"+it.Tool, it.Arguments)
		if end {
			out := contentText(it.Result.Content)
			if it.Error != nil {
				out = it.Error.Message
			}
			p.result(it.ID, out, 0, failed || it.Error != nil)
		}
	case "web_search":
		p.use(it.ID, "web_search", nil)
		if end {
			// 开始时还没有搜索的词，做完才有。
			p.steps[p.ids[it.ID]].Title = cmp.Or(it.Query, it.Action.Query, it.Action.URL)
			p.result(it.ID, "", 0, failed)
		}
	case "todo_list":
		var b strings.Builder
		for _, x := range it.Items {
			b.WriteString(map[bool]string{true: "[x] ", false: "[ ] "}[x.Completed] + x.Text + "\n")
		}
		p.use(it.ID, "todo_list", nil)
		p.result(it.ID, b.String(), 0, false)
	}
}

// agy -p --output-format stream-json：step_update 按 step_index 更新一步，result 是回复。
func (p *runParser) agy(line []byte) {
	var e struct {
		Event string
		Step  struct {
			Index    int    `json:"step_index"`
			Type     string `json:"step_type"`
			State    string
			Delta    string  `json:"text_delta"`
			Seconds  float64 `json:"duration_seconds"`
			ToolName string  `json:"tool_name"`
			Tool     struct {
				Parameters map[string]any
				Output     any
				Error      any
			} `json:"tool_info"`
		} `json:"step_update"`
		Result struct {
			Status, Response string
			Error            any
		}
	}
	if !decodeEvent(line, &e) {
		return
	}
	id := fmt.Sprint(e.Step.Index)
	switch {
	case e.Event == "result":
		p.answer = e.Result.Response
		if e.Result.Error != nil {
			p.fail = append(p.fail, plainText(e.Result.Error))
		}
	case e.Event != "step_update":
	case e.Step.Type == "agent_response":
		p.text("say", id, e.Step.Delta)
	case e.Step.Type == "tool":
		p.use(id, e.Step.ToolName, e.Step.Tool.Parameters)
		if e.Step.State != "ACTIVE" {
			out, bad := plainText(e.Step.Tool.Output), plainText(e.Step.Tool.Error)
			if bad != "" {
				out = bad
			}
			p.result(id, out, int64(e.Step.Seconds*1000), bad != "" || e.Step.State != "DONE")
		}
	}
}

// hermes chat --format stream-json：text 是一小块一小块的文字，tool_use、tool_result 成对，result 是回复。
// 思考不在这份输出里：执行完由 hermesThoughts 从它的会话记录里取出来，一行一段，ids 是这一段之后用的工具。
// 换了备用模型时后面还有一行 switch。
func (p *runParser) hermes(line []byte) {
	var e struct {
		Type, Text, Name, Output, Error string
		ID                              string `json:"tool_call_id"`
		Input                           map[string]any
		Ms                              int64 `json:"duration_ms"`
		IsError                         bool  `json:"is_error"`
		IDs                             []string
		Model, Provider, From, Why      string
		FromProvider                    string
	}
	if !decodeEvent(line, &e) {
		return
	}
	switch e.Type {
	case "switch":
		// 名字只拿来显示：用命令设的备用模型，名字里可能有空格、中文，换到它也要说。
		if from, model := clipName(e.From), clipName(e.Model); from != "" && model != "" {
			p.swap = &modelSwitch{From: from, FromProvider: clipName(e.FromProvider), Model: model, Provider: clipName(e.Provider), Why: switchWhy(e.Why)}
		}
	case "text":
		p.text("say", "text", e.Text)
	case "tool_use":
		if e.ID == "" {
			e.ID = e.Name
			delete(p.ids, e.ID) // 没有编号时按名字对，同名的后一次算新的
		}
		p.use(e.ID, e.Name, e.Input)
		if s := &p.steps[len(p.steps)-1]; s.id == e.ID && s.Act == "run" {
			if who, text := teamAsk(s.Title); who != "" {
				s.Act, s.Tool, s.Title, s.Args = "ask", who, text, ""
			}
		}
	case "tool_result":
		if e.ID == "" {
			e.ID = e.Name
		}
		out, failed := hermesOutput(e.Output), e.IsError
		if i, ok := p.ids[e.ID]; ok && p.steps[i].Act == "ask" {
			var r struct {
				Code int `json:"exit_code"`
			}
			json.Unmarshal([]byte(e.Output), &r)
			out, failed = strings.TrimSpace(teamNoiseRe.ReplaceAllString(out, "")), failed || r.Code != 0
		}
		p.result(e.ID, out, e.Ms, failed)
	case "result":
		p.answer = e.Text
		if e.Error != "" {
			p.fail = append(p.fail, e.Error)
		}
	case "reasoning":
		if strings.TrimSpace(e.Text) == "" {
			return
		}
		at := len(p.steps)
		if n := len(p.steps); len(e.IDs) == 0 && n > 0 && p.steps[n-1].Kind == "say" {
			at-- // 最后一段思考在回复前面
		}
		for _, id := range e.IDs {
			if i, ok := p.ids[id]; ok {
				at = i
				if i > 0 && p.steps[i-1].Kind == "say" {
					at-- // 先想，再说一句，再用工具
				}
				break
			}
		}
		p.steps = slices.Insert(p.steps, at, agentStep{Kind: "think", Text: e.Text})
		for id, i := range p.ids {
			if i >= at {
				p.ids[id] = i + 1
			}
		}
	}
}

// openclaw agent exec --json：整个输出里有一份 JSON（前后可能有日志），只说用过哪些工具、一共几次。
func (p *runParser) openclaw(out string) {
	var e struct {
		Status   string
		Final    string
		Payloads []struct{ Text string }
		Error    struct{ Message string }
		Summary  struct {
			Calls int
			Tools []string
			Ms    int64 `json:"totalToolTimeMs"`
		} `json:"toolSummary"`
	}
	at, size := -1, 0
	for i := 0; i < len(out); {
		if out[i] == '{' && (i == 0 || out[i-1] == '\n') {
			dec := json.NewDecoder(strings.NewReader(out[i:]))
			if v := e; dec.Decode(&v) == nil && v.Status != "" {
				e, at, size = v, i, int(dec.InputOffset())
				break
			}
		}
		n := strings.IndexByte(out[i:], '\n')
		if n < 0 {
			break
		}
		i += n + 1
	}
	if at < 0 {
		p.raw = strings.Split(out, "\n")
		return
	}
	p.answer = e.Final
	if p.answer == "" {
		for _, x := range e.Payloads {
			p.answer = strings.TrimSpace(p.answer + "\n\n" + x.Text)
		}
	}
	if e.Error.Message != "" {
		p.fail = append(p.fail, e.Error.Message)
	}
	for _, name := range e.Summary.Tools {
		p.add(agentStep{Kind: "tool", Tool: name, Act: toolAct(name)})
	}
	p.tools = e.Summary.Calls
	p.raw = strings.Split(out[:at]+out[at+size:], "\n")
}

// ---------- 工具的名字、参数和结果 ----------

// toolActs 把各家的工具名归成几类动作。名字先去掉大小写和分隔符再比。
var toolActs = func() map[string]string {
	m := map[string]string{}
	for act, names := range map[string]string{
		"run":    "bash shell terminal exec commandexecution runcommand runshellcommand execcommand executecode powershell process codeexecution bashoutput",
		"read":   "read readfile viewfile viewfileoutline notebookread view readmanyfiles visionanalyze",
		"list":   "ls listdir listdirectory",
		"edit":   "edit write writefile multiedit applypatch patch notebookedit filechange replace replacefilecontent multireplacefilecontent writetofile createfile editfile",
		"search": "grep glob searchfiles grepsearch findbyname codebasesearch filesearch",
		"web":    "websearch webfetch webextract readurlcontent searchweb googlewebsearch webcrawl",
		"task":   "task agent delegatetask invokesubagent sessionsspawn",
		"plan":   "todowrite todo todolist updateplan exitplanmode taskcreate taskupdate",
	} {
		for _, n := range strings.Fields(names) {
			m[n] = act
		}
	}
	return m
}()

func toolAct(name string) string {
	key := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
	if act, ok := toolActs[key]; ok {
		return act
	}
	if strings.HasPrefix(name, "browser_") {
		return "web"
	}
	return ""
}

// 参数里最能说明“这一次做的是什么”的那一项，按先后找。
var titleKeys = []string{"command", "cmd", "commandline", "code", "pattern", "query", "url", "urls",
	"file_path", "filepath", "path", "absolutepath", "targetfile", "directorypath", "notebook_path", "goal", "description", "prompt", "task", "name"}

// describeArgs 把参数分成一句“做的是什么”和其余的参数。
func describeArgs(args any) (title, rest string) {
	m, ok := args.(map[string]any)
	if !ok {
		return "", plainText(args)
	}
	low := map[string]string{}
	keys := make([]string, 0, len(m))
	for k := range m {
		low[strings.ToLower(k)] = k
		keys = append(keys, k)
	}
	slices.Sort(keys)
	used := ""
	for _, want := range titleKeys {
		if k, ok := low[want]; ok {
			if s := strings.TrimSpace(plainText(m[k])); s != "" {
				title, used = s, k
				break
			}
		}
	}
	var b strings.Builder
	for _, k := range keys {
		s := strings.TrimRight(plainText(m[k]), "\n")
		if k == used || s == "" || k == "description" && slices.Index(titleKeys, strings.ToLower(used)) < 3 {
			continue // 命令已经写全了，不用再附一句说明
		}
		if strings.Contains(s, "\n") {
			b.WriteString(k + ":\n" + s + "\n")
		} else {
			b.WriteString(k + ": " + s + "\n")
		}
	}
	return title, strings.TrimRight(b.String(), "\n")
}

// plainText 把一个值写成给人看的文字：字符串原样，一组字符串一行一个，别的写成 JSON。
func plainText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []any:
		var lines []string
		for _, e := range x {
			s, ok := e.(string)
			if !ok {
				return compactJSON(v)
			}
			lines = append(lines, s)
		}
		return strings.Join(lines, "\n")
	}
	return compactJSON(v)
}

func compactJSON(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if enc.Encode(v) != nil {
		return ""
	}
	return strings.TrimSpace(b.String())
}

// contentText 取工具结果里的文字：可能就是一个字符串，也可能是一组内容块（图片这些只写类型）。
func contentText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []struct{ Type, Text string }
	if json.Unmarshal(raw, &blocks) != nil {
		return ""
	}
	var out []string
	for _, b := range blocks {
		if b.Text == "" && b.Type != "text" {
			b.Text = "[" + b.Type + "]"
		}
		out = append(out, b.Text)
	}
	return strings.Join(out, "\n")
}

// hermesOutput 取 Hermes 工具结果里的正文：它的工具多半返回一个 JSON 对象，正文在其中一项里。
func hermesOutput(s string) string {
	var m map[string]any
	if json.Unmarshal([]byte(s), &m) != nil {
		return s
	}
	var parts []string
	for _, k := range []string{"content", "output", "stdout", "result", "diff", "error", "stderr"} {
		if t := strings.TrimSpace(plainText(m[k])); t != "" {
			parts = append(parts, t)
		}
	}
	if len(parts) == 0 {
		return s
	}
	return strings.Join(parts, "\n")
}

var (
	// teamAskRe 认出智能体找队友的那条命令（见 teamNote）。
	teamAskRe = regexp.MustCompile(`^(?:\S*/)?hermes\s+(?:-p|--profile)[\s=]+["']?([a-z0-9][a-z0-9-]{0,39})["']?\s+chat\s`)
	// teamDocRe 取出 <<EOF 后面的正文；开头那句“来自队友「某某」：”是说给队友听的，页面上不用再写。
	teamDocRe  = regexp.MustCompile(`(?s)<<-?\s*["']?\w+["']?[^\n]*\n(.*?)\n?\s*\w+\s*$`)
	teamFromRe = regexp.MustCompile(`^\s*来自队友「[^」\n]*」[：:]\s*`)
	// teamNoiseRe 是 Hermes 夹在回答前后的几行说明：接着哪个会话、会话还是空的、会话编号。
	teamNoiseRe = regexp.MustCompile(`(?m)^(?:↪ |↻ |(?i:session(?:[_ ]id)?:)|Session \S+ found but has no messages\.).*\n?`)
)

// teamAsk 看一条终端命令是不是在找队友：返回队友的编号和说的话。
func teamAsk(cmd string) (who, text string) {
	m := teamAskRe.FindStringSubmatch(strings.TrimSpace(cmd))
	if m == nil {
		return "", ""
	}
	if d := teamDocRe.FindStringSubmatch(cmd); d != nil {
		return m[1], strings.TrimSpace(teamFromRe.ReplaceAllString(d[1], ""))
	}
	return m[1], ""
}

var shellRe = regexp.MustCompile(`^(?:/\S*/)?(?:ba|z)?sh -l?c (?s:(.+))$`)

// unwrapShell 去掉 Codex 在命令外面套的那层 bash -lc '…'，只留它真正要跑的命令。
func unwrapShell(c string) string {
	m := shellRe.FindStringSubmatch(c)
	if m == nil {
		return c
	}
	s := m[1]
	if n := len(s); n >= 2 && s[0] == '\'' && s[n-1] == '\'' {
		return strings.ReplaceAll(s[1:n-1], `'\''`, `'`)
	}
	if n := len(s); n >= 2 && s[0] == '"' && s[n-1] == '"' {
		return strings.NewReplacer(`\"`, `"`, `\\`, `\`, `\$`, `$`, "\\`", "`").Replace(s[1 : n-1])
	}
	return s
}

// squash 去掉空白，用来比较两段话是不是同一段。
func squash(s string) string { return strings.Join(strings.Fields(s), "") }

func clipStep(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxStepText {
		return s
	}
	return strings.ToValidUTF8(s[:maxStepText], "") + "…"
}

// clipMiddle 太长时留开头和结尾。
func clipMiddle(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n*2/3], "") + "\n…\n" + strings.ToValidUTF8(s[len(s)-n/3:], "")
}

// ---------- 接口 ----------

// agentKindOf 是这个请求在运行哪种助手；不是助手任务时为空。
func agentKindOf(snippet string) string {
	kind, ok := strings.CutPrefix(snippet, "agent:")
	if !ok {
		return ""
	}
	kind, _, _ = strings.Cut(kind, "/") // 后面跟着的是哪个智能体
	if _, ok := agentSpecs[kind]; !ok {
		return ""
	}
	return kind
}

// requestSteps 是一次助手运行的过程：思考、中途说的话、用过的工具。正在运行的也能看，读到哪里算哪里。
func (s *Server) requestSteps(w http.ResponseWriter, r *http.Request) {
	req, err := s.chatRequest(r.PathValue("id"))
	if err != nil {
		writeErr(w, 404, "请求不存在")
		return
	}
	kind, host := agentKindOf(req.Snippet), r.URL.Query().Get("host")
	i := slices.IndexFunc(req.Targets, func(t *kernel.Target) bool { return t.Host == host })
	if kind == "" || i < 0 {
		writeErr(w, 404, "这不是助手的任务")
		return
	}
	t := req.Targets[i]
	run := readAgentRun(kind, t.Output)
	run.Cut = run.Cut || t.Truncated
	if t.State != "running" {
		// 停掉或出错时，最后那一步没有等到结果，不再显示成正在做。
		for i := range run.Steps {
			if run.Steps[i].State == "running" {
				run.Steps[i].State = "failed"
			}
		}
	}
	for i, st := range run.Steps {
		if st.Act == "ask" {
			if c, err := s.crewCard(host, kind, st.Tool); err == nil && c != nil {
				run.Steps[i].Who, run.Steps[i].Face = c.Name, c.Face
			}
		}
	}
	writeJSON(w, 200, map[string]any{"kind": kind, "answer": run.Answer, "steps": run.Steps, "tools": run.Tools, "think": run.Think, "cut": run.Cut, "asked": run.Asked})
}

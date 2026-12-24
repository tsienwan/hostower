package gateway

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/snippet"
)

// 一个助手现在能用哪些模型、每个模型认哪几档思考强度：问它自己，不靠猜。
//   - 读取就是一条普通的命令请求（SubmitCommand，L1），由看页面的人发起、照常审批和审计；命令是固定的，不带用户输入。
//   - Codex、Antigravity、OpenClaw、Hermes 都能按登录的账号报出清单，会话里就只能选清单里有的（Open 为假）。
//     Claude Code 没有列模型的命令，在面板上配了别家供应商的 Codex 也只认内置清单：这两种按公开的模型目录列，模型名可以自己输（Open 为真）。
//   - 结果按“主机 + 助手”存一份，配置过模型或过了一阵由页面重新读。没读到时留着上一次的，另外记下原因。
//   - 命令只挑要用的几个字段打印：账号邮箱、API Key 这些不进输出。

type capModel struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Efforts 是这个模型能选的思考强度（面板上的叫法）；空列表表示调不了，null 表示助手没报出来。
	Efforts []string `json:"efforts"`
}

type capProvider struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Expired bool       `json:"expired,omitempty"` // 登录过期，要重新登录
	Auth    string     `json:"auth,omitempty"`    // 怎么接上的：key 填的 API Key，login 账号或订阅登录，own 自己加的接口，free 不用登录的试用；空表示看不出来
	Models  []capModel `json:"models"`
}

// capsV 是存着的清单的版本：读取的办法变了就加一，旧的不再用，页面会重新读。
const capsV = 3

type agentCaps struct {
	V int `json:"v"`
	// Open：清单来自公开的模型目录，不是助手报的，模型名可以自己输。
	Open bool `json:"open,omitempty"`
	// Login 是 in（登录了）、out（没登录）；空表示看不出来。Account 是登录方式或订阅，例如 ChatGPT、max。
	Login   string `json:"login,omitempty"`
	Account string `json:"account,omitempty"`
	// Provider、Model 是它自己设置里用的；空表示没设或看不出来。
	Provider  string        `json:"provider,omitempty"`
	Model     string        `json:"model,omitempty"`
	Providers []capProvider `json:"providers"`
	// Follow 是不指定模型时能选的思考强度。
	Follow []string `json:"follow"`
	// Fallback 是 Hermes 自己的备用模型，没有这一项表示读不出来；Bots 是它的智能体现在各自的（智能体的编号 → 备用模型）。
	Fallback *capChain            `json:"fallback,omitempty"`
	Bots     map[string]*capChain `json:"bots,omitempty"`
}

// find 找一个现在能用的模型：登录过期的供应商不算。provider 空表示不分供应商。
func (c *agentCaps) find(provider, model string) *capModel {
	for i := range c.Providers {
		if provider != "" && c.Providers[i].ID != provider || c.Providers[i].Expired {
			continue
		}
		for j := range c.Providers[i].Models {
			if c.Providers[i].Models[j].ID == model {
				return &c.Providers[i].Models[j]
			}
		}
	}
	return nil
}

// ---------- 读取的命令 ----------

var (
	//go:embed probe/hermes.py
	hermesProbe string
	//go:embed probe/openclaw.mjs
	openclawProbe string
)

// capsCommand 渲染读取一个助手能用的模型的命令。container 非空时在容器里读。
func capsCommand(kind, container string) (string, error) {
	if container != "" {
		user, ok := agentContainerUser[kind]
		if !ok {
			return "", errors.New(agentSpecs[kind].title + " 没有容器版")
		}
		if !apps.InstanceRe.MatchString(container) {
			return "", errors.New("容器实例名不对")
		}
		cmd := containerUp(container) + "cat ~/.hostower/apps/" + container + "/config.json 2>/dev/null; docker exec "
		if user != "" {
			cmd += "-u " + user + " "
		}
		cmd += container + " "
		if kind == "hermes" {
			return cmd + "timeout 90 /opt/hermes/.venv/bin/python -c " + snippet.Quote(chainScript+hermesProbe), nil
		}
		return cmd + `sh -c 'exec timeout 90 node --input-type=module -e "$0" "$(command -v openclaw)"' ` + snippet.Quote(openclawProbe), nil
	}
	switch kind {
	case "claude":
		return `cat ~/.hostower/apps/claude-code*/config.json 2>/dev/null; ` +
			`echo '@model'; grep -ohE '"model": *"[^"]*"' ~/.claude/settings.json 2>/dev/null; ` +
			`echo '@auth'; ` + agentPath + `claude auth status --json | grep -oE '"(loggedIn|authMethod|apiProvider|subscriptionType)": *("[^"]*"|true|false)'; ` +
			agentPath + `command -v claude >/dev/null || { echo 'hostower: 这台主机上没有 claude 命令'; exit 3; }`, nil
	case "codex":
		return `cat ~/.hostower/apps/codex*/config.json 2>/dev/null; ` +
			`echo '@model'; f="$(ls -d ~/.hostower/apps/codex*/home/config.toml ~/.codex/config.toml 2>/dev/null | head -n 1)"; [ -z "$f" ] || grep -E '^(model|model_provider) *=' "$f"; ` +
			`echo '@auth'; ` + agentPath + `codex login status 2>&1 | head -n 1 | cut -d- -f1; ` +
			`echo '@models'; ` + agentPath + `timeout 60 codex debug models | grep -oE '"(slug|display_name|visibility|effort)": *"[^"]*"'`, nil
	case "agy":
		return agentPath + "timeout 60 agy models", nil
	case "openclaw":
		return `cat ~/.hostower/apps/openclaw/config.json 2>/dev/null; ` +
			`b="$HOME/.hostower/npm/bin/openclaw"; [ -e "$b" ] || b="$(` + agentPath + `command -v openclaw)"; [ -n "$b" ] || { echo 'hostower: 这台主机上没有 openclaw 命令'; exit 3; }; ` +
			`n=; [ -r ~/.hostower/apps/openclaw/nodebin ] && read -r n < ~/.hostower/apps/openclaw/nodebin; ` +
			`PATH="${n:+$n:}$PATH" timeout 90 node --input-type=module -e ` + snippet.Quote(openclawProbe) + ` "$b"`, nil
	case "hermes":
		return hermesPython(snippet.Quote(chainScript + hermesProbe)), nil
	}
	return "", errors.New("不认识的 AI 编程助手")
}

// hermesPython 渲染在直接装在主机上的 Hermes 的 Python 环境里运行一段代码的命令；script 是加好引号的代码。
// 那个环境每次更新会换地方，由它的启动脚本找：借标准库的 timeit 在里面跑一次。早先的版本没有 --run-module，环境固定在 venv 里。
func hermesPython(script string) string {
	return `s=` + script + `; h="$(` + agentPath + `command -v hermes)"; [ -n "$h" ] || { echo 'hostower: 这台主机上没有 hermes 命令'; exit 3; }; cd /; ` +
		`if grep -qs -e --run-module "$h"; then timeout 90 "$h" --run-module timeit -n 1 -r 1 "$s"; ` +
		`else timeout 90 "$HOME/.hermes/hermes-agent/venv/bin/python" -c "$s"; fi`
}

// ---------- 解析 ----------

var (
	capFieldRe = regexp.MustCompile(`^"(\w+)": *(?:"([^"]*)"|(true|false))$`)
	tomlLineRe = regexp.MustCompile(`^(model|model_provider) *= *["']([^"']*)["']`)
)

const (
	maxCapProviders = 60
	maxCapModels    = 600 // 每个供应商
)

// parseCaps 从读取命令的输出里取出清单。
func (s *Server) parseCaps(ctx context.Context, kind, out string) (*agentCaps, error) {
	out = strings.ReplaceAll(ansiRe.ReplaceAllString(out, ""), "\r", "")
	c := &agentCaps{V: capsV}
	// 面板上给它配的供应商和模型（config.json 的一行）。
	conf := map[string]string{}
	sect, parts := "", map[string][]string{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		var rec struct {
			Instance string            `json:"instance"`
			Config   map[string]string `json:"config"`
		}
		switch {
		case line == "@model" || line == "@auth" || line == "@models":
			sect = line
		case strings.HasPrefix(line, "@caps "):
			parts["@caps"] = append(parts["@caps"], strings.TrimPrefix(line, "@caps "))
		case strings.HasPrefix(line, `{"instance":`) && json.Unmarshal([]byte(line), &rec) == nil:
			if len(conf) == 0 {
				conf = rec.Config
			}
		case line != "":
			parts[sect] = append(parts[sect], line)
		}
	}
	bad := errors.New("看不懂它给出的模型清单")
	switch kind {
	case "claude":
		s.claudeCaps(ctx, c, conf, parts)
	case "codex":
		if p := conf["provider"]; p != "" && p != "openai" {
			c.Login = "in"
			s.catalogCaps(ctx, c, kind, p, conf["model"])
			break
		}
		if !codexCaps(c, parts) {
			return nil, bad
		}
	case "agy":
		if !agyCaps(c, parts[""]) {
			return nil, bad
		}
	case "openclaw", "hermes":
		if len(parts["@caps"]) == 0 {
			return nil, bad
		}
		raw := []byte(parts["@caps"][len(parts["@caps"])-1])
		if kind == "hermes" && !s.hermesCaps(ctx, c, raw) || kind == "openclaw" && !openclawCaps(c, raw, conf["provider"]) {
			return nil, bad
		}
	}
	c.tidy(kind)
	return c, nil
}

// tidy 去掉不合规则的名字，把档位换成面板上的叫法、从浅到深排好，正在用的供应商放在最前面，算出不指定模型时能选的档位。
func (c *agentCaps) tidy(kind string) {
	spec := agentSpecs[kind]
	level := map[string]string{}
	for l, own := range spec.efforts {
		level[own] = l
	}
	providers := []capProvider{}
	for _, p := range c.Providers {
		if len(providers) >= maxCapProviders || p.ID != "" && !apps.ValidModel(p.ID) {
			continue
		}
		models := []capModel{}
		for _, m := range p.Models {
			if len(models) >= maxCapModels || !apps.ValidModel(m.ID) {
				continue
			}
			if m.Name = clipName(m.Name); m.Name == m.ID {
				m.Name = ""
			}
			if m.Efforts != nil {
				has := map[string]bool{}
				for _, e := range m.Efforts {
					has[level[e]] = true
				}
				m.Efforts = []string{}
				for _, l := range effortLevels {
					if has[l] {
						m.Efforts = append(m.Efforts, l)
					}
				}
			}
			models = append(models, m)
		}
		p.Name, p.Models = clipName(p.Name), models
		if !slices.Contains([]string{"key", "login", "own", "free"}, p.Auth) {
			p.Auth = ""
		}
		if p.ID == c.Provider && c.Provider != "" {
			providers = append([]capProvider{p}, providers...)
		} else {
			providers = append(providers, p)
		}
	}
	c.Providers = providers
	c.Follow = c.follow(kind)
}

func clipName(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	return s
}

// follow 算不指定模型时能选的档位：知道它自己设的是哪个模型就按那个；Claude Code、Codex 没设时用的是清单里的第一个；
// 别的说不准，只给每个模型都认的。
func (c *agentCaps) follow(kind string) []string {
	if c.Model != "" {
		if m := c.find(c.Provider, c.Model); m != nil && m.Efforts != nil {
			return m.Efforts
		}
		return []string{}
	}
	var out []string
	for _, p := range c.Providers {
		for _, m := range p.Models {
			if (kind == "claude" || kind == "codex") && m.Efforts != nil {
				return m.Efforts
			}
			if len(m.Efforts) == 0 {
				continue
			}
			if out == nil {
				out = slices.Clone(m.Efforts)
				continue
			}
			out = slices.DeleteFunc(out, func(l string) bool { return !slices.Contains(m.Efforts, l) })
		}
	}
	if out == nil {
		return []string{}
	}
	return out
}

func capFields(lines []string) map[string]string {
	out := map[string]string{}
	for _, l := range lines {
		if m := capFieldRe.FindStringSubmatch(l); m != nil && out[m[1]] == "" {
			out[m[1]] = m[2] + m[3]
		}
	}
	return out
}

func (s *Server) claudeCaps(ctx context.Context, c *agentCaps, conf map[string]string, parts map[string][]string) {
	auth := capFields(parts["@auth"])
	switch auth["loggedIn"] {
	case "true":
		c.Login = "in"
	case "false":
		c.Login = "out"
	}
	provider, model := conf["provider"], conf["model"]
	if provider == "" {
		provider = "anthropic"
		c.Account = auth["subscriptionType"]
	} else {
		c.Login = "in"
	}
	if model == "" {
		model = capFields(parts["@model"])["model"]
	}
	s.catalogCaps(ctx, c, "claude", provider, model)
}

// catalogCaps 按公开的模型目录列一个供应商的模型，用在助手自己报不出清单的时候。
func (s *Server) catalogCaps(ctx context.Context, c *agentCaps, kind, provider, model string) {
	c.Open, c.Provider, c.Model = true, provider, model
	p := capProvider{ID: provider, Name: apps.ProviderTitle(kind, provider)}
	names := s.appModels.Choices(ctx, kind)[provider]
	if model != "" && !slices.Contains(names, model) {
		names = append([]string{model}, names...)
	}
	for _, n := range names {
		m := capModel{ID: n, Efforts: []string{}}
		// Claude Code 只对 Anthropic 自家的模型送思考强度；Codex 只对它内置清单里的送。换成别家供应商就调不了。
		if kind == "claude" && provider == "anthropic" {
			if info, ok := s.appModels.Model(ctx, kind, provider, n); ok {
				m.Efforts = append(m.Efforts, info.Efforts...)
			} else {
				m.Efforts = nil
			}
		}
		p.Models = append(p.Models, m)
	}
	if provider != "anthropic" {
		p.Auth = "key" // 别家供应商只能填 API Key 接
	}
	c.Providers = []capProvider{p}
}

func codexCaps(c *agentCaps, parts map[string][]string) bool {
	for _, l := range parts["@model"] {
		if m := tomlLineRe.FindStringSubmatch(l); m != nil && m[1] == "model" && c.Model == "" {
			c.Model = m[2]
		}
	}
	auth, key := strings.ToLower(strings.Join(parts["@auth"], " ")), ""
	switch {
	case strings.Contains(auth, "not logged in"):
		c.Login = "out"
	case strings.Contains(auth, "chatgpt"):
		c.Login, c.Account = "in", "ChatGPT"
	case strings.Contains(auth, "logged in"):
		c.Login, key = "in", "key"
	}
	// 每个模型依次是 slug、display_name、各档 effort、visibility；清单里标了 hide 的不给选。
	c.Provider = "openai"
	p := capProvider{ID: "openai", Name: "OpenAI", Auth: key}
	hidden := false
	flush := func() {
		if n := len(p.Models); n > 0 && hidden {
			p.Models = p.Models[:n-1]
		}
		hidden = false
	}
	for _, l := range parts["@models"] {
		f := capFieldRe.FindStringSubmatch(l)
		if f == nil {
			continue
		}
		if f[1] == "slug" {
			flush()
			p.Models = append(p.Models, capModel{ID: f[2], Efforts: []string{}})
			continue
		}
		if len(p.Models) == 0 {
			continue
		}
		m := &p.Models[len(p.Models)-1]
		switch f[1] {
		case "display_name":
			m.Name = f[2]
		case "effort":
			m.Efforts = append(m.Efforts, f[2])
		case "visibility":
			hidden = f[2] != "list"
		}
	}
	flush()
	c.Providers = []capProvider{p}
	return len(p.Models) > 0
}

// agyCaps 解析 agy models：每行“模型名<Tab>显示名”，同一个模型的每一档各占一行，档位接在模型名后面。
// 收成一个模型几档：运行时用不带后缀的名字加 --effort。
func agyCaps(c *agentCaps, lines []string) bool {
	p := capProvider{ID: "", Name: "Antigravity"}
	at := map[string]int{}
	for _, l := range lines {
		id, name, ok := strings.Cut(l, "\t")
		if !ok || !apps.ValidModel(id) {
			continue
		}
		effort := ""
		if i := strings.LastIndex(id, "-"); i > 0 && slices.Contains(effortLevels, id[i+1:]) && strings.HasSuffix(name, ")") {
			effort, id = id[i+1:], id[:i]
			name = strings.TrimSpace(name[:strings.LastIndex(name, "(")])
		}
		j, seen := at[id]
		if !seen {
			j = len(p.Models)
			at[id] = j
			p.Models = append(p.Models, capModel{ID: id, Name: name, Efforts: []string{}})
		}
		if effort != "" {
			p.Models[j].Efforts = append(p.Models[j].Efforts, effort)
		}
	}
	c.Login, c.Providers = "in", []capProvider{p}
	return len(p.Models) > 0
}

func openclawCaps(c *agentCaps, raw []byte, panel string) bool {
	var list []struct {
		Key, Name string
		Efforts   []string
		On        bool
	}
	if json.Unmarshal(raw, &list) != nil {
		return false
	}
	at := map[string]int{}
	for _, m := range list {
		id, _, ok := strings.Cut(m.Key, "/")
		if !ok {
			continue
		}
		j, seen := at[id]
		if !seen {
			j = len(c.Providers)
			at[id] = j
			name, auth := id, ""
			if id == "hostower" && panel != "" { // 在面板上配的供应商，在它那里叫 hostower，都是填 API Key 的
				name, auth = apps.ProviderTitle("openclaw", panel), "key"
			}
			c.Providers = append(c.Providers, capProvider{ID: id, Name: name, Auth: auth})
		}
		c.Providers[j].Models = append(c.Providers[j].Models, capModel{ID: m.Key, Name: m.Name, Efforts: m.Efforts})
		if m.On {
			c.Provider, c.Model = id, m.Key
		}
	}
	c.Login = "in"
	if len(list) == 0 {
		c.Login = "out"
	}
	return true
}

func (s *Server) hermesCaps(ctx context.Context, c *agentCaps, raw []byte) bool {
	var in struct {
		Provider, Model string
		Providers       []capProvider
		Fallback        *[]capRef
		Bots            map[string][]capRef
		Late            []string
	}
	if json.Unmarshal(raw, &in) != nil {
		return false
	}
	c.Login, c.Provider, c.Model, c.Providers = "in", in.Provider, in.Model, in.Providers
	if in.Fallback != nil {
		c.Fallback, c.Bots = newChain(*in.Fallback), map[string]*capChain{}
		for id, list := range in.Bots {
			if profileRe.MatchString(id) {
				c.Bots[id] = newChain(list)
				c.Bots[id].Late = slices.Contains(in.Late, id)
			}
		}
	}
	if len(c.Providers) == 0 {
		c.Login = "out"
	}
	// 它对没单独登记过的模型报的是自己认的全部档位，送出去时再换成最接近的一档；目录里写明了的按目录收窄。
	for i := range c.Providers {
		p := &c.Providers[i]
		for j := range p.Models {
			m := &p.Models[j]
			if m.Efforts == nil {
				continue
			}
			info, ok := s.appModels.Model(ctx, "hermes", p.ID, m.ID)
			if !ok || info.Budget && !slices.Contains(info.Efforts, "high") {
				continue
			}
			if len(info.Efforts) == 0 {
				m.Efforts = []string{}
				continue
			}
			m.Efforts = slices.DeleteFunc(m.Efforts, func(l string) bool { return l != "none" && !slices.Contains(info.Efforts, l) })
		}
	}
	return true
}

// ---------- 存取 ----------

// capsRow 是一个助手的记录：上一次读到的清单，和最近一次去读的请求。
type capsRow struct {
	caps    *agentCaps
	at      time.Time
	request string
	err     string
	state   kernel.State // 最近一次请求的状态；没有请求是空
}

// capsLoad 读一个助手的记录，最近一次的请求结束了就先收下结果。没有记录返回空的。
func (s *Server) capsLoad(ctx context.Context, p chatPeer) capsRow {
	s.capsMu.Lock()
	defer s.capsMu.Unlock()
	var row capsRow
	var at int64
	var body string
	if s.DB.QueryRow(`SELECT request, error, at, body FROM agent_models WHERE host = ? AND kind = ? AND container = ?`, p.Host, p.Kind, p.Container).
		Scan(&row.request, &row.err, &at, &body) != nil {
		return row
	}
	if body != "" {
		var c agentCaps
		if json.Unmarshal([]byte(body), &c) == nil && c.V == capsV {
			row.caps, row.at = &c, time.UnixMilli(at).UTC()
		}
	}
	if row.request == "" {
		return row
	}
	req, err := s.chatRequest(row.request)
	if err == nil && (req.State == kernel.StatePending || req.State == kernel.StateRunning) {
		row.state = req.State
		return row
	}
	row.request, row.err = "", "没有读完就中断了"
	if err == nil {
		r := replyOf(chatReply{Host: p.Host, Kind: p.Kind}, req)
		switch r.State {
		case "ok":
			for _, t := range req.Targets {
				if t.Host != p.Host {
					continue
				}
				if c, err := s.parseCaps(ctx, p.Kind, t.Output); err != nil {
					row.err = err.Error()
				} else {
					// 记开始读的时间：取结果的时候可能已经过了好一会儿，中间改过的不能当成读到的是改过以后的。
					row.caps, row.err, row.at = c, "", time.Now().UTC()
					if t.StartedAt != nil {
						row.at = t.StartedAt.UTC()
					}
				}
			}
		case string(kernel.StateDenied), string(kernel.StateExpired), string(kernel.StateCancelled):
			row.err = "没有批准，或者被停掉了"
		default:
			if t := strings.TrimSpace(r.Text); t != "" {
				row.err = strings.TrimPrefix(lastLines(t, 3), "hostower: ")
			}
		}
	}
	b, _ := json.Marshal(row.caps)
	if row.caps == nil {
		b = nil
	}
	s.DB.Exec(`UPDATE agent_models SET request = '', error = ?, at = ?, body = ? WHERE host = ? AND kind = ? AND container = ?`,
		row.err, row.at.UnixMilli(), string(b), p.Host, p.Kind, p.Container)
	return row
}

// lastLines 取一段输出最后几行，太长的截短。
func lastLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	return clipBytes(strings.Join(lines[max(0, len(lines)-n):], "\n"), 400)
}

// capsForget 丢掉一个助手的清单：在面板上改了它的供应商或模型以后，下次打开时重新读。
func (s *Server) capsForget(host, kind string) {
	s.DB.Exec(`DELETE FROM agent_models WHERE host = ? AND kind = ?`, host, kind)
}

var appDirRe = regexp.MustCompile(`/\.hostower/apps/([a-z0-9][a-z0-9-]*)`)

// capsStale 在一个请求做完时丢掉它动过的助手的清单。改模型设置的：提交以后、做完以前读到的还是改之前的。
// 更新、启停这些（不带来源标记，自动更新的带 app-auto）：新版本能用的可能不一样，没在运行时没读到的也该再读一次。
func (s *Server) capsStale(q *kernel.Request) {
	src, name, _ := strings.Cut(q.Snippet, ":")
	switch src {
	case "app-config":
		name, _, _ = strings.Cut(name, "@")
		if a, ok := s.apps.Get(name); ok && a.Configure != nil {
			for _, t := range q.Targets {
				s.capsForget(t.Host, a.Configure.Kind)
			}
		}
	case "", "app-auto":
		for _, t := range q.Targets {
			for _, m := range appDirRe.FindAllStringSubmatch(t.Command, -1) {
				s.DB.Exec(`DELETE FROM agent_models WHERE host = ? AND container = ?`, t.Host, m[1])
				if a, ok := s.apps.Get(m[1]); ok && a.Configure != nil && apps.IsCLI(a.Type) {
					s.DB.Exec(`DELETE FROM agent_models WHERE host = ? AND kind = ? AND container = ''`, t.Host, a.Configure.Kind)
				}
			}
		}
	}
}

// checkTune 核对选的模型和思考强度这个助手支不支持。还没读到过清单的只能按种类核对（agentTune.flags）。
func (s *Server) checkTune(ctx context.Context, p chatPeer, t agentTune) error {
	if t.Model == "" && t.Effort == "" {
		return nil
	}
	row := s.capsLoad(ctx, p)
	if row.caps == nil {
		return nil
	}
	c, who := row.caps.as(p), p.title()+"（"+p.Host+"）"
	levels, name := c.Follow, c.Model
	if t.Model != "" {
		m := c.find(t.Provider, t.Model)
		switch {
		case m != nil:
			levels, name = m.Efforts, m.ID
		case c.Open:
			return nil
		default:
			return errors.New(who + " 现在用不了模型 " + t.Model + "，换一个，或者重新读取一次可用的模型")
		}
	}
	if t.Effort == "" || levels == nil || slices.Contains(levels, t.Effort) {
		return nil
	}
	if name == "" {
		return errors.New(who + " 现在的模型没有这一档思考强度")
	}
	return errors.New("模型 " + name + " 没有这一档思考强度")
}

// as 是从一个助手自己看到的清单：智能体和它所在的 Hermes 共用一份，给它单独选过模型的，把“自己设置里用的”换成那一个。
func (c *agentCaps) as(p chatPeer) *agentCaps {
	if c == nil || p.own.Model == "" {
		return c
	}
	v := *c
	v.Model, v.Provider = p.own.Model, p.own.Provider
	v.Follow = []string{}
	if m := c.find(v.Provider, v.Model); m != nil && m.Efforts != nil {
		v.Follow = m.Efforts
	}
	return &v
}

// noFallback 是去掉备用模型的清单，给接进来的应用：清单里有同一个 Hermes 的每个智能体各自的，
// 它要看、要改的只是一个智能体的，在那个智能体自己的 edit 里（linkbots.go）。
func (c *agentCaps) noFallback() *agentCaps {
	if c == nil {
		return nil
	}
	v := *c
	v.Fallback, v.Bots = nil, nil
	return &v
}

// ---------- 接口 ----------

func (s *Server) capsPeer(r *http.Request) (chatPeer, error) {
	q := r.URL.Query()
	p := []chatPeer{{Host: q.Get("host"), Kind: q.Get("kind"), Container: q.Get("container"), Profile: q.Get("profile")}}
	err := s.chatPeers(p)
	return p[0], err
}

// kindEfforts 是这种助手的命令行认的全部档位。
func kindEfforts(kind string) []string {
	levels := []string{}
	for _, l := range effortLevels {
		if agentSpecs[kind].efforts[l] != "" {
			levels = append(levels, l)
		}
	}
	return levels
}

// agentModels 返回一个助手能用的模型和思考强度。还没读过时 caps 是空的，efforts 是这种助手的命令行认的全部档位。
func (s *Server) agentModels(w http.ResponseWriter, r *http.Request) {
	p, err := s.capsPeer(r)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	row := s.capsLoad(r.Context(), p)
	out := map[string]any{"caps": row.caps.as(p), "request": row.request, "state": row.state, "error": row.err, "efforts": kindEfforts(p.Kind)}
	if row.caps != nil {
		out["at"] = row.at
	}
	writeJSON(w, 200, out)
}

// agentModelsRead 去读几个助手能用的模型：提交读取的请求，照常审批。正在读的不重复提交，返回原来的那个请求。
func (s *Server) agentModelsRead(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Peers []chatPeer `json:"peers"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.chatPeers(in.Peers); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	reqs := []*kernel.Request{}
	have := map[string]bool{}
	type group struct {
		kind  string
		boxed bool
		n     int // 同一台主机上的第几个容器：一个请求里每台主机只有一条命令
	}
	var order []group
	plans, who := map[group][]plannedTarget{}, map[group][]chatPeer{}
	asked, nth := map[string]bool{}, map[string]int{}
	for _, p := range in.Peers {
		// 同一个 Hermes 里的几个智能体用的是同一份清单，读一次就够。
		if k := p.Host + "/" + p.Kind + "/" + p.Container; asked[k] {
			continue
		} else {
			asked[k] = true
		}
		if row := s.capsLoad(r.Context(), p); row.request != "" {
			if q, err := s.Kernel.Get(row.request); err == nil && !have[q.ID] {
				have[q.ID] = true
				reqs = append(reqs, q)
			}
			continue
		}
		cmd, err := capsCommand(p.Kind, p.Container)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		g := group{p.Kind, p.Container != "", 0}
		if g.boxed {
			at := p.Host + "/" + p.Kind
			g.n = nth[at]
			nth[at]++
		}
		if _, ok := plans[g]; !ok {
			order = append(order, g)
		}
		plans[g], who[g] = append(plans[g], plannedTarget{host: p.Host, command: cmd}), append(who[g], p)
	}
	for _, g := range order {
		intent := func(int) string { return "读取可用的模型（" + agentSpecs[g.kind].title + "）" }
		got, err := s.submitPlanned(r.Context(), actor(sessionOf(r)), plans[g], kernel.Strategy{}, intent, "agent-models:"+g.kind)
		if err != nil {
			fail(w, err)
			return
		}
		reqs = append(reqs, got...)
		for _, p := range who[g] {
			s.DB.Exec(`INSERT INTO agent_models (host, kind, container, request) VALUES (?, ?, ?, ?)
				ON CONFLICT(host, kind, container) DO UPDATE SET request = excluded.request, error = ''`, p.Host, p.Kind, p.Container, got[0].ID)
		}
	}
	writeJSON(w, 200, map[string]any{"requests": reqs})
}

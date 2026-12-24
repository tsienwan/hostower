package gateway

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/snippet"
)

// 备用模型：默认模型限流、额度用完、出错、连不上时，Hermes 自己按顺序换下一个，下一轮再试回默认的。
// 切换是 Hermes 的功能，面板只管把名单写进它的设置（fallback_providers），另外在会话里写明是谁答的（agents.go 的 hermesThoughts）。
//   - Hermes 自己有一份；它的每个智能体也各有一份：跟着 Hermes（默认）、自己另选几个，或者不用备用。
//   - 名单里只有供应商和模型名。Hermes 里一个条目还可能带接口地址和 Key：由写入的脚本在它那里原样留着，
//     不读出来，也不进命令、日志、审计和接口响应。
//   - 只有所有者能在网页上改智能体的（和改它的模型在同一个请求里）。接进来的应用、MCP 和聊天入口都不能改。

// modelRef 是一个模型：哪个供应商的哪一个。
type modelRef struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

// maxFallback 是在面板上最多选几个。用命令设过更多的照样显示，能删、能调顺序，不能再加。
const maxFallback = 3

// botFallback 是一个智能体的备用模型怎么定。卡片上没有这一项的没在面板上选过：跟着 Hermes，用命令给它另外设过的不动。
type botFallback struct {
	Mode string     `json:"mode"` // follow 跟着 Hermes；own 用 List；off 不用备用
	List []modelRef `json:"list,omitempty"`
}

func (f *botFallback) equal(o *botFallback) bool {
	if f == nil || o == nil {
		return f == o
	}
	return f.Mode == o.Mode && slices.Equal(f.List, o.List)
}

// text 是请求说明和审计里的写法：按顺序，括号里是供应商。
func (f *botFallback) text() string {
	switch {
	case f == nil || f.Mode == "follow":
		return "跟着 Hermes"
	case f.Mode == "off":
		return "不用备用"
	}
	return fallbackText(f.List)
}

func fallbackText(list []modelRef) string {
	out := make([]string, len(list))
	for i, m := range list {
		out[i] = m.Model + " (" + m.Provider + ")"
	}
	return strings.Join(out, " → ")
}

// fallbackNote 是接在请求说明和审计后面的一句：这次把备用模型改成了什么；没改是空的。
func (c *agentCard) fallbackNote(prev *botFallback) string {
	if c.Fallback == nil || c.Fallback.equal(prev) {
		return ""
	}
	return "，备用模型：" + c.Fallback.text()
}

// same 看是不是同一个模型。Hermes 里自己加的接口有时写成 custom:<名字>。
func (m modelRef) same(o modelRef) bool {
	bare := func(p string) string { return strings.TrimPrefix(strings.ToLower(p), "custom:") }
	return strings.EqualFold(m.Model, o.Model) && (m.Provider == "" || o.Provider == "" || bare(m.Provider) == bare(o.Provider))
}

func hasModel(list []modelRef, m modelRef) bool { return slices.ContainsFunc(list, m.same) }

// checkFallback 核对要设的备用模型。main 是默认模型，now 是 Hermes 里现在设着的：留着它们总是可以，新加的要在读到的清单里。
func checkFallback(list, now []modelRef, main modelRef, c *agentCaps) error {
	fresh := 0
	for i, m := range list {
		if !apps.ValidModel(m.Provider) || !apps.ValidModel(m.Model) {
			return errors.New("备用模型的名字不对")
		}
		if hasModel(list[:i], m) {
			return errors.New("备用模型 " + m.Model + " 重复了，去掉一个")
		}
		if main.Model != "" && main.same(m) {
			return errors.New(m.Model + " 已经是默认模型，不能再当备用：从备用模型里去掉，或者换一个")
		}
		if hasModel(now, m) {
			continue
		}
		fresh++
		if c == nil {
			return errors.New("还没读到 Hermes 能用哪些模型：先读取一次，再选备用模型")
		}
		if c.Open || c.find(m.Provider, m.Model) != nil {
			continue
		}
		if i := slices.IndexFunc(c.Providers, func(p capProvider) bool { return p.ID == m.Provider }); i >= 0 && c.Providers[i].Expired {
			return errors.New(c.Providers[i].Name + " 的登录过期了：重新登录以后才能选它的模型，或者换一家的")
		}
		return errors.New("Hermes 现在用不了 " + m.Model + "：换一个，或者重新读取一次可用的模型")
	}
	if len(list) > maxFallback && fresh > 0 {
		return errors.New("备用模型最多 " + strconv.Itoa(maxFallback) + " 个")
	}
	return nil
}

// ---------- 写入 ----------

//go:embed probe/fallback.py
var fallbackScript string

// fallbackJob 是交给写入脚本的内容。
type fallbackJob struct {
	// List 是 Hermes 自己的备用模型，null 表示不改。
	List []modelRef `json:"list"`
	// Bots 是要一起写的智能体。
	Bots []fallbackBot `json:"bots,omitempty"`
	// Was 是 Hermes 刚换掉的、自己填地址的接口：备用里还有它的模型时，要写明地址才连得上。
	Was *fallbackWas `json:"was,omitempty"`
}

type fallbackBot struct {
	ID string `json:"id"`
	// Mode：follow 换成和 Hermes 一样；own 用 List；auto 原来和 Hermes 一样的才跟着换；keep 名单不变，只看地址要不要跟着换。
	Mode string     `json:"mode"`
	List []modelRef `json:"list,omitempty"`
}

type fallbackWas struct {
	Provider string `json:"provider"`
	BaseURL  string `json:"base_url"`
	KeyEnv   string `json:"key_env,omitempty"`
}

// fallbackCommand 渲染写入备用模型的命令：在 Hermes 自己的 Python 环境里跑一次脚本，用它自己的写法改它的设置。
// container 空表示直接装在主机上的。
func fallbackCommand(container string, job fallbackJob) string {
	b, _ := json.Marshal(job)
	// 再编成一个字符串：JSON 的 null、true 不是 Python 的写法。
	arg, _ := json.Marshal(string(b))
	script := snippet.Quote(fallbackScript + "\nimport json\nmain(json.loads(" + string(arg) + "))\n")
	if container != "" {
		return "docker exec -u " + agentContainerUser["hermes"] + " " + container + " timeout 90 /opt/hermes/.venv/bin/python -c " + script + " </dev/null"
	}
	return hermesPython(script) + " >/dev/null </dev/null"
}

// job 是只写这一个智能体的内容。
func (f *botFallback) job(profile string) fallbackJob {
	b := fallbackBot{ID: profile, Mode: f.Mode, List: f.List}
	if f.Mode == "off" {
		b.Mode = "own"
	}
	return fallbackJob{Bots: []fallbackBot{b}}
}

// fallbackSync 是改了 Hermes 自己的模型设置以后，接着写备用模型的命令；list 空指针表示名单不变。
// 跟着 Hermes 的智能体一起换。两样都没变时是空的。
func (s *Server) fallbackSync(host, container string, list *[]modelRef, was *fallbackWas) string {
	if list == nil && was == nil {
		return ""
	}
	job := fallbackJob{Was: was}
	if list != nil {
		job.List = append([]modelRef{}, *list...)
	}
	cards, _ := s.crewCards()
	for _, c := range cards {
		if container == "" || c.Host != host || c.Container != container || c.Profile == "" || !c.Ready {
			continue
		}
		b := fallbackBot{ID: c.Profile, Mode: "auto"}
		if c.Fallback != nil {
			b.Mode = map[string]string{"follow": "follow", "own": "keep"}[c.Fallback.Mode]
		}
		if b.Mode != "" {
			job.Bots = append(job.Bots, b)
		}
	}
	return fallbackCommand(container, job)
}

// appFallback 核对在“应用”里给 Hermes 自己设的备用模型。
func (s *Server) appFallback(ctx context.Context, a *apps.App, container string, in *appConfigureBody) error {
	if a.Configure == nil || a.Configure.Kind != "hermes" {
		return errors.New("只有 Hermes Agent 能设备用模型")
	}
	c := s.capsLoad(ctx, chatPeer{Host: in.Host, Kind: "hermes", Container: container}).caps
	var main modelRef
	var now []modelRef
	if c != nil {
		main, now = modelRef{c.Provider, c.Model}, c.Fallback
	}
	if in.AI != nil {
		main = modelRef{in.AI.Provider, in.AI.Model}
	}
	return checkFallback(*in.Fallback, now, main, c)
}

// fallbackMoved 看这次改模型设置是不是换掉了自己填地址的接口（换了供应商，或者换了地址）；没换是空的。
func fallbackMoved(rec apps.Record, ai *apps.AIConfig) *fallbackWas {
	old := rec.Config
	if ai == nil || old["provider"] != "custom" || old["base_url"] == "" || ai.Provider == "custom" && ai.BaseURL == old["base_url"] {
		return nil
	}
	return &fallbackWas{Provider: "custom", BaseURL: old["base_url"], KeyEnv: old["key_env"]}
}

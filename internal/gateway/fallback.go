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
//   - Hermes 自己那一份只有所有者能在网页上改。智能体的和改它的模型在同一个请求里：所有者在网页上改，
//     接进来的应用也能改（linkbots.go，核对用的是同一套，照常判级、按档位审批）。MCP 和聊天入口都不能改。

// modelRef 是一个模型：哪个供应商的哪一个。
type modelRef struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

// capRef 是读清单时看到的一条备用模型。同一个模型设过几条、只是接口地址不同的合成一条，Count 是几条。
type capRef struct {
	modelRef
	URL   bool `json:"url,omitempty"` // 写了自己的接口地址，和默认模型用的不是同一个：名字一样也是另一个接口
	Count int  `json:"count,omitempty"`
}

// capChain 是读到的一份备用模型，按顺序。
type capChain struct {
	List []capRef `json:"list"`
	Odd  int      `json:"odd,omitempty"`  // 另外有几条名字里有空格、中文这些，在面板上改不了的：原样留着
	Late bool     `json:"late,omitempty"` // 只有智能体有：还是 Hermes 以前的名单，没跟上
}

func (c *capChain) refs() (out []modelRef) {
	if c != nil {
		for _, m := range c.List {
			out = append(out, m.modelRef)
		}
	}
	return
}

func (c *capChain) odd() int {
	if c == nil {
		return 0
	}
	return c.Odd
}

// equal 看两份名单是不是一样，不管写没写接口地址。
func (c *capChain) equal(o *capChain) bool {
	return c != nil && o != nil && c.Odd == o.Odd && slices.EqualFunc(c.List, o.List, func(a, b capRef) bool { return a.same(b.modelRef) })
}

// newChain 整理读到的一份名单。
func newChain(raw []capRef) *capChain {
	c := &capChain{List: []capRef{}}
	for _, m := range raw {
		m.Count = 0
		if !apps.ValidModel(m.Provider) || !apps.ValidModel(m.Model) {
			c.Odd++
		} else if i := slices.IndexFunc(c.List, func(x capRef) bool { return x.same(m.modelRef) }); i >= 0 {
			c.List[i].URL, c.List[i].Count = c.List[i].URL || m.URL, max(c.List[i].Count, 1)+1
		} else {
			c.List = append(c.List, m)
		}
	}
	return c
}

// maxFallback 是在面板上最多选几个。用命令设过更多的照样显示，能删、能调顺序，不能再加。
const maxFallback = 3

// botFallback 是一个智能体的备用模型怎么定。卡片上没有这一项就是跟着 Hermes。跟着 Hermes 的，后来用命令另外设过就不再跟着换。
type botFallback struct {
	Mode string     `json:"mode"` // follow 跟着 Hermes；own 用 List；off 不用备用
	List []modelRef `json:"list,omitempty"`
}

func (f *botFallback) equal(o *botFallback) bool {
	return f.Mode == o.Mode && slices.EqualFunc(f.List, o.List, modelRef.same)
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

// fallbackNote 是接在请求说明和审计后面的一句：这次把备用模型写成什么；没选过是空的。
func (c *agentCard) fallbackNote() string {
	if c.Fallback == nil {
		return ""
	}
	return "，备用模型：" + c.Fallback.text()
}

// fallbackShown 是编辑时该显示的备用模型，和网页上（Fallback.tsx 的 botFallback）一致：以读到的为准（用命令改过的也认得）；
// 有一次还没写进去、或者清单是写进去以前读的，才按卡片上的。behind：说好跟着 Hermes，它那里却是空的或者还是以前的那几个，再存一次就跟上。
func (c *agentCard) fallbackShown(row capsRow) (f botFallback, behind bool) {
	card := botFallback{Mode: "follow"}
	if c.Fallback != nil {
		card = *c.Fallback
	}
	var now *capChain
	if row.caps != nil {
		now = row.caps.Bots[c.Profile]
	}
	if now == nil || c.Job != nil && c.Job.Backup || !c.Wrote.IsZero() && !row.at.After(c.Wrote) {
		return card, false
	}
	none := len(now.List) == 0 && now.Odd == 0
	if card.Mode == "follow" && (now.equal(row.caps.Fallback) || none || now.Late) {
		return card, !now.equal(row.caps.Fallback)
	}
	if none {
		return botFallback{Mode: "off"}, false
	}
	return botFallback{Mode: "own", List: now.refs()}, false
}

// same 看是不是同一个模型。Hermes 里自己加的接口有时写成 custom:<名字>。
func (m modelRef) same(o modelRef) bool {
	bare := func(p string) string { return strings.TrimPrefix(strings.ToLower(p), "custom:") }
	return strings.EqualFold(m.Model, o.Model) && (m.Provider == "" || o.Provider == "" || bare(m.Provider) == bare(o.Provider))
}

func hasModel(list []modelRef, m modelRef) bool { return slices.ContainsFunc(list, m.same) }

// checkFallback 核对要设的备用模型。main 是默认模型，now 是 Hermes 里现在设着的：留着它们总是可以（和默认的一样时轮到会跳过；
// 也可能只是同名、接口地址不同），新加的不能就是默认模型，还要在读到的清单里。
func checkFallback(list, now []modelRef, main modelRef, c *agentCaps) error {
	fresh := 0
	for i, m := range list {
		if !apps.ValidModel(m.Provider) || !apps.ValidModel(m.Model) {
			return errors.New("备用模型的名字不对")
		}
		if hasModel(list[:i], m) {
			return errors.New("备用模型 " + m.Model + " 重复了，去掉一个")
		}
		if hasModel(now, m) {
			continue
		}
		if main.Model != "" && main.same(m) {
			return errors.New(m.Model + " 已经是默认模型，不能再当备用：从备用模型里去掉，或者换一个")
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

var (
	// chainScript 是认名单的公共部分，接在读（probe/hermes.py）和写（probe/fallback.py）的脚本前面。
	//go:embed probe/chain.py
	chainScript string
	//go:embed probe/fallback.py
	fallbackScript string
)

// fallbackJob 是交给写入脚本的内容。
type fallbackJob struct {
	// List 是 Hermes 自己的备用模型，null 表示不改。
	List []modelRef `json:"list"`
	// Bots 是要一起写的智能体。
	Bots []fallbackBot `json:"bots,omitempty"`
	// Was 是 Hermes 刚换掉的、自己填地址的接口：备用里还有它的模型时，要写明地址才连得上。
	Was *fallbackWas `json:"was,omitempty"`
	// Soft 表示这次不是来改备用模型的：这个版本的 Hermes 没有这个功能就算了，不报错。
	Soft bool `json:"soft,omitempty"`
}

type fallbackBot struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"` // 没写成时说是哪一个
	// Mode：follow 换成和 Hermes 一样；own 用 List；off 清空；auto 跟着 Hermes 换，用命令另外设过的不动；
	// keep 名单不变，只看接口地址要不要补上、跟着换。
	Mode string     `json:"mode"`
	List []modelRef `json:"list,omitempty"`
	// Fresh 表示刚建出来：现在的名单是照着 Hermes 抄的，不是它自己的。
	Fresh bool `json:"fresh,omitempty"`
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
	script := snippet.Quote(chainScript + fallbackScript + "import json\nmain(json.loads(" + string(arg) + "))\n")
	if container != "" {
		return "docker exec -u " + agentContainerUser["hermes"] + " " + container + " timeout 90 /opt/hermes/.venv/bin/python -c " + script + " </dev/null"
	}
	return hermesPython(script) + " >/dev/null </dev/null"
}

// fallbackJob 是新建、修改这个智能体时要写的内容。修改时 write 为假表示这次没动备用模型：名单不变，
// 只看它换了默认模型以后，备用里自己填地址的接口要不要写明地址。
func (c *agentCard) fallbackJob(op string, write bool) fallbackJob {
	b := fallbackBot{ID: c.Profile, Mode: "keep", Fresh: op == "create"}
	switch {
	case c.Fallback != nil && (write || b.Fresh):
		b.Mode, b.List = c.Fallback.Mode, c.Fallback.List
		return fallbackJob{Bots: []fallbackBot{b}}
	case b.Fresh:
		b.Mode = "follow"
	}
	return fallbackJob{Bots: []fallbackBot{b}, Soft: true}
}

// fallbackSync 是改了 Hermes 自己的模型设置以后，接着写备用模型的命令；list 空指针表示名单不变。
// 跟着 Hermes 的智能体一起换，正在新建的也算（批准时可能已经建好了）。两样都没变时是空的。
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
		if container == "" || c.Host != host || c.Container != container || c.Profile == "" || !c.Ready && !c.Job.open() {
			continue
		}
		mode := "auto"
		if c.Fallback != nil && c.Fallback.Mode != "follow" {
			mode = "keep"
		}
		job.Bots = append(job.Bots, fallbackBot{ID: c.Profile, Name: c.Name, Mode: mode})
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
		main, now = modelRef{c.Provider, c.Model}, c.Fallback.refs()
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

package gateway

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 会话入口新建、修改智能体：所有者在自己的应用里就能做，不用再到网页上来。
//   - 新建时应用只填名字、头像、介绍、设定、模型和放在哪台主机的 Hermes 里；修改时只能改名字、头像、介绍、设定和模型
//     （包括备用模型），没带的一律不动。可指定受管实例，实际容器、编号和命令由这边核对并生成。
//   - 照常走 Submit* 和判级，不是 L1（例如主机敏感度把它抬高了）就不提交。要不要等人批准看这个令牌名称在那台主机上生效的档位，
//     和它发消息时一样（单独设过的先算，没设过就看主机的，AGENTS.md 第 6 条）：“自动”就直接做，“审批”就等人在网页上批准，
//     这里没有别的放行途径。只换头像也一样，不走网页上直接存的那条近路。
//   - 等批准的时候卡片上还是原来的，请求做了才换（botWant）：名字和介绍会写进给别的助手看的名单，没批准的不能先用上。
//   - 每小时有上限；每次都写审计，写不进去就不做。
//   - 不能删除，不能指定主 Agent，也不能动别的助手卡片；没建成的（没批准、中途出错）可以再来一次。

const (
	linkBotsPerHour  = 10
	linkEditsPerHour = 30
)

// linkBot 是新建的进度。State：pending 等批准、running 正在做、ready 建好了、denied 没有批准、failed 没做成。
type linkBot struct {
	Host     string `json:"host"`
	Instance string `json:"instance,omitempty"` // 仅在明确指定实例的新建响应里回显
	Kind     string `json:"kind"`
	Profile  string `json:"profile"`
	Name     string `json:"name"`
	Face     string `json:"face"`
	State    string `json:"state"`
	Error    string `json:"error,omitempty"`
	// Wait 是在等批准的请求。
	Wait *linkWait `json:"wait,omitempty"`
	// Edit 是能改的内容，建好了的才有。
	Edit *linkEdit `json:"edit,omitempty"`
}

// linkEdit 是一个智能体能改的内容，和网页上编辑时看到的一致：接进来的应用改的，做完之前是原来的；网页上改的，提交了就是新的。
type linkEdit struct {
	Duty    string `json:"duty"`
	Persona string `json:"persona"`
	// Model 空表示没单独设过，和 Hermes 用一样的。
	Provider string       `json:"provider"`
	Model    string       `json:"model"`
	Effort   string       `json:"effort"`
	Fallback linkFallback `json:"fallback"`
	// Hermes 是它所在的 Hermes 自己用的，只有供应商和模型名；还没读到过是 null。
	Hermes      *linkHermes `json:"hermes"`
	MaxFallback int         `json:"maxFallback"`
	// Job 是最近一次没做完或没做成的修改。
	Job *linkEditJob `json:"job,omitempty"`
}

type linkFallback struct {
	Mode string     `json:"mode"`
	List []modelRef `json:"list"`
	// Odd 是它那里另外有几个名字特殊、面板上改不了的（capChain），和编辑页上写的是同一个数；只给看，修改时不收。
	Odd int `json:"odd,omitempty"`
}

type linkHermes struct {
	Provider string     `json:"provider"`
	Model    string     `json:"model"`
	Fallback []modelRef `json:"fallback"`
	// FallbackOdd 是 Hermes 自己那一份里的，意思同上。
	FallbackOdd int `json:"fallbackOdd,omitempty"`
}

type linkEditJob struct {
	State string `json:"state"`
	// Error、Wait 只有这个令牌自己发起的才给。
	Error string    `json:"error,omitempty"`
	Wait  *linkWait `json:"wait,omitempty"`
}

// linkHideRe 认出没做成的原因里不能给对方的：Hermes 的原话里可能有它的接口地址和 Key，连不上主机时的报错里有主机的地址。
// 分不清是域名还是文件名的也去掉，完整的原话在网页上看。
var linkHideRe = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'，。）]+` + // 网址
	`|(?:\d{1,3}\.){3}\d{1,3}(?::\d+)?|\[[0-9A-Fa-f.]*:[0-9A-Fa-f:.]*\](?::\d+)?` + // IP
	`|(?:[A-Za-z0-9-]+\.)+[A-Za-z]{2,}(?::\d+)?|\bhost='[^']*'` + // 域名
	`|(?i:["'][a-z0-9_.-]*(?:key|token|secret|password)["']\s*:\s*["'][^"']*["']?)|\bsk-[\w-]+`) // JSON 里的 Key，和单独出现的

// linkWhy 是没做成的原因给对方看的样子。
func linkWhy(why string) string {
	return linkHideRe.ReplaceAllStringFunc(kernel.Redact(why), func(x string) string {
		if x == "config.yaml" { // Hermes 的设置文件：写备用模型的脚本让人去修的就是它，不是域名
			return x
		}
		return "…"
	})
}

func (s *Server) linkEditOf(ctx context.Context, c *agentCard, a kernel.Actor) *linkEdit {
	row := s.capsLoad(ctx, c.home())
	f, _ := c.fallbackShown(row)
	e := &linkEdit{Duty: c.Duty, Persona: c.Persona, Provider: c.Provider, Model: c.Model, Effort: c.Effort,
		Fallback: linkFallback{Mode: f.Mode, List: append([]modelRef{}, f.List...)}, MaxFallback: maxFallback}
	if h := row.caps; h != nil {
		e.Fallback.Odd = h.Bots[c.Profile].odd()
		e.Hermes = &linkHermes{h.Provider, h.Model, append([]modelRef{}, h.Fallback.refs()...), h.Fallback.odd()}
	}
	if j := c.Job; j != nil && (j.Op == "update" || j.open()) {
		e.Job = &linkEditJob{State: j.State}
		if q, err := s.chatRequest(j.Request); err == nil && sentBy(q, a) {
			e.Job.Error = linkWhy(j.Error)
			if q.State == kernel.StatePending {
				e.Job.Wait = &linkWait{q.ID, q.Level.String(), q.ExpiresAt}
			}
		}
	}
	return e
}

func (s *Server) linkBotOf(ctx context.Context, c *agentCard, a kernel.Actor) linkBot {
	b := linkBot{Host: c.Host, Kind: c.Kind, Profile: c.Profile, Name: c.Name, Face: c.Face, State: "ready"}
	if c.Ready {
		b.Edit = s.linkEditOf(ctx, c, a)
	}
	if j := c.Job; j != nil && !c.Ready {
		b.State, b.Error = j.State, linkWhy(j.Error)
		if q, err := s.chatRequest(j.Request); err == nil && q.State == kernel.StatePending {
			b.Wait = &linkWait{q.ID, q.Level.String(), q.ExpiresAt}
		}
	}
	return b
}

// linkOwnBot 取这个令牌正在建、或者没建成的那个智能体。别处建的（网页上、别的令牌）不给它看进度。
func (s *Server) linkOwnBot(host, profile string, a kernel.Actor) *agentCard {
	c, err := s.crewCard(host, "hermes", profile)
	if err != nil || c == nil || c.Profile == "" || c.Ready || c.Job == nil {
		return nil
	}
	if q, err := s.chatRequest(c.Job.Request); err != nil || !sentBy(q, a) {
		return nil
	}
	return c
}

// linkBotGet 查一个智能体：正在建的看进度；建好了的带上能改的内容，谁建的都能查到，和助手列表里看到的一样。
func (s *Server) linkBotGet(w http.ResponseWriter, r *http.Request) {
	host, profile := r.PathValue("host"), r.PathValue("profile")
	c, err := s.crewCard(host, "hermes", profile)
	if err != nil {
		writeErr(w, 500, "读取助手卡片失败")
		return
	}
	if c == nil || c.Profile == "" || !c.Ready && s.linkOwnBot(host, profile, chatActor(r)) == nil {
		writeErr(w, 404, "没有这个智能体")
		return
	}
	writeJSON(w, 200, map[string]any{"bot": s.linkBotOf(r.Context(), c, chatActor(r))})
}

// linkBotAudit 记下接进来的应用新建、修改智能体；写不进去返回假，这时什么都不能做。
func (s *Server) linkBotAudit(r *http.Request, line string, detail map[string]any) bool {
	a, t := chatActor(r), linkTokenOf(r)
	detail["token"], detail["owner"], detail["ip"] = t.ID, t.UserName, s.clientIP(r)
	_, err := s.Kernel.Audit().Append(r.Context(), audit.Entry{Type: "agents.bot", Actor: a.Name, ActorKind: string(a.Kind), Entry: a.Entry,
		Message: "从接入的应用" + line, Detail: detail})
	if err != nil {
		s.Log.Error("写审计失败", "err", err)
	}
	return err == nil
}

// linkBotNow 回应刚提交的那一个。按档位放行的，这时已经在做了，所以重新取一次。
func (s *Server) linkBotNow(w http.ResponseWriter, r *http.Request, c *agentCard, instance string) {
	if now, err := s.crewCard(c.Host, c.Kind, c.Profile); err == nil && now != nil {
		c = now
	}
	b := s.linkBotOf(r.Context(), c, chatActor(r))
	b.Instance = instance
	writeJSON(w, 200, map[string]any{"bot": b})
}

// linkBotCreate 新建一个智能体。Retry 是上次没建成的那个的编号：接着用它，不另外再建一个。
func (s *Server) linkBotCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Host     string          `json:"host"`
		Instance json.RawMessage `json:"instance"` // 不传才用原来的聊天对象，空串或 null 不得误选默认实例
		Name     string          `json:"name"`
		Duty     string          `json:"duty"`
		Persona  string          `json:"persona"`
		Face     string          `json:"face"`
		Retry    string          `json:"retry"`
		agentTune
	}
	if !readJSON(w, r, &in) {
		return
	}
	a, t := chatActor(r), linkTokenOf(r)
	var instance, container string
	if in.Instance != nil {
		if json.Unmarshal(in.Instance, &instance) != nil || !s.linkHermesOnline(r.Context(), a, in.Host, instance) {
			writeErr(w, 400, "请选择正在运行的容器版 Hermes")
			return
		}
		container = instance
	} else {
		list, err := s.linkCrewList(r.Context(), a)
		if err != nil {
			writeErr(w, 500, "读取助手失败")
			return
		}
		i := slices.IndexFunc(list, func(g linkAgent) bool { return g.Host == in.Host && g.Kind == "hermes" && g.Profile == "" && g.Boxed })
		if i < 0 {
			writeErr(w, 400, "这台主机上没有容器版的 Hermes")
			return
		}
		container = list[i].peer.Container
	}
	// 上面可能要到主机上查，查完才拿锁。同时来的几次重建、网页上正在接着建的，只能有一个算数。
	s.crewMu.Lock()
	defer s.crewMu.Unlock()
	c := &agentCard{Host: in.Host, Kind: "hermes", Role: "general", Container: container}
	if in.Retry != "" {
		c = s.linkOwnBot(in.Host, in.Retry, a)
		if c == nil || c.Host != in.Host || c.Kind != "hermes" || c.Profile != in.Retry ||
			c.Container != container || c.Job.Targeted && instance == "" {
			writeErr(w, 404, "没有这个智能体")
			return
		}
		if c.Job.open() {
			writeErr(w, 409, "上一次的改动还没做完，等它结束再改")
			return
		}
	}
	body := botBody{Name: in.Name, Duty: in.Duty, Persona: in.Persona, Face: in.Face, agentTune: in.agentTune}
	if err := body.apply(c); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if err := s.checkTune(r.Context(), c.home(), c.agentTune); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if in.Retry == "" {
		if s.cardsFull() {
			writeErr(w, 400, "助手卡片最多 "+strconv.Itoa(crewMaxCards)+" 张")
			return
		}
		c.Profile = newProfile(c.Name)
	}
	cmd, err := botCommand("create", c, false)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if instance != "" {
		// 等审批期间可能换了同名容器。复核受管标签和服务名，这段也参与判级和摘要。
		cmd = apps.ManagedHermesCheck(instance) + cmd
	}
	h, ok := s.Kernel.Inventory().Host(c.Host)
	if !ok {
		writeErr(w, 400, "主机 "+c.Host+" 不存在")
		return
	}
	if lvl, _ := s.Kernel.Assess(h, cmd, risk.L0); lvl != risk.L1 {
		writeErr(w, 403, "在这台主机上新建智能体是 "+lvl.String()+" 级，只能到 Hostower 的网页上新建")
		return
	}
	if !s.linkBotLimiter.allow(t.ID) {
		w.Header().Set("Retry-After", strconv.Itoa(int(time.Hour/time.Second)))
		writeErr(w, http.StatusTooManyRequests, "一小时最多新建 "+strconv.Itoa(linkBotsPerHour)+" 个智能体，过一会儿再来")
		return
	}
	if !s.linkBotAudit(r, c.botLine("create"), c.detail()) {
		writeErr(w, 500, "写审计失败，没有新建")
		return
	}
	if _, err := s.botSend(r.Context(), a, t.UserName, cmd, "", nil, c, botJob{Op: "create", Backup: true, Targeted: instance != ""}); err != nil {
		fail(w, err)
		return
	}
	s.linkBotNow(w, r, c, instance)
}

// linkChange 是一次修改：只带要改的，没带的不动。Tune 是供应商、模型和思考强度，三项一起换。
type linkChange struct {
	Name     *string      `json:"name"`
	Duty     *string      `json:"duty"`
	Persona  *string      `json:"persona"`
	Face     *string      `json:"face"`
	Tune     *agentTune   `json:"tune"`
	Fallback *botFallback `json:"fallback"`
}

// apply 把要改的写到 next 上，核对的办法和网页上的一样。was 是现在的卡片。
// 改了备用模型时返回原来的那一份；没带、选的就是现在这几个，都是空的。
func (in *linkChange) apply(ctx context.Context, s *Server, was, next *agentCard) (backup *botFallback, err error) {
	body := botBody{Name: was.Name, Duty: was.Duty, Persona: was.Persona, Face: was.Face, agentTune: was.agentTune}
	texts := []struct{ in, body, was, next *string }{{in.Name, &body.Name, &was.Name, &next.Name}, {in.Duty, &body.Duty, &was.Duty, &next.Duty},
		{in.Persona, &body.Persona, &was.Persona, &next.Persona}, {in.Face, &body.Face, &was.Face, &next.Face}}
	for _, x := range texts {
		if x.in != nil {
			*x.body = *x.in
		}
	}
	if in.Tune != nil {
		body.agentTune = *in.Tune
	}
	if err := body.apply(next); err != nil {
		return nil, err
	}
	for _, x := range texts { // 没带的原样留着，早先存的里面有看不见的字符也不顺手去掉
		if x.in == nil {
			*x.next = *x.was
		}
	}
	if next.agentTune != was.agentTune {
		if err := s.checkTune(ctx, was.home(), next.agentTune); err != nil {
			return nil, err
		}
	}
	if f := in.Fallback; f != nil {
		if f.Mode != "own" {
			f.List = nil
		}
		if shown, behind := was.fallbackShown(s.capsLoad(ctx, was.home())); behind || !f.equal(&shown) {
			return &shown, s.botFallback(ctx, f, next)
		}
	}
	return nil, nil
}

// linkChanged 说清楚改了哪几项。note 接在请求说明和审计后面，批准的人看它就知道要改什么（备用模型写成什么由调用方接上）；
// keys、old 是写进审计的那几项和原来的内容。
func linkChanged(was, next *agentCard, backup *botFallback, redo bool) (note string, keys []string, old map[string]any) {
	old = map[string]any{}
	var words []string
	add := func(changed bool, key, word string, before any) {
		if changed {
			keys, words, old[key] = append(keys, key), append(words, word), before
		}
	}
	orHermes := func(v string) string { return cmp.Or(v, "跟着 Hermes") }
	add(next.Name != was.Name, "name", "名字（"+next.Name+"）", was.Name)
	add(next.Duty != was.Duty, "duty", "介绍", was.Duty)
	add(next.Persona != was.Persona, "persona", "设定", clipText(was.Persona, 300))
	add(next.Face != was.Face, "face", "头像", was.Face)
	add(next.Model != was.Model || next.Provider != was.Provider, "model", "模型（"+orHermes(next.Model)+"）", modelRef{was.Provider, was.Model})
	add(next.Effort != was.Effort, "effort", "思考强度（"+orHermes(next.Effort)+"）", was.Effort)
	if redo {
		keys, words = append(keys, "redo"), append(words, "上次没做成的改动")
	}
	if len(words) > 0 {
		note = "，改了：" + strings.Join(words, " · ")
	}
	if backup != nil {
		keys, old["fallback"] = append(keys, "fallback"), backup.text()
	}
	return note, keys, old
}

// linkBotUpdate 修改一个建好了的智能体。它是不是主 Agent、它的令牌和档位都按编号认，改名不影响。
func (s *Server) linkBotUpdate(w http.ResponseWriter, r *http.Request) {
	var in linkChange
	if !readJSON(w, r, &in) {
		return
	}
	a, t := chatActor(r), linkTokenOf(r)
	s.crewMu.Lock()
	defer s.crewMu.Unlock()
	// 没建好的当作没有：别处正在建的不让它知道，它自己的走新建那个接口接着建。
	if c, err := s.crewCard(r.PathValue("host"), "hermes", r.PathValue("profile")); err == nil && c != nil && !c.Ready {
		writeErr(w, 404, "没有这个智能体")
		return
	}
	c := s.botOf(w, r)
	if c == nil {
		return
	}
	next := *c
	backup, err := in.apply(r.Context(), s, c, &next)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	note, keys, old := linkChanged(c, &next, backup, c.behind())
	if len(keys) == 0 {
		writeJSON(w, 200, map[string]any{"bot": s.linkBotOf(r.Context(), c, a)})
		return
	}
	// 没带备用模型就不写：Hermes 里现在是什么就留着什么，用命令换过、这边还不知道的也一样。
	// 上次要写没写成的、说好跟着 Hermes 却没跟上的，这次一起补上，和网页上一样。
	write := backup != nil || c.Job != nil && c.Job.Backup
	if f, behind := c.fallbackShown(s.capsLoad(r.Context(), c.home())); behind && !write {
		next.Fallback, write = &f, true
	}
	write = write && next.Fallback != nil
	if write {
		note += next.fallbackNote()
	}
	cmd, err := s.botRender("update", &next, write)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	h, ok := s.Kernel.Inventory().Host(c.Host)
	if !ok {
		writeErr(w, 400, "主机 "+c.Host+" 不存在")
		return
	}
	if lvl, _ := s.Kernel.Assess(h, cmd, risk.L0); lvl != risk.L1 {
		writeErr(w, 403, "在这台主机上修改智能体是 "+lvl.String()+" 级，只能到 Hostower 的网页上改")
		return
	}
	if !s.linkEditLimiter.allow(t.ID) {
		w.Header().Set("Retry-After", strconv.Itoa(int(time.Hour/time.Second)))
		writeErr(w, http.StatusTooManyRequests, "一小时最多改 "+strconv.Itoa(linkEditsPerHour)+" 次智能体，过一会儿再来")
		return
	}
	detail := next.detail()
	detail["provider"], detail["face"], detail["changed"], detail["previous"] = next.Provider, next.Face, keys, old
	if write {
		detail["fallback"] = next.Fallback.text()
	}
	if !s.linkBotAudit(r, c.botLine("update")+note, detail) {
		writeErr(w, 500, "写审计失败，没有修改")
		return
	}
	job := botJob{Op: "update", Backup: c.Job != nil && c.Job.Backup, Want: &botWant{Name: next.Name, Duty: next.Duty, Persona: next.Persona, Face: next.Face,
		agentTune: next.agentTune, Fallback: next.Fallback, By: t.UserName, Backup: write, Behind: c.behind()}}
	if _, err := s.botSend(r.Context(), a, t.UserName, cmd, note, nil, c, job); err != nil {
		fail(w, err)
		return
	}
	s.linkBotNow(w, r, c, "")
}

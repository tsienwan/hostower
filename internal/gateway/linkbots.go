package gateway

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 会话入口新建智能体：所有者在自己的应用里就能新建，不用再到网页上来。
//   - 应用只填名字、头像、介绍、设定、模型和放在哪台主机的 Hermes 里；编号、容器名和整条命令都由这边定（botCommand），
//     和网页上新建的是同一条。
//   - 照常走 Submit* 和判级，不是 L1（例如主机敏感度把它抬高了）就不提交。要不要等人批准只看所有者给这个令牌名称设的档位：
//     “自动”就直接做，没设过就等人在网页上批准，这里没有别的放行途径。
//   - 每小时有上限；每次都写审计，写不进去就不建。
//   - 只能新建。不能修改、删除已经建好的，也不能动别的助手卡片；没建成的（没批准、中途出错）可以再来一次。

const linkBotsPerHour = 10

// linkBot 是新建的进度。State：pending 等批准、running 正在做、ready 建好了、denied 没有批准、failed 没做成。
type linkBot struct {
	Host    string `json:"host"`
	Kind    string `json:"kind"`
	Profile string `json:"profile"`
	Name    string `json:"name"`
	Face    string `json:"face"`
	State   string `json:"state"`
	Error   string `json:"error,omitempty"`
	// Wait 是在等批准的请求。
	Wait *linkWait `json:"wait,omitempty"`
}

func (s *Server) linkBotOf(c *agentCard) linkBot {
	b := linkBot{Host: c.Host, Kind: c.Kind, Profile: c.Profile, Name: c.Name, Face: c.Face, State: "ready"}
	if j := c.Job; j != nil && !c.Ready {
		b.State, b.Error = j.State, j.Error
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

// linkBotGet 查新建的进度。建好了的和助手列表里看到的一样，谁建的都能查到。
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
	writeJSON(w, 200, map[string]any{"bot": s.linkBotOf(c)})
}

// linkBotCreate 新建一个智能体。Retry 是上次没建成的那个的编号：接着用它，不另外再建一个。
func (s *Server) linkBotCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Host    string `json:"host"`
		Name    string `json:"name"`
		Duty    string `json:"duty"`
		Persona string `json:"persona"`
		Face    string `json:"face"`
		Retry   string `json:"retry"`
		agentTune
	}
	if !readJSON(w, r, &in) {
		return
	}
	a, t := chatActor(r), linkTokenOf(r)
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
	c := &agentCard{Host: in.Host, Kind: "hermes", Role: "general", Container: list[i].peer.Container}
	if in.Retry != "" {
		if c = s.linkOwnBot(in.Host, in.Retry, a); c == nil {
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
	if err := s.checkTune(r.Context(), list[i].peer, c.agentTune); err != nil {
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
	detail := c.detail()
	detail["token"], detail["owner"], detail["ip"] = t.ID, t.UserName, s.clientIP(r)
	if _, err := s.Kernel.Audit().Append(r.Context(), audit.Entry{Type: "agents.bot", Actor: a.Name, ActorKind: string(a.Kind), Entry: a.Entry,
		Message: "从接入的应用" + c.botLine("create"), Detail: detail}); err != nil {
		s.Log.Error("写审计失败", "err", err)
		writeErr(w, 500, "写审计失败，没有新建")
		return
	}
	if _, err := s.botSend(r.Context(), a, t.UserName, "create", cmd, "", nil, c); err != nil {
		fail(w, err)
		return
	}
	// 按档位放行的，这时已经在做了。
	if now, err := s.crewCard(c.Host, c.Kind, c.Profile); err == nil && now != nil {
		c = now
	}
	writeJSON(w, 200, map[string]any{"bot": s.linkBotOf(c)})
}

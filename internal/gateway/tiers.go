package gateway

import (
	"net/http"
	"sort"

	"github.com/tsienwan/hostower/internal/kernel"
)

// 主机的档位：所有人都能看；只有所有者能在当场验证之后改（内核再核对一遍）。

type tierView struct {
	Name string `json:"name"`
	kernel.HostTier
}

func (s *Server) tiers(w http.ResponseWriter, r *http.Request) {
	def, _ := s.Kernel.Tiers()
	inv := s.Kernel.Inventory()
	var hosts []tierView
	for _, h := range inv.Hosts() {
		hosts = append(hosts, tierView{Name: h.Name, HostTier: s.Kernel.TierOf(h)})
	}
	sort.Slice(hosts, func(i, j int) bool { return hosts[i].Name < hosts[j].Name })
	writeJSON(w, 200, map[string]any{"default": def, "hosts": hosts, "agentAuto": s.Kernel.AgentAuto(), "agents": s.agentTierRows(hosts)})
}

// agentTierRow 是放行规则表里的一行：一个助手（MCP 令牌或会话令牌）在每台主机上实际生效的档位。
type agentTierRow struct {
	Name    string                     `json:"name"`
	Bot     string                     `json:"bot,omitempty"` // 签发给智能体的：它叫什么、长什么样
	Face    string                     `json:"face,omitempty"`
	Chat    bool                       `json:"chat,omitempty"`    // 会话令牌；不是就是 MCP 令牌
	Default *kernel.TierSetting        `json:"default,omitempty"` // 这个助手的默认（没设过时为空）
	Hosts   map[string]kernel.HostTier `json:"hosts"`
}

func (s *Server) agentTierRows(hosts []tierView) []agentTierRow {
	rows := []agentTierRow{}
	if s.Auth == nil {
		return rows
	}
	toks, err := s.Auth.AgentTokens()
	if err != nil {
		return rows
	}
	chats, err := s.Auth.ChatTokens()
	if err != nil {
		return rows
	}
	chat := map[string]bool{}
	for _, t := range chats {
		chat[t.Name] = true
	}
	set := s.Kernel.AgentTiers()
	inv, bots := s.Kernel.Inventory(), s.botsByToken()
	for _, t := range toks {
		row := agentTierRow{Name: t.Name, Chat: chat[t.Name], Hosts: map[string]kernel.HostTier{}}
		if b, ok := bots[t.Name]; ok {
			row.Bot, row.Face = b.Name, b.Face
		}
		if ts, ok := set[t.Name]; ok {
			row.Default = &ts
		}
		for _, hv := range hosts {
			if h, ok := inv.Host(hv.Name); ok {
				row.Hosts[h.Name] = s.Kernel.TierFor(t.Name, h)
			}
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	return rows
}

// setAgentTiers 批量改按助手的档位：只有所有者能在当场验证之后改，助手必须是现有的 MCP 令牌或会话令牌。
func (s *Server) setAgentTiers(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) || !s.requireVerified(w, r) {
		return
	}
	var in struct {
		Changes []kernel.AgentTierChange `json:"changes"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	toks, err := s.Auth.AgentTokens()
	if err != nil {
		writeErr(w, 500, "读取令牌失败")
		return
	}
	known := map[string]bool{}
	for _, t := range toks {
		known[t.Name] = true
	}
	for _, c := range in.Changes {
		if !known[c.Agent] {
			writeErr(w, 400, "没有名为 "+c.Agent+" 的令牌")
			return
		}
	}
	if err := s.Kernel.SetAgentTiers(r.Context(), actor(sessionOf(r)), in.Changes); err != nil {
		fail(w, err)
		return
	}
	s.tiers(w, r)
}

// forgetAgentTiers 在令牌吊销后清掉这个助手的档位；失败只记日志，不影响吊销本身。
func (s *Server) forgetAgentTiers(r *http.Request, name string) {
	if err := s.Kernel.ForgetAgentTiers(r.Context(), actor(sessionOf(r)), name); err != nil {
		s.Log.Warn("清除助手的档位失败", "agent", name, "err", err)
	}
}

func (s *Server) setDefaultTier(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) || !s.requireVerified(w, r) {
		return
	}
	var in struct {
		Tier kernel.Tier `json:"tier"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Kernel.SetDefaultTier(r.Context(), actor(sessionOf(r)), in.Tier); err != nil {
		fail(w, err)
		return
	}
	s.tiers(w, r)
}

func (s *Server) setHostTier(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) || !s.requireVerified(w, r) {
		return
	}
	var in struct {
		Tier kernel.Tier `json:"tier"` // 空表示跟随默认
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Kernel.SetHostTier(r.Context(), actor(sessionOf(r)), r.PathValue("name"), in.Tier); err != nil {
		fail(w, err)
		return
	}
	s.tiers(w, r)
}

// setAgentAuto 打开或关闭“增强采集自动更新”：和档位一样，只有所有者能在当场验证之后改。
func (s *Server) setAgentAuto(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) || !s.requireVerified(w, r) {
		return
	}
	var in struct {
		On bool `json:"on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Kernel.SetAgentAuto(r.Context(), actor(sessionOf(r)), in.On); err != nil {
		fail(w, err)
		return
	}
	s.tiers(w, r)
}

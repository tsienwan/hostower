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
	writeJSON(w, 200, map[string]any{"default": def, "hosts": hosts, "agentAuto": s.Kernel.AgentAuto()})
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

package gateway

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/hostbill"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/metrics"
	"github.com/tsienwan/hostower/internal/notify"
)

type hostView struct {
	inventory.Host
	Alias  string         `json:"alias,omitempty"` // 对外显示的名字；没设过就没有
	Status metrics.Status `json:"status"`
	// Lines 是这台主机实际生效的告警线（磁盘、内存、CPU）。
	Lines notify.Lines `json:"lines,omitempty"`
	// Maintenance 有值表示这台主机正在维护。
	Maintenance *notify.Maintenance `json:"maintenance,omitempty"`
	Billing     *hostbill.Info      `json:"billing,omitempty"` // 服务商、到期日和费用；没填过就没有
}

type groupView struct {
	inventory.Group
	Members []string `json:"members"`
}

func (s *Server) hosts(w http.ResponseWriter, r *http.Request) {
	inv := s.Kernel.Inventory()
	status := s.Sampler.All(true)
	var lines notify.AlertLines
	var maint map[string]notify.Maintenance
	if s.Notify != nil {
		lines, maint = s.Notify.Lines(), s.Notify.Maintenances()
	}
	var bills map[string]hostbill.Info
	if sessionOf(r).User.Role == "owner" { // 费用和续费页面只给所有者看
		var err error
		if bills, err = hostbill.All(r.Context(), s.DB, time.Now()); err != nil {
			s.Log.Warn("读取主机的服务商和费用失败", "err", err)
		}
	}
	hosts := []hostView{}
	for _, h := range inv.Hosts() {
		st, ok := status[h.Name]
		if !ok {
			st = metrics.Status{Host: h.Name}
		}
		h.Vars = nil // 主机变量可能含部署细节，列表里不返回
		hv := hostView{Host: h, Alias: s.Aliases.Of(h.Name), Status: st, Lines: lines.Of(h.Name)}
		if m, ok := maint[h.Name]; ok {
			hv.Maintenance = &m
		}
		if b, ok := bills[h.Name]; ok {
			hv.Billing = &b
		}
		hosts = append(hosts, hv)
	}
	groups := []groupView{}
	for _, g := range inv.Groups() {
		gv := groupView{Group: g, Members: []string{}}
		for _, m := range inv.Members(g) {
			gv.Members = append(gv.Members, m.Name)
		}
		groups = append(groups, gv)
	}
	writeJSON(w, 200, map[string]any{"hosts": hosts, "groups": groups})
}

// hostMetrics 返回一台主机的指标历史（已经落盘的部分）。
func (s *Server) hostMetrics(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := s.Kernel.Inventory().Host(name); !ok {
		writeErr(w, 404, "主机不存在")
		return
	}
	samples, err := s.Sampler.History(r.Context(), name, r.URL.Query().Get("range"))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"samples": samples})
}

type hostBody struct {
	Name        string           `json:"name"`
	Addr        string           `json:"addr"`
	Executor    string           `json:"executor"`
	Credential  string           `json:"credential"`
	Tags        []string         `json:"tags"`
	Sensitivity risk.Sensitivity `json:"sensitivity"`
}

func (s *Server) saveHost(w http.ResponseWriter, r *http.Request, create bool) {
	if !ownerOnly(w, r) {
		return
	}
	var in hostBody
	if !readJSON(w, r, &in) {
		return
	}
	if !create {
		in.Name = r.PathValue("name")
	}
	h := inventory.Host{Name: strings.TrimSpace(in.Name), Addr: strings.TrimSpace(in.Addr), Executor: in.Executor,
		Credential: strings.TrimSpace(in.Credential), Tags: in.Tags, Sensitivity: in.Sensitivity}
	// 保留页面上改不到的主机变量。
	if cur, ok := s.Kernel.Inventory().Host(h.Name); ok {
		h.Vars = cur.Vars
	}
	if err := s.SaveHost(h, create); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	typ := "inventory.host.updated"
	if create {
		typ = "inventory.host.created"
	}
	s.audit(r, audit.Entry{Type: typ, Host: h.Name, Message: "地址 " + h.Addr + "，敏感度 " + string(h.Sensitivity),
		Detail: map[string]any{"executor": h.Executor, "credential": h.Credential, "tags": h.Tags}})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) createHost(w http.ResponseWriter, r *http.Request) { s.saveHost(w, r, true) }
func (s *Server) updateHost(w http.ResponseWriter, r *http.Request) { s.saveHost(w, r, false) }

func (s *Server) deleteHost(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	name := r.PathValue("name")
	// 还有定时任务指向它时不让删：同名的新主机接入以后，这些任务会换到新机器上跑。
	if used := s.schedulesUsing(name); len(used) > 0 {
		writeErr(w, 400, "定时任务“"+strings.Join(used, "”、“")+"”还指向主机 "+name+"，先改掉或删掉这些任务")
		return
	}
	if err := s.DeleteHost(name); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	// 清掉按主机名记下的东西，以后同名的新主机从头开始。
	cleared := s.forgetHost(r.Context(), name)
	for _, grant := range s.Kernel.AppAutoL2() {
		if grant.Host != name {
			continue
		}
		target := kernel.AppUpdateTarget{Host: name, App: grant.App, Instance: grant.Instance}
		if err := s.Kernel.SetAppAutoL2(r.Context(), actor(sessionOf(r)), target, false); err != nil {
			s.Log.Warn("撤销已删除主机的应用自动更新授权失败", "host", name, "err", err)
		}
	}
	if had, err := s.Kernel.ForgetHostTier(r.Context(), actor(sessionOf(r)), name); err != nil {
		s.Log.Warn("清除已删除主机的档位失败", "host", name, "err", err)
	} else if had {
		cleared = append(cleared, "档位")
	}
	s.audit(r, audit.Entry{Type: "inventory.host.deleted", Host: name, Detail: map[string]any{"cleared": cleared}})
	writeJSON(w, 200, map[string]any{"ok": true})
}

// resolve 把“选择器或主机列表”解析成主机。
func (s *Server) resolve(selector string, names []string) ([]inventory.Host, error) {
	inv := s.Kernel.Inventory()
	if len(names) > 0 {
		out := make([]inventory.Host, 0, len(names))
		for _, n := range names {
			h, ok := inv.Host(n)
			if !ok {
				return nil, errors.New("主机 " + n + " 不存在")
			}
			out = append(out, h)
		}
		return out, nil
	}
	if strings.TrimSpace(selector) == "" {
		return nil, errors.New("请选择目标主机")
	}
	hs, err := inv.Select(selector)
	if err != nil {
		return nil, err
	}
	if len(hs) == 0 {
		return nil, errors.New("选择器没有匹配到任何主机")
	}
	return hs, nil
}

func (s *Server) selectHosts(w http.ResponseWriter, r *http.Request) {
	hs, err := s.resolve(r.URL.Query().Get("selector"), nil)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	names := make([]string, len(hs))
	for i, h := range hs {
		names[i] = h.Name
	}
	writeJSON(w, 200, map[string]any{"hosts": names})
}

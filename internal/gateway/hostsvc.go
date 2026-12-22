package gateway

import (
	"context"
	"errors"
	"net/http"
	"os"
	"sync"

	"github.com/tsienwan/hostower/internal/hostsvc"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 主机页的“服务”：列服务和看日志是只读查询；启动、停止、重启、开机启动开关都只是生成请求，判级、审批、审计照常。

// selfUnit 是面板自己的 systemd 服务名；不是用 systemd 运行的就为空。读的是本进程自己的信息，不触达主机。
var selfUnit = sync.OnceValue(func() string {
	b, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return ""
	}
	return hostsvc.SelfUnit(string(b))
})

var errNoService = errors.New("主机上没有这个服务")

func serviceGuard(host, unit string) string {
	return hostsvc.Guard(unit, host == inventory.LocalName, selfUnit())
}

func (s *Server) hostServices(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	out, _, err := s.Kernel.Query(r.Context(), actor(sessionOf(r)), name, hostsvc.ListCommand)
	if err != nil {
		fail(w, err)
		return
	}
	list := hostsvc.ParseList(out)
	for i := range list.Services {
		list.Services[i].Guard = serviceGuard(name, list.Services[i].Unit)
	}
	writeJSON(w, 200, map[string]any{"list": list, "panelInDocker": name == inventory.LocalName && selfContainer() != ""})
}

func (s *Server) serviceDetail(ctx context.Context, a kernel.Actor, host, unit string) (hostsvc.Detail, hostsvc.Perms, error) {
	cmd, err := hostsvc.DetailCommand(unit)
	if err != nil {
		return hostsvc.Detail{}, hostsvc.Perms{}, err
	}
	out, _, err := s.Kernel.Query(ctx, a, host, cmd)
	if err != nil {
		return hostsvc.Detail{}, hostsvc.Perms{}, err
	}
	d, p, ok := hostsvc.ParseDetail(out)
	if !ok {
		return d, p, errNoService
	}
	d.Guard = serviceGuard(host, d.Unit)
	d.Logs = kernel.Redact(d.Logs)
	return d, p, nil
}

func (s *Server) hostService(w http.ResponseWriter, r *http.Request) {
	d, _, err := s.serviceDetail(r.Context(), actor(sessionOf(r)), r.PathValue("name"), r.URL.Query().Get("unit"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, d)
}

// hostServiceAction 按这个服务现在的情况拼出 systemctl 命令，生成请求。
func (s *Server) hostServiceAction(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Unit   string `json:"unit"`
		Action string `json:"action"` // start | stop | restart | enable | disable
	}
	if !readJSON(w, r, &in) {
		return
	}
	req, err := s.doServiceAction(r.Context(), actor(sessionOf(r)), r.PathValue("name"), in.Unit, in.Action)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, req)
}

func (s *Server) doServiceAction(ctx context.Context, a kernel.Actor, host, unit, action string) (*kernel.Request, error) {
	d, p, err := s.serviceDetail(ctx, a, host, unit)
	if err != nil {
		return nil, err
	}
	cmd, intent, err := hostsvc.ActionCommand(p, d.Service, action)
	if err != nil {
		return nil, err
	}
	spec := kernel.CommandSpec{Hosts: []string{host}, Commands: map[string]string{host: cmd}, Intent: intent}
	if d.Guard == hostsvc.GuardPanel {
		spec.Declared = risk.L2 // 面板换了服务名时规则引擎认不出来，这里补上（只会往上取）
	}
	return s.Kernel.SubmitCommand(ctx, a, spec)
}

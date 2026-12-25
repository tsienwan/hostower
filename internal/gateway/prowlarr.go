package gateway

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/tsienwan/hostower/internal/apps"
)

// 授权范围只取自同一台主机的实际安装记录，不能由前端交来的名字推断。
// 已停止的实例允许保留，执行前还会核对实际的 Docker 项目、服务和网络。
func validateSearchPeers(ha hostApps, instance, raw string) error {
	peers, err := apps.ProwlarrAlephs(raw)
	if err != nil {
		return err
	}
	if ha.Error != "" {
		return errors.New(ha.Host + "：" + ha.Error)
	}
	busy := localSearchUsers(ha)
	for _, name := range peers {
		// 远端只是接入指引，不会访问这个主机上的 Docker 网络。
		if instance != "" && busy[name] != "" && busy[name] != instance {
			return errors.New("此 Aleph 已关联其他 Prowlarr，请先解除原关联")
		}
		a := findInstalled(ha, name)
		if name == instance || a == nil || !a.Known || a.Type != apps.TypeCompose || a.App != "aleph" || a.MovedTo != "" || len(a.Containers) != 1 || a.Containers[0].Name != name {
			return errors.New("请选择本机已安装且未迁出的 Aleph 实例")
		}
	}
	return nil
}

func (s *Server) checkSearchPeers(w http.ResponseWriter, r *http.Request, ha *hostApps, host, instance string, old, values map[string]string) bool {
	raw := values["aleph"]
	if old["aleph"] == "" && raw == "" && old["remote_aleph"] == "" && values["remote_aleph"] == "" && old["search_url"] == values["search_url"] {
		return true
	}
	if !ownerOnly(w, r) {
		return false
	}
	if ha == nil {
		records := s.installedRecords(r.Context(), actor(sessionOf(r)), []string{host})
		ha = &records[0]
	}
	if err := validateSearchPeers(*ha, instance, raw); err != nil {
		writeErr(w, 400, err.Error())
		return false
	}
	if values["remote_aleph"] != "" {
		if err := s.validateRemoteSearch(r, host, values); err != nil {
			writeErr(w, 400, err.Error())
			return false
		}
	}
	return true
}

func validateAdapterSource(ha hostApps, name string, revokeOnly bool) error {
	// 仅从适配器移除授权不需要访问索引，索引容器已经删除时也能执行。
	if revokeOnly {
		return nil
	}
	x := findInstalled(ha, name)
	if ha.Error != "" || x == nil || !x.Known || x.Type != apps.TypeCompose || x.App != "prowlarr" ||
		x.MovedTo != "" || len(x.Containers) != 1 || x.Containers[0].Name != name || !running(x) || searchUnready.MatchString(x.Containers[0].Status) {
		return errors.New("请选择同一主机上正在运行的 Prowlarr 实例")
	}
	return nil
}

// 移走或卸载搜索来源前先解除引用，避免新的同名实例继承访问路径。
func linkedSearch(ha hostApps, name string) error {
	for _, x := range ha.Installed {
		if x.App == apps.SearchAdapter && x.MovedTo == "" && x.Params["prowlarr"] == name {
			return errors.New("请先卸载关联的独立搜索适配器或更换搜索来源")
		}
		if x.App != "prowlarr" || x.MovedTo != "" {
			continue
		}
		peers, err := apps.ProwlarrAlephs(x.Params["aleph"])
		if err != nil {
			return err
		}
		if slices.Contains(peers, name) {
			return errors.New("请先在 Prowlarr 的修改设置中解除与此 Aleph 的关联")
		}
	}
	return nil
}

// 关联列表只暴露候选实例、状态和经校验的公开地址，不带助手配置或密钥引用。
// 走 installedRecords 避免为选择容器而逐个查询镜像更新。
func searchCandidates(rows []hostApps) []hostApps {
	out := make([]hostApps, 0, len(rows))
	for _, h := range rows {
		view := hostApps{Host: h.Host, Error: h.Error, Installed: []installedView{}}
		busy := localSearchUsers(h)
		for _, v := range h.Installed {
			if !v.Known || v.Type != apps.TypeCompose || v.App != "aleph" || v.MovedTo != "" || len(v.Containers) != 1 || v.Containers[0].Name != v.Instance {
				continue
			}
			rec := apps.Record{App: v.App, Type: v.Type, Version: v.Version, Instance: v.Instance}
			if endpoint := v.Params["public_url"]; apps.AlephPublicEndpoint(endpoint) {
				rec.Params = map[string]string{"public_url": endpoint}
			}
			view.Installed = append(view.Installed, installedView{SearchOwner: busy[v.Instance], Known: true, Installed: apps.Installed{Record: rec, Containers: []apps.Container{{Name: v.Instance, State: v.Containers[0].State}}}})
		}
		out = append(out, view)
	}
	return out
}

// 外机的实例名只用于选择和指引。既不把它当作本机容器，也不向它推送密钥。
func (s *Server) validateRemoteSearch(r *http.Request, host string, v map[string]string) error {
	names, err := apps.ProwlarrRemoteAlephs(v["remote_aleph"])
	if err != nil {
		return err
	}
	targets := map[string][]string{}
	var hosts []string
	for _, key := range names {
		h, instance, _ := strings.Cut(key, "/")
		if h == host {
			return errors.New("本机实例请在关联 Aleph 实例中选择")
		}
		if len(targets[h]) == 0 {
			hosts = append(hosts, h)
		}
		targets[h] = append(targets[h], instance)
	}
	a := actor(sessionOf(r))
	for _, h := range s.installedRecords(r.Context(), a, hosts) {
		if err := validateSearchPeers(h, "", strings.Join(targets[h.Host], ",")); err != nil {
			return errors.New(h.Host + "：" + err.Error())
		}
	}
	if v["search_url"] != "" {
		return nil
	}
	views := s.detectAll(r.Context(), a, append(hosts, host))
	for _, h := range hosts {
		if views[host] == nil || views[h] == nil || appTunnel(*views[host], *views[h], v["bind"]) != v["bind"] {
			return errors.New(h + "：无法确认共同隧道，请检查监听地址或使用 HTTPS 反代")
		}
	}
	return nil
}

// 已停机的搜索实例仍拥有已配置的网络。以安装记录判断归属，不能只看运行中的端点。
func localSearchUsers(h hostApps) map[string]string {
	out := map[string]string{}
	for _, v := range h.Installed {
		if v.App != "prowlarr" || v.Type != apps.TypeCompose || v.MovedTo != "" {
			continue
		}
		names, err := apps.ProwlarrAlephs(v.Params["aleph"])
		if err != nil {
			continue
		}
		for _, name := range names {
			if out[name] != "" && out[name] != v.Instance {
				out[name] = "!"
			} else {
				out[name] = v.Instance
			}
		}
	}
	return out
}

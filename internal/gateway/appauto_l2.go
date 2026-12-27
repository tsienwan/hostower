package gateway

import (
	"maps"
	"net/http"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
)

// 开启时按主机重新读取安装记录，不允许给不存在的实例预授权；撤销时主机可以离线。
func (s *Server) appAutoL2(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) || !s.requireVerified(w, r) {
		return
	}
	var in struct {
		Host, App, Instance string
		On                  *bool
	}
	if !readJSON(w, r, &in) {
		return
	}
	t := kernel.AppUpdateTarget{Host: in.Host, App: in.App, Instance: in.Instance}
	if in.On == nil || t.Host == "" || t.App == "" || !apps.InstanceRe.MatchString(t.Instance) {
		writeErr(w, 400, kernel.ErrAppTargetChanged.Error())
		return
	}
	a := actor(sessionOf(r))
	if *in.On {
		s.appAuto.mu.Lock()
		enabled := s.appAuto.enabled
		s.appAuto.mu.Unlock()
		if !enabled {
			writeErr(w, 400, "自动发起更新没有打开")
			return
		}
		t.HostScope = s.Kernel.AppHostScope(t.Host)
		app, known := s.apps.Get(t.App)
		ok := false
		if known && t.HostScope != "" {
			for _, ha := range s.installedRecords(r.Context(), a, []string{t.Host}) {
				if ha.Error != "" || ha.Host != t.Host {
					continue
				}
				for _, x := range ha.Installed {
					if x.App == t.App && x.Type == app.Type && x.Instance == t.Instance && x.MovedTo == "" {
						ok = true
					}
				}
			}
		}
		if !ok {
			writeErr(w, 409, kernel.ErrAppTargetChanged.Error())
			return
		}
	}
	if err := s.Kernel.SetAppAutoL2(r.Context(), a, t, *in.On); err != nil {
		fail(w, err)
		return
	}
	s.appAutoStatus(w, r)
}

// 两次读主机之间可能更换实例。逐项比对真正生成命令的记录，不能借用第一轮的应用名。
func (s *Server) bindAutoUpdates(p *actionPlan, targets []appTarget, app, version string, newTags map[appTarget]map[string]string, scopes map[string]string) error {
	want := make(map[appTarget]bool, len(targets))
	for _, t := range targets {
		want[t] = true
	}
	if len(want) != len(targets) || len(p.items) != len(targets) {
		return kernel.ErrAppTargetChanged
	}
	for i, pt := range p.plan {
		scope := scopes[pt.host]
		if scope == "" || scope != s.Kernel.AppHostScope(pt.host) {
			return kernel.ErrAppTargetChanged
		}
		var checks []string
		for _, item := range p.items {
			if item.host != pt.host {
				continue
			}
			t := appTarget{Host: item.host, Instance: item.instance}
			if !want[t] || item.rec.Instance != t.Instance || item.rec.App != app {
				return kernel.ErrAppTargetChanged
			}
			// 两次查询间标签变化或查询失败时，不沿用旧的去重键提交另一项更新。
			if item.version != version || !maps.Equal(item.newTags, newTags[t]) {
				return kernel.ErrAppTargetChanged
			}
			delete(want, t)
			checks = append(checks, apps.CheckUpdateRecord(item.rec))
			p.plan[i].updates = append(p.plan[i].updates, kernel.AppUpdateTarget{
				Host: t.Host, Instance: t.Instance, App: app, Version: item.version, HostScope: scope,
			})
		}
		// 该主机任何一项安装记录过期都停下，避免只改到一半，或用旧命令覆盖新配置。
		p.plan[i].command = inOrder(append(checks, pt.command))
		if len(p.plan[i].updates) == 0 {
			return kernel.ErrAppTargetChanged
		}
	}
	if len(want) != 0 {
		return kernel.ErrAppTargetChanged
	}
	return nil
}

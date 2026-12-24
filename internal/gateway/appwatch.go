package gateway

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/notify"
)

// 应用健康检查：每 5 分钟用“已安装”列表同一条只读查询（apps.ListCommand，L0）看一遍每台主机上应用实例的容器，
// 把每个实例正常与否交给通知中心（它负责“连续两次才通知”和“恢复了再说一声”）。
// 只认这几种问题：容器异常退出（退出码不是 0，也不是被停止时的 137、143）、在反复重启、自带的健康检查不通过、
// 容器应用的容器全不见了。所有者自己停掉的（docker stop 的退出码）不算；正在对这个应用执行的请求期间不看。
// 没有启用的通知渠道订阅“应用不正常”或“应用恢复正常”时整个检查不做。

const (
	appWatchFirst = 3 * time.Minute
	appWatchEvery = 5 * time.Minute
)

// appWatchActor 是后台检查的发起人。它只做只读查询。
var appWatchActor = kernel.Actor{ID: "system:app-watch", Name: "应用健康检查", Kind: kernel.System, Entry: "schedule"}

// RunAppWatch 是应用健康检查的后台循环。
func (s *Server) RunAppWatch(ctx context.Context) {
	t := time.NewTimer(appWatchFirst)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if s.Notify != nil && (s.Notify.Subscribed("app.down") || s.Notify.Subscribed("app.recovered")) {
			s.appWatchOnce(ctx)
		}
		t.Reset(appWatchEvery)
	}
}

func (s *Server) appWatchOnce(ctx context.Context) {
	busy := appsBusy(s.Kernel.List(200))
	for _, h := range s.Kernel.Inventory().Hosts() {
		if ctx.Err() != nil {
			return
		}
		qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		res, _, err := s.Kernel.Query(qctx, appWatchActor, h.Name, apps.ListCommand)
		cancel()
		if err != nil {
			continue // 离线、暂停执行：主机离线另有通知，这里不猜
		}
		list, _ := apps.ParseListDigests(res)
		seen := map[string]bool{}
		for _, x := range list {
			seen[x.Instance] = true
			if busy.has(h.Name, x.App) {
				s.Notify.AppPause(h.Name, x.Instance)
				continue
			}
			title := x.App
			if a, ok := s.apps.Get(x.App); ok {
				title = a.Title
			}
			problem, detail := appProblem(x)
			s.Notify.AppHealth(notify.AppCheck{Host: h.Name, Instance: x.Instance, Title: title, Problem: problem, Detail: detail})
		}
		s.Notify.AppsSeen(h.Name, seen)
	}
}

// appsBusy 是正在等批准或正在执行的应用请求涉及的“主机/应用”：带来源标记（app:、app-config:、app-sso:）的按应用名记，
// 不带的（启停、更新、卸载、迁移）只要命令碰到了应用目录，就把整台主机记成忙。
func appsBusy(reqs []*kernel.Request) busyMap {
	out := busyMap{}
	for _, r := range reqs {
		if r.State != kernel.StatePending && r.State != kernel.StateRunning {
			continue
		}
		name := ""
		if _, rest, ok := strings.Cut(r.Snippet, ":"); ok && strings.HasPrefix(r.Snippet, "app") {
			name, _, _ = strings.Cut(rest, "@")
		}
		if strings.HasPrefix(r.Snippet, memorySource) {
			name = "" // 会重启接着的几个 Hermes，不只标记里的那一个：按整台主机算
		}
		for _, t := range r.Targets {
			if name != "" {
				out[t.Host+"/"+name] = true
			}
			// 不带来源标记的应用操作（启停、更新、卸载、迁移）：这台主机上的应用这一轮都先不看。
			if name == "" && strings.Contains(t.Command, "/.hostower/apps/") {
				out[t.Host+"/*"] = true
			}
		}
	}
	return out
}

// busyMap 的键是“主机/应用”；“主机/*”表示这台主机上有不带来源标记的应用操作，任何应用都算忙。
type busyMap map[string]bool

func (b busyMap) has(host, app string) bool { return b[host+"/"+app] || b[host+"/*"] }

var exitCode = regexp.MustCompile(`^Exited \((-?\d+)\)`)

// appProblem 看一个实例的容器有没有问题。返回 notify 里的问题种类（空表示正常）和给人看的容器状态。
func appProblem(x apps.Installed) (string, string) {
	if x.MovedTo != "" || x.Type != apps.TypeCompose {
		return "", "" // 迁走了的、命令行工具：没有要常驻的容器
	}
	if len(x.Containers) == 0 {
		return notify.AppMissing, ""
	}
	problem := ""
	var bad []string
	rank := map[string]int{"": 0, notify.AppUnhealthy: 1, notify.AppStopped: 2, notify.AppRestarting: 3}
	for _, c := range x.Containers {
		p := ""
		switch {
		case c.State == "restarting":
			p = notify.AppRestarting
		case c.State == "dead":
			p = notify.AppStopped
		case c.State == "exited":
			if m := exitCode.FindStringSubmatch(c.Status); m != nil && m[1] != "0" && m[1] != "137" && m[1] != "143" {
				p = notify.AppStopped
			}
		case c.State == "running" && strings.Contains(c.Status, "(unhealthy)"):
			p = notify.AppUnhealthy
		}
		if p == "" {
			continue
		}
		bad = append(bad, c.Name+"："+c.Status)
		if rank[p] > rank[problem] {
			problem = p
		}
	}
	return problem, strings.Join(bad, "；")
}

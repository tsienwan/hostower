package gateway

import (
	"testing"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/notify"
)

func TestAppProblem(t *testing.T) {
	inst := func(cs ...apps.Container) apps.Installed {
		return apps.Installed{Record: apps.Record{App: "lumibox", Type: apps.TypeCompose, Instance: "drive"}, Containers: cs}
	}
	c := func(state, status string) apps.Container {
		return apps.Container{Name: "drive-app-1", State: state, Status: status}
	}
	cases := []struct {
		x    apps.Installed
		want string
	}{
		{inst(c("running", "Up 3 hours")), ""},
		{inst(c("running", "Up 3 hours (healthy)")), ""},
		{inst(c("exited", "Exited (0) 2 hours ago")), ""},   // 自己停的、一次性的初始化容器
		{inst(c("exited", "Exited (137) 2 hours ago")), ""}, // docker stop 超时后被杀
		{inst(c("exited", "Exited (143) 2 hours ago")), ""},
		{inst(c("exited", "Exited (1) 2 minutes ago")), notify.AppStopped},
		{inst(c("dead", "Dead")), notify.AppStopped},
		{inst(c("running", "Up 5 minutes (unhealthy)")), notify.AppUnhealthy},
		{inst(c("running", "Up 5 minutes (unhealthy)"), c("restarting", "Restarting (1) 10 seconds ago")), notify.AppRestarting},
		{inst(), notify.AppMissing},
		{apps.Installed{Record: apps.Record{App: "codex", Type: "cli", Instance: "codex"}}, ""},
		{apps.Installed{Record: apps.Record{App: "lumibox", Type: apps.TypeCompose, Instance: "drive", MovedTo: "web-2"}}, ""},
	}
	for i, tc := range cases {
		if got, _ := appProblem(tc.x); got != tc.want {
			t.Errorf("%d：%q，应该是 %q", i, got, tc.want)
		}
	}
}

func TestAppsBusy(t *testing.T) {
	reqs := []*kernel.Request{
		{State: kernel.StateRunning, Snippet: "app-config:lumibox@0.1.35-1", Targets: []*kernel.Target{{Host: "web-1"}}},
		{State: kernel.StatePending, Targets: []*kernel.Target{{Host: "web-2", Command: "cd ~/.hostower/apps/sso && docker compose stop"}}},
		{State: kernel.StateDone, Snippet: "app:authelia@4.39.0-1", Targets: []*kernel.Target{{Host: "web-3"}}},
		{State: kernel.StateRunning, Targets: []*kernel.Target{{Host: "web-3", Command: "uptime"}}},
	}
	b := appsBusy(reqs)
	if !b.has("web-1", "lumibox") || b.has("web-1", "authelia") {
		t.Fatalf("带来源标记的只算这个应用：%v", b)
	}
	if !b.has("web-2", "authelia") {
		t.Fatalf("碰到应用目录的整台主机都算忙：%v", b)
	}
	if b.has("web-3", "authelia") {
		t.Fatalf("已经结束的请求和别的命令不算：%v", b)
	}
}

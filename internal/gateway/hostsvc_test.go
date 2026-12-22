package gateway

import (
	"context"
	"errors"
	"testing"

	"github.com/tsienwan/hostower/internal/hostsvc"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func TestHostServices(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	state := func(unit string) hostsvc.Detail {
		t.Helper()
		d, _, err := s.serviceDetail(ctx, testOwner, "web-1", unit)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	run := func(unit, action string, want risk.Level) {
		t.Helper()
		req, err := s.doServiceAction(ctx, testOwner, "web-1", unit, action)
		if err != nil {
			t.Fatal(err)
		}
		if req.State != kernel.StatePending || req.Level != want {
			t.Fatalf("%s %s 应是等批准的 %s：%s %s", action, unit, want, req.State, req.Level)
		}
		if _, err := s.Kernel.Approve(ctx, req.ID, testOwner, kernel.Proof{Digest: req.Digest, Reauthed: true, Typed: req.Confirm}); err != nil {
			t.Fatal(err)
		}
		waitState(t, s, req.ID, kernel.StateDone)
	}

	if d := state("nginx.service"); d.State != hostsvc.StateRunning || d.Boot != "on" || d.Logs == "" || d.Memory == 0 {
		t.Fatalf("nginx 应在运行：%+v", d)
	}
	run("nginx.service", "stop", risk.L1)
	run("nginx.service", "disable", risk.L1)
	if d := state("nginx.service"); d.State != hostsvc.StateStopped || d.Boot != "off" {
		t.Errorf("停掉、关掉开机启动之后：%+v", d)
	}
	run("ssh.service", "restart", risk.L2)

	if _, err := s.doServiceAction(ctx, testOwner, "web-1", "nope.service", "start"); !errors.Is(err, errNoService) {
		t.Errorf("没有的服务：%v", err)
	}
	for _, bad := range [][2]string{{"cron", "stop"}, {"cron.service", "mask"}, {"dbus.service", "enable"}, {"a;id.service", "stop"}} {
		if _, err := s.doServiceAction(ctx, testOwner, "web-1", bad[0], bad[1]); err == nil {
			t.Errorf("%v 不该通过", bad)
		}
	}
	// AI 不能借这里绕过人：它提交的照样等批准。
	ai := kernel.Actor{ID: "ai", Name: "ai", Kind: kernel.AI, Entry: "mcp", MaxLevel: risk.L2}
	if req, err := s.doServiceAction(ctx, ai, "web-1", "cron.service", "restart"); err != nil || req.State != kernel.StatePending {
		t.Errorf("AI 提交的应等批准：%v", err)
	}
	if serviceGuard("web-1", "docker.service") != hostsvc.GuardDocker || serviceGuard(inventory.LocalName, "caddy.service") != hostsvc.GuardProxy {
		t.Error("后果的分类")
	}
}

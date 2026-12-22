package gateway

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/kernel"
)

func TestHostMaintenanceAPI(t *testing.T) {
	s := withHub(t, appSetup(t))
	in := func(d time.Duration) string { return fmt.Sprintf(`{"until":%d}`, time.Now().Add(d).UnixMilli()) }
	if w := as("operator", s.hostMaintenance, "PUT", in(time.Hour), "name", "web-1"); w.Code != 403 {
		t.Fatalf("不能批准请求的人不能设：%d", w.Code)
	}
	if w := as("owner", s.hostMaintenance, "PUT", in(time.Hour), "name", "nope"); w.Code != 404 {
		t.Fatalf("主机不存在：%d", w.Code)
	}
	for _, d := range []time.Duration{-time.Hour, 40 * 24 * time.Hour} {
		if w := as("owner", s.hostMaintenance, "PUT", in(d), "name", "web-1"); w.Code != 400 {
			t.Fatalf("时间不对应拒绝：%d", w.Code)
		}
	}
	if lastAudit(t, s) != "" || len(s.Notify.Maintenances()) != 0 {
		t.Fatal("被拒绝的不该有任何改动")
	}
	if w := as("ops", s.hostMaintenance, "PUT", in(time.Hour), "name", "web-1"); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if a := lastAudit(t, s); !strings.Contains(a, `"host.maintenance"`) || !strings.Contains(a, `"host":"web-1"`) {
		t.Fatalf("应写审计：%s", a)
	}
	if m, ok := s.Notify.Maintenances()["web-1"]; !ok || m.By != "ops" || m.Auto {
		t.Fatalf("%+v", m)
	}
	if w := as("owner", s.hostMaintenance, "DELETE", "", "name", "web-1"); w.Code != 200 || len(s.Notify.Maintenances()) != 0 {
		t.Fatalf("提前结束：%d", w.Code)
	}
	if a := lastAudit(t, s); !strings.Contains(a, `"host.maintenance.ended"`) {
		t.Fatalf("提前结束应写审计：%s", a)
	}
}

// 经面板重启主机：自动维护 15 分钟；别的命令不会；已经设得更长的不改。
func TestRebootMaintenance(t *testing.T) {
	s := withHub(t, appSetup(t))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	go func() { close(started); s.RunRebootMaintenance(ctx) }()
	<-started
	time.Sleep(50 * time.Millisecond)

	runApproved(t, s, "web-2", "touch /tmp/a")
	runApproved(t, s, "web-1", "sudo -n shutdown -r +1 'Hostower: 系统维护重启'")
	wait := func(f func() bool) bool {
		for i := 0; i < 100 && !f(); i++ {
			time.Sleep(20 * time.Millisecond)
		}
		return f()
	}
	if !wait(func() bool { _, ok := s.Notify.Maintenances()["web-1"]; return ok }) {
		t.Fatal("重启主机应自动进入维护")
	}
	m := s.Notify.Maintenances()["web-1"]
	if left := time.Until(time.UnixMilli(m.Until)); !m.Auto || left < 14*time.Minute || left > 15*time.Minute {
		t.Fatalf("应该是 15 分钟：%+v %s", m, left)
	}
	time.Sleep(100 * time.Millisecond)
	if _, ok := s.Notify.Maintenances()["web-2"]; ok {
		t.Fatal("不是重启，不该进入维护")
	}
	recs, _ := s.Kernel.Audit().List(context.Background(), 0, 50)
	n := 0
	for _, r := range recs {
		if strings.Contains(string(r.Body), `"host.maintenance"`) {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("同一次重启只记一条审计：%d", n)
	}

	// 自己设得更长：不缩短。
	long := time.Now().Add(4 * time.Hour).UnixMilli()
	as("owner", s.hostMaintenance, "PUT", fmt.Sprintf(`{"until":%d}`, long), "name", "web-2")
	now := time.Now()
	s.rebootStarted(ctx, &kernel.Request{ID: "rq_x", State: kernel.StateRunning, Targets: []*kernel.Target{{Host: "web-2", Command: "reboot", State: "running", StartedAt: &now}}})
	if got := s.Notify.Maintenances()["web-2"]; got.Until != long || got.Auto {
		t.Fatalf("更长的维护不该被改：%+v", got)
	}
}

package notify

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/metrics"
)

func maintFor(d time.Duration) Maintenance {
	now := time.Now()
	return Maintenance{Until: now.Add(d).UnixMilli(), At: now.UnixMilli(), By: "owner"}
}

func TestCheckMaintenance(t *testing.T) {
	now := time.Now()
	for d, ok := range map[time.Duration]bool{-time.Minute: false, 0: false, time.Minute: true, 30 * 24 * time.Hour: true, 31 * 24 * time.Hour: false} {
		if err := CheckMaintenance(now.Add(d).UnixMilli(), now); (err == nil) != ok {
			t.Errorf("%s：%v", d, err)
		}
	}
}

func TestMaintenanceOffline(t *testing.T) {
	h := newHub(t)
	up, down := metrics.Status{Known: true, Online: true}, metrics.Status{Known: true, Error: "连接超时"}
	see := func(st metrics.Status) string {
		h.onHosts(map[string]metrics.Status{"web-1": st, "web-2": up})
		return events(drain(h))
	}
	// 让“离线了多久”看起来已经超过两分钟。
	aged := func() string {
		h.mu.Lock()
		h.hostState["web-1"].since = time.Now().Add(-3 * time.Minute)
		h.mu.Unlock()
		h.checkOffline()
		return events(drain(h))
	}
	see(up)

	// 维护中离线、恢复，都不说。
	if err := h.SetMaintenance("web-1", maintFor(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := see(down) + aged() + see(up); got != "" {
		t.Fatalf("维护中不该通知：%s", got)
	}
	// 维护中离线，到时间还没回来：照常通知；之后恢复也照常。
	see(down)
	aged()
	if ended := h.expireMaintenance(time.Now().Add(2 * time.Hour)); len(ended) != 1 || ended[0] != "web-1" {
		t.Fatalf("应该到期：%v", ended)
	}
	if got := aged(); got != "host.offline:crit" {
		t.Fatalf("结束后还离线，应该通知：%s", got)
	}
	// 通知过离线以后才设的维护，期间恢复了：结束时补一条恢复。
	h.SetMaintenance("web-1", maintFor(time.Hour))
	if got := see(up); got != "" {
		t.Fatalf("维护中恢复先不说：%s", got)
	}
	if was, err := h.EndMaintenance("web-1"); err != nil || !was {
		t.Fatal(was, err)
	}
	if got := events(drain(h)); got != "host.online:ok" {
		t.Fatalf("结束时应补一条恢复：%s", got)
	}
	// 通知过离线，维护中恢复了又掉线：结束时还是离线，不重复通知。
	see(down)
	aged()
	h.SetMaintenance("web-1", maintFor(time.Hour))
	see(up)
	see(down)
	h.EndMaintenance("web-1")
	if got := events(drain(h)) + aged(); got != "" {
		t.Fatalf("已经通知过的离线不该再发：%s", got)
	}
	if was, _ := h.EndMaintenance("web-1"); was {
		t.Fatal("没在维护中")
	}
}

func TestMaintenanceOthers(t *testing.T) {
	h := newHub(t)
	h.SetMaintenance("web-1", maintFor(time.Hour))
	app := func(problem string) string {
		h.AppHealth(AppCheck{Host: "web-1", Instance: "drive", Title: "Lumibox", Problem: problem})
		return events(drain(h))
	}
	cert := CertExpiry{Host: "web-1", Name: "example.com", Expiry: "2026-12-30", Days: 2}

	// 资源、应用、证书在期间都不说。
	if got, _ := feed(h, resStatus(100, 99, 99), time.Now(), 30*time.Minute); len(got) != 0 {
		t.Fatalf("维护中不该有资源告警：%s", events(got))
	}
	if got := app(AppStopped) + app(AppStopped) + app(AppStopped); got != "" {
		t.Fatalf("维护中不该有应用通知：%s", got)
	}
	h.CertExpiring(cert)
	h.CertExpiring(cert)
	if got := events(drain(h)); got != "" {
		t.Fatalf("维护中不该有证书通知：%s", got)
	}
	// 面板重启后还在维护。
	h2, err := New(h.db, h.secrets, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if m := h2.Maintenances()["web-1"]; m.By != "owner" || m.Until <= time.Now().UnixMilli() {
		t.Fatalf("重启后维护丢了：%+v", m)
	}

	// 结束：证书马上补上；应用、资源从头计，还有问题照常通知。
	h.EndMaintenance("web-1")
	if got := events(drain(h)); got != "cert.expiring:crit" {
		t.Fatalf("应补发证书提醒：%s", got)
	}
	if got := app(AppStopped); got != "" {
		t.Fatalf("维护中看到的不算数，要重新连续两次：%s", got)
	}
	if got := app(AppStopped); got != "app.down:crit" {
		t.Fatalf("还有问题应照常通知：%s", got)
	}
	got, now := feed(h, resStatus(10, 10, 99), time.Now(), 6*time.Minute)
	if events(got) != "host.disk:warn" {
		t.Fatalf("还有问题应照常通知：%s", events(got))
	}

	// 通知过的问题在维护中好了：结束以后的检查再说恢复。
	h.SetMaintenance("web-1", Maintenance{Until: now.Add(time.Hour).UnixMilli(), By: "owner"})
	if got := app(""); got != "" {
		t.Fatalf("维护中先不说恢复：%s", got)
	}
	if got, _ := feed(h, resStatus(10, 10, 10), now, 20*time.Minute); len(got) != 0 {
		t.Fatalf("维护中先不说恢复：%s", events(got))
	}
	h.EndMaintenance("web-1")
	if got := app(""); got != "app.recovered:ok" {
		t.Fatalf("应说应用恢复：%s", got)
	}
	if got, _ := feed(h, resStatus(10, 10, 10), now, 6*time.Minute); events(got) != "host.disk:ok" {
		t.Fatalf("应说磁盘恢复：%s", events(got))
	}
	// 删除主机：不补任何通知。
	h.SetMaintenance("web-1", maintFor(time.Hour))
	h.CertExpiring(CertExpiry{Host: "web-1", Name: "b.example.com", Expiry: "2026-12-30", Days: 2})
	if was, err := h.ForgetMaintenance("web-1"); !was || err != nil || events(drain(h)) != "" {
		t.Fatal("清掉维护不该发通知", was, err)
	}
}

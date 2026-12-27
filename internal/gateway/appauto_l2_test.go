package gateway

import (
	"context"
	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAppAutoL2Isolation(t *testing.T) {
	s := appSetupInventory(t, strings.ReplaceAll(appInventory, "executor: sim", "executor: ssh, sensitivity: high"))
	ctx := context.Background()
	a := testOwner
	a.MaxLevel = risk.L3
	for _, host := range []string{"web-1", "web-2"} {
		installOld(t, s, host)
	}
	if err := s.Kernel.SetAppAuto(ctx, a, true); err != nil {
		t.Fatal(err)
	}
	s.appAuto.enabled = true
	grant := kernel.AppUpdateTarget{Host: "web-1", App: "redis", Instance: "cache", HostScope: s.Kernel.AppHostScope("web-1")}
	if err := s.Kernel.SetAppAutoL2(ctx, a, grant, true); err != nil {
		t.Fatal(err)
	}
	if n, err := s.autoUpdateCheck(ctx); err != nil || n != 2 {
		t.Fatal("同名实例应按授权范围分单", n, err)
	}
	seen := map[string]kernel.State{}
	for _, r := range s.Kernel.List(10) {
		if r.Actor.ID != kernel.AppUpdateActorID {
			continue
		}
		if len(r.Targets) != 1 || r.Level != risk.L2 {
			t.Fatal("高敏感主机的更新应为独立 L2 请求", r.Level)
		}
		host := r.Targets[0].Host
		if host == "web-1" {
			r = waitState(t, s, r.ID, kernel.StateDone)
		}
		seen[host] = r.State
	}
	if seen["web-1"] != kernel.StateDone || seen["web-2"] != kernel.StatePending {
		t.Fatal("未授权的同名实例必须保留待审批状态", seen)
	}
}

func TestAppAutoL2Settings(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	a := testOwner
	a.MaxLevel = risk.L3
	if err := s.Kernel.SetAppAuto(ctx, a, true); err != nil {
		t.Fatal(err)
	}
	installOld(t, s, "web-1")
	installOld(t, s, "web-2")
	const payload = `{"host":"web-1","app":"redis","instance":"cache","on":true}`
	send := func(role string, authOK bool, body string, status int) {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/v1/apps/auto/l2", strings.NewReader(body))
		sess := &auth.Session{Dev: authOK, User: &auth.User{ID: "u1", Name: "owner", Role: role}}
		w := httptest.NewRecorder()
		s.appAutoL2(w, r.WithContext(context.WithValue(ctx, ctxKey{}, sess)))
		if w.Code != status {
			t.Fatalf("应返回 %d，得到 %d %s", status, w.Code, w.Body)
		}
	}
	send("ops", true, payload, 403)
	send("owner", false, payload, 403)
	send("owner", true, payload, 400)
	s.appAuto.enabled = true
	send("owner", true, strings.Replace(payload, "redis", "aleph", 1), 409)
	send("owner", true, strings.Replace(payload, "cache", "missing", 1), 409)
	send("owner", true, payload, 200)
	if n, err := s.autoUpdateCheck(ctx); err != nil || n != 2 {
		t.Fatal("已授权和未授权的同名实例不能合单", n, err)
	}
	for _, r := range s.Kernel.List(10) {
		if r.Actor.ID == kernel.AppUpdateActorID && (len(r.Targets) != 1 || r.State != kernel.StatePending) {
			t.Fatal("模拟主机不能被自动放行", r.State)
		}
	}
	if err := s.Kernel.SetAppAuto(ctx, a, false); err != nil {
		t.Fatal(err)
	}
	send("owner", true, strings.Replace(payload, "true", "false", 1), 200)
	if len(s.Kernel.AppAutoL2()) != 0 {
		t.Fatal("总开关关闭后也应能撤销")
	}
}

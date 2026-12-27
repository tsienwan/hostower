package kernel_test

import (
	"context"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func TestAppAutoL2Scope(t *testing.T) {
	k, _ := agentSetup(t)
	ctx := context.Background()
	u := kernel.AppUpdateTarget{Host: "web-1", HostScope: k.AppHostScope("web-1"), Instance: "panel-1", App: "panel", Version: "1.1"}
	if len(k.AppAutoL2()) != 0 || k.SetAppAutoL2(ctx, owner3, u, true) == nil {
		t.Fatal("不能在总开关关闭时预授权")
	}
	if err := k.SetAppAuto(ctx, owner3, true); err != nil {
		t.Fatal(err)
	}
	chat := owner3
	chat.Entry = "chat"
	for _, a := range []kernel.Actor{owner, chat, ai, appUpdater} {
		if err := k.SetAppAutoL2(ctx, a, u, true); err == nil {
			t.Fatal("不应允许修改实例授权", a)
		}
	}
	spec := cmd("docker compose pull", "web-1")
	spec.Declared = risk.L2
	spec.Snippet = "app-auto:panel@1.1"
	spec.AppUpdates = []kernel.AppUpdateTarget{u}
	submit := func(a kernel.Actor, s kernel.CommandSpec, auto bool) *kernel.Request {
		t.Helper()
		r, err := k.SubmitCommand(ctx, a, s)
		if err != nil {
			t.Fatal(err)
		}
		if !auto {
			if r.State != kernel.StatePending || len(r.Approvals) != 0 {
				t.Fatalf("更新应等待人工核对 %s %+v", r.State, s)
			}
		} else if got := wait(t, k, r.ID); got.Level != risk.L2 || len(got.Approvals) != 1 || got.Approvals[0].By != kernel.AppApprover || !strings.Contains(got.Approvals[0].Policy, "web-1/panel-1") {
			t.Fatal("没有按指定实例放行", got)
		}
		return r
	}
	before := submit(appUpdater, spec, false)
	if err := k.SetAppAutoL2(ctx, owner3, u, true); err != nil {
		t.Fatal(err)
	}
	if old, _ := k.Get(before.ID); old.State != kernel.StatePending {
		t.Fatal("不能追认待审请求")
	}
	submit(appUpdater, spec, true)
	submit(owner3, spec, false)
	other := u
	other.Instance = "panel-2"
	wrong := u
	wrong.App = "another"
	foreign := u
	foreign.Host = "web-2"
	foreign.HostScope = k.AppHostScope(foreign.Host)
	for _, entries := range [][]kernel.AppUpdateTarget{nil, {other}, {wrong}, {foreign}, {u, other}, {u, u}} {
		bad := spec
		bad.AppUpdates = entries
		if len(entries) == 1 {
			bad.Snippet = "app-auto:" + entries[0].App + "@1.1"
		}
		if r := submit(appUpdater, bad, false); r.Digest == before.Digest {
			t.Fatal("变更实例没有更新摘要")
		}
	}
	l3 := spec
	l3.Declared = risk.L3
	submit(appUpdater, l3, false)
	mislabel := spec
	mislabel.Snippet = "app-auto:another@1.1"
	submit(appUpdater, mislabel, false)
	if err := k.SetAppAuto(ctx, owner3, false); err != nil {
		t.Fatal(err)
	}
	submit(appUpdater, spec, false)
	if err := k.SetAppAuto(ctx, owner3, true); err != nil {
		t.Fatal(err)
	}
	inv, err := inventory.Parse([]byte(strings.Replace(agentInventory, "192.0.2.10", "192.0.2.20", 1)))
	if err != nil {
		t.Fatal(err)
	}
	k.SetInventory(inv)
	if grants := k.AppAutoL2(); len(grants) != 1 || !grants[0].Stale {
		t.Fatal("更换主机没有使授权失效")
	}
	submit(appUpdater, spec, false)
	u.HostScope = k.AppHostScope(u.Host)
	spec.AppUpdates = []kernel.AppUpdateTarget{u}
	submit(appUpdater, spec, false)
	if err := k.SetAppAutoL2(ctx, owner3, u, false); err != nil || len(k.AppAutoL2()) != 0 {
		t.Fatal("应可撤销过期授权", err)
	}
	submit(appUpdater, spec, false)
	entries, _ := k.Audit().After(ctx, 0, 200)
	n := 0
	for _, e := range entries {
		if strings.Contains(string(e.Body), "system.app_auto_l2") {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("授权与撤销都应写审计，实际 %d", n)
	}
}

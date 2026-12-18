package kernel_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel"
)

var appUpdater = kernel.Actor{ID: kernel.AppUpdateActorID, Name: "应用自动更新", Kind: kernel.System, Entry: "schedule"}

func TestAppAutoSwitch(t *testing.T) {
	k, _ := agentSetup(t)
	ctx := context.Background()
	if k.AppAuto().On {
		t.Fatal("默认应关闭")
	}
	chat := owner3
	chat.Entry = "chat"
	for _, a := range []kernel.Actor{owner, ai, chat, appUpdater} {
		if err := k.SetAppAuto(ctx, a, true); !errors.Is(err, kernel.ErrTierOwner) {
			t.Fatalf("%s 不应能打开: %v", a.Name, err)
		}
	}
	if err := k.SetAppAuto(ctx, owner3, true); err != nil {
		t.Fatal(err)
	}
	if s := k.AppAuto(); !s.On || s.By != owner3.Name {
		t.Fatalf("开关应记下是谁打开的: %+v", s)
	}
	entries, _ := k.Audit().After(ctx, 0, 100)
	found := false
	for _, e := range entries {
		found = found || strings.Contains(string(e.Body), `"system.app_auto"`)
	}
	if !found {
		t.Fatal("改开关应写审计")
	}
}

func TestAppAutoRelease(t *testing.T) {
	k, _ := agentSetup(t)
	ctx := context.Background()

	// 开关没开：照常等人批。
	r, err := k.SubmitCommand(ctx, appUpdater, cmd("docker compose pull", "web-1"))
	if err != nil {
		t.Fatal(err)
	}
	if r.State != kernel.StatePending {
		t.Fatalf("开关没开应等人批: %s", r.State)
	}
	if err := k.SetAppAuto(ctx, owner3, true); err != nil {
		t.Fatal(err)
	}

	// 条件都满足：直接执行，批准记录和审计写明依据。
	r, err = k.SubmitCommand(ctx, appUpdater, cmd("docker compose pull", "web-1"))
	if err != nil {
		t.Fatal(err)
	}
	if got := wait(t, k, r.ID); got.State == kernel.StatePending || len(got.Approvals) != 1 || got.Approvals[0].By != kernel.AppApprover {
		t.Fatalf("应按应用更新自动执行放行: %s %+v", got.State, got.Approvals)
	}
	entries, _ := k.Audit().After(ctx, 0, 200)
	found := false
	for _, e := range entries {
		found = found || strings.Contains(string(e.Body), `"approval.app_update"`)
	}
	if !found {
		t.Fatal("放行应写 approval.app_update")
	}

	// 任何一条不满足都照常等人批。
	other := appUpdater
	other.ID = "system:other"
	cases := map[string]struct {
		actor kernel.Actor
		spec  kernel.CommandSpec
	}{
		"L2":     {appUpdater, cmd("docker compose down -v", "web-1")},
		"模拟主机":   {appUpdater, cmd("docker compose pull", "web-2")},
		"AI 发起":  {ai, cmd("docker compose pull", "web-1")},
		"人发起":    {owner, cmd("docker compose pull", "web-1")},
		"别的系统身份": {other, cmd("docker compose pull", "web-1")},
		"增强采集身份": {updater, cmd("docker compose pull", "web-1")},
	}
	for name, c := range cases {
		r, err := k.SubmitCommand(ctx, c.actor, c.spec)
		if err != nil {
			continue // 提交本身被拒也算没放行
		}
		if r.State != kernel.StatePending {
			t.Fatalf("%s：应等人批，实际 %s", name, r.State)
		}
	}

	// 暂停时不放行。
	if err := k.SetPaused(ctx, owner3, true); err == nil {
		r, err := k.SubmitCommand(ctx, appUpdater, cmd("docker compose pull", "web-1"))
		if err == nil && r.State != kernel.StatePending {
			t.Fatalf("暂停时应等人批: %s", r.State)
		}
	}

	// 关掉以后照常等人批。
	k.SetPaused(ctx, owner3, false)
	if err := k.SetAppAuto(ctx, owner3, false); err != nil {
		t.Fatal(err)
	}
	r, err = k.SubmitCommand(ctx, appUpdater, cmd("docker compose pull", "web-1"))
	if err == nil && r.State != kernel.StatePending {
		t.Fatalf("关掉后应等人批: %s", r.State)
	}
}

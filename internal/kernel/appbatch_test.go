package kernel_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func pendingAppUpdate(t *testing.T, k *kernel.Kernel, host, app string, level risk.Level) kernel.AppApproval {
	t.Helper()
	spec := cmd("hostname", host)
	spec.Declared, spec.Snippet = level, "app-auto:"+app+"@1.0.0"
	spec.AppUpdates = []kernel.AppUpdateTarget{{Host: host, App: app, Instance: app, Version: "1.0.0", HostScope: k.AppHostScope(host)}}
	r, err := k.SubmitCommand(context.Background(), appUpdater, spec)
	if err != nil || r.State != kernel.StatePending || r.Level != level {
		t.Fatalf("构造待批更新失败：%v %+v", err, r)
	}
	return kernel.AppApproval{ID: r.ID, Digest: r.Digest}
}

func TestAppBatchApproval(t *testing.T) {
	k, verify := setup(t)
	ctx := context.Background()
	a := pendingAppUpdate(t, k, "web-1", "redis", risk.L1)
	b := pendingAppUpdate(t, k, "web-2", "cache", risk.L2)
	c := pendingAppUpdate(t, k, "web-2", "db", risk.L2)
	duplicate := pendingAppUpdate(t, k, "web-2", "db", risk.L2)
	high := pendingAppUpdate(t, k, "web-1", "mail", risk.L3)
	other, err := k.SubmitCommand(ctx, owner3, kernel.CommandSpec{Hosts: []string{"web-1"}, Commands: map[string]string{"web-1": "docker compose pull"}, Snippet: "app-auto:redis@1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	group := []kernel.AppApproval{a, b, c}
	proof := kernel.Proof{Typed: "2", Reauthed: true}
	chat := owner3
	chat.Entry = "chat"
	for _, tc := range []struct {
		items []kernel.AppApproval
		by    kernel.Actor
		proof kernel.Proof
		want  error
	}{
		{nil, owner3, proof, kernel.ErrNotAllowed},
		{make([]kernel.AppApproval, kernel.MaxAppApprovals+1), owner3, proof, kernel.ErrNotAllowed},
		{group, chat, proof, kernel.ErrNotAllowed},
		{group, owner, proof, kernel.ErrNotAllowed},
		{group, ai, proof, kernel.ErrNotAllowed},
		{group, owner3, kernel.Proof{Typed: "2"}, kernel.ErrReauth},
		{group, owner3, kernel.Proof{Typed: "3", Reauthed: true}, kernel.ErrConfirm},
		{[]kernel.AppApproval{a, a}, owner3, proof, kernel.ErrNotAllowed},
		{[]kernel.AppApproval{c, duplicate}, owner3, proof, kernel.ErrNotAllowed},
		{[]kernel.AppApproval{a, b, high}, owner3, proof, kernel.ErrNotAllowed},
		{[]kernel.AppApproval{a, {ID: b.ID, Digest: a.Digest}}, owner3, proof, kernel.ErrDigest},
		{[]kernel.AppApproval{a, {ID: other.ID, Digest: other.Digest}}, owner3, proof, kernel.ErrNotAllowed},
	} {
		if _, err := k.ApproveAppUpdates(ctx, tc.items, tc.by, tc.proof); !errors.Is(err, tc.want) {
			t.Fatalf("应拒绝整批更新，期望 %v，得到 %v", tc.want, err)
		}
	}
	for _, item := range group {
		if r, _ := k.Get(item.ID); r.State != kernel.StatePending || len(r.Approvals) != 0 {
			t.Fatal("不得提前执行已通过部分检查的请求", r)
		}
	}
	// 模拟批准时审计无法写入。
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := k.ApproveAppUpdates(cancelled, group, owner3, proof); err == nil {
		t.Fatal("审计失败不能放行")
	}
	if err := k.SetPaused(ctx, owner3, true); err != nil {
		t.Fatal(err)
	}
	if _, err := k.ApproveAppUpdates(ctx, group, owner3, proof); !errors.Is(err, kernel.ErrPaused) {
		t.Fatal(err)
	}
	if err := k.SetPaused(ctx, owner3, false); err != nil {
		t.Fatal(err)
	}
	if reqs, err := k.ApproveAppUpdates(ctx, group, owner3, proof); err != nil || len(reqs) != 3 {
		t.Fatal("未通过批量批准", err)
	}
	for _, item := range group {
		r := wait(t, k, item.ID)
		if r.State != kernel.StateDone || len(r.Approvals) != 1 || !r.Approvals[0].Reauth || r.Approvals[0].ByID != owner3.ID {
			t.Fatalf("逐条执行或审批记录错误 %+v", r)
		}
	}
	if _, err := k.ApproveAppUpdates(ctx, group, owner3, proof); !errors.Is(err, kernel.ErrNotPending) {
		t.Fatalf("不应重复批准 %v", err)
	}
	rows, err := k.Audit().After(ctx, 0, 100)
	if err != nil || !verify().OK {
		t.Fatal("审计链校验失败", err)
	}
	granted := 0
	for _, row := range rows {
		body := string(row.Body)
		if strings.Contains(body, `"approval.granted"`) {
			granted++
			for _, item := range group {
				if !strings.Contains(body, item.ID) || !strings.Contains(body, item.Digest) {
					t.Fatal("批量审批缺少请求编号或摘要")
				}
			}
		}
	}
	if granted != 1 {
		t.Fatalf("一次批量决定应有一条批准记录，实际 %d", granted)
	}
}

func TestAppBatchSingleHost(t *testing.T) {
	k, _ := setup(t)
	ctx := context.Background()
	items := []kernel.AppApproval{pendingAppUpdate(t, k, "web-1", "redis", risk.L1), pendingAppUpdate(t, k, "web-1", "db", risk.L2)}
	if _, err := k.ApproveAppUpdates(ctx, items, owner3, kernel.Proof{Reauthed: true, Typed: "1"}); !errors.Is(err, kernel.ErrConfirm) {
		t.Fatal("单主机必须输入主机名", err)
	}
	if _, err := k.ApproveAppUpdates(ctx, items, owner3, kernel.Proof{Reauthed: true, Typed: "web-1"}); err != nil {
		t.Fatal(err)
	}
	first, second := wait(t, k, items[0].ID).Targets[0], wait(t, k, items[1].ID).Targets[0]
	if first.StartedAt.Before(*second.EndedAt) && second.StartedAt.Before(*first.EndedAt) {
		t.Fatal("同一主机的自动更新不应同时执行")
	}
}

func TestAppBatchReplacedHost(t *testing.T) {
	k, _ := setup(t)
	ctx := context.Background()
	item := pendingAppUpdate(t, k, "web-1", "redis", risk.L1)
	replacement, err := inventory.Parse([]byte(strings.Replace(testInventory, "192.0.2.10", "192.0.2.31", 1)))
	if err != nil {
		t.Fatal(err)
	}
	k.SetInventory(replacement)
	if _, err := k.ApproveAppUpdates(ctx, []kernel.AppApproval{item}, owner3, kernel.Proof{}); !errors.Is(err, kernel.ErrNotAllowed) {
		t.Fatal("不能批量放行旧的主机清单", err)
	}
	// 单项批准仍走原有入口，但在执行前同样会按更新计划核对最新的主机。
	if _, err := k.Approve(ctx, item.ID, owner3, kernel.Proof{Digest: item.Digest}); err != nil {
		t.Fatal(err)
	}
	if r := wait(t, k, item.ID); r.State != kernel.StateFailed || r.Targets[0].Output != "" || r.Targets[0].Error != kernel.ErrDigest.Error() {
		t.Fatalf("旧的更新计划不能触达替换后的目标 %+v", r)
	}
}

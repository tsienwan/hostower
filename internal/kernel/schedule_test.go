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

var sched = kernel.Actor{ID: "schedule", Name: "定时任务", Kind: kernel.System, Entry: "schedule"}

func auditDump(t *testing.T, k *kernel.Kernel) string {
	t.Helper()
	recs, err := k.Audit().List(context.Background(), 0, 200)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, r := range recs {
		b.Write(r.Body)
		b.WriteByte('\n')
	}
	return b.String()
}

// 预先批准的整条路：只有所有者在网页上当场验证后才能批；批的是内容摘要；触发时摘要对得上、等级是 L1 才放行。
func TestSchedulePriorApproval(t *testing.T) {
	k, verify := setup(t)
	ctx := context.Background()
	in := kernel.ScheduleInput{Name: "每晚重启 nginx", Cron: "30  3 * * *", TZ: "Asia/Shanghai", Hosts: []string{"web-2", "web-1", "web-1"}, Command: "systemctl restart nginx", Enabled: true}

	// 不是所有者、不是网页入口、AI：都不能建。
	for _, by := range []kernel.Actor{owner, ai, sched, {ID: "u0", Name: "所有者", Kind: kernel.Human, Entry: "chat", MaxLevel: risk.L3}} {
		if _, err := k.SaveSchedule(ctx, by, in); !errors.Is(err, kernel.ErrScheduleOwner) {
			t.Fatalf("%s/%s 不该能建定时任务：%v", by.Name, by.Entry, err)
		}
	}
	v, err := k.SaveSchedule(ctx, owner3, in)
	if err != nil {
		t.Fatal(err)
	}
	if v.Level != risk.L1 || v.Prior != "needed" || v.Cron != "30 3 * * *" || strings.Join(v.Hosts, ",") != "web-1,web-2" || v.Next == nil {
		t.Fatalf("新建的 L1 任务应等预先批准：%+v", v)
	}

	// 没批准：触发后照常等人批。
	r, err := k.SubmitScheduled(ctx, sched, v.ID)
	if err != nil || r.State != kernel.StatePending || r.Schedule != v.ID || r.Actor.Kind != kernel.System {
		t.Fatalf("没有预先批准时应等人批：%v %+v", err, r)
	}
	// 上一次还没结束：这一次跳过。
	if _, err := k.SubmitScheduled(ctx, sched, v.ID); !errors.Is(err, kernel.ErrScheduleBusy) {
		t.Fatalf("上一次还在等批准时应跳过：%v", err)
	}
	if _, err := k.Deny(ctx, r.ID, owner, "测试"); err != nil {
		t.Fatal(err)
	}

	// 预先批准：要所有者、要当场验证、要摘要对得上。
	ok := kernel.Proof{Digest: v.Digest, Reauthed: true}
	if _, err := k.ApproveSchedule(ctx, owner, v.ID, ok, true); !errors.Is(err, kernel.ErrScheduleOwner) {
		t.Fatalf("不是所有者不能预先批准：%v", err)
	}
	if _, err := k.ApproveSchedule(ctx, owner3, v.ID, kernel.Proof{Digest: v.Digest}, true); !errors.Is(err, kernel.ErrReauth) {
		t.Fatalf("没当场验证不能预先批准：%v", err)
	}
	if _, err := k.ApproveSchedule(ctx, owner3, v.ID, kernel.Proof{Digest: "deadbeef", Reauthed: true}, true); !errors.Is(err, kernel.ErrDigest) {
		t.Fatalf("摘要不符不能预先批准：%v", err)
	}
	v, err = k.ApproveSchedule(ctx, owner3, v.ID, ok, true)
	if err != nil || v.Prior != "ok" || v.Approved == nil || v.Approved.By != "所有者" {
		t.Fatalf("预先批准失败：%v %+v", err, v)
	}

	// 批准之后：触发即执行，批准记录写明依据，审计里是 approval.schedule。
	r, err = k.SubmitScheduled(ctx, sched, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	r = wait(t, k, r.ID)
	if r.State != kernel.StateDone || len(r.Approvals) != 1 || r.Approvals[0].By != kernel.ScheduleApprover || r.Approvals[0].Prior == nil || !strings.Contains(r.Approvals[0].Policy, "所有者") {
		t.Fatalf("预先批准过的任务应直接执行：%s %+v", r.State, r.Approvals)
	}
	if log := auditDump(t, k); !strings.Contains(log, `"approval.schedule"`) || !strings.Contains(log, `"schedule.approved"`) || !strings.Contains(log, `"schedule.skipped"`) {
		t.Fatal("审计里应有预先批准、按预先批准放行和跳过的记录")
	}

	// 别的入口冒用不了：只有 System + schedule 的发起人能触发；人直接提交同样的命令照常等批准。
	for _, by := range []kernel.Actor{owner3, ai, {Kind: kernel.System, Entry: "web"}, {Kind: kernel.System, Entry: "schedule", CanApprove: true}} {
		if _, err := k.SubmitScheduled(ctx, by, v.ID); !errors.Is(err, kernel.ErrNotAllowed) {
			t.Fatalf("%+v 不该能触发定时任务：%v", by, err)
		}
	}
	if r, _ := k.SubmitCommand(ctx, sched, cmd("systemctl restart nginx", "web-1", "web-2")); r.State != kernel.StatePending {
		t.Fatalf("不经过定时任务入口的同样内容不该放行：%s", r.State)
	}

	// 暂停时不触发。
	if err := k.SetPaused(ctx, owner3, true); err != nil {
		t.Fatal(err)
	}
	if _, err := k.SubmitScheduled(ctx, sched, v.ID); !errors.Is(err, kernel.ErrPaused) {
		t.Fatalf("暂停时不该执行：%v", err)
	}
	k.SetPaused(ctx, owner3, false)

	// 改了内容（命令、主机、时间表、时区任何一项）：批准作废，触发后又要等人批。只改名字和开关不作废。
	in.ID = v.ID
	in.Name = "换个名字"
	if v, _ = k.SaveSchedule(ctx, owner3, in); v.Prior != "ok" {
		t.Fatal("只改名字不该作废批准")
	}
	for _, change := range []func(*kernel.ScheduleInput){
		func(x *kernel.ScheduleInput) { x.Command = "systemctl restart nginx php-fpm" },
		func(x *kernel.ScheduleInput) { x.Hosts = []string{"web-1"} },
		func(x *kernel.ScheduleInput) { x.Cron = "* * * * *" },
		func(x *kernel.ScheduleInput) { x.TZ = "UTC" },
	} {
		x := in
		change(&x)
		nv, err := k.SaveSchedule(ctx, owner3, x)
		if err != nil || nv.Prior != "needed" || nv.Approved != nil {
			t.Fatalf("改了内容应作废批准：%v %+v", err, nv)
		}
		if r, err := k.SubmitScheduled(ctx, sched, v.ID); err != nil || r.State != kernel.StatePending {
			t.Fatalf("批准作废后应等人批：%v", err)
		} else {
			k.Deny(ctx, r.ID, owner, "测试")
		}
		// 改回去也不会恢复：要重新批。
		if nv, _ = k.SaveSchedule(ctx, owner3, in); nv.Prior != "needed" {
			t.Fatal("改回原样也要重新批准")
		}
		if _, err := k.ApproveSchedule(ctx, owner3, v.ID, kernel.Proof{Digest: nv.Digest, Reauthed: true}, true); err != nil {
			t.Fatal(err)
		}
	}
	// 撤销批准。
	if nv, err := k.ApproveSchedule(ctx, owner3, v.ID, kernel.Proof{}, false); err != nil || nv.Prior != "needed" {
		t.Fatalf("撤销失败：%v", err)
	}
	// 停用后不触发；删除后不存在。
	in.Enabled = false
	k.SaveSchedule(ctx, owner3, in)
	if _, err := k.SubmitScheduled(ctx, sched, v.ID); !errors.Is(err, kernel.ErrScheduleOff) {
		t.Fatalf("停用后不该触发：%v", err)
	}
	if err := k.DeleteSchedule(ctx, owner, v.ID); !errors.Is(err, kernel.ErrScheduleOwner) {
		t.Fatalf("不是所有者不能删：%v", err)
	}
	if err := k.DeleteSchedule(ctx, owner3, v.ID); err != nil || len(k.Schedules()) != 0 {
		t.Fatal("删除失败", err)
	}
	if res := verify(); !res.OK {
		t.Fatalf("审计链：%+v", res)
	}
}

// 等级的边界：L0 不需要批准直接跑；L2 不能预先批准、每次等人批；L3 建不了；等级后来升高了，旧的批准不管用。
func TestScheduleLevels(t *testing.T) {
	k, _ := setup(t)
	ctx := context.Background()
	base := kernel.ScheduleInput{Name: "t", Cron: "0 * * * *", TZ: "UTC", Enabled: true}

	l0 := base
	l0.Hosts, l0.Command = []string{"web-1"}, "hostname"
	v, err := k.SaveSchedule(ctx, owner3, l0)
	if err != nil || v.Prior != "none" {
		t.Fatal(err, v.Prior)
	}
	if _, err := k.ApproveSchedule(ctx, owner3, v.ID, kernel.Proof{Digest: v.Digest, Reauthed: true}, true); !errors.Is(err, kernel.ErrSchedulePrior) {
		t.Fatalf("L0 不需要也不能预先批准：%v", err)
	}
	r, err := k.SubmitScheduled(ctx, sched, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r = wait(t, k, r.ID); r.State != kernel.StateDone || len(r.Approvals) != 0 {
		t.Fatalf("L0 应直接执行，没有批准记录：%s", r.State)
	}

	// 高敏感的主机上同一条命令是 L2：不能预先批准，触发后等人在网页上批。
	l2 := base
	l2.Hosts, l2.Command = []string{"db-1"}, "systemctl restart nginx"
	v, err = k.SaveSchedule(ctx, owner3, l2)
	if err != nil || v.Level != risk.L2 || v.Prior != "manual" {
		t.Fatal(err, v.Level, v.Prior)
	}
	if _, err := k.ApproveSchedule(ctx, owner3, v.ID, kernel.Proof{Digest: v.Digest, Reauthed: true}, true); !errors.Is(err, kernel.ErrSchedulePrior) {
		t.Fatalf("L2 不能预先批准：%v", err)
	}
	if r, err := k.SubmitScheduled(ctx, sched, v.ID); err != nil || r.State != kernel.StatePending || r.Level != risk.L2 {
		t.Fatalf("L2 每次都要等人批：%v", err)
	}

	l3 := base
	l3.Hosts, l3.Command = []string{"web-1"}, "rm -rf /"
	if _, err := k.SaveSchedule(ctx, owner3, l3); !errors.Is(err, kernel.ErrScheduleL3) {
		t.Fatalf("L3 不能建成定时任务：%v", err)
	}
	for _, bad := range []kernel.ScheduleInput{
		{Name: "x", Cron: "bad", TZ: "UTC", Hosts: []string{"web-1"}, Command: "hostname"},
		{Name: "x", Cron: "0 * * * *", TZ: "Mars/Olympus", Hosts: []string{"web-1"}, Command: "hostname"},
		{Name: "x", Cron: "0 * * * *", TZ: "UTC", Hosts: []string{"nope"}, Command: "hostname"},
		{Name: "", Cron: "0 * * * *", TZ: "UTC", Hosts: []string{"web-1"}, Command: "hostname"},
		{Name: "x", Cron: "0 * * * *", TZ: "UTC", Hosts: nil, Command: "hostname"},
	} {
		if _, err := k.SaveSchedule(ctx, owner3, bad); err == nil {
			t.Errorf("%+v 应该被拒绝", bad)
		}
	}

	// 批准之后主机的敏感度调高了（同样的内容现在是 L2）：摘要没变，但等级不是 L1 了，不放行。
	l1 := base
	l1.Hosts, l1.Command = []string{"web-1"}, "systemctl restart nginx"
	v, _ = k.SaveSchedule(ctx, owner3, l1)
	if _, err := k.ApproveSchedule(ctx, owner3, v.ID, kernel.Proof{Digest: v.Digest, Reauthed: true}, true); err != nil {
		t.Fatal(err)
	}
	inv := k.Inventory()
	raised := strings.Replace(testInventory, "web-1: {addr: 192.0.2.10, executor: sim, tags: [web]}", "web-1: {addr: 192.0.2.10, executor: sim, tags: [web], sensitivity: high}", 1)
	if raised == testInventory {
		t.Fatal("测试清单没改到")
	}
	k.SetInventory(mustParse(t, raised))
	r, err = k.SubmitScheduled(ctx, sched, v.ID)
	if err != nil || r.Level != risk.L2 || r.State != kernel.StatePending {
		t.Fatalf("等级升高后旧的预先批准不该放行：%v %+v", err, r)
	}
	k.SetInventory(inv)
}

func mustParse(t *testing.T, src string) *inventory.Inventory {
	t.Helper()
	inv, err := inventory.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

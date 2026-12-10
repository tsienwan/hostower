package kernel_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/store"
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

// 保存即批准的整条路：只有所有者在网页上当场验证后才能保存要批准的内容；批的是内容摘要；触发时摘要对得上才放行。
func TestSchedulePriorApproval(t *testing.T) {
	k, verify := setup(t)
	ctx := context.Background()
	yes, no := kernel.Proof{Reauthed: true}, kernel.Proof{}
	in := kernel.ScheduleInput{Name: "每晚重启 nginx", Cron: "30  3 * * *", TZ: "Asia/Shanghai", Hosts: []string{"web-2", "web-1", "web-1"}, Command: "systemctl restart nginx", Enabled: true}

	// 不是所有者、不是网页入口、AI：验证过也不能建。
	for _, by := range []kernel.Actor{owner, ai, sched, {ID: "u0", Name: "所有者", Kind: kernel.Human, Entry: "chat", MaxLevel: risk.L3}} {
		if _, err := k.SaveSchedule(ctx, by, in, yes); !errors.Is(err, kernel.ErrScheduleOwner) {
			t.Fatalf("%s/%s 不该能建定时任务：%v", by.Name, by.Entry, err)
		}
	}
	// 没当场验证：存不进去，什么都不留下。
	if _, err := k.SaveSchedule(ctx, owner3, in, no); !errors.Is(err, kernel.ErrReauth) || len(k.Schedules()) != 0 {
		t.Fatalf("没验证身份不该能保存要批准的内容：%v", err)
	}
	v, err := k.SaveSchedule(ctx, owner3, in, yes)
	if err != nil {
		t.Fatal(err)
	}
	if v.Level != risk.L1 || v.Prior != "ok" || v.Approved == nil || v.Approved.By != "所有者" || v.Approved.Digest != v.Digest ||
		v.Cron != "30 3 * * *" || strings.Join(v.Hosts, ",") != "web-1,web-2" || v.Next == nil {
		t.Fatalf("验证后保存就是批准：%+v", v)
	}

	// 触发即执行，批准记录写明依据，审计里是 approval.schedule。
	r, err := k.SubmitScheduled(ctx, sched, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	r = wait(t, k, r.ID)
	if r.State != kernel.StateDone || r.Schedule != v.ID || len(r.Approvals) != 1 || r.Approvals[0].By != kernel.ScheduleApprover || r.Approvals[0].Prior == nil || !strings.Contains(r.Approvals[0].Policy, "所有者") {
		t.Fatalf("批准过的任务应直接执行：%s %+v", r.State, r.Approvals)
	}

	// 别的入口冒用不了：只有 System + schedule 的发起人能触发；不经过定时任务入口的同样内容照常等批准。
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

	// 只改名字、停用启用：批准还在，不用验证。
	in.ID = v.ID
	in.Name = "换个名字"
	if v, err = k.SaveSchedule(ctx, owner3, in, no); err != nil || v.Prior != "ok" {
		t.Fatalf("只改名字不该作废批准，也不用验证：%v", err)
	}
	// 改了内容（命令、主机、时间表、时区任何一项）：没验证存不进去，原来的任务和批准原样留着；验证后保存就是批准新的内容。
	for _, change := range []func(*kernel.ScheduleInput){
		func(x *kernel.ScheduleInput) { x.Command = "systemctl restart nginx php-fpm" },
		func(x *kernel.ScheduleInput) { x.Hosts = []string{"web-1"} },
		func(x *kernel.ScheduleInput) { x.Cron = "* * * * *" },
		func(x *kernel.ScheduleInput) { x.TZ = "UTC" },
	} {
		x := in
		change(&x)
		if _, err := k.SaveSchedule(ctx, owner3, x, no); !errors.Is(err, kernel.ErrReauth) {
			t.Fatalf("改内容要先验证：%v", err)
		}
		if cur := k.Schedules()[0]; cur.Digest != v.Digest || cur.Prior != "ok" {
			t.Fatal("没存进去的改动不该动到原来的任务")
		}
		nv, err := k.SaveSchedule(ctx, owner3, x, yes)
		if err != nil || nv.Prior != "ok" || nv.Digest == v.Digest || nv.Approved.Digest != nv.Digest {
			t.Fatalf("验证后保存应批准新的内容：%v %+v", err, nv)
		}
		if v, err = k.SaveSchedule(ctx, owner3, in, yes); err != nil {
			t.Fatal(err)
		}
	}

	// 撤销批准：触发后等人批；上一次还没结束时这一次跳过。
	if nv, err := k.ApproveSchedule(ctx, owner3, v.ID, kernel.Proof{}, false); err != nil || nv.Prior != "needed" {
		t.Fatalf("撤销失败：%v", err)
	}
	r, err = k.SubmitScheduled(ctx, sched, v.ID)
	if err != nil || r.State != kernel.StatePending {
		t.Fatalf("撤销后应等人批：%v", err)
	}
	if _, err := k.SubmitScheduled(ctx, sched, v.ID); !errors.Is(err, kernel.ErrScheduleBusy) {
		t.Fatalf("上一次还在等批准时应跳过：%v", err)
	}
	if _, err := k.Deny(ctx, r.ID, owner, "测试"); err != nil {
		t.Fatal(err)
	}
	// 重新批准：要所有者、要当场验证、要摘要对得上。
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
	if nv, err := k.ApproveSchedule(ctx, owner3, v.ID, ok, true); err != nil || nv.Prior != "ok" {
		t.Fatalf("重新批准失败：%v", err)
	}
	if log := auditDump(t, k); !strings.Contains(log, `"approval.schedule"`) || !strings.Contains(log, `"schedule.approved"`) || !strings.Contains(log, `"schedule.skipped"`) || !strings.Contains(log, `"approved":true`) {
		t.Fatal("审计里应有保存时的批准、重新批准、按预先批准放行和跳过的记录")
	}

	// 停用后不触发；删除后不存在。
	in.Enabled = false
	k.SaveSchedule(ctx, owner3, in, no)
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

// 等级的边界：L0 不需要批准直接跑，保存也不用验证；L2 和 L1 一样保存即批准；L3 建不了；等级后来升到 L3 以外的更高一级，旧的批准照摘要算。
func TestScheduleLevels(t *testing.T) {
	k, _ := setup(t)
	ctx := context.Background()
	yes, no := kernel.Proof{Reauthed: true}, kernel.Proof{}
	base := kernel.ScheduleInput{Name: "t", Cron: "0 * * * *", TZ: "UTC", Enabled: true}

	l0 := base
	l0.Hosts, l0.Command = []string{"web-1"}, "hostname"
	v, err := k.SaveSchedule(ctx, owner3, l0, no)
	if err != nil || v.Prior != "none" || v.Approved != nil {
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

	// 高敏感的主机上同一条命令是 L2：没开“两个人”时和 L1 一样，验证后保存就是批准，到点直接执行。
	l2 := base
	l2.Hosts, l2.Command = []string{"db-1"}, "systemctl restart nginx"
	if _, err := k.SaveSchedule(ctx, owner3, l2, no); !errors.Is(err, kernel.ErrReauth) {
		t.Fatalf("L2 的内容要先验证：%v", err)
	}
	v, err = k.SaveSchedule(ctx, owner3, l2, yes)
	if err != nil || v.Level != risk.L2 || v.Prior != "ok" {
		t.Fatal(err, v.Level, v.Prior)
	}
	r, err = k.SubmitScheduled(ctx, sched, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r = wait(t, k, r.ID); r.State != kernel.StateDone || r.Level != risk.L2 || len(r.Approvals) != 1 || r.Approvals[0].By != kernel.ScheduleApprover {
		t.Fatalf("批准过的 L2 应按预先批准执行：%s %+v", r.State, r.Approvals)
	}

	l3 := base
	l3.Hosts, l3.Command = []string{"web-1"}, "rm -rf /"
	if _, err := k.SaveSchedule(ctx, owner3, l3, yes); !errors.Is(err, kernel.ErrScheduleL3) {
		t.Fatalf("L3 不能建成定时任务：%v", err)
	}
	for _, bad := range []kernel.ScheduleInput{
		{Name: "x", Cron: "bad", TZ: "UTC", Hosts: []string{"web-1"}, Command: "hostname"},
		{Name: "x", Cron: "0 * * * *", TZ: "Mars/Olympus", Hosts: []string{"web-1"}, Command: "hostname"},
		{Name: "x", Cron: "0 * * * *", TZ: "UTC", Hosts: []string{"nope"}, Command: "hostname"},
		{Name: "", Cron: "0 * * * *", TZ: "UTC", Hosts: []string{"web-1"}, Command: "hostname"},
		{Name: "x", Cron: "0 * * * *", TZ: "UTC", Hosts: nil, Command: "hostname"},
	} {
		if _, err := k.SaveSchedule(ctx, owner3, bad, yes); err == nil {
			t.Errorf("%+v 应该被拒绝", bad)
		}
	}
}

// 开了“L2 要两个人”：L2 的任务不能预先批准，保存不用验证，每次触发等人在网页上批；L1 照旧。
func TestScheduleTwoPerson(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	k, err := kernel.New(kernel.Config{DataDir: dir, TwoPersonL2: true}, db, risk.New(), audit.Open(db, nil), executor.Registry{"sim": executor.NewSim()}, mustParse(t, testInventory))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	v, err := k.SaveSchedule(ctx, owner3, kernel.ScheduleInput{Name: "t", Cron: "0 * * * *", TZ: "UTC", Enabled: true, Hosts: []string{"db-1"}, Command: "systemctl restart nginx"}, kernel.Proof{})
	if err != nil || v.Level != risk.L2 || v.Prior != "manual" || v.Approved != nil {
		t.Fatal(err, v.Level, v.Prior)
	}
	if _, err := k.ApproveSchedule(ctx, owner3, v.ID, kernel.Proof{Digest: v.Digest, Reauthed: true}, true); !errors.Is(err, kernel.ErrSchedulePrior) {
		t.Fatalf("开了两个人时 L2 不能预先批准：%v", err)
	}
	if r, err := k.SubmitScheduled(ctx, sched, v.ID); err != nil || r.State != kernel.StatePending || r.Level != risk.L2 {
		t.Fatalf("开了两个人时 L2 每次都要等人批：%v", err)
	}
	v, err = k.SaveSchedule(ctx, owner3, kernel.ScheduleInput{Name: "t1", Cron: "0 * * * *", TZ: "UTC", Enabled: true, Hosts: []string{"web-1"}, Command: "systemctl restart nginx"}, kernel.Proof{Reauthed: true})
	if err != nil || v.Prior != "ok" {
		t.Fatal(err, v.Prior)
	}
}

func mustParse(t *testing.T, src string) *inventory.Inventory {
	t.Helper()
	inv, err := inventory.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

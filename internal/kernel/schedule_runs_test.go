package kernel_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
)

// 执行记录：成功、失败（带一行原因和用时）、跳过、没提交成的都记一行，新的在前；删掉任务就一起删。
func TestScheduleRuns(t *testing.T) {
	k, _ := setupSlow(t)
	ctx := context.Background()
	runs := func(id string) []kernel.ScheduleRun {
		t.Helper()
		all, err := k.ScheduleRuns(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return all[id]
	}
	save := func(id, command string, hosts ...string) string {
		t.Helper()
		v, err := k.SaveSchedule(ctx, owner3, kernel.ScheduleInput{ID: id, Name: "巡检", Cron: "0 * * * *", TZ: "UTC", Hosts: hosts, Command: command, Enabled: true}, kernel.Proof{Reauthed: true})
		if err != nil {
			t.Fatal(err)
		}
		return v.ID
	}
	id := save("", "uptime", "web-1")
	if len(runs(id)) != 0 {
		t.Fatal("还没跑过，不该有记录")
	}
	r, err := k.SubmitScheduled(ctx, sched, id)
	if err != nil {
		t.Fatal(err)
	}
	r = wait(t, k, r.ID)
	if got := runs(id); len(got) != 1 || got[0].State != "done" || got[0].Request != r.ID || got[0].Manual || got[0].Ms < 1 || got[0].Reason != "" || !got[0].At.Equal(r.CreatedAt) {
		t.Fatalf("成功的记录不对：%+v", got)
	}

	// 失败：带原因。
	save(id, "exit 1", "web-1")
	if r, err = k.SubmitScheduled(ctx, sched, id); err != nil {
		t.Fatal(err)
	}
	if r = wait(t, k, r.ID); r.State != kernel.StateFailed {
		t.Fatalf("应该失败：%s", r.State)
	}
	if got := runs(id); len(got) != 2 || got[0].State != "failed" || got[0].Reason == "" || strings.Contains(got[0].Reason, "\n") || got[1].State != "done" {
		t.Fatalf("失败的记录不对：%+v", got)
	}

	// 上一次还在执行（apt 在模拟主机上分几行慢慢输出）：跳过，也记一行，没有请求。
	save(id, "apt update", "web-1")
	if r, err = k.SubmitScheduled(ctx, sched, id); err != nil {
		t.Fatal(err)
	}
	if got := runs(id); got[0].State != "running" || got[0].Ms != 0 {
		t.Fatalf("执行中的记录不对：%+v", got[0])
	}
	if _, err := k.SubmitScheduled(ctx, sched, id); !errors.Is(err, kernel.ErrScheduleBusy) {
		t.Fatalf("应该跳过：%v", err)
	}
	if _, err := k.SubmitScheduleNow(ctx, owner3, id); !errors.Is(err, kernel.ErrScheduleRunning) {
		t.Fatalf("正在执行时不该再跑一次：%v", err)
	}
	if got := runs(id); len(got) != 4 || got[0].State != "skipped" || got[0].Request != "" || got[0].Reason == "" {
		t.Fatalf("跳过的记录不对：%+v", got)
	}
	k.Cancel(ctx, r.ID, owner3)
	wait(t, k, r.ID)

	// 主机没了：提交不成，记下原因。
	inv, err := inventory.Parse([]byte("apiVersion: hostower/v1\nkind: Inventory\nhosts:\n  web-2: {addr: 192.0.2.11, executor: sim}\n"))
	if err != nil {
		t.Fatal(err)
	}
	k.SetInventory(inv)
	if _, err := k.SubmitScheduled(ctx, sched, id); err == nil {
		t.Fatal("主机不存在应该报错")
	}
	if got := runs(id); got[0].State != "error" || !strings.Contains(got[0].Reason, "web-1") {
		t.Fatalf("没提交成的记录不对：%+v", got[0])
	}

	// 每个任务只留最近 20 条。
	for i := 0; i < 25; i++ {
		k.SubmitScheduled(ctx, sched, id)
	}
	if got := runs(id); len(got) != 20 || got[19].State != "error" {
		t.Fatalf("应该只留 20 条：%d", len(got))
	}
	if err := k.DeleteSchedule(ctx, owner3, id); err != nil {
		t.Fatal(err)
	}
	if len(runs(id)) != 0 {
		t.Fatal("任务删了，记录也该删掉")
	}
}

// 马上跑一次：只有所有者在网页上能点；内容只来自任务；发起人是点的人，预先批准不作用在它上面，照常等人批准。
func TestSubmitScheduleNow(t *testing.T) {
	k, _ := setup(t)
	ctx := context.Background()
	v, err := k.SaveSchedule(ctx, owner3, kernel.ScheduleInput{Name: "重启 nginx", Cron: "30 3 * * *", TZ: "UTC", Hosts: []string{"web-1"}, Command: "systemctl restart nginx"}, kernel.Proof{Reauthed: true})
	if err != nil || v.Prior != "ok" {
		t.Fatal(err, v.Prior)
	}
	for _, by := range []kernel.Actor{ai, sched, owner, {ID: "u0", Name: "所有者", Kind: kernel.Human, Entry: "chat", MaxLevel: owner3.MaxLevel}} {
		if _, err := k.SubmitScheduleNow(ctx, by, v.ID); !errors.Is(err, kernel.ErrScheduleOwner) {
			t.Fatalf("%s/%s 不该能马上跑：%v", by.Name, by.Entry, err)
		}
	}
	if _, err := k.SubmitScheduleNow(ctx, owner3, "sc_none"); !errors.Is(err, kernel.ErrNotFound) {
		t.Fatalf("没有这个任务：%v", err)
	}
	// 停用着也能先试一次。L1 有预先批准，但那只管到点触发的：这里照常等批准。
	r, err := k.SubmitScheduleNow(ctx, owner3, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r.State != kernel.StatePending || r.Actor.Name != "所有者" || r.Actor.Kind != kernel.Human || r.Schedule != v.ID || r.Targets[0].Command != "systemctl restart nginx" || len(r.Approvals) != 0 {
		t.Fatalf("应该是一个普通的、等批准的请求：%+v", r)
	}
	if strings.Contains(auditDump(t, k), "approval.schedule") {
		t.Fatal("不该按预先批准放行")
	}
	// 没去批准的手动请求不挡着到点触发。
	on := v.Schedule
	if _, err := k.SaveSchedule(ctx, owner3, kernel.ScheduleInput{ID: on.ID, Name: on.Name, Cron: on.Cron, TZ: on.TZ, Hosts: on.Hosts, Command: on.Command, Enabled: true}, kernel.Proof{}); err != nil {
		t.Fatal(err)
	}
	fired, err := k.SubmitScheduled(ctx, sched, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fired = wait(t, k, fired.ID); fired.State != kernel.StateDone {
		t.Fatalf("到点触发的照常执行：%s", fired.State)
	}
	all, err := k.ScheduleRuns(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := all[v.ID]; len(got) != 2 || got[0].Manual || got[0].State != "done" || !got[1].Manual || got[1].State != "pending" {
		t.Fatalf("两次都应该在记录里：%+v", got)
	}
	// 手动跑的不算“上一次触发”。
	for _, s := range k.Schedules() {
		if s.LastRequest != fired.ID {
			t.Fatalf("上一次触发应该是 %s：%s", fired.ID, s.LastRequest)
		}
	}
}

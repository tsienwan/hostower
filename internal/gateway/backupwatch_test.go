package gateway

import (
	"context"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/notify"
)

// 给 uptime-kuma 设一个每天 03:30（UTC）的定时备份。
func dailyBackup(t *testing.T, s *Server, host, inst string) kernel.Actor {
	t.Helper()
	owner := testOwner
	owner.MaxLevel = risk.L3
	cmd, err := apps.BackupSpec{Instance: inst, Items: []string{"path:config"}, Volumes: []string{inst + "_data"}, Keep: 3}.Command()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Kernel.SaveSchedule(context.Background(), owner, kernel.ScheduleInput{Name: "备份", Cron: "30 3 * * *", TZ: "UTC", Hosts: []string{host},
		Command: cmd, TimeoutSec: 3600, Enabled: true}, kernel.Proof{Reauthed: true}); err != nil {
		t.Fatal(err)
	}
	return owner
}

func TestBackupProblem(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	installPlain(t, s, "web-1", "uptime-kuma")
	dailyBackup(t, s, "web-1", "uptime-kuma")
	sched := func() *backupSchedule { return s.backupScheduleOf("web-1", "uptime-kuma") }
	at := func(v string) time.Time {
		x, err := time.Parse("2006-01-02 15:04", v)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	check := func(what string, sc *backupSchedule, newest, now time.Time, want string) {
		t.Helper()
		if got, reason := s.backupProblem(sc, newest, now); got != want {
			t.Errorf("%s：得到 %q（%s），应该是 %q", what, got, reason, want)
		}
	}
	// 只按时间看：两个周期以内都算正常。
	sc := sched()
	check("昨天刚备份过", sc, at("2026-12-20 03:30"), at("2026-12-21 12:00"), "")
	check("第二次刚到点，还在做", sc, at("2026-12-20 03:30"), at("2026-12-22 03:33"), "")
	check("两个周期没有新备份", sc, at("2026-12-20 03:30"), at("2026-12-22 04:00"), notify.BackupLate)
	check("主机的钟快一点", sc, at("2026-12-20 03:28"), at("2026-12-21 12:00"), "")
	sc.UpdatedAt = at("2026-12-20 10:00")
	check("刚设好，还没到点", sc, time.Time{}, at("2026-12-20 12:00"), "")
	check("设好以后一直没有备份", sc, time.Time{}, at("2026-12-23 12:00"), notify.BackupLate)

	// 上一次触发失败：没有新备份就是失败；之后手动备份过一次就算正常。
	run := func(state kernel.State) *backupSchedule {
		t.Helper()
		sc := sched()
		r, err := s.Kernel.SubmitScheduled(ctx, scheduleActor(sc.Schedule), sc.ID)
		if err != nil {
			t.Fatal(err)
		}
		waitState(t, s, r.ID, state)
		return sched()
	}
	sc = run(kernel.StateDone)
	check("刚做成", sc, time.Now().UTC(), time.Now(), "")
	// 23 小时：不管现在几点，中间最多到过一次点（每天一次）。
	check("做完了但备份被删掉：还没过两个周期", sc, time.Now().Add(-23*time.Hour), time.Now(), "")
	sc.LastNote = kernel.ErrScheduleBusy.Error()
	check("上一次被跳过", sc, time.Now().Add(-23*time.Hour), time.Now(), notify.BackupSkipped)
	check("跳过之后有了新备份", sc, time.Now(), time.Now(), "")

	// 应用没了，备份必然失败。
	runApproved(t, s, "web-1", "cd ~/.hostower/apps/uptime-kuma && docker compose -p uptime-kuma down")
	sc = run(kernel.StateFailed)
	check("上一次失败", sc, time.Now().Add(-23*time.Hour), time.Now(), notify.BackupFailed)
	check("失败之后手动备份过", sc, time.Now(), time.Now(), "")
}

// 列表上的概况和后台检查用同一条命令，后台检查只发一次通知。
func TestBackupBriefAndWatch(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	installPlain(t, s, "web-1", "uptime-kuma")
	brief := func() *appBackupBrief {
		t.Helper()
		for _, x := range s.installedOn(ctx, testOwner, []string{"web-1"})[0].Installed {
			if x.Instance == "uptime-kuma" {
				return x.Backup
			}
		}
		t.Fatal("没有这个实例")
		return nil
	}
	if b := brief(); b == nil || b.At != nil || b.Scheduled || b.Problem != "" {
		t.Fatalf("有数据、还没有备份：%+v", b)
	}
	dailyBackup(t, s, "web-1", "uptime-kuma")
	sc := s.backupScheduleOf("web-1", "uptime-kuma")
	r, err := s.Kernel.SubmitScheduled(ctx, scheduleActor(sc.Schedule), sc.ID)
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, s, r.ID, kernel.StateDone)
	if b := brief(); b == nil || b.At == nil || time.Since(*b.At) > time.Minute || !b.Scheduled || b.Problem != "" {
		t.Fatalf("应有刚做的备份和定时备份：%+v", b)
	}

	sent := func() (n int) {
		s.DB.QueryRow("SELECT COUNT(*) FROM backup_alerts").Scan(&n)
		return n
	}
	hub, err := notify.New(s.DB, nil, s.Log, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Notify = hub
	s.backupWatchOnce(ctx, time.Now())
	if sent() != 0 {
		t.Fatal("正常时不该提醒")
	}
	s.backupWatchOnce(ctx, time.Now().Add(80*time.Hour))
	if sent() != 1 {
		t.Fatal("超过两个周期没有新备份应该提醒")
	}
	// 停用以后不再算问题。
	owner := testOwner
	owner.MaxLevel = risk.L3
	if _, err := s.Kernel.SaveSchedule(ctx, owner, kernel.ScheduleInput{ID: sc.ID, Name: sc.Name, Cron: sc.Cron, TZ: sc.TZ, Hosts: sc.Hosts, Command: sc.Command, TimeoutSec: sc.TimeoutSec}, kernel.Proof{}); err != nil {
		t.Fatal(err)
	}
	s.backupWatchOnce(ctx, time.Now().Add(80*time.Hour))
	if sent() != 0 {
		t.Fatal("停用的定时备份不该再记着")
	}
}

func TestFailureReason(t *testing.T) {
	for _, c := range []struct {
		r    kernel.Request
		want string
	}{
		{kernel.Request{State: kernel.StateFailed, Targets: []*kernel.Target{{State: "ok", Output: "好了"}, {State: "failed", Output: "a\nhostower: 磁盘空间不够\nb\n"}}}, "磁盘空间不够"},
		{kernel.Request{State: kernel.StateFailed, Targets: []*kernel.Target{{State: "error", Error: "连不上主机\n详情"}}}, "连不上主机"},
		{kernel.Request{State: kernel.StateFailed, Targets: []*kernel.Target{{State: "failed", Output: "x\ntar: write error\n\n"}}}, "tar: write error"},
		{kernel.Request{State: kernel.StateDenied, DenyReason: "先不做"}, "被拒绝 先不做"},
		{kernel.Request{State: kernel.StateFailed, Targets: []*kernel.Target{{State: "failed"}}}, ""},
	} {
		if got := c.r.FailureReason(); got != c.want {
			t.Errorf("得到 %q，应该是 %q", got, c.want)
		}
	}
}

package gateway

import (
	"context"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func TestAppBackup(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	inst := "uptime-kuma"
	installPlain(t, s, "web-1", inst)
	do := func(in appBackupBody) map[string]any {
		t.Helper()
		in.Host, in.Instance = "web-1", inst
		res, err := s.doAppBackup(ctx, testOwner, in)
		if err != nil {
			t.Fatalf("%s：%v", in.Mode, err)
		}
		return res
	}
	check := func() appBackupView { t.Helper(); return do(appBackupBody{Mode: "check"})["check"].(appBackupView) }
	approve := func(res map[string]any, want kernel.State) *kernel.Request {
		t.Helper()
		req := res["request"].(*kernel.Request)
		if req.State != kernel.StatePending || req.Level != risk.L2 {
			t.Fatalf("应是等批准的 L2：%s %s", req.State, req.Level)
		}
		if _, err := s.Kernel.Approve(ctx, req.ID, testOwner, kernel.Proof{Digest: req.Digest, Reauthed: true, Typed: req.Confirm}); err != nil {
			t.Fatal(err)
		}
		return waitState(t, s, req.ID, want)
	}

	v := check()
	if len(v.Items) != 2 || len(v.Backups) != 0 || v.Schedule != nil || v.FreeKB == 0 {
		t.Fatalf("一开始没有备份：%+v", v)
	}
	items := []string{"volume:" + inst + "_data", "path:config"}

	// 马上备份：L2，超时放宽。
	req := approve(do(appBackupBody{Mode: "run", Items: items, Keep: 3, Pause: true}), kernel.StateDone)
	if req.Targets[0].TimeoutSec != 6*3600 {
		t.Errorf("备份的超时应放宽：%d", req.Targets[0].TimeoutSec)
	}
	v = check()
	if len(v.Backups) != 1 || len(v.Backups[0].Items) != 2 || v.Backups[0].Version == "" {
		t.Fatalf("应有一份备份：%+v", v.Backups)
	}
	name := v.Backups[0].Name

	// 定时备份就是普通的定时任务：渲染好的命令存进去，之后认得出来。
	owner := testOwner
	owner.MaxLevel = risk.L3
	cmd := do(appBackupBody{Mode: "command", Items: items, Keep: 3, Pause: true})
	if _, err := s.Kernel.SaveSchedule(ctx, owner, kernel.ScheduleInput{Name: "备份", Cron: "30 3 * * *", TZ: "UTC", Hosts: []string{"web-1"},
		Command: cmd["command"].(string), TimeoutSec: cmd["timeoutSec"].(int), Enabled: true}, kernel.Proof{Reauthed: true}); err != nil {
		t.Fatal(err)
	}
	if sc := check().Schedule; sc == nil || sc.Spec.Keep != 3 || !sc.Spec.Pause || sc.Prior != "ok" || sc.TimeoutSec != 6*3600 {
		t.Fatalf("应认出这个应用的定时备份：%+v", sc)
	}
	if s.backupScheduleOf("web-2", inst) != nil {
		t.Error("别的主机上的不算")
	}

	// 恢复：只恢复数据，或者连当时的版本一起换回。
	p := do(appBackupBody{Mode: "preview", Backup: name})
	if n := len(p["steps"].([]migrateStepView)); n != 4 || p["level"] != risk.L2 {
		t.Fatalf("恢复应是 4 步、L2：%d %v", n, p["level"])
	}
	approve(do(appBackupBody{Mode: "restore", Backup: name, WithVersion: true}), kernel.StateDone)
	v = check()
	if len(v.Backups) != 2 || installedOf(t, s, "web-1", inst).Containers[0].State != "running" {
		t.Fatalf("恢复前应另存一份，恢复后应用在运行：%+v", v.Backups)
	}

	// 删除一份。
	approve(do(appBackupBody{Mode: "delete", Backup: name}), kernel.StateDone)
	if v = check(); len(v.Backups) != 1 || !v.Backups[0].Before {
		t.Fatalf("应只剩恢复前另存的那份：%+v", v.Backups)
	}

	// 清理：只留最近几份，恢复前另存的不算；没有多出来的就不提交。
	for i := 0; i < 3; i++ {
		approve(do(appBackupBody{Mode: "run", Items: items, Keep: 10}), kernel.StateDone)
	}
	v = check()
	if len(v.Backups) != 4 {
		t.Fatalf("应有三份加上恢复前另存的：%+v", v.Backups)
	}
	pruned := approve(do(appBackupBody{Mode: "prune", Keep: 2}), kernel.StateDone)
	if !strings.HasSuffix(pruned.Intent, "更早的 1 份备份，只留最近 2 份") || strings.Contains(pruned.Targets[0].Command, "before-") {
		t.Errorf("清理的说明或命令不对：%s\n%s", pruned.Intent, pruned.Targets[0].Command)
	}
	if v = check(); len(v.Backups) != 3 {
		t.Fatalf("应只删最早的那份：%+v", v.Backups)
	}

	for _, bad := range []appBackupBody{
		{Host: "web-1", Instance: inst, Mode: "prune", Keep: 2},
		{Host: "web-1", Instance: inst, Mode: "prune", Keep: 0},
		{Host: "web-1", Instance: inst, Mode: "prune", Keep: 61},
		{Host: "web-1", Instance: inst, Mode: "run", Items: []string{"volume:nope"}, Keep: 3},
		{Host: "web-1", Instance: inst, Mode: "run", Items: items, Keep: 0},
		{Host: "web-1", Instance: inst, Mode: "restore", Backup: "20200101T000000Z"},
		{Host: "web-1", Instance: inst, Mode: "delete", Backup: "../../etc"},
		{Host: "web-1", Instance: "nope", Mode: "check"},
		{Host: "nope", Instance: inst, Mode: "check"},
		{Host: "web-1", Instance: inst, Mode: "x"},
	} {
		if _, err := s.doAppBackup(ctx, testOwner, bad); err == nil {
			t.Errorf("应被拒绝：%+v", bad)
		}
	}
}

// 恢复到一半失败：数据换回刚另存的那份，应用重新运行。
func TestAppRestoreRollback(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	inst := "uptime-kuma"
	installPlain(t, s, "web-1", inst)
	rec := installedOf(t, s, "web-1", inst).Record
	steps, err := (&apps.AppRestore{Rec: rec, Backup: apps.AppBackup{Name: "20261221T033000Z", Items: []string{"volume:" + inst + "_data"}}}).Steps()
	if err != nil {
		t.Fatal(err)
	}
	spec := kernel.PlanSpec{Intent: "恢复"}
	for _, p := range steps {
		if p.Title == "启动应用" {
			p.Command = "false"
		}
		spec.Steps = append(spec.Steps, kernel.PlanStep{Title: p.Title, Host: "web-1", Command: p.Command, Undo: p.Undo, Timeout: p.Timeout})
	}
	req, err := s.Kernel.SubmitPlan(ctx, testOwner, spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Kernel.Approve(ctx, req.ID, testOwner, kernel.Proof{Digest: req.Digest, Reauthed: true, Typed: req.Confirm}); err != nil {
		t.Fatal(err)
	}
	got := waitState(t, s, req.ID, kernel.StateFailed)
	for _, tg := range got.Targets {
		if tg.Undo != "" && tg.UndoState != "ok" {
			t.Errorf("%s 应已回滚：%s", tg.Title, tg.UndoState)
		}
	}
	if !strings.Contains(got.Targets[2].Undo, "/before-") {
		t.Error("数据应换回刚另存的那份")
	}
	if c := installedOf(t, s, "web-1", inst).Containers; len(c) == 0 || c[0].State != "running" {
		t.Fatalf("应用应重新运行：%+v", c)
	}
}

// 卸载时可以连备份一起删；不勾就留着，重新装同名的还能用。
func TestUninstallDropBackups(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	inst := "uptime-kuma"
	target := []appTarget{{Host: "web-1", Instance: inst}}
	backups := func() (files int, scheduled bool) {
		t.Helper()
		for _, x := range s.installedOn(ctx, testOwner, []string{"web-1"})[0].Installed {
			if x.Instance == inst {
				return x.Backups, x.BackupSchedule
			}
		}
		t.Fatal("没有这个实例")
		return
	}
	uninstall := func(in appActionBody, intent string) {
		t.Helper()
		in.Targets = target
		p, err := s.planAppAction(ctx, testOwner, in)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.intent(1); got != intent {
			t.Errorf("说明应是 %q，得到 %q", intent, got)
		}
		if got := strings.HasSuffix(p.plan[0].command, " && rm -rf ~/.hostower/app-backups/"+inst); got != in.DropBackups {
			t.Errorf("删备份的命令不对：%s", p.plan[0].command)
		}
		runApproved(t, s, "web-1", p.plan[0].command)
	}

	installPlain(t, s, "web-1", inst)
	if n, _ := backups(); n != 0 {
		t.Fatalf("还没有备份：%d", n)
	}
	dailyBackup(t, s, "web-1", inst)
	sc := s.backupScheduleOf("web-1", inst)
	r, err := s.Kernel.SubmitScheduled(ctx, scheduleActor(sc.Schedule), sc.ID)
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, s, r.ID, kernel.StateDone)
	if n, on := backups(); n != 1 || !on {
		t.Fatalf("应有一份备份和定时备份：%d %v", n, on)
	}

	// 连数据一起删但没勾备份：备份还在。
	uninstall(appActionBody{Action: apps.ActPurge}, "卸载并删除数据：应用实例 "+inst)
	installPlain(t, s, "web-1", inst)
	if n, _ := backups(); n != 1 {
		t.Fatalf("没勾选就不该删备份：%d", n)
	}
	uninstall(appActionBody{Action: apps.ActUninstall, DropBackups: true}, "卸载并删除备份：应用实例 "+inst)
	installPlain(t, s, "web-1", inst)
	if n, _ := backups(); n != 0 {
		t.Fatalf("勾选了就该删掉备份：%d", n)
	}
	uninstall(appActionBody{Action: apps.ActPurge, DropBackups: true}, "卸载并删除数据和备份：应用实例 "+inst)

	installPlain(t, s, "web-1", inst)
	for _, act := range []string{apps.ActStop, actUpdate} {
		if _, err := s.planAppAction(ctx, testOwner, appActionBody{Action: act, Targets: target, DropBackups: true}); err == nil {
			t.Errorf("%s 不该能删备份", act)
		}
	}

	// 主 Agent 所在的实例只能先替换再卸载；停止、重启不受影响。
	if err := s.writeCrewMain(crewMain{Name: mcpTokenNameFor("web-1", inst)}, "owner"); err != nil {
		t.Fatal(err)
	}
	for act, blocked := range map[string]bool{apps.ActUninstall: true, apps.ActPurge: true, apps.ActStop: false} {
		_, err := s.planAppAction(ctx, testOwner, appActionBody{Action: act, Targets: target})
		if got := err != nil && strings.Contains(err.Error(), "主 Agent"); got != blocked {
			t.Errorf("主 Agent 在的实例，%s：%v", act, err)
		}
	}
}

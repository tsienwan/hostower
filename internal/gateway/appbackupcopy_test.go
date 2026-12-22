package gateway

import (
	"context"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 把 web-1 上的备份复制到 web-2 → 两台都看得见 → 原件删掉以后取回 → 删掉复制品。
func TestAppBackupCopy(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	const inst = "uptime-kuma"
	installPlain(t, s, "web-1", inst)
	run := func(res map[string]any, err error) *kernel.Request {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		r := res["request"].(*kernel.Request)
		if r.State == kernel.StatePending {
			if _, err := s.Kernel.Approve(ctx, r.ID, testOwner, kernel.Proof{Digest: r.Digest, Reauthed: true, Typed: r.Confirm}); err != nil {
				t.Fatal(err)
			}
		}
		return waitState(t, s, r.ID, kernel.StateDone)
	}
	run(s.doAppBackup(ctx, testOwner, appBackupBody{Host: "web-1", Instance: inst, Mode: "run", Items: []string{"path:config"}, Keep: 3}))
	backups := func() []apps.AppBackup {
		t.Helper()
		res, err := s.doAppBackup(ctx, testOwner, appBackupBody{Host: "web-1", Instance: inst, Mode: "check"})
		if err != nil {
			t.Fatal(err)
		}
		return res["check"].(appBackupView).Backups
	}
	copies := func(host string) []apps.BackupCopy {
		return s.installedOn(ctx, testOwner, []string{host})[0].Copies
	}
	name := backups()[0].Name

	in := backupCopyBody{Host: "web-1", Instance: inst, Backup: name, To: "web-2", Mode: "check"}
	res, err := s.doBackupCopy(ctx, testOwner, in)
	if err != nil {
		t.Fatal(err)
	}
	v := res["check"].(*backupCopyView)
	if len(v.Blockers) != 0 || v.Level != risk.L2 || len(v.Steps) != 6 || v.Addr == "" || v.Bytes == 0 || v.Local {
		t.Fatalf("检查：%+v", v)
	}
	in.Mode = "submit"
	if r := run(s.doBackupCopy(ctx, testOwner, in)); !strings.Contains(r.Intent, "复制到 web-2") {
		t.Errorf("用途：%s", r.Intent)
	}
	got := copies("web-2")
	if len(got) != 1 || got[0].From != "web-1" || got[0].Instance != inst || got[0].App != inst || got[0].Name != name || got[0].Bytes != v.Bytes {
		t.Fatalf("web-2 上应看得见复制品：%+v", got)
	}
	// 复制品不算 web-2 上应用自己的备份；再复制一次会拦住。
	if len(copies("web-1")) != 0 {
		t.Error("web-1 上没有复制来的")
	}
	in.Mode = "check"
	if res, err := s.doBackupCopy(ctx, testOwner, in); err != nil || strings.Join(res["check"].(*backupCopyView).Blockers, ",") != "exists" {
		t.Errorf("已经有了应该拦住：%v %v", res, err)
	}
	in.Mode = "submit"
	if _, err := s.doBackupCopy(ctx, testOwner, in); err == nil {
		t.Error("拦住的不能提交")
	}

	// 取回：web-2 上没有装这个应用，放不进去；web-1 上原件还在时也不用取。
	back := backupCopyBody{Host: "web-2", From: "web-1", Instance: inst, Backup: name, To: "web-2", Mode: "check"}
	if _, err := s.doBackupCopy(ctx, testOwner, back); err == nil {
		t.Error("没有装这个应用的主机放不进去")
	}
	run(s.doAppBackup(ctx, testOwner, appBackupBody{Host: "web-1", Instance: inst, Mode: "delete", Backup: name}))
	if len(backups()) != 0 {
		t.Fatal("原件应已删掉")
	}
	back.To, back.Mode = "web-1", "submit"
	run(s.doBackupCopy(ctx, testOwner, back))
	if b := backups(); len(b) != 1 || b[0].Name != name || len(b[0].Items) != 1 {
		t.Fatalf("取回后应能照常恢复：%+v", b)
	}
	// web-2 上也装了同名的应用：同一台主机上直接放进去，不经过 SSH。
	installPlain(t, s, "web-2", inst)
	back.To, back.Mode = "web-2", "check"
	res, err = s.doBackupCopy(ctx, testOwner, back)
	if err != nil {
		t.Fatal(err)
	}
	if v := res["check"].(*backupCopyView); !v.Local || len(v.Steps) != 1 || strings.Contains(v.Steps[0].Command, "ssh") {
		t.Errorf("同一台主机：%+v", v)
	}
	back.Mode = "submit"
	run(s.doBackupCopy(ctx, testOwner, back))

	run(s.doBackupCopy(ctx, testOwner, backupCopyBody{Host: "web-2", From: "web-1", Instance: inst, Backup: name, Mode: "delete"}))
	if got := copies("web-2"); len(got) != 0 {
		t.Fatalf("复制品应已删掉：%+v", got)
	}

	for what, bad := range map[string]backupCopyBody{
		"同一台主机":   {Host: "web-1", Instance: inst, Backup: name, To: "web-1", Mode: "check"},
		"没有的主机":   {Host: "web-1", Instance: inst, Backup: name, To: "nope", Mode: "check"},
		"没有的备份":   {Host: "web-1", Instance: inst, Backup: "20200101T000000Z", To: "web-2", Mode: "check"},
		"名字夹带命令":  {Host: "web-1", Instance: inst, Backup: "x;id", To: "web-2", Mode: "submit"},
		"删的不是复制品": {Host: "web-1", Instance: inst, Backup: name, Mode: "delete"},
		"不认识的操作":  {Host: "web-1", Instance: inst, Backup: name, To: "web-2", Mode: "x"},
	} {
		if _, err := s.doBackupCopy(ctx, testOwner, bad); err == nil {
			t.Errorf("%s：应该拒绝", what)
		}
	}
}

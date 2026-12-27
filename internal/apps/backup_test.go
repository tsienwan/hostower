package apps

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func level(t *testing.T, cmd string) risk.Level {
	t.Helper()
	return risk.New().Classify(cmd).Level
}

func shellOK(t *testing.T, cmd string) {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("没有 sh")
	}
	// 多实例命令可能超过 Windows 的命令行长度限制。
	p := exec.Command(sh, "-n")
	p.Stdin = strings.NewReader(cmd)
	if out, err := p.CombinedOutput(); err != nil {
		t.Fatalf("shell 语法不对：%v\n%s\n%s", err, out, cmd)
	}
}

func TestBackupCommand(t *testing.T) {
	b := BackupSpec{Instance: "wiki", Items: []string{"path:config", "volume:wiki_data", "volume:wiki_db"}, Volumes: []string{"wiki_db", "wiki_data"}, Keep: 7, Pause: true}
	cmd, err := b.Command()
	if err != nil {
		t.Fatal(err)
	}
	shellOK(t, cmd)
	// 会删掉旧的备份，所以是 L2：能预先批准，不能自动放行。
	if l := level(t, cmd); l != risk.L2 {
		t.Fatalf("备份应该是 L2，现在是 %s：%+v", l, risk.New().Classify(cmd).Findings)
	}
	for _, want := range []string{"wiki_data:/m/vol/wiki_data:ro", `/apps/wiki/config:/m/dir/config:ro"`, "docker pause $run", "tail -n +8 ", "'wiki_data wiki_db '"} {
		if !strings.Contains(cmd, want) {
			t.Errorf("命令里应该有 %q：\n%s", want, cmd)
		}
	}
	got, ok := ParseBackupCommand(cmd)
	if !ok || got.Instance != "wiki" || got.Keep != 7 || !got.Pause || strings.Join(got.Items, " ") != "volume:wiki_data volume:wiki_db path:config" {
		t.Fatalf("应该认得出自己渲染的命令：%+v %v", got, ok)
	}
	if _, ok := ParseBackupCommand(cmd + "\nrm -rf /srv"); ok {
		t.Fatal("被改过的命令不能当成备份")
	}
	for _, bad := range []BackupSpec{
		{Instance: "../x", Items: b.Items, Keep: 7},
		{Instance: "wiki", Keep: 7},
		{Instance: "wiki", Items: []string{"path:.env"}, Keep: 7},
		{Instance: "wiki", Items: []string{"path:../../etc"}, Keep: 7},
		{Instance: "wiki", Items: []string{"volume:a b"}, Keep: 7},
		{Instance: "wiki", Items: b.Items, Volumes: []string{"x'; rm -rf /"}, Keep: 7},
		{Instance: "wiki", Items: b.Items, Keep: 0},
		{Instance: "wiki", Items: b.Items, Keep: 99},
	} {
		if _, err := bad.Command(); err == nil {
			t.Errorf("应该拒绝：%+v", bad)
		}
	}
}

// 只新增、不删旧的那种（更新之前先备份）：命令里没有删备份的那一段，等级也低一级。
func TestBackupKeepAll(t *testing.T) {
	b := BackupSpec{Instance: "wiki", Items: []string{"path:config", "volume:wiki_data"}, Volumes: []string{"wiki_data"}, KeepAll: true, Pause: true}
	cmd, err := b.Command()
	if err != nil {
		t.Fatal(err)
	}
	shellOK(t, cmd)
	if l := level(t, cmd); l != risk.L1 {
		t.Fatalf("只新增的备份应该是 L1，现在是 %s：%+v", l, risk.New().Classify(cmd).Findings)
	}
	if strings.Contains(cmd, "tail -n +") {
		t.Fatalf("不该删旧的备份：\n%s", cmd)
	}
	if got, ok := ParseBackupCommand(cmd); !ok || !got.KeepAll || got.Keep != 0 {
		t.Fatalf("应该认得出自己渲染的命令：%+v %v", got, ok)
	}
	b.Keep = 7
	if _, err := b.Command(); err == nil {
		t.Error("只新增和保留份数不能同时给")
	}
}

// 一条命令看完所有应用：谁有数据、最近一份备份是什么时候。
func TestBackupsBrief(t *testing.T) {
	for _, cmd := range []string{DeploymentsCommand, DeploymentsCommand + "; " + BackupsCommand} {
		shellOK(t, cmd)
		if l := level(t, cmd); l != risk.L0 {
			t.Fatalf("查询部署摘要应为只读：%s %+v", l, risk.New().Classify(cmd).Findings)
		}
	}
	shellOK(t, ListCommand+"; "+BackupsCommand)
	if l := level(t, ListCommand+"; "+BackupsCommand); l != risk.L0 {
		t.Fatalf("应该是只读的：%s %+v", l, risk.New().Classify(BackupsCommand).Findings)
	}
	out := `{"app":"wiki","type":"compose","instance":"wiki","version":"2"}
---
wiki	wiki-app-1	running	Up 3 minutes
---
wiki:2	sha256:0000000000000000000000000000000000000000000000000000000000000000
== volumes
wiki/wiki_data
other/other_db
== entries
/home/deploy/.hostower/apps/proxy/app.json
/home/deploy/.hostower/apps/proxy/compose.yaml
/home/deploy/.hostower/apps/bot/app.json
/home/deploy/.hostower/apps/bot/config
== files
/home/deploy/.hostower/app-backups/wiki/20261220T033000Z.tar.gz
/home/deploy/.hostower/app-backups/wiki/20261221T033000Z.tar.gz
/home/deploy/.hostower/app-backups/wiki/before-20261222T033000Z.tar.gz
/home/deploy/.hostower/app-backups/wiki/mine.tar.gz
== copies
/home/deploy/.hostower/app-backups-from/web-2/blog/20261221T033000Z.tar.gz|2048
/home/deploy/.hostower/app-backups-from/web-2/blog/x;id.tar.gz|1
== copyinfo
/home/deploy/.hostower/app-backups-from/web-2/blog/20261221T033000Z.json:"app":"ghost"
/home/deploy/.hostower/app-backups-from/web-2/blog/20261221T033000Z.json:"version":"5"
/home/deploy/.hostower/app-backups-from/web-2/blog/20261221T033000Z.json:"version":"参数里的"
== end
`
	got, copies, ok := ParseBackups(out)
	if !ok || !got["wiki"].Data || got["wiki"].Files != 3 || got["wiki"].Newest.Format(backupStamp) != "20261221T033000Z" {
		t.Fatalf("wiki：%+v", got["wiki"])
	}
	if !got["bot"].Data || got["proxy"].Data || got["bot"].Files != 0 || !got["bot"].Newest.IsZero() {
		t.Fatalf("bot 有数据、proxy 没有：%+v", got)
	}
	if len(copies) != 1 || copies[0].From != "web-2" || copies[0].Instance != "blog" || copies[0].App != "ghost" || copies[0].Version != "5" || copies[0].Bytes != 2048 {
		t.Fatalf("从别的主机复制来的：%+v", copies)
	}
	// 接在“已安装”列表后面，不影响列表的解析。
	if list, digests := ParseListDigests(out); len(list) != 1 || len(list[0].Containers) != 1 || len(digests) != 1 {
		t.Fatalf("列表解析受了影响：%+v %v", list, digests)
	}
	if _, _, ok := ParseBackups("== volumes\n"); ok {
		t.Error("没跑完的输出不能当成“没有备份”")
	}
}

func TestBackupList(t *testing.T) {
	cmd, err := BackupCheckCommand("wiki", []string{"wiki-app-1"})
	if err != nil {
		t.Fatal(err)
	}
	if l := level(t, cmd); l != risk.L0 {
		t.Fatalf("查看备份应该是只读的：%s %+v", l, risk.New().Classify(cmd).Findings)
	}
	st, err := ParseBackupCheck("wiki", `== compose
services: {app: {image: wiki:2}}
== entries
.env
app.json
compose.yaml
config
== files
/home/deploy/.hostower/app-backups/wiki/20261220T033000Z.tar.gz|1048576
/home/deploy/.hostower/app-backups/wiki/20261221T033000Z.tar.gz|2097152
/home/deploy/.hostower/app-backups/wiki/before-20261221T100000Z.tar.gz|10
/home/deploy/.hostower/app-backups/wiki/mine.tar.gz|10
== records
/home/deploy/.hostower/app-backups/wiki/20261221T033000Z.json:{"items":["volume:wiki_data"],"record":{"app":"wiki","version":"v2.1","type":"compose","instance":"wiki"}
/home/deploy/.hostower/app-backups/wiki/20261221T033000Z.json:}
== volumes
wiki_data
== free
/dev/vda1 100 40 60 40% /
== end
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Backups) != 3 || !st.Backups[0].Before || st.Backups[1].Version != "v2.1" || st.Backups[1].Bytes != 2097152 || len(st.Backups[2].Items) != 0 || st.FreeKB != 60 || len(st.Volumes) != 1 ||
		len(st.Data.Items) != 2 || !strings.HasPrefix(st.Backups[0].Path, "/home/deploy/") {
		t.Fatalf("解析结果不对：%+v", st)
	}
	if _, err := ParseBackupCheck("wiki", "== files\n"); err == nil {
		t.Fatal("没跑完的检查应该报错")
	}
}

// 卸载时一起删备份：只删这个实例自己的目录，名字不合法就不给命令。
func TestBackupsDropCommand(t *testing.T) {
	cmd, err := BackupsDropCommand("kuma")
	if err != nil || !strings.HasSuffix(cmd, "/.hostower/app-backups/kuma") && !strings.HasSuffix(cmd, `/.hostower/app-backups/kuma"`) {
		t.Fatalf("命令不对：%q %v", cmd, err)
	}
	for _, bad := range []string{"", ".", "..", "../x", "a/b", "a b", "a;id", "*", "~", "$HOME"} {
		if cmd, err := BackupsDropCommand(bad); err == nil {
			t.Errorf("实例名 %q 不该通过，得到 %q", bad, cmd)
		}
	}
}

func TestRestoreSteps(t *testing.T) {
	rec := Record{App: "wiki", Version: "v3.0", Type: TypeCompose, Instance: "wiki"}
	old := Record{App: "wiki", Version: "v2.1", Type: TypeCompose, Instance: "wiki"}
	r := AppRestore{Rec: rec, At: time.Date(2026, 12, 22, 1, 2, 3, 0, time.UTC),
		Backup: AppBackup{Name: "20261221T033000Z", Items: []string{"volume:wiki_data", "path:config"}, Record: &old}}
	steps, err := r.Steps()
	if err != nil || len(steps) != 4 {
		t.Fatalf("只恢复数据应该是 4 步：%d %v", len(steps), err)
	}
	r.Compose, r.OldCompose = "services: {a: {image: wiki:3}}\n", "services: {a: {image: wiki:2}}\n"
	if steps, err = r.Steps(); err != nil || len(steps) != 5 {
		t.Fatalf("连版本一起换回应该是 5 步：%d %v", len(steps), err)
	}
	for _, st := range steps {
		shellOK(t, st.Command)
		if st.Undo != "" {
			shellOK(t, st.Undo)
		}
		if l := level(t, st.Command); l >= risk.L3 {
			t.Errorf("%s 被判成了 %s：%+v", st.Title, l, risk.New().Classify(st.Command).Findings)
		}
	}
	if !strings.Contains(steps[3].Command, "20261221T033000Z.tar.gz") || !strings.Contains(steps[3].Undo, "before-20261222T010203Z.tar.gz") {
		t.Fatalf("失败时要换回刚另存的那一份：%s\n%s", steps[3].Command, steps[3].Undo)
	}
	if !strings.Contains(steps[2].Undo, "wiki:3") || !strings.Contains(steps[2].Command, "wiki:2") {
		t.Fatal("版本要换得过去也换得回来")
	}
	r.Backup.Record = nil
	if _, err := r.Steps(); err == nil {
		t.Fatal("不知道当时的版本时不能换版本")
	}
	r.OldCompose, r.Backup.Name = "", "../../x"
	if _, err := r.Steps(); err == nil {
		t.Fatal("备份名字不合法应该拒绝")
	}
}

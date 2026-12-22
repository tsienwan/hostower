package apps

import (
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

const copyName = "20261221T033000Z"

func sampleTransfer() *BackupTransfer {
	return &BackupTransfer{Src: BackupRef{Instance: "wiki", Name: copyName}, Dst: BackupRef{From: "web-1", Instance: "wiki", Name: copyName}, To: "web-2",
		Bytes: 1 << 30, SrcAddr: "192.0.2.10", SrcPort: 2222, SrcUser: "deploy", SrcHostKey: "ssh-ed25519 " + strings.Repeat("A", 68), TargetIP: "192.0.2.20"}
}

func TestBackupTransferSteps(t *testing.T) {
	steps, err := sampleTransfer().Steps()
	if err != nil {
		t.Fatal(err)
	}
	on, top := "", risk.L0
	for _, s := range steps {
		on += s.On + " "
		shellOK(t, s.Command)
		top = risk.Max(top, level(t, s.Command))
		if s.Undo != "" {
			shellOK(t, s.Undo)
		}
	}
	if on != "dst src dst dst src dst " || top != risk.L2 {
		t.Fatalf("步骤的顺序或等级不对：%s %s", on, top)
	}
	allow, pull := steps[1], steps[3]
	if allow.StdinFrom != 1 || !strings.Contains(allow.Command, `restrict,from=\"192.0.2.20\",expiry-time=`) || !strings.Contains(allow.Command, "$HOME/.hostower/backup-copy/wiki-"+copyName+"-web-2/send") {
		t.Errorf("密钥没有限制住：%s", allow.Command)
	}
	// 源主机上的脚本只读这一份备份的三个文件。
	if !strings.Contains(allow.Command, `json|compose.yaml|tar.gz) exec cat "$HOME"/.hostower/app-backups/wiki/`+copyName+`."$SSH_ORIGINAL_COMMAND"`) || allow.Undo == "" || steps[0].Undo == "" {
		t.Errorf("源主机上的脚本不对：%s", allow.Command)
	}
	// 收的一边：限量、核对，最后才改成正式的名字；对不上不留半份。
	for _, want := range []string{"~/.hostower/app-backups-from/web-1/wiki", "head -c 1073741825 ", "sha256sum", `trap 'rm -f "$f".tar.gz.part`, `mv "$f".tar.gz.part "$f".tar.gz && echo`} {
		if !strings.Contains(pull.Command, want) {
			t.Errorf("拉取的命令里没有 %q", want)
		}
	}
	if pull.Undo != "" {
		t.Error("核对过的备份不回滚")
	}
	// 同一份备份同时复制到两台主机：密钥和目录各是各的，互不影响。
	other := sampleTransfer()
	other.To = "web-3"
	if o, _ := other.Steps(); o[1].Undo == steps[1].Undo {
		t.Error("两次复制不能共用一把密钥")
	}
}

func TestBackupTransferLocal(t *testing.T) {
	tr := &BackupTransfer{Src: BackupRef{From: "web-1", Instance: "wiki", Name: copyName}, Dst: BackupRef{Instance: "wiki", Name: copyName}, Bytes: 2048}
	cmd, err := tr.Local()
	if err != nil {
		t.Fatal(err)
	}
	shellOK(t, cmd)
	if strings.Contains(cmd, "ssh") || !strings.Contains(cmd, "cat ~/.hostower/app-backups-from/web-1/wiki/"+copyName+".tar.gz") || !strings.Contains(cmd, "f=~/.hostower/app-backups/wiki/"+copyName) {
		t.Errorf("命令不对：%s", cmd)
	}
}

func TestBackupCopyRejects(t *testing.T) {
	for what, f := range map[string]func(*BackupTransfer){
		"主机名带斜杠":   func(b *BackupTransfer) { b.Dst.From = "../web-1" },
		"实例名带空格":   func(b *BackupTransfer) { b.Src.Instance, b.Dst.Instance = "a b", "a b" },
		"备份名不对":    func(b *BackupTransfer) { b.Src.Name, b.Dst.Name = "x;id", "x;id" },
		"两边不是同一份":  func(b *BackupTransfer) { b.Dst.Name = "20261220T033000Z" },
		"复制到自己":    func(b *BackupTransfer) { b.Dst = b.Src },
		"没有大小":     func(b *BackupTransfer) { b.Bytes = 0 },
		"目标主机名有引号": func(b *BackupTransfer) { b.To = "a'b" },
		"地址里有空格":   func(b *BackupTransfer) { b.SrcAddr = "192.0.2.10 -oProxyCommand=x" },
		"没有主机公钥":   func(b *BackupTransfer) { b.SrcHostKey = "" },
	} {
		b := sampleTransfer()
		f(b)
		if _, err := b.Steps(); err == nil {
			t.Errorf("%s：应该拒绝", what)
		}
	}
	if _, err := BackupCopyDeleteCommand(BackupRef{Instance: "wiki", Name: copyName}); err == nil {
		t.Error("删复制品的命令不能用来删应用自己的备份")
	}
}

func TestBackupCopyCheck(t *testing.T) {
	ref := BackupRef{Instance: "wiki", Name: copyName}
	cmd, err := BackupCopySourceCommand(ref)
	if err != nil {
		t.Fatal(err)
	}
	shellOK(t, cmd)
	if l := level(t, cmd); l != risk.L0 {
		t.Errorf("检查应该是只读的：%s", l)
	}
	out := "== files\n1024\n200\n300\n== record\n{\"items\":[\"volume:wiki_data\"],\"record\":{\"app\":\"wiki\",\"type\":\"compose\",\"instance\":\"wiki\",\"version\":\"2\"}\n}\n== user\ndeploy\n== hostkey\nssh-ed25519 " + strings.Repeat("A", 68) + " root@web-1\n== ip\nip=192.0.2.10\n== end\n"
	src, err := ParseBackupCopySource(out)
	if err != nil || src.Bytes != 1024 || src.Record.App != "wiki" || src.User != "deploy" || src.IP != "192.0.2.10" || src.HostKey == "" {
		t.Fatalf("%+v %v", src, err)
	}
	for _, bad := range []string{strings.Replace(out, "== end\n", "", 1), strings.Replace(out, "300\n", "", 1), "== files\n== record\n== end\n"} {
		if _, err := ParseBackupCopySource(bad); err == nil {
			t.Error("不完整的备份、没跑完的检查应该报错")
		}
	}

	// 目标主机：走公网时密钥限定公网地址，走内网或隧道地址时限定去那里的出口地址。
	dst := BackupRef{From: "web-1", Instance: "wiki", Name: copyName}
	for _, c := range []struct{ addr, extra, from string }{
		{"192.0.2.10", "", "192.0.2.20"},
		{"backup.example.com", "", "192.0.2.20"},
		{"10.8.0.1", "== route\n10.8.0.1 dev wg0 src 10.8.0.2 uid 1000\n    cache\n", "10.8.0.2"}, // hygiene:allow（内网、隧道网段的测试地址）
		{"100.64.0.1", "== route\n", ""},                                                          // hygiene:allow（内网、隧道网段的测试地址）
	} {
		cmd, err := BackupCopyTargetCommand(dst, c.addr, 22)
		if err != nil {
			t.Fatal(err)
		}
		shellOK(t, cmd)
		if l := level(t, cmd); l != risk.L0 {
			t.Errorf("%s：检查应该是只读的：%s", c.addr, l)
		}
		if strings.Contains(cmd, "== route") != (c.extra != "") {
			t.Errorf("%s：只有内网地址才查出口", c.addr)
		}
		tg, exists, err := ParseBackupCopyTarget(dst, "== docker\nssh\n== ip\nip=192.0.2.20\n== mounts\n== keyscan\n"+c.extra+"== end\n", "")
		if err != nil || exists || tg.From != c.from || !tg.SSH {
			t.Errorf("%s：%+v %v %v", c.addr, tg, exists, err)
		}
	}
	if _, exists, _ := ParseBackupCopyTarget(dst, "== mounts\nhas ~/.hostower/app-backups-from/web-1/wiki/"+copyName+".tar.gz\n== end\n", ""); !exists {
		t.Error("已经有了要认出来")
	}
}

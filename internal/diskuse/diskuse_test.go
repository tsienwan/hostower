package diskuse

import (
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func names(l []Dir) string {
	var s []string
	for _, d := range l {
		n := d.Name
		if d.Pending {
			n += "?"
		}
		if d.Mount {
			n += "@"
		}
		s = append(s, n)
	}
	return strings.Join(s, " ")
}

func TestUsage(t *testing.T) {
	head := "== usage\nuser ops\nsudo\nmount /\nmount /proc\nmount /srv/my\\040disk\n== scan\n"
	u := ParseUsage("/srv", head+"/srv/a b\n/srv/priv\n/srv/my disk\n== sizes\n9999999999999 exit=0\n143388\t/srv\n81936\t/srv/a b\n61444\t/srv/priv\n")
	if u.TotalKB != 143388 || u.FilesKB != 8 || names(u.Dirs) != "a b priv my disk@" || u.Partial || u.Denied || !u.Sudo {
		t.Errorf("算完的：%+v", u)
	}
	// 时间到了：没算到的排最前（多半是最大的），不把差额说成“这一层的文件”。
	u = ParseUsage("/srv", head+"/srv/a b\n/srv/huge\n== sizes\n9999999999999 exit=124\n81936\t/srv/a b\n")
	if !u.Partial || u.TotalKB != 81936 || u.FilesKB != 0 || names(u.Dirs) != "huge? a b" {
		t.Errorf("没算完的：%+v", u)
	}
	u = ParseUsage("/srv", "== usage\nuser plain\n== scan\n/srv/priv\n== sizes\n9999999999999 exit=1\n12\t/srv\n4\t/srv/priv\n")
	if !u.Denied || u.Partial {
		t.Errorf("没权限看全的：%+v", u)
	}
	u = ParseUsage("/", "== usage\nuser root\nroot\nmount /\nmount /proc\nmount /proc/bus\n== scan\n/usr\n/proc\n== sizes\n9999999999999 exit=1\n100\t/\n90\t/usr\n")
	if names(u.Dirs) != "usr proc@" || u.FilesKB != 10 || u.Denied {
		t.Errorf("根目录，root 看时有文件中途消失不算没权限：%+v", u)
	}
	if u = ParseUsage("/nope", "== usage\nuser root\nroot\nmissing\n== scan\n== sizes\n9999999999999 exit=1\n"); !u.Missing || u.Partial || u.Dirs == nil {
		t.Errorf("没有这个目录：%+v", u)
	}
}

func TestFiles(t *testing.T) {
	f := ParseFiles("== files\nuser ops\nsudo\n9999999999999 exit=124\n163848 1797962416.0921 /srv/a b/big one.bin\n122880 1797962416 /srv/p.bin\nx y /z\nrest of a name\n")
	if len(f.Files) != 2 || f.Files[0] != (File{"/srv/a b/big one.bin", 83890176, 1797962416}) || !f.Partial || f.Denied {
		t.Errorf("大文件：%+v", f)
	}
}

// 查看都得是 L0，换成放凭据的目录就不是了。
func TestLevels(t *testing.T) {
	e := risk.New()
	for _, c := range []string{UsageCommand("/"), UsageCommand("/srv/it's a dir"), FilesCommand("/data"), CleanCommand} {
		if v := e.Classify(c); v.Level != risk.L0 {
			t.Errorf("应是 L0：%s %+v\n%s", v.Level, v.Findings, c)
		}
	}
	if v := e.Classify(UsageCommand("/root/.ssh")); v.Level == risk.L0 {
		t.Error("放密钥的目录不该能看")
	}
	for in, want := range map[string]string{"/": "/", "/var/": "/var", "/var/../etc": "/etc", "var": "", "": "", "/a\nb": "", "-x": ""} {
		if got, _ := CleanPath(in); got != want {
			t.Errorf("%q → %q，应是 %q", in, got, want)
		}
	}
}

const cleanOut = `== clean
user ops
sudo
apt 912340	/var/cache/apt/archives
journal 1204800	/var/log/journal
tmp 409600 37
sudo-docker
dangling 610.5MB
dangling 1.2GB
df Images|3.1GB (58%)
df Containers|0B (0%)
df Local Volumes|1.2GB (30%)
df Build Cache|14.7MB
`

func TestClean(t *testing.T) {
	c := ParseClean(cleanOut)
	got := map[string]int64{}
	for _, i := range c.Items {
		got[i.Key] = i.Bytes
	}
	if len(got) != 5 || got["apt"] != 912340*1024 || got["journal"] != 1000000*1024 || got["tmp"] != 409600*512 || got["images"] != 1810500000 || got["build"] != 14700000 || c.Unused != 3100000000 {
		t.Fatalf("能清理的几项：%+v", c)
	}
	cmd, intent, err := ActionCommand(c, []string{"build", "apt", "journal", "tmp"})
	want := "sudo -n apt-get clean && sudo -n journalctl --vacuum-size=200M && sudo -n " + oldTmp + " -delete && sudo -n docker builder prune -a -f"
	if err != nil || cmd != want || intent != "清理磁盘空间（4 项）" {
		t.Errorf("清理命令：%q %q %v", cmd, intent, err)
	}
	e := risk.New()
	if v := e.Classify(cmd); v.Level != risk.L2 {
		t.Errorf("带 prune 和 -delete 的应是 L2：%s", v.Level)
	}
	if cmd, intent, _ = ActionCommand(c, []string{"apt"}); cmd != "sudo -n apt-get clean" || intent != "清理软件包缓存" {
		t.Errorf("单独一项：%q %q", cmd, intent)
	}
	for _, bad := range [][]string{nil, {"dnf"}, {"/var/lib"}, {"apt", "rm"}} {
		if cmd, _, err := ActionCommand(c, bad); err == nil {
			t.Errorf("%v 不该通过：%s", bad, cmd)
		}
	}
	// 日志不到 200 MB、缓存几乎是空的就不列；普通账号清不了系统的东西，但在 docker 组里能清 Docker 的。
	c = ParseClean("== clean\nuser plain\napt 900000\t/x\njournal 150000\t/var/log/journal\ntmp 0 0\ndocker\ndf Build Cache|2GB\n")
	if len(c.Items) != 1 || c.Items[0].Key != "build" {
		t.Errorf("普通账号：%+v", c.Items)
	}
	if cmd, _, _ := ActionCommand(c, []string{"build"}); cmd != "docker builder prune -a -f" {
		t.Errorf("在 docker 组里不用 sudo：%s", cmd)
	}
	if c = ParseClean("== clean\nuser root\nroot\napt \njournal 4096\t/var/log/journal\n"); len(c.Items) != 0 || c.Items == nil {
		t.Errorf("没什么可清的：%+v", c)
	}
}

func TestDockerSize(t *testing.T) {
	for in, want := range map[string]int64{"0B": 0, "12.3kB": 12300, "340MB (12%)": 340000000, "1.2GB": 1200000000, "2TB": 2000000000000, "N/A": 0, "": 0} {
		if got := dockerSize(in); got != want {
			t.Errorf("%q = %d，应是 %d", in, got, want)
		}
	}
}

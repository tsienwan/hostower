package hostmaint

import (
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 检查命令走只读查询，必须是 L0。
func TestStatusCommandReadOnly(t *testing.T) {
	if r := risk.New().Classify(StatusCommand); r.Level != risk.L0 {
		t.Fatalf("检查命令应是 L0，得到 %s：%+v", r.Level, r.Findings)
	}
}

const aptOut = `user ops
sudo
docker
hostname web-1
reboot
reboot-pkg dbus
reboot-pkg dbus
reboot-pkg bad pkg
pm apt
lists 1797400000
up nginx/trixie-security 1.26.3-3+deb13u1 amd64 [upgradable from: 1.26.3-3]
up curl/trixie-updates 8.14.1-2 amd64 [upgradable from: 8.14.1-1]
up curl/trixie-updates 8.14.1-2 amd64 [upgradable from: 8.14.1-1]
up ;rm/x 1 amd64 [upgradable from: 0]
`

func TestParse(t *testing.T) {
	s := Parse(aptOut)
	if s.User != "ops" || s.Root || !s.Sudo || !s.Docker || s.InGroup || s.Hostname != "web-1" || s.Resolves {
		t.Errorf("账号和主机名：%+v", s)
	}
	if !s.Reboot || strings.Join(s.RebootPkgs, ",") != "dbus" {
		t.Errorf("重启：%v %v", s.Reboot, s.RebootPkgs)
	}
	if s.PM != "apt" || s.Lists != 1797400000 || len(s.Upgrades) != 2 || s.Security != 1 {
		t.Fatalf("升级：%+v", s)
	}
	if s.Upgrades[0].Name != "nginx" || !s.Upgrades[0].Security || s.Upgrades[1].Name != "curl" || s.Upgrades[1].Version != "8.14.1-2" {
		t.Errorf("安全更新排前面：%+v", s.Upgrades)
	}
	d := Parse("user root\nroot\nhostname db-1\nresolves\npm dnf\nup nginx.x86_64  1:1.26.3-1.el9  appstream\n")
	if !d.Root || !d.Resolves || d.PM != "dnf" || len(d.Upgrades) != 1 || d.Upgrades[0].Name != "nginx" || d.Upgrades[0].Version != "1:1.26.3-1.el9" {
		t.Errorf("dnf：%+v", d)
	}
	if bad := Parse("user Root$\nhostname a;b\n"); bad.User != "" || bad.Hostname != "" {
		t.Errorf("不合法的名字不收：%+v", bad)
	}
}

func TestCommands(t *testing.T) {
	e := risk.New()
	s := Parse(aptOut)
	up, err := UpgradeCommand(s)
	if err != nil || !strings.HasPrefix(up, "sudo -n env DEBIAN_FRONTEND=noninteractive apt-get update -q && ") || !strings.Contains(up, "--force-confold full-upgrade") {
		t.Fatalf("升级：%v %s", err, up)
	}
	if r := e.Classify(up); r.Level != risk.L1 {
		t.Errorf("升级应是 L1，得到 %s", r.Level)
	}
	rb, err := RebootCommand(s)
	if err != nil || !strings.HasPrefix(rb, "sudo -n shutdown -r +1") {
		t.Fatalf("重启：%v %s", err, rb)
	}
	if r := e.Classify(rb); r.Level != risk.L2 {
		t.Errorf("重启应是 L2，得到 %s", r.Level)
	}
	fx, err := HostnameFixCommand(s)
	if err != nil || fx != `printf '127.0.1.1 %s\n' 'web-1' | sudo -n tee -a /etc/hosts >/dev/null` {
		t.Fatalf("修主机名：%v %s", err, fx)
	}
	if r := e.Classify(fx); r.Level < risk.L1 {
		t.Errorf("改 /etc/hosts 不能是只读，得到 %s", r.Level)
	}
	if _, err := HostnameFixCommand(Parse("user ops\nsudo\nhostname web-1\nresolves\n")); err == nil {
		t.Error("能解析时不用修")
	}
	plain := Parse("user ops\nhostname web-1\npm apt\n")
	for name, f := range map[string]func(Status) (string, error){"升级": UpgradeCommand, "重启": RebootCommand, "修主机名": HostnameFixCommand} {
		if _, err := f(plain); err == nil {
			t.Errorf("%s：不是 root 也不能 sudo 时应该拒绝", name)
		}
	}
	if _, err := UpgradeCommand(Parse("root\n")); err == nil {
		t.Error("不认识包管理器时应该拒绝")
	}
	if c, _ := UpgradeCommand(Parse("root\npm dnf\n")); c != "dnf -y -q upgrade" {
		t.Errorf("root 用 dnf：%s", c)
	}
}

func TestIsReboot(t *testing.T) {
	for cmd, want := range map[string]bool{
		"reboot": true, "sudo -n shutdown -r +1 'Hostower: 系统维护重启'": true, "shutdown -r now": true, "/sbin/shutdown -h -r now": true,
		"systemctl reboot": true, "sudo systemctl --no-wall reboot": true, "apt-get update && sudo reboot": true, "sync; reboot; exit": true, "init 6": true,
		"sudo -n true\nreboot": true, "/usr/sbin/reboot &": true,
		"shutdown -c": false, "shutdown -h now": false, "poweroff": false, "systemctl status reboot.target": false, "echo reboot": false,
		"grep reboot /var/log/syslog": false, "last reboot": false, "reboot-notifier": false, "init 0": false, "systemctl restart nginx": false, "": false,
	} {
		if got := IsReboot(cmd); got != want {
			t.Errorf("%q：%v，应该是 %v", cmd, got, want)
		}
	}
}

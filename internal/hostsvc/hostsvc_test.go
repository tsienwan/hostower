package hostsvc

import (
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

const listOut = `== services
user ops
sudo
== show
MemoryCurrent=[not set]
Id=broken-demo.service
Description=Broken demo
LoadState=loaded
ActiveState=failed
SubState=failed
UnitFileState=enabled
Result=exit-code
ExecMainStatus=1
ActiveEnterTimestamp=Tue 2026-12-22 17:41:35 UTC
InactiveEnterTimestamp=Tue 2026-12-22 17:41:36 UTC

MemoryCurrent=13373440
Id=nginx.service
Description=A high performance web server
LoadState=loaded
ActiveState=active
SubState=running
UnitFileState=enabled
ActiveEnterTimestamp=Tue 2026-12-22 17:41:35 UTC

MemoryCurrent=18446744073709551615
Id=ssh.service
Description=ssh.service
LoadState=loaded
ActiveState=active
SubState=running
UnitFileState=disabled
TriggeredBy=ssh.socket

Id=loop.service
LoadState=loaded
ActiveState=activating
SubState=auto-restart
UnitFileState=enabled

Id=systemd-sysusers.service
LoadState=loaded
ActiveState=active
SubState=exited
UnitFileState=static

Id=gone.service
LoadState=not-found
ActiveState=inactive
UnitFileState=

Id=blocked.service
LoadState=masked
ActiveState=inactive
UnitFileState=masked
== files
nginx.service                          enabled         enabled
sshd.service                           alias           -
getty@.service                         enabled         enabled
backup.service                         disabled        enabled
rc.service                             masked          enabled
fstrim.service                         static          -
bad;name.service                       enabled         enabled
== end
`

func TestParseList(t *testing.T) {
	l := ParseList(listOut)
	if !l.Systemd || l.Root || !l.Sudo || l.User != "ops" {
		t.Fatalf("账号：%+v", l.Perms)
	}
	var got []string
	by := map[string]Service{}
	for _, s := range l.Services {
		got = append(got, strings.TrimSuffix(s.Unit, ".service")+":"+s.State+":"+s.Boot)
		by[s.Unit] = s
	}
	want := "broken-demo:failed:on loop:restarting:on nginx:running:on ssh:running:off backup:stopped:off systemd-sysusers:exited:static blocked:stopped:masked fstrim:stopped:static"
	if strings.Join(got, " ") != want {
		t.Errorf("出问题的排最前，别名、模板、不存在的、名字不合法的不列：\n得到 %s\n应是 %s", strings.Join(got, " "), want)
	}
	if n := by["nginx.service"]; n.Memory != 13373440 || n.Since != 1797961295 {
		t.Errorf("内存和时间：%+v", n)
	}
	if s := by["ssh.service"]; s.Memory != 0 || s.By != "ssh.socket" || s.Description != "" {
		t.Errorf("没有记账的内存当作没有、说明和名字相同就不重复：%+v", s)
	}
	if b := by["broken-demo.service"]; b.Since != 1797961296 {
		t.Errorf("失败的看停下来的时间：%+v", b)
	}

	n := ParseList("== services\nuser root\nroot\ninit init\nopenrc\n== end\n")
	if n.Systemd || n.Init != "OpenRC" || !n.CanRun() || n.Services == nil {
		t.Errorf("没有 systemd：%+v", n)
	}
	if c := ParseList("== services\nuser root\nroot\ninit sh\n== end\n"); c.Systemd || c.Init != "sh" {
		t.Errorf("容器里：%+v", c)
	}
}

func TestDetail(t *testing.T) {
	e := risk.New()
	cmd, err := DetailCommand(`dev-disk\x2dby.service`)
	if err != nil || !strings.Contains(cmd, `'dev-disk\x2dby.service'`) {
		t.Fatalf("带反斜杠的名字要加引号：%s %v", cmd, err)
	}
	for _, c := range []string{ListCommand, cmd} {
		if v := e.Classify(c); v.Level != risk.L0 {
			t.Errorf("查看应是 L0：%s %+v", v.Level, v.Findings)
		}
	}
	for _, bad := range []string{"", "nginx", "-x.service", "a b.service", "$(id).service", "getty@.service", "../x.service", "a;reboot.service"} {
		if _, err := DetailCommand(bad); err == nil {
			t.Errorf("%q 不该通过", bad)
		}
	}
	out := "== service\nuser root\nroot\n== show\nMainPID=812\nId=nginx.service\nLoadState=loaded\nActiveState=active\nSubState=running\nUnitFileState=enabled\nCPUUsageNSec=1532000000\nTasksCurrent=5\nNRestarts=2\nFragmentPath=/lib/systemd/system/nginx.service\nExecMainStatus=0\nResult=success\n" +
		"== log\n2026-12-22T17:41:35+0000 web-1 nginx[812]: started\n== show\nx=1\n"
	d, p, ok := ParseDetail(out)
	if !ok || !p.Root || d.PID != 812 || d.CPUSec != 1.532 || d.Tasks != 5 || d.Restarts != 2 || d.Result != "" || d.Path == "" {
		t.Errorf("详情：%+v", d)
	}
	if d.Logs != "2026-12-22T17:41:35+0000 nginx[812]: started\n== show\nx=1" {
		t.Errorf("日志去掉主机名，里面像分段的行原样保留：%q", d.Logs)
	}
	if _, _, ok := ParseDetail("== service\nuser root\nroot\n== show\nId=nope.service\nLoadState=not-found\nActiveState=inactive\n== log\n"); ok {
		t.Error("没有这个服务")
	}
}

func TestAction(t *testing.T) {
	e := risk.New()
	ops, root := Perms{User: "ops", Sudo: true}, Perms{User: "root", Root: true}
	for _, c := range []struct {
		p      Perms
		s      Service
		action string
		want   string
		level  risk.Level
	}{
		{ops, Service{Unit: "nginx.service", Boot: "on"}, "restart", "sudo -n systemctl restart nginx.service", risk.L1},
		{root, Service{Unit: "nginx.service", Boot: "on"}, "disable", "systemctl disable nginx.service", risk.L1},
		{root, Service{Unit: "ssh.service", Boot: "on"}, "stop", "systemctl stop ssh.service", risk.L2},
		{ops, Service{Unit: "ufw.service", Boot: "on"}, "disable", "sudo -n systemctl disable ufw.service", risk.L2},
		{ops, Service{Unit: "hostower.service", Boot: "on"}, "restart", "sudo -n systemctl restart hostower.service", risk.L2},
		{root, Service{Unit: "docker.service", Boot: "on"}, "stop", "systemctl stop docker.service", risk.L2},
	} {
		cmd, intent, err := ActionCommand(c.p, c.s, c.action)
		if err != nil || cmd != c.want || intent == "" {
			t.Errorf("%s %s：%q %v", c.action, c.s.Unit, cmd, err)
		}
		if v := e.Classify(cmd); v.Level != c.level {
			t.Errorf("%s 应是 %s，得到 %s", cmd, c.level, v.Level)
		}
	}
	for _, c := range []struct {
		p      Perms
		s      Service
		action string
	}{
		{Perms{User: "ops"}, Service{Unit: "nginx.service", Boot: "on"}, "restart"},
		{root, Service{Unit: "x.service", Boot: "masked"}, "start"},
		{root, Service{Unit: "x.service", Boot: "static"}, "enable"},
		{root, Service{Unit: "x.service", Boot: "on"}, "kill"},
		{root, Service{Unit: "x;id.service", Boot: "on"}, "stop"},
	} {
		if cmd, _, err := ActionCommand(c.p, c.s, c.action); err == nil {
			t.Errorf("%s %+v 不该通过：%s", c.action, c.s, cmd)
		}
	}
}

// 会把人关在外面的服务，页面上要说清后果的，判级里停掉它们都得是 L2。
func TestGuard(t *testing.T) {
	e := risk.New()
	for unit, want := range map[string]string{"ssh.service": GuardSSH, "sshd.service": GuardSSH, "dropbear.service": GuardSSH, "ufw.service": GuardFirewall, "fail2ban.service": GuardFirewall,
		"systemd-networkd.service": GuardNetwork, "ifup@eth0.service": GuardNetwork, "wg-quick@wg0.service": GuardTunnel, "tailscaled.service": GuardTunnel, "cloudflared.service": GuardTunnel,
		"docker.service": GuardDocker, "containerd.service": GuardDocker, "hostower.service": GuardPanel, "dbus.service": GuardBase, "systemd-logind.service": GuardBase} {
		if g := Guard(unit, false, ""); g != want {
			t.Errorf("%s 应是 %s，得到 %q", unit, want, g)
		}
		if v := e.Classify("sudo -n systemctl stop " + unit); v.Level != risk.L2 {
			t.Errorf("停掉 %s 应是 L2，得到 %s", unit, v.Level)
		}
	}
	if Guard("nginx.service", false, "") != "" || Guard("nginx.service", true, "") != GuardProxy || Guard("panel.service", true, "panel.service") != GuardPanel || Guard("panel.service", false, "panel.service") != "" {
		t.Error("反向代理和换了名字的面板服务只在面板所在的主机上标")
	}
}

func TestSelfUnit(t *testing.T) {
	for in, want := range map[string]string{
		"0::/system.slice/hostower.service\n":                      "hostower.service",
		"12:pids:/system.slice/panel.service\n1:name=systemd:/x\n": "panel.service",
		"0::/user.slice/user-0.slice/session-3.scope\n":            "",
		"0::/\n": "",
		"0::/user.slice/user-1000.slice/user@1000.service/app.slice/x.scope\n": "",
	} {
		if got := SelfUnit(in); got != want {
			t.Errorf("%q：得到 %q，应是 %q", in, got, want)
		}
	}
}

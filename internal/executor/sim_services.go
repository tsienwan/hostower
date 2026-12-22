package executor

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// 模拟主机上的 systemd 服务（主机页的“服务”，见 internal/hostsvc）：有在跑的、停着的、启动失败的，操作之后状态会变。

type simService struct {
	unit, desc string
	boot       string // UnitFileState
	state, sub string
	memMB      float64
	trigger    string
	since      time.Time
}

func (sh *simHost) serviceList(docker bool, start time.Time) []*simService {
	if sh.services != nil {
		return sh.services
	}
	run := func(unit, desc, boot string, mem float64) *simService {
		return &simService{unit: unit + ".service", desc: desc, boot: boot, state: "active", sub: "running", memMB: mem, since: start}
	}
	off := func(unit, desc, boot string) *simService {
		return &simService{unit: unit + ".service", desc: desc, boot: boot, state: "inactive", sub: "dead"}
	}
	l := []*simService{
		run("cron", "Regular background program processing daemon", "enabled", 2.1),
		run("dbus", "D-Bus System Message Bus", "static", 4.3),
		run("nginx", "A high performance web server and a reverse proxy server", "enabled", 18.4+40*sh.seed),
		run("ssh", "OpenBSD Secure Shell server", "enabled", 6.2),
		run("systemd-journald", "Journal Service", "static", 38.5),
		run("systemd-logind", "User Login Management", "static", 7.9),
		run("systemd-networkd", "Network Configuration", "enabled", 5.6),
		run("systemd-resolved", "Network Name Resolution", "enabled", 11.2),
		run("unattended-upgrades", "Unattended Upgrades Shutdown", "enabled", 21.7),
		off("apt-daily", "Daily apt download activities", "static"),
		off("fstrim", "Discard unused blocks on filesystems from /etc/fstab", "static"),
		off("logrotate", "Rotate log files", "static"),
		off("rsync", "fast remote file copy program daemon", "disabled"),
		{unit: "ufw.service", desc: "Uncomplicated firewall", boot: "enabled", state: "active", sub: "exited", since: start},
		{unit: "systemd-sysctl.service", desc: "Apply Kernel Variables", boot: "static", state: "active", sub: "exited", since: start},
	}
	if docker {
		d := run("docker", "Docker Application Container Engine", "enabled", 96.4)
		d.trigger = "docker.socket"
		l = append(l, d, run("containerd", "containerd container runtime", "enabled", 41.8))
	}
	if sh.seed > 0.3 {
		l = append(l, &simService{unit: "report-sync.service", desc: "Nightly report sync", boot: "enabled", state: "failed", sub: "failed", since: time.Now().Add(-5 * time.Hour)})
	}
	if sh.seed > 0.75 {
		l = append(l, &simService{unit: "queue-worker.service", desc: "Background queue worker", boot: "enabled", state: "activating", sub: "auto-restart", since: time.Now().Add(-90 * time.Second)})
	}
	sh.services = l
	return l
}

func (v *simService) show() []string {
	mem := "[not set]"
	if v.state == "active" && v.sub == "running" {
		mem = fmt.Sprint(int64(v.memMB * 1024 * 1024))
	}
	at := ""
	if !v.since.IsZero() {
		at = v.since.UTC().Format("Mon 2006-01-02 15:04:05 MST")
	}
	pid, status, result, restarts := "0", "0", "success", "0"
	if mem != "[not set]" {
		pid = fmt.Sprint(600 + len(v.unit)*37)
	}
	if v.state == "failed" || v.sub == "auto-restart" {
		status, result = "1", "exit-code"
	}
	if v.sub == "auto-restart" {
		restarts = "214"
	}
	return []string{"MemoryCurrent=" + mem, "MainPID=" + pid, "CPUUsageNSec=" + fmt.Sprint(int64(v.memMB*7.3e9)), "TasksCurrent=" + fmt.Sprint(1+int(v.memMB)/6), "NRestarts=" + restarts,
		"ExecMainStatus=" + status, "Result=" + result, "Id=" + v.unit, "Description=" + v.desc, "LoadState=loaded", "ActiveState=" + v.state, "SubState=" + v.sub,
		"UnitFileState=" + v.boot, "FragmentPath=/lib/systemd/system/" + v.unit, "TriggeredBy=" + v.trigger, "ActiveEnterTimestamp=" + at, "InactiveEnterTimestamp=" + at, ""}
}

func (v *simService) log() []string {
	now := time.Now().UTC()
	line := func(ago time.Duration, text string) string {
		return now.Add(-ago).Format("2006-01-02T15:04:05-0700") + " sim " + text
	}
	name := strings.TrimSuffix(v.unit, ".service")
	switch {
	case v.state == "failed" || v.sub == "auto-restart":
		return []string{
			line(5*time.Hour+3*time.Second, "systemd[1]: Started "+v.unit+" - "+v.desc+"."),
			line(5*time.Hour+2*time.Second, name+"[4711]: loading config from /etc/"+name+"/config.yaml"),
			line(5*time.Hour+time.Second, name+"[4711]: error: dial tcp 192.0.2.10:5432: connect: connection refused"),
			line(5*time.Hour, "systemd[1]: "+v.unit+": Main process exited, code=exited, status=1/FAILURE"),
			line(5*time.Hour, "systemd[1]: "+v.unit+": Failed with result 'exit-code'."),
		}
	case v.since.IsZero():
		return []string{line(8*24*time.Hour, "systemd[1]: "+v.unit+": Deactivated successfully.")}
	}
	return []string{
		line(time.Since(v.since), "systemd[1]: Starting "+v.unit+" - "+v.desc+"..."),
		line(time.Since(v.since), "systemd[1]: Started "+v.unit+" - "+v.desc+"."),
		line(3*time.Hour, name+"[812]: reload complete"),
	}
}

var (
	simSvcShowRe = regexp.MustCompile(` -p TriggeredBy '?([^' ]+\.service)'?; `)
	simSvcActRe  = regexp.MustCompile(`^(?:-n )?systemctl (start|stop|restart|enable|disable) '?([^' ]+\.service)'?$`)
)

func (sh *simHost) simServicesCommand(docker bool, start time.Time, cmd string) ([]string, int, bool) {
	perms := []string{"user root", "root"}
	find := func(unit string) *simService {
		for _, v := range sh.serviceList(docker, start) {
			if v.unit == unit {
				return v
			}
		}
		return nil
	}
	switch {
	case strings.HasPrefix(cmd, "echo '== services'; "):
		out := append([]string{"== services"}, perms...)
		if strings.HasPrefix(sh.os, "Alpine") {
			return append(out, "init init", "openrc", "== end"), 0, true
		}
		out = append(out, "== show")
		for _, v := range sh.serviceList(docker, start) {
			out = append(out, v.show()...)
		}
		out = append(out, "== files", "sshd.service alias -", "getty@.service enabled enabled", "debug-shell.service disabled disabled", "== end")
		return []string{strings.Join(out, "\n")}, 0, true // 拼成一条：开发模式下逐行输出有停顿，几百行要等很久
	case strings.HasPrefix(cmd, "echo '== service'; "):
		out := append(append([]string{"== service"}, perms...), "== show")
		m := simSvcShowRe.FindStringSubmatch(cmd)
		if m == nil {
			return nil, 1, true
		}
		v := find(m[1])
		if v == nil {
			return append(out, "Id="+m[1], "LoadState=not-found", "ActiveState=inactive", "== log"), 0, true
		}
		return []string{strings.Join(append(append(append(out, v.show()...), "== log"), v.log()...), "\n")}, 0, true
	}
	m := simSvcActRe.FindStringSubmatch(cmd)
	if m == nil {
		return nil, 0, false
	}
	v := find(m[2])
	if v == nil {
		return []string{"Failed to " + m[1] + " " + m[2] + ": Unit " + m[2] + " not found."}, 5, true
	}
	switch m[1] {
	case "enable":
		v.boot = "enabled"
		return []string{"Created symlink /etc/systemd/system/multi-user.target.wants/" + v.unit + " → /lib/systemd/system/" + v.unit + "."}, 0, true
	case "disable":
		v.boot = "disabled"
		return []string{"Removed \"/etc/systemd/system/multi-user.target.wants/" + v.unit + "\"."}, 0, true
	case "stop":
		v.state, v.sub, v.since = "inactive", "dead", time.Now()
	default:
		v.state, v.sub, v.since = "active", "running", time.Now()
		if v.memMB == 0 {
			v.memMB = 9.5
		}
	}
	return nil, 0, true
}

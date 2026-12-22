// Package hostsvc 是主机页上的“服务”：列出 systemd 服务、看一个服务的占用和最近的日志，以及启动、停止、重启、开机启动开关。
//
// 查看是固定的只读命令（ListCommand、DetailCommand，都是 L0，走只读查询）；操作按检查结果拼出一条 systemctl 命令，
// 作为普通请求提交，判级、审批、审计照常。停掉 SSH、防火墙、面板自己这类服务会把人关在外面，
// 等级由规则引擎定（L2），这里只认出它们是哪一类（Guard），让页面把后果说清楚。
package hostsvc

import (
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/snippet"
)

// permsCommand 报告登录账号能不能以 root 运行命令。
const permsCommand = `printf 'user '; id -un; if [ "$(id -u)" = 0 ]; then echo root; elif sudo -n true 2>/dev/null; then echo sudo; fi; `

// 时间按 UTC 打印：systemctl 的时区缩写（CST 之类）认不准是哪个时区。
const showCommand = `TZ=UTC systemctl show --no-pager -p Id -p Description -p LoadState -p ActiveState -p SubState -p UnitFileState -p Result ` +
	`-p MemoryCurrent -p CPUUsageNSec -p TasksCurrent -p MainPID -p NRestarts -p ExecMainStatus -p ActiveEnterTimestamp -p InactiveEnterTimestamp -p FragmentPath -p TriggeredBy `

// ListCommand 列出服务：已经加载的逐个给出状态，没加载的（停着、也没开机启动的）从单元文件里补上名字。
const ListCommand = `echo '== services'; ` + permsCommand +
	`if [ -d /run/systemd/system ]; then echo '== show'; ` + showCommand + `'*.service'; ` +
	`echo '== files'; systemctl list-unit-files --type=service --no-legend --no-pager --full; ` +
	`else echo "init $(cat /proc/1/comm 2>/dev/null)"; if command -v rc-service >/dev/null 2>&1; then echo openrc; fi; fi; echo '== end'`

// logLines 是看日志时最多取多少行。
const logLines = "200"

// DetailCommand 看一个服务：状态、占用和最近的日志。日志先试免密 sudo：普通账号通常只看得到自己的。
func DetailCommand(unit string) (string, error) {
	if !ValidUnit(unit) {
		return "", errors.New("服务名不合法")
	}
	u := snippet.Quote(unit)
	log := "journalctl -u " + u + " -n " + logLines + " --no-pager -q -o short-iso"
	return `echo '== service'; ` + permsCommand + `echo '== show'; ` + showCommand + u + `; ` +
		`echo '== log'; { sudo -n ` + log + ` 2>/dev/null || ` + log + ` 2>/dev/null; }`, nil
}

// unitRe 是服务名：systemd 允许的字符，加上 .service 后缀。模板（getty@.service）不是能操作的服务，另外排除。
var unitRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9:_.\\@-]{0,240}\.service$`)

// ValidUnit 报告一个名字是不是能操作的服务名。
func ValidUnit(u string) bool { return unitRe.MatchString(u) && !strings.HasSuffix(u, "@.service") }

// 服务的状态。
const (
	StateFailed     = "failed"     // 启动失败、异常退出
	StateRestarting = "restarting" // 异常退出后 systemd 在反复重试
	StateRunning    = "running"
	StateStarting   = "starting"
	StateStopping   = "stopping"
	StateExited     = "exited" // 跑完就算完成的服务，正常结束了
	StateStopped    = "stopped"
)

// Service 是一个服务。
type Service struct {
	Unit        string `json:"unit"`
	Description string `json:"description,omitempty"`
	State       string `json:"state"`
	// Boot 是开机启动：on | off | static（没有这一项，由别的服务、定时器或套接字带起）| masked（被屏蔽，启动不了）。
	Boot string `json:"boot"`
	// By 是带起它的套接字或定时器（例如 ssh.socket）。
	By string `json:"by,omitempty"`
	// Guard 是停掉它会有什么后果的分类（见 Guard）；空表示没有特别的。
	Guard  string `json:"guard,omitempty"`
	Memory int64  `json:"memory,omitempty"` // 字节
	// Since 是进入现在这个状态的时间（Unix 秒）。
	Since int64 `json:"since,omitempty"`
}

// Detail 是一个服务的详情。
type Detail struct {
	Service
	PID      int     `json:"pid,omitempty"`
	CPUSec   float64 `json:"cpuSec,omitempty"` // 累计占用的 CPU 时间
	Tasks    int     `json:"tasks,omitempty"`
	Restarts int     `json:"restarts,omitempty"` // 异常退出后自动重启过几次
	// ExitCode 只在失败时有意义；Result 是 systemd 给的失败原因（exit-code、timeout、oom-kill……）。
	ExitCode int    `json:"exitCode,omitempty"`
	Result   string `json:"result,omitempty"`
	Path     string `json:"path,omitempty"` // 单元文件
	Logs     string `json:"logs"`
}

// Perms 是登录账号的权限。
type Perms struct {
	User string `json:"user"`
	Root bool   `json:"root"`
	Sudo bool   `json:"sudo"`
}

// List 是 ListCommand 的结果。
type List struct {
	Perms
	// Systemd 为假时列不出服务；Init 是这台主机实际用的启动程序（openrc、sh……）。
	Systemd  bool      `json:"systemd"`
	Init     string    `json:"init,omitempty"`
	Services []Service `json:"services"`
}

// CanRun 报告能不能以 root 运行 systemctl。
func (p Perms) CanRun() bool { return p.Root || p.Sudo }

func parsePerms(lines []string) Perms {
	var p Perms
	for _, l := range lines {
		switch k, v, _ := strings.Cut(strings.TrimSpace(l), " "); k {
		case "user":
			p.User = v
		case "root":
			p.Root = true
		case "sudo":
			p.Sudo = true
		}
	}
	return p
}

// sections 按“== 名字”把输出切成段。log 段里的内容原样保留（日志里也可能有这样的行）。
func sections(out string) map[string][]string {
	sec := map[string][]string{}
	cur := ""
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if cur != "log" && strings.HasPrefix(l, "== ") {
			cur = l[3:]
			sec[cur] = []string{}
			continue
		}
		if cur != "" {
			sec[cur] = append(sec[cur], l)
		}
	}
	return sec
}

// ParseList 解析 ListCommand 的输出。
func ParseList(out string) List {
	sec := sections(out)
	r := List{Perms: parsePerms(sec["services"]), Services: []Service{}}
	show, ok := sec["show"]
	if r.Systemd = ok; !ok {
		for _, l := range sec["services"] {
			if v, ok := strings.CutPrefix(l, "init "); ok && regexp.MustCompile(`^[\w.-]{1,32}$`).MatchString(v) {
				r.Init = v
			}
			if l == "openrc" {
				r.Init = "OpenRC"
			}
		}
		return r
	}
	seen := map[string]bool{}
	for _, p := range blocks(show) {
		d, ok := parseUnit(p)
		seen[p["Id"]] = true
		if ok {
			r.Services = append(r.Services, d.Service)
		}
	}
	for _, l := range sec["files"] {
		f := strings.Fields(l)
		if len(f) < 2 || seen[f[0]] || !ValidUnit(f[0]) || f[1] == "alias" || f[1] == "masked" || f[1] == "masked-runtime" {
			continue // 别名和屏蔽掉的没有加载时不列：前者会和原名重复，后者既没在跑也启动不了
		}
		seen[f[0]] = true
		r.Services = append(r.Services, Service{Unit: f[0], State: StateStopped, Boot: boot(f[1])})
	}
	sort.SliceStable(r.Services, func(i, j int) bool {
		a, b := r.Services[i], r.Services[j]
		if x, y := rank(a), rank(b); x != y {
			return x < y
		}
		return strings.ToLower(a.Unit) < strings.ToLower(b.Unit)
	})
	return r
}

// rank 决定默认的先后：出问题的最前，然后是在跑的，停着的、系统带起的排后面。
func rank(s Service) int {
	n := map[string]int{StateFailed: 0, StateRestarting: 0, StateStarting: 1, StateStopping: 1, StateRunning: 2, StateStopped: 4, StateExited: 5}[s.State]
	if s.State == StateStopped && s.Boot != "on" && s.Boot != "off" {
		n = 6
	}
	return n
}

var logHostRe = regexp.MustCompile(`^(\d{4}-\d\d-\d\dT\S+) \S+ `)

// ParseDetail 解析 DetailCommand 的输出。ok 为假表示主机上没有这个服务。
func ParseDetail(out string) (d Detail, p Perms, ok bool) {
	sec := sections(out)
	p = parsePerms(sec["service"])
	for _, b := range blocks(sec["show"]) {
		d, ok = parseUnit(b)
		break
	}
	for i, l := range sec["log"] {
		sec["log"][i] = logHostRe.ReplaceAllString(l, "$1 ") // 每行都带同一个主机名，去掉
	}
	d.Logs = strings.TrimSpace(strings.Join(sec["log"], "\n"))
	if d.Logs == "-- No entries --" {
		d.Logs = ""
	}
	return d, p, ok
}

// blocks 把 systemctl show 的输出（每个单元一段，空行隔开）变成一组键值。
func blocks(lines []string) []map[string]string {
	var out []map[string]string
	var cur map[string]string
	for _, l := range lines {
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			cur = nil
			continue
		}
		if cur == nil {
			cur = map[string]string{}
			out = append(out, cur)
		}
		cur[k] = v
	}
	return out
}

func boot(state string) string {
	switch state {
	case "enabled", "enabled-runtime", "linked", "linked-runtime":
		return "on"
	case "disabled":
		return "off"
	case "masked", "masked-runtime":
		return "masked"
	}
	return "static"
}

func count(v string) int64 {
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 { // “[not set]”，或者旧版本用最大的无符号数表示没有
		return 0
	}
	return n
}

func parseUnit(p map[string]string) (Detail, bool) {
	var d Detail
	if !ValidUnit(p["Id"]) || p["LoadState"] == "not-found" {
		return d, false
	}
	d.Unit, d.Description = p["Id"], p["Description"]
	if d.Description == d.Unit {
		d.Description = ""
	}
	switch p["ActiveState"] {
	case "failed":
		d.State = StateFailed
	case "activating":
		d.State = StateStarting
		if p["SubState"] == "auto-restart" {
			d.State = StateRestarting
		}
	case "deactivating":
		d.State = StateStopping
	case "active", "reloading":
		d.State = StateRunning
		if p["SubState"] == "exited" {
			d.State = StateExited
		}
	default:
		d.State = StateStopped
	}
	d.Boot = boot(p["UnitFileState"])
	if p["LoadState"] == "masked" {
		d.Boot = "masked"
	}
	if by := strings.Fields(p["TriggeredBy"]); len(by) > 0 {
		d.By = by[0]
	}
	d.Memory = count(p["MemoryCurrent"])
	at := p["ActiveEnterTimestamp"]
	if d.State == StateFailed || d.State == StateStopped {
		at = p["InactiveEnterTimestamp"]
	}
	if t, err := time.Parse("Mon 2006-01-02 15:04:05 MST", at); err == nil {
		d.Since = t.Unix()
	}
	d.PID, d.Tasks, d.Restarts = int(count(p["MainPID"])), int(count(p["TasksCurrent"])), int(count(p["NRestarts"]))
	d.CPUSec = float64(count(p["CPUUsageNSec"])/1e6) / 1000
	if d.State == StateFailed || d.State == StateRestarting {
		d.Result, d.ExitCode = p["Result"], int(count(p["ExecMainStatus"]))
	}
	d.Path = p["FragmentPath"]
	return d, true
}

// 停掉一个服务的后果，按类分。
const (
	GuardPanel    = "panel"    // 面板自己
	GuardSSH      = "ssh"      // 远程登录
	GuardNetwork  = "network"  // 网卡、域名解析
	GuardTunnel   = "tunnel"   // 内网和隧道
	GuardFirewall = "firewall" // 防火墙和封禁
	GuardDocker   = "docker"   // 容器引擎：停掉后容器全停
	GuardBase     = "base"     // 登录会话、系统总线
	GuardProxy    = "proxy"    // 面板前面可能的反向代理（只在面板所在的主机上标）
)

var guards = []struct {
	kind string
	re   *regexp.Regexp
}{
	{GuardPanel, regexp.MustCompile(`^hostower\.service$`)},
	{GuardSSH, regexp.MustCompile(`^(ssh|sshd|dropbear)\.service$`)},
	{GuardNetwork, regexp.MustCompile(`^(networking|network|NetworkManager|systemd-networkd|systemd-resolved|dhcpcd|wpa_supplicant|ifup@.+)\.service$`)},
	{GuardTunnel, regexp.MustCompile(`^(tailscaled|wg-quick@.+|cloudflared|zerotier-one)\.service$`)},
	{GuardFirewall, regexp.MustCompile(`^(firewalld|ufw|nftables|iptables|netfilter-persistent|fail2ban)\.service$`)},
	{GuardDocker, regexp.MustCompile(`^(docker|containerd|podman)\.service$`)},
	{GuardBase, regexp.MustCompile(`^(dbus|dbus-broker|systemd-logind)\.service$`)},
}

var proxyRe = regexp.MustCompile(`^(nginx|caddy|apache2|httpd|haproxy|traefik)\.service$`)

// Guard 认出停掉哪些服务会有特别的后果。local 表示这是面板所在的主机，self 是面板自己的服务名（不是用 systemd 运行的就为空）。
func Guard(unit string, local bool, self string) string {
	if local && self != "" && unit == self {
		return GuardPanel
	}
	for _, g := range guards {
		if g.re.MatchString(unit) {
			return g.kind
		}
	}
	if local && proxyRe.MatchString(unit) {
		return GuardProxy
	}
	return ""
}

var selfRe = regexp.MustCompile(`(?m)^[0-9]+:[^:]*:/(?:[^\n]*/)?([A-Za-z0-9:_.\\@-]+\.service)(?:/[^\n]*)?$`)

// SelfUnit 从 /proc/self/cgroup 里认出一个进程属于哪个 systemd 服务。
func SelfUnit(cgroup string) string {
	if m := selfRe.FindStringSubmatch(cgroup); m != nil && ValidUnit(m[1]) && !strings.HasPrefix(m[1], "user@") {
		return m[1]
	}
	return ""
}

// ActionCommand 按检查结果拼出一条操作命令，intent 是给人看的说明。
func ActionCommand(p Perms, s Service, action string) (cmd, intent string, err error) {
	if !ValidUnit(s.Unit) {
		return "", "", errors.New("服务名不合法")
	}
	name := strings.TrimSuffix(s.Unit, ".service")
	switch action {
	case "start", "stop", "restart":
		if s.Boot == "masked" && action != "stop" {
			return "", "", errors.New("这个服务被屏蔽了（systemctl mask），要先在主机上解除屏蔽才能启动")
		}
		intent = map[string]string{"start": "启动", "stop": "停止", "restart": "重启"}[action] + "服务 " + name
	case "enable", "disable":
		if s.Boot != "on" && s.Boot != "off" {
			return "", "", errors.New("这个服务没有开机启动这一项：它由别的服务、定时器或套接字带起")
		}
		intent = "让服务 " + name + " 开机启动"
		if action == "disable" {
			intent = "让服务 " + name + " 不再开机启动"
		}
	default:
		return "", "", errors.New("未知的操作")
	}
	if !p.CanRun() {
		return "", "", errors.New("登录账号不是 root，也不能免密 sudo")
	}
	cmd = "systemctl " + action + " " + snippet.Quote(s.Unit)
	if !p.Root {
		cmd = "sudo -n " + cmd
	}
	return cmd, intent, nil
}

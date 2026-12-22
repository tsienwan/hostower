// Package seccheck 是主机页的“安全体检”：把散在“网络”“系统维护”“登录记录”里的检测结果合起来，逐项给出结论。
//
// 全部只读：复用 netcfg.DetectCommand、netcfg.LoginsCommand、hostmaint.StatusCommand，另加一段 Command
// 查没有密码的账号和正在运行的内核。这里只下结论，不改任何东西；要处理时页面链接到能处理它的地方。
// 查不到的如实说“没查到”，不当成没问题。
package seccheck

import (
	"net/netip"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/hostmaint"
	"github.com/tsienwan/hostower/internal/netcfg"
)

// Command 查别处没查的几件事：能登录的账号的密码状态（只看状态，不读密码）、SSH 收不收空密码、dnf 的软件源信息什么时候更新的、
// 在运行的内核和装好的内核。
const Command = `echo '== accounts'; getent passwd | head -n 500 | while IFS=: read -r u p i g c h s; do case "$s" in */nologin|*/false|*/sync|*/shutdown|*/halt) ;; ` +
	`*) if [ -z "$p" ]; then echo "$u EMPTY"; else echo "$u $(passwd -S -- "$u" 2>/dev/null || sudo -n passwd -S -- "$u" 2>/dev/null)"; fi;; esac; done; ` +
	`echo '== sshd'; { sudo -n sshd -T 2>/dev/null || sshd -T 2>/dev/null; } | grep -i '^permitemptypasswords '; ` +
	`echo '== dnf'; for f in /var/cache/dnf/*/repodata/repomd.xml; do if [ -f "$f" ]; then stat -c %Y "$f"; fi; done; ` +
	`echo '== kernel'; uname -r; ls -1t /boot/vmlinuz-* 2>/dev/null`

// Level 是一项的结论。
type Level string

const (
	Crit    Level = "crit"    // 要紧
	Warn    Level = "warn"    // 建议处理
	Unknown Level = "unknown" // 没查到
	OK      Level = "ok"      // 没问题
)

var order = map[Level]int{Crit: 0, Warn: 1, Unknown: 2, OK: 3}

// Item 是一项检查。Key 是查的哪一项，Why 是结论的代号：页面按这两个显示文字，Args 是文字里要填的内容。
type Item struct {
	Key   string            `json:"key"`
	Level Level             `json:"level"`
	Why   string            `json:"why"`
	Args  map[string]string `json:"args,omitempty"`
	// Fix 是能解决这一项的命令，只有别的页面处理不了的几项才有：页面把它带到“执行”页，由人看过再提交。
	Fix string `json:"fix,omitempty"`
}

// Report 是一台主机的体检结果，要紧的在前。
type Report struct {
	Items []Item `json:"items"`
	At    int64  `json:"at"` // 什么时候查的（Unix 秒）
}

// Crit 是要紧的那几项。
func (r Report) Crit() []Item {
	out := []Item{}
	for _, i := range r.Items {
		if i.Level == Crit {
			out = append(out, i)
		}
	}
	return out
}

// Input 是各段检测的结果。
type Input struct {
	Net    netcfg.Status
	Logins netcfg.Logins
	Maint  hostmaint.Status
	Extra  string // Command 的输出
}

// services 是不该对公网开的常见服务：它们多半没有登录保护，或者专门有人扫着猜密码。
var services = map[int]string{
	23: "Telnet", 445: "Samba", 1433: "SQL Server", 2049: "NFS", 2375: "Docker API", 2379: "etcd", 3306: "MySQL", 5432: "PostgreSQL",
	5900: "VNC", 5984: "CouchDB", 6379: "Redis", 9042: "Cassandra", 9200: "Elasticsearch", 11211: "Memcached", 27017: "MongoDB",
}

// fwdServices 是 firewalld 里用名字放行的服务。
var fwdServices = map[string]int{
	"telnet": 23, "samba": 445, "mssql": 1433, "nfs": 2049, "etcd-client": 2379, "mysql": 3306, "postgresql": 5432, "vnc-server": 5900,
	"redis": 6379, "elasticsearch": 9200, "memcache": 11211, "mongodb": 27017, "ssh": 22, "http": 80, "https": 443,
}

// Build 汇总出结论。
func Build(in Input, now time.Time) Report {
	x := parseExtra(in.Extra)
	r := Report{Items: []Item{}, At: now.Unix()}
	add := func(key string, l Level, why string, args map[string]string) {
		it := Item{Key: key, Level: l, Why: why, Args: args}
		if l == Crit || l == Warn {
			it.Fix = fix(key, in, x.empty)
		}
		r.Items = append(r.Items, it)
	}
	st, ssh := in.Net, in.Logins.SSH
	password := ssh != nil && (ssh.Password || ssh.Interactive)
	guarded := st.Fail2ban.Active && (st.Fail2ban.Unknown || slices.ContainsFunc(st.Fail2ban.Jails, func(j netcfg.Jail) bool { return strings.HasPrefix(j.Name, "sshd") }))
	public := exposed(in)
	// 猜密码这件事有多急：对公网开着、又没有 Fail2ban 挡着，才算要紧。
	guess := Warn
	if public && !guarded {
		guess = Crit
	}

	switch {
	case ssh == nil:
		add("ssh-password", Unknown, "unreadable", nil)
	case !password:
		add("ssh-password", OK, "key-only", nil)
	case guarded:
		add("ssh-password", Warn, "guarded", nil)
	case public:
		add("ssh-password", Crit, "open", map[string]string{"n": strconv.Itoa(in.Logins.Failed)})
	default:
		add("ssh-password", Warn, "private", nil)
	}

	switch {
	case ssh == nil:
		add("root-login", Unknown, "unreadable", nil)
	case ssh.RootLogin == "yes" && password:
		add("root-login", guess, "password", nil)
	case ssh.RootLogin == "no":
		add("root-login", OK, "no", nil)
	default:
		add("root-login", OK, "key-only", nil)
	}

	// 密码：没有密码的账号，SSH 又收空密码时谁都能进来。
	switch {
	case len(x.empty) > 0 && x.permitEmpty && password:
		add("empty-password", Crit, "ssh", map[string]string{"users": strings.Join(x.empty, ", "), "user": x.empty[0]})
	case len(x.empty) > 0:
		add("empty-password", Warn, "local", map[string]string{"users": strings.Join(x.empty, ", "), "user": x.empty[0]})
	case !x.accountsRead:
		add("empty-password", Unknown, "unreadable", nil)
	default:
		add("empty-password", OK, "none", nil)
	}

	fw := st.Firewall
	switch {
	case fw.Tool == "conflict":
		add("firewall", Warn, "conflict", nil)
	case fw.Tool != "":
		add("firewall", OK, "on", map[string]string{"tool": fw.Tool})
	case fw.Unknown:
		add("firewall", Unknown, "unreadable", nil)
	default:
		add("firewall", Warn, "off", nil)
	}

	switch f := st.Fail2ban; {
	case guarded:
		add("fail2ban", OK, "active", nil)
	case ssh != nil && !password:
		add("fail2ban", OK, "not-needed", nil)
	case f.Active:
		add("fail2ban", Warn, "no-sshd", nil)
	case f.Installed:
		add("fail2ban", Warn, "stopped", nil)
	default:
		add("fail2ban", Warn, "none", nil)
	}

	checkPorts(st, public, add)
	checkDocker(st, in.Maint, public, add)

	m := in.Maint
	n := map[string]string{"n": strconv.Itoa(len(m.Upgrades)), "security": strconv.Itoa(m.Security)}
	lists := max(m.Lists, x.dnfLists)
	switch stale := int(now.Sub(time.Unix(lists, 0)).Hours() / 24); {
	case m.PM == "":
		add("updates", Unknown, "pm", nil)
	case m.PM == "dnf" && lists == 0:
		add("updates", Unknown, "no-lists", nil)
	case m.Security > 0:
		add("updates", Warn, "security", n)
	case m.PM == "dnf" && len(m.Upgrades) > 0:
		add("updates", Warn, "unsorted", n)
	case lists > 0 && stale >= 14:
		add("updates", Warn, "stale", map[string]string{"days": strconv.Itoa(stale)})
	case len(m.Upgrades) > 0:
		add("updates", OK, "normal", n)
	default:
		add("updates", OK, "none", nil)
	}

	switch {
	case m.Reboot:
		add("reboot", Warn, "required", nil)
	case x.newerKernel != "":
		add("reboot", Warn, "kernel", map[string]string{"running": x.kernel, "installed": x.newerKernel})
	case m.PM == "apt" || x.kernelKnown:
		add("reboot", OK, "no", nil)
	default:
		add("reboot", Unknown, "unreadable", nil)
	}

	sort.SliceStable(r.Items, func(i, j int) bool { return order[r.Items[i].Level] < order[r.Items[j].Level] })
	return r
}

var userRe = regexp.MustCompile(`^[a-z_][a-z0-9_.-]{0,31}$`)

// fix 拼出解决一项的命令。SSH 的设置写成单独的小文件：sshd 以先读到的为准，00- 开头的排在发行版和云厂商自带的前面；
// 写完先检查配置，通过才重载（不断开已有的连接），最后打印实际生效的值。面板连主机只用密钥或证书，关掉密码登录不影响它。
func fix(key string, in Input, empty []string) string {
	S := "sudo -n "
	if in.Net.Root {
		S = ""
	}
	unit := "sshd"
	if in.Net.Family == "debian" {
		unit = "ssh"
	}
	ssh := func(file, conf, show string) string {
		return "printf '" + conf + "' | " + S + "tee /etc/ssh/sshd_config.d/" + file + " >/dev/null && " + S + "sshd -t && " + S + "systemctl reload " + unit + " && " + S + "sshd -T | grep -iE '" + show + "'"
	}
	switch key {
	case "ssh-password":
		return ssh("00-hostower.conf", `PasswordAuthentication no\nKbdInteractiveAuthentication no\n`, "^(passwordauthentication|kbdinteractiveauthentication) ")
	case "root-login":
		return ssh("00-hostower-root.conf", `PermitRootLogin prohibit-password\n`, "^permitrootlogin ")
	case "empty-password":
		var cmds []string
		for _, u := range empty {
			if userRe.MatchString(u) {
				cmds = append(cmds, S+"passwd -l "+u)
			}
		}
		return strings.Join(cmds, " && ")
	}
	return ""
}

// exposed 判断这台主机公网上连不连得到：网卡上有公网地址，或者 SSH 日志里有从公网来的失败记录（NAT 后面的云主机看不到自己的公网地址）。
func exposed(in Input) bool {
	if len(in.Net.PublicAddrs) > 0 {
		return true
	}
	return slices.ContainsFunc(in.Logins.FailedTop, func(f netcfg.FailedFrom) bool {
		a, err := netip.ParseAddr(f.IP)
		return err == nil && !internal(a)
	})
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10") // hygiene:allow：运营商级 NAT 的固定网段

// internal 报告一个地址是不是只在内网、隧道或本机上可达。
func internal(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || cgnat.Contains(a)
}

// checkPorts 看主机上的程序有哪些 TCP 端口对外开着（防火墙没放行的不算）。Docker 发布的端口归 checkDocker。
func checkPorts(st netcfg.Status, public bool, add func(string, Level, string, map[string]string)) {
	if len(st.Bound) == 0 {
		add("ports", Unknown, "unreadable", nil)
		return
	}
	docker := map[int]bool{}
	for _, d := range st.Docker {
		docker[d.Port] = d.Proto == "tcp" || docker[d.Port]
	}
	seen := map[int]bool{}
	var open []int
	var risky []string
	for _, l := range st.Bound {
		host := l.Addr
		if i := strings.LastIndex(host, ":"); i >= 0 {
			host = strings.Trim(host[:i], "[]")
		}
		host, _, _ = strings.Cut(host, "%")
		if a, err := netip.ParseAddr(host); err == nil && internal(a) || host == "localhost" || seen[l.Port] || docker[l.Port] || !allowed(st, l.Port, "tcp") {
			continue
		}
		seen[l.Port] = true
		open = append(open, l.Port)
	}
	sort.Ints(open)
	names := make([]string, 0, len(open))
	for _, p := range open {
		names = append(names, strconv.Itoa(p))
		if s := services[p]; s != "" {
			risky = append(risky, strconv.Itoa(p)+" ("+s+")")
		}
	}
	args := map[string]string{"ports": strings.Join(names, ", ")}
	switch {
	case len(risky) > 0:
		args["risky"] = strings.Join(risky, ", ")
		add("ports", serviceLevel(st, public), "service", args)
	case len(open) == 0:
		add("ports", OK, "none", nil)
	default:
		add("ports", OK, "open", args)
	}
}

// serviceLevel：数据库这类端口对公网开着是要紧的；主机不在公网上，或者读不到防火墙规则、没法断定时是建议处理。
func serviceLevel(st netcfg.Status, public bool) Level {
	if public && !st.Firewall.Unknown {
		return Crit
	}
	return Warn
}

// checkDocker 看 Docker 直接发布到所有地址的端口：它们不经过 ufw 和 firewalld，规则里没放行也连得上。没装 Docker 就没有这一项。
func checkDocker(st netcfg.Status, m hostmaint.Status, public bool, add func(string, Level, string, map[string]string)) {
	if !m.Docker {
		return
	}
	if len(st.Docker) == 0 && !m.Root && !m.InGroup {
		add("docker", Unknown, "unreadable", nil)
		return
	}
	var risky, bypass, open []string
	seen := map[string]bool{}
	for _, d := range st.Docker {
		p := strconv.Itoa(d.Port)
		if d.Proto != "tcp" {
			p += "/" + d.Proto
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		open = append(open, p)
		if s := services[d.Inner]; s != "" && d.Proto == "tcp" {
			risky = append(risky, p+" ("+s+")")
		} else if !allowed(st, d.Port, d.Proto) {
			bypass = append(bypass, p)
		}
	}
	switch {
	case len(risky) > 0:
		l := Warn // 读不到防火墙规则也一样：Docker 的端口本来就不经过它
		if public {
			l = Crit
		}
		add("docker", l, "service", map[string]string{"risky": strings.Join(risky, ", ")})
	case len(bypass) > 0:
		add("docker", Warn, "bypass", map[string]string{"ports": strings.Join(bypass, ", ")})
	case len(open) > 0:
		add("docker", OK, "open", map[string]string{"ports": strings.Join(open, ", ")})
	default:
		add("docker", OK, "none", nil)
	}
}

// allowed 报告防火墙有没有对任何来源放行这个端口。没启用防火墙就是全放行。
// 认不出的规则名（ufw 的应用配置、firewalld 的其他服务）不当成放行：宁可少报，不误报。
func allowed(st netcfg.Status, port int, proto string) bool {
	if st.Firewall.Tool == "" {
		return true
	}
	for _, r := range st.Firewall.Public {
		if r == "Anywhere" {
			return true
		}
		ports, pr, ok := strings.Cut(r, "/")
		if ok && pr != proto {
			continue
		}
		if fwdServices[r] == port && proto == "tcp" || r == "OpenSSH" && port == 22 {
			return true
		}
		for _, p := range strings.Split(ports, ",") {
			lo, hi, isRange := strings.Cut(strings.ReplaceAll(p, "-", ":"), ":")
			a, err := strconv.Atoi(lo)
			if err != nil {
				continue
			}
			b := a
			if isRange {
				if b, err = strconv.Atoi(hi); err != nil {
					continue
				}
			}
			if port >= a && port <= b {
				return true
			}
		}
	}
	return false
}

type extra struct {
	empty        []string // 没有密码的账号
	accountsRead bool     // 每个账号的密码状态都读到了（普通账号只读得到自己的）
	dnfLists     int64    // dnf 的软件源信息最后更新的时间
	permitEmpty  bool
	kernel       string
	kernelKnown  bool // 在装好的内核里找到了正在运行的这个，能比较
	newerKernel  string
}

func parseExtra(out string) extra {
	var x extra
	sec := ""
	first := true // 装好的内核里最新的那个
	accounts, read := 0, 0
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if s, ok := strings.CutPrefix(l, "== "); ok {
			sec = s
			continue
		}
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		switch sec {
		case "accounts":
			// “账号 EMPTY”（/etc/passwd 里密码那一段就是空的），或者 “账号 账号 NP …”（passwd -S 的输出，第二列是状态）。
			accounts++
			switch {
			case len(f) == 2 && f[1] == "EMPTY", len(f) >= 3 && f[2] == "NP":
				read++
				if len(x.empty) < 20 {
					x.empty = append(x.empty, clip(f[0]))
				}
			case len(f) >= 3:
				read++
			}
		case "sshd":
			x.permitEmpty = len(f) == 2 && strings.EqualFold(f[1], "yes")
		case "dnf":
			if n, err := strconv.ParseInt(f[0], 10, 64); err == nil {
				x.dnfLists = max(x.dnfLists, n)
			}
		case "kernel":
			name, ok := strings.CutPrefix(f[0], "/boot/vmlinuz-")
			switch {
			case !ok:
				x.kernel = clip(f[0])
			case strings.Contains(name, "rescue"):
			default:
				if name == x.kernel {
					x.kernelKnown = true
				} else if first {
					x.newerKernel = clip(name)
				}
				first = false
			}
		}
	}
	x.accountsRead = accounts > 0 && read == accounts
	if !x.kernelKnown {
		x.newerKernel = "" // 正在运行的内核不在 /boot 里（容器、云厂商自己的内核）：没法比较
	}
	return x
}

func clip(s string) string {
	if len(s) > 64 {
		return s[:64]
	}
	return s
}

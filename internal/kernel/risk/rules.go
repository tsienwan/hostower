package risk

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// AgentPath 是增强采集程序在主机上的固定位置（登录账号的家目录下）。
const AgentPath = "~/.hostower/bin/hostower-agent"

// command 是剥掉包装之后的一条简单命令。
type command struct {
	name      string
	full      string // 命令名的原样写法（带路径）
	args      []word
	stdinArgs bool
	cx        scope
}

// has 报告是否带某个短选项（可以在 -abc 这样的组合里）或长选项。
func (c *command) has(shorts string, longs ...string) bool {
	for _, a := range c.args {
		t := a.text
		if len(t) < 2 || t[0] != '-' {
			continue
		}
		if strings.HasPrefix(t, "--") {
			name := strings.TrimPrefix(t, "--")
			if i := strings.IndexByte(name, '='); i >= 0 {
				name = name[:i]
			}
			for _, l := range longs {
				if l == name {
					return true
				}
			}
			continue
		}
		if strings.ContainsAny(t[1:], shorts) && shorts != "" {
			return true
		}
	}
	return false
}

// pos 返回位置参数（不以 - 开头的参数）。
func (c *command) pos() []string {
	var out []string
	dashdash := false
	for _, a := range c.args {
		if !dashdash && a.text == "--" {
			dashdash = true
			continue
		}
		if !dashdash && strings.HasPrefix(a.text, "-") && len(a.text) > 1 {
			continue
		}
		out = append(out, a.text)
	}
	return out
}

func (c *command) sub() string {
	if p := c.pos(); len(p) > 0 {
		return p[0]
	}
	return ""
}

func (c *command) anyPos(words string) bool {
	m := set(words)
	for _, p := range c.pos() {
		if m[p] {
			return true
		}
	}
	return false
}

func (c *command) anyArgPrefix(prefixes ...string) bool {
	for _, a := range c.args {
		for _, p := range prefixes {
			if strings.HasPrefix(a.text, p) {
				return true
			}
		}
	}
	return false
}

func (c *command) joined() string { return joinWords(c.args) }

// block、root 报告一个参数是不是块设备、系统关键目录；相对路径接在 cd 进过的目录后面看。
func (c *command) block(p string) bool {
	for _, v := range c.cx.variants(p) {
		if isBlockDevice(v) {
			return true
		}
	}
	return false
}

func (c *command) root(p string) bool {
	for _, v := range c.cx.variants(p) {
		if isCriticalRoot(v) {
			return true
		}
	}
	return false
}

// 只读命令：自动执行。
var readOnly = set(`
	df du free uptime ps who w id whoami uname pwd true false : echo printf test [ cd
	lsblk lscpu lsmem lsusb lspci nproc arch groups last lastlog stat file which whereis type
	wc cut tr uniq head tail cat tac nl less more grep egrep fgrep zgrep rg strings od xxd hexdump
	base64 md5sum sha1sum sha256sum sha512sum cksum diff cmp basename dirname realpath readlink
	seq sleep ls tree vmstat iostat mpstat pidstat sar ss netstat ping ping6 traceroute tracepath
	mtr dig nslookup host getent pgrep lsof printenv locale tty jq yq column expr getconf
	zcat bzcat xzcat numfmt fold rev paste join comm top htop findmnt blkid history
	export unset set local declare readonly shift return exit wait break continue umask alias
	read getopts let lsmod lsns lsattr smartctl ethtool dpkg-query apt-cache ssh-keyscan
`)

// 高危命令。
var alwaysL2 = set(`
	reboot shutdown poweroff halt kexec init telinit
	useradd userdel usermod groupadd groupdel groupmod adduser deluser passwd chpasswd gpasswd visudo
	umount swapoff swapon truncate modprobe rmmod insmod setenforce
	lvremove vgremove pvremove lvreduce lvresize lvextend resize2fs fsck e2fsck xfs_repair cryptsetup
	iptables-restore ip6tables-restore grub-install update-grub
`)

// 禁止命令：直接写块设备或文件系统。
var alwaysL3 = set(`mkfs mke2fs mkswap wipefs sgdisk sfdisk blkdiscard`)

// contentReaders 会把文件内容送回输出；参数不确定时不能自动放行。
var contentReaders = set(`
	cat tac nl head tail less more grep egrep fgrep zgrep rg strings od xxd hexdump base64
	cut sort uniq awk gawk mawk sed diff cmp zcat bzcat xzcat tar jq yq paste join comm fold rev find
`)

var usesIdentity = set("ssh scp sftp rsync ssh-keygen ssh-add")

var metadataCommands = set("ls stat chmod chown chgrp test [ touch rm mkdir cd ssh-keygen")

// metadataOnly 报告命令是否只碰元数据，不会把文件内容带出来。
func metadataOnly(c *command) bool {
	if metadataCommands[c.name] {
		return true
	}
	if c.name == "find" {
		for _, a := range c.args {
			if strings.HasPrefix(a.text, "-exec") || strings.HasPrefix(a.text, "-ok") {
				return false
			}
		}
		return true
	}
	return false
}

var criticalUnitRe = regexp.MustCompile("^(ssh|sshd|firewalld|ufw|nftables|iptables|netfilter-persistent|fail2ban|networking|network|NetworkManager|systemd-networkd|systemd-resolved|tailscaled|wg-quick@[A-Za-z0-9_=+.-]{1,15}|" +
	"dropbear|dhcpcd|wpa_supplicant|ifup@[A-Za-z0-9_.-]{1,15}|cloudflared|zerotier-one|dbus|dbus-broker|systemd-logind)(\\.service|\\.socket)?$")

var destructiveSQLRe = regexp.MustCompile(`(?i)\b(drop\s+(table|database|schema|index|user)|truncate|delete\s+from|flushall|flushdb|dropdatabase)\b`)

var fdiskLike = set("fdisk gdisk cfdisk parted")

// passwdStatus 只认“看密码状态”这几种写法：-S、-S -a、-S <写死的账号>、-S -- <账号…>。
func passwdStatus(args []word) bool {
	if len(args) == 0 || !allStatic(args[:1]) || args[0].text != "-S" {
		return false
	}
	rest := args[1:]
	if len(rest) == 0 {
		return true
	}
	if !allStatic(rest[:1]) {
		return false
	}
	return rest[0].text == "--" || len(rest) == 1 && (rest[0].text == "-a" || !strings.HasPrefix(rest[0].text, "-"))
}

// builtin 是内置规则表。
func builtin(e *Engine, v *Verdict, c *command) judged {
	if strings.HasPrefix(c.name, "mkfs.") || alwaysL3[c.name] {
		return judged{L3, "blockdev.format", "格式化或直接改写块设备"}
	}
	if c.name == "passwd" && passwdStatus(c.args) {
		return readJudged
	}
	if alwaysL2[c.name] {
		return judged{L2, "builtin.high", "高危操作：" + c.name}
	}
	if fdiskLike[c.name] {
		return rulePartition(c)
	}
	// Hostower 自己的增强采集程序：只认这一个固定位置、这一种调用（stream），它只读不改。
	// 别的路径上的同名程序、别的参数都不算。
	if c.full == AgentPath && len(c.args) == 1 && c.args[0].static && c.args[0].text == "stream" {
		return judged{L0, "hostower.agent", "Hostower 的采集程序（只读）"}
	}
	if readOnly[c.name] {
		if limited := readOnlyLimits[c.name]; limited != nil && limited(c) {
			return writesJudged
		}
		if c.name == "ethtool" {
			return ruleEthtool(c)
		}
		if c.name == "getent" && c.anyPos("shadow gshadow") {
			return judged{L3, "secret.read", "读取或外传私钥、凭据文件"}
		}
		return readJudged
	}

	switch c.name {
	case "rm":
		return ruleRm(c)
	case "dd":
		for _, a := range c.args {
			if strings.HasPrefix(a.text, "of=") && c.block(a.text[3:]) {
				return judged{L3, "blockdev.write", "写块设备"}
			}
		}
		return judged{L1, "builtin.change", "dd 写数据"}
	case "shred":
		for _, p := range c.pos() {
			if c.block(p) {
				return judged{L3, "blockdev.write", "写块设备"}
			}
		}
		return judged{L2, "data.delete", "不可恢复地销毁文件"}
	case "tee", "cp", "mv", "install":
		pos := c.pos()
		for i, p := range pos {
			if c.block(p) && (c.name == "tee" || i == len(pos)-1) {
				return judged{L3, "blockdev.write", "写块设备"}
			}
			if c.name == "mv" && i < len(pos)-1 && c.root(p) {
				return judged{L3, "system.destroy", "移走系统关键目录"}
			}
		}
		return judged{L1, "builtin.change", "写文件"}
	case "chmod", "chown", "chgrp":
		if c.has("R", "recursive") {
			for _, p := range c.pos() {
				if c.root(p) {
					return judged{L3, "system.destroy", "递归修改系统关键目录的权限"}
				}
			}
		}
		return judged{L1, "builtin.change", "改权限或属主"}
	case "sed":
		return ruleSed(e, v, c)
	case "awk", "gawk", "mawk":
		return ruleAwk(c)
	case "sort":
		if c.has("o") || c.abbr("output", "compress-program", "files0-from") {
			return judged{L1, "builtin.change", "写文件"}
		}
		return readJudged
	case "find":
		return ruleFind(e, v, c)
	case "date":
		p := parseArgs(c.args, dateSpec, true)
		for _, w := range p.pos {
			if !strings.HasPrefix(w.text, "+") {
				return judged{L2, "builtin.high", "修改系统时间"}
			}
		}
		if p.has("s") || c.abbr("set") {
			return judged{L2, "builtin.high", "修改系统时间"}
		}
		if !p.ok() {
			return unclearJudged
		}
		return readJudged
	case "hostname":
		if len(c.pos()) > 0 {
			return judged{L1, "builtin.change", "修改主机名"}
		}
		return readJudged
	case "hostnamectl", "timedatectl", "localectl", "loginctl", "resolvectl", "networkctl":
		if p, sure := subcommand(c, c.name); sure && len(p.pos) == 0 {
			return readJudged
		}
		return ruleReadSubs(c, c.name, func(rest []word) bool {
			s := rest[0].text
			return s == "status" || strings.HasPrefix(s, "show") || strings.HasPrefix(s, "list") || s == "query"
		}, judged{L1, "builtin.change", "修改系统设置"})
	case "curl":
		return ruleCurl(c)
	case "journalctl":
		if c.abbr("vacuum-size", "vacuum-time", "vacuum-files", "rotate", "flush", "sync", "relinquish-var", "smart-relinquish-var", "setup-keys", "update-catalog") ||
			c.anyArgPrefix("--vacuum", "--cursor-f") {
			return judged{L1, "builtin.change", "清理日志"}
		}
		return readJudged
	case "dmesg":
		if c.has("cCnDE") || c.abbr("clear", "read-clear", "console-level", "console-off", "console-on") {
			return judged{L1, "builtin.change", "清空内核日志"}
		}
		return readJudged
	case "systemctl":
		return ruleSystemctl(c)
	case "service":
		pos := c.pos()
		if len(pos) >= 2 && pos[1] == "status" || c.has("", "status-all") {
			return readJudged
		}
		if len(pos) >= 1 {
			if j := criticalService(pos[0], !allStatic(c.args) || len(pos) < 2 || pos[1] == "stop"); j.lvl > L1 {
				return j
			}
		}
		return judged{L1, "builtin.change", "变更服务状态"}
	case "claude", "codex", "gemini", "agy", "antigravity", "dsh", "aider", "opencode", "qwen", "openclaw", "hermes":
		return ruleAIAgent(c)
	case "npx", "bunx", "pnpx":
		// 临时下载运行一个包：要是带着让 AI 助手跳过权限确认的开关，按高危处理；别的照旧（往下走）。
		if lvl, rule, reason := agentUnrestricted(c); lvl == L2 {
			return judged{lvl, rule, reason}
		}
	case "npm", "pnpm", "yarn", "bun":
		// npm exec、pnpm dlx、bun x 和 npx 一样。
		if i := slices.IndexFunc(c.args, func(a word) bool { return set("exec x dlx")[a.text] }); i >= 0 {
			if lvl, rule, reason := agentUnrestricted(&command{name: "npx", args: c.args[i+1:]}); lvl == L2 {
				return judged{lvl, rule, reason}
			}
		}
	case "docker", "podman", "nerdctl", "docker-compose", "podman-compose":
		return ruleDocker(e, c)
	case "sshd":
		// 只认“打印生效的配置”这一种写法：-T 不带别的参数。-E 会往文件里写日志、-f 换配置文件，别的写法会启动一个 sshd，
		// 这些都不放宽，照旧按未收录的命令（L1）处理。
		if len(c.args) == 1 && allStatic(c.args) && c.args[0].text == "-T" {
			return readJudged
		}
	case "fail2ban-client":
		// Fail2ban 管着防火墙的封禁规则：除了查看，改设置、封禁解封、重载、启停都按改防火墙算。
		return ruleReadSubs(c, c.name, func(rest []word) bool { return set("status ping version get banned")[rest[0].text] },
			judged{L2, "firewall.change", "修改 Fail2ban 的封禁规则或服务（它管着防火墙）"})
	case "tailscale":
		// Tailscale 决定这台主机在哪个内网里、能被谁连上：除了查看，加入、退出、改设置、对外发布端口都按高危算。
		return ruleReadSubs(c, c.name, func(rest []word) bool {
			switch s := rest[0].text; s {
			case "status":
				return !c.has("", "web", "listen", "browser") // --web 会开一个网页服务
			case "debug":
				return len(rest) == 2 && rest[1].text == "prefs"
			default:
				return set("ip version netcheck whois")[s]
			}
		}, judged{L2, "network.overlay", "改变这台主机的 Tailscale 组网（影响它能被谁连上）"})
	case "wg":
		// WireGuard：查看是只读，但 show 的 private-key、preshared-keys、dump 和 showconf 会把私钥打出来，按读凭据拒绝。
		// 生成密钥不落到文件里的话密钥就进了输出，按变更算；别的（set、setconf、syncconf、addconf）都改变组网，按高危算。
		pos := c.pos()
		if !allStatic(c.args) {
			return judged{L3, "secret.read", "参数要到运行时才确定，无法确认不会打印 WireGuard 的私钥"}
		}
		switch c.sub() {
		case "", "show":
			for _, p := range pos {
				if p == "private-key" || p == "preshared-keys" || p == "dump" {
					return judged{L3, "secret.read", "会打印 WireGuard 的私钥"}
				}
			}
			return readJudged
		case "showconf":
			return judged{L3, "secret.read", "会打印 WireGuard 的私钥"}
		case "pubkey":
			return readJudged
		case "genkey", "genpsk":
			return judged{L1, "builtin.change", "生成新的 WireGuard 密钥"}
		}
		return judged{L2, "network.overlay", "改变这台主机的 WireGuard 组网（影响它能被谁连上）"}
	case "wg-quick":
		if !allStatic(c.args) || c.sub() == "strip" {
			return judged{L3, "secret.read", "会打印 WireGuard 的私钥"}
		}
		return judged{L2, "network.overlay", "改变这台主机的 WireGuard 组网（影响它能被谁连上）"}
	case "certbot":
		if c.anyPos("delete revoke") {
			return judged{L2, "data.delete", "删除或吊销证书"}
		}
		return ruleReadSubs(c, c.name, func(rest []word) bool { return rest[0].text == "certificates" }, judged{L1, "builtin.change", "申请或续期证书"})
	case "apt", "apt-get", "dnf", "yum", "apk", "zypper", "snap", "flatpak":
		return rulePackages(c)
	case "dpkg":
		return ruleDpkg(c)
	case "rpm":
		return ruleRpm(c)
	case "pacman":
		if len(c.args) > 0 && strings.HasPrefix(c.args[0].text, "-Q") {
			return readJudged
		}
		return judged{L1, "builtin.change", "变更软件包"}
	case "ip":
		return ruleIP(e, c)
	case "ifconfig":
		if len(c.args) <= 2 && len(c.pos()) <= 1 && (len(c.args) == 0 || set("-a -s -v")[c.args[0].text] || len(c.args) == 1) {
			return readJudged
		}
		return judged{L2, "network.change", "修改网络配置"}
	case "route":
		for _, p := range c.pos() {
			if p != "inet" && p != "inet6" {
				return judged{L2, "network.change", "修改路由"}
			}
		}
		return readJudged
	case "nmcli":
		return ruleNmcli(c)
	case "netplan":
		return ruleReadSubs(c, c.name, func(rest []word) bool { return set("get status info")[rest[0].text] }, judged{L2, "network.change", "修改网络配置"})
	case "iptables", "ip6tables", "ebtables", "arptables":
		if p := parseArgs(c.args, iptablesSpec, true); p.ok() && p.has("L", "S", "V", "list", "list-rules", "version") {
			return readJudged
		}
		return fwJudged
	case "nft":
		return ruleNft(c)
	case "ufw":
		return ruleReadSubs(c, c.name, func(rest []word) bool { return set("status show version")[rest[0].text] }, judged{L2, "firewall.change", "修改防火墙规则"})
	case "firewall-cmd":
		return ruleFirewallCmd(c)
	case "kill", "pkill", "killall":
		if c.name == "kill" && c.has("lL", "list") && len(c.pos()) == 0 {
			return readJudged
		}
		for _, a := range c.args {
			if a.text == "1" || a.text == "-1" || criticalUnitRe.MatchString(a.text) || panelUnitRe.MatchString(a.text) || a.text == "systemd" || a.text == "dockerd" {
				return judged{L2, "process.critical", "终止关键进程"}
			}
		}
		return judged{L1, "builtin.change", "终止进程"}
	case "crontab":
		if c.has("r") {
			return judged{L2, "data.delete", "删除全部定时任务"}
		}
		if p := parseArgs(c.args, crontabSpec, true); p.ok() && p.has("l") && !p.has("e") && len(p.pos) == 0 {
			return readJudged
		}
		return judged{L1, "builtin.change", "修改定时任务"}
	case "mount":
		if p := parseArgs(c.args, mountSpec, true); p.ok() && len(p.pos) == 0 {
			return readJudged
		}
		return judged{L2, "builtin.high", "挂载文件系统"}
	case "git":
		return ruleGit(c)
	case "tar", "bsdtar":
		return ruleTar(c)
	case "mysql", "mariadb", "psql", "sqlite3", "mongosh", "mongo", "redis-cli", "clickhouse-client":
		if destructiveSQLRe.MatchString(c.joined()) {
			return judged{L2, "data.delete", "删除数据库数据"}
		}
		return judged{L1, "builtin.change", "数据库客户端，语句效果未知"}
	case "kubectl", "oc":
		return ruleKubectl(c)
	case "sysctl":
		if p := parseArgs(c.args, sysctlSpec, true); !p.ok() || strings.Contains(c.joined(), "=") {
			return judged{L1, "builtin.change", "修改内核参数"}
		}
		return readJudged
	case "command":
		if c.has("vV") {
			return readJudged
		}
	case "env":
		return readJudged
	}
	if interpreters[c.name] {
		return judged{L1, "interpreter", "运行解释器，脚本效果未知"}
	}
	return judged{L1, "command.unknown", "未收录的命令，按变更处理"}
}

func ruleRm(c *command) judged {
	if c.has("", "no-preserve-root") {
		return judged{L3, "system.destroy", "删除根目录"}
	}
	pos := c.pos()
	tmpOnly := len(pos) > 0
	for i, p := range pos {
		if c.root(p) {
			return judged{L3, "system.destroy", "删除系统关键目录"}
		}
		if c.block(p) {
			return judged{L3, "blockdev.write", "删除块设备节点"}
		}
		a := word{}
		for _, w := range c.args {
			if w.text == p {
				a = w
				break
			}
		}
		_ = i
		if !a.static || a.glob && !strings.HasPrefix(p, "/tmp/") || strings.Contains(p, "..") ||
			!(strings.HasPrefix(p, "/tmp/") || strings.HasPrefix(p, "/var/tmp/")) {
			tmpOnly = false
		}
	}
	if tmpOnly && !c.stdinArgs {
		return judged{L1, "data.delete.tmp", "删除临时文件"}
	}
	return judged{L2, "data.delete", "删除数据"}
}

func ruleFind(e *Engine, v *Verdict, c *command) judged {
	j := readJudged
	for i := 0; i < len(c.args); i++ {
		switch t := c.args[i].text; t {
		case "-delete":
			return judged{L2, "data.delete", "find 删除匹配的文件"}
		case "-fprint", "-fprintf", "-fls", "-fprint0":
			j = j.max(judged{L1, "builtin.change", "写文件"})
		case "-exec", "-execdir", "-ok", "-okdir":
			end := i + 1
			for end < len(c.args) && c.args[end].text != ";" && c.args[end].text != "+" {
				end++
			}
			inner := c.args[i+1 : end]
			if len(inner) > 0 {
				if f := e.classifyCall(v, inner, "find "+t+" "+joinWords(inner), c.cx, true); f != nil {
					v.add(*f)
				}
			}
			j = j.max(judged{L1, "find.exec", "对匹配的文件执行命令，目标由运行时决定"})
			i = end
		}
	}
	return j
}

// ruleAIAgent 给 AI 编程助手判级。照常运行时它按自己的权限设置行事（要确认的操作在非交互模式下会被拒绝，
// 或者被沙箱限制在工作目录里），算变更；跳过权限确认或沙箱就等于让它在主机上随意执行命令，算高危。
// 参数看不全（来自变量）的也按高危处理：看不出有没有夹带跳过的开关。
func ruleAIAgent(c *command) judged {
	// 放在最前面：在容器里跑的助手，下面那些“没有限制”的理由都不算数，删除不能跟着一起漏掉。
	if c.name == "hermes" {
		if reason := hermesDeletes(c); reason != "" {
			return judged{L2, "data.delete", reason}
		}
		if reason := hermesSends(c); reason != "" {
			return judged{L2, "data.send", reason}
		}
	}
	for _, a := range c.args {
		if !a.static {
			return judged{L2, "agent.dynamic", "AI 编程助手的参数看不全，无法确认有没有跳过权限确认"}
		}
	}
	if lvl, rule, reason := agentUnrestricted(c); lvl == L2 {
		return judged{lvl, rule, reason}
	}
	if lvl, rule, reason := agentUnconfined(c); lvl == L2 {
		return judged{lvl, rule, reason}
	}
	return judged{L1, "agent.run", "运行 AI 编程助手：它会按自己的权限设置读写文件、访问网络"}
}

// agentUnconfined 管那些没有“要确认就拒绝”的权限模式的助手：照常运行就能在主机上执行命令或改任意文件，
// 只有命令里明明白白写着限制的才不算高危。找到没受限的运行返回 L2，否则返回 L0。
//   - openclaw agent exec：默认能执行命令。只带一份 --config-override、里面的 tools.deny 含 group:runtime（整组禁掉命令执行）才算受限；
//     不带 exec 的 openclaw agent 走网关，用的是网关的配置，看不出限制。
//   - hermes chat / hermes -z：文件工具读写不分，也限制不到工作目录里。--toolsets 里只有联网查询这类工具集的才算受限。
//   - agy（Antigravity CLI）：非交互运行时不指定模式就是 auto，自己改文件、自己在沙箱里跑命令。只有明写着一个 --mode、
//     值是 plan 或 accept-edits，并且没带 --settings（它能把模式改回去）的才算受限。
//
// 其他子命令（看版本、改配置、管 MCP）不运行助手，不归这里管。
func agentUnconfined(c *command) (Level, string, string) {
	pos := c.pos()
	switch c.name {
	case "openclaw":
		if len(pos) == 0 || pos[0] != "agent" {
			return L0, "", ""
		}
		if len(pos) >= 2 && pos[1] == "exec" {
			var overrides []string
			for i, a := range c.args {
				if a.text == "--config-override" && i+1 < len(c.args) {
					overrides = append(overrides, c.args[i+1].text)
				} else if strings.HasPrefix(a.text, "--config-override") && a.text != "--config-override" {
					overrides = append(overrides, "") // 别的写法（--config-override=…）一律当作看不懂
				}
			}
			if len(overrides) == 1 && deniesRuntime(overrides[0]) {
				return L0, "", ""
			}
		}
		return L2, "agent.unconfined", "OpenClaw 没有禁用命令执行就运行，等于让它在主机上随意执行命令"
	case "agy", "antigravity":
		// 子命令只能写在最前面；写在别处的同名词是提示词，不能当成子命令。
		if len(c.args) > 0 && set("acp agent agents changelog conversations help install login logout mcp mic-serve models plugin plugins remote-control update usage --help --version")[c.args[0].text] {
			return L0, "", ""
		}
		var modes []string
		for i, a := range c.args {
			switch {
			case a.text == "--settings" || strings.HasPrefix(a.text, "--settings="):
				return L2, "agent.unconfined", "Antigravity CLI 带着临时设置运行，无法确认它不会自己改文件、执行命令"
			case a.text == "--mode":
				next := ""
				if i+1 < len(c.args) {
					next = c.args[i+1].text
				}
				modes = append(modes, next)
			case strings.HasPrefix(a.text, "--mode="):
				modes = append(modes, strings.TrimPrefix(a.text, "--mode="))
			}
		}
		if len(modes) == 1 && (modes[0] == "plan" || modes[0] == "accept-edits") {
			return L0, "", ""
		}
		return L2, "agent.unconfined", "Antigravity CLI 没有指定 plan 或 accept-edits 模式：它默认自己改文件、执行命令，不再确认"
	case "hermes":
		// 只认单独写的：-qhello、-sVx 里的字母是别的选项的值。
		for _, a := range c.args {
			if a.text == "--" {
				break
			}
			if set("-h --help -V --version")[a.text] {
				return L0, "", ""
			}
		}
		if pos, unsure := hermesPos(c); !(len(pos) == 0 || pos[0] == "chat" || pos[0] == "cron" && len(pos) > 1 && set("create add edit run tick")[pos[1]] || unsure || c.has("z", "oneshot") || c.abbr("oneshot")) {
			return L0, "", ""
		}
		if sets := hermesToolsets(c); len(sets) > 0 {
			ok := true
			for _, t := range strings.Split(strings.Join(sets, ","), ",") {
				if !set("safe web search vision todo")[t] {
					ok = false
				}
			}
			if ok {
				return L0, "", ""
			}
		}
		return L2, "agent.unconfined", "Hermes Agent 带着文件或终端工具运行：它没有只读模式，能改这个账号够得着的任何文件"
	}
	return L0, "", ""
}

// hermes 写在子命令前面的选项：带值的，跟着的那个词是它的值；不带值的，跟着的才是子命令。
// -r、--resume 不在里面：会话名可以是几个词，说不准从哪个词起是子命令。
var (
	hermesValued = set("-p --profile -z --oneshot -m --model --provider --reasoning -t --toolsets --in -s --skills --usage-file --cpu-profile")
	hermesBare   = set("-h --help --version -w --worktree --yolo --tui --native --cli --dev --accept-hooks --pass-session-id --checkpoints --ignore-user-config --ignore-rules --safe-mode --no-restore-cwd")
)

// hermesPos 是 hermes 的子命令和后面的参数，选项的值不算。unsure：第一个词前面是不认识的选项，说不准它是子命令还是那个选项的值。
func hermesPos(c *command) (pos []string, unsure bool) {
	rest, last := &command{name: c.name}, ""
	for i := 0; i < len(c.args); i++ {
		a := c.args[i].text
		if hermesValued[a] {
			i++
			continue
		}
		rest.args = append(rest.args, c.args[i])
		if pos == nil {
			if pos = rest.pos(); len(pos) > 0 {
				unsure = strings.HasPrefix(last, "-") && !strings.Contains(last, "=") && !hermesBare[last]
			}
		}
		last = a
	}
	return rest.pos(), unsure
}

// hermesDeletes 看是不是删智能体（profile delete，会连它的记忆、会话和技能一起删）或者删它的数据，是就返回理由。
// 前面夹着什么选项都不放过，只要有挨着的这两个词就算；子命令来自变量、看不出是什么的，也按删除算。
func hermesDeletes(c *command) string {
	pos, _ := hermesPos(c)
	has := func(a, b string) bool { return adjacent(pos, a, b) || adjacent(c.pos(), a, b) }
	if has("profile", "delete") {
		return "删除 Hermes 的智能体，连同它的记忆、会话和技能，无法恢复"
	}
	if has("memory", "reset") || has("sessions", "delete") || has("sessions", "prune") || has("checkpoints", "clear") ||
		has("checkpoints", "clear-legacy") || has("checkpoints", "prune") || has("curator", "purge") ||
		has("journey", "delete") || has("learning", "delete") || has("memory-graph", "delete") ||
		has("sessions", "export") && c.abbr("delete-after-verified") ||
		(has("boards", "rm") || has("boards", "remove") || has("boards", "delete")) && c.abbr("delete") ||
		len(pos) > 0 && pos[0] == "import" || c.sub() == "import" ||
		c.anyPos("uninstall") && c.abbr("full", "data") {
		return "删除 Hermes 的数据（记忆、会话、回滚点或全部），无法恢复"
	}
	const unclear = "看不出让 Hermes 做什么，可能会删掉它的智能体或数据"
	groups := set("profile memory sessions checkpoints journey learning memory-graph curator")
	for i := 1; i < len(c.args); i++ {
		a, b := c.args[i-1], c.args[i]
		if a.static && groups[a.text] && !b.static || !a.static && b.static && b.text == "delete" {
			return unclear
		}
	}
	// 第一个不是选项、也不是选项的值的词就是子命令。加了引号的变量只能是一个词，能当选项的值；没加引号的可能拆成好几个。
	for i := 0; i < len(c.args); i++ {
		a := c.args[i]
		switch {
		case !a.static:
			return unclear
		case hermesValued[a.text] || set("-c --continue -r --resume")[a.text] && i+1 < len(c.args) && !c.args[i+1].static:
			i++
			if i < len(c.args) && c.args[i].split {
				return unclear
			}
		case !strings.HasPrefix(a.text, "-"):
			return ""
		}
	}
	return ""
}

// hermesToolsets 是命令里给 hermes 指定的每一份工具集。写法看不懂的记成 "?"，不会被当成受限的。
func hermesToolsets(c *command) []string {
	var out []string
	for i, a := range c.args {
		name, val, joined := strings.Cut(a.text, "=")
		switch {
		case name == "-t" || name == "--toolsets":
			if !joined && i+1 < len(c.args) {
				val = c.args[i+1].text
			}
			out = append(out, val)
		case strings.HasPrefix(name, "--"):
			// 选项名可以只写前几个字母
			if len(name) > 2 && strings.HasPrefix("--toolsets", name) {
				out = append(out, "?")
			}
		case strings.HasPrefix(name, "-t"):
			out = append(out, a.text[2:])
		case strings.HasPrefix(name, "-") && strings.Contains(a.text, "t"):
			out = append(out, "?") // 几个短选项连着写，里面可能有 -t
		}
	}
	return out
}

// hermesSends 看是不是把智能体、聊天记录和 API Key 送到外面（Hermes Cloud、公开的粘贴网站），是就返回理由。
func hermesSends(c *command) string {
	pos, _ := hermesPos(c)
	has := func(a, b string) bool { return adjacent(pos, a, b) || adjacent(c.pos(), a, b) }
	switch {
	case has("cloud", "transfer"):
		return "把 Hermes 的智能体送到 Hermes Cloud：记忆、聊天、设置和 API Key 都会离开这台主机"
	case has("debug", "share") && !c.has("", "local"):
		return "把 Hermes 的诊断信息和日志上传到外面的网站"
	}
	return ""
}

// hermesLoosens 看是不是放开 Hermes 自己的审批：改审批和安全设置、把命令加进免审批名单、自动接受钩子脚本。
func hermesLoosens(c *command) bool {
	pos, _ := hermesPos(c)
	for i, p := range pos {
		if i < 2 || pos[i-2] != "config" || !set("set unset")[pos[i-1]] {
			continue
		}
		top, _, _ := strings.Cut(p, ".")
		if set("approvals security command_allowlist hooks_auto_accept")[top] {
			return true
		}
	}
	return c.abbr("accept-hooks") || adjacent(pos, "approvals", "suggest") && c.abbr("apply")
}

// adjacent 看参数里有没有挨着的 a、b 两个词。
func adjacent(args []string, a, b string) bool {
	for i := 1; i < len(args); i++ {
		if args[i-1] == a && args[i] == b {
			return true
		}
	}
	return false
}

// deniesRuntime 看一份 OpenClaw 的覆盖配置是不是把命令执行整组禁掉了（tools.deny 里有 group:runtime）。
func deniesRuntime(override string) bool {
	var cfg struct {
		Tools struct {
			Deny []string `json:"deny"`
		} `json:"tools"`
	}
	if json.Unmarshal([]byte(override), &cfg) != nil {
		return false
	}
	for _, d := range cfg.Tools.Deny {
		if d == "group:runtime" {
			return true
		}
	}
	return false
}

// agentUnrestricted 找让 AI 编程助手跳过权限确认或沙箱的开关：直接的开关、配置项（codex -c sandbox_mode=…）、
// 把 Bash 工具整个放开（claude --allowedTools Bash）、Claude Code 的临时设置（--settings，里面能放开权限）。
// 找到了返回 L2，否则返回 L0（表示没找到）。
func agentUnrestricted(c *command) (Level, string, string) {
	claude := c.name == "claude"
	for _, a := range c.args {
		claude = claude || strings.Contains(a.text, "claude-code") // npx @anthropic-ai/claude-code
	}
	for i, a := range c.args {
		t := a.text
		next := ""
		if i+1 < len(c.args) {
			next = c.args[i+1].text
		}
		switch {
		case t == "--dangerously-skip-permissions", t == "--dangerously-bypass-approvals-and-sandbox", t == "--yolo",
			c.name == "gemini" && t == "-y",
			(t == "--permission-mode" && next == "bypassPermissions") || t == "--permission-mode=bypassPermissions",
			((t == "--sandbox" || t == "-s") && next == "danger-full-access") || t == "--sandbox=danger-full-access" || t == "-sdanger-full-access" || t == "-s=danger-full-access",
			(t == "--approval-mode" && next == "yolo") || t == "--approval-mode=yolo",
			(t == "-c" || t == "--config") && strings.Contains(next, "danger-full-access"),
			(strings.HasPrefix(t, "--config=") || strings.HasPrefix(t, "-c")) && strings.Contains(t, "danger-full-access"),
			(t == "--allowedTools" || t == "--allowed-tools") && strings.Contains(next, "Bash"),
			(strings.HasPrefix(t, "--allowedTools=") || strings.HasPrefix(t, "--allowed-tools=")) && strings.Contains(t, "Bash"):
			return L2, "agent.unrestricted", "让 AI 编程助手跳过权限确认或沙箱，等于让它在主机上随意执行命令"
		case claude && (t == "--settings" && !onlyShowsThinking(next) || strings.HasPrefix(t, "--settings=")):
			return L2, "agent.unrestricted", "Claude Code 带着临时设置运行，无法确认它没有放开权限"
		}
	}
	if c.name == "hermes" && hermesLoosens(c) {
		return L2, "agent.unrestricted", "放开 Hermes 的审批或安全设置，之后它执行危险命令不再问人"
	}
	if codexSelfApproves(c) {
		return L2, "agent.unrestricted", "Codex 会让另一个 AI 替人批准越出沙箱的命令，等于让它在主机上随意执行命令"
	}
	return L0, "", ""
}

// codexSelfApproves 看 Codex 要越出沙箱时，会不会由另一个 AI 替人批准：明写了这样的审批人，
// 或者能改文件（workspace-write）却没写明由人审批——0.180.0 起后一种默认就是 AI 审批。
func codexSelfApproves(c *command) bool {
	codex := c.name == "codex"
	write, human, ended := false, false, false
	for i, a := range c.args {
		ended = ended || codex && a.text == "--"                                                                                       // 后面的都是提示词，写在那里的“由人审批”不算数
		codex = codex || strings.Contains(a.text, "openai/codex") || a.text == "codex" && len((&command{args: c.args[:i]}).pos()) == 0 // npx @openai/codex、npx codex
		key, val, joined := strings.Cut(a.text, "=")
		next := ""
		if i+1 < len(c.args) {
			next = c.args[i+1].text
		}
		if !joined {
			val = next
		}
		switch {
		case key == "--approve-for-me":
			return codex
		case key == "--full-auto", key == "-sworkspace-write":
			write = true
		case key == "--sandbox", key == "-s":
			write = write || val == "workspace-write"
			continue
		case key == "--approvals-reviewer":
			if val != "user" {
				return codex
			}
			human = human || !ended
			continue
		case key == "-c", key == "--config":
			key, val, _ = strings.Cut(val, "=")
		case strings.HasPrefix(key, "-c") && joined:
			key = key[2:]
		default:
			continue
		}
		val = strings.Trim(val, " \t\"'")
		switch strings.TrimSpace(key) {
		case "sandbox_mode", "default_permissions":
			write = write || val == "workspace-write" || val == ":workspace"
		case "approvals_reviewer":
			if val != "user" {
				return codex
			}
			human = human || !ended
		}
	}
	return codex && write && !human
}

// onlyShowsThinking 看一份 Claude Code 的临时设置是不是只有“显示思考摘要”这一项。
func onlyShowsThinking(settings string) bool {
	var v map[string]bool
	return json.Unmarshal([]byte(settings), &v) == nil && len(v) == 1 && v["showThinkingSummaries"]
}

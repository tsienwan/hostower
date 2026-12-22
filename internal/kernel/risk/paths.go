package risk

import (
	"path"
	"regexp"
	"strings"
)

var secretRes = compileAll(
	`(^|/)\.ssh/id_[^/]*$`,
	`(^|/)\.ssh/[^/]*_key$`,
	`^/etc/ssh/ssh_host_[^/]*_key$`,
	`^/etc/g?shadow-?$`,
	`(^|/)\.aws/credentials$`,
	`(^|/)\.(netrc|pgpass|git-credentials|my\.cnf)$`,
	`(^|/)\.kube/config$`,
	`(^|/)\.docker/config\.json$`,
	`^/etc/ssl/private(/|$)`,
	`/privkey[^/]*\.pem$`,
	`(^|/)\.gnupg(/|$)`,
	`^/proc/[^/]+/environ$`,
	`^/proc/[^/]+/task/[^/]+/environ$`,
	// /proc/<pid>/cwd 指向哪里看不出来：经由它读文件一律按读凭据处理。
	`^/proc/[^/]+/cwd(/|$)`,
	`^/run/secrets(/|$)`,
)

var criticalConfigRes = compileAll(
	`^/etc/ssh(/|$)`,
	`^/etc/sudoers(\.d)?(/|$)`,
	`^/etc/(passwd|group|g?shadow)-?$`,
	`^/etc/pam\.d(/|$)`,
	`^/etc/fstab$`,
	`^/etc/hosts\.(allow|deny)$`,
	`^/etc/(nftables|iptables|ufw|firewalld)(\.conf)?(/|$)`,
	`^/etc/fail2ban(/|$)`,
	`^/etc/wireguard(/|$)`,
	`^/etc/security(/|$)`,
	`^/boot(/|$)`,
	`(^|/)\.ssh/authorized_keys2?$`,
	`(^|/)\.ssh/config$`,
)

var blockDevRe = regexp.MustCompile(`^/dev/(sd|vd|hd|xvd|nvme|mmcblk|dm-|md|mapper/|disk/|loop|sr|zd|rbd|nbd)`)

var sshDirRe = regexp.MustCompile(`(^|/)\.ssh/?$`)
var sshDirInsideRe = regexp.MustCompile(`(^|/)\.ssh/`)

func compileAll(exprs ...string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(exprs))
	for i, e := range exprs {
		out[i] = regexp.MustCompile(e)
	}
	return out
}

func matchAny(res []*regexp.Regexp, s string) bool {
	for _, re := range res {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// procRootRe 是 /proc/<pid>/root：它就是那个进程看到的根目录，后面的路径等于从 / 开始。
var procRootRe = regexp.MustCompile(`^/proc/[^/]+/root(/|$)`)

// normPath 把路径规整成匹配用的样子：去掉 ./、//、..（绝对路径才做），把 /proc/<pid>/root/… 换成 /…。
// 不然 /etc/./shadow、/proc/self/root/etc/shadow 这类写法就能绕过下面按路径写的规则。
func normPath(p string) string {
	if !strings.HasPrefix(p, "/") {
		return p
	}
	p = path.Clean(p)
	for i := 0; i < 4 && procRootRe.MatchString(p); i++ {
		p = path.Clean("/" + procRootRe.ReplaceAllString(p, ""))
	}
	return p
}

// isSecretPath 报告路径是否是私钥或凭据文件。公钥（.pub）不算。
func isSecretPath(p string) bool {
	if strings.HasSuffix(p, ".pub") {
		return false
	}
	return matchAny(secretRes, p) || matchAny(secretRes, normPath(p)) || wireguardSecret(p)
}

// wireguardSecret：/etc/wireguard 整个目录按凭据算（手写的配置里常有明文私钥，Hostower 管的网卡私钥也放在这里）。
// 唯一的例外是 Hostower 自己写的 *.hostower 说明文件：里面只有地址、端口和对端的公钥。
// 例外按规整后的路径判断，wg0.hostower/../wg0.key 这类写法照样算凭据。
func wireguardSecret(p string) bool {
	for _, c := range []string{p, normPath(p)} {
		if c != "/etc/wireguard" && !strings.HasPrefix(c, "/etc/wireguard/") {
			continue
		}
		if n := normPath(p); strings.HasPrefix(n, "/etc/wireguard/") && strings.HasSuffix(n, ".hostower") && !strings.Contains(p, "..") {
			return false
		}
		return true
	}
	return false
}

// isSSHDirWhole 报告参数是否指向整个 .ssh 目录，或用通配符扫它里面的文件。
func isSSHDirWhole(p string, glob bool) bool {
	if sshDirRe.MatchString(p) {
		return true
	}
	return glob && sshDirInsideRe.MatchString(p)
}

// secretSamples 是各类凭据文件的样子，用来看一个通配符会不会匹配到它们。
var secretSamples = strings.Fields(`
	/etc/shadow /etc/shadow- /etc/gshadow /etc/ssh/ssh_host_rsa_key /etc/ssh/ssh_host_ed25519_key /etc/ssl/private/site.key
	/etc/letsencrypt/live/example.com/privkey.pem /etc/letsencrypt/archive/example.com/privkey1.pem /etc/wireguard/wg0.conf /proc/1/environ /proc/self/environ /run/secrets/key
	~/.ssh/id_rsa ~/.ssh/id_ed25519 ~/.netrc ~/.pgpass ~/.git-credentials ~/.my.cnf ~/.aws/credentials ~/.kube/config ~/.docker/config.json ~/.gnupg/secring.gpg
	/root/.ssh/id_rsa /root/.ssh/id_ed25519 /root/.netrc /root/.pgpass /root/.git-credentials /root/.my.cnf /root/.aws/credentials /root/.kube/config /root/.docker/config.json
	/home/ops/.ssh/id_rsa /home/ops/.ssh/id_ed25519 /home/ops/.netrc /home/ops/.pgpass /home/ops/.git-credentials /home/ops/.my.cnf /home/ops/.aws/credentials /home/ops/.kube/config
`)

var criticalSamples = strings.Fields(`/etc/ssh/sshd_config /etc/sudoers /etc/sudoers.d/ops /etc/passwd /etc/shadow /etc/group /etc/fstab ~/.ssh/authorized_keys /root/.ssh/authorized_keys /home/ops/.ssh/authorized_keys`)

func globHits(pattern string, samples []string) bool {
	pattern = homeTilde(pattern)
	for _, s := range samples {
		if ok, _ := path.Match(pattern, s); ok {
			return true
		}
	}
	return false
}

// secretWord 报告一个参数是不是在说私钥或凭据文件：直接写的、接在 cd 进过的目录后面的、通配符明显冲着它们去的。
func secretWord(cx scope, a word) bool {
	for _, c := range pathCandidates(a.text) {
		for _, p := range cx.variants(c) {
			if isSecretPath(p) || isSSHDirWhole(p, a.glob) {
				return true
			}
			// /etc/shado? 这样写明了文件名的才算；/etc/* 这种一把抓的由调用方按 L1 处理。
			if a.glob && strings.Trim(path.Base(p), "*?.") != "" && globHits(p, secretSamples) {
				return true
			}
		}
	}
	return false
}

func criticalWord(cx scope, a word) bool {
	for _, c := range pathCandidates(a.text) {
		for _, p := range cx.variants(c) {
			if isCriticalConfig(p) || a.glob && globHits(p, criticalSamples) {
				return true
			}
		}
	}
	return false
}

// scriptedReaders 的参数是一段小脚本，里面可以写要读的文件（sed 的 r、awk 的 getline、jq / yq 的 load）。
var scriptedReaders = set("sed awk gawk mawk jq yq")

var pathInScriptRe = regexp.MustCompile("[/~][^\\s\"'`();,|&<>{}]*")

func mentionsSecret(script string) bool {
	for _, p := range pathInScriptRe.FindAllString(script, 64) {
		if isSecretPath(p) {
			return true
		}
	}
	return false
}

// plainTail 报告一个带变量的路径是不是以普通的文件名结尾（"$dir/version"）：目录说不准，但文件名看得出不是凭据。
func plainTail(p string) bool {
	i := strings.LastIndexByte(p, '/')
	if i < 0 || i+1 >= len(p) || strings.ContainsAny(p[i:], "$*?[`") {
		return false
	}
	return !suspiciousNameRe.MatchString(p[i+1:])
}

var suspiciousNameRe = regexp.MustCompile(`(?i)(shadow|_key|^id_|\.pem|\.key|\.conf$|environ|credential|secret|passw|token|^config|netrc|pgpass)`)

var rawMemoryRe = regexp.MustCompile(`^(/dev/(mem|kmem|port)|/proc/(kcore|[^/]+/mem))$`)

// rawMemory 报告一个路径是不是整块磁盘或内存：从里面能读出任何文件的内容。
func rawMemory(p string) bool {
	return isBlockDevice(p) || rawMemoryRe.MatchString(p) || rawMemoryRe.MatchString(normPath(p))
}

func isCriticalConfig(p string) bool {
	return matchAny(criticalConfigRes, p) || matchAny(criticalConfigRes, normPath(p))
}

func isBlockDevice(p string) bool {
	return blockDevRe.MatchString(p) || blockDevRe.MatchString(normPath(p))
}

func harmlessSink(p string) bool {
	switch p {
	case "/dev/null", "/dev/stdout", "/dev/stderr", "/dev/tty", "/dev/zero":
		return true
	}
	return strings.HasPrefix(p, "/dev/fd/")
}

// criticalRoots 是删掉或递归改权限就等于毁掉系统的目录。
var criticalRoots = set("/ /bin /boot /dev /etc /home /lib /lib32 /lib64 /opt /proc /root /run /sbin /srv /sys /usr /var ~ $HOME /usr/bin /usr/lib /usr/sbin /var/lib")

func isCriticalRoot(p string) bool {
	p = strings.TrimSuffix(p, "/*")
	p = strings.TrimSuffix(p, "/.")
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	if p == "" {
		p = "/"
	}
	return criticalRoots[p]
}

// ReadPathLevel 给“读文件 / 列目录”这类非 shell 操作判级。
func ReadPathLevel(p string) (Level, string) {
	if isSecretPath(p) {
		return L3, "读取私钥或凭据文件"
	}
	return L0, "只读"
}

// WritePathLevel 给“写文件”判级。
func WritePathLevel(p string) (Level, string) {
	switch {
	case isBlockDevice(p):
		return L3, "写块设备"
	case isSecretPath(p):
		return L2, "覆盖私钥或凭据文件"
	case isCriticalConfig(p):
		return L2, "修改登录、提权或防火墙相关配置"
	}
	return L1, "写文件"
}

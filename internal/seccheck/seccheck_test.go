package seccheck

import (
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/hostmaint"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/netcfg"
)

var now = time.Unix(1797900000, 0)

func TestCommandReadOnly(t *testing.T) {
	if v := risk.New().Classify(Command); v.Level != risk.L0 {
		t.Fatalf("体检必须是只读的：%s %+v", v.Level, v.Findings)
	}
}

// 照真实输出的格式拼的四段检测结果。
const (
	netOut = `== os
ID=debian
== uid
0
== has
ufw
docker
apt-get
fail2ban-client
== ufw
Status: active

To                         Action      From
--                         ------      ----
22/tcp                     ALLOW       Anywhere
80,443/tcp                 ALLOW IN    Anywhere
6379                       ALLOW       198.51.100.9
3306/tcp                   ALLOW       Anywhere
== addrs
2: eth0    inet 203.0.113.7/24 brd 203.0.113.255 scope global eth0
== listen
LISTEN 0 4096 0.0.0.0:22 0.0.0.0:*
LISTEN 0 4096 *:443 *:*
LISTEN 0 4096 [::]:6379 [::]:*
LISTEN 0 4096 0.0.0.0:3306 0.0.0.0:*
LISTEN 0 4096 127.0.0.1:5432 0.0.0.0:*
LISTEN 0 4096 192.0.2.4:9200 0.0.0.0:*
LISTEN 0 4096 0.0.0.0:8010 0.0.0.0:*
== docker
bot	0.0.0.0:8010->8010/tcp, [::]:8010->8010/tcp
db	0.0.0.0:3308->3306/tcp, [::]:3308->3306/tcp
web	0.0.0.0:443->443/tcp
== end
`
	sshOpen   = "== failed\nsrc journal\ntotal 137\n     112 198.51.100.77\n== sshd\npermitrootlogin yes\npasswordauthentication yes\nkbdinteractiveauthentication no\n"
	sshClosed = "== sshd\npermitrootlogin without-password\npasswordauthentication no\nkbdinteractiveauthentication no\n"
	maintOut  = "user root\nroot\ndocker\npm apt\nlists 1797899000\nup openssl/trixie-security 3.5 amd64 [upgradable from: 3.4]\nup curl/trixie 8 amd64 [upgradable from: 7]\n"
	extraOut  = "== accounts\nroot root P 2026-01-01 0 99999 7 -1\nops ops L 2026-01-01 0 99999 7 -1\n== sshd\npermitemptypasswords no\n== dnf\n== kernel\n6.12.1-amd64\n/boot/vmlinuz-6.12.1-amd64\n/boot/vmlinuz-6.12.0-amd64\n"
)

func build(net, logins, maint, extra string) map[string]Item {
	r := Build(Input{Net: netcfg.Parse(net, 0), Logins: netcfg.ParseLogins(logins), Maint: hostmaint.Parse(maint), Extra: extra}, now)
	m := map[string]Item{}
	last := 0
	for _, i := range r.Items {
		if order[i.Level] < last {
			panic("要紧的应排在前面")
		}
		last, m[i.Key] = order[i.Level], i
	}
	return m
}

func check(t *testing.T, name string, m map[string]Item, want map[string]string) {
	t.Helper()
	for k, w := range want {
		if got := string(m[k].Level) + " " + m[k].Why; got != w {
			t.Errorf("%s：%s 应是 %q，得到 %q（%v）", name, k, w, got, m[k].Args)
		}
	}
}

func TestBuild(t *testing.T) {
	m := build(netOut, sshOpen, maintOut, extraOut)
	check(t, "对公网敞开的主机", m, map[string]string{
		"ssh-password": "crit open", "root-login": "crit password", "firewall": "ok on", "fail2ban": "warn stopped", "ports": "crit service",
		"docker": "crit service", "updates": "warn security", "reboot": "ok no", "empty-password": "ok none",
	})
	// 6379 只对一个地址放行、9200 防火墙没放行、443 和 8010 归 Docker：都不算主机的端口。
	if a := m["ports"].Args; a["risky"] != "3306 (MySQL)" || a["ports"] != "22, 3306" {
		t.Errorf("对外的端口：%v", a)
	}
	if a := m["docker"].Args; a["risky"] != "3308 (MySQL)" {
		t.Errorf("Docker 端口：%v", a)
	}
	if a := m["updates"].Args; a["n"] != "2" || a["security"] != "1" {
		t.Errorf("更新：%v", a)
	}

	// 有 Fail2ban 看着 SSH：降一档。只有别的 jail 不算。
	f2b := strings.Replace(netOut, "== addrs", "== f2b\nactive\n== f2b-jails\n-- sshd\n== addrs", 1)
	check(t, "有 Fail2ban", build(f2b, sshOpen, maintOut, extraOut), map[string]string{"ssh-password": "warn guarded", "root-login": "warn password", "fail2ban": "ok active"})
	check(t, "Fail2ban 没管 SSH", build(strings.Replace(f2b, "-- sshd", "-- nginx-http-auth", 1), sshOpen, maintOut, extraOut), map[string]string{"ssh-password": "crit open", "fail2ban": "warn no-sshd"})

	// 只认密钥的主机：没装 Fail2ban 也没关系。
	safe := strings.NewReplacer("3306/tcp                   ALLOW       Anywhere\n", "", "db	0.0.0.0:3308->3306/tcp, [::]:3308->3306/tcp\n", "").Replace(netOut)
	check(t, "只认密钥", build(safe, sshClosed, "user root\nroot\ndocker\npm apt\nlists 1797899000\n", extraOut), map[string]string{
		"ssh-password": "ok key-only", "root-login": "ok key-only", "fail2ban": "ok not-needed", "ports": "ok open", "docker": "warn bypass", "updates": "ok none"})

	// 不在公网上：同样的设置只是建议处理。
	lan := strings.Replace(netOut, "2: eth0    inet 203.0.113.7/24 brd 203.0.113.255 scope global eth0\n", "", 1)
	check(t, "内网主机", build(lan, strings.Replace(sshOpen, "198.51.100.77", "fd00::8", 1), maintOut, extraOut), map[string]string{"ssh-password": "warn private", "root-login": "warn password", "ports": "warn service", "docker": "warn service"})
	// 网卡上看不到公网地址（云主机在 NAT 后面），但日志里有从公网来的失败记录。
	check(t, "NAT 后面", build(lan, sshOpen, maintOut, extraOut), map[string]string{"ssh-password": "crit open"})

	// 没有防火墙：数据库端口就是敞开的。
	off := strings.Replace(netOut, "Status: active", "Status: inactive", 1)
	m = build(off, sshClosed, maintOut, extraOut)
	check(t, "没有防火墙", m, map[string]string{"firewall": "warn off", "ports": "crit service"})
	if a := m["ports"].Args; a["risky"] != "3306 (MySQL), 6379 (Redis), 9200 (Elasticsearch)" {
		t.Errorf("没有防火墙时对外的端口：%v", a)
	}

	// 什么都读不到：如实说没查到，不当成没问题。
	m = build("== end\n", "", "", "")
	check(t, "读不到", m, map[string]string{"ssh-password": "unknown unreadable", "root-login": "unknown unreadable", "ports": "unknown unreadable", "updates": "unknown pm",
		"reboot": "unknown unreadable", "empty-password": "unknown unreadable"})
	if _, ok := m["docker"]; ok {
		t.Error("没装 Docker 不该有 Docker 这一项")
	}
	check(t, "装了 Docker 但看不了", build("== end\n", "", "user ops\ndocker\n", ""), map[string]string{"docker": "unknown unreadable"})
}

func TestAccountsKernelLists(t *testing.T) {
	x := func(accounts, sshd, dnf, kernel string) string {
		return "== accounts\n" + accounts + "\n== sshd\npermitemptypasswords " + sshd + "\n== dnf\n" + dnf + "\n== kernel\n" + kernel + "\n"
	}
	key := "root root L 2026-01-01 0 99999 7 -1\n"
	for _, c := range []struct{ name, logins, extra, want string }{
		{"空密码能从 SSH 进来", sshOpen, x(key+"guest guest NP 2026-01-01 0 99999 7 -1", "yes", "", ""), "crit ssh"},
		{"空密码但 SSH 不收", sshOpen, x(key+"guest guest NP 2026-01-01 0 99999 7 -1 (Empty password.)", "no", "", ""), "warn local"},
		{"SSH 只认密钥", sshClosed, x(key+"guest EMPTY", "yes", "", ""), "warn local"},
		{"普通账号只读得到自己的", sshOpen, x("ops ops P 2026-01-01 0 99999 7 -1\nroot ", "no", "", ""), "unknown unreadable"},
	} {
		check(t, c.name, build(netOut, c.logins, maintOut, c.extra), map[string]string{"empty-password": c.want})
	}
	dnf := "user root\nroot\npm dnf\n"
	for _, c := range []struct{ name, maint, extra, updates, reboot string }{
		{"dnf 没有软件源信息", dnf, x(key, "no", "", "5.14.0"), "unknown no-lists", "unknown unreadable"},
		{"dnf 分不出安全更新", dnf + "up nginx.x86_64  1:1.26.3-1.el9  appstream\n", x(key, "no", "1797890000", "5.14.0-2\n/boot/vmlinuz-0-rescue-abc\n/boot/vmlinuz-5.14.0-3\n/boot/vmlinuz-5.14.0-2"), "warn unsorted", "warn kernel"},
		{"dnf 都是最新", dnf, x(key, "no", "1797000000\n1797890000", "5.14.0-3\n/boot/vmlinuz-5.14.0-3\n/boot/vmlinuz-5.14.0-2"), "ok none", "ok no"},
		{"软件源信息很久没更新", "pm apt\nlists 1796000000\n", x(key, "no", "", "6.1"), "warn stale", "ok no"},
		{"系统要求重启", "pm apt\nlists 1797890000\nreboot\n", extraOut, "ok none", "warn required"},
	} {
		check(t, c.name, build(netOut, sshClosed, c.maint, c.extra), map[string]string{"updates": c.updates, "reboot": c.reboot})
	}
}

func TestFix(t *testing.T) {
	e := risk.New()
	m := build(netOut, sshOpen, maintOut, "== accounts\nguest guest NP 2026-01-01\n--x --x NP 1\n")
	want := map[string]string{
		"ssh-password":   `printf 'PasswordAuthentication no\nKbdInteractiveAuthentication no\n' | tee /etc/ssh/sshd_config.d/00-hostower.conf >/dev/null && sshd -t && systemctl reload ssh && sshd -T | grep -iE '^(passwordauthentication|kbdinteractiveauthentication) '`,
		"root-login":     `printf 'PermitRootLogin prohibit-password\n' | tee /etc/ssh/sshd_config.d/00-hostower-root.conf >/dev/null && sshd -t && systemctl reload ssh && sshd -T | grep -iE '^permitrootlogin '`,
		"empty-password": "passwd -l guest",
		"firewall":       "",
	}
	for k, w := range want {
		if m[k].Fix != w {
			t.Errorf("%s 的命令：%s", k, m[k].Fix)
		}
		if w != "" && e.Classify(w).Level != risk.L2 {
			t.Errorf("%s 应按 L2 审批：%s", k, e.Classify(w).Level)
		}
	}
	user := strings.Replace(netOut, "== uid\n0", "== uid\n1000", 1)
	if m = build(user, sshOpen, maintOut, extraOut); strings.Count(m["ssh-password"].Fix, "sudo -n ") != 4 {
		t.Errorf("普通账号要用 sudo：%s", m["ssh-password"].Fix)
	}
	if m = build(netOut, sshClosed, maintOut, extraOut); m["ssh-password"].Fix != "" {
		t.Error("没问题的不该给命令")
	}
}

func TestAllowed(t *testing.T) {
	st := netcfg.Status{}
	st.Firewall.Tool = "firewalld"
	st.Firewall.Public = []string{"ssh", "https", "8000-8010/tcp", "6000:6007/udp", "80,8443/tcp", "Samba"}
	for p, want := range map[string]bool{"22/tcp": true, "443/tcp": true, "8005/tcp": true, "8005/udp": false, "6003/udp": true, "8443/tcp": true, "445/tcp": false, "81/tcp": false} {
		n, proto, _ := strings.Cut(p, "/")
		port := 0
		for _, c := range n {
			port = port*10 + int(c-'0')
		}
		if got := allowed(st, port, proto); got != want {
			t.Errorf("%s 放行 = %v", p, got)
		}
	}
}

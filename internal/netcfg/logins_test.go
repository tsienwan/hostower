package netcfg

import (
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

const loginsOut = `== client
203.0.113.9
== who
root     pts/0        2026-12-10 08:00 (203.0.113.5)
deploy   pts/1        2026-12-10 09:30 (203.0.113.9)
alice    tty1         2026-12-09 20:00
== last
deploy   pts/1        203.0.113.9      Thu Dec 10 09:30:11 2026   still logged in
root     pts/0        203.0.113.5      Thu Dec 10 08:00:02 2026   still logged in
root     pts/0        2001:db8::7      Wed Dec  9 21:15:40 2026 - Wed Dec  9 22:01:03 2026  (00:45)
alice    tty1         0.0.0.0          Wed Dec  9 20:00:00 2026   still logged in
reboot   system boot  0.0.0.0          Wed Dec  9 19:58:10 2026   still running

wtmp begins Tue Dec  1 00:00:01 2026
== failed
src journal
total 131
    120 198.51.100.23
     11 2001:db8::bad
      x <script>
== sshd
permitrootlogin without-password
passwordauthentication no
kbdinteractiveauthentication yes
== f2b
failed
`

func TestParseLogins(t *testing.T) {
	l := ParseLogins(loginsOut)
	if len(l.Sessions) != 3 || l.Sessions[0].From != "203.0.113.5" || l.Sessions[0].Panel || !l.Sessions[1].Panel ||
		l.Sessions[2].From != "" || l.Sessions[0].At != "2026-12-10 08:00" {
		t.Fatalf("会话不对：%+v", l.Sessions)
	}
	if len(l.Recent) != 4 || l.Recent[0].At != "2026-12-10 09:30:11" || !l.Recent[0].Still || !l.Recent[0].Panel ||
		l.Recent[2].From != "2001:db8::7" || l.Recent[2].Still || l.Recent[2].At != "2026-12-09 21:15:40" || l.Recent[3].From != "" {
		t.Fatalf("最近登录不对：%+v", l.Recent)
	}
	if l.Failed != 131 || l.FailedSrc != "journal" || len(l.FailedTop) != 2 || l.FailedTop[0] != (FailedFrom{"198.51.100.23", 120}) {
		t.Fatalf("失败记录不对：%+v", l)
	}
	if l.SSH == nil || *l.SSH != (SSHAuth{Password: false, Interactive: true, RootLogin: "prohibit-password"}) || l.Fail2ban != "inactive" {
		t.Fatalf("SSH 登录方式或 Fail2ban 不对：%+v %q", l.SSH, l.Fail2ban)
	}
	// sshd -T 读不全（比如没有免密 sudo）时不给结论。
	if p := ParseLogins("== sshd\npasswordauthentication no\n== f2b\nactive\n"); p.SSH != nil || p.Fail2ban != "active" {
		t.Fatalf("读不全时不应该给出 SSH 结论：%+v %q", p.SSH, p.Fail2ban)
	}
	if e := ParseLogins(""); len(e.Sessions) != 0 || e.Failed != 0 || e.Recent == nil || e.SSH != nil || e.Fail2ban != "" {
		t.Fatalf("空输出应该得到空结果：%+v", e)
	}
}

func TestLoginsLevel(t *testing.T) {
	if got := risk.New().Classify(LoginsCommand); got.Level != risk.L0 {
		t.Fatalf("登录记录的查询必须是 L0，得到 %s：%+v", got.Level, got.Findings)
	}
}

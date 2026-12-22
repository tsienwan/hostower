package netcfg

import (
	"net/netip"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func TestAcceptedCommandLevel(t *testing.T) {
	for _, m := range []int{25, 10080} {
		cmd := AcceptedCommand(m)
		if got := risk.New().Classify(cmd); got.Level != risk.L0 {
			t.Fatalf("成功登录的查询必须是 L0，得到 %s：%+v", got.Level, got.Findings)
		}
		if !IsAcceptedCommand(cmd) || IsAcceptedCommand(LoginsCommand) {
			t.Fatal("认不出这条命令")
		}
	}
}

func TestParseAccepted(t *testing.T) {
	client, got := ParseAccepted(`== client
203.0.113.9
== last
deploy   pts/1        198.51.100.20    Thu Dec 10 09:30:11 2026   still logged in
alice    pts/2        192.0.2.77       Thu Dec 10 08:00:02 2026   still logged in
old      pts/0        192.0.2.200      Tue Dec  1 08:00:02 2026 - Tue Dec  1 08:10:02 2026  (00:10)
alice    tty1         0.0.0.0          Thu Dec 10 07:00:00 2026   still logged in
reboot   system boot  0.0.0.0          Wed Dec  9 19:58:10 2026   still running
== accepted
12 publickey root 203.0.113.9 1797963636.982584
1 password deploy 198.51.100.20 1797963637.941212
2 publickey git ::ffff:192.0.2.5 2026-12-10T09:30:11.123456+08:00
1 keyboard-interactive/pam ops 2001:db8::7 Dec 10 09:30:11
1 <script> root 192.0.2.1 1797963637
1 password root not-an-ip 1797963637
x password root 192.0.2.1 1797963637
1 password root
`, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
	if client.String() != "203.0.113.9" {
		t.Fatalf("面板的来源不对：%v", client)
	}
	want := []Accepted{
		{User: "root", Method: "publickey", Count: 12, Time: time.Unix(1797963636, 0), At: "1797963636.982584"},
		{User: "deploy", Method: "password", Count: 1, Time: time.Unix(1797963637, 0), At: "1797963637.941212"},
		{User: "git", Method: "publickey", Count: 2, Time: time.Date(2026, 12, 10, 1, 30, 11, 123456000, time.UTC), At: "2026-12-10T09:30:11.123456+08:00"},
		{User: "ops", Method: "keyboard-interactive/pam", Count: 1, At: "Dec 10 09:30:11"},
		{User: "alice", Count: 1, At: "2026-12-10 08:00:02"}, // 日志里没有的从 last 补；太早的、本地的不要
	}
	froms := []string{"203.0.113.9", "198.51.100.20", "192.0.2.5", "2001:db8::7", "192.0.2.77"}
	if len(got) != len(want) {
		t.Fatalf("得到 %+v", got)
	}
	for i, w := range want {
		g := got[i]
		if g.From.String() != froms[i] || g.User != w.User || g.Method != w.Method || g.Count != w.Count || !g.Time.Equal(w.Time) || g.At != w.At {
			t.Errorf("第 %d 条：得到 %+v，应该是 %s %+v", i, g, froms[i], w)
		}
	}
	if c, l := ParseAccepted("", time.Time{}); c.IsValid() || len(l) != 0 {
		t.Fatalf("空输出应该得到空结果：%v %v", c, l)
	}
}

func TestSourceNet(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.77": "203.0.113.0/24", "::ffff:203.0.113.77": "203.0.113.0/24",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64", "fe80::1%eth0": "fe80::/64",
	} {
		if got := SourceNet(netip.MustParseAddr(in)); got != want {
			t.Errorf("%s：得到 %s，应该是 %s", in, got, want)
		}
	}
	if got := SourceNet(netip.Addr{}); got != "" {
		t.Errorf("无效地址：%s", got)
	}
}

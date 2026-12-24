package gateway

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/netcfg"
)

func acceptedOut(lines ...string) string {
	return "== client\n203.0.113.9\n== last\n== accepted\n" + strings.Join(lines, "\n") + "\n"
}

func TestNoteLogins(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	now := time.Now()
	note := func(out string, since, at time.Time) string {
		t.Helper()
		got, err := s.noteLogins(ctx, "web-1", out, since, at)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, l := range got {
			names = append(names, l.User+"@"+l.From.String())
		}
		return strings.Join(names, " ")
	}
	// 第一次看：已有的都记成见过的。
	if got := note(acceptedOut("41 publickey root 203.0.113.9 1", "2 publickey deploy 198.51.100.20 1", "1 publickey root 2001:db8:0:1::7 1"), time.Time{}, now); got != "" {
		t.Fatalf("第一次不该报：%s", got)
	}
	if at := s.loginChecked(ctx, "web-1"); at.UnixMilli() != now.UnixMilli() {
		t.Fatalf("没记下看成的时间：%v", at)
	}
	// 同一个 /24、/64 和面板自己的来源不报；别的网段才报，同一个新网段里的几个账号都列出来。
	next := now.Add(10 * time.Minute)
	out := acceptedOut("1 password deploy 198.51.100.99 1", "1 publickey root 2001:db8:0:1:ffff::9 1", "5 publickey root 203.0.113.9 1",
		"1 password root 192.0.2.7 1", "1 password deploy 192.0.2.8 1", "1 publickey root 2001:db8:0:2::7 1")
	if got := note(out, now, next); got != "root@192.0.2.7 deploy@192.0.2.8 root@2001:db8:0:2::7" {
		t.Fatalf("新来源不对：%s", got)
	}
	if got := note(out, next, next.Add(10*time.Minute)); got != "" {
		t.Fatalf("报过的不再报：%s", got)
	}
	// 面板换了出口地址：新地址是面板自己的，不报；以后也算见过的。
	moved := strings.Replace(acceptedOut("1 publickey root 192.0.2.130 1"), "203.0.113.9", "192.0.2.130", 1)
	if got := note(strings.ReplaceAll(moved, "192.0.2.130", "198.51.100.200"), next, next); got != "" {
		t.Fatalf("见过的网段：%s", got)
	}
	if _, err := s.DB.Exec("DELETE FROM login_sources WHERE net = '192.0.2.0/24'"); err != nil {
		t.Fatal(err)
	}
	if got := note(moved, next, next); got != "" {
		t.Fatalf("面板自己的来源不报：%s", got)
	}
	// 太久没出现过的会过期；别的主机互不影响。
	later := next.Add(loginSourceKeep + 24*time.Hour)
	note(acceptedOut(), next, later)
	src, err := loginSources(ctx, s.DB, "web-1")
	if err != nil || len(src) != 1 { // 只剩面板自己的来源（每轮都看得到）
		t.Fatalf("没有过期：%v %v", src, err)
	}
	if src, _ := loginSources(ctx, s.DB, "web-2"); len(src) != 0 {
		t.Fatalf("记到别的主机上了：%v", src)
	}
}

func TestNoteLoginsLimit(t *testing.T) {
	s := appSetup(t)
	ctx, now := context.Background(), time.Now()
	for round := range 3 {
		var lines []string
		for i := range 200 {
			lines = append(lines, fmt.Sprintf("1 publickey git 10.%d.%d.1 1", round, i)) // hygiene:allow
		}
		if _, err := s.noteLogins(ctx, "web-1", acceptedOut(lines...), now, now.Add(time.Duration(round)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if src, err := loginSources(ctx, s.DB, "web-1"); err != nil || len(src) != loginSourceMax {
		t.Fatalf("应该最多记 %d 个：%d %v", loginSourceMax, len(src), err)
	}
}

func TestLoginWatchOnce(t *testing.T) {
	s := withHub(t, appSetup(t))
	ctx := context.Background()
	s.loginWatchOnce(ctx) // 模拟主机：查询本身要能过判级，来源记成见过的
	src, err := loginSources(ctx, s.DB, "web-1")
	if err != nil || len(src) != 3 || src["198.51.100.0/24"].isNew {
		t.Fatalf("来源不对：%+v %v", src, err)
	}
	// 当成从来没见过：下一轮就是新来源，登录记录里标出来。
	if _, err := s.DB.Exec("DELETE FROM login_sources WHERE host = 'web-1' AND net = '198.51.100.0/24'"); err != nil {
		t.Fatal(err)
	}
	s.loginWatchOnce(ctx)
	w := as("operator", s.hostLogins, "GET", "", "name", "web-1")
	if w.Code != 200 || strings.Count(w.Body.String(), `"new":true`) != 2 {
		t.Fatalf("没标出新来源：%d %s", w.Code, w.Body)
	}
	if s.forgetHost(ctx, "web-1"); !s.loginChecked(ctx, "web-1").IsZero() {
		t.Fatal("删除主机要清掉登录来源")
	}
}

func TestLoginViews(t *testing.T) {
	s := appSetup(t)
	h, _ := s.Kernel.Inventory().Host("web-2")
	_, list := netcfg.ParseAccepted(acceptedOut("1 password root "+h.Addr+" 1797963637.9", "1 password root 203.0.113.200 Dec 10 09:30:11"), time.Time{})
	got := s.loginViews(list)
	if len(got) != 2 || got[0].From != h.Addr+"（web-2）" || got[0].At != time.Unix(1797963637, 0).Format("2006-01-02 15:04:05") ||
		got[1].From != "203.0.113.200" || got[1].At != "Dec 10 09:30:11" {
		t.Fatalf("得到 %+v", got)
	}
	// 来源那台设了别名就写别名，和通知里别的主机名一样。
	withAliases(t, s, map[string]string{"web-2": "东京 备用"})
	if got = s.loginViews(list); got[0].From != h.Addr+"（东京 备用）" || got[1].From != "203.0.113.200" {
		t.Fatalf("来源应该写别名，得到 %+v", got)
	}
}

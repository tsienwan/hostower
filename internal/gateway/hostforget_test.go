package gateway

import (
	"context"
	"testing"
)

// 删除主机后按名字记下的东西都清掉；名字是它前缀的别的主机（web-10）不受影响。
func TestForgetHost(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	for _, h := range []string{"web-1", "web-10"} {
		s.DB.Exec(`INSERT INTO known_hosts (host, key, added_at) VALUES (?, 'ssh-ed25519 AAAA', '2026-01-01T00:00:00Z')`, h)
		s.DB.Exec(`INSERT INTO metrics (host, res, ts, cpu) VALUES (?, 0, 1, 0.5)`, h)
		s.saveSetting(appPanelKey(h, "3x-ui"), `{"url":"https://example.com"}`)
	}
	cleared := s.forgetHost(ctx, "web-1")
	if len(cleared) != 3 {
		t.Fatalf("应清掉公钥、监控历史、面板地址：%v", cleared)
	}
	count := func(q string, args ...any) int {
		var n int
		s.DB.QueryRow(q, args...).Scan(&n)
		return n
	}
	for _, c := range []struct {
		host string
		want int
	}{{"web-1", 0}, {"web-10", 1}} {
		if n := count(`SELECT COUNT(*) FROM known_hosts WHERE host = ?`, c.host); n != c.want {
			t.Errorf("%s 的公钥：%d", c.host, n)
		}
		if n := count(`SELECT COUNT(*) FROM metrics WHERE host = ?`, c.host); n != c.want {
			t.Errorf("%s 的监控历史：%d", c.host, n)
		}
		if n := count(`SELECT COUNT(*) FROM settings WHERE key = ?`, appPanelKey(c.host, "3x-ui")); n != c.want {
			t.Errorf("%s 的面板地址：%d", c.host, n)
		}
	}
}

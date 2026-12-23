package auth

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

const (
	uaChromeWin = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36"
	uaSafariIOS = "Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Mobile/15E148 Safari/604.1"
)

func TestDevice(t *testing.T) {
	for ua, want := range map[string]string{
		uaChromeWin: "Chrome · Windows",
		uaSafariIOS: "Safari · iPhone",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36 Edg/140.0":                  "Edge · Windows",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Safari/605.1.15":                  "Safari · macOS",
		"Mozilla/5.0 (Linux; Android 16; SM-S938B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/29.0 Chrome/136.0 Mobile Safari/537.36": "Samsung Internet · Android",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/140.0 Mobile/15E148 Safari/604.1": "Chrome · iPhone",
		"Mozilla/5.0 (X11; Linux x86_64; rv:145.0) Gecko/20100101 Firefox/145.0":                                                                 "Firefox · Linux",
		"curl/8.15.0":                   "curl",
		"Mozilla/5.0 (Windows NT 10.0)": "Windows",
		"":                              "", "<script>": "",
	} {
		if got := Device(ua); got != want {
			t.Errorf("%.60s：得到 %q，应该是 %q", ua, got, want)
		}
	}
}

// login 开一个会话并记下来源，返回会话和“第一次出现”的判断。
func login(t *testing.T, s *Service, user string, c Client) (*Session, LoginSeen) {
	t.Helper()
	tok, err := s.newSession(user, MethodPassword)
	if err != nil {
		t.Fatal(err)
	}
	seen, err := s.NoteLogin(tok, c)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := s.Lookup(tok)
	if err != nil {
		t.Fatal(err)
	}
	return sess, seen
}

func ownerID(t *testing.T, s *Service) string {
	t.Helper()
	if _, err := s.EnsureOwner(""); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := s.db.QueryRow("SELECT id FROM users LIMIT 1").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestLoginSeen(t *testing.T) {
	s, _ := newService(t)
	u := ownerID(t, s)
	home := Client{IP: "192.0.2.5", Net: "192.0.2.0/24", UA: uaChromeWin}
	if _, seen := login(t, s, u, home); !seen.NewDevice || !seen.NewSource || seen.Device != "Chrome · Windows" {
		t.Fatalf("第一次登录：%+v", seen)
	}
	if _, seen := login(t, s, u, Client{IP: "192.0.2.99", Net: "192.0.2.0/24", UA: uaChromeWin}); seen.NewDevice || seen.NewSource {
		t.Fatalf("同一个网段、同一种设备：%+v", seen)
	}
	if _, seen := login(t, s, u, Client{IP: "198.51.100.7", Net: "198.51.100.0/24", UA: uaChromeWin}); seen.NewDevice || !seen.NewSource {
		t.Fatalf("只有地址是新的：%+v", seen)
	}
	if _, seen := login(t, s, u, Client{IP: "192.0.2.5", Net: "192.0.2.0/24", UA: uaSafariIOS}); !seen.NewDevice || seen.NewSource {
		t.Fatalf("只有设备是新的：%+v", seen)
	}
	if _, seen := login(t, s, u, Client{}); seen.NewDevice || seen.NewSource {
		t.Fatalf("认不出来的不下结论：%+v", seen)
	}
	// 很久没出现过的会忘掉。
	if _, err := s.db.Exec("UPDATE login_known SET last_seen = ? WHERE value = '192.0.2.0/24'", time.Now().Add(-knownKeep-time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, seen := login(t, s, u, home); !seen.NewSource || seen.NewDevice {
		t.Fatalf("过期的要重新算新的：%+v", seen)
	}
	for i := range knownMax + 5 {
		login(t, s, u, Client{IP: "x", Net: fmt.Sprintf("10.%d.%d.0/24", i/256, i%256), UA: uaChromeWin}) // hygiene:allow
	}
	var n int
	if s.db.QueryRow("SELECT COUNT(*) FROM login_known WHERE kind = 'net'").Scan(&n); n != knownMax {
		t.Fatalf("最多记 %d 个，得到 %d", knownMax, n)
	}
}

func TestSessionsAndEnd(t *testing.T) {
	s, _ := newService(t)
	u := ownerID(t, s)
	other, _ := login(t, s, u, Client{IP: "198.51.100.7", Net: "198.51.100.0/24", UA: uaSafariIOS})
	cur, _ := login(t, s, u, Client{IP: "192.0.2.5", Net: "192.0.2.0/24", UA: uaChromeWin})
	// 过期的不列。
	old, _ := login(t, s, u, Client{IP: "192.0.2.6"})
	s.db.Exec("UPDATE sessions SET expires_at = ? WHERE token_hash = ?", time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), old.TokenHash)

	list, err := s.Sessions(cur)
	if err != nil || len(list) != 2 {
		t.Fatalf("得到 %+v %v", list, err)
	}
	a, b := list[0], list[1]
	if !a.Current || a.Device != "Chrome · Windows" || a.IP != "192.0.2.5" || a.CreatedAt == 0 || a.SeenAt == 0 || a.ExpiresAt <= a.CreatedAt {
		t.Fatalf("当前这个要排最前：%+v", a)
	}
	if b.Current || b.Device != "Safari · iPhone" || b.Method != MethodPassword || len(b.ID) != 16 {
		t.Fatalf("另一个不对：%+v", b)
	}
	for _, id := range []string{"", "%", a.ID, other.TokenHash, strings.Repeat("0", 16)} {
		if err := s.EndSession(cur, id); !errors.Is(err, ErrNoSession) {
			t.Fatalf("%q 不该能退出：%v", id, err)
		}
	}
	stranger := &Session{User: &User{ID: "u_other"}, TokenHash: "x"}
	if err := s.EndSession(stranger, b.ID); !errors.Is(err, ErrNoSession) {
		t.Fatalf("别人的会话不能动：%v", err)
	}
	if err := s.EndSession(cur, b.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.Sessions(cur); len(list) != 1 || !list[0].Current {
		t.Fatalf("退出之后：%+v", list)
	}
}

func TestTouch(t *testing.T) {
	s, _ := newService(t)
	u := ownerID(t, s)
	tok, err := s.newSession(u, MethodPasskey)
	if err != nil {
		t.Fatal(err)
	}
	look := func() *Session {
		sess, err := s.Lookup(tok)
		if err != nil {
			t.Fatal(err)
		}
		return sess
	}
	home := Client{IP: "192.0.2.5", Net: "192.0.2.0/24", UA: uaChromeWin}
	// 升级之前就登录着的会话：第一次见到时补上来源，记成登录过的。
	s.Touch(look(), home)
	if v, _ := s.Sessions(look()); v[0].IP != "192.0.2.5" || v[0].Device != "Chrome · Windows" || v[0].SeenAt == 0 {
		t.Fatalf("没有补上来源：%+v", v)
	}
	if _, seen := login(t, s, u, home); seen.NewDevice || seen.NewSource {
		t.Fatalf("升级前就在用的设备不算新的：%+v", seen)
	}
	// 5 分钟以内不写库。
	away := Client{IP: "198.51.100.7", Net: "198.51.100.0/24", UA: uaChromeWin}
	s.Touch(look(), away)
	if v, _ := s.Sessions(look()); v[0].SeenIP != "192.0.2.5" {
		t.Fatalf("5 分钟以内不该写：%+v", v[0])
	}
	s.db.Exec("UPDATE sessions SET seen_at = ? WHERE token_hash = ?", time.Now().Add(-6*time.Minute).UTC().Format(time.RFC3339), hashToken(tok))
	s.Touch(look(), away)
	if v, _ := s.Sessions(look()); v[0].SeenIP != "198.51.100.7" || v[0].IP != "192.0.2.5" || time.Since(time.UnixMilli(v[0].SeenAt)) > time.Minute {
		t.Fatalf("最近使用没更新：%+v", v[0])
	}
	// 会话在新地址上用过，不等于从那里登录过：真的从那里登录时照样要说。
	if _, seen := login(t, s, u, away); !seen.NewSource {
		t.Fatalf("没登录过的地址要算新的：%+v", seen)
	}
}

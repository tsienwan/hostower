package auth

import (
	"encoding/base32"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// 三个网段：所有者平时用的，和两个没登录过的。
const (
	netHome  = "192.0.2.0/24"
	netAway  = "198.51.100.0/24"
	netOther = "203.0.113.0/24"
)

// ownerAt 建好所有者，从 netHome 登录一次并记下来源，返回会话和密码。
func ownerAt(t *testing.T) (*Service, *Session, string) {
	t.Helper()
	s, dir := newService(t)
	if _, err := s.EnsureOwner(""); err != nil {
		t.Fatal(err)
	}
	pw := readInitial(t, dir)
	tok, _, _, err := s.PasswordLogin("admin", pw, netHome)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.NoteLogin(tok, Client{IP: "192.0.2.5", Net: netHome}); err != nil {
		t.Fatal(err)
	}
	sess, err := s.Lookup(tok)
	if err != nil {
		t.Fatal(err)
	}
	return s, sess, pw
}

// waiting 报告这个错误是不是“失败太多，要等一会儿”。
func waiting(err error) bool {
	return err != nil && strings.Contains(err.Error(), "失败次数太多")
}

// 没登录的人在登录页输错多少次，都不能让已经登录的会话验证不了身份（不然所有者批不了 L2），
// 也不能把所有者挡在平时用的网段外面。没登录过的网段合用一份：来源再分散，能试的总次数也不变多。
func TestLockoutBySource(t *testing.T) {
	s, sess, pw := ownerAt(t)
	for i := range 5 {
		if _, _, _, err := s.PasswordLogin("admin", "wrong password!", []string{netAway, netOther}[i%2]); !errors.Is(err, ErrBadPassword) {
			t.Fatalf("第 %d 次输错：%v", i+1, err)
		}
	}
	for _, net := range []string{netAway, netOther, "2001:db8:1::/64", ""} {
		if _, _, _, err := s.PasswordLogin("admin", pw, net); !waiting(err) {
			t.Errorf("没登录过的网段 %q 应该要等：%v", net, err)
		}
	}
	if err := s.VerifyPassword(sess, pw); err != nil {
		t.Errorf("登录页上别人输错，已登录的会话应该照样能用密码验证身份：%v", err)
	}
	if _, _, _, err := s.PasswordLogin("admin", pw, netHome); err != nil {
		t.Errorf("登录过的网段应该照样能登录：%v", err)
	}
	// 登录过的网段也有自己的上限。
	for range 5 {
		s.PasswordLogin("admin", "wrong password!", netHome)
	}
	if _, _, _, err := s.PasswordLogin("admin", pw, netHome); !waiting(err) {
		t.Errorf("登录过的网段自己输错 5 次也要等：%v", err)
	}
	if err := s.VerifyPassword(sess, pw); err != nil {
		t.Errorf("同一个网段的登录页输错，也不影响已登录的会话：%v", err)
	}
}

// 动态码只有 6 位：验证身份、登录的第二步都要各自有上限，并且互不影响。
func TestLockoutTOTP(t *testing.T) {
	s, sess, pw := ownerAt(t)
	secret, _, err := s.TOTPBegin(sess)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	code := func() string { // 同一个码不能用两次，用例里每次都当成没用过
		s.db.Exec("UPDATE user_totp SET last_step = 0")
		return totpAt(raw, time.Now().Unix()/totpPeriod)
	}
	if err := s.TOTPFinish(sess, code()); err != nil {
		t.Fatal(err)
	}
	// 知道密码的人在第二步上乱猜：每张票最多 5 次，换一张票也要等。
	_, _, ticket, err := s.PasswordLogin("admin", pw, netAway)
	if err != nil {
		t.Fatal(err)
	}
	_, _, ticket2, _ := s.PasswordLogin("admin", pw, netOther)
	for range 5 {
		if _, _, err := s.PasswordTOTP(ticket, "12345"); !errors.Is(err, ErrBadCode) {
			t.Fatal(err)
		}
	}
	if _, _, err := s.PasswordTOTP(ticket2, code()); !waiting(err) {
		t.Errorf("没登录过的网段换一张票也要等：%v", err)
	}
	if err := s.VerifyTOTP(sess, code()); err != nil || !s.ConsumeReauth(sess) {
		t.Errorf("登录页上猜动态码，已登录的会话应该照样能验证身份、能批 L2：%v", err)
	}
	// 会话里自己输错 5 次照样要等，但不影响平时用的网段登录。
	for range 5 {
		if err := s.VerifyTOTP(sess, "12345"); !errors.Is(err, ErrBadCode) {
			t.Fatal(err)
		}
	}
	if err := s.VerifyTOTP(sess, code()); !waiting(err) {
		t.Errorf("会话里连续输错 5 次动态码应该要等：%v", err)
	}
	_, _, ticket3, err := s.PasswordLogin("admin", pw, netHome)
	if err != nil {
		t.Fatalf("会话里输错不影响登录：%v", err)
	}
	if _, _, err := s.PasswordTOTP(ticket3, code()); err != nil {
		t.Errorf("会话里输错不影响登录：%v", err)
	}
}

// 算哈希的名额占满时，等一会儿还拿不到就说忙，不算输错；别处把名额占满，不影响登录过的网段和已登录的会话。
func TestHashSlots(t *testing.T) {
	s, sess, pw := ownerAt(t)
	defer func(d time.Duration) { hashWait = d }(hashWait)
	hashWait = 50 * time.Millisecond

	strangerHash <- struct{}{}
	for range 6 {
		for _, name := range []string{"admin", "nobody"} {
			if _, _, _, err := s.PasswordLogin(name, pw, netAway); !errors.Is(err, ErrBusy) {
				t.Errorf("名额占满时，%s 应该得到“忙”：%v", name, err)
			}
		}
	}
	if _, _, _, err := s.PasswordLogin("admin", pw, netHome); err != nil {
		t.Errorf("别处占满名额，登录过的网段应该照样能登录：%v", err)
	}
	if err := s.VerifyPassword(sess, pw); err != nil {
		t.Errorf("别处占满名额，已登录的会话应该照样能验证：%v", err)
	}
	<-strangerHash
	if _, _, _, err := s.PasswordLogin("admin", pw, netAway); err != nil {
		t.Errorf("名额空出来就能登录，刚才的“忙”不算输错：%v", err)
	}

	ownerHash <- struct{}{}
	if _, _, _, err := s.PasswordLogin("admin", pw, netHome); !errors.Is(err, ErrBusy) {
		t.Errorf("登录过的网段也只有一个名额：%v", err)
	}
	if err := s.VerifyPassword(sess, pw); !errors.Is(err, ErrBusy) {
		t.Errorf("验证身份也要拿名额：%v", err)
	}
	<-ownerHash
}

// 一口气同时发很多个，也只能试 5 次：排队等名额的，轮到时要再看一次是不是已经要等了。
func TestLockoutBurst(t *testing.T) {
	s, _, _ := ownerAt(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	tried := 0
	for range 20 {
		wg.Go(func() {
			if _, _, _, err := s.PasswordLogin("admin", "wrong password!", netAway); errors.Is(err, ErrBadPassword) {
				mu.Lock()
				tried++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if tried != 5 {
		t.Fatalf("同时发 20 个，应该只试了 5 次，实际 %d 次", tried)
	}
}

// 动态码也一样：同时发很多个，只有 5 个真的比对。会话里验证身份和登录第二步各测一遍。
func TestLockoutBurstTOTP(t *testing.T) {
	s, sess, pw := ownerAt(t)
	secret, _, err := s.TOTPBegin(sess)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err := s.TOTPFinish(sess, totpAt(raw, time.Now().Unix()/totpPeriod)); err != nil {
		t.Fatal(err)
	}
	var tickets []string
	for range 20 {
		_, _, ticket, err := s.PasswordLogin("admin", pw, netAway)
		if err != nil {
			t.Fatal(err)
		}
		tickets = append(tickets, ticket)
	}
	for name, try := range map[string]func(i int) error{
		"验证身份": func(int) error { return s.VerifyTOTP(sess, "12345") },
		"登录第二步": func(i int) error {
			_, _, err := s.PasswordTOTP(tickets[i], "12345")
			return err
		},
	} {
		var wg sync.WaitGroup
		var tried atomic.Int64
		start := make(chan struct{})
		for i := range tickets {
			wg.Go(func() {
				<-start
				if errors.Is(try(i), ErrBadCode) {
					tried.Add(1)
				}
			})
		}
		close(start)
		wg.Wait()
		if tried.Load() != 5 {
			t.Errorf("%s：同时发 20 个，应该只比对 5 次，实际 %d 次", name, tried.Load())
		}
	}
}

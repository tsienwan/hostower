package socks5

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/netip"
	"strconv"
	"testing"
	"time"
)

// start 起一个代理和一个回显服务，都在本机回环地址上（测试不碰外网）。
func start(t *testing.T, s *Server) (proxy, echo string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	pl, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve(ctx, pl)
	el, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { el.Close() })
	go func() {
		for {
			c, err := el.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()
	return pl.Addr().String(), el.Addr().String()
}

// connect 走一遍握手，返回连接和 CONNECT 的回复码（认证失败时回复码是 0xff）。
func connect(t *testing.T, proxy, user, pass, host string, port int) (net.Conn, byte) {
	t.Helper()
	c, err := net.DialTimeout("tcp", proxy, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c.SetDeadline(time.Now().Add(5 * time.Second))
	r := bufio.NewReader(c)
	c.Write([]byte{5, 1, 2})
	b := make([]byte, 2)
	if _, err := io.ReadFull(r, b); err != nil || b[1] != 2 {
		t.Fatalf("认证方式协商不对：%v %v", b, err)
	}
	req := []byte{1, byte(len(user))}
	req = append(req, user...)
	req = append(req, byte(len(pass)))
	req = append(req, pass...)
	c.Write(req)
	if _, err := io.ReadFull(r, b); err != nil {
		t.Fatal(err)
	}
	if b[1] != 0 {
		return c, 0xff
	}
	msg := []byte{5, 1, 0}
	if ip, err := netip.ParseAddr(host); err == nil && ip.Is4() {
		a := ip.As4()
		msg = append(append(msg, 1), a[:]...)
	} else {
		msg = append(append(msg, 3, byte(len(host))), host...)
	}
	msg = append(msg, byte(port>>8), byte(port))
	c.Write(msg)
	head := make([]byte, 4)
	if _, err := io.ReadFull(r, head); err != nil {
		t.Fatal(err)
	}
	n := 4
	if head[3] == 4 {
		n = 16
	}
	io.ReadFull(r, make([]byte, n+2))
	return c, head[1]
}

func hostPort(t *testing.T, addr string) (string, int) {
	h, p, _ := net.SplitHostPort(addr)
	n, _ := strconv.Atoi(p)
	return h, n
}

func TestConnect(t *testing.T) {
	proxy, echo := start(t, &Server{User: "proxy", Password: "secret", AllowPrivate: true})
	h, p := hostPort(t, echo)
	for _, host := range []string{h, "localhost"} {
		c, code := connect(t, proxy, "proxy", "secret", host, p)
		if code != repSuccess {
			t.Fatalf("%s：应连上，回复码 %d", host, code)
		}
		c.Write([]byte("ping"))
		got := make([]byte, 4)
		if _, err := io.ReadFull(c, got); err != nil || string(got) != "ping" {
			t.Fatalf("%s：转发不对：%q %v", host, got, err)
		}
		c.Close()
	}
}

func TestWrongPassword(t *testing.T) {
	proxy, echo := start(t, &Server{User: "proxy", Password: "secret", AllowPrivate: true})
	h, p := hostPort(t, echo)
	for _, up := range [][2]string{{"proxy", "wrong"}, {"other", "secret"}, {"", ""}} {
		c, code := connect(t, proxy, up[0], up[1], h, p)
		c.Close()
		if code != 0xff {
			t.Fatalf("用户名或密码不对（%q）也通过了认证", up[0])
		}
	}
}

func TestNoAuthRejected(t *testing.T) {
	proxy, _ := start(t, &Server{User: "proxy", Password: "secret"})
	c, err := net.Dial("tcp", proxy)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	c.Write([]byte{5, 1, 0}) // 只提供“免认证”
	b := make([]byte, 2)
	if _, err := io.ReadFull(c, b); err != nil || b[1] != methodNoAcceptable {
		t.Fatalf("不带认证应被拒绝：%v %v", b, err)
	}
}

// 默认不让经代理连回环和内网：直接写 IP、写域名都拦得住。
func TestPrivateDenied(t *testing.T) {
	proxy, echo := start(t, &Server{User: "proxy", Password: "secret"})
	h, p := hostPort(t, echo)
	for _, host := range []string{h, "localhost"} {
		c, code := connect(t, proxy, "proxy", "secret", host, p)
		c.Close()
		if code != repNotAllowed {
			t.Fatalf("%s：应拒绝连回环地址，回复码 %d", host, code)
		}
	}
}

func TestUnsupportedCommand(t *testing.T) {
	proxy, _ := start(t, &Server{User: "proxy", Password: "secret"})
	c, err := net.Dial("tcp", proxy)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	c.Write([]byte{5, 1, 2, 1, 5, 'p', 'r', 'o', 'x', 'y', 6, 's', 'e', 'c', 'r', 'e', 't'})
	b := make([]byte, 4)
	io.ReadFull(c, b)
	c.Write([]byte{5, 3, 0, 1, 192, 0, 2, 1, 0, 53}) // UDP ASSOCIATE
	r := make([]byte, 2)
	if _, err := io.ReadFull(c, r); err != nil || r[1] != repCmdUnsupported {
		t.Fatalf("UDP ASSOCIATE 应回复不支持：%v %v", r, err)
	}
}

func TestHandshakeTimeout(t *testing.T) {
	proxy, _ := start(t, &Server{User: "proxy", Password: "secret", HandshakeTimeout: 200 * time.Millisecond})
	c, err := net.Dial("tcp", proxy)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("握手超时后应断开，得到 %v", err)
	}
}

func TestPublic(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1": false, "10.1.2.3": false, "172.16.0.1": false, "192.168.1.1": false, // hygiene:allow 内网网段的例子
		"169.254.1.1": false, "100.100.1.1": false, "0.0.0.0": false, "::1": false, "fe80::1": false, "fd00::1": false, // hygiene:allow 内网网段的例子
		"::ffff:127.0.0.1": false, "224.0.0.1": false, // hygiene:allow 组播地址的例子
		"192.0.2.10": true, "203.0.113.5": true, "2001:db8::1": true,
	}
	for s, want := range cases {
		if got := Public(netip.MustParseAddr(s)); got != want {
			t.Errorf("Public(%s) = %v，应为 %v", s, got, want)
		}
	}
}

func TestEmptyCredentials(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	defer l.Close()
	if err := (&Server{}).Serve(context.Background(), l); err == nil {
		t.Fatal("没有用户名和密码不应启动")
	}
}

// 只认来源地址：不用密码，但只有允许的地址连得上。
func TestSourceOnly(t *testing.T) {
	loop := netip.MustParsePrefix("127.0.0.0/8")
	proxy, echo := start(t, &Server{SourceOnly: true, Allowed: []netip.Prefix{loop}, AllowPrivate: true})
	h, p := hostPort(t, echo)
	c, err := net.Dial("tcp", proxy)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	r := bufio.NewReader(c)
	c.Write([]byte{5, 1, 0})
	b := make([]byte, 2)
	if _, err := io.ReadFull(r, b); err != nil || b[1] != methodNoAuth {
		t.Fatalf("允许的来源应能免认证：%v %v", b, err)
	}
	ip := netip.MustParseAddr(h).As4()
	c.Write(append(append([]byte{5, 1, 0, 1}, ip[:]...), byte(p>>8), byte(p)))
	head := make([]byte, 10)
	if _, err := io.ReadFull(r, head); err != nil || head[1] != repSuccess {
		t.Fatalf("应连上目标：%v %v", head, err)
	}
	c.Write([]byte("hi"))
	got := make([]byte, 2)
	if _, err := io.ReadFull(r, got); err != nil || string(got) != "hi" {
		t.Fatalf("转发不对：%q %v", got, err)
	}
}

func TestSourceNotAllowed(t *testing.T) {
	other := netip.MustParsePrefix("192.0.2.0/24")
	for _, s := range []*Server{
		{SourceOnly: true, Allowed: []netip.Prefix{other}},
		{User: "proxy", Password: "secret", Allowed: []netip.Prefix{other}},
	} {
		proxy, _ := start(t, s)
		c, err := net.Dial("tcp", proxy)
		if err != nil {
			t.Fatal(err)
		}
		c.SetDeadline(time.Now().Add(3 * time.Second))
		c.Write([]byte{5, 2, 0, 2})
		if _, err := c.Read(make([]byte, 2)); err == nil {
			t.Fatal("不在允许范围里的来源应被直接断开")
		}
		c.Close()
	}
}

func TestSourceOnlyNeedsAllowed(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	defer l.Close()
	if err := (&Server{SourceOnly: true}).Serve(context.Background(), l); err == nil {
		t.Fatal("只认来源地址又没设允许的地址，不应启动")
	}
}

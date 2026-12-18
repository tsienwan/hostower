// Package socks5 是应用目录里“SOCKS5 代理”用的代理服务：只做 RFC 1928 的 CONNECT，
// 必须用 RFC 1929 的用户名和密码认证。思路参照 microsocks 和 go-socks5，只用标准库。
//
// 和常见实现不同的地方：
//   - 免认证只在限定了来源地址时才能打开（SourceOnly），不支持 BIND 和 UDP ASSOCIATE；
//   - 默认不让客户端经代理连回环、内网、链路本地这类地址（按解析出来的真实地址判断，域名绕不过去），
//     免得代理被拿来进入隧道内网或这台主机上只对本机开放的服务；
//   - 握手有超时，连接数有上限，日志里不出现用户名、密码和目标地址。
package socks5

import (
	"bufio"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"syscall"
	"time"
)

const (
	version5 = 0x05

	methodNoAuth       = 0x00
	methodUserPass     = 0x02
	methodNoAcceptable = 0xff

	cmdConnect = 0x01

	atypIPv4   = 0x01
	atypDomain = 0x03
	atypIPv6   = 0x04

	repSuccess         = 0x00
	repFailure         = 0x01
	repNotAllowed      = 0x02
	repNetUnreachable  = 0x03
	repHostUnreachable = 0x04
	repRefused         = 0x05
	repTTLExpired      = 0x06
	repCmdUnsupported  = 0x07
	repAtypUnsupported = 0x08
)

// ErrDenied 表示目标地址不允许经代理访问。
var ErrDenied = errors.New("目标地址不允许经代理访问")

// Server 是一个 SOCKS5 代理。
type Server struct {
	User, Password string
	// Allowed 非空时只接受来自这些地址的连接（按 TCP 连接的来源地址判断），别的连上来直接断开。
	Allowed []netip.Prefix
	// SourceOnly 为 true 时不要求用户名和密码，只认来源地址：必须同时设了 Allowed。
	// 客户端要是提供了用户名和密码，照样核对（设了的话）。
	SourceOnly bool
	// AllowPrivate 为 true 时允许连回环、内网、链路本地这类地址（默认不允许）。
	AllowPrivate bool
	// HandshakeTimeout 是认证和读请求的时限，默认 15 秒。
	HandshakeTimeout time.Duration
	// DialTimeout 是连目标的时限，默认 15 秒。
	DialTimeout time.Duration
	// MaxConns 是同时处理的连接数上限，默认 1024；超出的直接断开。
	MaxConns int
	// Logf 记录出错的情况（不含用户名、密码和目标地址）；为空时不记。
	Logf func(format string, args ...any)

	once sync.Once
	sem  chan struct{}
}

func (s *Server) init() {
	s.once.Do(func() {
		if s.HandshakeTimeout <= 0 {
			s.HandshakeTimeout = 15 * time.Second
		}
		if s.DialTimeout <= 0 {
			s.DialTimeout = 15 * time.Second
		}
		if s.MaxConns <= 0 {
			s.MaxConns = 1024
		}
		s.sem = make(chan struct{}, s.MaxConns)
	})
}

func (s *Server) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
	}
}

// Serve 在 l 上接受连接，直到 ctx 结束或 l 出错。
func (s *Server) Serve(ctx context.Context, l net.Listener) error {
	if s.SourceOnly {
		if len(s.Allowed) == 0 {
			return errors.New("只认来源地址时必须设置允许连接的地址")
		}
	} else if s.User == "" || s.Password == "" {
		return errors.New("必须设置用户名和密码")
	}
	s.init()
	go func() {
		<-ctx.Done()
		l.Close()
	}()
	for {
		c, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			return err
		}
		select {
		case s.sem <- struct{}{}:
		default:
			s.logf("连接数到了上限 %d，断开新连接", s.MaxConns)
			c.Close()
			continue
		}
		if !s.allowed(c.RemoteAddr()) {
			<-s.sem
			c.Close()
			continue
		}
		go func() {
			defer func() { <-s.sem }()
			s.handle(ctx, c)
		}()
	}
}

func (s *Server) handle(ctx context.Context, c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(s.HandshakeTimeout))
	br := bufio.NewReader(c)
	if err := s.auth(br, c); err != nil {
		return
	}
	host, port, err := readRequest(br, c)
	if err != nil {
		return
	}
	target, err := s.dial(ctx, host, port)
	if err != nil {
		reply(c, replyCode(err), nil)
		if !errors.Is(err, ErrDenied) {
			s.logf("连接目标失败：%v", errorKind(err))
		}
		return
	}
	defer target.Close()
	local, _ := target.LocalAddr().(*net.TCPAddr)
	if err := reply(c, repSuccess, local); err != nil {
		return
	}
	c.SetDeadline(time.Time{})
	// 握手时可能多读进缓冲区的数据（客户端不等回复就发了）先转出去。
	if n := br.Buffered(); n > 0 {
		buf, _ := br.Peek(n)
		if _, err := target.Write(buf); err != nil {
			return
		}
	}
	pipe(c, target)
}

// allowed 判断来源地址在不在允许的范围里；没限定时都允许。
func (s *Server) allowed(a net.Addr) bool {
	if len(s.Allowed) == 0 {
		return true
	}
	ap, err := netip.ParseAddrPort(a.String())
	if err != nil {
		return false
	}
	ip := ap.Addr().Unmap()
	for _, p := range s.Allowed {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// auth 协商认证方式并校验用户名和密码。
func (s *Server) auth(r *bufio.Reader, w io.Writer) error {
	head := make([]byte, 2)
	if _, err := io.ReadFull(r, head); err != nil {
		return err
	}
	if head[0] != version5 || head[1] == 0 {
		return errors.New("不是 SOCKS5")
	}
	methods := make([]byte, head[1])
	if _, err := io.ReadFull(r, methods); err != nil {
		return err
	}
	ok, noAuth := false, false
	for _, m := range methods {
		switch m {
		case methodUserPass:
			ok = ok || s.User != ""
		case methodNoAuth:
			noAuth = s.SourceOnly
		}
	}
	if noAuth && !ok {
		_, err := w.Write([]byte{version5, methodNoAuth})
		return err
	}
	if !ok {
		w.Write([]byte{version5, methodNoAcceptable})
		return errors.New("客户端不支持用户名密码认证")
	}
	if _, err := w.Write([]byte{version5, methodUserPass}); err != nil {
		return err
	}
	// RFC 1929：VER(1) ULEN(1) UNAME PLEN(1) PASSWD
	ver, err := r.ReadByte()
	if err != nil || ver != 0x01 {
		return errors.New("认证请求格式不对")
	}
	user, err := readShort(r)
	if err != nil {
		return err
	}
	pass, err := readShort(r)
	if err != nil {
		return err
	}
	userOK := subtle.ConstantTimeCompare(user, []byte(s.User))
	passOK := subtle.ConstantTimeCompare(pass, []byte(s.Password))
	if userOK&passOK != 1 {
		w.Write([]byte{0x01, 0x01})
		time.Sleep(200 * time.Millisecond) // 让逐个试密码慢一点
		return errors.New("用户名或密码不对")
	}
	_, err = w.Write([]byte{0x01, 0x00})
	return err
}

func readShort(r *bufio.Reader) ([]byte, error) {
	n, err := r.ReadByte()
	if err != nil {
		return nil, err
	}
	b := make([]byte, n)
	_, err = io.ReadFull(r, b)
	return b, err
}

// readRequest 读 CONNECT 请求，返回目标主机（IP 或域名）和端口。不支持的请求会先回复错误。
func readRequest(r *bufio.Reader, w io.Writer) (string, int, error) {
	head := make([]byte, 4)
	if _, err := io.ReadFull(r, head); err != nil {
		return "", 0, err
	}
	if head[0] != version5 {
		return "", 0, errors.New("不是 SOCKS5")
	}
	if head[1] != cmdConnect {
		reply(w, repCmdUnsupported, nil)
		return "", 0, errors.New("只支持 CONNECT")
	}
	var host string
	switch head[3] {
	case atypIPv4, atypIPv6:
		n := 4
		if head[3] == atypIPv6 {
			n = 16
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(r, b); err != nil {
			return "", 0, err
		}
		host = net.IP(b).String()
	case atypDomain:
		b, err := readShort(r)
		if err != nil {
			return "", 0, err
		}
		if len(b) == 0 {
			reply(w, repAtypUnsupported, nil)
			return "", 0, errors.New("域名是空的")
		}
		host = string(b)
	default:
		reply(w, repAtypUnsupported, nil)
		return "", 0, errors.New("不支持的地址类型")
	}
	pb := make([]byte, 2)
	if _, err := io.ReadFull(r, pb); err != nil {
		return "", 0, err
	}
	return host, int(pb[0])<<8 | int(pb[1]), nil
}

// dial 连目标。域名在这里解析（socks5h）；不允许的地址在真正连之前、按解析出来的地址拦下。
func (s *Server) dial(ctx context.Context, host string, port int) (net.Conn, error) {
	d := net.Dialer{Timeout: s.DialTimeout, KeepAlive: 30 * time.Second}
	if !s.AllowPrivate {
		d.Control = func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !Public(ap.Addr()) {
				return ErrDenied
			}
			return nil
		}
	}
	return d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
}

// Public 判断一个地址是不是公网地址：回环、内网、链路本地、运营商级 NAT、组播、未指定这些都不是。
func Public(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsMulticast() || a.IsUnspecified() || a.IsInterfaceLocalMulticast() {
		return false
	}
	for _, p := range nonPublic {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// nonPublic 是 netip 没覆盖到、也不该经代理访问的网段。
var nonPublic = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),     // hygiene:allow 保留网段
	netip.MustParsePrefix("100.64.0.0/10"), // 运营商级 NAT，也是 Tailscale 的地址 hygiene:allow 网段说明
	netip.MustParsePrefix("192.0.0.0/24"),  // hygiene:allow 保留网段
	netip.MustParsePrefix("198.18.0.0/15"), // hygiene:allow 基准测试网段
	netip.MustParsePrefix("240.0.0.0/4"),   // hygiene:allow 保留网段
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
}

func replyCode(err error) byte {
	if errors.Is(err, ErrDenied) {
		return repNotAllowed
	}
	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		return repRefused
	case errors.Is(err, syscall.ENETUNREACH):
		return repNetUnreachable
	case errors.Is(err, syscall.EHOSTUNREACH):
		return repHostUnreachable
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return repHostUnreachable
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return repTTLExpired
	}
	return repFailure
}

// errorKind 只说是哪一类错误，不带目标地址。
func errorKind(err error) string {
	switch replyCode(err) {
	case repRefused:
		return "对方拒绝连接"
	case repNetUnreachable:
		return "网络不可达"
	case repHostUnreachable:
		return "主机不可达或域名解析失败"
	case repTTLExpired:
		return "超时"
	}
	return "其他错误"
}

func reply(w io.Writer, code byte, bound *net.TCPAddr) error {
	b := []byte{version5, code, 0x00, atypIPv4, 0, 0, 0, 0, 0, 0}
	if bound != nil {
		if ip4 := bound.IP.To4(); ip4 != nil {
			copy(b[4:8], ip4)
		} else if ip16 := bound.IP.To16(); ip16 != nil {
			b = append([]byte{version5, code, 0x00, atypIPv6}, ip16...)
			b = append(b, 0, 0)
		}
		b[len(b)-2], b[len(b)-1] = byte(bound.Port>>8), byte(bound.Port)
	}
	_, err := w.Write(b)
	return err
}

// pipe 双向转发，一边读完就关掉另一边的写方向，两边都结束才返回。
func pipe(a, b net.Conn) {
	var wg sync.WaitGroup
	cp := func(dst, src net.Conn) {
		defer wg.Done()
		io.Copy(dst, src)
		if tc, ok := dst.(*net.TCPConn); ok {
			tc.CloseWrite()
		} else {
			dst.Close()
		}
	}
	wg.Add(2)
	go cp(a, b)
	go cp(b, a)
	wg.Wait()
}

// String 给日志用：说清楚认证方式和允许的来源，不带用户名和密码。
func (s *Server) String() string {
	auth := "password"
	if s.SourceOnly {
		auth = "source-ip"
	}
	return fmt.Sprintf("socks5(auth=%s, allowed=%v, allowPrivate=%t)", auth, s.Allowed, s.AllowPrivate)
}

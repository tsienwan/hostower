package gateway

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/tsienwan/hostower/internal/i18n"
	"github.com/tsienwan/hostower/internal/speedtest"
)

// 泄露检测：看正在用面板的这台设备，有没有在代理之外露出真实的网络位置。
//
// 时区和语言是浏览器自己读的，不经过面板。面板只做两件事：
//   - 报告它从连接上看到的来源地址（和“这台设备”测速一样，不接受请求里自报的地址）；
//   - 临时开一个只回应 STUN 绑定请求的 UDP 端口：浏览器的 WebRTC 向它问“我的公网地址是什么”，
//     如果答案和上面的来源地址不一样，说明 WebRTC 绕过了代理。
//
// 这个端口平时不开：登录用户点“开始检测”时才打开，最多开 leakWindow 这么久，到时间自己关。
// 它不读写任何东西、不触达主机，只把对方的地址原样告诉对方；回应比请求最多大 24 字节，
// 而且每个来源、每个窗口都有次数上限，拿它放大流量没有意义。

const (
	// LeakSTUNPort 是 STUN 的标准端口。
	LeakSTUNPort = 3478
	leakWindow   = 60 * time.Second
	// stunPerSource 是一个检测窗口里给同一个来源地址回应的次数上限（浏览器一次检测只发几个）。
	stunPerSource = 20
	// stunMaxSources 是一个检测窗口里最多记下几个来源地址。
	stunMaxSources = 16
)

const stunMagic = 0x2112A442

// stunServer 是一个只在检测期间打开的 STUN 服务。零值可用。
type stunServer struct {
	mu    sync.Mutex
	conn  net.PacketConn
	until time.Time
	count map[string]int // 来源地址 → 这个窗口里回应过几次
	seen  []string       // 按先后记下的来源地址（不带端口）
}

// open 打开（或延长）检测窗口，并清掉上一次记下的来源。host 为空时监听所有地址。
func (st *stunServer) open(host string, port int, d time.Duration) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.conn == nil {
		c, err := net.ListenPacket("udp", net.JoinHostPort(host, strconv.Itoa(port)))
		if err != nil {
			return err
		}
		st.conn = c
		go st.serve(c)
	}
	st.until = time.Now().Add(d)
	st.count = map[string]int{}
	st.seen = nil
	return nil
}

// sources 是这个窗口里发过 STUN 请求的来源地址。
func (st *stunServer) sources() []string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return append([]string{}, st.seen...)
}

func (st *stunServer) serve(c net.PacketConn) {
	buf := make([]byte, 1500)
	for {
		st.mu.Lock()
		until := st.until
		st.mu.Unlock()
		c.SetReadDeadline(until)
		n, addr, err := c.ReadFrom(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				st.mu.Lock()
				if time.Now().Before(st.until) { // 刚被延长了
					st.mu.Unlock()
					continue
				}
				st.conn = nil
				st.mu.Unlock()
				c.Close()
				return
			}
			st.mu.Lock()
			st.conn = nil
			st.mu.Unlock()
			c.Close()
			return
		}
		ua, ok := addr.(*net.UDPAddr)
		if !ok || !st.allow(ua.IP) {
			continue
		}
		if resp := stunReply(buf[:n], ua); resp != nil {
			c.WriteTo(resp, addr)
		}
	}
}

// allow 记下来源并检查次数上限。
func (st *stunServer) allow(ip net.IP) bool {
	key := ip.String()
	if v4 := ip.To4(); v4 != nil {
		key = v4.String()
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.count == nil {
		st.count = map[string]int{}
	}
	if _, ok := st.count[key]; !ok {
		if len(st.seen) >= stunMaxSources {
			return false
		}
		st.seen = append(st.seen, key)
	}
	st.count[key]++
	return st.count[key] <= stunPerSource
}

// stunReply 对一个 STUN 绑定请求（RFC 5389）回一个只带 XOR-MAPPED-ADDRESS 的成功响应；别的一律不回。
func stunReply(req []byte, from *net.UDPAddr) []byte {
	if len(req) < 20 || req[0]&0xC0 != 0 || binary.BigEndian.Uint16(req[0:2]) != 0x0001 ||
		binary.BigEndian.Uint32(req[4:8]) != stunMagic {
		return nil
	}
	if l := int(binary.BigEndian.Uint16(req[2:4])); l%4 != 0 || 20+l != len(req) {
		return nil
	}
	ip, family := from.IP.To4(), byte(1)
	if ip == nil {
		ip, family = from.IP.To16(), 2
	}
	if ip == nil {
		return nil
	}
	attr := make([]byte, 4+len(ip))
	attr[1] = family
	binary.BigEndian.PutUint16(attr[2:4], uint16(from.Port)^uint16(stunMagic>>16))
	key := make([]byte, 16)
	binary.BigEndian.PutUint32(key, stunMagic)
	copy(key[4:], req[8:20]) // IPv6 用魔数加事务号做异或
	for i := range ip {
		attr[4+i] = ip[i] ^ key[i]
	}
	resp := make([]byte, 20, 20+4+len(attr))
	binary.BigEndian.PutUint16(resp[0:2], 0x0101)
	binary.BigEndian.PutUint16(resp[2:4], uint16(4+len(attr)))
	copy(resp[4:20], req[4:20]) // 魔数和事务号原样带回
	resp = binary.BigEndian.AppendUint16(resp, 0x0020)
	resp = binary.BigEndian.AppendUint16(resp, uint16(len(attr)))
	return append(resp, attr...)
}

// leakStart 打开 STUN 端口，告诉页面面板看到的来源地址和端口号。
func (s *Server) leakStart(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"ip": s.clientIP(r), "port": LeakSTUNPort, "seconds": int(leakWindow / time.Second),
		"proxy": s.TrustProxy, "container": selfContainer() != "", "geo": s.Speedtest != nil && s.Speedtest.GeoEnabled()}
	host := ""
	if s.Dev {
		host = "127.0.0.1" // 开发模式只能监听本机
	}
	if err := s.stun.open(host, LeakSTUNPort, leakWindow); err != nil {
		out["stunError"] = err.Error() // 系统给的原文，页面上套进“打不开 UDP 端口”的说明里
	}
	writeJSON(w, 200, out)
}

// leakResult 报告这次检测里 STUN 收到了哪些来源，连同面板看到的来源地址一起查地区（所有者关掉了地区查询时不查）。
func (s *Server) leakResult(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	src := s.stun.sources()
	out := map[string]any{"ip": ip, "sources": src}
	if s.Speedtest != nil && s.Speedtest.GeoEnabled() {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		geo, err := s.Speedtest.Geo(ctx, append([]string{ip}, src...), i18n.Get(r.URL.Query().Get("lang")).Geo)
		out["geo"] = geo
		out["service"] = speedtest.GeoService
		if err != nil {
			out["geoError"] = err.Error()
		}
	}
	writeJSON(w, 200, out)
}

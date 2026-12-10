package gateway

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tsienwan/hostower/internal/i18n"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/speedtest"
)

// DNS 泄露检测：看一台设备（或一台主机）的域名查询最后是从哪个解析器发出去的。
//
// 做法和公开的 DNS 泄露检测网站一样：所有者把一个子域名（比如 dnscheck.example.com）用 NS 记录指到面板，
// 面板就是这个子域名的权威 DNS。检测时让对方去解析这个子域名下一个随机的名字，
// 哪个解析器来问面板，对方用的就是哪个解析器。
//
// 这个端口平时不开：登录用户点“开始检测”时才打开，最多开 leakWindow 这么久，到时间自己关。
// 它只回答所有者设的那个子域名下的名字，而且一律回“没有记录”（不带任何地址）；别的名字不回应。
// 它不读写任何东西；回应只比请求多一条 SOA 记录（47 字节），每个来源、每个窗口都有次数上限，拿它放大流量没有意义。
// 所有者没设子域名时，这一项不存在，端口也永远不开。

const (
	leakDNSKey = "leak.dns"
	// dnsPerSource 是一个检测窗口里给同一个来源回应的次数上限（解析器会分 A、AAAA 各问几次）。
	dnsPerSource = 40
	// dnsMaxSources 是一个检测窗口里最多回应几个不同的来源。
	dnsMaxSources = 64
	// dnsMaxResolvers 是一次检测最多记下几个解析器。
	dnsMaxResolvers = 16
	// dnsMaxIDs 是一个检测窗口里最多同时有几次检测。
	dnsMaxIDs = 32
)

// leakDNSConfig 是所有者的设置。Zone 为空表示没开。
type leakDNSConfig struct {
	Zone string `json:"zone"`
	Port int    `json:"port"`
}

var dnsZoneRe = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,24}$`)

func (c leakDNSConfig) validate() (leakDNSConfig, error) {
	c.Zone = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(c.Zone), "."))
	if c.Zone == "" {
		return leakDNSConfig{}, nil
	}
	if len(c.Zone) > 200 || !dnsZoneRe.MatchString(c.Zone) {
		return c, errors.New("子域名写得不对，要像 dnscheck.example.com 这样")
	}
	if c.Port == 0 {
		c.Port = 53
	}
	if c.Port < 1 || c.Port > 65535 {
		return c, errors.New("端口要在 1 到 65535 之间")
	}
	return c, nil
}

func (s *Server) leakDNSLoad() leakDNSConfig {
	var v string
	var c leakDNSConfig
	if s.DB == nil || s.DB.QueryRow("SELECT value FROM settings WHERE key = ?", leakDNSKey).Scan(&v) != nil {
		return c
	}
	json.Unmarshal([]byte(v), &c)
	return c
}

// dnsServer 是只在检测期间打开的权威 DNS。零值可用。
type dnsServer struct {
	mu    sync.Mutex
	conn  net.PacketConn
	addr  string
	zone  string
	until time.Time
	count map[string]int      // 来源地址 → 这个窗口里回应过几次
	ids   map[string][]string // 检测编号 → 来问过的解析器（按先后）
}

// open 打开（或延长）检测窗口，登记一次新的检测并返回它的编号。host 为空时监听所有地址。
func (d *dnsServer) open(host string, c leakDNSConfig, dur time.Duration) (string, error) {
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	id := hex.EncodeToString(raw)
	addr := net.JoinHostPort(host, strconv.Itoa(c.Port))
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn != nil && d.addr != addr { // 所有者改了端口
		d.conn.Close()
		d.conn = nil
	}
	if d.conn == nil {
		pc, err := net.ListenPacket("udp", addr)
		if err != nil {
			return "", err
		}
		d.conn, d.addr = pc, addr
		d.count, d.ids = map[string]int{}, map[string][]string{}
		go d.serve(pc)
	}
	if len(d.ids) >= dnsMaxIDs {
		d.ids = map[string][]string{}
	}
	d.zone = c.Zone
	d.until = time.Now().Add(dur)
	d.ids[id] = nil
	return id, nil
}

// resolvers 是这次检测里来问过的解析器地址。
func (d *dnsServer) resolvers(id string) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string{}, d.ids[id]...)
}

func (d *dnsServer) serve(c net.PacketConn) {
	buf := make([]byte, 1500)
	for {
		d.mu.Lock()
		until := d.until
		d.mu.Unlock()
		c.SetReadDeadline(until)
		n, addr, err := c.ReadFrom(buf)
		if err != nil {
			d.mu.Lock()
			var ne net.Error
			if d.conn == c && errors.As(err, &ne) && ne.Timeout() && time.Now().Before(d.until) { // 刚被延长了
				d.mu.Unlock()
				continue
			}
			if d.conn == c {
				d.conn, d.count, d.ids = nil, nil, nil
			}
			d.mu.Unlock()
			c.Close()
			return
		}
		ua, ok := addr.(*net.UDPAddr)
		if !ok {
			continue
		}
		if resp := d.reply(buf[:n], ua.IP); resp != nil {
			c.WriteTo(resp, addr)
		}
	}
}

// dnsQuestion 解析一个标准查询里的那一个问题，返回小写的名字和问题部分结束的位置。别的报文一律不认。
func dnsQuestion(req []byte) (name string, end int, ok bool) {
	if len(req) < 17 || len(req) > 512 {
		return "", 0, false
	}
	flags := binary.BigEndian.Uint16(req[2:4])
	// 只认查询（QR=0）、标准操作（OPCODE=0）、没被截断、正好一个问题、没有回答和授权记录。
	if flags&0xfa00 != 0 || binary.BigEndian.Uint16(req[4:6]) != 1 || binary.BigEndian.Uint16(req[6:8]) != 0 || binary.BigEndian.Uint16(req[8:10]) != 0 {
		return "", 0, false
	}
	var labels []string
	i := 12
	for {
		if i >= len(req) {
			return "", 0, false
		}
		l := int(req[i])
		i++
		if l == 0 {
			break
		}
		if l > 63 || i+l > len(req) || len(labels) > 20 { // 查询里不该有压缩指针
			return "", 0, false
		}
		labels = append(labels, strings.ToLower(string(req[i:i+l])))
		i += l
	}
	if i+4 > len(req) || binary.BigEndian.Uint16(req[i+2:i+4]) != 1 { // 只认 IN 类
		return "", 0, false
	}
	return strings.Join(labels, "."), i + 4, true
}

func dnsName(name string) []byte {
	var b []byte
	for _, l := range strings.Split(name, ".") {
		b = append(b, byte(len(l)))
		b = append(b, l...)
	}
	return append(b, 0)
}

// reply 回答子域名下的查询：一律“没有记录”（NOERROR、不带回答、授权段里一条 SOA）。别的名字不回应。
func (d *dnsServer) reply(req []byte, from net.IP) []byte {
	name, end, ok := dnsQuestion(req)
	if !ok {
		return nil
	}
	src := from.String()
	if v4 := from.To4(); v4 != nil {
		src = v4.String()
	}
	d.mu.Lock()
	zone := d.zone
	if zone == "" || (name != zone && !strings.HasSuffix(name, "."+zone)) {
		d.mu.Unlock()
		return nil
	}
	if _, seen := d.count[src]; !seen && len(d.count) >= dnsMaxSources {
		d.mu.Unlock()
		return nil
	}
	d.count[src]++
	if d.count[src] > dnsPerSource {
		d.mu.Unlock()
		return nil
	}
	// 名字是“<前缀>-<编号>.<子域名>”：编号是面板这次检测发的才记下来源。
	if sub := strings.TrimSuffix(name, "."+zone); sub != name && !strings.Contains(sub, ".") {
		id := sub[strings.LastIndexByte(sub, '-')+1:]
		if list, issued := d.ids[id]; issued && len(list) < dnsMaxResolvers && !contains(list, src) {
			d.ids[id] = append(list, src)
		}
	}
	d.mu.Unlock()

	resp := make([]byte, 0, end+80)
	resp = append(resp, req[0], req[1])
	resp = binary.BigEndian.AppendUint16(resp, 0x8400|binary.BigEndian.Uint16(req[2:4])&0x0100) // 回应、权威；RD 原样带回
	resp = append(resp, 0, 1, 0, 0, 0, 1, 0, 0)                                                 // 1 个问题、0 个回答、1 条授权、0 条附加
	resp = append(resp, req[12:end]...)                                                         // 问题原样带回（保留对方的大小写）
	// 子域名在问题里已经出现过一次，后面都用压缩指针指回去：回应只比请求多 47 字节。
	ptr := binary.BigEndian.AppendUint16(nil, 0xc000|uint16(end-4-len(dnsName(zone))))
	resp = append(resp, ptr...)
	resp = append(resp, 0, 6, 0, 1, 0, 0, 0, 5)                                            // SOA、IN、TTL 5 秒
	rdata := append(append(append(append([]byte{}, ptr...), 10), "hostmaster"...), ptr...) // 10 是“hostmaster”这一段的长度
	for _, v := range []uint32{1, 3600, 600, 86400, 5} {
		rdata = binary.BigEndian.AppendUint32(rdata, v)
	}
	resp = binary.BigEndian.AppendUint16(resp, uint16(len(rdata)))
	return append(resp, rdata...)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// leakDNSOpen 给一次检测打开 DNS 端口。没设子域名时返回 nil。
func (s *Server) leakDNSOpen() map[string]any {
	c := s.leakDNSLoad()
	if c.Zone == "" {
		return nil
	}
	host := ""
	if s.Dev {
		host = "127.0.0.1" // 开发模式只能监听本机
	}
	out := map[string]any{"zone": c.Zone, "port": c.Port}
	id, err := s.dns.open(host, c, leakWindow)
	if err != nil {
		out["error"] = err.Error() // 系统给的原文，页面上套进“打不开端口”的说明里
	} else {
		out["id"] = id
	}
	return out
}

func (s *Server) leakDNSGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.leakDNSLoad())
}

// leakDNSPut 保存子域名和端口。只有所有者能改；改动写审计，写不进去就不改。
func (s *Server) leakDNSPut(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	var in leakDNSConfig
	if !readJSON(w, r, &in) {
		return
	}
	c, err := in.validate()
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	msg := "关闭 DNS 泄露检测"
	if c.Zone != "" {
		msg = "DNS 泄露检测用 " + c.Zone
	}
	if err := s.auditErr(r, audit.Entry{Type: "leak.dns.set", Message: msg, Detail: map[string]any{"zone": c.Zone, "port": c.Port}}); err != nil {
		writeErr(w, 500, "写审计失败，没有修改")
		return
	}
	body, _ := json.Marshal(c)
	if err := s.saveSetting(leakDNSKey, string(body)); err != nil {
		writeErr(w, 500, "保存失败")
		return
	}
	writeJSON(w, 200, c)
}

// LeakDNSHostCommand 让主机用系统的解析器去解析一个名字：结果不重要（面板一律回“没有记录”），要的是这次查询本身。
// 两种办法都试：getent 走系统解析器；没有 getent 的系统（比如 Alpine 的精简环境）靠 curl。它是只读命令（L0）。
func LeakDNSHostCommand(name string) string {
	return "getent ahosts " + name + " >/dev/null 2>&1; curl -sI -m 6 http://" + name + "/ >/dev/null 2>&1; true"
}

// leakDNSHost 看一台主机的域名查询从哪个解析器发出：让它解析一个随机名字（只读查询，走内核），再看是谁来问的面板。
func (s *Server) leakDNSHost(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Host string `json:"host"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if _, ok := s.Kernel.Inventory().Host(in.Host); !ok {
		writeErr(w, 404, "主机不存在")
		return
	}
	d := s.leakDNSOpen()
	if d == nil {
		writeErr(w, 400, "还没有设置 DNS 检测用的子域名")
		return
	}
	out := map[string]any{"zone": d["zone"], "port": d["port"]}
	id, _ := d["id"].(string)
	if id == "" {
		out["error"] = d["error"]
		writeJSON(w, 200, out)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if _, _, err := s.Kernel.Query(ctx, actor(sessionOf(r)), in.Host, LeakDNSHostCommand("h-"+id+"."+s.leakDNSLoad().Zone)); err != nil {
		fail(w, err)
		return
	}
	time.Sleep(300 * time.Millisecond)
	res := s.dns.resolvers(id)
	out["resolvers"] = res
	s.leakGeo(ctx, r, out, res)
	writeJSON(w, 200, out)
}

// leakGeo 给一批地址查地区（所有者关掉了地区查询时不查）。
func (s *Server) leakGeo(ctx context.Context, r *http.Request, out map[string]any, ips []string) {
	if s.Speedtest == nil || !s.Speedtest.GeoEnabled() || len(ips) == 0 {
		return
	}
	geo, err := s.Speedtest.Geo(ctx, ips, i18n.Get(r.URL.Query().Get("lang")).Geo)
	out["geo"] = geo
	out["service"] = speedtest.GeoService
	if err != nil {
		out["geoError"] = err.Error()
	}
}

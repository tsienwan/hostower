package netcfg

import (
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"

	"github.com/tsienwan/hostower/internal/snippet"
)

// ---------- Nginx 按域名分流（stream + ssl_preread） ----------
//
// 有的主机上 443 不是网站服务器自己在听，而是 nginx 的 stream 模块按 TLS 握手里的域名（SNI）分流：
// 列出来的域名转给本机的 Caddy（比如 127.0.0.1:8443），其余转给别的程序。这份配置是主人自己写的。
// 检测只读它；加站点时，只在表里加一行带 “# hostower” 标记的，撤下站点时也只删带这个标记的那一行，
// 主人自己写的行一律不动。改之前留一份 .hostower-prev，nginx -t 或重载不过就放回去。

// sniMark 是 Hostower 加进分流表的行尾标记。
const sniMark = "# hostower"

// sniDetect 列出 /etc/nginx 下用到 $ssl_preread_server_name 的配置文件，带行号（空行也在，行号才对得上）。
// 路径是固定的通配符，按文件分段的事交给 awk，判级才能静态确认它只读。
const sniDetect = `echo '== sni'; grep -Hns '' /etc/nginx/*.conf /etc/nginx/*/*.conf 2>/dev/null | ` +
	`awk -F: '$1!=f{if(h)printf "%s",b; f=$1; b="-- " f "\n"; h=0} {sub(/^[^:]*:/,""); b=b $0 "\n"; if($0~/ssl_preread_server_name/)h=1} END{if(h)printf "%s",b}'; `

// SNIMap 是一张按域名分流的表。
type SNIMap struct {
	File    string     `json:"file"`
	Var     string     `json:"var"`
	Ports   []int      `json:"ports"` // 用这张表转发的 server 块监听的端口
	Entries []SNIEntry `json:"entries"`
	Default string     `json:"default"`
	// after / afterText：新加的一行插在第几行后面、那一行原来的内容（执行时核对，文件被改过就停下）。
	after     int
	afterText string
}

// SNIEntry 是表里的一行：域名和转去的地址。Ours 表示是 Hostower 加的（行尾有标记）。
type SNIEntry struct {
	Name   string `json:"name"`
	Target string `json:"target"`
	Ours   bool   `json:"ours,omitempty"`
}

// SNIRoute 是“443 由 nginx 分流、其中一路转给本机 Caddy”的摘要：加站点时据此把站点放到 Caddy 的端口上。
type SNIRoute struct {
	Port  int      `json:"port"`  // nginx 分流监听的端口（通常 443）
	Caddy int      `json:"caddy"` // 转给本机 Caddy 的端口（比如 8443）
	File  string   `json:"file"`  // 分流表所在的文件
	Names []string `json:"names"` // 已经转给 Caddy 的域名
}

var (
	sniMapRe    = regexp.MustCompile(`^\s*map\s+\$ssl_preread_server_name\s+\$(\w+)\s*\{\s*$`)
	sniEntryRe  = regexp.MustCompile(`^\s*(\S+)\s+(\S+?)\s*;\s*(#.*)?$`)
	sniPassRe   = regexp.MustCompile(`^\s*proxy_pass\s+\$(\w+)\s*;`)
	sniListenRe = regexp.MustCompile(`^\s*listen\s+(\S+)`)
	sniServerRe = regexp.MustCompile(`^\s*server\s*\{`)
)

// parseSNI 解析 sniDetect 的输出。看不懂的写法（include、正则匹配）原样跳过，不影响别的行。
func parseSNI(lines []string) []SNIMap {
	var out []SNIMap
	var file string
	var body []string
	flush := func() {
		if file != "" {
			out = append(out, parseSNIFile(file, body)...)
		}
		body = nil
	}
	for _, l := range lines {
		if f, ok := strings.CutPrefix(l, "-- "); ok {
			flush()
			file = strings.TrimSpace(f)
			continue
		}
		body = append(body, l)
	}
	flush()
	return out
}

func parseSNIFile(file string, lines []string) []SNIMap {
	var maps []*SNIMap
	byVar := map[string]*SNIMap{}
	var cur *SNIMap
	depth, serverAt := 0, -1
	var ports []int
	pass := ""
	for _, raw := range lines {
		no, text, ok := strings.Cut(raw, ":")
		n, err := strconv.Atoi(no)
		if !ok || err != nil {
			continue
		}
		code, _, _ := strings.Cut(text, "#")
		if cur != nil {
			if strings.Contains(code, "}") {
				cur = nil
			} else if m := sniEntryRe.FindStringSubmatch(text); m != nil {
				switch {
				case m[1] == "default":
					cur.Default = m[2]
				case m[1] == "hostnames" || strings.HasPrefix(m[1], "~"):
				default:
					cur.Entries = append(cur.Entries, SNIEntry{Name: strings.ToLower(m[1]), Target: m[2], Ours: strings.TrimSpace(m[3]) == sniMark})
					cur.after, cur.afterText = n, text
				}
			}
			continue
		}
		if m := sniMapRe.FindStringSubmatch(code); m != nil {
			cur = &SNIMap{File: file, Var: m[1], after: n, afterText: text}
			maps = append(maps, cur)
			byVar[m[1]] = cur
			continue
		}
		if sniServerRe.MatchString(code) {
			serverAt, ports, pass = depth, nil, ""
		}
		if serverAt >= 0 {
			if m := sniListenRe.FindStringSubmatch(code); m != nil {
				p := strings.TrimSuffix(m[1], ";")
				if i := strings.LastIndex(p, ":"); i >= 0 {
					p = p[i+1:]
				}
				if v, err := strconv.Atoi(p); err == nil && v > 0 && v < 65536 {
					ports = append(ports, v)
				}
			}
			if m := sniPassRe.FindStringSubmatch(code); m != nil {
				pass = m[1]
			}
		}
		depth += strings.Count(code, "{") - strings.Count(code, "}")
		if serverAt >= 0 && depth <= serverAt {
			if mp := byVar[pass]; mp != nil {
				for _, p := range ports {
					if !containsInt(mp.Ports, p) {
						mp.Ports = append(mp.Ports, p)
					}
				}
			}
			serverAt = -1
		}
	}
	out := make([]SNIMap, 0, len(maps))
	for _, m := range maps {
		out = append(out, *m)
	}
	return out
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// loopbackPort 报告分流目标是不是本机的某个端口（127.0.0.1:N、localhost:N、[::1]:N）。
func loopbackPort(target string) (int, bool) {
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return 0, false
	}
	if host != "localhost" {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return 0, false
		}
	}
	n, err := strconv.Atoi(port)
	return n, err == nil && n > 0 && n < 65536
}

// caddyPorts 是这台主机上 Caddy 在用的端口：Hostower 加的 Caddy 站点写着的端口，以及检测到 Caddy 在监听的端口。
func (st Status) caddyPorts() map[int]bool {
	out := map[int]bool{}
	for _, s := range st.Sites {
		if s.Server == "caddy" {
			out[sitePort(s)] = true
		}
	}
	for _, l := range st.Listen {
		if l.Proc == "caddy" {
			out[l.Port] = true
		}
	}
	return out
}

// sniRoute 找出 port 端口上“由 nginx 分流、其中一路转给本机 Caddy”的那张表。
func (st Status) sniRoute(port int) (*SNIMap, int, bool) {
	caddy := st.caddyPorts()
	for i := range st.SNI {
		m := &st.SNI[i]
		if !containsInt(m.Ports, port) {
			continue
		}
		for _, e := range m.Entries {
			if q, ok := loopbackPort(e.Target); ok && caddy[q] {
				return m, q, true
			}
		}
	}
	return nil, 0, false
}

// summarizeSNI 填 Status.SNIRoute，并给经分流表对外的 Caddy 站点填上对外的地址（不带端口）。
func (st *Status) summarizeSNI() {
	m, q, ok := st.sniRoute(443)
	if !ok {
		return
	}
	r := &SNIRoute{Port: 443, Caddy: q, File: m.File, Names: []string{}}
	routed := map[string]bool{}
	for _, e := range m.Entries {
		if p, ok := loopbackPort(e.Target); ok && p == q {
			r.Names = append(r.Names, e.Name)
			routed[e.Name] = true
		}
	}
	st.SNIRoute = r
	for i := range st.Sites {
		s := &st.Sites[i]
		host, port, err := net.SplitHostPort(s.Address)
		if s.Server == "caddy" && err == nil && port == strconv.Itoa(q) && routed[host] {
			s.Public = host
		}
	}
}

// sniEntry 找表里的某个域名。
func (m *SNIMap) entry(name string) (SNIEntry, bool) {
	for _, e := range m.Entries {
		if e.Name == name {
			return e, true
		}
	}
	return SNIEntry{}, false
}

// sniAddCommand 往分流表里加一行“域名 → 目标”。执行时先核对插入点那一行没变，再改、nginx -t、重载；
// 任何一步不过就放回原来的文件。onFail 是失败时另外要撤回的东西（比如刚加的 Caddy 站点），放在退出之前。
func sniAddCommand(m *SNIMap, name, target, onFail string) string {
	f := m.File
	indent := m.afterText[:len(m.afterText)-len(strings.TrimLeft(m.afterText, " \t"))]
	if indent == "" || m.after == 0 {
		indent = "    "
	}
	line := indent + name + "  " + target + ";  " + sniMark
	prev := f + ".hostower-prev"
	restore := asRoot("mv -f " + prev + " " + f)
	stop := func(msg string) string {
		return onFail + "echo " + snippet.Quote("hostower: "+msg) + "; exit 1; "
	}
	var b strings.Builder
	b.WriteString("{ " + asRoot("sed -n "+snippet.Quote(strconv.Itoa(m.after)+"p")+" "+f) + " | grep -qxF -- " + snippet.Quote(m.afterText) + "; } || { " +
		stop(f+" 在检测之后被改过，没有改动分流表；刷新网络页再试一次") + "}; ")
	b.WriteString("{ " + asRoot("cp -p "+f+" "+prev) + "; } || { " + stop("备份 "+f+" 失败，没有改动分流表") + "}; ")
	b.WriteString("{ " + asRoot("sed -i "+snippet.Quote(strconv.Itoa(m.after)+"a\\"+line)+" "+f) + "; } || { " + restore + "; " + stop("改 "+f+" 失败，已放回原来的文件") + "}; ")
	b.WriteString("{ " + asRoot("nginx -t") + "; } || { " + restore + "; " + stop("加了 "+name+" 以后 nginx -t 没通过，已放回原来的分流表") + "}; ")
	b.WriteString("{ " + asRoot("systemctl reload nginx") + "; } || { " + restore + "; " + asRoot("systemctl reload nginx") + "; " + stop("重载 nginx 失败，已放回原来的分流表") + "}; ")
	b.WriteString("echo " + snippet.Quote("hostower: 已把 "+name+" 加进 "+f+" 的分流表（转给 "+target+"）") + "; ")
	return b.String()
}

// sniRemoveCommand 从分流表里删掉 Hostower 加的那一行（只删带标记的，主人自己写的不动）。
func sniRemoveCommand(m *SNIMap, name string) string {
	f := m.File
	prev := f + ".hostower-prev"
	restore := asRoot("mv -f " + prev + " " + f)
	pat := `/^[[:space:]]*` + strings.ReplaceAll(name, ".", `\.`) + `[[:space:]].*` + sniMark + `[[:space:]]*$/d`
	var b strings.Builder
	b.WriteString(step("cp -p "+f+" "+prev, "备份 "+f+" 失败，分流表没有改动"))
	b.WriteString("{ " + asRoot("sed -i "+snippet.Quote(pat)+" "+f) + "; } || { " + restore + "; echo " + snippet.Quote("hostower: 改 "+f+" 失败，已放回原来的文件") + "; exit 1; }; ")
	b.WriteString("{ " + asRoot("nginx -t") + "; } || { " + restore + "; echo " + snippet.Quote("hostower: 删掉 "+name+" 以后 nginx -t 没通过，已放回原来的分流表") + "; exit 1; }; ")
	b.WriteString("{ " + asRoot("systemctl reload nginx") + "; } || { " + restore + "; " + asRoot("systemctl reload nginx") + "; echo " + snippet.Quote("hostower: 重载 nginx 失败，已放回原来的分流表") + "; exit 1; }; ")
	return b.String()
}

// viaSNI 处理“经 nginx 分流加站点”：把地址改成 域名:Caddy 端口，返回要改的分流表、域名，以及要不要往表里加一行
// （主人已经写了这个域名、而且转给同一个 Caddy 端口时就不用加）。没勾这一项时什么也不做。
func (st Status) viaSNI(req *SiteRequest) (*SNIMap, string, bool, error) {
	if !req.ViaSNI {
		return nil, "", false, nil
	}
	name := strings.ToLower(strings.TrimSpace(req.Address))
	if !domainRe.MatchString(name) || strings.Contains(name, ":") {
		return nil, "", false, errors.New("经 nginx 分流对外时，地址只能是不带端口的域名")
	}
	if req.Server != "" && req.Server != "caddy" {
		return nil, "", false, errors.New("经 nginx 分流对外的站点只能用 Caddy")
	}
	if req.TLS == "http" {
		return nil, "", false, errors.New("经 nginx 分流对外的站点要用 HTTPS")
	}
	m, q, ok := st.sniRoute(443)
	if !ok {
		return nil, "", false, errors.New("这台主机的 443 不是由 nginx 按域名分流给 Caddy 的，刷新网络页再看看")
	}
	add := true
	if e, ok := m.entry(name); ok {
		if p, lp := loopbackPort(e.Target); !lp || p != q {
			return nil, "", false, errors.New(m.File + " 的分流表里已经有 " + name + "（转给 " + e.Target + "），先在那里改掉它")
		}
		add = false
	}
	req.Server = "caddy"
	req.Address = name + ":" + strconv.Itoa(q)
	return m, name, add, nil
}

// AddSNIEntry 在内存里的检测结果上记下“分流表里有 Hostower 加的这一行”（域名 → Caddy 站点的端口），
// 给还没执行的请求算撤回命令用。表里已经有这个域名时什么也不做。
func (st *Status) AddSNIEntry(name, siteAddr string) {
	m, q, ok := st.sniRoute(443)
	if !ok {
		return
	}
	if _, ok := m.entry(name); ok {
		return
	}
	if _, port, err := net.SplitHostPort(siteAddr); err == nil {
		if n, err := strconv.Atoi(port); err == nil {
			q = n
		}
	}
	for i := range st.SNI {
		if &st.SNI[i] == m {
			st.SNI[i].Entries = append(append([]SNIEntry{}, m.Entries...), SNIEntry{Name: name, Target: "127.0.0.1:" + strconv.Itoa(q), Ours: true})
		}
	}
}

package netcfg

import (
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// ---------- 站点的转发目标还连不连得上 ----------
//
// 反向代理站点转发到“这台主机上的某个地址:端口”时，检测结果里看得到那个端口有没有程序在听：
// 没有就在站点上标出来（Down），页面不用等浏览器报 502 才知道。
// 改应用的监听地址时（比如从 127.0.0.1 改成隧道地址），同样的判断能提前算出哪些站点会断（Unreachable），
// 并给出把它们改到新地址的命令（Retarget）。

// isLoopback 报告 host 是不是回环地址（127.x、::1、localhost）。
func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.IsLoopback()
}

// isWildcard 报告监听地址是不是“所有地址”。
func isWildcard(host string) bool {
	return host == "*" || host == "0.0.0.0" || host == "::"
}

// splitTarget 拆开反向代理的目标（地址:端口）。
func splitTarget(target string) (string, int, bool) {
	h, p, err := net.SplitHostPort(target)
	if err != nil {
		return "", 0, false
	}
	n, err := strconv.Atoi(p)
	if err != nil || n < 1 || n > 65535 {
		return "", 0, false
	}
	return strings.ToLower(h), n, true
}

// Own 报告 host 是不是这台主机自己的地址：回环、网卡上的公网地址、WireGuard 网卡的地址、Tailscale 地址。
func (st Status) Own(host string) bool {
	if isLoopback(host) {
		return true
	}
	for _, a := range st.PublicAddrs {
		if a == host {
			return true
		}
	}
	for _, i := range st.WireGuard.Ifaces {
		if p, err := netip.ParsePrefix(i.Address); err == nil && p.Addr().String() == host {
			return true
		}
	}
	for _, a := range st.Tailscale.IPs {
		if a == host {
			return true
		}
	}
	return false
}

// listening 报告这台主机上有没有程序在 host:port 上听（听所有地址也算；回环地址之间不分 127.0.0.1 和 ::1）。
func (st Status) listening(host string, port int) bool {
	for _, l := range st.Bound {
		h, p, err := net.SplitHostPort(l.Addr)
		if err != nil || p != strconv.Itoa(port) {
			continue
		}
		h, _, _ = strings.Cut(strings.Trim(h, "[]"), "%") // ss 会写成 0.0.0.0%lo 这种带网卡名的形式
		if isWildcard(h) || h == host || (isLoopback(h) && isLoopback(host)) {
			return true
		}
	}
	return false
}

// markDown 给转发到本机、却没有程序在听的反向代理站点标上 Down。ss 没有输出时（看不到监听情况）什么也不标。
func (st *Status) markDown() {
	if len(st.Bound) == 0 {
		return
	}
	for i, s := range st.Sites {
		if s.Kind != "proxy" {
			continue
		}
		h, p, ok := splitTarget(s.Target)
		if ok && st.Own(h) && !st.listening(h, p) {
			st.Sites[i].Down = true
		}
	}
}

// reaches 报告监听在 bind 上的服务，从这台主机用 host 能不能连到。
func reaches(bind, host string) bool {
	return bind == "" || isWildcard(bind) || bind == host || (isLoopback(bind) && isLoopback(host))
}

// Unreachable 列出这台主机上转发到本机 port 的反向代理站点里，服务改成监听 bind:newPort 以后就连不上的那些。
func (st Status) Unreachable(port int, bind string, newPort int) []Site {
	var out []Site
	for _, s := range st.Sites {
		if s.Kind != "proxy" {
			continue
		}
		h, p, ok := splitTarget(s.Target)
		if !ok || p != port || !st.Own(h) {
			continue
		}
		if newPort != port || !reaches(bind, h) {
			out = append(out, s)
		}
	}
	return out
}

// request 把一个已有的站点还原成“修改站点”的表单，只把转发目标换成 upstream:port。
// 证书路径 Hostower 不记，用已有证书（custom）的站点还原不出来。
func (s Site) request(upstream string, port int) (SiteRequest, error) {
	if s.Kind != "proxy" {
		return SiteRequest{}, errors.New("只有反向代理站点能改转发目标")
	}
	if s.TLS == "custom" {
		return SiteRequest{}, errors.New("站点 " + s.Address + " 用的是已有证书，Hostower 不记证书路径：请在网络页手动修改它的转发目标")
	}
	req := SiteRequest{Server: s.Server, Address: s.Address, Kind: "proxy", Port: port, Upstream: upstream, TLS: s.TLS,
		MaxBody: s.MaxBody, HSTS: s.HSTS, KeepHTTP: s.KeepHTTP, Agree: s.TLS == "le"}
	if s.Auth != "" {
		h, p, ok := splitTarget(s.Auth)
		if !ok {
			return SiteRequest{}, errors.New("站点 " + s.Address + " 的统一登录地址读不懂：请在网络页手动修改")
		}
		req.Auth, req.AuthPort, req.Bypass = true, p, s.Bypass
		if h != "127.0.0.1" {
			req.AuthUpstream = h
		}
	}
	return req, nil
}

// RetargetCommand 渲染“把站点 addr 改成转发到 upstream:port”，其余设置照旧。
// 它就是“修改站点”：先留一份原来的配置，校验或重载失败就放回去。
func RetargetCommand(st Status, addr, upstream string, port int) (string, Site, error) {
	s, err := st.site(addr)
	if err != nil {
		return "", Site{}, err
	}
	req, err := s.request(upstream, port)
	if err != nil {
		return "", Site{}, err
	}
	return SiteUpdateCommand(st, req)
}

// ---------- 站点要用的端口在防火墙上开没开 ----------

// portOpen 报告防火墙有没有放行 TCP 端口 port。没有启用防火墙时算放行。
// 规则是检测时原样读到的写法：80、80/tcp、80,443/tcp、8000:8100/tcp，或者服务名 http、https。
func (st Status) portOpen(port int) bool {
	if st.Firewall.Tool != "ufw" && st.Firewall.Tool != "firewalld" {
		return true
	}
	svc := map[int]string{80: "http", 443: "https"}[port]
	for _, r := range st.Firewall.Rules {
		r = strings.ToLower(r)
		if svc != "" && r == svc {
			return true
		}
		ports, proto, _ := strings.Cut(r, "/")
		if proto != "" && proto != "tcp" {
			continue
		}
		for _, p := range strings.Split(ports, ",") {
			lo, hi, isRange := strings.Cut(p, ":")
			if !isRange {
				lo, hi, isRange = strings.Cut(p, "-")
			}
			a, err1 := strconv.Atoi(lo)
			b := a
			var err2 error
			if isRange {
				b, err2 = strconv.Atoi(hi)
			}
			if err1 == nil && err2 == nil && a <= port && port <= b {
				return true
			}
		}
	}
	return false
}

// FirewallNeed 是站点 s 要用、防火墙却还没放行的端口：站点对外的端口；申请证书的站点（Caddy 自动、Let's Encrypt）在 443 上时还要 80。
// 经 nginx 分流对外的站点不算：外面进来的是 nginx 的 443，Caddy 的端口只在本机用。
func (st Status) FirewallNeed(s Site) []Port {
	if s.Public != "" {
		return nil
	}
	ports := []int{sitePort(s)}
	if (s.TLS == "auto" || s.TLS == "le") && ports[0] == 443 {
		ports = []int{80, 443}
	}
	var need []Port
	for _, p := range ports {
		if !st.portOpen(p) {
			need = append(need, Port{Port: p, Proto: "tcp"})
		}
	}
	return need
}

// firewallAllow 渲染“在防火墙上放行这些端口”（添加站点时一起做）。
func firewallAllow(st Status, ports []Port) string {
	var b strings.Builder
	for _, p := range ports {
		if st.Firewall.Tool == "ufw" {
			b.WriteString(step("ufw allow "+p.String(), "放行 "+p.String()+" 失败，没有添加站点"))
		} else {
			b.WriteString(step("firewall-cmd --permanent --add-port="+p.String(), "放行 "+p.String()+" 失败，没有添加站点"))
		}
	}
	if st.Firewall.Tool == "firewalld" && len(ports) > 0 {
		b.WriteString(step("firewall-cmd --reload", "重新加载 firewalld 失败，没有添加站点"))
	}
	return b.String()
}

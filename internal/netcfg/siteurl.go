package netcfg

import (
	"net"
	"net/netip"
	"strings"
)

// SiteURL 是外面打开这个站点用的网址（末尾没有斜杠）。
// 443 被别的程序占着、它自己又没有 Hostower 站点时（比如 Nginx 按域名分流），带端口的域名站点是由它转进来的：从不带端口的地址打开。
func (st Status) SiteURL(s Site) string {
	if s.TLS == "http" {
		return "http://" + s.Address
	}
	if s.Public != "" {
		return "https://" + s.Public
	}
	if host, port, err := net.SplitHostPort(s.Address); err == nil && port != "443" {
		if _, err := netip.ParseAddr(host); err != nil && st.frontedBy(s.Server) {
			return "https://" + host
		}
	}
	return "https://" + s.Address
}

// frontedBy 报告 443 是不是由 server 以外、自己没有 Hostower 站点的程序占着。
func (st Status) frontedBy(server string) bool {
	for _, l := range st.Listen {
		if l.Port != 443 || l.Proc == "" || l.Proc == server {
			continue
		}
		for _, x := range st.Sites {
			if strings.EqualFold(x.Server, l.Proc) {
				return false
			}
		}
		return true
	}
	return false
}

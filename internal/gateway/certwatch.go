package gateway

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/netip"
	"strings"
	"syscall"
	"time"

	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/netcfg"
	"github.com/tsienwan/hostower/internal/notify"
)

// 证书到期检查：每 12 小时看一遍每台主机上的证书，快到期的交给通知中心（它按档位去重）。
// 证书从两处来：
//   - certbot 管理的：用内核的只读查询跑“网络”页同一段检测脚本（L0），读它报出的到期时间；
//   - 其余的 HTTPS 站点（Caddy 自动申请的、已有证书的）：面板像普通访客一样连一次站点的地址，只做 TLS 握手、
//     读证书的到期时间就断开，不发请求。站点地址来自主机上的配置文件，是不可信内容：只连域名、只连公网地址。
// 没有启用的通知渠道订阅“证书快到期”时整个检查不做。

const (
	certWatchFirst = 5 * time.Minute
	certWatchEvery = 12 * time.Hour
	certDialTime   = 8 * time.Second
	certMaxSites   = 50 // 每台主机最多连多少个站点
)

// certWatchActor 是后台检查的发起人。它只做只读查询。
var certWatchActor = kernel.Actor{ID: "system:cert-watch", Name: "证书到期检查", Kind: kernel.System, Entry: "schedule"}

// RunCertWatch 是证书到期检查的后台循环。
func (s *Server) RunCertWatch(ctx context.Context) {
	t := time.NewTimer(certWatchFirst)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if s.Notify != nil && s.Notify.Subscribed("cert.expiring") {
			s.certWatchOnce(ctx)
		}
		t.Reset(certWatchEvery)
	}
}

func (s *Server) certWatchOnce(ctx context.Context) {
	for _, h := range s.Kernel.Inventory().Hosts() {
		if ctx.Err() != nil {
			return
		}
		_, st, err := s.detect(ctx, certWatchActor, h.Name)
		if err != nil {
			continue // 离线、暂停执行：下一轮再看
		}
		for _, c := range certsOf(ctx, st, time.Now(), dialCertExpiry) {
			c.Host = h.Name
			s.Notify.CertExpiring(c)
		}
	}
}

// certsOf 列出一台主机上所有证书的到期情况。dial 返回一个站点地址上证书的到期时间。
func certsOf(ctx context.Context, st netcfg.Status, now time.Time, dial func(context.Context, string, string) (time.Time, error)) []notify.CertExpiry {
	var out []notify.CertExpiry
	covered := map[string]bool{}
	for _, c := range st.Certs {
		if c.Expiry == "" {
			continue
		}
		for _, d := range c.Domains {
			covered[strings.ToLower(d)] = true
		}
		out = append(out, notify.CertExpiry{Name: c.Name, Domains: c.Domains, Expiry: c.Expiry, Days: c.Days})
	}
	n := 0
	for _, site := range st.Sites {
		host, port, ok := siteDialAddr(site)
		if !ok || covered[host] {
			continue
		}
		covered[host] = true
		if n++; n > certMaxSites {
			break
		}
		notAfter, err := dial(ctx, host, port)
		if err != nil {
			continue // 连不上不等于快到期：不猜
		}
		out = append(out, notify.CertExpiry{Name: site.Address, Domains: []string{host},
			Expiry: notAfter.UTC().Format("2006-01-02 15:04:05") + " UTC", Days: daysLeft(notAfter, now)})
	}
	return out
}

// daysLeft 是还剩几个整天；已经过期是负数。
func daysLeft(notAfter, now time.Time) int {
	d := notAfter.Sub(now)
	if d < 0 {
		return -1 - int(-d/(24*time.Hour))
	}
	return int(d / (24 * time.Hour))
}

// siteDialAddr 返回要连的域名和端口。只有用公开证书的 HTTPS 站点、地址是域名时才连。
func siteDialAddr(site netcfg.Site) (host, port string, ok bool) {
	if site.TLS != "auto" && site.TLS != "le" && site.TLS != "custom" {
		return "", "", false
	}
	return domainAddr(site.Address, "443")
}

// domainAddr 把站点地址拆成域名和端口（没写端口时用 port）。不是域名（IP、通配、单个词）时 ok 是 false：不连。
func domainAddr(address, defaultPort string) (host, port string, ok bool) {
	host, port = strings.ToLower(address), defaultPort
	if h, p, err := net.SplitHostPort(host); err == nil {
		host, port = h, p
	}
	if _, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return "", "", false // IP 地址：不连
	}
	if !strings.Contains(host, ".") || strings.ContainsAny(host, "*/ ") {
		return "", "", false
	}
	return host, port, true
}

var certCGNAT = netip.MustParsePrefix("100.64.0.0/10") // 运营商级 NAT 地址段 hygiene:allow

// publicAddr 判断一个地址是不是公网地址。
func publicAddr(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsValid() && a.IsGlobalUnicast() && !a.IsPrivate() && !a.IsLoopback() && !a.IsLinkLocalUnicast() && !certCGNAT.Contains(a)
}

var errNotPublic = errors.New("不是公网地址")

// publicDialer 只连公网地址：域名解析之后、真正连接之前检查，解析结果中途变了也绕不过去。
var publicDialer = &net.Dialer{Control: func(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil || !publicAddr(ap.Addr()) {
		return errNotPublic
	}
	return nil
}}

// dialCertExpiry 连上 host:port 做一次 TLS 握手，返回对方证书的到期时间。
// 不校验证书（过期的、自签的也要读得到到期时间），握手之后不发任何数据；解析出来不是公网地址就不连。
func dialCertExpiry(ctx context.Context, host, port string) (time.Time, error) {
	ctx, cancel := context.WithTimeout(ctx, certDialTime)
	defer cancel()
	raw, err := publicDialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return time.Time{}, err
	}
	defer raw.Close()
	conn := tls.Client(raw, &tls.Config{ServerName: host, InsecureSkipVerify: true}) // 只读到期时间，不信任这条连接上的任何内容
	if err := conn.HandshakeContext(ctx); err != nil {
		return time.Time{}, err
	}
	certs := conn.ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return time.Time{}, errors.New("对方没有出示证书")
	}
	return certs[0].NotAfter, nil
}

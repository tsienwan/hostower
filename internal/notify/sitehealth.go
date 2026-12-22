package notify

import (
	"strconv"
	"time"

	"github.com/tsienwan/hostower/internal/i18n"
)

// 网站能不能打开：后台检查（gateway/sitewatch.go）每隔几分钟像普通访客一样请求一次各站点的首页，把一台主机的结果一起交到这里。
// 连续两次打不开才通知，恢复了再说一声；同一台主机上一下子坏了好几个（比如 Nginx 停了）合成一条。
// 状态只在内存里：面板重启后从头看起，还打不开的会在两次检查后再提醒一次。

// SiteCheck 是一个站点这次检查的结果。Problem 为空表示正常，否则是 SiteConnect 这几种之一。
type SiteCheck struct {
	Address string
	URL     string
	Problem string
	Code    int    // SiteHTTP 时的状态码
	Detail  string // 连接或证书的错误
	Down    string // 转发的目标没有程序在监听时，那个目标
}

// 网站的几种问题。
const (
	SiteConnect = "connect" // 连不上：域名解析不了、超时、拒绝连接
	SiteCert    = "cert"    // 证书过期、域名对不上、签发者不受信任
	SiteHTTP    = "http"    // 返回 5xx
)

// siteListMax 是合成一条时最多列出几个站点。
const siteListMax = 10

func siteTitle(c SiteCheck, host string) i18n.Text {
	switch c.Problem {
	case SiteHTTP:
		return i18n.Tx("网站返回 {code}：{site}（{host}）", "code", strconv.Itoa(c.Code), "site", c.Address, "host", host)
	case SiteCert:
		return i18n.Tx("网站证书有问题：{site}（{host}）", "site", c.Address, "host", host)
	}
	return i18n.Tx("网站打不开：{site}（{host}）", "site", c.Address, "host", host)
}

// siteReason 是列表里跟在地址后面的原因。
func siteReason(c SiteCheck) string {
	if c.Problem == SiteHTTP {
		return "HTTP " + strconv.Itoa(c.Code)
	}
	return clip(c.Detail, 120)
}

// SiteHealth 记下一台主机上各个站点这次检查的结果，到了该通知的时候发通知。
func (h *Hub) SiteHealth(host string, checks []SiteCheck) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.siteState == nil {
		h.siteState = map[string]*appTrack{}
	}
	var down, up []SiteCheck
	var since time.Time
	for _, c := range checks {
		switch change, at := h.healthLocked(h.siteState, host+"/"+c.Address, host, c.Problem != ""); change {
		case wentBad:
			if down = append(down, c); since.IsZero() || at.Before(since) {
				since = at
			}
		case wentGood:
			up = append(up, c)
		}
	}
	link := "/hosts/" + host + "?tab=network"
	list := func(cs []SiteCheck, reason bool) []Field {
		fs := []Field{f(i18n.Tx("主机"), host)}
		for i, c := range cs {
			if i == siteListMax {
				fs = append(fs, f(i18n.Tx("另外还有"), strconv.Itoa(len(cs)-i)))
				break
			}
			v := c.URL
			if reason {
				v += " · " + siteReason(c)
			}
			fs = append(fs, f(i18n.Tx("网站"), v))
		}
		return fs
	}
	switch len(down) {
	case 0:
	case 1:
		c := down[0]
		h.queueLocked(Message{Event: "site.down", Severity: Crit, Link: link, Title: siteTitle(c, host),
			Fields: []Field{f(i18n.Tx("主机"), host), f(i18n.Tx("网址"), c.URL), f(i18n.Tx("原因"), clip(c.Detail, 300)),
				f(i18n.Tx("没有程序在监听"), c.Down), f(i18n.Tx("发现时间"), since.Format("2006-01-02 15:04:05"))}})
	default:
		h.queueLocked(Message{Event: "site.down", Severity: Crit, Link: link,
			Title:  i18n.Tx("{n} 个网站打不开（{host}）", "n", strconv.Itoa(len(down)), "host", host),
			Fields: append(list(down, true), f(i18n.Tx("发现时间"), since.Format("2006-01-02 15:04:05")))})
	}
	switch len(up) {
	case 0:
	case 1:
		h.queueLocked(Message{Event: "site.up", Severity: OK, Link: link,
			Title:  i18n.Tx("网站恢复正常：{site}（{host}）", "site", up[0].Address, "host", host),
			Fields: []Field{f(i18n.Tx("主机"), host), f(i18n.Tx("网址"), up[0].URL)}})
	default:
		h.queueLocked(Message{Event: "site.up", Severity: OK, Link: link,
			Title: i18n.Tx("{n} 个网站恢复正常（{host}）", "n", strconv.Itoa(len(up)), "host", host), Fields: list(up, false)})
	}
}

// SitesSeen 告诉通知中心这台主机上现在要检查哪些站点：撤下的、关掉检查的不再记着。
func (h *Hub) SitesSeen(host string, addresses map[string]bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	forgetGone(h.siteState, host, addresses)
}

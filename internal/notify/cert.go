package notify

import (
	"strconv"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/i18n"
)

// 证书到期提醒：剩 14、7、3、1 天和已经过期时各发一次。
// 每张证书的每一档只发一次（记在 cert_alerts 里，面板重启也不重发）；证书续期后到期时间变了，重新开始算。
// 一次跨过好几档（比如第一次检查时已经只剩 2 天）只发最紧的那一档。

// certLevels 从松到紧。
var certLevels = []string{"14", "7", "3", "1", "expired"}

// certAlertKeep 是 cert_alerts 里的记录留多久：比任何证书的有效期都长就够了。
const certAlertKeep = 400 * 24 * time.Hour

// CertExpiry 是一张快到期（或已过期）的证书。
type CertExpiry struct {
	Host    string
	Name    string   // certbot 的证书名，或站点的地址
	Domains []string // 证书里的域名
	Expiry  string   // 到期时间（显示用，也用来区分续期前后的两张证书）
	Days    int      // 还剩几天；已过期是负数
}

// certLevel 返回剩余天数落在哪一档；还早就返回空。
func certLevel(days int) string {
	switch {
	case days < 0:
		return "expired"
	case days <= 1:
		return "1"
	case days <= 3:
		return "3"
	case days <= 7:
		return "7"
	case days <= 14:
		return "14"
	}
	return ""
}

// Subscribed 报告有没有启用的通知渠道订阅了这类通知。没人订阅时，后台检查可以不做。
func (h *Hub) Subscribed(event string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.channels {
		if !c.Enabled {
			continue
		}
		for _, e := range c.Events {
			if e == event {
				return true
			}
		}
	}
	return false
}

// CertExpiring 按档位发出证书到期提醒；还早、或这一档已经发过时什么都不做。
func (h *Hub) CertExpiring(c CertExpiry) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.inMaintLocked(c.Host, time.Now()) {
		if h.maintCerts[c.Host] == nil {
			h.maintCerts[c.Host] = map[string]CertExpiry{}
		}
		h.maintCerts[c.Host][c.Name] = c
		return
	}
	h.certExpiringLocked(c)
}

func (h *Hub) certExpiringLocked(c CertExpiry) {
	level := certLevel(c.Days)
	if level == "" {
		return
	}
	if h.certSentLocked(c, level) {
		return
	}
	// 比这一档松的也一并记成已发：不会在之后补发。
	for _, l := range certLevels {
		h.markCertLocked(c, l)
		if l == level {
			break
		}
	}
	sev, title := Warn, i18n.Tx("证书还有 {days} 天到期：{name}", "days", strconv.Itoa(c.Days), "name", c.Name)
	if c.Days <= 3 {
		sev = Crit
	}
	if c.Days < 0 {
		title = i18n.Tx("证书已经过期：{name}", "name", c.Name)
	}
	h.queueLocked(Message{Event: "cert.expiring", Severity: sev, Link: "/hosts/" + c.Host, Title: title,
		Fields: []Field{f(i18n.Tx("主机"), c.Host),
			f(i18n.Tx("域名"), clip(strings.Join(c.Domains, " "), 200)),
			f(i18n.Tx("到期时间"), c.Expiry)}})
}

func (h *Hub) certSentLocked(c CertExpiry, level string) bool {
	if h.db == nil {
		return false
	}
	var n int
	h.db.QueryRow("SELECT COUNT(*) FROM cert_alerts WHERE host = ? AND name = ? AND expiry = ? AND level = ?", c.Host, c.Name, c.Expiry, level).Scan(&n)
	return n > 0
}

func (h *Hub) markCertLocked(c CertExpiry, level string) {
	if h.db == nil {
		return
	}
	now := time.Now()
	if _, err := h.db.Exec("INSERT OR IGNORE INTO cert_alerts (host, name, expiry, level, ts) VALUES (?, ?, ?, ?, ?)", c.Host, c.Name, c.Expiry, level, now.Unix()); err != nil {
		h.log.Warn("记录证书到期提醒失败", "host", c.Host, "name", c.Name, "err", err)
	}
	h.db.Exec("DELETE FROM cert_alerts WHERE ts < ?", now.Add(-certAlertKeep).Unix())
}

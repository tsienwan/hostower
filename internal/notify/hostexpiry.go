package notify

import (
	"strconv"
	"time"

	"github.com/tsienwan/hostower/internal/i18n"
)

// 主机到期提醒：剩 30、7、3、1 天和已经过期时各发一次。按月续费的不发 30 天那一档：不然刚续完就又提醒。
// 要不要提醒（还早不早）由调用方看 hostbill.Info.Soon 决定，这里只分档。
// 每个到期日的每一档只发一次（记在 host_expiry_alerts 里，面板重启也不重发）；续费后到期日变了，重新开始算。
// 一次跨过好几档只发最紧的那一档。

var hostExpiryLevels = []string{"30", "7", "3", "1", "expired"}

// HostExpiry 是一台填了到期日的主机。
type HostExpiry struct {
	Host, Provider, Expires string
	Price                   string // 显示用，比如 “5.99 USD”；没填就空
	URL                     string // 续费页面
	Days                    int    // 还剩几天；今天到期是 0，过期是负数
}

func (e HostExpiry) level() string {
	switch {
	case e.Days < 0:
		return "expired"
	case e.Days <= 1:
		return "1"
	case e.Days <= 3:
		return "3"
	case e.Days <= 7:
		return "7"
	case e.Days <= 30:
		return "30"
	}
	return ""
}

// HostExpiring 按档位发出主机到期提醒；还早、或这一档已经发过时什么都不做。
func (h *Hub) HostExpiring(e HostExpiry) {
	level := e.level()
	if level == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.db != nil {
		var n int
		h.db.QueryRow("SELECT COUNT(*) FROM host_expiry_alerts WHERE host = ? AND expires = ? AND level = ?", e.Host, e.Expires, level).Scan(&n)
		if n > 0 {
			return
		}
		now := time.Now().Unix()
		// 比这一档松的也一并记成已发：不会在之后补发。以前的到期日用不着了。
		h.db.Exec("DELETE FROM host_expiry_alerts WHERE host = ? AND expires <> ?", e.Host, e.Expires)
		for _, l := range hostExpiryLevels {
			if _, err := h.db.Exec("INSERT OR IGNORE INTO host_expiry_alerts (host, expires, level, ts) VALUES (?, ?, ?, ?)", e.Host, e.Expires, l, now); err != nil {
				h.log.Warn("记录主机到期提醒失败", "host", e.Host, "err", err)
			}
			if l == level {
				break
			}
		}
	}
	sev, title := Warn, i18n.Tx("主机还有 {days} 天到期：{host}", "days", strconv.Itoa(e.Days), "host", e.Host)
	if e.Days <= 3 {
		sev = Crit
	}
	switch {
	case e.Days < 0:
		title = i18n.Tx("主机已经过期：{host}", "host", e.Host)
	case e.Days == 0:
		title = i18n.Tx("主机今天到期：{host}", "host", e.Host)
	}
	fields := []Field{f(i18n.Tx("主机"), e.Host)}
	for _, x := range []struct {
		name  i18n.Text
		value string
	}{{i18n.Tx("服务商"), e.Provider}, {i18n.Tx("到期日"), e.Expires}, {i18n.Tx("费用"), e.Price}, {i18n.Tx("续费页面"), e.URL}} {
		if x.value != "" {
			fields = append(fields, f(x.name, x.value))
		}
	}
	h.queueLocked(Message{Event: "host.expiring", Severity: sev, Link: "/hosts/" + e.Host, Title: title, Fields: fields})
}

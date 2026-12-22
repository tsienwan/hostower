package notify

import (
	"strconv"

	"github.com/tsienwan/hostower/internal/i18n"
)

// 有人从陌生地址登录主机：后台检查（gateway/loginwatch.go）看出以前没见过的来源后交到这里，一台主机一次检查合成一条。
// 这是安全类通知，维护中也照常发；算要紧的，免打扰时段里也马上发。

// HostLogin 是一次从新来源的登录。
type HostLogin struct {
	User   string
	From   string // 来源地址；是清单里别的主机时后面带上它的名字
	Method string // sshd 日志里的写法，比如 publickey；读不到时为空
	At     string
}

// loginListMax 是合成一条时最多列出几个来源。
const loginListMax = 10

// NewHostLogins 发出一台主机上从新来源登录的通知。
func (h *Hub) NewHostLogins(host string, logins []HostLogin) {
	if len(logins) == 0 {
		return
	}
	m := Message{Event: "host.login", Severity: Crit, Link: "/hosts/" + host, Fields: []Field{f(i18n.Tx("主机"), host)}}
	if len(logins) == 1 {
		l := logins[0]
		m.Title = i18n.Tx("有人从新的地址登录了主机：{user}@{host}", "user", l.User, "host", host)
		m.Fields = append(m.Fields, f(i18n.Tx("账号"), l.User), f(i18n.Tx("来源"), l.From), f(i18n.Tx("认证方式"), l.Method), f(i18n.Tx("时间"), l.At))
	} else {
		m.Title = i18n.Tx("有人从 {n} 个新的地址登录了主机：{host}", "n", strconv.Itoa(len(logins)), "host", host)
		for i, l := range logins {
			if i == loginListMax {
				m.Fields = append(m.Fields, f(i18n.Tx("另外还有"), strconv.Itoa(len(logins)-i)))
				break
			}
			v := l.User + " · " + l.From
			if l.Method != "" {
				v += " · " + l.Method
			}
			m.Fields = append(m.Fields, f(i18n.Tx("登录"), v+" · "+l.At))
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.queueLocked(m)
}

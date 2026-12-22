package notify

import (
	"errors"
	"time"

	"github.com/tsienwan/hostower/internal/i18n"
)

// 维护中：自己在重启、搬迁一台主机时，期间不发它的离线、资源、应用、证书、站点通知；审批、执行结果和安全类通知不受影响。
// 到时间自动结束。压住的是“判断”，不是“发送”：结束以后还有问题，照常通知；维护前通知过的问题在期间好了，结束时补一条恢复。
// 存在 host_maintenance 表里，面板重启不丢。设定和提前结束由网关先写审计再调这里。

// Maintenance 是一台主机的维护时段。
type Maintenance struct {
	Until int64  `json:"until"` // 到什么时候（毫秒时间戳）
	At    int64  `json:"at"`    // 什么时候设的
	By    string `json:"by"`    // 谁设的
	// Auto 表示是经面板重启主机时自动设的。
	Auto bool `json:"auto,omitempty"`
}

// MaintenanceMax 是一次最多设多久，免得忘了恢复。
const MaintenanceMax = 30 * 24 * time.Hour

func (h *Hub) loadMaintenance() error {
	rows, err := h.db.Query("SELECT host, until, at, who, auto FROM host_maintenance")
	if err != nil {
		return err
	}
	defer rows.Close()
	h.maint = map[string]Maintenance{}
	for rows.Next() {
		var host string
		var m Maintenance
		if err := rows.Scan(&host, &m.Until, &m.At, &m.By, &m.Auto); err != nil {
			return err
		}
		h.maint[host] = m
	}
	return rows.Err()
}

// inMaintLocked 报告这台主机此刻是不是在维护中。
func (h *Hub) inMaintLocked(host string, now time.Time) bool {
	return h.maint[host].Until > now.UnixMilli()
}

// Maintenances 返回正在维护的主机。
func (h *Hub) Maintenances() map[string]Maintenance {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	out := map[string]Maintenance{}
	for host, m := range h.maint {
		if h.inMaintLocked(host, now) {
			out[host] = m
		}
	}
	return out
}

// CheckMaintenance 校验维护到什么时候。
func CheckMaintenance(until int64, now time.Time) error {
	if until <= now.UnixMilli() {
		return errors.New("维护的结束时间要在现在之后")
	}
	if until > now.Add(MaintenanceMax).UnixMilli() {
		return errors.New("维护时间最长 30 天")
	}
	return nil
}

// SetMaintenance 让一台主机进入维护，已经在维护的改成新的时间。
func (h *Hub) SetMaintenance(host string, m Maintenance) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, err := h.db.Exec(`INSERT INTO host_maintenance (host, until, at, who, auto) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(host) DO UPDATE SET until=excluded.until, at=excluded.at, who=excluded.who, auto=excluded.auto`, host, m.Until, m.At, m.By, m.Auto); err != nil {
		return err
	}
	h.maint[host] = m
	return nil
}

// EndMaintenance 提前结束一台主机的维护，返回它原来是不是在维护中。
func (h *Hub) EndMaintenance(host string) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	was, err := h.dropMaintLocked(host)
	if err == nil {
		h.afterMaintLocked(host)
	}
	return was, err
}

// ForgetMaintenance 清掉一台已经删除的主机的维护，不补任何通知。
func (h *Hub) ForgetMaintenance(host string) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.maintCerts, host)
	return h.dropMaintLocked(host)
}

func (h *Hub) dropMaintLocked(host string) (bool, error) {
	was := h.inMaintLocked(host, time.Now())
	if _, err := h.db.Exec("DELETE FROM host_maintenance WHERE host = ?", host); err != nil {
		return false, err
	}
	delete(h.maint, host)
	return was, nil
}

// expireMaintenance 清掉到了时间的维护，返回刚结束的主机。
func (h *Hub) expireMaintenance(now time.Time) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var ended []string
	for host := range h.maint {
		if h.inMaintLocked(host, now) {
			continue
		}
		if _, err := h.dropMaintLocked(host); err != nil {
			h.log.Warn("清理到期的维护失败", "host", host, "err", err)
			continue
		}
		h.afterMaintLocked(host)
		ended = append(ended, host)
	}
	return ended
}

// afterMaintLocked 处理维护期间压下来、要在结束时补上的：
// 维护前通知过离线、现在在线的，说一声恢复；期间查到的快到期的证书按档位提醒（证书 12 小时才查一次，不等下一轮）。
// 离线、资源、应用、站点都是持续判断的，结束后照常计时，不用在这里补。
func (h *Hub) afterMaintLocked(host string) {
	if t := h.hostState[host]; t != nil && t.online && t.announced {
		t.announced = false
		h.onlineLocked(host)
	}
	held := h.maintCerts[host]
	delete(h.maintCerts, host)
	for _, c := range held {
		h.certExpiringLocked(c)
	}
}

func (h *Hub) onlineLocked(host string) {
	h.queueLocked(Message{Event: "host.online", Severity: OK, Link: "/hosts/" + host,
		Title: i18n.Tx("主机恢复在线：{host}", "host", host), Fields: []Field{f(i18n.Tx("主机"), host)}})
}

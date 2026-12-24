package gateway

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
)

// 删除主机时一并清掉按主机名记下的东西：以后再用这个名字接入另一台机器，
// 不会沿用旧机器的公钥、档位、配额、面板地址，也不会和旧机器的监控曲线接在一起。
// 请求历史和审计不动（审计只追加）。还有定时任务指向这台主机时不让删，免得任务换到新机器上跑。

// hostTables 是按主机名记录、删除主机时要清掉的表，以及写进审计的说明。
var hostTables = []struct{ table, label string }{
	{"known_hosts", "固定的 SSH 公钥"},
	{"ssh_cert_hosts", "SSH 短期证书登录的状态"},
	{"traffic_quotas", "流量配额"},
	{"traffic_daily", "流量统计"},
	{"traffic_counters", "流量计数"},
	{"traffic_alerts", "流量提醒记录"},
	{"resource_alerts", "资源提醒记录"},
	{"cert_alerts", "证书提醒记录"},
	{"site_checks_off", "关掉的网站检查"},
	{"login_sources", "登录来源"},
	{"login_checks", "登录来源检查的时间"},
	{"host_aliases", "别名"},
	{"host_billing", "服务商和费用"},
	{"host_expiry_alerts", "到期提醒记录"},
	{"metrics", "监控历史"},
	{"speedtests", "测速结果"},
	{"agent_models", "助手能用的模型"},
}

// schedulesUsing 列出目标里有这台主机的定时任务名。
func (s *Server) schedulesUsing(host string) []string {
	var out []string
	for _, v := range s.Kernel.Schedules() {
		for _, h := range v.Hosts {
			if h == host {
				out = append(out, v.Name)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// forgetHost 清掉一台已经删除的主机留下的记录，返回清掉了哪些（给审计看）。
func (s *Server) forgetHost(ctx context.Context, host string) []string {
	var cleared []string
	for _, t := range hostTables {
		res, err := s.DB.ExecContext(ctx, "DELETE FROM "+t.table+" WHERE host = ?", host)
		if err != nil {
			s.Log.Warn("清除已删除主机的记录失败", "host", host, "table", t.table, "err", err)
			continue
		}
		if n, _ := res.RowsAffected(); n > 0 {
			cleared = append(cleared, t.label)
		}
	}
	s.sites.forget(host)
	if s.Notify != nil {
		s.Notify.SitesSeen(host, nil)
	}
	// 单独设过的告警线，和没到时间的维护。
	if s.Notify != nil {
		if was, err := s.Notify.ForgetMaintenance(host); err != nil {
			s.Log.Warn("清除已删除主机的维护时间失败", "host", host, "err", err)
		} else if was {
			cleared = append(cleared, "维护时间")
		}
		if len(s.Notify.Lines().Hosts[host]) > 0 {
			if err := s.Notify.SetLines(host, nil); err != nil {
				s.Log.Warn("清除已删除主机的告警线失败", "host", host, "err", err)
			} else {
				cleared = append(cleared, "告警线")
			}
		}
	}
	s.checkups.forget(host)
	s.Aliases.Drop(host)
	// 内存里的流量配额。
	if s.Sampler != nil {
		if _, had := s.Sampler.Quota(host); had {
			s.Sampler.SetQuota(host, nil)
		}
	}
	// 应用的面板地址：apps.panel:<主机>/<实例>。名字里的 % 和 _ 在 LIKE 里有特殊含义，逐条比前缀。
	prefix := appPanelPrefix + host + "/"
	if rows, err := s.DB.QueryContext(ctx, `SELECT key FROM settings WHERE key LIKE ?`, appPanelPrefix+"%"); err == nil {
		var keys []string
		for rows.Next() {
			var k string
			if rows.Scan(&k) == nil && strings.HasPrefix(k, prefix) {
				keys = append(keys, k)
			}
		}
		rows.Close()
		for _, k := range keys {
			s.DB.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, k)
		}
		if len(keys) > 0 {
			cleared = append(cleared, "应用的面板地址")
		}
	}
	// 增强采集自动更新发起过的记录（主机@版本）。
	if s.agentAuto != nil {
		s.agentAuto.mu.Lock()
		changed := false
		for k := range s.agentAuto.sent {
			if strings.HasPrefix(k, host+"@") {
				delete(s.agentAuto.sent, k)
				changed = true
			}
		}
		raw, _ := json.Marshal(s.agentAuto.sent)
		s.agentAuto.mu.Unlock()
		if changed {
			s.saveSetting(agentAutoStateKey, string(raw))
		}
	}
	return cleared
}

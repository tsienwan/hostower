package gateway

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/tsienwan/hostower/internal/hostbill"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/notify"
)

// 主机的服务商、到期日和费用：所有者填的资料，只存数据库，不碰主机。

func (s *Server) knownHost(w http.ResponseWriter, name string) bool {
	if _, ok := s.Kernel.Inventory().Host(name); !ok {
		writeErr(w, 404, "主机不存在")
		return false
	}
	return true
}

func (s *Server) saveHostBilling(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !ownerOnly(w, r) || !s.knownHost(w, name) {
		return
	}
	var in hostbill.Info
	if !readJSON(w, r, &in) {
		return
	}
	in, err := in.Clean()
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if err := hostbill.Save(r.Context(), s.DB, name, in); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.audit(r, audit.Entry{Type: "host.billing.updated", Host: name,
		Detail: map[string]any{"provider": in.Provider, "expires": in.Expires, "cycle": in.Cycle, "price": in.Price, "currency": in.Currency}})
	writeJSON(w, 200, map[string]any{"ok": true})
}

// renewHost 是“已续费”：把到期日按周期往后推。只改面板里的记录，不会替人付款。
func (s *Server) renewHost(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !ownerOnly(w, r) || !s.knownHost(w, name) {
		return
	}
	var in struct {
		Expires string `json:"expires"` // 页面上看到的到期日：点了两次也只推一个周期
	}
	if !readJSON(w, r, &in) {
		return
	}
	next, err := hostbill.Renew(r.Context(), s.DB, name, in.Expires, time.Now())
	if err != nil {
		code := 400
		if errors.Is(err, hostbill.ErrChanged) {
			code = 409
		}
		writeErr(w, code, err.Error())
		return
	}
	s.audit(r, audit.Entry{Type: "host.billing.renewed", Host: name, Detail: map[string]any{"from": in.Expires, "to": next}})
	writeJSON(w, 200, map[string]any{"expires": next})
}

const (
	expiryWatchFirst = 2 * time.Minute
	expiryWatchEvery = 6 * time.Hour
)

// RunHostExpiry 每 6 小时看一遍填过的到期日，快到期的交给通知中心（它按档位去重）。只读面板自己的数据库；没人订阅就不做。
func (s *Server) RunHostExpiry(ctx context.Context) {
	t := time.NewTimer(expiryWatchFirst)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if s.Notify != nil && s.Notify.Subscribed("host.expiring") {
			s.hostExpiryOnce(ctx, time.Now())
		}
		t.Reset(expiryWatchEvery)
	}
}

func (s *Server) hostExpiryOnce(ctx context.Context, now time.Time) {
	all, err := hostbill.All(ctx, s.DB, now)
	if err != nil {
		s.Log.Warn("读取主机的到期日失败", "err", err)
		return
	}
	for _, h := range s.Kernel.Inventory().Hosts() {
		i := all[h.Name]
		if !i.Soon {
			continue
		}
		price := i.Price
		if price != "" {
			price += " " + i.Currency
		}
		s.Notify.HostExpiring(notify.HostExpiry{Host: h.Name, Provider: i.Provider, Expires: i.Expires, Price: price, URL: i.URL, Days: *i.Days})
	}
}

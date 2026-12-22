package gateway

import (
	"errors"
	"net/http"
	"net/netip"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/netcfg"
)

// 登录着面板的设备：列出自己的会话，单独退出某一个；从没登录过的设备或地址登录成功时，审计里标出来，通知中心据此通知。

// client 是一次请求来自哪里：地址、它所在的网段（IPv4 /24、IPv6 /64）和浏览器自报的 User-Agent。
func (s *Server) client(r *http.Request) auth.Client {
	c := auth.Client{IP: clipText(s.clientIP(r), 64), UA: r.UserAgent()}
	if a, err := netip.ParseAddr(c.IP); err == nil {
		c.Net = netcfg.SourceNet(a)
	}
	return c
}

// loggedIn 是每一种登录方式成功之后的最后一步：记下设备和来源、写审计、发会话 Cookie。
func (s *Server) loggedIn(w http.ResponseWriter, r *http.Request, token string, u *auth.User, method, message string, detail map[string]any) {
	seen, err := s.Auth.NoteLogin(token, s.client(r))
	if err != nil {
		s.Log.Warn("记录登录设备失败", "err", err)
	}
	if detail == nil {
		detail = map[string]any{}
	}
	detail["method"], detail["device"] = method, seen.Device
	if seen.NewDevice {
		detail["newDevice"] = true
	}
	if seen.NewSource {
		detail["newSource"] = true
	}
	s.audit(r, audit.Entry{Type: "auth.login", Actor: u.Name, Message: message, Detail: detail})
	s.setSession(w, token)
}

func (s *Server) authSessions(w http.ResponseWriter, r *http.Request) {
	list, err := s.Auth.Sessions(sessionOf(r))
	if err != nil {
		writeErr(w, 500, "读不到登录着的设备")
		return
	}
	writeJSON(w, 200, map[string]any{"sessions": list})
}

// endSession 让自己的另一个会话退出登录。先写审计，写不进去就不退。当前这个用“退出登录”。
func (s *Server) endSession(w http.ResponseWriter, r *http.Request) {
	cur := sessionOf(r)
	list, err := s.Auth.Sessions(cur)
	if err != nil {
		writeErr(w, 500, "读不到登录着的设备")
		return
	}
	id := r.PathValue("id")
	for _, v := range list {
		if v.ID != id {
			continue
		}
		if v.Current {
			writeErr(w, 400, "当前这个设备请用“退出登录”")
			return
		}
		if err := s.auditErr(r, audit.Entry{Type: "auth.session.ended", Message: "让一个登录着的设备退出登录",
			Detail: map[string]any{"device": v.Device, "from": v.IP, "method": v.Method}}); err != nil {
			writeErr(w, 500, "写审计失败，没有修改")
			return
		}
		if err := s.Auth.EndSession(cur, id); err != nil && !errors.Is(err, auth.ErrNoSession) {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	writeErr(w, 404, auth.ErrNoSession.Error())
}

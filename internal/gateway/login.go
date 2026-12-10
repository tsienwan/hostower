package gateway

import (
	"net/http"
	"strings"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/kernel/audit"
)

func (s *Server) bootstrap(w http.ResponseWriter, r *http.Request) {
	need, err := s.Auth.NeedsSetup()
	if err != nil {
		writeErr(w, 500, "数据库不可用")
		return
	}
	out := map[string]any{"version": s.Version, "dev": s.Dev, "setupRequired": need, "user": nil, "started": s.Started.UnixMilli(), "auth": s.loginInfo(),
		// 构建封签和许可证对所有人公开（登录页也显示）：AGPL 要求告诉通过网络使用它的人去哪里拿源代码。
		"build": s.Build, "license": "AGPL-3.0-only", "source": s.sourceURL(),
		// 用 IP 访问时浏览器不允许用 Passkey：页面据此把“添加 Passkey”置灰并说明原因。
		"passkey": s.Auth.PasskeyAvailable()}
	if s.OIDC != nil {
		if on, name := s.OIDC.Enabled(); on {
			out["oidc"] = map[string]any{"name": name}
		}
	}
	if c, err := r.Cookie(cookieName); err == nil {
		if sess, err := s.Auth.Lookup(c.Value); err == nil {
			out["user"] = sess.User
			out["devSession"] = sess.Dev
			out["login"] = sess.Method
			f := s.Auth.Factors(sess.User.ID)
			out["initialPassword"] = f.PasswordInitial
			// 已经有 Passkey 或动态码：提示里就不再要求“添加 Passkey 或动态码”。
			out["secondFactor"] = f.Passkeys > 0 || f.TOTP
			// 还在用默认的管理员用户名（admin）：页面上提醒改掉，别人就少猜对一半。
			out["defaultUsername"] = sess.User.Role == "owner" && sess.User.Name == auth.DefaultOwnerName
			out["paused"] = s.Kernel.Paused()
		}
	}
	writeJSON(w, 200, out)
}

func (s *Server) loginBegin(w http.ResponseWriter, r *http.Request) {
	id, opts, err := s.Auth.LoginBegin()
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ceremony": id, "options": opts})
}

func (s *Server) loginFinish(w http.ResponseWriter, r *http.Request) {
	token, u, err := s.Auth.LoginFinish(r.URL.Query().Get("ceremony"), r.Body)
	if err != nil {
		s.audit(r, audit.Entry{Type: "auth.login.failed", Message: err.Error()})
		fail(w, err)
		return
	}
	s.audit(r, audit.Entry{Type: "auth.login", Actor: u.Name, Message: "Passkey 登录"})
	s.setSession(w, token)
	writeJSON(w, 200, map[string]any{"user": u})
}

func (s *Server) devLogin(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token string }
	if !readJSON(w, r, &in) {
		return
	}
	token, u, err := s.Auth.DevLogin(strings.TrimSpace(in.Token))
	if err != nil {
		s.audit(r, audit.Entry{Type: "auth.login.failed", Message: "开发模式令牌登录：" + err.Error()})
		fail(w, err)
		return
	}
	s.audit(r, audit.Entry{Type: "auth.login", Actor: u.Name, Message: "开发模式令牌登录（未经 Passkey）"})
	s.setSession(w, token)
	writeJSON(w, 200, map[string]any{"user": u})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.Auth.Logout(sessionOf(r))
	// 聊天账号的绑定也是一种“会话”：一起作废。
	s.bot.unbind(r.Context(), "吊销所有会话")
	s.clearSession(w)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) reauthBegin(w http.ResponseWriter, r *http.Request) {
	id, opts, err := s.Auth.ReauthBegin(sessionOf(r).User)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ceremony": id, "options": opts})
}

func (s *Server) reauthFinish(w http.ResponseWriter, r *http.Request) {
	if err := s.Auth.ReauthFinish(sessionOf(r), r.URL.Query().Get("ceremony"), r.Body); err != nil {
		s.audit(r, audit.Entry{Type: "auth.reauth.failed", Message: err.Error()})
		fail(w, err)
		return
	}
	s.audit(r, audit.Entry{Type: "auth.verify", Message: "用 Passkey 验证了身份"})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) passkeys(w http.ResponseWriter, r *http.Request) {
	list, err := s.Auth.Passkeys(sessionOf(r).User.ID)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"passkeys": list})
}

func (s *Server) passkeyBegin(w http.ResponseWriter, r *http.Request) {
	if !s.requireVerified(w, r) {
		return
	}
	id, opts, err := s.Auth.AddBegin(sessionOf(r).User)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ceremony": id, "options": opts})
}

func (s *Server) passkeyFinish(w http.ResponseWriter, r *http.Request) {
	if !s.requireVerified(w, r) {
		return
	}
	q := r.URL.Query()
	if err := s.Auth.AddFinish(sessionOf(r).User, q.Get("ceremony"), q.Get("name"), r.Body); err != nil {
		fail(w, err)
		return
	}
	s.audit(r, audit.Entry{Type: "auth.passkey.added", Message: "新增 Passkey：" + q.Get("name")})
	writeJSON(w, 200, map[string]any{"ok": true})
}

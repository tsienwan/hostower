package gateway

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/tsienwan/hostower/internal/agentbin"
	"github.com/tsienwan/hostower/internal/app"
	"github.com/tsienwan/hostower/internal/kernel/audit"
)

func (s *Server) system(w http.ResponseWriter, r *http.Request) {
	inv := s.Kernel.Inventory()
	writeJSON(w, 200, map[string]any{
		"version": s.Version, "dev": s.Dev, "paused": s.Kernel.Paused(),
		"hosts": len(inv.Hosts()), "groups": len(inv.Groups()), "snippets": len(s.Snippets()),
		"secretsAvailable": s.Secrets.Available(), "publicURL": s.PublicURL, "executors": s.Executors(),
		"agentArchs": agentbin.Available(),
	})
}

func (s *Server) panel(w http.ResponseWriter, r *http.Request) {
	v, err := s.Panel()
	if err != nil {
		writeErr(w, 500, "读取设置失败")
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) savePanel(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	var in map[string]string
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, "请求格式错误")
		return
	}
	// 备用地址决定哪些来源算“本站”：改它要先当场验证身份。
	if cur, err := s.Panel(); err != nil {
		writeErr(w, 500, "读取设置失败")
		return
	} else if altChanged(cur, in["alt_urls"]) && !s.requireVerified(w, r) {
		return
	}
	next, err := s.SavePanel(in)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	// 会话时长立即对新会话生效；监听地址和 TLS 要重启。
	s.Auth.SetSessionTTL(time.Duration(next.SessionMinutes) * time.Minute)
	s.audit(r, audit.Entry{Type: "system.panel.updated", Message: "修改面板设置（监听地址、访问地址、备用地址、TLS 等重启后生效）", Detail: map[string]any{"values": in}})
	s.panel(w, r)
}

// altChanged 报告提交的备用地址和已保存的是否不同（不计分隔符和顺序以外的差别）。
func altChanged(cur app.PanelView, next string) bool {
	split := func(s string) string {
		f := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ',' || r == '，' || unicode.IsSpace(r) })
		for i := range f {
			f[i] = strings.TrimRight(f[i], "/")
		}
		sort.Strings(f)
		return strings.Join(f, " ")
	}
	for _, f := range cur.Fields {
		if f.Key == "alt_urls" {
			return split(f.Stored) != split(next)
		}
	}
	return split(next) != ""
}

func ownerOnly(w http.ResponseWriter, r *http.Request) bool {
	if sessionOf(r).User.Role != "owner" {
		writeErr(w, http.StatusForbidden, "只有所有者可以执行这个操作")
		return false
	}
	return true
}

func (s *Server) pause(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	if err := s.Kernel.SetPaused(r.Context(), actor(sessionOf(r)), true); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"paused": true})
}

// auditRoutine 读取或修改“日常查看要不要写审计”。
func (s *Server) auditRoutine(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPut {
		if !ownerOnly(w, r) {
			return
		}
		var in struct {
			Record bool `json:"record"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		if err := s.Kernel.SetAuditRoutine(r.Context(), actor(sessionOf(r)), in.Record); err != nil {
			fail(w, err)
			return
		}
	}
	writeJSON(w, 200, map[string]any{"record": s.Kernel.AuditRoutine()})
}

func (s *Server) resume(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	if err := s.Kernel.SetPaused(r.Context(), actor(sessionOf(r)), false); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"paused": false})
}

func (s *Server) revokeSessions(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	s.audit(r, audit.Entry{Type: "system.sessions.revoked", Message: "吊销所有会话"})
	toks, _ := s.Auth.AgentTokens()
	if err := s.Auth.RevokeAll(); err != nil {
		writeErr(w, 500, "吊销失败")
		return
	}
	// 聊天账号的绑定也是一种“会话”：一起作废。
	s.bot.unbind(r.Context(), "吊销所有会话")
	// MCP 令牌和会话令牌都吊销了：按助手设的档位一并清掉，一键接入时存下的本体也没用了。
	for _, t := range toks {
		s.forgetAgent(r, t.Name)
	}
	if s.Secrets == nil {
		s.Log.Debug("没有凭据存储，不用删令牌本体")
	} else if all, err := s.Secrets.List(); err == nil {
		for _, m := range all {
			if strings.HasPrefix(m.Name, "mcp/") {
				s.Secrets.Delete(m.Name)
			}
		}
	}
	s.clearSession(w)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) reload(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	if err := s.Reload(); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.audit(r, audit.Entry{Type: "system.config.reloaded", Message: "重新加载主机清单、Snippet 和规则包"})
	writeJSON(w, 200, map[string]any{"ok": true})
}

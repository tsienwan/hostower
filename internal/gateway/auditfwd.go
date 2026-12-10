package gateway

import (
	"net/http"

	"github.com/tsienwan/hostower/internal/auditfwd"
	"github.com/tsienwan/hostower/internal/kernel/audit"
)

// 审计外发的设置：把审计的副本发到面板之外的 syslog 或 Webhook。
// 只有所有者能看和改，改之前要当场验证身份；每次改动都写审计，写不进去就不改。

func (s *Server) auditFwdGet(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	writeJSON(w, 200, s.AuditFwd.Status())
}

type auditFwdBody struct {
	auditfwd.Config
	Token      string `json:"token"`      // Webhook 的令牌；空表示保持原来的
	ClearToken bool   `json:"clearToken"` // 删掉令牌
}

func (s *Server) auditFwdPut(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) || !s.requireVerified(w, r) {
		return
	}
	var in auditFwdBody
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.Token) > 4096 {
		writeErr(w, 400, "令牌太长")
		return
	}
	next, err := in.Config.Validate()
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	old := s.AuditFwd.Config()
	// 先写审计再改：写不进去就不改。这一条本身会在新设置生效后发给新的接收端。
	msg := "关闭审计外发"
	if next.Kind != "" {
		msg = "把审计外发到 " + next.Target()
	}
	if err := s.auditErr(r, audit.Entry{Type: "audit.forward.set", Message: msg,
		Detail: map[string]any{"from": old.Target(), "to": next.Target(), "token": in.Token != "", "clearToken": in.ClearToken}}); err != nil {
		writeErr(w, 500, "写审计失败，没有修改")
		return
	}
	if err := s.AuditFwd.Save(next, in.Token, in.ClearToken); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, s.AuditFwd.Status())
}

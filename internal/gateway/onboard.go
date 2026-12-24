package gateway

import (
	"net/http"
	"strings"

	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 新主机接入（见 AGENTS.md 第 7 条）：所有者在网页上填地址和一次 root 的密码或私钥。
// 网关让 SSH 执行器给这台主机生成一把新密钥（存成凭据 ssh/<主机名>，登录用户是专用账号），
// 按这把凭据把主机加进清单，再把一次性凭据交给内核提交接入请求。一次性凭据不落盘、不进审计和响应，
// 内核只在执行这个请求时把它交给执行器，请求一结束就丢掉。

type onboardBody struct {
	Name        string           `json:"name"`
	Addr        string           `json:"addr"`
	Executor    string           `json:"executor"`
	Tags        []string         `json:"tags"`
	Sensitivity risk.Sensitivity `json:"sensitivity"`
	// 下面是一次性凭据：只用这一次，不保存。
	User       string `json:"user"`
	Password   string `json:"password"`
	PrivateKey string `json:"privateKey"`
	Passphrase string `json:"passphrase"`
}

func (s *Server) onboardHost(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	var in onboardBody
	if !readJSON(w, r, &in) {
		return
	}
	auth := &executor.OneTimeAuth{User: strings.TrimSpace(in.User), Password: in.Password, PrivateKey: strings.TrimSpace(in.PrivateKey), Passphrase: in.Passphrase}
	if auth.User == "" {
		auth.User = "root"
	}
	if auth.PrivateKey != "" {
		auth.PrivateKey += "\n"
	}
	if err := auth.Validate(); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if s.SSHCert == nil {
		writeErr(w, http.StatusServiceUnavailable, "SSH 执行器不可用")
		return
	}
	name := strings.TrimSpace(in.Name)
	cred := "ssh/" + strings.ToLower(name)
	ref := "ref:" + cred
	cur, exists := s.Kernel.Inventory().Host(name)
	if exists && cur.Credential != ref {
		// 只有上次接入没完成的主机（凭据就是接入时生成的那把）可以重新接入。
		writeErr(w, 400, "主机 "+name+" 已存在")
		return
	}
	ex := in.Executor
	if ex == "" {
		ex = "ssh"
	}
	h := inventory.Host{Name: name, Addr: strings.TrimSpace(in.Addr), Executor: ex, Credential: ref, Tags: in.Tags, Sensitivity: in.Sensitivity}
	if exists {
		h.Vars = cur.Vars
	} else if err := s.Aliases.Free(name); err != nil { // 要在生成密钥之前拦下
		writeErr(w, 400, err.Error())
		return
	}
	if err := inventory.Normalize(&h); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if ex != "ssh" && ex != "sim" {
		writeErr(w, 400, "只有用 SSH 连接的主机能这样接入")
		return
	}
	if !s.mustAudit(w, r, "secret.generated", "为接入 "+name+" 生成专用账号的密钥 "+cred, map[string]any{"host": name, "credential": cred}) {
		return
	}
	pub, err := s.SSHCert.NewHostCredential(cred, kernel.OnboardUser)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if err := s.SaveHost(h, !exists); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	typ := "inventory.host.updated"
	if !exists {
		typ = "inventory.host.created"
	}
	s.audit(r, audit.Entry{Type: typ, Host: h.Name, Message: "地址 " + h.Addr + "，敏感度 " + string(h.Sensitivity) + "，等待接入",
		Detail: map[string]any{"executor": h.Executor, "credential": h.Credential, "tags": h.Tags}})
	req, err := s.Kernel.SubmitOnboard(r.Context(), actor(sessionOf(r)), name, pub, auth)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"requests": []*kernel.Request{req}})
}

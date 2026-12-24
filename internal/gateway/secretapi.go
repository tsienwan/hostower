package gateway

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/secrets"
)

func (s *Server) listSecrets(w http.ResponseWriter, r *http.Request) {
	all, err := s.Secrets.List()
	if err != nil {
		writeErr(w, 500, "读取失败")
		return
	}
	// 登录用的密钥（动态码）也在凭据存储里，审计外发的令牌、SSH 短期证书的签发密钥、一键接入的 MCP 令牌、面板自动备份的口令、每个人的记忆密钥也是，但它们不是给主机用的凭据：不列出来。
	list := all[:0]
	for _, m := range all {
		if !strings.HasPrefix(m.Name, "auth/") && !strings.HasPrefix(m.Name, "audit/") && !strings.HasPrefix(m.Name, "sshca/") && !strings.HasPrefix(m.Name, "mcp/") && !strings.HasPrefix(m.Name, "panelbackup/") && !strings.HasPrefix(m.Name, apps.MemorySecretPrefix) {
			list = append(list, m)
		}
	}
	writeJSON(w, 200, map[string]any{"secrets": list, "available": s.Secrets.Available(), "autoKey": s.Secrets.AutoKey()})
}

func (s *Server) putSSHSecret(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	var in struct{ Name, User, PrivateKey, Passphrase string }
	if !readJSON(w, r, &in) {
		return
	}
	if in.User == "" || !strings.Contains(in.PrivateKey, "PRIVATE KEY") {
		writeErr(w, 400, "需要登录用户名和 PEM 格式的私钥")
		return
	}
	if secrets.Reserved(in.Name) {
		writeErr(w, 400, "这个名字是系统自己用的，换一个")
		return
	}
	if in.User == "root" {
		writeErr(w, 400, "不要用 root：请在被管机上建一个受限账号，配合 sudo 白名单")
		return
	}
	body, _ := json.Marshal(executor.SSHCredential{User: in.User, PrivateKey: in.PrivateKey, Passphrase: in.Passphrase})
	if err := s.Secrets.Put(in.Name, body); err != nil {
		code := 400
		if errors.Is(err, secrets.ErrNoMasterKey) {
			code = http.StatusServiceUnavailable
		}
		writeErr(w, code, err.Error())
		return
	}
	s.audit(r, audit.Entry{Type: "secret.updated", Message: "写入凭据 " + in.Name})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) deleteSecret(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	name := r.URL.Query().Get("name")
	if strings.HasPrefix(name, "sshca/") {
		// 签发密钥删了，只剩证书这一条路的主机就连不上了。
		writeErr(w, 400, "这是 SSH 短期证书的签发密钥，不能在这里删除")
		return
	}
	if err := s.Secrets.Delete(name); err != nil {
		writeErr(w, 500, "删除失败")
		return
	}
	s.audit(r, audit.Entry{Type: "secret.deleted", Message: "删除凭据 " + name})
	writeJSON(w, 200, map[string]any{"ok": true})
}

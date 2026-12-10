package gateway

import (
	"net/http"
	"time"

	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/sshca"
)

// SSH 短期证书：开了的主机，面板每次登录都现签一张几分钟有效的证书，不再靠主机上那把长期有效的公钥。
//
// 这里只读状态、改面板这边的开关；主机上要做的事（写 CA、撤 CA、删密钥、加回密钥）都渲染成命令，
// 照常提交给内核判级、审批、执行。签证书和取 CA 私钥都在 SSH 执行器里，这里拿不到私钥。
// 只有所有者能改，每次改动都先写审计。

// simHostKey 是开发模式的模拟主机用的假公钥：模拟主机没有凭据，命令也不会真的执行。
const simHostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHNpbXVsYXRlZC1ob3N0LWtleS1mb3ItZGV2LW1vZGUwMA"

type sshCertStatus struct {
	// Supported 为 false 时这台主机用不了证书，Reason 写明原因。
	Supported bool   `json:"supported"`
	Reason    string `json:"reason,omitempty"`
	// State 是空（没开）、on 或 leaving（正在停用）。
	State string     `json:"state"`
	At    *time.Time `json:"at,omitempty"`
	By    string     `json:"by,omitempty"`
	// Method 是到这台主机的最近一次登录用的：cert、key，或者空（面板启动后还没登录过）。
	Method    string     `json:"method"`
	CertError string     `json:"certError,omitempty"`
	AuthAt    *time.Time `json:"authAt,omitempty"`
	// Fingerprint 是面板 CA 的指纹；还没生成时是空。
	Fingerprint string `json:"fingerprint,omitempty"`
	// Minutes 是每张证书的有效期。
	Minutes int `json:"minutes"`
}

func (s *Server) sshCertHost(w http.ResponseWriter, r *http.Request) (inventory.Host, bool) {
	h, ok := s.Kernel.Inventory().Host(r.PathValue("name"))
	if !ok {
		writeErr(w, 404, "主机不存在")
		return h, false
	}
	return h, true
}

func sshCertSupported(h inventory.Host) string {
	switch h.Executor {
	case "ssh", "sim":
		return ""
	case "local":
		return "这是面板自己所在的主机，命令直接在本机执行，不经过 SSH"
	}
	return "这台主机不是用 SSH 连接的"
}

func (s *Server) sshCertStatus(h inventory.Host) (sshCertStatus, error) {
	st := sshCertStatus{Minutes: int(sshca.Validity.Minutes())}
	if s.SSHCert == nil {
		st.Reason = "SSH 执行器不可用"
		return st, nil
	}
	if st.Reason = sshCertSupported(h); st.Reason != "" {
		return st, nil
	}
	st.Supported = true
	c, ok, err := s.SSHCert.CertHost(h.Name)
	if err != nil {
		return st, err
	}
	if ok {
		st.State, st.By = c.State, c.By
		st.At = &c.At
	}
	if _, fp, ok, err := s.SSHCert.CA(); err != nil {
		return st, err
	} else if ok {
		st.Fingerprint = fp
	}
	if h.Executor == "sim" {
		// 模拟主机没有真的连接：开了就当作用证书连上了。
		if st.State != "" {
			st.Method = "cert"
		} else {
			st.Method = "key"
		}
		return st, nil
	}
	a := s.SSHCert.AuthState(h.Name)
	st.Method, st.CertError = a.Method, a.CertError
	if !a.At.IsZero() {
		st.AuthAt = &a.At
	}
	return st, nil
}

func (s *Server) hostSSHCert(w http.ResponseWriter, r *http.Request) {
	h, ok := s.sshCertHost(w, r)
	if !ok {
		return
	}
	st, err := s.sshCertStatus(h)
	if err != nil {
		writeErr(w, 500, "读取失败")
		return
	}
	writeJSON(w, 200, st)
}

func (s *Server) sshCertKeyLine(h inventory.Host) (string, error) {
	if h.Executor == "sim" {
		return simHostKey, nil
	}
	return s.SSHCert.HostKeyLine(h)
}

type sshCertBody struct {
	Action  string `json:"action"` // enable | disable | dropkey | restorekey
	Preview bool   `json:"preview"`
}

func (s *Server) hostSSHCertAction(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	var in sshCertBody
	if !readJSON(w, r, &in) {
		return
	}
	h, ok := s.sshCertHost(w, r)
	if !ok {
		return
	}
	st, err := s.sshCertStatus(h)
	if err != nil {
		writeErr(w, 500, "读取失败")
		return
	}
	if !st.Supported {
		writeErr(w, 400, st.Reason)
		return
	}
	user := sessionOf(r).User.Name
	var cmd, intent, auditType, auditMsg, next string
	change := false
	switch in.Action {
	case "enable":
		if st.Fingerprint == "" && !in.Preview {
			// 第一次用：生成面板的 CA。先写审计，写不进去就不生成。
			if !s.mustAudit(w, r, "sshcert.ca", "生成 SSH 短期证书的签发密钥", nil) {
				return
			}
		}
		var line string
		if st.Fingerprint == "" && in.Preview {
			// 预览不生成 CA：用占位的公钥渲染，判级结果一样。
			line = simHostKey + " hostower-ca"
		} else if line, err = s.SSHCert.EnsureCA(); err != nil {
			writeErr(w, 500, "生成签发密钥失败："+err.Error())
			return
		}
		if cmd, err = sshca.EnableCommand(line); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		intent = "给 " + h.Name + " 开启 SSH 短期证书登录"
		auditType, auditMsg, next, change = "sshcert.enabled", "开启 "+h.Name+" 的 SSH 短期证书登录", executor.CertOn, true
	case "disable":
		if st.State == "" {
			writeErr(w, 400, "这台主机没有开启短期证书登录")
			return
		}
		key, err := s.sshCertKeyLine(h)
		if err != nil {
			fail(w, err)
			return
		}
		if cmd, err = sshca.DisableCommand(key); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		intent = "停用 " + h.Name + " 的 SSH 短期证书登录"
		// 先记成“正在停用”：面板仍然先试证书，等用密钥登录成功了才真正关掉，所以不会把自己锁在外面。
		auditType, auditMsg, next, change = "sshcert.disabled", "停用 "+h.Name+" 的 SSH 短期证书登录", executor.CertLeaving, true
		if h.Executor == "sim" {
			next = ""
		}
	case "dropkey":
		if st.State != executor.CertOn || st.Method != "cert" {
			writeErr(w, 400, "要先用证书连上这台主机，才能移除原来的密钥：开启之后点“重新连接”，确认当前用的是证书")
			return
		}
		key, err := s.sshCertKeyLine(h)
		if err != nil {
			fail(w, err)
			return
		}
		if cmd, err = sshca.DropKeyCommand(key); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		intent = "从 " + h.Name + " 上移除原来的 SSH 密钥"
	case "restorekey":
		key, err := s.sshCertKeyLine(h)
		if err != nil {
			fail(w, err)
			return
		}
		if cmd, err = sshca.RestoreKeyCommand(key); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		intent = "把原来的 SSH 密钥加回 " + h.Name
	default:
		writeErr(w, 400, "不认识的操作")
		return
	}
	plan := []plannedTarget{{host: h.Name, command: cmd}}
	if in.Preview {
		s.submitPlan(w, r, plan, true, kernel.Strategy{}, func(int) string { return intent }, "")
		return
	}
	reqs, err := s.submitPlanned(r.Context(), actor(sessionOf(r)), plan, kernel.Strategy{}, func(int) string { return intent }, "")
	if err != nil {
		fail(w, err)
		return
	}
	if change {
		// 请求提交了才改开关。开关只决定“登录时先不先试证书”，证书没通过会退回密钥：
		// 请求还没批准、被拒绝或者执行失败时，主机照样连得上。
		if !s.mustAudit(w, r, auditType, auditMsg, map[string]any{"host": h.Name}) {
			return
		}
		if err := s.SSHCert.SetCertHost(h.Name, next, user); err != nil {
			writeErr(w, 500, "保存失败："+err.Error())
			return
		}
	}
	writeJSON(w, 200, map[string]any{"requests": reqs})
}

package gateway

import (
	"net/http"
	"strings"

	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// appAutoApprove 只处理所有者在网页上选中的系统更新，不接受客户端提交更新命令、目标或等级。
func (s *Server) appAutoApprove(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	var in struct {
		Items []kernel.AppApproval `json:"items"`
		Typed string               `json:"typed"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.Items) == 0 || len(in.Items) > kernel.MaxAppApprovals {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	sess := sessionOf(r)
	proof := kernel.Proof{Typed: strings.TrimSpace(in.Typed)}
	// 在网关只决定是否消耗这一次验证。内核持锁重新核对所有条件，不能靠这里的预读放行。
	for _, item := range in.Items {
		if cur, err := s.Kernel.Get(item.ID); err == nil && cur.Level == risk.L2 && cur.State == kernel.StatePending {
			proof.Reauthed = s.Auth.ConsumeReauth(sess)
			proof.DevBypass = proof.Reauthed && sess.Dev
			break
		}
	}
	reqs, err := s.Kernel.ApproveAppUpdates(r.Context(), in.Items, actor(sess), proof)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"requests": reqs})
}

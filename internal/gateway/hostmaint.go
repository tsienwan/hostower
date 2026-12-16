package gateway

import (
	"encoding/json"
	"net/http"

	"github.com/tsienwan/hostower/internal/hostmaint"
	"github.com/tsienwan/hostower/internal/kernel"
)

// 主机页的“系统维护”：检查是只读查询；升级、重启、修复主机名都只是生成请求，判级、审批、审计照常。

func (s *Server) maintStatus(w http.ResponseWriter, r *http.Request) (hostmaint.Status, bool) {
	name := r.PathValue("name")
	if _, ok := s.Kernel.Inventory().Host(name); !ok {
		writeErr(w, 404, "主机不存在")
		return hostmaint.Status{}, false
	}
	out, _, err := s.Kernel.Query(r.Context(), actor(sessionOf(r)), name, hostmaint.StatusCommand)
	if err != nil {
		fail(w, err)
		return hostmaint.Status{}, false
	}
	return hostmaint.Parse(out), true
}

// hostMaint 报告登录账号的权限、主机名能不能解析、可升级的软件包、要不要重启。
func (s *Server) hostMaint(w http.ResponseWriter, r *http.Request) {
	st, ok := s.maintStatus(w, r)
	if !ok {
		return
	}
	writeJSON(w, 200, st)
}

// hostMaintAction 按检查结果拼出命令，生成请求：upgrade（升级软件包）、reboot（一分钟后重启）、fix-hostname（修复主机名解析）。
func (s *Server) hostMaintAction(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, "请求格式不对")
		return
	}
	var plan func(hostmaint.Status) (string, error)
	var intent string
	switch in.Action {
	case "upgrade":
		plan, intent = hostmaint.UpgradeCommand, "升级系统软件包"
	case "reboot":
		plan, intent = hostmaint.RebootCommand, "重启主机"
	case "fix-hostname":
		plan, intent = hostmaint.HostnameFixCommand, "修复主机名解析"
	default:
		writeErr(w, 400, "不认识的操作")
		return
	}
	st, ok := s.maintStatus(w, r)
	if !ok {
		return
	}
	cmd, err := plan(st)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	name := r.PathValue("name")
	req, err := s.Kernel.SubmitCommand(r.Context(), actor(sessionOf(r)), kernel.CommandSpec{
		Hosts: []string{name}, Commands: map[string]string{name: cmd}, Intent: intent,
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, req)
}

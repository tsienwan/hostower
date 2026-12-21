package gateway

import (
	"fmt"
	"net/http"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
)

// ---------- 开启命令行版 Agent（Hermes、OpenClaw）的接口服务 ----------
//
// 网页上的 /link/agent 先把别的应用交来的接口密钥存成应用密钥，再调这里：
// 提交一个普通请求，写好接口服务的开关、监听地址、端口，密钥经标准输入交给命令，然后重启网关（命令见 apps.PlanAgentAPI）。
// 这个请求照常判级、审批、写审计；命令和审计里只有应用密钥的引用。容器版不走这里，走“修改设置”。

type appAgentAPIBody struct {
	Host     string `json:"host"`
	Instance string `json:"instance"`
	Bind     string `json:"bind"`
	Port     string `json:"port"`
	Secret   string `json:"secret"` // 应用密钥的名字
	Preview  bool   `json:"preview"`
}

func (s *Server) appAgentAPI(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	var in appAgentAPIBody
	if !readJSON(w, r, &in) {
		return
	}
	if !apps.InstanceRe.MatchString(in.Instance) {
		writeErr(w, 400, "实例名不合法")
		return
	}
	if !appSecretRe.MatchString(in.Secret) {
		writeErr(w, 400, "应用密钥的名字不合法")
		return
	}
	if s.Secrets == nil {
		writeErr(w, 500, "凭据存储不可用")
		return
	}
	if _, err := s.Secrets.Get("app/" + in.Secret); err != nil {
		writeErr(w, 400, "应用密钥 "+in.Secret+" 不存在或读不出来")
		return
	}
	ha := s.installedRecords(r.Context(), actor(sessionOf(r)), []string{in.Host})[0]
	if ha.Error != "" {
		writeErr(w, 400, ha.Host+"："+ha.Error)
		return
	}
	var rec *apps.Record
	for i := range ha.Installed {
		if ha.Installed[i].Instance == in.Instance {
			rec = &ha.Installed[i].Record
		}
	}
	if rec == nil {
		writeErr(w, 400, fmt.Sprintf("%s 上没有实例 %s", in.Host, in.Instance))
		return
	}
	a, ok := s.apps.Get(rec.App)
	if !ok || !a.AgentAPIScript() {
		writeErr(w, 400, in.Instance+"：这个应用不能这样开启接口服务")
		return
	}
	cmd, err := a.PlanAgentAPI(*rec, in.Bind, in.Port)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	pt := plannedTarget{host: in.Host, command: cmd}
	pt.input = &kernel.Input{Kind: "dotenv", Label: in.Instance + " 的接口密钥", Env: []kernel.EnvRef{{Env: a.AgentAPIKeyEnv(), Ref: "app/" + in.Secret}}}
	pt.group = "agentapi:" + in.Secret + ";"
	intent := func(int) string { return "开启 " + in.Instance + " 的接口服务" }
	s.submitPlan(w, r, []plannedTarget{pt}, in.Preview, kernel.Strategy{}, intent, "app-api:"+a.Name+"@"+a.Version)
}

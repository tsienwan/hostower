package gateway

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
)

// ---------- 一键把 Agent 接到 Hostower 的 MCP 入口 ----------
//
// 接入：所有者当场验证后，网关签发一个 MCP 令牌（和“设置 → 安全 → MCP 接入”签发的是同一种，同样写审计），
// 令牌本体存成凭据 mcp/<编号>，不回给浏览器；再提交一个普通请求，执行时从标准输入把令牌写进 Agent 的 .env。
// 这个请求照常判级、审批、写审计，命令和审计里只有凭据的引用。
// 断开：吊销令牌、删掉凭据，再提交一个删配置的请求。
// 令牌按“主机.实例”命名，同一个实例只有一个；重新接入会先吊销旧的。

// mcpSecretName 是存令牌本体的凭据名（令牌编号可能有大写，转成十六进制才合凭据名的规则）。
func mcpSecretName(tokenID string) string { return "mcp/" + hex.EncodeToString([]byte(tokenID)) }

// mcpTokenNameFor 是给某个实例签发的令牌名：主机名和实例名，用点连起来，不合规的字符换成短横线，最长 40 个字符。
func mcpTokenNameFor(host, inst string) string {
	var b strings.Builder
	for _, c := range host + "." + inst {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_' {
			b.WriteRune(c)
		} else {
			b.WriteByte('-')
		}
	}
	name := b.String()
	if len(name) > 40 {
		name = name[:40]
	}
	return name
}

// dropMCPToken 吊销一个令牌并删掉存着的本体（没存过也无妨），写审计；why 是写进审计详情的原因（disconnect、reconnect、submit-failed）。
func (s *Server) dropMCPToken(r *http.Request, t auth.MCPToken, why string) error {
	if _, err := s.Auth.RevokeMCPToken(t.ID); err != nil {
		return err
	}
	s.forgetMCPSecret(t.ID)
	s.audit(r, audit.Entry{Type: "mcp.token.revoked", Message: "吊销 MCP 令牌 " + t.Name, Detail: map[string]any{"id": t.ID, "reason": why}})
	if why == "disconnect" {
		s.forgetAgent(r, t.Name) // 换新令牌时名称不变，档位保留
	}
	return nil
}

// findMCPToken 按名字找令牌。
func (s *Server) findMCPToken(name string) (*auth.MCPToken, error) {
	all, err := s.Auth.MCPTokens()
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].Name == name {
			return &all[i], nil
		}
	}
	return nil, nil
}

type appMCPBody struct {
	Host       string `json:"host"`
	Instance   string `json:"instance"`
	Days       int    `json:"days"`
	Disconnect bool   `json:"disconnect"`
	Preview    bool   `json:"preview"`
}

// appMCP 接入或断开。预览不签发令牌，只给出要执行的命令和等级。
func (s *Server) appMCP(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	var in appMCPBody
	if !readJSON(w, r, &in) {
		return
	}
	if !apps.InstanceRe.MatchString(in.Instance) {
		writeErr(w, 400, "实例名不合法")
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
	if !ok || !a.MCPCapable() {
		writeErr(w, 400, in.Instance+"：这个应用不能接入 Hostower 的 MCP")
		return
	}
	cmd, err := a.PlanMCP(*rec, s.PublicURL+"/mcp", !in.Disconnect)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	name := mcpTokenNameFor(in.Host, in.Instance)
	pt := plannedTarget{host: in.Host, command: cmd}
	intent := func(int) string { return "把 " + in.Instance + " 接入 Hostower 的 MCP" }
	if in.Disconnect {
		intent = func(int) string { return "断开 " + in.Instance + " 和 Hostower 的 MCP" }
	}
	source := "app-mcp:" + a.Name + "@" + a.Version
	if in.Preview {
		if !in.Disconnect {
			// 预览时还没有令牌：引用一个占位名，只为让页面看到标准输入从哪来。
			pt.input = &kernel.Input{Kind: "dotenv", Label: in.Instance + " 的 MCP 令牌", Env: []kernel.EnvRef{{Env: apps.MCPEnv, Ref: "mcp/new"}}}
		}
		s.submitPlan(w, r, []plannedTarget{pt}, true, kernel.Strategy{}, intent, source)
		return
	}

	old, err := s.findMCPToken(name)
	if err != nil {
		writeErr(w, 500, "读取 MCP 令牌失败")
		return
	}
	if in.Disconnect {
		// 先吊销：令牌立刻失效，删配置的请求批不批都不影响这一点。
		if old != nil {
			if err := s.dropMCPToken(r, *old, "disconnect"); err != nil {
				writeErr(w, 500, "吊销失败")
				return
			}
		}
		s.submitPlan(w, r, []plannedTarget{pt}, false, kernel.Strategy{}, intent, source)
		return
	}

	// 接入：签发令牌要当场验证，和在设置页签发一样。
	if !s.requireVerified(w, r) {
		return
	}
	if old != nil {
		if err := s.dropMCPToken(r, *old, "reconnect"); err != nil {
			writeErr(w, 500, "吊销旧令牌失败")
			return
		}
	}
	t, input, err := s.issueMCPToken(r, name, in.Days, in.Instance+" 的 MCP 令牌", map[string]any{"host": in.Host, "instance": in.Instance})
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	pt.input = input
	reqs, err := s.submitPlanned(r.Context(), actor(sessionOf(r)), []plannedTarget{pt}, kernel.Strategy{}, intent, source)
	if err != nil {
		// 请求没交上去：令牌留着也没用，收回。
		s.dropMCPToken(r, *t, "submit-failed")
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"requests": reqs, "token": t})
}

// issueMCPToken 签发一个 MCP 令牌，本体存成凭据，不回给浏览器；返回的输入在执行时从标准输入把它交给命令，请求里只有引用。
// 签发要写审计，写不进就收回。调用方已经当场验证过所有者。
func (s *Server) issueMCPToken(r *http.Request, name string, days int, label string, detail map[string]any) (*auth.MCPToken, *kernel.Input, error) {
	if s.Secrets == nil {
		return nil, nil, errors.New("存不下令牌")
	}
	token, t, err := s.Auth.CreateMCPToken(sessionOf(r).User.ID, name, days)
	if err != nil {
		return nil, nil, err
	}
	ref := mcpSecretName(t.ID)
	if err := s.Secrets.Put(ref, []byte(token)); err != nil {
		s.Auth.RevokeMCPToken(t.ID)
		return nil, nil, errors.New("存不下令牌")
	}
	detail["id"], detail["name"], detail["days"] = t.ID, t.Name, days
	if err := s.auditErr(r, audit.Entry{Type: "mcp.token.created", Message: "签发 MCP 令牌 " + t.Name, Detail: detail}); err != nil {
		s.Auth.RevokeMCPToken(t.ID)
		s.Secrets.Delete(ref)
		return nil, nil, errors.New("写审计失败，没有签发")
	}
	return t, mcpInput(t.ID, label), nil
}

// mcpInput 是从标准输入交给命令的那一行令牌；请求里只有引用。
func mcpInput(tokenID, label string) *kernel.Input {
	return &kernel.Input{Kind: "dotenv", Label: label, Env: []kernel.EnvRef{{Env: apps.MCPEnv, Ref: mcpSecretName(tokenID)}}}
}

// hasMCPSecret 看令牌的本体还在不在。
func (s *Server) hasMCPSecret(tokenID string) bool {
	if s.Secrets == nil {
		return false
	}
	_, err := s.Secrets.Get(mcpSecretName(tokenID))
	return err == nil
}

// forgetMCPSecret 在令牌被吊销以后删掉存着的本体（不是一键接入签发的，本来就没有，删了也无妨）。
func (s *Server) forgetMCPSecret(tokenID string) {
	if s.Secrets != nil {
		s.Secrets.Delete(mcpSecretName(tokenID))
	}
}

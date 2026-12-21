package apps

import (
	"os/exec"
	"strings"
	"testing"
)

func TestPlanAgentAPI(t *testing.T) {
	c := catalog(t)
	a, ok := c.Get("hermes-agent")
	if !ok || !a.AgentAPIScript() {
		t.Fatal("命令行版 Hermes 应该能开启接口服务")
	}
	rec := Record{App: "hermes-agent", Type: a.Type, Instance: "hermes-agent", Bins: []string{"hermes"}}
	cmd, err := a.PlanAgentAPI(rec, "10.8.0.2", "8642") // hygiene:allow（内网网段的测试地址）
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`$HOME/.hermes/.env`, "API_SERVER_ENABLED|API_SERVER_KEY|API_SERVER_HOST|API_SERVER_PORT",
		`"$HOME/.local/bin/hermes" gateway restart --yes --detach`, `"$HOME/.local/bin/hermes" gateway ensure`,
		"http://10.8.0.2:8642/v1/models"} { // hygiene:allow（内网网段的测试地址）
		if !strings.Contains(cmd, want) {
			t.Errorf("命令里缺 %q：\n%s", want, cmd)
		}
	}
	// 密钥只从标准输入来：命令自己写进 .env 的只有开关、地址、端口三行。
	if !strings.Contains(cmd, `printf '\''API_SERVER_ENABLED=true\nAPI_SERVER_HOST=%s\nAPI_SERVER_PORT=%s\n'\''`) || strings.Count(cmd, "API_SERVER_KEY") != 2 {
		t.Errorf("命令里不该有密钥：\n%s", cmd)
	}
	if sh, err := exec.LookPath("sh"); err == nil {
		if out, err := exec.Command(sh, "-n", "-c", cmd).CombinedOutput(); err != nil {
			t.Errorf("命令有语法错误：%v\n%s", err, out)
		}
	}

	// 监听所有网卡时，试连走本机地址。
	cmd, err = a.PlanAgentAPI(rec, BindAll, "9000")
	if err != nil || !strings.Contains(cmd, "http://127.0.0.1:9000/v1/models") {
		t.Errorf("0.0.0.0 时应该试连本机：%v\n%s", err, cmd)
	}

	for _, bad := range [][2]string{{"192.0.2.1;id", "8642"}, {"127.0.0.1", "0"}, {"127.0.0.1", "8642;id"}, {"", "8642"}} {
		if _, err := a.PlanAgentAPI(rec, bad[0], bad[1]); err == nil {
			t.Errorf("%v 应该被拒绝", bad)
		}
	}
	for _, name := range []string{"hermes-docker", "openclaw-docker", "codex"} {
		if b, ok := c.Get(name); ok && b.AgentAPIScript() {
			t.Errorf("%s 不该走命令行版的开启方式", name)
		}
	}
	if _, err := a.PlanAgentAPI(Record{App: "hermes-agent", Instance: "x y", Bins: []string{"hermes"}}, "127.0.0.1", "8642"); err == nil {
		t.Error("实例名不合法时应该拒绝")
	}
}

func TestPlanAgentAPIOpenClaw(t *testing.T) {
	c := catalog(t)
	a, ok := c.Get("openclaw")
	if !ok || !a.AgentAPIScript() || a.AgentAPIKeyEnv() != "OPENCLAW_GATEWAY_TOKEN" {
		t.Fatal("命令行版 OpenClaw 应该能开启接口服务，标准输入的变量名是 OPENCLAW_GATEWAY_TOKEN")
	}
	rec := Record{App: "openclaw", Type: a.Type, Instance: "openclaw", Bins: []string{"openclaw"}}
	cmd, err := a.PlanAgentAPI(rec, "10.8.0.2", "18789") // hygiene:allow（内网网段的测试地址）
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"$HOME/.local/bin/openclaw" config set --batch-file "$f"`, `"path":"gateway.bind","value":"custom"`,
		`"path":"gateway.customBindHost","value":"10.8.0.2"`, `"path":"gateway.port","value":18789`, // hygiene:allow（内网网段的测试地址）
		`"path":"gateway.http.endpoints.chatCompletions.enabled","value":true`, `gateway status --json --no-probe`, `gateway restart`,
		`gateway --force`, "http://10.8.0.2:18789/v1/models"} { // hygiene:allow（内网网段的测试地址）
		if !strings.Contains(cmd, want) {
			t.Errorf("命令里缺 %q：\n%s", want, cmd)
		}
	}
	if sh, err := exec.LookPath("sh"); err == nil {
		if out, err := exec.Command(sh, "-n", "-c", cmd).CombinedOutput(); err != nil {
			t.Errorf("命令有语法错误：%v\n%s", err, out)
		}
	}
	// 本机回环和所有网卡用 OpenClaw 自己的监听方式，不写指定地址。
	for bind, mode := range map[string]string{BindLocal: "loopback", BindAll: "lan"} {
		cmd, err := a.PlanAgentAPI(rec, bind, "18789")
		if err != nil || !strings.Contains(cmd, `"path":"gateway.bind","value":"`+mode+`"`) || strings.Contains(cmd, "customBindHost") ||
			!strings.Contains(cmd, "http://127.0.0.1:18789/v1/models") {
			t.Errorf("%s 应该用 %s：%v\n%s", bind, mode, err, cmd)
		}
	}
}

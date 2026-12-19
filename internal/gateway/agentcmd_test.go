package gateway

import (
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 容器版助手和交给主 Agent 的命令：内容固定，判级不高于 L1；不认识的种类、不合规的实例名直接拒绝。
func TestAgentCommand(t *testing.T) {
	cases := []struct {
		kind, container, dir string
		write, lead          bool
		want                 []string
	}{
		{"claude", "", "/srv/app", false, false, []string{"cd /srv/app && ", "claude -p "}},
		{"claude", "", "/srv/app", true, true, []string{"--permission-mode acceptEdits", "--allowedTools mcp__hostower", "主 Agent"}},
		{"hermes", "hermes", "", false, false, []string{"docker exec -u hermes hermes hermes chat -Q -q "}},
		{"openclaw", "claw-1", "", false, true, []string{"docker exec claw-1 openclaw agent exec ", `"group:runtime"`}},
	}
	for _, c := range cases {
		cmd, err := agentCommand(c.kind, c.container, c.dir, "check the nginx config", c.write, c.lead)
		if err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		for _, w := range c.want {
			if !strings.Contains(cmd, w) {
				t.Errorf("%+v: 命令里应该有 %q：%s", c, w, cmd)
			}
		}
		if c.container != "" && strings.Contains(cmd, "PATH=") {
			t.Errorf("容器里的命令不该带主机上的 PATH：%s", cmd)
		}
		if lvl := risk.New().Classify(cmd).Level; lvl > risk.L1 {
			t.Errorf("%+v: 判成了 %v：%s", c, lvl, cmd)
		}
	}
	for _, bad := range [][3]string{{"claude", "box", ""}, {"hermes", "bad name;rm", ""}, {"nope", "", "/srv"}, {"codex", "", "relative"}} {
		if _, err := agentCommand(bad[0], bad[1], bad[2], "x", false, false); err == nil {
			t.Errorf("%v 应该被拒绝", bad)
		}
	}
}

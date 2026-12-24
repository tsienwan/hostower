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
		{"hermes", "hermes", "", false, false, []string{" | docker exec -i -u hermes hermes sh -c ", " hostower hermes chat --format stream-json -q ", " --continue hostower-", "docker exec -u hermes hermes python3 -c ", "; exit $c"}},
		{"openclaw", "claw-1", "", false, true, []string{" | docker exec -i claw-1 sh -c ", " hostower openclaw agent exec ", `"group:runtime"`}},
	}
	for _, c := range cases {
		cmd, err := agentCommand(chatPeer{Kind: c.kind, Container: c.container, Dir: c.dir}, "check the nginx config", c.write, c.lead, agentTune{})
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
		if _, err := agentCommand(chatPeer{Kind: bad[0], Container: bad[1], Dir: bad[2]}, "x", false, false, agentTune{}); err == nil {
			t.Errorf("%v 应该被拒绝", bad)
		}
	}
}

// 指定模型和思考强度：每种助手用它自己的参数，等级不变；模型名和档位都要核对。
func TestAgentTune(t *testing.T) {
	for _, c := range []struct {
		kind, container, model, effort, want string
	}{
		{"claude", "", "opus", "xhigh", `claude -p hi --output-format stream-json --verbose --settings '{"showThinkingSummaries":true}' --model opus --effort xhigh`},
		{"codex", "", "gpt-6.2-sol", "high", "--sandbox read-only -m gpt-6.2-sol -c model_reasoning_effort=high hi"},
		{"agy", "", "", "none", "--mode plan --effort none"},
		{"openclaw", "claw", "openai/gpt-6.2-sol", "none", "--timeout 600 --model openai/gpt-6.2-sol --thinking off --config-override "},
		{"hermes", "hermes", "~openai/gpt-sol-latest", "max", "hermes chat --format stream-json -q hi -m '~openai/gpt-sol-latest' --reasoning max --continue hostower-"},
		{"hermes", "hermes", "", "", "hermes chat --format stream-json -q hi --continue hostower-"},
	} {
		cmd, err := agentCommand(chatPeer{Kind: c.kind, Container: c.container, Dir: "/srv/app"}, "hi", false, false, agentTune{Model: c.model, Effort: c.effort})
		if err != nil || !strings.Contains(cmd, c.want) {
			t.Errorf("%+v：%v %s", c, err, cmd)
		}
		if lvl := risk.New().Classify(cmd).Level; lvl != risk.L1 {
			t.Errorf("%+v：判成了 %v", c, lvl)
		}
	}
	for _, bad := range []struct{ kind, model, effort string }{
		{"claude", "-x", ""}, {"claude", "a b", ""}, {"claude", "opus;reboot", ""}, {"claude", "", "none"}, {"codex", "", "high -s danger-full-access"}, {"hermes", "", "persistent"}, {"claude", "", "ultra"},
	} {
		if cmd, err := agentCommand(chatPeer{Kind: bad.kind, Dir: "/srv/app"}, "hi", false, false, agentTune{Model: bad.model, Effort: bad.effort}); err == nil {
			t.Errorf("%+v 应该被拒绝：%s", bad, cmd)
		}
	}
}

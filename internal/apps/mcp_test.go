package apps

import (
	"strings"
	"testing"
)

func TestPlanMCP(t *testing.T) {
	c := catalog(t)
	const ep = "https://hostower.example.com/mcp"
	cases := []struct {
		app, inst, bin string
		want           []string // 接入命令里必须有的
	}{
		{"hermes-docker", "hermes-docker", "", []string{"docker exec -i -u hermes hermes-docker sh -c", "/opt/data/.env",
			"docker exec -u hermes hermes-docker hermes config set mcp_servers.hostower.url https://hostower.example.com/mcp",
			"mcp_servers.hostower.headers.Authorization 'Bearer ${HOSTOWER_MCP_TOKEN}'", "hermes mcp test hostower"}},
		{"hermes-agent", "hermes-agent", "hermes", []string{`$HOME/.hermes/.env`, `"$HOME/.local/bin/hermes" config set mcp_servers.hostower.url`, "mcp test hostower"}},
		{"openclaw-docker", "openclaw-docker", "", []string{"$HOME/.openclaw/.env", `openclaw mcp set hostower '{"url":"https://hostower.example.com/mcp","transport":"streamable-http","headers":{"Authorization":"Bearer ${HOSTOWER_MCP_TOKEN}"}}'`,
			"docker restart openclaw-docker", "openclaw mcp probe hostower"}},
		{"openclaw", "openclaw", "openclaw", []string{`"$HOME/.local/bin/openclaw" mcp set hostower`, "mcp probe hostower"}},
		{"claude-code", "claude-code", "claude", []string{`cat > "$a/mcp.env"`, `[ -r "$a/mcp.env" ] && . "$a/mcp.env"`,
			`"$HOME/.local/bin/claude" mcp add -s user --transport http hostower https://hostower.example.com/mcp -H 'Authorization: Bearer ${HOSTOWER_MCP_TOKEN}'`, "curl -sS"}},
		{"codex", "codex", "codex", []string{`cat > "$a/mcp.env"`, `"$HOME/.local/bin/codex" mcp add hostower --url https://hostower.example.com/mcp --bearer-token-env-var HOSTOWER_MCP_TOKEN`, "curl -sS"}},
	}
	for _, tc := range cases {
		a, ok := c.Get(tc.app)
		if !ok || !a.MCPCapable() {
			t.Fatalf("%s 应该能一键接入", tc.app)
		}
		rec := Record{App: a.Name, Type: a.Type, Instance: tc.inst}
		if tc.bin != "" {
			rec.Bins = []string{tc.bin}
		}
		on, err := a.PlanMCP(rec, ep, true)
		if err != nil {
			t.Fatalf("%s：%v", tc.app, err)
		}
		for _, w := range tc.want {
			if !strings.Contains(on, w) {
				t.Errorf("%s 的接入命令里没有 %q：\n%s", tc.app, w, on)
			}
		}
		if strings.Contains(on, "hto_") {
			t.Errorf("%s 的命令里不该出现令牌本体", tc.app)
		}
		off, err := a.PlanMCP(rec, "", false)
		if err != nil {
			t.Fatalf("%s 断开：%v", tc.app, err)
		}
		removed := strings.Contains(off, `grep -v "^HOSTOWER_MCP_TOKEN="`) || strings.Contains(off, `rm -f "$a/mcp.env"`)
		if !removed || strings.Contains(off, "cat;") || strings.Contains(off, "cat >") || strings.Contains(off, "mcp test") || strings.Contains(off, "mcp probe") || strings.Contains(off, "mcp add") {
			t.Errorf("%s 的断开命令不对：\n%s", tc.app, off)
		}
	}
	// 别的应用、不像样的地址都不行。
	if a, _ := c.Get("deepseek-harness"); a != nil && a.MCPCapable() {
		t.Error("DeepSeek Harness 还没有一键接入")
	}
	// Codex 重新配 API Key 时，接入过的 MCP 那一段要补回 config.toml。
	cx, _ := c.Get("codex")
	ap, err := cx.PlanAIConfig(Record{App: "codex", Type: cx.Type, Instance: "codex", Bins: []string{"codex"}}, AIConfig{Provider: "openai"})
	if err != nil || !strings.Contains(ap.Command, `[ -r "$a/mcp.url" ]`) {
		t.Errorf("Codex 的配置命令没有补回 MCP：%v", err)
	}
	a, _ := c.Get("hermes-docker")
	rec := Record{App: a.Name, Type: a.Type, Instance: "hermes-docker"}
	for _, bad := range []string{"ftp://example.com/mcp", "https://example.com/mcp?x=1", "https://example.com/'mcp", "https://example.com/${X}", "https://u:p@example.com/mcp"} {
		if _, err := a.PlanMCP(rec, bad, true); err == nil {
			t.Errorf("地址 %q 应该被拒绝", bad)
		}
	}
	if _, err := a.PlanMCP(Record{App: "other", Instance: "x"}, "https://example.com/mcp", true); err == nil {
		t.Error("实例和应用对不上时应该拒绝")
	}
}

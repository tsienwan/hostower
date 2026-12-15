package apps

import (
	"os"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func aiRec(c *Catalog, name string, cfg map[string]string) (*App, Record) {
	a, _ := c.Get(name)
	return a, Record{App: name, Type: a.Type, Instance: name, Version: a.Version, Bins: a.Bins(), Config: cfg}
}

// OpenClaw：供应商写成它配置里的一个自定义供应商，用它自己的 config patch 合并；Key 合并进 ~/.openclaw/.env。
func TestAIConfigOpenClaw(t *testing.T) {
	c := catalog(t)
	e := risk.New()
	a, rec := aiRec(c, "openclaw", nil)
	if a.AI == nil || len(a.AI.Providers) < 5 {
		t.Fatalf("OpenClaw 应有供应商预置：%+v", a.AI)
	}
	p, err := a.PlanAIConfig(rec, AIConfig{Provider: "deepseek", Model: "deepseek-v4-pro", Secret: "deepseek-key"})
	if err != nil {
		t.Fatal(err)
	}
	if p.KeyEnv != "HOSTOWER_PROVIDER_API_KEY" || p.KeyRef != "app/deepseek-key" || !p.Dotenv {
		t.Errorf("密钥送法不对：%+v", p)
	}
	for _, s := range []string{`e="$HOME/.openclaw/.env"`, `grep -v '^HOSTOWER_PROVIDER_API_KEY=' "$e"; cat; }`, `"primary": "hostower/deepseek-v4-pro"`, `"api": "anthropic-messages"`,
		`"baseUrl": "https://api.deepseek.com/anthropic"`, `"apiKey": "${HOSTOWER_PROVIDER_API_KEY}"`, `"$HOME/.local/bin/openclaw" config patch --file "$a/patch.json" --replace-path models.providers.hostower.models </dev/null`, `> "$a/config.json"`} { // hygiene:allow 供应商公开的接口地址
		if !strings.Contains(p.Command, s) {
			t.Errorf("命令里缺少 %q：\n%s", s, p.Command)
		}
	}
	for _, s := range []string{"config.env", "secret.env", "hostower-app"} {
		if strings.Contains(p.Command, s) {
			t.Errorf("OpenClaw 的配置不该写 %s：\n%s", s, p.Command)
		}
	}
	if got := e.Classify(p.Command); got.Level != risk.L1 {
		t.Errorf("配置命令应是 L1，得到 %s：%+v", got.Level, got.Findings)
	}
	// 自定义接口：要选协议、填地址。
	p, err = a.PlanAIConfig(rec, AIConfig{Provider: "custom", BaseURL: "https://llm.example.com/v1", API: "openai-completions", Model: "my-model", Secret: "k"})
	if err != nil || !strings.Contains(p.Command, `"api": "openai-completions"`) || !strings.Contains(p.Command, `"baseUrl": "https://llm.example.com/v1"`) {
		t.Errorf("自定义接口不对：%v\n%s", err, p.Command)
	}
	if _, err := a.PlanAIConfig(rec, AIConfig{Provider: "custom", BaseURL: "https://llm.example.com/v1", Model: "m", Secret: "k"}); err == nil {
		t.Error("自定义接口没选协议应被拒绝")
	}
	if _, err := a.PlanAIConfig(rec, AIConfig{Provider: "deepseek", Secret: "k"}); err == nil {
		t.Error("没填模型应被拒绝")
	}
	// 不换 Key：不动 .env。
	_, rec2 := aiRec(c, "openclaw", map[string]string{"provider": "deepseek", "key_env": "HOSTOWER_PROVIDER_API_KEY", "secret": "deepseek-key"})
	p, err = a.PlanAIConfig(rec2, AIConfig{Provider: "deepseek", Model: "deepseek-flash"})
	if err != nil || p.KeyRef != "" || strings.Contains(p.Command, "grep -v") {
		t.Errorf("不换 Key 时不应动 .env：%v\n%s", err, p.Command)
	}
}

// Hermes Agent：用它自己的 config set 改 model 一节；内置供应商各认各的变量，Key 合并进 ~/.hermes/.env。
func TestAIConfigHermes(t *testing.T) {
	c := catalog(t)
	e := risk.New()
	a, rec := aiRec(c, "hermes-agent", nil)
	if a.Type != TypeScript || a.AI == nil || a.AI.Login == "" {
		t.Fatalf("Hermes Agent 应是脚本安装、有订阅登录：%+v", a.AI)
	}
	p, err := a.PlanAIConfig(rec, AIConfig{Provider: "deepseek", Model: "deepseek-v4-pro", Secret: "deepseek-key"})
	if err != nil {
		t.Fatal(err)
	}
	if p.KeyEnv != "DEEPSEEK_API_KEY" || p.KeyRef != "app/deepseek-key" || !p.Dotenv {
		t.Errorf("密钥送法不对：%+v", p)
	}
	for _, s := range []string{`e="$HOME/.hermes/.env"`, `grep -v '^DEEPSEEK_API_KEY=' "$e"; cat; }`, `"$HOME/.local/bin/hermes" config set model.provider deepseek >/dev/null </dev/null`,
		`config set model.default deepseek-v4-pro`, `config set model.base_url ''`, `config set model.key_env ''`} {
		if !strings.Contains(p.Command, s) {
			t.Errorf("命令里缺少 %q：\n%s", s, p.Command)
		}
	}
	if got := e.Classify(p.Command); got.Level != risk.L1 {
		t.Errorf("配置命令应是 L1，得到 %s：%+v", got.Level, got.Findings)
	}
	p, err = a.PlanAIConfig(rec, AIConfig{Provider: "custom", BaseURL: "https://llm.example.com/v1", Model: "my-model", Secret: "k"})
	if err != nil || p.KeyEnv != "HOSTOWER_PROVIDER_API_KEY" || !strings.Contains(p.Command, `config set model.base_url https://llm.example.com/v1`) ||
		!strings.Contains(p.Command, `config set model.key_env HOSTOWER_PROVIDER_API_KEY`) || !strings.Contains(p.Command, `config set model.provider custom`) {
		t.Errorf("自定义接口不对：%v\n%s", err, p.Command)
	}
	// 换了供应商（Key 的变量也换了）但没给新 Key：拒绝。
	_, rec2 := aiRec(c, "hermes-agent", map[string]string{"provider": "deepseek", "key_env": "DEEPSEEK_API_KEY", "secret": "deepseek-key"})
	if _, err := a.PlanAIConfig(rec2, AIConfig{Provider: "anthropic", Model: "claude-sonnet-5-5"}); err == nil {
		t.Error("换了供应商应要求重新选择 Key")
	}
}

// 脚本安装：脚本固定到提交、核对摘要后才运行，不读标准输入；只能装目录里的版本；卸载用上游自己的命令。
func TestScriptInstall(t *testing.T) {
	c := catalog(t)
	e := risk.New()
	a, rec := aiRec(c, "hermes-agent", nil)
	in, err := a.PlanInstall("hermes-agent", nil, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`curl -fsSL -m 120 -o "$f" https://raw.githubusercontent.com/`, `sha256sum "$f"`, a.Script.SHA256, `bash "$f" --non-interactive --skip-browser --skip-computer-use --commit `, ` </dev/null || exit 1`,
		`[ -e "$HOME/.hermes/hermes-agent" ] && [ ! -d "$a" ]`, `for l in libatomic.so.1; do`, `"$HOME/.local/bin/hermes" --version`, `> "$a/app.json"`} { // hygiene:allow 上游固定提交的安装脚本
		if !strings.Contains(in.Command, s) {
			t.Errorf("安装命令里缺少 %q：\n%s", s, in.Command)
		}
	}
	if strings.Index(in.Command, "sha256sum") > strings.Index(in.Command, `bash "$f"`) {
		t.Error("必须先核对摘要再运行脚本")
	}
	if in.Version != a.Version {
		t.Errorf("版本应是目录里的 %s，得到 %s", a.Version, in.Version)
	}
	if _, err := a.PlanInstall("hermes-agent", nil, nil, "0.1.0"); err == nil {
		t.Error("脚本安装的工具不能换版本")
	}
	if _, err := a.PlanInstall("other", nil, nil, ""); err == nil {
		t.Error("实例名必须是应用名")
	}
	if up, err := a.PlanUpdate(rec, "9.9.9"); err != nil || up.Version != a.Version {
		t.Errorf("更新应装目录里的版本：%v %+v", err, up)
	}
	un, err := a.PlanUninstall(rec)
	if err != nil || !strings.Contains(un, `"$HOME/.local/bin/hermes" uninstall --yes </dev/null`) || !strings.Contains(un, "removed.json") {
		t.Errorf("卸载命令不对：%v\n%s", err, un)
	}
	if got := e.Classify(un).Level; got != risk.L1 {
		t.Errorf("卸载命令应是 L1，得到 %s", got)
	}
	// 清单校验：地址必须固定到提交，摘要、参数都要合法。
	src, err := os.ReadFile("catalog/hermes-agent.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(src); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][2]string{
		{"/" + a.Script.Args[len(a.Script.Args)-1] + "/scripts/install.sh", "/main/scripts/install.sh"},
		{"sha256: " + a.Script.SHA256, "sha256: abc"},
		{"--skip-browser", "'--x; reboot'"},
		{"home: .hermes/hermes-agent", "home: ../etc"},
		{"  uninstall: [uninstall, --yes]\n", ""},
		{"version: " + a.Version, "version: latest"},
	} {
		if !strings.Contains(string(src), bad[0]) {
			t.Fatalf("清单里找不到 %q", bad[0])
		}
		if _, err := Parse([]byte(strings.Replace(string(src), bad[0], bad[1], 1))); err == nil {
			t.Errorf("把 %q 换成 %q 的清单应被拒绝", bad[0], bad[1])
		}
	}
}

func TestAIConfigClaude(t *testing.T) {
	c := catalog(t)
	e := risk.New()
	a, rec := aiRec(c, "claude-code", nil)
	if a.AI == nil || len(a.AI.Providers) < 5 || a.AI.Login == "" {
		t.Fatalf("Claude Code 应有供应商预置和订阅登录：%+v", a.AI)
	}
	// 第三方供应商：Anthropic 兼容接口 + AUTH_TOKEN（从标准输入写进 secret.env），模型写进 config.env。
	p, err := a.PlanAIConfig(rec, AIConfig{Provider: "deepseek", Model: "deepseek-v4-pro", SmallModel: "deepseek-flash", Secret: "deepseek-key"})
	if err != nil {
		t.Fatal(err)
	}
	if p.KeyEnv != "ANTHROPIC_AUTH_TOKEN" || p.KeyRef != "app/deepseek-key" || !p.Dotenv {
		t.Errorf("密钥送法不对：%+v", p)
	}
	for _, s := range []string{`cat > "$a/secret.env"`, `ANTHROPIC_BASE_URL=`, `api.deepseek.com/anthropic`, `ANTHROPIC_DEFAULT_HAIKU_MODEL=deepseek-flash`, `ANTHROPIC_API_KEY=`, `> "$a/config.json"`, `hostower-app claude-code`} {
		if !strings.Contains(p.Command, s) {
			t.Errorf("命令里缺少 %q：\n%s", s, p.Command)
		}
	}
	if strings.Contains(p.Command, "deepseek-key") && !strings.Contains(p.Command, `"secret":"deepseek-key"`) {
		t.Error("命令里只能出现密钥的名字（在 config.json 里），不能有别的")
	}
	if got := e.Classify(p.Command).Level; got != risk.L1 {
		t.Errorf("配置命令应是 L1，得到 %s：%+v", got, e.Classify(p.Command).Findings)
	}
	// 只改模型、不换 Key：沿用已有的 secret.env，不清空也不重写。
	_, rec2 := aiRec(c, "claude-code", map[string]string{"provider": "deepseek", "key_env": "ANTHROPIC_AUTH_TOKEN", "secret": "deepseek-key"})
	p, err = a.PlanAIConfig(rec2, AIConfig{Provider: "deepseek", Model: "deepseek-flash"})
	if err != nil || p.KeyRef != "" || strings.Contains(p.Command, "secret.env\"; ") && strings.Contains(p.Command, `: > "$a/secret.env"`) {
		t.Errorf("不换 Key 时不应动 secret.env：%v\n%s", err, p.Command)
	}
	// 换到官方、不填 Key（用订阅登录）：清掉旧的第三方 Key，不设接口地址。
	p, err = a.PlanAIConfig(rec2, AIConfig{Provider: "anthropic"})
	if err != nil || !strings.Contains(p.Command, `: > "$a/secret.env"`) || strings.Contains(p.Command, "ANTHROPIC_BASE_URL") {
		t.Errorf("换到官方订阅时应清掉旧 Key：%v\n%s", err, p.Command)
	}
	// 换到另一家第三方（Key 的变量名一样）但没给新 Key：旧 Key 用不了，拒绝。
	if _, err := a.PlanAIConfig(rec2, AIConfig{Provider: "kimi"}); err == nil {
		t.Error("换了供应商应要求重新选择 Key")
	}
	// 第三方供应商没给 Key：拒绝。
	if _, err := a.PlanAIConfig(rec, AIConfig{Provider: "kimi"}); err == nil {
		t.Error("需要 Key 的供应商没选密钥时应拒绝")
	}
	// 自定义地址必须是 https，不能夹带引号或命令。
	for _, bad := range []string{"http://198.51.100.7/v1", "https://example.com/'; reboot; '", "https://user:pass@example.com", "ftp://example.com"} {
		if _, err := a.PlanAIConfig(rec, AIConfig{Provider: "custom", BaseURL: bad, Secret: "k"}); err == nil {
			t.Errorf("不合法的地址 %q 应被拒绝", bad)
		}
	}
	if _, err := a.PlanAIConfig(rec, AIConfig{Provider: "deepseek", Model: "x'; reboot", Secret: "k"}); err == nil {
		t.Error("不合法的模型名应被拒绝")
	}
	if _, err := a.PlanAIConfig(rec, AIConfig{Provider: "nope"}); err == nil {
		t.Error("不认识的供应商应被拒绝")
	}
}

func TestAIConfigCodex(t *testing.T) {
	c := catalog(t)
	e := risk.New()
	a, rec := aiRec(c, "codex", nil)
	// 官方 API Key：交给 codex login --with-api-key（标准输入），配置目录是 Hostower 管的 CODEX_HOME。
	p, err := a.PlanAIConfig(rec, AIConfig{Provider: "openai", Model: "gpt-5.5-codex", Secret: "openai-key"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Dotenv || p.KeyRef != "app/openai-key" || !strings.Contains(p.Command, "login --with-api-key") || !strings.Contains(p.Command, `CODEX_HOME="$HOME/.hostower/apps/codex/home"`) ||
		!strings.Contains(p.Command, `cli_auth_credentials_store = "file"`) || !strings.Contains(p.Command, `model = "gpt-5.5-codex"`) {
		t.Errorf("官方 Key 的配置不对：%+v\n%s", p, p.Command)
	}
	if got := e.Classify(p.Command).Level; got != risk.L1 {
		t.Errorf("配置命令应是 L1，得到 %s：%+v", got, e.Classify(p.Command).Findings)
	}
	// 自定义供应商：只有 Responses API，模型必填。
	if _, err := a.PlanAIConfig(rec, AIConfig{Provider: "custom", BaseURL: "https://gw.example.com/v1", Secret: "k"}); err == nil {
		t.Error("自定义供应商没填模型应拒绝")
	}
	p, err = a.PlanAIConfig(rec, AIConfig{Provider: "custom", BaseURL: "https://gw.example.com/v1", Model: "m-1", Secret: "k"})
	if err != nil || !strings.Contains(p.Command, `wire_api = "responses"`) || !strings.Contains(p.Command, `env_key = "HOSTOWER_PROVIDER_API_KEY"`) || p.KeyEnv != "HOSTOWER_PROVIDER_API_KEY" || !p.Dotenv {
		t.Errorf("自定义供应商的配置不对：%v\n%s", err, p.Command)
	}
	if got := e.Classify(p.Command).Level; got != risk.L1 {
		t.Errorf("配置命令应是 L1，得到 %s", got)
	}
	// 官方不填 Key：订阅登录，配置照样写（CODEX_HOME 要指过去，登录才落在同一个目录）。
	if p, err := a.PlanAIConfig(rec, AIConfig{Provider: "openai"}); err != nil || p.KeyRef != "" || !strings.Contains(p.Command, "CODEX_HOME") {
		t.Errorf("订阅登录的配置不对：%v", err)
	}
}

func TestAIConfigDsh(t *testing.T) {
	e := risk.New()
	c := catalog(t)
	a, rec := aiRec(c, "deepseek-harness", nil)
	p, err := a.PlanAIConfig(rec, AIConfig{Provider: "deepseek", Secret: "ds-key"})
	if err != nil || p.KeyEnv != "DEEPSEEK_API_KEY" || !strings.Contains(p.Command, `DSH_HOME="$HOME/.hostower/apps/deepseek-harness/home"`) || strings.Contains(p.Command, "DEEPSEEK_BASE_URL") {
		t.Errorf("dsh 配置不对：%v\n%s", err, p.Command)
	}
	if p, _ := a.PlanAIConfig(rec, AIConfig{Provider: "deepseek", BaseURL: "https://gw.example.com/anthropic", Secret: "ds-key"}); !strings.Contains(p.Command, "DEEPSEEK_BASE_URL=") {
		t.Error("填了接口地址应写进 DEEPSEEK_BASE_URL")
	}
	// 没指定模型：配置层写 []（空文件会让 dsh 启动失败）；指定了就写默认模型。
	if p, _ := a.PlanAIConfig(rec, AIConfig{Provider: "deepseek", Secret: "ds-key"}); !strings.Contains(p.Command, "cordis.patch.yml") || !strings.Contains(p.Command, "\n[]\n") {
		t.Errorf("DeepSeek 官方不指定模型应写空配置层：\n%s", p.Command)
	}
	if p, _ := a.PlanAIConfig(rec, AIConfig{Provider: "deepseek", Model: "deepseek-v4-pro", Secret: "ds-key"}); !strings.Contains(p.Command, `provider: "deepseek-official"`) {
		t.Errorf("DeepSeek 官方指定模型应写默认模型：\n%s", p.Command)
	}

	// 内置目录的第三方提供商：只写路由名和 Key 的变量名，默认模型指过去。
	p, err = a.PlanAIConfig(rec, AIConfig{Provider: "openrouter", Model: "~anthropic/claude-sonnet-latest", Secret: "or-key"})
	if err != nil || p.KeyEnv != "HOSTOWER_PROVIDER_API_KEY" || !p.Dotenv || strings.Contains(p.Command, "DEEPSEEK_BASE_URL") ||
		!strings.Contains(p.Command, "- id: llm-pi-ai\n  config:\n    providers:\n      \"openrouter\":\n        apiKeyEnv: HOSTOWER_PROVIDER_API_KEY\n") ||
		!strings.Contains(p.Command, "- id: agent-default-model\n  config:\n    provider: \"openrouter\"\n    model: \"~anthropic/claude-sonnet-latest\"\n") {
		t.Errorf("第三方提供商的配置不对：%v\n%s", err, p.Command)
	}
	if got := e.Classify(p.Command).Level; got != risk.L1 {
		t.Errorf("配置命令应是 L1，得到 %s", got)
	}
	if _, err := a.PlanAIConfig(rec, AIConfig{Provider: "openrouter", Secret: "or-key"}); err == nil {
		t.Error("第三方提供商不填模型应拒绝")
	}
	if _, err := a.PlanAIConfig(rec, AIConfig{Provider: "nope", Model: "m", Secret: "k"}); err == nil {
		t.Error("不认识的提供商应拒绝")
	}

	// 自定义模型 API：协议必须是支持的那几种，地址必须是 https。
	p, err = a.PlanAIConfig(rec, AIConfig{Provider: "custom", API: "openai-completions", BaseURL: "https://gw.example.com/v1", Model: "@cf/qwen/qwen3.8-27b", Secret: "gw-key"})
	if err != nil || !strings.Contains(p.Command, `api: "openai-completions"`) || !strings.Contains(p.Command, `baseURL: "https://gw.example.com/v1"`) ||
		!strings.Contains(p.Command, `- id: "@cf/qwen/qwen3.8-27b"`) || !strings.Contains(p.Command, `provider: "hostower-custom"`) || p.Params["api"] != "openai-completions" {
		t.Errorf("自定义模型 API 的配置不对：%v\n%s", err, p.Command)
	}
	if _, err := a.PlanAIConfig(rec, AIConfig{Provider: "custom", API: "bedrock-converse-stream", BaseURL: "https://gw.example.com/v1", Model: "m", Secret: "k"}); err == nil {
		t.Error("不支持的协议应拒绝")
	}
	if _, err := a.PlanAIConfig(rec, AIConfig{Provider: "custom", API: "openai-completions", BaseURL: "http://gw.example.com/v1", Model: "m", Secret: "k"}); err == nil {
		t.Error("非 https 地址应拒绝")
	}

	r, _ := c.Get("redis")
	if _, err := r.PlanAIConfig(Record{App: "redis", Type: TypeCompose, Instance: "redis"}, AIConfig{Provider: "deepseek"}); err == nil {
		t.Error("容器应用没有这种配置")
	}
}

func TestListWithConfig(t *testing.T) {
	out := `{"app":"codex","version":"0.169.0","type":"npm","instance":"codex","bins":["codex"]}
{"instance":"codex","config":{"provider":"openai","secret":"k"}}
{"instance":"ghost","config":{"provider":"x"}}
---
`
	l := ParseList(out)
	if len(l) != 1 || l[0].Config["provider"] != "openai" {
		t.Fatalf("config.json 应并进实例：%+v", l)
	}
}

// 容器版的 OpenClaw 和 Hermes Agent：写的内容和装在登录账号里的一样，只是用 docker exec 写进容器的数据卷。
func TestAIConfigAgentContainers(t *testing.T) {
	c := catalog(t)
	e := risk.New()
	rec := func(name, inst string, cfg map[string]string) (*App, Record) {
		a, _ := c.Get(name)
		return a, Record{App: name, Type: a.Type, Instance: inst, Version: a.Version, Config: cfg}
	}

	a, r := rec("openclaw-docker", "claw-alice", nil)
	if a.Type != TypeCompose || a.AI == nil || !strings.Contains(a.AI.Login, "{instance}") {
		t.Fatalf("OpenClaw 容器版应能配置、有订阅登录：%+v", a.AI)
	}
	p, err := a.PlanAIConfig(r, AIConfig{Provider: "deepseek", Model: "deepseek-v4-pro", Secret: "deepseek-key"})
	if err != nil {
		t.Fatal(err)
	}
	if p.KeyEnv != "HOSTOWER_PROVIDER_API_KEY" || p.KeyRef != "app/deepseek-key" || !p.Dotenv {
		t.Errorf("密钥送法不对：%+v", p)
	}
	for _, s := range []string{`docker inspect -f '{{.State.Running}}' claw-alice`,
		`docker exec -i claw-alice sh -c 'umask 077; e="$HOME/.openclaw/.env"; touch "$e" || exit 1; { grep -v "^HOSTOWER_PROVIDER_API_KEY=" "$e"; cat; }`,
		`openclaw config patch --file /tmp/hostower-patch.json --replace-path models.providers.hostower.models </dev/null`,
		`"primary": "hostower/deepseek-v4-pro"`, `"apiKey": "${HOSTOWER_PROVIDER_API_KEY}"`, `docker restart claw-alice`, `.State.Health.Status`, `> "$a/config.json"`} {
		if !strings.Contains(p.Command, s) {
			t.Errorf("命令里缺少 %q：\n%s", s, p.Command)
		}
	}
	// 不碰主机上登录账号自己的 OpenClaw，也不写启动脚本。
	for _, s := range []string{`"$HOME/.local/bin/`, "config.env", "secret.env", "hostower-app", "mkdir -p"} {
		if strings.Contains(p.Command, s) {
			t.Errorf("容器版的配置不该出现 %s：\n%s", s, p.Command)
		}
	}
	if got := e.Classify(p.Command); got.Level != risk.L1 {
		t.Errorf("配置命令应是 L1，得到 %s：%+v", got.Level, got.Findings)
	}
	// 不换 Key：不往容器里送标准输入。
	_, r2 := rec("openclaw-docker", "claw-alice", map[string]string{"provider": "deepseek", "key_env": "HOSTOWER_PROVIDER_API_KEY", "secret": "deepseek-key"})
	p, err = a.PlanAIConfig(r2, AIConfig{Provider: "deepseek", Model: "deepseek-flash"})
	if err != nil || p.KeyRef != "" || strings.Contains(p.Command, "grep -v") {
		t.Errorf("不换 Key 时不应动 .env：%v\n%s", err, p.Command)
	}

	a, r = rec("hermes-docker", "hermes-bob", nil)
	if a.AI == nil || !strings.Contains(a.AI.Login, "{instance}") {
		t.Fatalf("Hermes Agent 容器版应能配置、有订阅登录：%+v", a.AI)
	}
	p, err = a.PlanAIConfig(r, AIConfig{Provider: "custom", BaseURL: "https://llm.example.com/v1", Model: "my-model", Secret: "k"})
	if err != nil {
		t.Fatal(err)
	}
	// docker exec 默认是 root：直接写的 .env 要归 hermes，不然网关读不到。
	for _, s := range []string{`docker exec -i -u hermes hermes-bob sh -c 'umask 077; e="/opt/data/.env"`, `grep -v "^HOSTOWER_PROVIDER_API_KEY="`,
		`docker exec -u hermes hermes-bob hermes config set model.provider custom >/dev/null </dev/null`, `config set model.default my-model`,
		`config set model.base_url https://llm.example.com/v1`, `config set model.key_env HOSTOWER_PROVIDER_API_KEY`} {
		if !strings.Contains(p.Command, s) {
			t.Errorf("命令里缺少 %q：\n%s", s, p.Command)
		}
	}
	if strings.Contains(p.Command, "docker restart") {
		t.Errorf("Hermes 每次请求都重新读配置，不用重启：\n%s", p.Command)
	}
	if got := e.Classify(p.Command); got.Level != risk.L1 {
		t.Errorf("配置命令应是 L1，得到 %s：%+v", got.Level, got.Findings)
	}
	if _, err := a.PlanAIConfig(r, AIConfig{Provider: "deepseek", Secret: "k"}); err == nil {
		t.Error("没填模型应被拒绝")
	}
	// 别的容器应用没有这一项。
	o, ro := rec("open-webui", "open-webui", nil)
	if _, err := o.PlanAIConfig(ro, AIConfig{Provider: "deepseek", Model: "m", Secret: "k"}); err == nil {
		t.Error("没有 configure 的容器应用不该能配置模型")
	}
}

// 密钥管理工具（1Password、Bitwarden Secrets Manager）：发布包是 zip；程序留在实例目录里，~/.local/bin 里是读令牌的启动脚本；
// 令牌从标准输入写进 secret.env，命令里只有应用密钥的名字。
func TestAIConfigVault(t *testing.T) {
	c := catalog(t)
	e := risk.New()
	for name, env := range map[string]string{"1password-cli": "OP_SERVICE_ACCOUNT_TOKEN", "bitwarden-secrets": "BWS_ACCESS_TOKEN"} {
		a, rec := aiRec(c, name, nil)
		if a.AI == nil || !a.AI.Vault || a.AI.Login != "" {
			t.Fatalf("%s 应是只配访问令牌的工具：%+v", name, a.AI)
		}
		bin := a.Bins()[0]
		in, err := a.PlanInstall(name, nil, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{`unzip -o -q "$f" ` + bin + ` -d "$a"`, `sha512sum`, `mv -f "$a/` + bin + `" "$a/bin/` + bin + `"`, `hostower-app ` + name, `exec "$a/bin/` + bin + `" "$@"`, `"$a/bin/` + bin + `" --version`} {
			if !strings.Contains(in.Command, s) {
				t.Errorf("%s 的安装命令里缺少 %q：\n%s", name, s, in.Command)
			}
		}
		prov := a.AI.Providers[0].ID
		p, err := a.PlanAIConfig(rec, AIConfig{Provider: prov, Secret: "vault-token"})
		if err != nil {
			t.Fatal(err)
		}
		if p.KeyEnv != env || p.KeyRef != "app/vault-token" || !p.Dotenv {
			t.Errorf("%s 的令牌送法不对：%+v", name, p)
		}
		for _, s := range []string{`cat > "$a/secret.env"`, `> "$a/config.env"`, `exec "$a/bin/` + bin + `" "$@"`, `> "$a/config.json"`} {
			if !strings.Contains(p.Command, s) {
				t.Errorf("%s 的配置命令里缺少 %q：\n%s", name, s, p.Command)
			}
		}
		if got := e.Classify(p.Command).Level; got != risk.L1 {
			t.Errorf("%s 的配置命令应是 L1，得到 %s：%+v", name, got, e.Classify(p.Command).Findings)
		}
		// 没给令牌、填了模型：都拒绝。
		if _, err := a.PlanAIConfig(rec, AIConfig{Provider: prov}); err == nil {
			t.Errorf("%s：没选令牌应拒绝", name)
		}
		if _, err := a.PlanAIConfig(rec, AIConfig{Provider: prov, Secret: "vault-token", Model: "gpt-x"}); err == nil {
			t.Errorf("%s：没有模型可以配置", name)
		}
		// 卸载：程序和令牌一起清空。
		un, err := a.PlanUninstall(rec)
		if err != nil || !strings.Contains(un, `/bin/`+bin+`"`) || !strings.Contains(un, `/secret.env"`) {
			t.Errorf("%s 卸载时应清空程序和令牌：%v\n%s", name, err, un)
		}
	}
	// Bitwarden 的服务器地址：欧盟云是预置的，自己部署的要填 https 地址；写进 config.env。
	a, rec := aiRec(c, "bitwarden-secrets", nil)
	p, err := a.PlanAIConfig(rec, AIConfig{Provider: "eu", Secret: "k"})
	if err != nil || !strings.Contains(p.Command, `BWS_SERVER_URL=`) || !strings.Contains(p.Command, `vault.bitwarden.eu`) { // hygiene:allow 供应商公开的接口地址
		t.Errorf("欧盟云应写服务器地址：%v\n%s", err, p.Command)
	}
	p, err = a.PlanAIConfig(rec, AIConfig{Provider: "custom", BaseURL: "https://vault.example.com", Secret: "k"})
	if err != nil || !strings.Contains(p.Command, `https://vault.example.com`) {
		t.Errorf("自己部署的应写服务器地址：%v", err)
	}
	if _, err := a.PlanAIConfig(rec, AIConfig{Provider: "custom", Secret: "k"}); err == nil {
		t.Error("自己部署的没填地址应拒绝")
	}
	if p, _ := a.PlanAIConfig(rec, AIConfig{Provider: "us", Secret: "k"}); p == nil || strings.Contains(p.Command, "BWS_SERVER_URL") {
		t.Error("默认的云不写服务器地址")
	}
	// 不带配置的单个程序（Antigravity）照旧直接放进 ~/.local/bin，用 tar 解包。
	g, _ := c.Get("antigravity-cli")
	in, _ := g.PlanInstall("antigravity-cli", nil, nil, "")
	if !strings.Contains(in.Command, `tar -xzf`) || !strings.Contains(in.Command, `mv -f "$a/antigravity" "$b"`) || strings.Contains(in.Command, "hostower-app") {
		t.Errorf("没有配置的单个程序不应包启动脚本：\n%s", in.Command)
	}
	// 密码库的命令行只装不配。
	if w, _ := c.Get("bitwarden-cli"); w == nil || w.AI != nil || w.Type != TypeNpm {
		t.Error("bitwarden-cli 应是不带配置的 npm 工具")
	}
}

package apps

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/tsienwan/hostower/internal/snippet"
)

// AI 命令行工具的配置：API Key、接口地址（模型供应商）、模型。
//
// 做法对每个工具都一样：我们装的启动脚本（~/.local/bin/<命令>）每次运行时读两个文件——
//
//	~/.hostower/apps/<实例>/config.env  接口地址、模型这些普通设置（命令里看得到，审批时看得到）
//	~/.hostower/apps/<实例>/secret.env  API Key（只有登录账号可读；内容由塔台从标准输入写进去，不进命令和审计）
//
// Codex 和 DeepSeek Harness 的配置目录用 CODEX_HOME / DSH_HOME 指到实例目录下的 home，不碰用户自己的 ~/.codex、~/.dsh。
// DeepSeek Harness 的第三方提供商写在 $DSH_HOME/cordis.patch.yml（它的 home 级配置层）：
// 内置目录里的提供商（pi-ai 目录）只写路由名，自定义模型 API 写协议、地址和模型；默认模型写在 agent-default-model 一行。
// 订阅登录（ChatGPT、Claude 订阅）要在浏览器里授权，走交互终端：开终端本身按 L2 审批、全程录制。

// Configure 是清单里的 configure 一节。
type Configure struct {
	Kind      string `yaml:"kind" json:"kind"`                     // codex | claude | dsh | openclaw | hermes
	Login     string `yaml:"login" json:"login,omitempty"`         // 订阅登录的命令（在终端里运行）；容器应用的写 {instance}，页面换成实例名
	LoginHint string `yaml:"loginHint" json:"loginHint,omitempty"` // 登录时会看到什么
}

// Provider 是一个模型供应商的预置。接口地址以供应商的文档为准。
type Provider struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	BaseURL string   `json:"baseUrl,omitempty"`
	Models  []string `json:"models,omitempty"`
	// Key 表示这个供应商要不要 API Key：required 必须；optional 可选（官方：不填就用订阅登录）。
	Key  string `json:"key"`
	Note string `json:"note,omitempty"`
	// Custom 表示接口地址由用户填。
	Custom bool `json:"custom,omitempty"`
	// APIs 是自定义接口可选的协议（DeepSeek Harness 和 OpenClaw 的自定义模型 API 用）。
	APIs []string `json:"apis,omitempty"`
	// API 是预置供应商的接口协议（OpenClaw 用：它的每个供应商都按“地址 + 协议 + 模型”写进配置）。
	API string `json:"-"`
	// KeyEnv 是这个供应商的 API Key 在工具里的变量名（Hermes Agent 用：它内置的供应商各认各的变量）。
	KeyEnv string `json:"-"`
}

// dshAPIs 是 DeepSeek Harness 自定义模型 API 支持的协议。
var dshAPIs = []string{"openai-completions", "openai-responses", "anthropic-messages"}

// 各工具的供应商预置。Claude Code 接的是各家的 Anthropic 兼容接口；Codex 只接 Responses API。
var aiProviders = map[string][]Provider{
	"claude": {
		{ID: "anthropic", Title: "Anthropic 官方", Models: []string{"opus", "sonnet", "haiku", "fable"}, Key: "optional", Note: "填 API Key 按量计费；不填就在终端里用 Claude 订阅登录"},
		{ID: "deepseek", Title: "DeepSeek", BaseURL: "https://api.deepseek.com/anthropic", Models: []string{"deepseek-v4-pro", "deepseek-flash"}, Key: "required"},                  // hygiene:allow 供应商公开的接口地址
		{ID: "kimi", Title: "Kimi（国际）", BaseURL: "https://api.moonshot.ai/anthropic", Models: []string{"kimi-k3.1-pro", "kimi-k3.1-pro-highspeed"}, Key: "required"},                // hygiene:allow 供应商公开的接口地址
		{ID: "kimi-cn", Title: "Kimi（中国）", BaseURL: "https://api.moonshot.cn/anthropic", Models: []string{"kimi-k3.1-pro", "kimi-k3.1-pro-highspeed"}, Key: "required"},             // hygiene:allow 供应商公开的接口地址
		{ID: "glm-cn", Title: "智谱 GLM", BaseURL: "https://open.bigmodel.cn/api/anthropic", Models: []string{"glm-5.4", "glm-5.3-flash"}, Key: "required"},                           // hygiene:allow 供应商公开的接口地址
		{ID: "zai", Title: "Z.ai（智谱国际）", BaseURL: "https://api.z.ai/api/anthropic", Models: []string{"glm-5.4", "glm-5.3-flash"}, Key: "required"},                                  // hygiene:allow 供应商公开的接口地址
		{ID: "qwen-coding", Title: "通义千问 Coding Plan（国际）", BaseURL: "https://coding-intl.dashscope.aliyuncs.com/apps/anthropic", Models: []string{"qwen3.7-plus"}, Key: "required"}, // hygiene:allow 供应商公开的接口地址
		{ID: "minimax", Title: "MiniMax", BaseURL: "https://api.minimax.io/anthropic", Models: []string{"MiniMax-M4", "MiniMax-M3.1-Flash"}, Key: "required"},                       // hygiene:allow 供应商公开的接口地址
		{ID: "openrouter", Title: "OpenRouter", BaseURL: "https://openrouter.ai/api", Key: "required", Note: "模型写 OpenRouter 上的完整名字，例如 anthropic/claude-sonnet-4.5"},                // hygiene:allow 供应商公开的接口地址
		{ID: "custom", Title: "自定义（Anthropic 兼容接口）", Key: "required", Custom: true},
	},
	"codex": {
		{ID: "openai", Title: "OpenAI 官方", Models: []string{"gpt-6.2-sol", "gpt-6.2-astra", "gpt-6.1-terra"}, Key: "optional", Note: "填 API Key 按量计费；不填就在终端里用 ChatGPT 订阅登录"},
		{ID: "custom", Title: "自定义（需兼容 Responses API）", Key: "required", Custom: true, Note: "Codex 现在只支持 Responses API；只有 Chat Completions 接口的供应商接不上"},
	},
	// DeepSeek Harness：DeepSeek 走它自带的直连路由；其余是它内置的 pi-ai 提供商目录（ID 就是目录里的路由名，
	// 接口地址和协议由目录给出），模型名是目录里的，供选择时参考。
	"dsh": {
		{ID: "deepseek", Title: "DeepSeek", Models: []string{"deepseek-v4-pro", "deepseek-flash"}, Key: "required", Note: "接口地址留空就用 DeepSeek 官方的"},
		{ID: "openai", Title: "OpenAI", Models: []string{"gpt-6.2-sol", "gpt-6.2-astra", "gpt-6.1-terra"}, Key: "required"},
		{ID: "anthropic", Title: "Anthropic", Models: []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5", "claude-fable-5-2"}, Key: "required"},
		{ID: "google", Title: "Google Gemini", Models: []string{"gemini-pro-latest", "gemini-flash-latest"}, Key: "required"},
		{ID: "xai", Title: "xAI Grok", Models: []string{"grok-4.7", "grok-4.6"}, Key: "required"},
		{ID: "openrouter", Title: "OpenRouter", Models: []string{"~anthropic/claude-sonnet-latest", "~openai/gpt-sol-latest", "~deepseek/deepseek-pro-latest"}, Key: "required", Note: "模型写 OpenRouter 上的完整名字"},
		{ID: "moonshotai", Title: "Kimi（国际）", Models: []string{"kimi-k3.1-pro", "kimi-k3.1-pro-highspeed", "kimi-k3"}, Key: "required"},
		{ID: "moonshotai-cn", Title: "Kimi（中国）", Models: []string{"kimi-k3.1-pro", "kimi-k3.1-pro-highspeed", "kimi-k3"}, Key: "required"},
		{ID: "kimi-coding", Title: "Kimi Coding 订阅", Models: []string{"kimi-for-coding", "kimi-for-coding-highspeed"}, Key: "required"},
		{ID: "zai", Title: "Z.ai（智谱国际）", Models: []string{"glm-5.4", "glm-5.3-flash"}, Key: "required"},
		{ID: "zai-coding-cn", Title: "智谱 Coding Plan（中国）", Models: []string{"glm-5.4", "glm-5.3-flash"}, Key: "required"},
		{ID: "minimax", Title: "MiniMax", Models: []string{"MiniMax-M4", "MiniMax-M3.1-Flash"}, Key: "required"},
		{ID: "minimax-cn", Title: "MiniMax（中国）", Models: []string{"MiniMax-M4", "MiniMax-M3.1-Flash"}, Key: "required"},
		{ID: "qwen-token-plan", Title: "通义千问 Token Plan（国际）", Models: []string{"qwen4-max", "qwen3.8-flash"}, Key: "required"},
		{ID: "qwen-token-plan-cn", Title: "通义千问 Token Plan（中国）", Models: []string{"qwen4-max", "qwen3.8-flash"}, Key: "required"},
		{ID: "xiaomi", Title: "小米 MiMo", Models: []string{"mimo-v2.6-pro", "mimo-v2.6-flash"}, Key: "required"},
		{ID: "ant-ling", Title: "蚂蚁百灵", Models: []string{"Ling-2.6-1T", "Ling-2.6-flash"}, Key: "required"},
		{ID: "mistral", Title: "Mistral", Models: []string{"mistral-large-latest", "devstral-latest", "codestral-latest"}, Key: "required"},
		{ID: "groq", Title: "Groq", Models: []string{"openai/gpt-oss-120b", "qwen/qwen3.8-27b"}, Key: "required"},
		{ID: "cerebras", Title: "Cerebras", Models: []string{"gpt-oss-120b", "qwen-3.8-27b"}, Key: "required"},
		{ID: "fireworks", Title: "Fireworks", Models: []string{"accounts/fireworks/routers/kimi-latest", "accounts/fireworks/routers/deepseek-flash-latest"}, Key: "required"},
		{ID: "together", Title: "Together AI", Models: []string{"moonshotai/Kimi-K3.1-Pro", "zai-org/GLM-5.3", "Qwen/Qwen4-Max"}, Key: "required"},
		{ID: "huggingface", Title: "Hugging Face", Models: []string{"zai-org/GLM-5.3"}, Key: "required"},
		{ID: "nvidia", Title: "NVIDIA", Models: []string{"deepseek-ai/deepseek-v4.1-flash", "z-ai/glm-5.3-flash"}, Key: "required"},
		{ID: "baseten", Title: "Baseten", Models: []string{"zai-org/GLM-5.4", "openai/gpt-oss-120b"}, Key: "required"},
		{ID: "vercel-ai-gateway", Title: "Vercel AI Gateway", Models: []string{"anthropic/claude-sonnet-5.5", "zai/glm-5.4"}, Key: "required"},
		{ID: "opencode", Title: "OpenCode Zen", Models: []string{"claude-sonnet-5-5", "glm-5.3", "kimi-k3"}, Key: "required"},
		{ID: "custom", Title: "自定义模型 API", Key: "required", Custom: true, APIs: dshAPIs, Note: "接 OpenAI 兼容网关或自己部署的模型服务：选协议、填地址和模型名"},
	},
}

// 密钥管理工具（1Password、Bitwarden Secrets Manager）的命令行：没有模型，要配的是访问令牌（和服务器地址）。
// 做法和上面一样：令牌写进 secret.env，启动脚本运行时带上，所以这台主机上的 AI 助手直接运行 op、bws 就能取值，
// 自己的环境里不用有令牌。
func init() {
	aiProviders["op"] = []Provider{
		{ID: "service-account", Title: "1Password 服务账号", KeyEnv: "OP_SERVICE_ACCOUNT_TOKEN", Key: "required", Note: "在 1Password 里建一个服务账号，只给它要用到的保险库，把它的令牌存成应用密钥"},
	}
	aiProviders["bws"] = []Provider{
		{ID: "us", Title: "Bitwarden 云（bitwarden.com）", KeyEnv: "BWS_ACCESS_TOKEN", Key: "required", Note: "在 Secrets Manager 里建一个机器账号，只给它要用到的项目，把它的访问令牌存成应用密钥"},
		{ID: "eu", Title: "Bitwarden 云（bitwarden.eu）", BaseURL: "https://vault.bitwarden.eu", KeyEnv: "BWS_ACCESS_TOKEN", Key: "required"}, // hygiene:allow 供应商公开的接口地址
		{ID: "custom", Title: "自己部署的 Bitwarden", KeyEnv: "BWS_ACCESS_TOKEN", Key: "required", Custom: true},
	}
}

// vaultKinds 是密钥管理工具的配置方式：值是服务器地址用的变量名（空表示这个工具不认服务器地址）。
var vaultKinds = map[string]string{"op": "", "bws": "BWS_SERVER_URL"}

// OpenClaw 和 Hermes Agent 是通用的 Agent 框架，配置写在它们自己的目录里（~/.openclaw、~/.hermes），
// 网关进程、消息通道也都读那里，所以不另起目录、不包启动脚本：设置用它们自己的配置命令合并进去（别的设置不动），
// API Key 合并进它们自己的 .env（只有登录账号可读），同样从标准输入来。
func init() {
	// OpenClaw：每个供应商都写成它配置里的一个自定义供应商（地址 + 协议 + 模型），Key 的变量名固定。
	// 各家的 Anthropic 兼容接口和 Claude Code 用的是同一批。
	oc := []Provider{
		{ID: "anthropic", Title: "Anthropic 官方", BaseURL: "https://api.anthropic.com", API: "anthropic-messages", Models: []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5", "claude-fable-5-2"}, Key: "required"}, // hygiene:allow 供应商公开的接口地址
		{ID: "openai", Title: "OpenAI 官方", BaseURL: "https://api.openai.com/v1", API: "openai-responses", Models: []string{"gpt-6.2-sol", "gpt-6.2-astra", "gpt-6.1-terra"}, Key: "required"},                                        // hygiene:allow 供应商公开的接口地址
	}
	for _, p := range aiProviders["claude"] {
		if p.BaseURL != "" {
			p.API, p.Note = "anthropic-messages", ""
			oc = append(oc, p)
		}
	}
	aiProviders["openclaw"] = append(oc, Provider{ID: "custom", Title: "自定义模型 API", Key: "required", Custom: true, APIs: dshAPIs, Note: "接 OpenAI 兼容网关或自己部署的模型服务：选协议、填地址和模型名"})

	// Hermes Agent：用它内置的供应商（ID 和变量名以它的文档为准）；自定义的是 OpenAI 兼容接口。
	aiProviders["hermes"] = []Provider{
		{ID: "openrouter", Title: "OpenRouter", KeyEnv: "OPENROUTER_API_KEY", Key: "required", Note: "模型写 OpenRouter 上的完整名字"},
		{ID: "anthropic", Title: "Anthropic", KeyEnv: "ANTHROPIC_API_KEY", Models: []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5", "claude-fable-5-2"}, Key: "required"},
		{ID: "openai-api", Title: "OpenAI", KeyEnv: "OPENAI_API_KEY", Models: []string{"gpt-6.2-sol", "gpt-6.2-astra", "gpt-6.1-terra"}, Key: "required"},
		{ID: "deepseek", Title: "DeepSeek", KeyEnv: "DEEPSEEK_API_KEY", Models: []string{"deepseek-v4-pro", "deepseek-flash"}, Key: "required"},
		{ID: "gemini", Title: "Google Gemini", KeyEnv: "GEMINI_API_KEY", Models: []string{"gemini-pro-latest", "gemini-flash-latest"}, Key: "required"},
		{ID: "xai", Title: "xAI Grok", KeyEnv: "XAI_API_KEY", Models: []string{"grok-4.7", "grok-4.6"}, Key: "required"},
		{ID: "zai", Title: "Z.ai（智谱国际）", KeyEnv: "GLM_API_KEY", Models: []string{"glm-5.4", "glm-5.3-flash"}, Key: "required"},
		{ID: "kimi-coding", Title: "Kimi Coding 订阅", KeyEnv: "KIMI_API_KEY", Models: []string{"kimi-for-coding", "kimi-for-coding-highspeed"}, Key: "required"},
		{ID: "minimax", Title: "MiniMax", KeyEnv: "MINIMAX_API_KEY", Models: []string{"MiniMax-M4", "MiniMax-M3.1-Flash"}, Key: "required"},
		{ID: "custom", Title: "自定义（OpenAI 兼容接口）", KeyEnv: agentKeyEnv, Key: "required", Custom: true},
	}
}

// agentKeyEnv 是 Hostower 给自定义供应商的 API Key 起的变量名。
const agentKeyEnv = "HOSTOWER_PROVIDER_API_KEY"

// agentHome 是这两种工具自己的配置目录（相对家目录）。
var agentHome = map[string]string{"openclaw": ".openclaw", "hermes": ".hermes"}

// agentContainers 是这两种工具的容器版：配置目录在容器的数据卷里，设置和 API Key 用 docker exec 写进去。
// env 是容器里 .env 的位置（由容器里的 sh 展开）；user 是写文件要用的账号（空表示镜像本来的那个）：
// Hermes 的镜像里 docker exec 默认是 root，它自己的命令会降到 hermes，我们直接写的 .env 也要归 hermes。
// restart 表示改完要重启容器：OpenClaw 的网关只在启动时读 .env；Hermes 每次请求都重新读。
var agentContainers = map[string]struct {
	env, user string
	restart   bool
}{
	"openclaw": {env: "$HOME/.openclaw/.env", restart: true},
	"hermes":   {env: "/opt/data/.env", user: "hermes"},
}

// AIView 是给页面看的配置能力：有哪些供应商、怎么登录订阅。
type AIView struct {
	Configure
	Providers []Provider `json:"providers"`
	// Vault 为真表示这是密钥管理工具：没有模型，要配的是访问令牌。
	Vault bool `json:"vault,omitempty"`
}

// AIConfig 是一次配置。Secret 是应用密钥的名字：空表示 API Key 不变。
type AIConfig struct {
	Provider   string `json:"provider"`
	BaseURL    string `json:"baseUrl"`
	Model      string `json:"model"`
	SmallModel string `json:"smallModel"`
	Secret     string `json:"secret"`
	// API 是自定义接口的协议（DeepSeek Harness 的自定义模型 API 用）。
	API string `json:"api"`
}

// AIPlan 是渲染好的配置命令。KeyRef 不为空时，API Key 从标准输入送进去：
// Dotenv 为真时写成 secret.env 的一行（变量名 KeyEnv），否则原样送给 codex login --with-api-key。
type AIPlan struct {
	Command string
	KeyEnv  string
	KeyRef  string
	Dotenv  bool
	Params  map[string]string
}

var (
	// 模型名：OpenRouter 的 ~ 开头别名、Cloudflare 的 @cf/ 开头名字都要能写。值写进配置时一律加引号。
	aiModelRe = regexp.MustCompile(`^[A-Za-z0-9._:/@~\[\]-]{1,120}$`)
)

// ValidModel 报告一个模型名能不能用：字符在允许的范围里，也不会被命令行当成参数。
func ValidModel(m string) bool { return aiModelRe.MatchString(m) && m[0] != '-' }

func (a *App) aiView() *AIView {
	if a.Configure == nil {
		return nil
	}
	_, vault := vaultKinds[a.Configure.Kind]
	return &AIView{Configure: *a.Configure, Providers: aiProviders[a.Configure.Kind], Vault: vault}
}

func findProvider(kind, id string) (Provider, bool) {
	for _, p := range aiProviders[kind] {
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}

func validBaseURL(s string) error {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(s) > 300 ||
		strings.ContainsAny(s, "'\"`$\\ \n\r\t") {
		return errors.New("接口地址要是 https:// 开头的完整地址")
	}
	return nil
}

// envFileLine 渲染 config.env 里的一行：值加单引号，被 sh 读入时原样生效。
func envFileLine(k, v string) string { return k + "=" + snippet.Quote(v) }

// PlanAIConfig 渲染配置命令。rec 是主机上记的现状（rec.Config 来自 config.json：用来知道 API Key 的变量名变没变）。
// 配置记在 config.json 里，不动 app.json（那里记的是装了哪个版本）。
func (a *App) PlanAIConfig(rec Record, c AIConfig) (*AIPlan, error) {
	if a.Configure == nil {
		return nil, errors.New("这个应用没有可以配置的模型和 API Key")
	}
	// 容器应用只有这两种 Agent 能配：容器名就是实例名（只有一个服务），配置在它的数据卷里。
	_, inContainer := agentContainers[a.Configure.Kind]
	inContainer = inContainer && a.Type == TypeCompose
	if !IsCLI(a.Type) && !inContainer {
		return nil, errors.New("这个应用没有可以配置的模型和 API Key")
	}
	if rec.App != a.Name || !InstanceRe.MatchString(rec.Instance) {
		return nil, errors.New("实例和应用对不上")
	}
	kind := a.Configure.Kind
	p, ok := findProvider(kind, c.Provider)
	if !ok {
		return nil, errors.New("不认识的模型供应商")
	}
	base := p.BaseURL
	if p.Custom || (kind == "dsh" && c.BaseURL != "") {
		if err := validBaseURL(c.BaseURL); err != nil {
			return nil, err
		}
		base = c.BaseURL
	}
	if _, vault := vaultKinds[kind]; vault && (c.Model != "" || c.SmallModel != "") {
		return nil, errors.New("这个工具没有模型可以配置")
	}
	for _, m := range []string{c.Model, c.SmallModel} {
		if m != "" && !aiModelRe.MatchString(m) {
			return nil, fmt.Errorf("模型名 %q 的格式不对", m)
		}
	}
	if c.Secret != "" && !SecretNameRe.MatchString(c.Secret) {
		return nil, errors.New("应用密钥的名字不合法")
	}
	if kind == "codex" && p.Custom && c.Model == "" {
		return nil, errors.New("自定义供应商要填模型名")
	}
	if agentHome[kind] != "" && c.Model == "" {
		return nil, errors.New("要填模型名（作为默认模型）")
	}
	// DeepSeek Harness 走第三方提供商时，模型就是默认模型，必须填；自定义接口还要选协议。
	dshRoute := kind == "dsh" && p.ID != "deepseek"
	if dshRoute && c.Model == "" {
		return nil, errors.New("第三方提供商要填模型名（作为默认模型）")
	}
	if p.Custom && len(p.APIs) > 0 && !slices.Contains(p.APIs, c.API) {
		return nil, errors.New("请选择接口协议")
	}

	// API Key 用哪个变量、怎么送：
	plan := &AIPlan{Params: map[string]string{"provider": p.ID}}
	keyEnv, dotenv := "", true
	switch kind {
	case "claude":
		keyEnv = "ANTHROPIC_AUTH_TOKEN"
		if p.ID == "anthropic" {
			keyEnv = "ANTHROPIC_API_KEY"
		}
	case "codex":
		if p.ID == "openai" {
			keyEnv, dotenv = "OPENAI_API_KEY", false // 交给 codex login --with-api-key，存在 CODEX_HOME/auth.json
		} else {
			keyEnv = "HOSTOWER_PROVIDER_API_KEY"
		}
	case "dsh":
		keyEnv = "DEEPSEEK_API_KEY"
		if dshRoute {
			keyEnv = "HOSTOWER_PROVIDER_API_KEY" // cordis.patch.yml 里的 apiKeyEnv 指向它
		}
	case "openclaw":
		keyEnv = agentKeyEnv
	case "hermes", "op", "bws":
		keyEnv = p.KeyEnv
	}
	keepKey := false
	// 沿用主机上已有的 Key：必须是同一个供应商（同一种 Key）。换了供应商，旧 Key 用不了。
	sameKey := rec.Config["provider"] == p.ID && rec.Config["key_env"] == keyEnv && rec.Config["secret"] != ""
	switch {
	case c.Secret != "":
		plan.KeyEnv, plan.KeyRef, plan.Dotenv = keyEnv, "app/"+c.Secret, dotenv
		plan.Params["secret"], plan.Params["key_env"] = c.Secret, keyEnv
	case p.Key == "required" && !sameKey:
		if _, vault := vaultKinds[kind]; vault {
			return nil, errors.New("需要访问令牌：请选择一个应用密钥")
		}
		return nil, errors.New("这个供应商需要 API Key：请选择一个应用密钥")
	case sameKey:
		keepKey = true // 沿用主机上已有的 Key
		plan.Params["secret"], plan.Params["key_env"] = rec.Config["secret"], keyEnv
	}

	// config.env：普通设置。
	inst := rec.Instance
	var env []string
	switch kind {
	case "claude":
		env = append(env, envFileLine("DISABLE_AUTOUPDATER", "1")) // 更新由 Hostower 管（应用市场的“更新”）
		if base != "" {
			env = append(env, envFileLine("ANTHROPIC_BASE_URL", base), envFileLine("ANTHROPIC_API_KEY", ""))
		}
		if c.Model != "" {
			small := c.SmallModel
			if small == "" {
				small = c.Model
			}
			env = append(env, envFileLine("ANTHROPIC_MODEL", c.Model), envFileLine("ANTHROPIC_DEFAULT_OPUS_MODEL", c.Model),
				envFileLine("ANTHROPIC_DEFAULT_SONNET_MODEL", c.Model), envFileLine("ANTHROPIC_DEFAULT_HAIKU_MODEL", small))
		}
	case "codex":
		env = append(env, `CODEX_HOME="$HOME/.hostower/apps/`+inst+`/home"`)
	case "dsh":
		env = append(env, `DSH_HOME="$HOME/.hostower/apps/`+inst+`/home"`, envFileLine("DSH_TELEMETRY_DISABLED", "1"))
		if base != "" && !dshRoute {
			env = append(env, envFileLine("DEEPSEEK_BASE_URL", base))
		}
	case "op", "bws":
		if v := vaultKinds[kind]; v != "" && base != "" {
			env = append(env, envFileLine(v, base))
		}
	}
	if p.Custom && len(p.APIs) > 0 {
		plan.Params["api"] = c.API
	}
	for k, v := range map[string]string{"base_url": base, "model": c.Model, "small_model": c.SmallModel} {
		if v != "" {
			plan.Params[k] = v
		}
	}

	var b strings.Builder
	w := func(s string) { b.WriteString(s) }
	w(`umask 077; a="$HOME/.hostower/apps/` + inst + `"; `)
	w(`[ -r "$a/app.json" ] || { echo 'hostower: 这台主机上还没有装这个工具'; exit 3; }; `)
	if inContainer {
		api := p.API
		if p.Custom {
			api = c.API
		}
		w(agentContainerConfig(kind, inst, p, plan.KeyRef != "", keyEnv, base, api, c.Model))
		cfg, _ := json.Marshal(struct {
			Instance string            `json:"instance"`
			Config   map[string]string `json:"config"`
		}{inst, plan.Params})
		w(`printf '%s\n' ` + snippet.Quote(string(cfg)) + ` > "$a/config.json"; `)
		w(`echo 'hostower: 配置已写入并生效'`)
		plan.Command = b.String()
		return plan, nil
	}
	if home := agentHome[kind]; home != "" {
		// 这两种工具的设置合并进它们自己的目录，不写 config.env、不包启动脚本。
		w(`e="$HOME/` + home + `/.env"; mkdir -p "$HOME/` + home + `" || exit 1; touch "$e" || exit 1; `)
		if plan.KeyRef != "" {
			// 标准输入是一行 变量='值'：换掉 .env 里同名的那一行，别的行不动。
			w(`{ grep -v '^` + keyEnv + `=' "$e"; cat; } > "$e.hostower" && mv -f "$e.hostower" "$e" || exit 1; `)
		}
		bin := `"$HOME/.local/bin/` + rec.Bins[0] + `"`
		switch kind {
		case "openclaw":
			api := p.API
			if p.Custom {
				api = c.API
			}
			w(`cat > "$a/patch.json" <<'` + heredocTag + `' || exit 1` + "\n")
			w(openclawPatch(base, api, c.Model))
			w(heredocTag + "\n")
			w(bin + ` config patch --file "$a/patch.json" --replace-path models.providers.hostower.models </dev/null || { echo 'hostower: 写入 OpenClaw 的配置失败'; exit 1; }; `)
		case "hermes":
			keyRef := ""
			if p.Custom {
				keyRef = keyEnv // 自定义接口的 Key 用哪个变量要写进配置；内置供应商各认各的变量
			}
			for _, kv := range [][2]string{{"model.provider", p.ID}, {"model.default", c.Model}, {"model.base_url", base}, {"model.key_env", keyRef}} {
				w(bin + ` config set ` + kv[0] + ` ` + snippet.Quote(kv[1]) + ` >/dev/null </dev/null || { echo 'hostower: 写入 Hermes Agent 的配置失败'; exit 1; }; `)
			}
		}
		cfg, _ := json.Marshal(struct {
			Instance string            `json:"instance"`
			Config   map[string]string `json:"config"`
		}{inst, plan.Params})
		w(`printf '%s\n' ` + snippet.Quote(string(cfg)) + ` > "$a/config.json"; `)
		w(`echo 'hostower: 配置已写入，下次运行 ` + rec.Bins[0] + ` 时生效'`)
		plan.Command = b.String()
		return plan, nil
	}
	w(`mkdir -p "$a/home" || exit 1; `)
	// API Key：写进 secret.env（从标准输入），或者交给 codex login；不需要 Key 时清掉旧的。
	switch {
	case plan.KeyRef != "" && plan.Dotenv:
		w(`cat > "$a/secret.env" || exit 1; `)
	case plan.KeyRef != "":
		w(`: > "$a/secret.env"; `)
	case !keepKey:
		w(`: > "$a/secret.env"; `)
	}
	w(`printf '%s\n'`)
	for _, l := range env {
		w(" " + snippet.Quote(l))
	}
	w(` > "$a/config.env" || exit 1; `)
	if kind == "codex" {
		w(`cat > "$a/home/config.toml" <<'` + heredocTag + `' || exit 1` + "\n")
		w(codexTOML(p, base, c.Model))
		w(heredocTag + "\n")
		w(codexMCPAppend) // 接入过 Hostower 的 MCP：重写配置时补回那一段
	}
	if kind == "dsh" {
		w(`cat > "$a/home/cordis.patch.yml" <<'` + heredocTag + `' || exit 1` + "\n")
		w(dshPatch(p, base, c.Model, c.API))
		w(heredocTag + "\n")
	}
	if plan.KeyRef != "" && !plan.Dotenv {
		// codex login --with-api-key 从标准输入读 Key，存进 CODEX_HOME/auth.json。
		w(`nb=; [ -r "$a/nodebin" ] && read -r nb < "$a/nodebin"; P="$PATH"; [ -z "$nb" ] || P="$nb:$PATH"; `)
		w(`CODEX_HOME="$a/home" PATH="$P" "$HOME/.hostower/npm/bin/codex" login --with-api-key || exit 1; `)
	}
	// 启动脚本：老版本装的脚本不读配置，这里一并改成新的。
	binDir := npmBinDir
	if a.Type == TypeBinary {
		binDir = `$a/bin`
	}
	w(wrapperScript(inst, rec.Bins, binDir))
	cfg, _ := json.Marshal(struct {
		Instance string            `json:"instance"`
		Config   map[string]string `json:"config"`
	}{inst, plan.Params})
	w(`printf '%s\n' ` + snippet.Quote(string(cfg)) + ` > "$a/config.json"; `)
	w(`echo 'hostower: 配置已写入，下次运行 ` + strings.Join(rec.Bins, "、") + ` 时生效'`)
	plan.Command = b.String()
	return plan, nil
}

// agentContainerConfig 渲染容器版的配置命令：和装在登录账号里的那一版写的是同样的内容，只是在容器里写。
// 标准输入（有新 Key 时是一行 变量='值'）由第一条 docker exec 读走，合并进容器里的 .env；
// 设置用工具自己的配置命令合并，别的设置（通道、订阅登录的凭据）不动。
func agentContainerConfig(kind, inst string, p Provider, newKey bool, keyEnv, base, api, model string) string {
	ct := agentContainers[kind]
	exec := "docker exec "
	if ct.user != "" {
		exec += "-u " + ct.user + " "
	}
	var b strings.Builder
	w := func(s string) { b.WriteString(s) }
	w(`[ "$(docker inspect -f '{{.State.Running}}' ` + inst + ` 2>/dev/null)" = true ] || { echo 'hostower: 容器没在运行：先在“已安装”里启动它'; exit 3; }; `)
	if newKey {
		w("docker exec -i ")
		if ct.user != "" {
			w("-u " + ct.user + " ")
		}
		w(inst + " sh -c " + snippet.Quote(`umask 077; e="`+ct.env+`"; touch "$e" || exit 1; { grep -v "^`+keyEnv+`=" "$e"; cat; } > "$e.hostower" && mv -f "$e.hostower" "$e"`) +
			` || { echo 'hostower: 写入 API Key 失败'; exit 1; }; `)
	}
	switch kind {
	case "openclaw":
		w("docker exec -i " + inst + " sh -c " + snippet.Quote(`umask 077; cat > /tmp/hostower-patch.json && openclaw config patch --file /tmp/hostower-patch.json --replace-path models.providers.hostower.models </dev/null`) +
			" <<'" + heredocTag + "' || { echo 'hostower: 写入 OpenClaw 的配置失败'; exit 1; }\n")
		w(openclawPatch(base, api, model))
		w(heredocTag + "\n")
	case "hermes":
		keyRef := ""
		if p.Custom {
			keyRef = keyEnv
		}
		for _, kv := range [][2]string{{"model.provider", p.ID}, {"model.default", model}, {"model.base_url", base}, {"model.key_env", keyRef}} {
			w(exec + inst + " hermes config set " + kv[0] + " " + snippet.Quote(kv[1]) + ` >/dev/null </dev/null || { echo 'hostower: 写入 Hermes Agent 的配置失败'; exit 1; }; `)
		}
	}
	if ct.restart {
		// 重启后等健康检查通过再算完：起不来时把最近的日志带回来。
		w("docker restart " + inst + " >/dev/null || exit 1; ")
		w(`i=0; until [ "$(docker inspect -f '{{.State.Health.Status}}' ` + inst + ` 2>/dev/null)" = healthy ]; do i=$((i+1)); `)
		w(`if [ "$i" -ge 120 ]; then echo 'hostower: 容器两分钟内没有起来，最近的日志：'; docker logs --tail 30 ` + inst + ` 2>&1; exit 1; fi; sleep 1; done; `)
	}
	return b.String()
}

// openclawPatch 渲染交给 openclaw config patch 的 JSON：把供应商写成 models.providers.hostower，默认模型指到它。
// 对象按层合并、数组整个替换，所以配置里别的设置（通道、MCP、别的供应商）不动。Key 只写变量名，由 OpenClaw 从它的 .env 里取。
func openclawPatch(base, api, model string) string {
	type m = map[string]any
	b, _ := json.MarshalIndent(m{
		"agents": m{"defaults": m{"model": m{"primary": "hostower/" + model}}},
		"models": m{"mode": "merge", "providers": m{"hostower": m{
			"baseUrl": base, "apiKey": "${" + agentKeyEnv + "}", "api": api,
			"models": []m{{"id": model, "name": model}},
		}}},
	}, "", "  ")
	return string(b) + "\n"
}

func codexTOML(p Provider, base, model string) string {
	var t strings.Builder
	t.WriteString("# 由 Hostower 生成：在“应用 → 已安装 → 配置”里修改，手动改的内容下次配置时会被覆盖。\n")
	t.WriteString("cli_auth_credentials_store = \"file\"\n")
	t.WriteString("check_for_update_on_startup = false\n")
	if model != "" {
		t.WriteString("model = " + tomlString(model) + "\n")
	}
	if p.Custom {
		t.WriteString("model_provider = \"hostower\"\n\n[model_providers.hostower]\n")
		t.WriteString("name = \"Hostower 配置的供应商\"\n")
		t.WriteString("base_url = " + tomlString(base) + "\n")
		t.WriteString("env_key = \"HOSTOWER_PROVIDER_API_KEY\"\n")
		t.WriteString("wire_api = \"responses\"\n")
	}
	return t.String()
}

// dshRouteCustom 是自定义模型 API 在 DeepSeek Harness 里的路由名。
const dshRouteCustom = "hostower-custom"

// dshPatch 渲染 DeepSeek Harness 的 home 级配置层（$DSH_HOME/cordis.patch.yml）。
// 按 id 改写的行会整体替换那一行的配置；这个文件由 Hostower 管，每次配置整个重写。
// 没有要改的（DeepSeek 官方、没指定模型）时写 []：空文件会让 dsh 启动失败。
func dshPatch(p Provider, base, model, api string) string {
	var t strings.Builder
	t.WriteString("# 由 Hostower 生成：在“应用 → 已安装 → 配置”里修改，手动改的内容下次配置时会被覆盖。\n")
	route := ""
	switch {
	case p.ID == "deepseek":
		if model == "" {
			t.WriteString("[]\n")
			return t.String()
		}
		route = "deepseek-official"
	case p.Custom:
		route = dshRouteCustom
		t.WriteString("- id: llm-pi-ai\n  config:\n    providers:\n      " + route + ":\n")
		t.WriteString("        displayName: \"Custom (Hostower)\"\n")
		t.WriteString("        apiKeyEnv: HOSTOWER_PROVIDER_API_KEY\n")
		t.WriteString("        api: " + yamlString(api) + "\n")
		t.WriteString("        baseURL: " + yamlString(base) + "\n")
		t.WriteString("        models:\n          - id: " + yamlString(model) + "\n")
	default:
		route = p.ID
		t.WriteString("- id: llm-pi-ai\n  config:\n    providers:\n      " + yamlString(route) + ":\n")
		t.WriteString("        apiKeyEnv: HOSTOWER_PROVIDER_API_KEY\n")
		if base != "" {
			t.WriteString("        baseURL: " + yamlString(base) + "\n")
		}
	}
	t.WriteString("- id: agent-default-model\n  config:\n    provider: " + yamlString(route) + "\n    model: " + yamlString(model) + "\n")
	return t.String()
}

// yamlString 把校验过的值写成 YAML 双引号字符串（JSON 字符串也是合法的 YAML；模型名可能以 @、~ 开头）。
func yamlString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// tomlString 把校验过的值写成 TOML 字符串（值里没有引号和反斜杠，前面的校验保证了）。
func tomlString(s string) string { return `"` + s + `"` }

// npmBinDir 是 npm 装的命令所在的目录。
const npmBinDir = `$HOME/.hostower/npm/bin`

// wrapperScript 渲染（覆盖）命令行工具的启动脚本：读 config.env、secret.env，用装时选的 Node.js，再运行真正的程序。
// 脚本内容是固定的，不含任何配置值；不是 Hostower 装的同名文件不动。
// dir 是真正的程序所在的目录（脚本里可以用 $a 指实例目录）。
func wrapperScript(inst string, bins []string, dir string) string {
	var b strings.Builder
	for _, bin := range bins {
		if !binRe.MatchString(bin) {
			continue
		}
		lines := []string{
			"#!/bin/sh",
			"# hostower-app " + inst,
			`a="$HOME/.hostower/apps/` + inst + `"`,
			`set -a; [ -r "$a/config.env" ] && . "$a/config.env"; [ -r "$a/secret.env" ] && . "$a/secret.env"; [ -r "$a/mcp.env" ] && . "$a/mcp.env"; set +a`,
			`nb=; [ -r "$a/nodebin" ] && read -r nb < "$a/nodebin"; [ -n "$nb" ] && PATH="$nb:$PATH"`,
			`exec "` + dir + `/` + bin + `" "$@"`,
		}
		f := `"$HOME/.local/bin/` + bin + `"`
		b.WriteString(`mkdir -p "$HOME/.local/bin"; if [ ! -e ` + f + ` ] || grep -q 'hostower-app ` + inst + `' ` + f + ` 2>/dev/null; then printf '%s\n'`)
		for _, l := range lines {
			b.WriteString(" " + snippet.Quote(l))
		}
		b.WriteString(` > ` + f + ` && chmod 755 ` + f + `; else echo "hostower: ` + "$HOME/.local/bin/" + bin + ` 已经存在（不是 Hostower 装的），没有覆盖它"; fi; `)
	}
	return b.String()
}

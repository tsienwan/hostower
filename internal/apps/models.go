package apps

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// 模型目录：供应商出了新模型，页面上的候选要能跟上，不等 Hostower 发新版本。
//
// 各家自己的“列出模型”接口大多要带 API Key，而 Key 只能在执行器里取出（硬规则 7），面板不能拿着它去问。
// 所以用公开的模型目录 models.dev：不用 Key，按供应商列出模型和发布日期。
// 这是面板自己发出的请求，不带任何主机、用户或凭据的信息；只在有人打开配置模型的页面时才查，结果缓存半天。
// 查不到时页面照常用内置的预置，模型名也始终可以手输：目录只是候选，不参与校验，也不进命令。

// modelCatalogURL 是公开模型目录的地址。
const modelCatalogURL = "https://models.dev/api.json" // hygiene:allow 公开的模型目录

// modelCatalogIDs 把这里的供应商预置对到目录里的供应商编号（工具种类/供应商 → 目录编号）。
// 没列出来的（自定义接口、OpenRouter、目录里没有或对不准的）只用内置的预置。
var modelCatalogIDs = map[string]string{
	"claude/anthropic": "anthropic", "codex/openai": "openai",
	"claude/deepseek": "deepseek", "claude/kimi": "moonshotai", "claude/kimi-cn": "moonshotai-cn",
	"claude/glm-cn": "zhipuai", "claude/zai": "zai", "claude/qwen-coding": "alibaba-coding-plan", "claude/minimax": "minimax",

	"dsh/deepseek": "deepseek", "dsh/openai": "openai", "dsh/anthropic": "anthropic", "dsh/google": "google", "dsh/xai": "xai",
	"dsh/moonshotai": "moonshotai", "dsh/moonshotai-cn": "moonshotai-cn", "dsh/kimi-coding": "kimi-code-plan-global",
	"dsh/zai": "zai", "dsh/zai-coding-cn": "zhipuai-coding-plan", "dsh/minimax": "minimax", "dsh/minimax-cn": "minimax-cn",
	"dsh/qwen-token-plan": "alibaba-token-plan", "dsh/qwen-token-plan-cn": "alibaba-token-plan-cn", "dsh/xiaomi": "xiaomi",
	"dsh/mistral": "mistral", "dsh/groq": "groq", "dsh/cerebras": "cerebras", "dsh/fireworks": "fireworks-ai", "dsh/together": "togetherai",
	"dsh/huggingface": "huggingface", "dsh/nvidia": "nvidia", "dsh/baseten": "baseten", "dsh/vercel-ai-gateway": "vercel", "dsh/opencode": "opencode",

	"openclaw/anthropic": "anthropic", "openclaw/openai": "openai", "openclaw/deepseek": "deepseek", "openclaw/kimi": "moonshotai", "openclaw/kimi-cn": "moonshotai-cn",
	"openclaw/glm-cn": "zhipuai", "openclaw/zai": "zai", "openclaw/qwen-coding": "alibaba-coding-plan", "openclaw/minimax": "minimax",

	"hermes/anthropic": "anthropic", "hermes/openai-api": "openai", "hermes/deepseek": "deepseek", "hermes/gemini": "google", "hermes/xai": "xai",
	"hermes/zai": "zai", "hermes/kimi-coding": "kimi-code-plan-global", "hermes/minimax": "minimax",
}

// modelEffortIDs 是只用来查思考强度的供应商（不进配置页的候选）：Hermes 用订阅登录的那几家，和模型名带着厂商的聚合站。
var modelEffortIDs = map[string]string{
	"hermes/openrouter": "openrouter", "hermes/nous": "openrouter", "hermes/openai-codex": "openai", "hermes/xai-oauth": "xai", "hermes/copilot": "github-copilot",
}

// modelCatalogMax 是每个供应商最多给出多少个模型（按发布日期从新到旧）。
const modelCatalogMax = 24

// ModelCatalog 查公开的模型目录，结果缓存一段时间。
type ModelCatalog struct {
	URL    string
	Client *http.Client
	TTL    time.Duration

	mu     sync.Mutex
	models map[string][]CatalogModel // 目录里的供应商编号 → 模型，从新到旧
	at     time.Time                 // 上一次查到的时间
	tried  time.Time                 // 上一次去查的时间（不管成没成）
	err    error
}

// NewModelCatalog 创建模型目录的查询。
func NewModelCatalog() *ModelCatalog {
	return &ModelCatalog{URL: modelCatalogURL, Client: &http.Client{Timeout: 20 * time.Second}, TTL: 12 * time.Hour}
}

// CatalogModel 是目录里的一个模型。
type CatalogModel struct {
	ID string
	// Efforts 是它认的思考强度（none 表示能关掉思考）；空表示没有档位可调。
	Efforts []string
	// Budget：思考深浅按用量上限给，不分档位。
	Budget bool
}

// ModelList 是一种工具各个供应商现在的模型候选。
type ModelList struct {
	// Providers 是供应商编号 → 模型名（从新到旧）。只有目录里对得上的供应商才有。
	Providers map[string][]string `json:"providers"`
	// At 是目录上一次查到的时间；没查到过是空。
	At *time.Time `json:"at,omitempty"`
	// Error 非空表示这次没查到（用的是旧的或者内置的）。
	Error string `json:"error,omitempty"`
}

// For 返回一种工具（codex、claude、dsh、openclaw、hermes）各个供应商的模型候选。
// 缓存过期了就去查一次；查不到时返回上一次的结果（可能是空的）和原因。
func (c *ModelCatalog) For(ctx context.Context, kind string) ModelList {
	models, at, err := c.load(ctx)
	out := ModelList{Providers: map[string][]string{}}
	if !at.IsZero() {
		out.At = &at
	}
	if err != nil {
		out.Error = err.Error()
	}
	for _, p := range aiProviders[kind] {
		list := models[modelCatalogIDs[kind+"/"+p.ID]]
		for _, m := range list[:min(len(list), modelCatalogMax)] {
			out.Providers[p.ID] = append(out.Providers[p.ID], m.ID)
		}
	}
	return out
}

// Choices 返回一种工具各个供应商的全部候选：内置的预置在前（常用的），后面接目录里更新的。
func (c *ModelCatalog) Choices(ctx context.Context, kind string) map[string][]string {
	live := c.For(ctx, kind).Providers
	out := map[string][]string{}
	for _, p := range aiProviders[kind] {
		list := append([]string{}, p.Models...)
		for _, m := range live[p.ID] {
			if !slices.Contains(list, m) {
				list = append(list, m)
			}
		}
		if len(list) > 0 {
			out[p.ID] = list
		}
	}
	return out
}

// Model 查一个模型在目录里的样子。model 可以是 opus 这种别名，按同系列里最新的那个算。
func (c *ModelCatalog) Model(ctx context.Context, kind, provider, model string) (CatalogModel, bool) {
	models, _, _ := c.load(ctx)
	id := modelCatalogIDs[kind+"/"+provider]
	if id == "" {
		id = modelEffortIDs[kind+"/"+provider]
	}
	for _, m := range models[id] { // 从新到旧
		if m.ID == model || kind == "claude" && strings.HasPrefix(m.ID, "claude-"+model+"-") {
			return m, true
		}
	}
	return CatalogModel{}, false
}

// ProviderTitle 是一种工具的某个供应商预置的显示名；没有这个预置时原样返回编号。
func ProviderTitle(kind, id string) string {
	for _, p := range aiProviders[kind] {
		if p.ID == id {
			return p.Title
		}
	}
	return id
}

func (c *ModelCatalog) load(ctx context.Context) (map[string][]CatalogModel, time.Time, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	fresh := c.TTL
	if c.err != nil {
		fresh = failTTL // 目录连不上时不要每次打开页面都等一个超时
	}
	if !c.tried.IsZero() && time.Since(c.tried) < fresh {
		return c.models, c.at, c.err
	}
	models, err := c.fetch(ctx)
	if err != nil && ctx.Err() != nil {
		return c.models, c.at, err // 是调用方取消了，不算目录的问题
	}
	c.tried, c.err = time.Now(), err
	if err == nil {
		c.models, c.at = models, c.tried
	}
	return c.models, c.at, c.err
}

func (c *ModelCatalog) fetch(ctx context.Context) (map[string][]CatalogModel, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, errors.New("连不上模型目录")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New("模型目录返回 " + resp.Status)
	}
	var body map[string]struct {
		Models map[string]struct {
			ID       string `json:"id"`
			Released string `json:"release_date"`
			ToolCall bool   `json:"tool_call"`
			Status   string `json:"status"`
			Options  []struct {
				Type   string   `json:"type"`
				Values []string `json:"values"`
			} `json:"reasoning_options"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&body); err != nil {
		return nil, errors.New("模型目录的内容读不懂")
	}
	want := map[string]bool{}
	for _, id := range modelCatalogIDs {
		want[id] = true
	}
	for _, id := range modelEffortIDs {
		want[id] = true
	}
	out := map[string][]CatalogModel{}
	for id, p := range body {
		if !want[id] {
			continue
		}
		type item struct {
			CatalogModel
			released string
		}
		var items []item
		for _, m := range p.Models {
			// 这些工具都要调用工具，不能调用工具的（画图、语音、向量）不列；停用的不列。
			// 目录是外面来的内容：名字不合规则的直接丢掉，免得把奇怪的东西带进页面。
			if !m.ToolCall || m.Status == "deprecated" || !aiModelRe.MatchString(m.ID) {
				continue
			}
			it := item{CatalogModel{ID: m.ID}, m.Released}
			for _, o := range m.Options {
				switch o.Type {
				case "toggle":
					it.Efforts = append([]string{"none"}, it.Efforts...)
				case "effort":
					it.Efforts = append(it.Efforts, o.Values...)
				case "budget_tokens":
					it.Budget = true
				}
			}
			items = append(items, it)
		}
		sort.Slice(items, func(i, j int) bool {
			if items[i].released != items[j].released {
				return items[i].released > items[j].released
			}
			return items[i].ID < items[j].ID
		})
		for _, it := range items {
			out[id] = append(out[id], it.CatalogModel)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("模型目录里没有认识的供应商")
	}
	return out, nil
}

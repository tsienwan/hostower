package executor

import "strings"

// simAgentModels 模拟“这个助手现在能用哪些模型”的查询（gateway 的 capsCommand），格式和真的一样；不是这种命令返回 nil。
func (sh *simHost) simAgentModels(cmd string) []string {
	switch {
	case strings.Contains(cmd, " claude auth status --json"):
		return []string{"@model", "@auth", `"loggedIn": true`, `"authMethod": "claude.ai"`, `"apiProvider": "firstParty"`, `"subscriptionType": "max"`}
	case strings.Contains(cmd, " codex debug models "):
		out := []string{"@model", `model = "gpt-6.2-sol"`, "@auth", "Logged in using ChatGPT", "@models"}
		for _, m := range [][3]string{
			{"gpt-6.3-astra", "GPT-6.3-Astra", "low medium high xhigh max ultra persistent"},
			{"gpt-6.2-sol", "GPT-6.2-Sol", "low medium high xhigh max ultra"},
			{"gpt-6.1-terra", "GPT-6.1 Terra", "low medium high xhigh max ultra"},
			{"gpt-6-luna", "GPT-6-Luna", "low medium high xhigh max"},
			{"codex-auto-review", "Codex Auto Review", "low medium high"},
		} {
			out = append(out, `"slug":"`+m[0]+`"`, `"display_name":"`+m[1]+`"`)
			for _, e := range strings.Fields(m[2]) {
				out = append(out, `"effort":"`+e+`"`)
			}
			show := "list"
			if m[0] == "codex-auto-review" {
				show = "hide"
			}
			out = append(out, `"visibility":"`+show+`"`)
		}
		return out
	case strings.Contains(cmd, " agy models"):
		return []string{"Fetching available models...",
			"gemini-4-neon-high\tGemini Neon (High)", "gemini-4-neon-xhigh\tGemini Neon (XHigh)", "gemini-4-neon-medium\tGemini Neon (Medium)", "gemini-4-neon-low\tGemini Neon (Low)",
			"gemini-4-carbon-medium\tGemini Carbon (Medium)", "gemini-4-carbon-high\tGemini Carbon (High)", "gemini-4-carbon-low\tGemini Carbon (Low)",
			"gemini-pro-orchestrator\tOrchestrator (Carbon)",
			"claude-opus-5-5-low\tClaude Opus 5.5 (Low)", "claude-opus-5-5-medium\tClaude Opus 5.5 (Medium)", "claude-opus-5-5-high\tClaude Opus 5.5 (High)"}
	case strings.Contains(cmd, `ask("models", "list", "--json")`):
		return []string{"@caps " + `[{"key":"hostower/deepseek-v4-pro","name":"deepseek-v4-pro","efforts":[],"on":true},` +
			`{"key":"openai/gpt-6.2-sol","name":"GPT-6.2 Sol","efforts":["low","medium","high","xhigh","max"],"on":false},` +
			`{"key":"openai/gpt-5.5","name":"GPT-5.5","efforts":["off","minimal","low","medium","high","xhigh"],"on":false}]`}
	case strings.Contains(cmd, "build_model_options_payload"):
		all := `["none","minimal","low","medium","high","xhigh","max"]`
		return []string{"@caps " + `{"provider":"openai-codex","model":"gpt-6.2-sol","providers":[` +
			`{"id":"deepseek","name":"DeepSeek","auth":"key","expired":false,"models":[{"id":"deepseek-v4-pro","efforts":["none","low","high","max"]},{"id":"deepseek-flash","efforts":["none","low","high","max"]}]},` +
			`{"id":"openai-codex","name":"OpenAI Codex","auth":"login","expired":false,"models":[{"id":"gpt-6.3-astra","efforts":["low","medium","high","xhigh","max","persistent"]},{"id":"gpt-6.2-sol","efforts":["low","medium","high","xhigh","max"]},{"id":"gpt-6-luna","efforts":["none","low","medium","high","xhigh","max"]}]},` +
			`{"id":"nous","name":"Nous Portal","auth":"login","expired":true,"models":[{"id":"nousresearch/hermes-5-405b","efforts":` + all + `},{"id":"openai/gpt-5.5","efforts":` + all + `}]},` +
			`{"id":"custom","name":"Custom endpoint","auth":"own","expired":false,"models":[{"id":"qwen3-coder:30b","efforts":[]}]}],` + sh.fallbackNow().json() + `}`}
	}
	return nil
}

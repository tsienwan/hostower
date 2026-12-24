package executor

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// 模拟 Hermes 的备用模型（gateway 的 fallback.go）：记住写进来的名单，读可用的模型时一起报出来。
// 消息里提到“备用模型”（或 backup model）时，回答按“换了备用模型”的样子给，用来看会话里的说明；再提到“同名”就是换了一家的同一个模型。

type simModel struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

// simFallback 是一台主机上的备用模型：Hermes 自己的，和每个智能体的。
type simFallback struct {
	home []simModel
	bots map[string][]simModel
}

var simFallbackRe = regexp.MustCompile(`main\(json\.loads\(("(?:[^"\\]|\\.)*")\)\)`)

// fallbackNow 是现在设着的备用模型；没改过时模拟成用命令设过一个。
func (sh *simHost) fallbackNow() *simFallback {
	if sh.fallback == nil {
		sh.fallback = &simFallback{home: []simModel{{"deepseek", "deepseek-flash"}}, bots: map[string][]simModel{}}
	}
	return sh.fallback
}

// noteFallback 从命令里取出要写的备用模型，记下来；报告命令里有没有这一段。
func (sh *simHost) noteFallback(cmd string) bool {
	m := simFallbackRe.FindStringSubmatch(cmd)
	var text string
	var job struct {
		List []simModel
		Bots []struct {
			ID, Mode string
			List     []simModel
		}
	}
	if m == nil || json.Unmarshal([]byte(m[1]), &text) != nil || json.Unmarshal([]byte(text), &job) != nil {
		return false
	}
	now := sh.fallbackNow()
	old := now.home
	if job.List != nil {
		now.home = job.List
	}
	for _, b := range job.Bots {
		have, ok := now.bots[b.ID]
		switch {
		case b.Mode == "own":
			now.bots[b.ID] = b.List
		case b.Mode == "off":
			now.bots[b.ID] = []simModel{}
		case b.Mode == "follow" || !ok || b.Mode == "auto" && (len(have) == 0 || slices.Equal(have, old)):
			now.bots[b.ID] = now.home
		}
	}
	return true
}

func (f *simFallback) json() string {
	home, _ := json.Marshal(f.home)
	bots, _ := json.Marshal(f.bots)
	return `"fallback":` + string(home) + `,"bots":` + string(bots)
}

// simSwitch 是换了备用模型时，会话记录里多出来的那一行；没提到备用模型时是空的。
func simSwitch(ask string) []string {
	if !strings.Contains(ask, "备用模型") && !strings.Contains(strings.ToLower(ask), "backup model") {
		return nil
	}
	if strings.Contains(ask, "同名") {
		return []string{`{"type":"switch","model":"deepseek-flash","provider":"relay","from":"deepseek-flash","fromProvider":"deepseek","why":"429"}`}
	}
	return []string{`{"type":"switch","model":"deepseek-flash","provider":"deepseek","from":"gpt-6.2-sol","fromProvider":"openai-codex","why":"429"}`}
}

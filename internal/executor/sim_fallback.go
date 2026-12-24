package executor

import "strings"

// simSwitch 是换了备用模型时，会话记录里多出来的那一行；没提到备用模型时是空的。
func simSwitch(ask string) []string {
	if !strings.Contains(ask, "备用模型") && !strings.Contains(strings.ToLower(ask), "backup model") {
		return nil
	}
	return []string{`{"type":"switch","model":"deepseek-flash","provider":"deepseek","from":"gpt-6.2-sol","why":"429"}`}
}

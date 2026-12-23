package executor

import (
	"regexp"
	"strings"
	"time"
)

// 模拟 Hermes 容器里的智能体（gateway 的 bots.go）：新建、修改、删除只回一句话，对话按它的样子回答。
// 不记住建过哪些：重启开发服务以后，库里已有的智能体照样能聊。

var simBotChatRe = regexp.MustCompile(` hermes -p ([a-z0-9-]+) chat `)

// simBotCommand 处理新建、修改、删除智能体的命令；不是这类命令时返回 nil。
func simBotCommand(cmd string) []string {
	if !strings.Contains(cmd, "docker exec -u hermes ") || !strings.Contains(cmd, "/opt/data/profiles/") {
		return nil
	}
	for _, m := range [][2]string{{"hermes profile delete ", "hostower: 已删除"}, {"hermes profile create ", "hostower: 已建好"}, {"/SOUL.md", "hostower: 已保存"}} {
		if strings.Contains(cmd, m[0]) {
			return []string{m[1]}
		}
	}
	return nil
}

// simBotDelay：真的 Hermes 建一个智能体要十几秒，这里等几秒，好看到“正在建”。
const simBotDelay = 3 * time.Second

func simBotAnswer(zh bool) (note, think, answer string) {
	if zh {
		return "先看看最近大家在聊什么。", "按设定，要先给选题让用户挑，发布之前都要问过。先查一下最近的热门话题，再挑三个好写的。",
			"给你三个选题，挑一个我就接着写：\n\n1. **一周早餐不重样**：每天 10 分钟，附一张采购清单\n2. **小户型收纳**：三个花不到 50 元的改动\n3. **周末短途**：两小时车程以内、人少的地方\n\n我建议先写第 1 个，最近收藏涨得快。写好先给你看，你说可以了再发。"
	}
	return "Let me see what people are talking about.", "My brief says to offer topics first and always ask before publishing. I'll check what's trending, then pick three that are easy to write.",
		"Here are three topics. Pick one and I'll write it up:\n\n1. **A week of breakfasts**: ten minutes each, with a shopping list\n2. **Small-space storage**: three fixes for under $10\n3. **Weekend trips**: quiet places within two hours by car\n\nI'd start with the first; posts like it are being saved a lot lately. You'll see the draft before anything goes out."
}

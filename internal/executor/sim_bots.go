package executor

import (
	"regexp"
	"strings"
	"time"
)

// 模拟 Hermes 容器里的智能体（gateway 的 bots.go、crewmain.go）：新建、修改、删除、接成主 Agent 只回一句话，对话按它的样子回答。
// 名字里带 offline 的接不上，用来看“没接成”的样子。
// 不记住建过哪些：重启开发服务以后，库里已有的智能体照样能聊。

var simBotChatRe = regexp.MustCompile(` hermes -p ([a-z0-9-]+) chat `)

// simBotCommand 处理新建、修改、删除智能体和把它接成主 Agent 的命令；不是这类命令时返回 nil。
func simBotCommand(cmd string) (out []string, code int) {
	if !strings.Contains(cmd, "docker exec -u hermes ") || !strings.Contains(cmd, "/opt/data/profiles/") {
		return nil, 0
	}
	// 新建由清理过授权的 Python 克隆流程执行。和网关一样，按成功标记区分新建与修改。
	for _, m := range [][2]string{{"hermes profile delete ", "hostower: 已删除"}, {"echo 'hostower: 已建好'", "hostower: 已建好"}, {"/SOUL.md", "hostower: 已保存"}} {
		if strings.Contains(cmd, m[0]) {
			out = []string{m[1]}
			break
		}
	}
	if !strings.Contains(cmd, " mcp test hostower ") {
		return out, 0
	}
	if strings.Contains(cmd, "hermes -p offline-") {
		return append(out, "✗ Connection failed: timed out", "hostower: 它连不上 https://hostower.example.com/mcp：确认这台主机能打开面板的访问地址、证书是正式的"), 1
	}
	return append(out, "hostower: 已接上 Hostower"), 0
}

func isSimBotCommand(cmd string) bool {
	out, _ := simBotCommand(cmd)
	return out != nil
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

var simMateRe = regexp.MustCompile(`- 「([^」\n]+)」（编号 ([a-z0-9-]+)）`)

// simTeammate 看这句话里有没有提到名单上的队友：返回名字和编号，没提到是 nil。
func simTeammate(cmd, ask string) []string {
	for _, m := range simMateRe.FindAllStringSubmatch(cmd, -1) {
		if strings.Contains(ask, m[1]) {
			return m[1:]
		}
	}
	return nil
}

// simTeamCommand、simTeamReply、simTeamAnswer 是智能体找队友的一来一回，写法和真的 Hermes 一样（gateway 的 teamNote）。
func simTeamCommand(profile string, zh bool) string {
	text := "来自队友「小助手」：周末想带两个孩子去露营，两天一夜，开车去。帮忙列一份要带的东西，按类分好，别超过 15 样。"
	if !zh {
		text = "来自队友「Assistant」：A weekend camping trip with two kids, one night, by car. Please list what to bring, grouped, 15 items at most."
	}
	return "hermes -p " + profile + " chat --in ~ -c hostower-sim --create-if-missing -Q --query-file - <<'EOF'\n" + text + "\nEOF"
}

func simTeamReply(zh bool) string {
	a := "- 住：帐篷、防潮垫、睡袋 ×4\n- 吃：炉头、气罐、锅、保温箱\n- 孩子：换洗衣服、驱蚊水、头灯 ×2\n- 应急：药包、雨衣、充电宝"
	if !zh {
		a = "- Sleep: tent, mats, 4 sleeping bags\n- Food: stove, gas, pot, cooler\n- Kids: spare clothes, bug spray, 2 headlamps\n- Safety: first-aid kit, rain jackets, power bank"
	}
	return "↻ Resumed session local-1a2b3c \"hostower-sim\" (1 user message, 2 total messages)\n" + a + "\n\nsession_id: local-1a2b3c"
}

func simTeamAnswer(mate string, zh bool) string {
	if !zh {
		return "I asked " + mate + " and trimmed the list for you:\n\n- **Sleep**: tent, mats, 4 sleeping bags\n- **Food**: stove, gas, pot, cooler\n- **Kids**: spare clothes, bug spray, 2 headlamps\n- **Safety**: first-aid kit, rain jackets, power bank\n\nIt may rain on Saturday night, so keep the rain jackets on top."
	}
	return "问过" + mate + "了，给你整理成一份能直接照着装的清单：\n\n- **住**：帐篷、防潮垫、睡袋 ×4\n- **吃**：炉头、气罐、锅、保温箱\n- **孩子**：换洗衣服、驱蚊水、头灯 ×2\n- **应急**：药包、雨衣、充电宝\n\n周六晚上可能有雨，雨衣放在最上面好拿。"
}

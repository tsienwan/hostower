package gateway

import (
	"cmp"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/snippet"
)

// 智能体：在一个 Hermes 里分出来的几个“人”，各有自己的身份设定、记忆、会话和技能（Hermes 叫 profile）。
//   - 一个智能体就是一张带 Profile 的助手卡片（crew.go），只有所有者能在网页上当场验证后新建、修改、删除，每次写审计。
//     接进来的应用（会话令牌）也能新建、修改，照常判级、按档位审批，但不能删，见 linkbots.go。
//     叫什么、是什么性格、管哪些事、哪些事要先问，全由所有者自己写，这里不预设任何智能体。
//   - 新建、修改、删除都是普通的命令请求，照常走 Submit*、判级和审批；命令只在 Hermes 的容器里动它自己的目录。
//     删除会连记忆、会话和技能一起删，按高危（L2）批准。请求做完了卡片才算数（botSettle）。
//   - 只支持容器版的 Hermes：直接装在主机上的那种碰得到主机上的文件，每说一句话都是高危请求。
//   - 登录和 API Key 用的是它所在的 Hermes 的。Hermes 本身接 Hostower 用的 MCP 令牌不给它；
//     所有者选它当主 Agent 时，另外给它一个自己的（crewmain.go）。

const (
	botMaxPersona = 4000
	botPrefix     = "bot"
)

var (
	profileRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	// botFaceRe 是头像：形状.颜色。具体有哪些由页面定，这里只管写法。
	botFaceRe = regexp.MustCompile(`^[a-z]{1,12}\.[a-z]{1,12}$`)
	slugRe    = regexp.MustCompile(`[a-z0-9]+`)
)

// botCard 是卡片上只有智能体才有的几项。
type botCard struct {
	Face string `json:"face,omitempty"`
	// Persona 是所有者写的设定：性格、分工、资料来源、哪些事先问。写进它自己的 SOUL.md。
	Persona string `json:"persona,omitempty"`
	// 单独给它选的模型和思考强度；空表示和 Hermes 一样。
	agentTune
	// Fallback 是在面板上给它选的备用模型（fallback.go）；空表示没选过，跟着 Hermes。
	Fallback *botFallback `json:"fallback,omitempty"`
	// Wrote 是面板上一次把备用模型写进 Hermes 的时间：在这之前读的清单里，它的那一份是旧的。
	Wrote time.Time `json:"wrote,omitzero"`
	// Ready 表示已经在 Hermes 里建好，可以聊天、可以派任务。
	Ready bool    `json:"ready,omitempty"`
	Job   *botJob `json:"job,omitempty"`
}

// botJob 是正在进行的、或者没做成的一次新建、修改、删除。
type botJob struct {
	Op      string `json:"op"` // create、update、delete
	Request string `json:"request"`
	// 新建时明确选过受管实例，重试不能省略实例退回旧的聊天对象。
	Targeted bool `json:"targeted,omitempty"`
	// State：pending 等批准、running 正在做、denied 没有批准、failed 没做成。
	State string `json:"state,omitempty"`
	Error string `json:"error,omitempty"`
	// Backup 表示卡片上的备用模型还没写进 Hermes：在写，或者没写成。没写成的，下次保存时接着写。
	Backup bool `json:"backup,omitempty"`
	// Want 是接进来的应用要改成的样子：做了才写到卡片上，没批准的卡片上一直是原来的（这一项留着，表示没动过）。
	// 网页上的修改没有这一项：所有者当场验证过，提交时就写在卡片上。
	Want *botWant `json:"want,omitempty"`
	// Was 是提交删除之前的那一次：没批准删，就回到那时的样子。
	Was *botJob `json:"was,omitempty"`
}

// botWant 是智能体能改的那几项。
type botWant struct {
	Name    string `json:"name"`
	Duty    string `json:"duty,omitempty"`
	Persona string `json:"persona,omitempty"`
	Face    string `json:"face"`
	agentTune
	Fallback *botFallback `json:"fallback,omitempty"`
	By       string       `json:"by"`
	// Backup 表示这次也写备用模型。
	Backup bool `json:"backup,omitempty"`
	// Behind 表示提交这一次之前，卡片上的就还没写进 Hermes（behind）。
	Behind bool `json:"behind,omitempty"`
}

// behind 看卡片上的内容是不是还没写进 Hermes：上次做到一半，或者网页上改的没有批准。这时原样再存一次也要做。
func (c *agentCard) behind() bool { return c.Job.behind() }

func (j *botJob) behind() bool {
	if j == nil {
		return false
	}
	if j.Op == "delete" { // 没删掉的，看删之前那一次
		return j.Was.behind()
	}
	return j.Op == "update" && (j.Want == nil || j.Want.Behind)
}

// put 把要改成的样子写到卡片上；没有时不动。时间也换新，开着编辑页的浏览器才会跟着换成新的。
func (w *botWant) put(c *agentCard) {
	if w == nil {
		return
	}
	c.Name, c.Duty, c.Persona, c.Face, c.agentTune, c.Fallback = w.Name, w.Duty, w.Persona, w.Face, w.agentTune, w.Fallback
	c.By, c.At = w.By, time.Now().UTC()
}

func (j *botJob) open() bool { return j != nil && j.State != "denied" && j.State != "failed" }

// peer 是和这张卡片上的助手说话时用的。
func (c *agentCard) peer() chatPeer {
	p := chatPeer{Host: c.Host, Kind: c.Kind, Container: c.Container, Profile: c.Profile}
	if c.Profile != "" {
		p.Name, p.Face, p.own = c.Name, c.Face, c.agentTune
	} else if p.Container == "" {
		p.Dir = c.Dir
	}
	return p
}

// home 是智能体所在的那个 Hermes：能用的模型、备用模型的清单都是它那一份。
func (c *agentCard) home() chatPeer {
	return chatPeer{Host: c.Host, Kind: c.Kind, Container: c.Container}
}

// botSettle 按请求的结果更新卡片。body 是刚读出来的原文：写回时原文没变才写，免得盖掉别处刚存的。
// 返回真表示智能体已经删完，卡片也没有了。
func (s *Server) botSettle(c *agentCard, body string) (gone bool) {
	j := c.Job
	if !j.open() {
		return false
	}
	req, err := s.chatRequest(j.Request)
	if err == nil && (req.State == kernel.StatePending || req.State == kernel.StateRunning) {
		j.State = string(req.State)
		return false
	}
	ok, state, why := jobResult(req, err)
	switch {
	case ok, j.Op == "create" && err == nil && botMade(req): // 建好了、没接上 Hostower 的也算建好
		if j.Op == "delete" {
			s.DB.Exec(`DELETE FROM agent_cards WHERE host = ? AND kind = ? AND profile = ? AND body = ?`, c.Host, c.Kind, c.Profile, body)
			return true
		}
		if j.Backup || j.Want != nil && j.Want.Backup {
			c.Wrote = time.Now().UTC()
			if t := req.Targets[0].EndedAt; t != nil {
				c.Wrote = t.UTC()
			}
		}
		j.Want.put(c)
		c.Ready, c.Job = true, nil
	case state == "denied": // 拒绝、过期、没开始就取消了：什么都没动过
		switch {
		case j.Op != "delete":
			j.State = "denied"
		case c.Ready || j.Was != nil: // 上次没写成的修改、没建成的原因都还在，下次保存时接着做
			c.Job = j.Was
		default: // 要删的是一个没建成的：还是没建成
			c.Job = &botJob{Op: "create", Request: j.Request, State: "failed"}
		}
	default: // 可能做到一半：卡片上写要改成的样子，再存一次就接着做完
		if w := j.Want; w != nil && err == nil {
			w.put(c)
			j.Backup, j.Want = j.Backup || w.Backup, nil
		} else if w != nil { // 请求找不到了，说不准批准过没有：不能写到卡片上；再存一次就把卡片上的写回去（没在面板上选过备用模型的，卡片上没有可写的）
			w.Behind = true
			j.Backup = j.Backup || w.Backup && c.Fallback != nil
		}
		j.State, j.Error = state, why
	}
	if b, err := json.Marshal(c); err == nil {
		s.DB.Exec(`UPDATE agent_cards SET body = ? WHERE host = ? AND kind = ? AND profile = ? AND body = ?`, string(b), c.Host, c.Kind, c.Profile, body)
	}
	return false
}

// botMadeLine 是新建成功时命令打印的那一行。新建时一起设成主 Agent 的，后面还有接 Hostower 的一段。
const botMadeLine = "hostower: 已建好"

func botMade(req *kernel.Request) bool {
	return len(req.Targets) > 0 && slices.Contains(strings.Split(strings.ReplaceAll(req.Targets[0].Output, "\r", ""), "\n"), botMadeLine)
}

// botWhy 从命令的输出里取没做成的原因：命令自己写的那一句，前面 Hermes 说了什么就把它的最后一行接在后面。
// 那一句已经写明怎么办的（带冒号）就不接了：Hermes 的原话在这次请求的输出里。
func botWhy(out string) string {
	lines := strings.FieldsFunc(out, func(r rune) bool { return r == '\n' || r == '\r' })
	for i := len(lines) - 1; i >= 0; i-- {
		if why, ok := strings.CutPrefix(lines[i], "hostower: "); ok {
			if i > 0 && !strings.Contains(why, "：") {
				if said := strings.TrimSpace(strings.TrimPrefix(lines[i-1], "hostower: ")); said != "" {
					why += "：" + clipBytes(said, 300)
				}
			}
			return why
		}
	}
	return lastLines(out, 3)
}

// newProfile 给智能体起一个 Hermes 里用的编号：名字里有英文就带上，后面加一段随机的，不会和已有的重名。
func newProfile(name string) string {
	slug := strings.Join(slugRe.FindAllString(strings.ToLower(name), -1), "-")
	if len(slug) > 24 {
		slug = strings.Trim(slug[:24], "-")
	}
	if len(slug) < 2 {
		slug = botPrefix
	}
	b := make([]byte, 3)
	rand.Read(b)
	return slug + "-" + hex.EncodeToString(b)
}

// ---------- 命令 ----------

// 在容器里运行的几段脚本，$1 是智能体的编号；它的目录是 /opt/data/profiles/<编号>。
const (
	// botSoul 写设定。先看目录在不在：不在就是没建成，或者在别处删掉了。
	botSoul = `umask 077; d="/opt/data/profiles/$1"; [ -d "$d" ] || { echo "hostower: Hermes 里没有这个智能体，可能在别处删掉了"; exit 4; }; printf "%s\n" "$2" > "$d/SOUL.md"`
	// botEnv 把 Hermes 自己的 API Key 带给它的各个智能体（同名的换掉，它们自己另加的不动），再写上接口密钥：
	// 智能体的接口认的是它自己 .env 里的这一项，写成和 Hermes 一样，接着 Hermes 的应用就能直接和它说话。
	// Hermes 用的是它 .env 里的那个，没写才用容器的环境变量。
	botEnv = `umask 077; s=/opt/data/.env; [ -r "$s" ] || s=/dev/null; l=$(grep "^API_SERVER_KEY=." "$s" | tail -n 1); [ -n "$l" ] || [ -z "$API_SERVER_KEY" ] || l="API_SERVER_KEY='$API_SERVER_KEY'"; for p in "$@"; do e="/opt/data/profiles/$p/.env"; [ -d "${e%/*}" ] || continue; touch "$e"; ` +
		`{ awk 'FILENAME == ARGV[1] { if (/^[A-Z0-9_]+_(API_KEY|BASE_URL)=/) { n = substr($0, 1, index($0, "=") - 1); k[n] = 1; s = s $0 "\n" } next } ` +
		`{ n = substr($0, 1, index($0, "=") - 1) } !(n in k) && n != "API_SERVER_KEY"; END { printf "%s", s }' "$s" "$e"; ` +
		`[ -z "$l" ] || printf "%s\n" "$l"; } > "$e.hostower" && mv -f "$e.hostower" "$e" || exit 1; done`
	// Hermes 续聊会复用会话里的旧设定。只通知这一个智能体在下轮重读，保留历史和会话编号。
	// 旧版没有这个子命令，仍允许保存。新版刷新失败时不能报成功，重新保存也要能补做。
	botRefresh = `help=$(hermes -p "$1" sessions --help 2>/dev/null) || exit 1; ` +
		`case "$help" in *refresh-prompts*) hermes -p "$1" sessions refresh-prompts --json >/dev/null 2>&1 || exit 1;; esac`
	// botClean 去掉从 Hermes 那里带过来的 Hostower 令牌。
	botClean = `umask 077; e="/opt/data/profiles/$1/.env"; [ ! -e "$e" ] || { grep -v "^` + apps.MCPEnv + `=" "$e" > "$e.hostower"; mv -f "$e.hostower" "$e"; }`
	// botModel 按 Hermes 现在的模型设置写一份给智能体，$2、$3 是单独给它选的供应商和模型，$4 是思考强度。
	// 换了供应商就不带原来那一家的接口地址。
	botModel = `m=$(hermes config get model --json | python3 -c '` +
		"import json, sys\nm = json.load(sys.stdin)\nm = m if isinstance(m, dict) else {\"default\": m}\np, d = sys.argv[1:3]\nif d:\n    if p and p != m.get(\"provider\"):\n        m = {\"provider\": p}\n    m[\"default\"] = d\nprint(json.dumps(m))" +
		`' "$2" "$3") && hermes -p "$1" config set --force model "$m" >/dev/null || exit 1; ` +
		`e="$4"; [ -n "$e" ] || e=$(hermes config get agent.reasoning_effort 2>/dev/null); [ -z "$e" ] || hermes -p "$1" config set agent.reasoning_effort "$e" >/dev/null 2>&1`
)

var errBotID = errors.New("智能体的编号不对")

// botExec 是在它所在的 Hermes 容器里运行一条命令的开头。
func botExec(c *agentCard) string {
	return "docker exec -u " + agentContainerUser[c.Kind] + " " + c.Container + " "
}

// botScript 渲染在容器里运行的一段脚本，$1 是它的编号，后面是 args。
func botScript(c *agentCard, script string, args ...string) string {
	out := botExec(c) + "sh -c " + snippet.Quote(script) + " sh " + c.Profile
	for _, a := range args {
		out += " " + snippet.Quote(a)
	}
	return out + " </dev/null"
}

// botScriptIn 和 botScript 一样，但把命令的标准输入交给脚本。
func botScriptIn(c *agentCard, script string) string {
	return "docker exec -i -u " + agentContainerUser[c.Kind] + " " + c.Container + " sh -c " + snippet.Quote(script) + " sh " + c.Profile
}

//go:embed aleph_clone.py
var alephClone string

// botCommand 渲染新建、修改、删除一个智能体的命令。都可以重复执行：上次做到一半的，再来一次就接着做完。
// backup 表示修改时也写卡片上的备用模型，不写就留着 Hermes 里现在的；新建总是写。
func botCommand(op string, c *agentCard, backup bool) (string, error) {
	if c.Kind != "hermes" || !profileRe.MatchString(c.Profile) || !apps.InstanceRe.MatchString(c.Container) {
		return "", errBotID
	}
	if _, err := c.flags(agentSpecs["hermes"]); err != nil {
		return "", err
	}
	exec := botExec(c)
	sh := func(script string, args ...string) string { return botScript(c, script, args...) }
	fail := func(what string) string { return " || { echo 'hostower: " + what + "'; exit 1; }; " }
	check := containerUp(c.Container)
	// 克隆源和配置写入共用一把锁，避免在复制默认助手时并发接入或换钥。
	check += `exec 9>>"$HOME/.hostower/apps/` + c.Container + `/aleph.lock"; flock -n 9 || { echo 'hostower: 上一个操作还没做完，等它做完再试'; exit 1; }; `
	p := c.Profile
	if op == "delete" {
		return check + "if " + exec + "test ! -d /opt/data/profiles/" + p + "; then echo 'hostower: Hermes 里已经没有这个智能体'; exit 0; fi; " +
			exec + "test ! -e /opt/data/profiles/" + p + "/.hostower-aleph.json -a ! -e /opt/data/profiles/" + p + "/.hostower-aleph-pending.json" + fail("请先断开这位助手的 Aleph 资源连接") +
			exec + "hermes profile delete " + p + " --yes </dev/null" + fail("没有删掉") + "echo 'hostower: 已删除'", nil
	}
	soul := sh(botSoul, c.soul()) + " || exit 1; "
	env := sh(botEnv) + fail("改不了智能体的 .env")
	model := sh(botModel, c.Provider, c.Model, c.Effort) + fail("写入模型设置失败")
	fallback := fallbackCommand(c.Container, c.fallbackJob(op, backup)) + fail("写入备用模型失败")
	if op == "update" {
		refresh := sh(botRefresh) + fail("设定已写入，但未能刷新已有会话，请重新保存")
		return check + soul + env + model + fallback + refresh + "echo 'hostower: 已保存'", nil
	}
	desc := c.Duty
	if desc == "" {
		desc = c.Name
	}
	cmd := check + "if " + exec + "test ! -d /opt/data/profiles/" + p + "; then " +
		exec + "python3 -I -c " + snippet.Quote(alephClone) + " " + p + " " + snippet.Quote(desc) + " </dev/null" + fail("Hermes 没有建成智能体") +
		"fi; " +
		sh(botClean) + fail("改不了智能体的 .env") +
		exec + "hermes -p " + p + " config unset mcp_servers." + apps.MCPServerName + " >/dev/null 2>&1 </dev/null; " +
		soul + env
	if c.Model != "" || c.Effort != "" {
		cmd += model
	}
	return cmd + fallback + "echo '" + botMadeLine + "'", nil
}

// soul 是写进 SOUL.md 的内容：它是谁、做什么，再加上所有者写的设定。
func (c *agentCard) soul() string {
	out := "你叫「" + c.Name + "」。"
	if c.Duty != "" {
		out += "你负责：" + c.Duty
	}
	if c.Persona != "" {
		out += "\n\n" + c.Persona
	}
	return out
}

// botSync 是改了 Hermes 的设置以后，接着让它的智能体也跟上的命令：换了 API Key、接口密钥都要带过去，没单独选模型的也换成新模型。
// 这个 Hermes 里没有智能体时是空的。
func (s *Server) botSync(host, container string, model bool) string {
	cards, err := s.crewCards()
	if err != nil {
		return ""
	}
	var all, follow string
	for _, c := range cards {
		if c.Host != host || c.Container != container || c.Profile == "" || !c.Ready {
			continue
		}
		all += " " + c.Profile
		if c.Model == "" {
			follow += " " + c.Profile
		}
	}
	if all == "" {
		return ""
	}
	exec := "docker exec -u " + agentContainerUser["hermes"] + " " + container + " "
	cmd := "\nc=$?; [ $c -eq 0 ] || exit $c; " + exec + "sh -c " + snippet.Quote(botEnv) + " sh" + all + " </dev/null"
	if model && follow != "" {
		cmd += " && " + exec + "sh -c " + snippet.Quote(`m=$(hermes config get model --json) || exit 1; for p in "$@"; do [ ! -d "/opt/data/profiles/$p" ] || hermes -p "$p" config set --force model "$m" >/dev/null || exit 1; done`) + " sh" + follow + " </dev/null"
	}
	return cmd + " || { echo 'hostower: 设置已经生效，但没能带给它的智能体：到“助手”里打开智能体再存一次'; exit 1; }"
}

// ---------- 队友 ----------

// 同一个 Hermes 里的智能体能自己找彼此帮忙：每次对话都告诉它有哪些队友、各管什么、怎么找，要不要找由它自己决定。
//   - 找的办法是 Hermes 自己的命令行：往队友那里发一句，等它答完。队友用它自己的设定、记忆和技能回答，
//     这一来一回记在队友自己的会话记录里。
//   - 话只在这个 Hermes 的容器里走，碰不到主机，也不经过 Hostower 的令牌。别的主机、别的 Hermes 里的助手要由主 Agent 派任务。
//   - 队友收到的话里没有这份名单，所以它不会再去找别人，不会互相问个没完。
//   - 每个话题里每一对队友各用一条会话：前面问过什么记得住，不同话题不混，也不会两个人同时用一条而打架。

const (
	maxTeam = 12
	// teamHead 是队友那一段的第一句。
	teamHead = "你有这些队友，各有自己的专长和记忆：\n"
)

// teamThread 是 thread 这个话题里 p 找队友时用的会话名。
func teamThread(thread string, p chatPeer) string {
	return "hostower-" + thread + "-" + cmp.Or(p.Profile, p.Kind)
}

// teamNote 是放在提示最前面的那一段。只有容器版 Hermes 和它里面的智能体有；没有队友就是空的。
// me 是它自己叫什么（带「」），here 是已经在这个群聊里的，不用另外去找。
func (s *Server) teamNote(p chatPeer, me, thread string, here []chatPeer) string {
	if p.Kind != "hermes" || p.Container == "" {
		return ""
	}
	cards, err := s.crewCards()
	if err != nil {
		return ""
	}
	list, n := "", 0
	// 主 Agent 不在别人的名单里：它带着派任务的工具，别人能回头找它，就等于也有了那些工具，还会绕圈子。
	for _, c := range s.notMain(cards) {
		if c.Host != p.Host || c.Container != p.Container || c.Profile == "" || !c.Ready || n == maxTeam ||
			slices.ContainsFunc(append(here, p), func(x chatPeer) bool { return x.key() == peerKey(c.Host, c.Kind, c.Profile) }) {
			continue
		}
		n++
		list += "- 「" + c.Name + "」（编号 " + c.Profile + "）"
		if c.Duty != "" {
			list += "：" + clipText(strings.Join(strings.Fields(c.Duty), " "), 80)
		}
		list += "\n"
	}
	if list == "" {
		return ""
	}
	return teamHead + list +
		"需要谁的专长，或者我让你去问谁、交给谁时，自己在终端里运行下面这一段（换掉编号和内容，超时设成 600 秒），等它答完再接着做：\n" +
		"hermes -p 编号 chat --in ~ -c " + teamThread(thread, p) + " --create-if-missing -Q --query-file - <<'EOF'\n" +
		"来自队友" + me + "：要它做什么，带上它需要知道的背景\nEOF\n" +
		"它看不到我们的对话。自己能答好的就不要问；用了谁的结果，在回答里说一声。\n\n"
}

// withTeam 把队友那一段放到提示前面，再标出从哪里开始是我说的话。
func withTeam(team, prompt string) string {
	if team != "" && !strings.Contains(prompt, "我现在说：\n") {
		team += "我现在说：\n"
	}
	return team + prompt
}

// ---------- 接口 ----------

type botBody struct {
	Host      string `json:"host"`
	Container string `json:"container"`
	Name      string `json:"name"`
	Duty      string `json:"duty"`
	Persona   string `json:"persona"`
	Face      string `json:"face"`
	// Main 表示建好以后当主 Agent，和新建放在同一个请求里。只在新建、接着建时有用。
	Main bool `json:"main"`
	agentTune
	// Fallback 不带表示不改备用模型：Hermes 里现在是什么就留着什么，用命令改过的也一样。
	Fallback *botFallback `json:"fallback"`
}

// visibleText 去掉控制字符和看不见的字符（零宽、方向控制、标签字符）：它们能让批准的人看到的和真写进去的不一样，
// 也能让两个名字看上去一样。各种换行都写成 \n；拼表情和有些文字要用的连接符留着。
func visibleText(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n', r == '\t', r == '\u200c', r == '\u200d':
			return r
		case strings.ContainsRune("\r\v\f\u0085\u2028\u2029", r):
			return '\n'
		case unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point):
			return -1
		}
		return r
	}, strings.ReplaceAll(s, "\r\n", "\n"))
}

// apply 核对填的内容，写到卡片上。
func (in *botBody) apply(c *agentCard) error {
	in.Name, in.Duty, in.Persona = strings.TrimSpace(visibleText(in.Name)), strings.Join(strings.Fields(visibleText(in.Duty)), " "), strings.TrimSpace(visibleText(in.Persona))
	switch {
	case in.Name == "" || !validCardText(in.Name, crewMaxName) || strings.ContainsAny(in.Name, "\n\t"):
		return errors.New("名字不能为空，最长 " + strconv.Itoa(crewMaxName) + " 个字")
	case !validCardText(in.Duty, crewMaxDuty):
		return errors.New("介绍最长 " + strconv.Itoa(crewMaxDuty) + " 个字")
	case !validCardText(in.Persona, botMaxPersona):
		return errors.New("设定最长 " + strconv.Itoa(botMaxPersona) + " 个字")
	case !botFaceRe.MatchString(in.Face):
		return errors.New("头像不对")
	}
	if in.Model == "" {
		in.Provider = ""
	}
	if _, err := in.flags(agentSpecs["hermes"]); err != nil {
		return err
	}
	c.Name, c.Duty, c.Persona, c.Face, c.agentTune = in.Name, in.Duty, in.Persona, in.Face, in.agentTune
	return nil
}

// botFallback 核对页面上选的备用模型，写到卡片上；没带的不改。要在 apply 之后调用：默认模型是哪个看卡片。
func (s *Server) botFallback(ctx context.Context, f *botFallback, c *agentCard) error {
	if f == nil {
		return nil
	}
	switch {
	case f.Mode == "follow" || f.Mode == "off":
		f.List = nil
	case f.Mode != "own":
		return errors.New("备用模型的选项不对")
	case len(f.List) == 0:
		return errors.New("还没选备用模型：选一个，或者改成跟着 Hermes、不用备用")
	}
	caps := s.capsLoad(ctx, c.home()).caps
	main := modelRef{c.Provider, c.Model}
	var now []modelRef
	if caps != nil {
		if main.Model == "" {
			main = modelRef{caps.Provider, caps.Model}
		}
		now = slices.Concat(caps.Fallback.refs(), caps.Bots[c.Profile].refs())
	}
	if c.Fallback != nil {
		now = append(now, c.Fallback.List...)
	}
	if err := checkFallback(f.List, now, main, caps); err != nil {
		return err
	}
	c.Fallback = f
	return nil
}

// detail 是写进审计的内容：设定可能很长，只记开头。
func (c *agentCard) detail() map[string]any {
	return map[string]any{"host": c.Host, "container": c.Container, "profile": c.Profile, "name": c.Name, "duty": c.Duty,
		"persona": clipText(c.Persona, 300), "model": c.Model, "effort": c.Effort}
}

// botVerb 是请求和审计里的说法，botLine 是审计里的一整句。
var botVerb = map[string]string{"create": "新建智能体 ", "update": "修改智能体 ", "delete": "删除智能体 "}

func (c *agentCard) botLine(op string) string {
	return botVerb[op] + c.Name + "（" + c.Host + " 上的 " + c.Container + "）"
}

var errBotSave = errors.New("保存智能体失败")

// botSend 提交一次新建、修改或删除，把请求记到卡片上。by 是写在卡片上的人，note 接在请求说明后面。审计由调用方在这之前写好。
// job 写明是哪一种、写不写备用模型；带着 Want 的（接进来的应用改的）卡片先留着原来的内容，请求说明里也写原来的名字。
func (s *Server) botSend(ctx context.Context, a kernel.Actor, by, cmd, note string, input *kernel.Input, c *agentCard, job botJob) ([]*kernel.Request, error) {
	reqs, err := s.submitPlanned(ctx, a, []plannedTarget{{host: c.Host, command: cmd, input: input}}, kernel.Strategy{}, func(int) string {
		if input != nil {
			return botVerb[job.Op] + c.Name + "，当主 Agent" + note
		}
		return botVerb[job.Op] + c.Name + note
	}, "agent-bot:"+job.Op)
	if err != nil {
		return nil, err
	}
	if job.Want == nil {
		c.V, c.By, c.At = 1, by, time.Now().UTC()
	}
	job.Request, job.State = reqs[0].ID, string(kernel.StatePending)
	c.Job = &job
	if err := s.cardSave(*c); err != nil {
		s.Log.Error("保存智能体失败", "err", err)
		return nil, errBotSave
	}
	s.botChanged()
	return reqs, nil
}

// botRender 是真要提交的命令，backup 见 botCommand。修改时，以前当过主 Agent 的令牌早就吊销了，顺手把留在它那里的清掉；现在的主 Agent 不动它的令牌。
func (s *Server) botRender(op string, c *agentCard, backup bool) (string, error) {
	cmd, err := botCommand(op, c, backup)
	if err == nil && op == "update" && !s.keepsLink(c) {
		cmd = strings.Replace(cmd, "echo 'hostower: 已保存'", "if "+botScript(c, botLinked)+"; then "+botUnlink(c)+"fi; echo 'hostower: 已保存'", 1)
	}
	return cmd, err
}

// botSubmit 是网页上的新建、修改或删除：写审计、提交、把结果告诉页面。main 表示建好以后当主 Agent；
// note 说备用模型写成什么（fallbackNote），接在请求说明和审计后面；空的就是这次不改它。调用方拿着 crewMu。
func (s *Server) botSubmit(w http.ResponseWriter, r *http.Request, op string, c *agentCard, main bool, note string) {
	cmd, err := s.botRender(op, c, note != "")
	link := ""
	if err == nil && main {
		link, err = botLinkCommand(c, s.PublicURL+"/mcp", false)
	}
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if main {
		if why := s.crewMaking(r.Context()); why != "" {
			writeErr(w, 409, why)
			return
		}
	}
	detail := c.detail()
	if note != "" {
		detail["fallback"] = c.Fallback.text()
	}
	if !s.mustAudit(w, r, "agents.bot", c.botLine(op)+note, detail) {
		return
	}
	var next *crewNext
	var input *kernel.Input
	if main {
		if next, input, err = s.crewStart(r, c); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		cmd += "; " + link
	}
	job := botJob{Op: op, Backup: op == "create" || note != ""}
	if op == "delete" { // 卡片上的内容没动：原来还没写进去的，删不成时还是没写进去
		job.Was, job.Backup = c.Job, c.Job != nil && c.Job.Backup
	}
	reqs, err := s.botSend(r.Context(), actor(sessionOf(r)), sessionOf(r).User.Name, cmd, note, input, c, job)
	if main {
		s.crewSent(r, next, reqs, err)
	} else if n := s.crewNextNow(); op == "create" && n.isBot(c.Host, c.Profile) && !n.open() { // 上次想让它当主 Agent、没建成；这次没选
		s.crewNextClear()
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"bot": c, "requests": reqs})
}

func (s *Server) botChanged() {
	s.Kernel.Publish(kernel.Event{Type: "system", Data: map[string]any{"crew": true}})
}

// botCreate 新建一个智能体。
func (s *Server) botCreate(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) || !s.requireVerified(w, r) {
		return
	}
	var in botBody
	if !readJSON(w, r, &in) {
		return
	}
	if _, ok := s.Kernel.Inventory().Host(in.Host); !ok {
		writeErr(w, 400, "主机 "+in.Host+" 不存在")
		return
	}
	if !apps.InstanceRe.MatchString(in.Container) {
		writeErr(w, 400, "容器实例名不对")
		return
	}
	c := agentCard{Host: in.Host, Kind: "hermes", Role: "general", Container: in.Container}
	err := in.apply(&c)
	if err == nil {
		err = s.botFallback(r.Context(), in.Fallback, &c)
	}
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if s.cardsFull() {
		writeErr(w, 400, "助手卡片最多 "+strconv.Itoa(crewMaxCards)+" 张")
		return
	}
	c.Profile = newProfile(c.Name)
	s.crewMu.Lock()
	defer s.crewMu.Unlock()
	s.botSubmit(w, r, "create", &c, in.Main, c.fallbackNote())
}

// botOf 取地址里说的那个智能体；没有时已经写好回应，返回 nil。调用方拿着 crewMu。
func (s *Server) botOf(w http.ResponseWriter, r *http.Request) *agentCard {
	c, err := s.crewCard(r.PathValue("host"), "hermes", r.PathValue("profile"))
	switch {
	case err != nil:
		writeErr(w, 500, "读取助手卡片失败")
	case c == nil || c.Profile == "":
		writeErr(w, 404, "没有这个智能体")
	case c.Job.open():
		writeErr(w, 409, "上一次的改动还没做完，等它结束再改")
	default:
		// 刚好接完的先换过去，免得把它的令牌当成没用的清掉。
		s.crewSettleNow(r.Context())
		if n := s.crewNextNow(); n.open() && n.isBot(c.Host, c.Profile) {
			writeErr(w, 409, "正在把它接成主 Agent，等它结束再改")
			return nil
		}
		return c
	}
	return nil
}

// botUpdate 修改一个智能体；还没建成的就按新的内容重建。只换头像时不用动 Hermes。
func (s *Server) botUpdate(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) || !s.requireVerified(w, r) {
		return
	}
	var in botBody
	if !readJSON(w, r, &in) {
		return
	}
	s.crewMu.Lock()
	defer s.crewMu.Unlock()
	c := s.botOf(w, r)
	if c == nil {
		return
	}
	prev := *c
	err := in.apply(c)
	if err == nil {
		err = s.botFallback(r.Context(), in.Fallback, c)
	}
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if !c.Ready {
		s.botSubmit(w, r, "create", c, in.Main, c.fallbackNote())
		return
	}
	if c.Face != prev.Face && c.Name == prev.Name && c.Duty == prev.Duty && c.Persona == prev.Persona && c.agentTune == prev.agentTune &&
		in.Fallback == nil && c.Job == nil {
		if !s.mustAudit(w, r, "agents.bot", "换智能体 "+c.Name+" 的头像", map[string]any{"host": c.Host, "profile": c.Profile, "face": c.Face}) {
			return
		}
		if err := s.cardSave(*c); err != nil {
			writeErr(w, 500, "保存智能体失败")
			return
		}
		s.botChanged()
		writeJSON(w, 200, map[string]any{"bot": c, "requests": []any{}})
		return
	}
	note := ""
	if in.Fallback != nil || c.Job != nil && c.Job.Backup { // 这次改了，或者上次要写的没写成
		note = c.fallbackNote()
	}
	s.botSubmit(w, r, "update", c, false, note)
}

// botMemory 读一个智能体自己记下的东西：Hermes 分两份存，一份是它做事记住的，一份是关于你的。
// 只读显示，照常走读文件的接口，每读一次写一条审计；还没记过的那份没有文件，就不列。
func (s *Server) botMemory(w http.ResponseWriter, r *http.Request) {
	c, err := s.crewCard(r.PathValue("host"), "hermes", r.PathValue("profile"))
	if err != nil || c == nil || c.Profile == "" || !c.Ready {
		writeErr(w, 404, "没有这个智能体")
		return
	}
	type note struct {
		Name string `json:"name"`
		Text string `json:"text"`
	}
	out := []note{}
	for _, f := range []string{"MEMORY.md", "USER.md"} {
		data, err := s.Kernel.PreviewContainerFile(r.Context(), actor(sessionOf(r)), c.Host, c.Container, "/opt/data/profiles/"+c.Profile+"/memories/"+f)
		if errors.Is(err, executor.ErrNotExist) {
			continue
		}
		if err != nil {
			fail(w, err)
			return
		}
		if text := strings.TrimSpace(string(data)); text != "" {
			out = append(out, note{f, text})
		}
	}
	writeJSON(w, 200, map[string]any{"notes": out})
}

// botDelete 删除一个智能体，连同它的记忆、会话和技能。keep=1 只从面板的列表里移走，不动 Hermes：
// 容器已经卸载、主机已经没有了时用。从没建成过的也直接移走。
func (s *Server) botDelete(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) || !s.requireVerified(w, r) {
		return
	}
	s.crewMu.Lock()
	defer s.crewMu.Unlock()
	c := s.botOf(w, r)
	if c == nil {
		return
	}
	if s.crewMainNow().is(c.Host, c.Kind, c.Profile, c.Container) {
		writeErr(w, 409, c.Name+" 是主 Agent，先换成别的再删")
		return
	}
	never := !c.Ready && c.Job != nil && c.Job.State == "denied"
	if r.URL.Query().Get("keep") != "1" && !never {
		s.botSubmit(w, r, "delete", c, false, "")
		return
	}
	if !s.mustAudit(w, r, "agents.bot", "从列表里移走智能体 "+c.Name+"（"+c.Host+"，没有动 Hermes）", c.detail()) {
		return
	}
	if err := s.cardDelete(c.Host, c.Kind, c.Profile); err != nil {
		writeErr(w, 500, "移走智能体失败")
		return
	}
	if s.crewNextNow().isBot(c.Host, c.Profile) { // 上次没接成主 Agent 留下的说明
		s.crewNextClear()
	}
	s.botChanged()
	writeJSON(w, 200, map[string]any{"bot": nil, "requests": []any{}})
}

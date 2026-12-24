package gateway

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/snippet"
)

// Agent 任务：在主机上非交互地运行一次 AI 编程助手（Claude Code、Codex、Antigravity CLI、OpenClaw、Hermes Agent）。
// 这里渲染命令；网页上以会话的样子发出去（agentchat.go），主 Agent 用 MCP 工具派发（crew.go），都是普通的命令请求。
// 助手按自己的权限设置做事：默认只读；勾选“允许改文件”时也只放开工作目录里的修改，
// 跳过权限确认或沙箱的开关这里不提供（判级规则把它们判成高危）。
// OpenClaw 没有自己的权限确认，靠一份只对这次运行生效的覆盖配置来限制：命令执行整组禁掉，文件工具限制在工作目录里，
// 默认连写文件的工具也禁掉。Hermes Agent 没有只读模式（文件工具读写不分，也限制不到工作目录里），
// 这里只给它文件和联网查询的工具、不给终端；判级规则照实把它判成高危，要在网页上按 L2 批准。

// agentSpec 是一种助手的非交互调用方式。
type agentSpec struct {
	title string
	// run 渲染在工作目录里执行任务的命令；write 表示允许改工作目录里的文件；tune 是 agentTune.flags 渲染好的参数。
	run func(prompt string, write bool, tune string) string
	// model、effort 是这种助手指定模型和思考强度的参数，只对这一次运行生效，不改它自己的设置。
	model, effort string
	// provider 是指定模型属于哪个供应商的参数；没有的不用分。
	provider string
	// efforts 是它认的思考强度：面板上的档位 → 它自己的叫法。
	efforts map[string]string
}

// agentTune 是这一次运行用哪个模型、想多深。空表示跟随助手自己的设置。
type agentTune struct {
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
	// Provider 是模型属于哪个供应商：同时登录了几家的 Hermes 要分清，别的助手不用。
	Provider string `json:"provider,omitempty"`
}

// effortLevels 是面板上的思考强度，从浅到深。各种助手的档位名差不多，对应关系写在 agentSpec.efforts 里；
// 具体到一个模型认哪几档见 agentcaps.go。Codex、Hermes 的 persistent（一直干下去，直到任务做完）不是一问一答用的，不列。
var effortLevels = []string{"none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra"}

// efforts 列出一种助手认的档位：low 到 max 都有；none 是它关掉思考时的写法，空表示关不掉；extra 是另外认的。
func efforts(none string, extra ...string) map[string]string {
	m := map[string]string{"low": "low", "medium": "medium", "high": "high", "xhigh": "xhigh", "max": "max"}
	for _, l := range extra {
		m[l] = l
	}
	if none != "" {
		m["none"] = none
	}
	return m
}

// flags 渲染成命令行参数（前面带空格）。模型名和档位都先核对，再加引号放进命令。
func (t agentTune) flags(spec agentSpec) (string, error) {
	out := ""
	if t.Model != "" {
		if !apps.ValidModel(t.Model) {
			return "", errors.New("模型名只能用字母、数字和 . _ : / @ ~ [ ] -，最长 120 个字符")
		}
		out += " " + spec.model + " " + snippet.Quote(t.Model)
		if t.Provider != "" && spec.provider != "" {
			if !apps.ValidModel(t.Provider) {
				return "", errors.New("供应商的名字不对")
			}
			out += " " + spec.provider + " " + snippet.Quote(t.Provider)
		}
	}
	if t.Effort != "" {
		v, ok := spec.efforts[t.Effort]
		if !ok {
			return "", errors.New(spec.title + " 没有这一档思考强度")
		}
		if strings.HasSuffix(spec.effort, "=") {
			out += " " + spec.effort + v
		} else {
			out += " " + spec.effort + " " + v
		}
	}
	return out, nil
}

// 优先用 Hostower 装的那一份（~/.local/bin），没有就用系统 PATH 里的。
const agentPath = `PATH="$HOME/.local/bin:$PATH" `

// agentSpecs 是认识的几种助手。每种都让它按 JSON 输出过程，会话里才看得到思考和用过的工具（怎么读见 agentsteps.go）。
var agentSpecs = map[string]agentSpec{
	"claude": {title: "Claude Code", model: "--model", effort: "--effort", efforts: efforts(""), run: func(p string, write bool, tune string) string {
		c := agentPath + "claude -p " + snippet.Quote(p) + ` --output-format stream-json --verbose --settings '{"showThinkingSummaries":true}'` + tune
		if write {
			c += " --permission-mode acceptEdits"
		}
		return c
	}},
	"codex": {title: "Codex CLI", model: "-m", effort: "-c model_reasoning_effort=", efforts: efforts("", "minimal", "ultra"), run: func(p string, write bool, tune string) string {
		mode := "read-only"
		if write {
			mode = "workspace-write"
		}
		// 写明由人审批：不写的话，新版 Codex 会让另一个 AI 批准越出沙箱的命令；非交互时没有人可问，就是拒绝。
		return agentPath + "codex exec --json --skip-git-repo-check -c model_reasoning_summary=auto -c approvals_reviewer=user --sandbox " + mode + tune + " " + snippet.Quote(p)
	}},
	// agy 非交互运行时不指定模式就是 auto（自己改文件、自己跑命令），所以两种情况都明写模式：
	// 只读用 plan（只调查、出方案），允许修改用 accept-edits（只放开工作目录里的修改，命令仍要确认，非交互时就是拒绝）。
	"agy": {title: "Antigravity CLI", model: "--model", effort: "--effort", efforts: efforts("none"), run: func(p string, write bool, tune string) string {
		mode := "plan"
		if write {
			mode = "accept-edits"
		}
		return agentPath + "agy -p " + snippet.Quote(p) + " --output-format stream-json --mode " + mode + tune
	}},
	"openclaw": {title: "OpenClaw", model: "--model", effort: "--thinking", efforts: efforts("off", "minimal", "ultra"), run: func(p string, write bool, tune string) string {
		deny := `["group:runtime","write","edit","apply_patch"]`
		if write {
			deny = `["group:runtime"]`
		}
		override := `{"tools":{"deny":` + deny + `,"fs":{"workspaceOnly":true},"exec":{"applyPatch":{"workspaceOnly":true}}}}`
		return agentPath + "openclaw agent exec " + snippet.Quote(p) + " --json --timeout 600" + tune + " --config-override " + snippet.Quote(override)
	}},
	"hermes": {title: "Hermes Agent", model: "-m", provider: "--provider", effort: "--reasoning", efforts: efforts("none", "minimal", "ultra"), run: func(p string, _ bool, tune string) string {
		return hermesRun(agentPath, agentPath, "", p, tune+" --toolsets file,web", false)
	}},
}

// hermesThoughts 从 Hermes 的会话记录里取出一次运行的思考内容：它按 JSON 输出过程时不带思考，换了备用模型也不说。
// 只读打开，只取这一个会话（按名字认）的思考和紧跟着用的工具编号。第二个参数是智能体的编号，它的会话记录在自己的目录里。
//
// 最后一段看这次是不是换了备用模型：会话记录里写着选定的是哪个、最后是哪个答的。模型名一样时看接口地址，没记地址才看供应商：
// 自己加的供应商，它有时记成自己的名字、有时只记 custom。为什么换只有它的日志里有，按这次会话的编号找选定的那个最后一次出错的那一行，
// 只取状态码，不带出原文；找不到就不说原因。
const hermesThoughts = `import json, os, re, sqlite3, sys
home = (os.environ.get("HERMES_HOME") or os.path.expanduser("~/.hermes")) + "".join("/profiles/" + p for p in sys.argv[2:])
db = sqlite3.connect("file:" + home + "/state.db?mode=ro", uri=True)
for calls, text in db.execute("select tool_calls, coalesce(reasoning, reasoning_content) t from messages where t is not null and session_id = (select id from sessions where title = ?) order by id", sys.argv[1:2]):
    print(json.dumps({"type": "reasoning", "ids": [c["id"] for c in json.loads(calls or "[]")], "text": text[:12000]}))
sid, model, provider, url, conf = db.execute("select id, model, billing_provider, billing_base_url, model_config from sessions where title = ?", sys.argv[1:2]).fetchone()
run = json.loads(conf or "{}").get("gateway_runtime") or {}
bare = lambda p: re.sub("^custom:", "", p or "")
at = lambda u: (u or "").rstrip("/")
first, asked = (bare(run.get("provider")), at(run.get("base_url"))), run.get("model")
same = asked == model
moved = (at(url) != first[1] if url and first[1] else bare(provider) != first[0]) if same else asked
if run.get("fallback_active") and model and moved:
    why = ""
    try:
        with open(home + "/logs/agent.log", "rb") as f:
            f.seek(max(0, os.fstat(f.fileno()).st_size - (2 << 20)))
            for line in f.read().decode("utf-8", "replace").splitlines():
                if "[" + sid + "]" in line and "API call failed" in line and " model=" + asked + " " in line and (not same or " base_url=" + first[1] in line):
                    code = re.search(r" summary=HTTP (\d{3})\b", line)
                    why = code[1] if code else "net" if re.search(r" error_type=API(Connection|Timeout)Error ", line) else ""
    except OSError:
        pass
    print(json.dumps({"type": "switch", "model": model, "provider": bare(provider), "from": asked, "fromProvider": first[0], "why": why}))`

// hermesRun 是运行一次 Hermes 的命令：给这次会话起一个不会重复的名字，执行完按名字取出思考内容。
// 取不到思考不算失败，退出码还是 Hermes 自己的。run、read 是运行它、取思考内容这两条命令的开头（容器版要进到容器里）。
// profile 非空就是和这个智能体说。timed 是定时任务的命令：它会反复运行，名字里加上运行时的时间，每次都是新的一次会话。
func hermesRun(run, read, profile, prompt, flags string, timed bool) string {
	b := make([]byte, 6)
	rand.Read(b)
	name, set := "hostower-"+hex.EncodeToString(b), ""
	if timed {
		name, set = `"$n"`, "n="+name+"-$(date +%s); "
	}
	pick := ""
	if profile != "" {
		pick, profile = "-p "+profile+" ", " "+profile
	}
	return set + run + "hermes " + pick + "chat --format stream-json -q " + snippet.Quote(prompt) + flags + " --continue " + name + " --create-if-missing; " +
		"c=$?; " + read + "python3 -c " + snippet.Quote(hermesThoughts) + " " + name + profile + " 2>/dev/null; exit $c"
}

// agentContainerUser 是容器版助手在容器里运行用的账号（空表示镜像本来的那个）：和接入 MCP、配模型时用的一致。
// 只有这两种有容器版。
var agentContainerUser = map[string]string{"hermes": "hermes", "openclaw": ""}

// containerUp 是先看容器在不在运行的那一段；没在运行就说清楚，不往下执行。
func containerUp(container string) string {
	return `[ "$(docker inspect -f '{{.State.Running}}' ` + container + ` 2>/dev/null)" = true ] || { echo 'hostower: 容器没在运行：先在“已安装”里启动它'; exit 3; }; `
}

// leadNote 是交给主 Agent 的任务前面加的说明：它可以用 Hostower 的 MCP 工具看有哪些助手、把子任务交给合适的助手。
const leadNote = "你是 Hostower 的主 Agent。先看这个任务要不要拆开：能自己做的就自己做；" +
	"需要别的主机或别的助手时，用 hostower 这个 MCP 服务的工具（list_agents、host_overview、dispatch_task、get_task）交给合适的助手，" +
	"工具列表里没直接看到它们时，先用 tool_search 找 hostower；等它们做完再把结果汇总成一份回复。下面要是有队友名单，名单里的直接问，不用这些工具。\n\n"

// 容器里的助手怎样停下。请求停下时（取消、超时、暂停全部执行），执行器只结束得了主机上的 docker exec，
// 容器里的助手什么也收不到，会接着把这一轮做完，照样花模型额度。所以命令自己带着看护：主机这头（agentPulse）每秒往
// docker exec 的标准输入写一个空行，容器那头（agentGuard）读着；读到结尾就是这头没了，让助手停下。
// 两段都在提交时写进命令里，和别的内容一样判级、进摘要；停下时不会另外跑别的命令。

// agentPulse 在跑这条命令的 shell 还在、父进程也没换的时候每秒写一个空行。父进程换了就是面板退出了或者 SSH 断开了；
// 有的 SSH 服务端停下时只结束这个 shell，管道里的别的进程还在，也靠它发现。
// 面板更新、从页面重启时原地换成新进程，进程号不变：看父进程的第 28 项（栈的起点，换一次程序就变），变了也算没了。
// 读不到父进程的那一行时，看到的一直是这个 shell 自己的，不会误停。
// 放在后台、不占着标准错误：助手做完时整条命令马上结束，不用等它睡完这一秒；它下一次写不进去，自己退出。
const agentPulse = `b=; { exec 2>/dev/null; while read -r l </proc/$$/stat && case $l in *") "[!Z]" $PPID "*) read -r l </proc/$PPID/stat; set -- ${l##*\) }; [ "${b:=${26}}" = "${26}" ] && echo;; *) false;; esac; do sleep 1; done & }`

// agentGuard 在容器里运行助手（写法是 sh -c agentGuard hostower 助手的命令和参数…），标准输入断开时先给它和同组的进程发 TERM，
// 它退出后，或者 3 秒左右还没退，再把它开过的命令一起强行结束。
//   - kin 顺着 /proc 找出这个 shell 的所有后代（不算看护自己），记在 a 里：助手运行的命令常在另外的会话里，按进程组结束不到。
//     发 TERM 之前就要记下来，助手一退，它们就不再是后代了；之后再找时从记下的接着找，它们这期间新开的命令也算。
//     y 是助手自己还在不在。强行结束之前先让它们都停住（STOP）再找，不然正好在这一刻换到下一条命令的会漏掉。
//   - 助手在前台运行，标准输入是空的，输出、退出码和参数都原样；做完时看护跟着退出，不留进程。结束看护要用 KILL：
//     助手一启动就退出（比如没有这个命令）时看护刚开出来，dash 和 busybox 会丢掉这时收到的 TERM，这条命令就一直等到超时。
//   - docker exec 开的 shell 自成一个进程组，kill 0 只到这一次运行。
const agentGuard = `# 看护：标准输入断开（停下、超时、断线）就请助手退出，几秒后还在就连同它开的命令一起结束
kin() { k=" $$ $me " x= y=; while o=$k; for d in /proc/[0-9]*; do read -r l <$d/stat || continue
d=${d#/proc/}; l=${l##*) ? }; l=${l%% *}; case "$k|$a " in *" $d "*"|"*) ;; *" $l "*"|"* | *"|"*" $d "*) k="$k$d " x="$x $d"; [ $l != $$ ] || y=1;; esac; done; [ "$o" != "$k" ]; do :; done; a=$x; }
trap s=1 TERM; exec 3<&0 </dev/null
{ a=; while read -r l; do :; done; read -r me l </proc/self/stat; trap "" TERM; kin; kill -TERM 0
n=0; while sleep 1; kin; [ "$y" ] && [ $n -lt 3 ]; do n=$((n+1)); done; for p in 1 2 3; do kill -STOP $a; kin; done; kill -KILL $a; } <&3 >/dev/null 2>&1 &
"$@" 3<&-; c=$?; [ "$s" ] || { kill -KILL $!; wait; } 2>/dev/null; exit $c`

// containerRun 是在容器里运行一次助手的命令开头，后面接助手的命令和参数；opts 是 docker exec 的账号和容器名。
// 管道的退出码是 docker exec 的，也就是助手的。
func containerRun(opts string) string {
	return agentPulse + " | docker exec -i " + opts + "sh -c " + snippet.Quote(agentGuard) + " hostower "
}

// agentCommand 渲染一次助手运行的完整命令。
//   - container 非空：交给这台主机上应用市场装的容器版（Hermes、OpenClaw）。用 docker exec 在容器里运行（带着看护，见 agentGuard），
//     碰不到主机上的文件，不用工作目录；Hermes 在容器里照它自己的工具设置运行（它的文件和终端工具都只作用在容器里）。
//   - profile 非空：交给这个 Hermes 里的某个智能体（bots.go），只有容器版有。
//   - lead：交给主 Agent。任务前面加上 leadNote；Claude Code 非交互运行时调用 MCP 工具要先放开，只放开 Hostower 自己的那些。
//     那些工具提交的请求照常判级、审批，主 Agent 的权限不会因此变大。
func agentCommand(p chatPeer, prompt string, write, lead bool, tune agentTune) (string, error) {
	kind, container, dir := p.Kind, p.Container, p.Dir
	spec, ok := agentSpecs[kind]
	if !ok {
		return "", errors.New("不认识的 AI 编程助手")
	}
	if p.Profile != "" && (kind != "hermes" || container == "" || !profileRe.MatchString(p.Profile)) {
		return "", errors.New("智能体的编号不对")
	}
	flags, err := tune.flags(spec)
	if err != nil {
		return "", err
	}
	if lead {
		if !strings.HasPrefix(prompt, teamHead) {
			prompt = "任务：\n" + prompt
		}
		prompt = leadNote + prompt
	}
	if container != "" {
		user, ok := agentContainerUser[kind]
		if !ok {
			return "", errors.New(spec.title + " 没有容器版")
		}
		if !apps.InstanceRe.MatchString(container) {
			return "", errors.New("容器实例名不对")
		}
		opts := container + " "
		if user != "" {
			opts = "-u " + user + " " + opts
		}
		check, run := containerUp(container), containerRun(opts)
		switch kind {
		case "hermes":
			return check + hermesRun(run, "docker exec "+opts, p.Profile, prompt, flags, p.timed), nil
		default: // openclaw：在容器里也照样禁掉命令执行，默认连写文件也禁掉
			return check + run + strings.TrimPrefix(spec.run(prompt, write, flags), agentPath), nil
		}
	}
	d, ok := cleanRemote(dir)
	if !ok {
		return "", errors.New("路径必须是绝对路径")
	}
	cmd := "cd " + snippet.Quote(d) + " && " + spec.run(prompt, write, flags)
	if lead && kind == "claude" {
		cmd += " --allowedTools mcp__" + apps.MCPServerName
	}
	return cmd, nil
}

const maxAgentPrompt = 4000

func validPrompt(p string) bool {
	p = strings.TrimSpace(p)
	return p != "" && utf8.RuneCountInString(p) <= maxAgentPrompt && utf8.ValidString(p) && !strings.ContainsRune(p, 0)
}

// promptHead 是写进请求意图的任务开头（一行）。
func promptHead(p string) string {
	p = strings.Join(strings.Fields(p), " ")
	if r := []rune(p); len(r) > 60 {
		p = string(r[:60]) + "…"
	}
	return p
}

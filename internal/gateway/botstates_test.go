package gateway

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/snippet"
)

// 改智能体的几条规则放在一起走：网页和应用轮着改，请求做成、没批准、做到一半失败、找不到了，中间还有用命令改的、Hermes 换名单的。
// botWorld 记着 Hermes 里真实的样子，每走一步都和卡片、显示的内容对一遍。
type botWorld struct {
	*testing.T
	s          *Server
	tok        string
	soul, tune string       // 写进去的设定；供应商、模型、思考强度
	home, list []modelRef   // Hermes 的和它的备用模型
	past       [][]modelRef // Hermes 用过的
	owed       string       // 要写却没写成的备用模型
	n          int
	log        []string
}

func sameRefs(a, b []modelRef) bool { return slices.EqualFunc(a, b, modelRef.same) }

func (w *botWorld) known(list []modelRef) bool {
	return slices.ContainsFunc(w.past, func(p []modelRef) bool { return sameRefs(p, list) })
}

func (w *botWorld) stop(format string, a ...any) {
	w.Helper()
	c, _ := json.Marshal(newsCard(w.T, w.s))
	w.Fatalf("%s\n步骤：%s\n卡片：%s\nHermes：%q %q，备用 %v，它的 %v", fmt.Sprintf(format, a...), strings.Join(w.log, "\n      "), c, w.soul, w.tune, w.home, w.list)
}

// read 重新读一次清单。
func (w *botWorld) read() {
	w.Helper()
	time.Sleep(2 * time.Millisecond) // 时间只记到毫秒
	w.s.capsLoad(w.Context(), chatPeer{Host: "web-2", Kind: "hermes", Container: "hermes-docker"})
	home, _ := json.Marshal(fields{"list": append([]modelRef{}, w.home...)})
	bots, _ := json.Marshal(fields{"news-aa11bb": fields{"list": append([]modelRef{}, w.list...), "late": !sameRefs(w.list, w.home) && w.known(w.list)}})
	if _, err := w.s.DB.Exec(`UPDATE agent_models SET at = ?, body = json_set(body, '$.fallback', json(?), '$.bots', json(?)) WHERE host = 'web-2'`, time.Now().UnixMilli(), string(home), string(bots)); err != nil {
		w.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	w.log = append(w.log, "重新读取")
}

func (w *botWorld) shown() (string, bool) {
	c := newsCard(w.T, w.s)
	f, behind := c.fallbackShown(w.s.capsLoad(w.Context(), c.home()))
	return f.text(), behind
}

func tuneArgs(t agentTune) string {
	return snippet.Quote(t.Provider) + " " + snippet.Quote(t.Model) + " " + snippet.Quote(t.Effort)
}

// synced 看卡片和显示的备用模型是不是 Hermes 里真实的样子。
func (w *botWorld) synced(when string) {
	w.Helper()
	c := newsCard(w.T, w.s)
	if c.soul() != w.soul || tuneArgs(c.agentTune) != w.tune {
		w.stop("%s：卡片和 Hermes 里的不一样", when)
	}
	f, behind := c.fallbackShown(w.s.capsLoad(w.Context(), c.home()))
	if real := map[string][]modelRef{"follow": w.home, "own": f.List}[f.Mode]; !behind && !sameRefs(real, w.list) {
		w.stop("%s：备用模型显示的是 %s", when, f.text())
	}
}

var (
	soulArgRe = regexp.MustCompile(regexp.QuoteMeta(snippet.Quote(botSoul)+" sh news-aa11bb ") + `'([^']*)'`)
	tuneArgRe = regexp.MustCompile(regexp.QuoteMeta(snippet.Quote(botModel)+" sh news-aa11bb ") + `(\S+ \S+ \S+)`)
)

func commandJob(t *testing.T, cmd string) (job fallbackJob) {
	t.Helper()
	_, rest, _ := strings.Cut(cmd, "main(json.loads(")
	var text string
	if json.NewDecoder(strings.NewReader(rest)).Decode(&text) != nil || json.Unmarshal([]byte(text), &job) != nil {
		t.Fatalf("没有要写的名单：%s", cmd)
	}
	return
}

// run 照命令改 Hermes 里的，做了 steps 步就停：设定、模型、备用模型。
func (w *botWorld) run(cmd string, steps int) {
	w.Helper()
	soul, tune, b := soulArgRe.FindStringSubmatch(cmd), tuneArgRe.FindStringSubmatch(cmd), commandJob(w.T, cmd).Bots[0]
	if soul == nil || tune == nil {
		w.stop("认不出命令：%s", cmd)
	}
	if steps > 0 {
		w.soul = soul[1]
	}
	if steps > 1 {
		w.tune = tune[1]
	}
	if steps > 2 && b.Mode != "keep" {
		w.list = map[string][]modelRef{"own": b.List, "off": nil, "follow": w.home}[b.Mode]
	}
}

// change 从网页上或者应用里改一项，end 是这个请求的结果。
func (w *botWorld) change(who, what, end string) {
	w.Helper()
	w.n++
	was := newsCard(w.T, w.s)
	shown, behind := w.shown()
	w.log = append(w.log, fmt.Sprintf("%s 改 %s，%s（备用模型 %s，没跟上 %v）", who, what, end, shown, behind))
	next, in := *was, fields{}
	var f *botFallback
	switch what {
	case "名字":
		next.Name = "名" + strconv.Itoa(w.n)
		in["name"] = next.Name
	case "模型":
		if next.agentTune = (agentTune{}); was.Model == "" {
			next.agentTune = agentTune{Provider: "deepseek", Model: "deepseek-v4-pro", Effort: "high"}
		}
		in["tune"] = next.agentTune
	case "自己选":
		f = &botFallback{Mode: "own", List: []modelRef{{"deepseek", "deepseek-flash"}, {"custom", "qwen3-coder:30b"}}[w.n%2:]}
	case "不用备用":
		f = &botFallback{Mode: "off"}
	case "跟着 Hermes":
		f = &botFallback{Mode: "follow"}
	}
	var q *kernel.Request
	if who == "网页" {
		send := f
		if send == nil && behind { // 和 BotEditor.tsx 一样：没跟上的带上
			send = &botFallback{Mode: "follow"}
		}
		body, _ := json.Marshal(fields{"name": next.Name, "duty": next.Duty, "persona": next.Persona, "face": next.Face, "provider": next.Provider, "model": next.Model, "effort": next.Effort, "fallback": send})
		code, out := botWeb(w.T, w.s, w.s.botUpdate, "PUT", "/web-2/news-aa11bb", string(body), true)
		if code != 200 {
			w.stop("%d %v", code, out)
		}
		q = botRequest(w.T, w.s, out)
	} else {
		if f != nil {
			in["fallback"] = f
		}
		code, b, out := linkEditCall(w.T, w.s, w.tok, "PUT", in)
		if code != 200 {
			w.stop("%d %s", code, out)
		}
		if b.Edit.Job == nil || b.Edit.Job.Wait == nil { // 没什么要做的：现在就得是要改成的样子
			w.synced("没有提交")
			if c := newsCard(w.T, w.s); w.owed != "" || c.Name != next.Name || c.agentTune != next.agentTune || f != nil && f.text() != shown {
				w.stop("该提交的没提交")
			}
			return
		}
		q, _ = w.s.Kernel.Get(b.Edit.Job.Wait.ID)
		if f != nil && f.text() == shown && !behind { // 选的就是现在的，不算动过
			f = nil
		}
	}

	// 写不写备用模型：动了的、上次没写成的、没跟上的才写，写了就要在说明里提。
	cmd := q.Targets[0].Command
	writes := commandJob(w.T, cmd).Bots[0].Mode != "keep"
	if want := f != nil || w.owed != "" || behind; writes != want || writes != strings.Contains(q.Intent, "备用模型：") {
		w.stop("要写备用模型 %v，实际 %v：%s", want, writes, q.Intent)
	}
	steps, _ := strconv.Atoi(strings.TrimLeft(end, "失败找不到"))
	switch {
	case end == "做成":
		w.run(cmd, 3)
		approveIt(w.T, w.s, q.ID)
		w.owed = ""
	case end == "没批准":
		denyIt(w.T, w.s, q.ID)
	case strings.HasPrefix(end, "失败"):
		w.run(cmd, steps)
		failIt(w.T, w.s, q.ID, "hostower: 写入备用模型失败", "")
	default:
		w.run(cmd, steps)
		denyIt(w.T, w.s, q.ID)
		if _, err := w.s.DB.Exec(`UPDATE agent_cards SET body = replace(body, ?, 'gone') WHERE profile = 'news-aa11bb'`, q.ID); err != nil {
			w.Fatal(err)
		}
	}
	c := newsCard(w.T, w.s)
	now, _ := w.shown()
	if who == "应用" && (end == "没批准" || strings.HasPrefix(end, "找不到")) { // 没批准过的一项都不能变
		next, f = *was, nil
	}
	if c.Name != next.Name || c.agentTune != next.agentTune {
		w.stop("卡片应该是 %s %v", next.Name, next.agentTune)
	}
	switch {
	case end == "做成":
		if c.Job != nil {
			w.stop("做成了就没有 job")
		}
		w.synced("做成以后")
	case f != nil:
		w.owed = f.text()
	case writes && w.owed == "" && c.Job.Backup:
		w.owed = c.Fallback.text()
	}
	if w.owed != "" && (now != w.owed || !c.Job.Backup) {
		w.stop("没写成的 %s 要记着，显示的是 %s", w.owed, now)
	}
}

func TestBotStates(t *testing.T) {
	rng := rand.New(rand.NewSource(8)) // 挑过的：上面那几条规则，去掉哪一条它都走得到
	pick := func(list ...string) string { return list[rng.Intn(len(list))] }
	flash, luna, qwen := modelRef{"deepseek", "deepseek-flash"}, modelRef{"openai-codex", "gpt-6-luna"}, modelRef{"custom", "qwen3-coder:30b"}
	s, tok := linkEditSetup(t)
	readCaps(t, s)
	s.linkLimiter, s.linkEditLimiter = newLimiter(1<<20, time.Minute), newLimiter(1<<20, time.Hour)
	base := newsCard(t, s)
	for range 40 {
		c := *base
		w := &botWorld{T: t, s: s, tok: tok, soul: c.soul(), tune: tuneArgs(c.agentTune), home: []modelRef{flash}}
		switch rng.Intn(5) {
		case 0:
			w.list = w.home
		case 1: // 用命令设过
			w.list = []modelRef{luna}
		case 2:
			c.Fallback, w.list = &botFallback{Mode: "own", List: []modelRef{qwen}}, []modelRef{qwen}
		case 3:
			c.Fallback = &botFallback{Mode: "off"}
		case 4: // 说好跟着 Hermes，它那里却是空的
		}
		if err := s.cardSave(c); err != nil {
			t.Fatal(err)
		}
		w.read()
		for range 1 + rng.Intn(4) {
			w.change(pick("网页", "应用"), pick("什么都没改", "名字", "模型", "自己选", "不用备用", "跟着 Hermes"), pick("做成", "没批准", "失败0", "失败1", "失败2", "失败3", "找不到0", "找不到2"))
			switch rng.Intn(5) {
			case 0:
				w.list = [][]modelRef{nil, {luna}, {flash, luna}}[rng.Intn(3)]
				w.log = append(w.log, fmt.Sprintf("用命令改成 %v", w.list))
				w.read()
			case 1: // 改 Hermes 自己的：跟着它的一起换
				was := w.home
				w.home = [][]modelRef{{flash}, {luna}, {qwen, luna}, {}}[rng.Intn(4)]
				if b := commandJob(t, s.fallbackSync("web-2", "hermes-docker", &w.home, nil)).Bots[0]; b.Mode == "auto" && (len(w.list) == 0 || sameRefs(w.list, was) || w.known(w.list)) {
					w.list = w.home
				}
				w.past = append(w.past, was)
				w.log = append(w.log, fmt.Sprintf("Hermes 换成 %v", w.home))
				w.read()
			case 2:
				w.read()
			case 3: // 没批准删除：原来没写成的还记着
				w.log = append(w.log, "删除，没批准")
				_, out := botWeb(t, s, s.botDelete, "DELETE", "/web-2/news-aa11bb", "", true)
				denyIt(t, s, botRequest(t, s, out).ID)
				if now, _ := w.shown(); w.owed != "" && now != w.owed {
					w.stop("没写成的 %s 忘了", w.owed)
				}
			}
		}
		// 不管前面怎么断的，再存一次就都对上。
		w.change(pick("网页", "应用"), "什么都没改", "做成")
		w.read()
		w.synced("再存一次以后")
	}
}

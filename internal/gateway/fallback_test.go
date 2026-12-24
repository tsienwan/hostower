package gateway

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 命令：容器版和直接装在主机上的都自然判成 L1；名单里写什么都只是一段文字。
func TestFallbackCommand(t *testing.T) {
	job := fallbackJob{List: []modelRef{{"deepseek", "deepseek-flash"}}, Bots: []fallbackBot{{ID: "a-1", Mode: "own", List: []modelRef{{"x", `'"; reboot #`}}}, {ID: "b-2", Mode: "auto"}},
		Was: &fallbackWas{Provider: "custom", BaseURL: "https://llm.example.com/v1", KeyEnv: "K"}}
	for _, box := range []string{"hermes-docker", ""} {
		cmd := fallbackCommand(box, job)
		if d := risk.New().Classify(cmd); d.Level != risk.L1 {
			t.Errorf("%q 判成了 %v：%+v", box, d.Level, d.Findings)
		}
	}
	c := agentCard{Host: "web-1", Kind: "hermes", Container: "hermes-docker", Profile: "writer-a1b2c3", Name: "写手"}
	own := &botFallback{Mode: "own", List: []modelRef{{"deepseek", "deepseek-flash"}, {"zai", "glm-5.4"}}}
	const list = `,"list":[{"provider":"deepseek","model":"deepseek-flash"},{"provider":"zai","model":"glm-5.4"}]`
	for _, x := range []struct {
		op    string
		f     *botFallback
		write bool
		want  string
	}{
		// 没动过的：修改时名单不变，新建时跟着 Hermes；都只是顺带看一眼地址，Hermes 没有这个功能也不报错。
		{"update", nil, false, `"mode":"keep"}],"soft":true}`},
		{"update", own, false, `"mode":"keep"}],"soft":true}`},
		{"create", nil, false, `"mode":"follow","fresh":true}],"soft":true}`},
		{"update", &botFallback{Mode: "follow"}, true, `"mode":"follow"}]}`},
		{"update", &botFallback{Mode: "off"}, true, `"mode":"off"}]}`},
		{"update", own, true, `"mode":"own"` + list + `}]}`},
		{"create", own, false, `"mode":"own"` + list + `,"fresh":true}]}`},
	} {
		c.Fallback = x.f
		cmd, err := botCommand(x.op, &c, x.write)
		if err != nil {
			t.Fatal(err)
		}
		if arg, _ := json.Marshal(`{"list":null,"bots":[{"id":"writer-a1b2c3",` + x.want); !strings.Contains(cmd, "main(json.loads("+string(arg)+"))") {
			t.Errorf("%s %+v：没有 %s", x.op, x.f, x.want)
		}
		if d := risk.New().Classify(cmd); d.Level != risk.L1 {
			t.Errorf("%s %+v 判成了 %v：%+v", x.op, x.f, d.Level, d.Findings)
		}
	}
}

// hermesStub 是一份假的 hermes_cli：设置存成 JSON，写入时照真的那样把值打印出来（脚本要把它吞掉）；
// 打不开的设置读出来是空的，往里写才报错，也和真的一样。
var hermesStub = map[string]string{
	"config.py": `import json, os
def _at(): return os.path.join(os.environ["HERMES_HOME"], "config.yaml")
def read_raw_config():
    try:
        with open(_at()) as f: return json.load(f)
    except (FileNotFoundError, ValueError): return {}
def _put(c):
    with open(_at(), "w") as f: json.dump(c, f)
def set_config_value(key, value, force=False):
    with open(_at()) as f: d = c = json.load(f)
    if "refused" in value: raise ValueError("invalid value: " + value)
    if "dropped" in value: return
    *up, last = key.split(".")
    for k in up: d = d.setdefault(k, {})
    d[last] = json.loads(value); _put(c); print("Set", key, value)
def unset_config_value(key):
    c = read_raw_config(); del c[key]; _put(c); print("Unset", key)
`,
	"providers.py": "def normalize_provider(name): return {'zen': 'opencode'}.get(name.lower(), name.lower())\n",
	"fallback_config.py": `def get_fallback_chain(c):
    out, seen = [], set()
    for k in ("fallback_providers", "fallback_model"):
        v = c.get(k) or []
        for e in v if isinstance(v, list) else [v]:
            i = (e["provider"], e["model"].lower(), e.get("base_url", ""))
            if i not in seen: seen.add(i); out.append(dict(e))
    return out
`,
	"__init__.py": "",
}

type (
	fbEntry = map[string]any
	fbConf  = map[string]any
)

// fbHome 是一个假的 Hermes 数据目录，写入和读取的脚本都在它上面真的跑。
type fbHome struct {
	*testing.T
	py, dir, lib string
}

func newFbHome(t *testing.T) *fbHome {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("没有 python3")
	}
	h := &fbHome{T: t, py: py, dir: t.TempDir(), lib: t.TempDir()}
	os.Mkdir(filepath.Join(h.lib, "hermes_cli"), 0o755)
	for name, body := range hermesStub {
		if err := os.WriteFile(filepath.Join(h.lib, "hermes_cli", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// 真的 Hermes 自带 yaml，跑测试的机器不一定有：放一份假的，两种机器上结果才一样。
	if err := os.WriteFile(filepath.Join(h.lib, "yaml.py"), []byte("import json\nsafe_load = json.load\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *fbHome) at(bot string) string {
	if bot != "" {
		bot = "profiles/" + bot
	}
	return filepath.Join(h.dir, bot, "config.yaml")
}

func (h *fbHome) write(bot, body string) {
	h.Helper()
	os.MkdirAll(filepath.Dir(h.at(bot)), 0o755)
	if err := os.WriteFile(h.at(bot), []byte(body), 0o644); err != nil {
		h.Fatal(err)
	}
}

func (h *fbHome) put(bot string, c fbConf) {
	h.Helper()
	b, _ := json.Marshal(c)
	h.write(bot, string(b))
}

// chain 是只有备用模型的设置。
func (h *fbHome) chain(bot string, list ...fbEntry) {
	h.Helper()
	h.put(bot, fbConf{"model": fbConf{"provider": "zai", "default": "glm-5.4"}, "fallback_providers": append([]fbEntry{}, list...)})
}

func (h *fbHome) get(bot string) string {
	h.Helper()
	var c fbConf
	b, err := os.ReadFile(h.at(bot))
	if err != nil || json.Unmarshal(b, &c) != nil {
		h.Fatalf("读 %s：%v %s", bot, err, b)
	}
	if c["fallback_model"] != nil {
		h.Errorf("%q 旧的写法应该并进去", bot)
	}
	out, _ := json.Marshal(c["fallback_providers"])
	return string(out)
}

// names 只看名单里有哪几个模型。
func (h *fbHome) names(bot string) string {
	h.Helper()
	var list []struct{ Model string }
	json.Unmarshal([]byte(h.get(bot)), &list)
	out := []string{}
	for _, m := range list {
		out = append(out, m.Model)
	}
	return strings.Join(out, " ")
}

func (h *fbHome) python(code string) (string, error) {
	c := exec.Command(h.py, "-c", code)
	c.Env = append(c.Environ(), "HERMES_HOME="+h.dir, "PYTHONPATH="+h.lib, "PYTHONUTF8=1")
	out, err := c.CombinedOutput()
	return string(out), err
}

func (h *fbHome) try(job fallbackJob) (string, error) {
	b, _ := json.Marshal(job)
	arg, _ := json.Marshal(string(b))
	return h.python(chainScript + fallbackScript + "import json\nmain(json.loads(" + string(arg) + "))\n")
}

func (h *fbHome) run(job fallbackJob) {
	h.Helper()
	if out, err := h.try(job); err != nil || out != "" {
		h.Fatalf("%v %s", err, out)
	}
}

func dsEntry(name string) fbEntry { return fbEntry{"provider": "deepseek", "model": name} }

func ownJob(id string, list ...modelRef) fallbackJob {
	return fallbackJob{Bots: []fallbackBot{{ID: id, Mode: "own", List: list}}}
}

// 写入的脚本真的跑一遍：条目原来带的字段留着，智能体各是各的，跟着 Hermes 的一起换，什么都不打印。
func TestFallbackScript(t *testing.T) {
	h := newFbHome(t)
	put, get, run := h.put, h.get, h.run
	custom := fbConf{"provider": "custom", "default": "big", "base_url": "https://llm.example.com/v1", "key_env": "MY_API_KEY"}
	flash := fbEntry{"provider": "deepseek", "model": "deepseek-flash", "base_url": "https://proxy.example.com/v1", "key_env": "PROXY_API_KEY", "api_key": "${PROXY}"}
	put("", fbConf{"model": custom, "providers": fbConf{"beta": fbConf{"api_key": "k"}}, "fallback_providers": []fbEntry{flash}, "fallback_model": fbEntry{"provider": "zai", "model": "glm-5.4"}})
	for _, b := range []string{"follow", "same"} {
		put(b, fbConf{"model": custom, "fallback_providers": []fbEntry{flash, {"provider": "zai", "model": "glm-5.4"}}})
	}
	put("else", fbConf{"model": fbConf{"provider": "deepseek", "default": "deepseek-v4-pro"}, "fallback_providers": []fbEntry{{"provider": "xai", "model": "grok-4.7", "note": "x"}}})

	// 换了顺序、加了一个：原来那两条的字段都在；Hermes 正用着的那家不用写地址。
	list := []modelRef{{"zai", "glm-5.4"}, {"deepseek", "deepseek-flash"}, {"custom", "small"}}
	const kept = `{"api_key":"${PROXY}","base_url":"https://proxy.example.com/v1","key_env":"PROXY_API_KEY","model":"deepseek-flash","provider":"deepseek"}`
	const want = `[{"model":"glm-5.4","provider":"zai"},` + kept + `,{"model":"small","provider":"custom"}]`
	run(fallbackJob{List: list, Bots: []fallbackBot{{ID: "follow", Mode: "follow"}, {ID: "same", Mode: "auto"}, {ID: "else", Mode: "auto"}, {ID: "gone", Mode: "follow"}}})
	if get("") != want || get("follow") != want || get("same") != want {
		t.Errorf("Hermes 和跟着它的：\n%s\n%s\n%s", get(""), get("follow"), get("same"))
	}
	if got := get("else"); got != `[{"model":"grok-4.7","note":"x","provider":"xai"}]` {
		t.Errorf("用命令单独设过的不该动：%s", got)
	}
	if b, err := os.ReadFile(filepath.Join(h.dir, ".hostower-fallback.json")); err != nil || !strings.Contains(string(b), "deepseek-flash") || strings.Contains(string(b), "PROXY") || strings.Contains(string(b), "example.com") {
		t.Errorf("记下的旧名单只能有供应商和模型名：%v %s", err, b)
	}

	// 智能体自己选：从 Hermes 那里带上字段；它用的是别家，要把自己填地址的接口写全；自己加的供应商一起带过去。
	run(ownJob("else", modelRef{"custom", "small"}, modelRef{"deepseek", "deepseek-flash"}, modelRef{"beta", "b1"}))
	if got := get("else"); got != `[{"base_url":"https://llm.example.com/v1","key_env":"MY_API_KEY","model":"small","provider":"custom"},`+kept+`,{"model":"b1","provider":"beta"}]` {
		t.Errorf("自己选的：%s", got)
	}
	if b, _ := os.ReadFile(h.at("else")); !strings.Contains(string(b), `"providers": {"beta": {"api_key": "k"}}`) {
		t.Errorf("没带上自己加的供应商：%s", b)
	}
	if get("") != want || get("follow") != want {
		t.Error("改一个不该影响别的")
	}

	// 不用备用。
	run(fallbackJob{Bots: []fallbackBot{{ID: "same", Mode: "off"}}})
	if get("same") != "[]" || get("follow") != want {
		t.Errorf("不用备用：%s", get("same"))
	}

	// Hermes 换了别家：备用里那个自己填地址的接口要写明原来的地址。只改了地址的，写着旧地址的一起换。
	put("", fbConf{"model": fbConf{"provider": "deepseek", "default": "deepseek-v4-pro"}, "fallback_providers": json.RawMessage(want)})
	was := &fallbackWas{Provider: "custom", BaseURL: "https://llm.example.com/v1", KeyEnv: "MY_API_KEY"}
	run(fallbackJob{Was: was, Bots: []fallbackBot{{ID: "follow", Mode: "auto"}, {ID: "else", Mode: "keep"}}})
	const full = `{"base_url":"https://llm.example.com/v1","key_env":"MY_API_KEY","model":"small","provider":"custom"}`
	if got := get(""); !strings.HasSuffix(got, kept+`,`+full+`]`) {
		t.Errorf("换了别家：%s", got)
	}
	if got := get("else"); !strings.HasPrefix(got, "["+full+",") {
		t.Errorf("自己选的不该变：%s", got)
	}
	put("", fbConf{"model": fbConf{"provider": "custom", "default": "big", "base_url": "https://new.example.com/v1", "key_env": "MY_API_KEY"}, "fallback_providers": []fbEntry{}})
	run(fallbackJob{Was: was, Bots: []fallbackBot{{ID: "else", Mode: "keep"}}})
	if got := get("else"); !strings.HasPrefix(got, `[{"base_url":"https://new.example.com/v1","key_env"`) || !strings.Contains(got, kept) {
		t.Errorf("换了地址：%s", got)
	}

	// 清空。
	run(fallbackJob{List: []modelRef{}, Bots: []fallbackBot{{ID: "follow", Mode: "follow"}}})
	if get("") != "[]" || get("follow") != "[]" {
		t.Errorf("清空：%s %s", get(""), get("follow"))
	}
}

// Hermes 用自己填的地址、备用是同一个接口的另一个模型（条目里不用写地址）：换成别家模型的智能体要补上地址，
// 不管是新建的还是修改的，也不管这次有没有动备用模型。
func TestFallbackCustom(t *testing.T) {
	h := newFbHome(t)
	home := fbConf{"model": fbConf{"provider": "custom", "default": "big", "base_url": "https://llm.example.com/v1", "key_env": "MY_API_KEY"}, "fallback_providers": []fbEntry{{"provider": "custom", "model": "small"}}}
	h.put("", home)
	other := fbConf{"model": fbConf{"provider": "deepseek", "default": "deepseek-v4-pro"}, "fallback_providers": []fbEntry{{"provider": "custom", "model": "small"}}}
	h.put("new-1", other)
	h.put("old-2", other)
	h.put("same-3", home)
	h.run((&agentCard{Profile: "new-1"}).fallbackJob("create", false))
	h.run((&agentCard{Profile: "old-2"}).fallbackJob("update", false))
	h.run((&agentCard{Profile: "same-3"}).fallbackJob("update", false))
	const full = `[{"base_url":"https://llm.example.com/v1","key_env":"MY_API_KEY","model":"small","provider":"custom"}]`
	if h.get("new-1") != full || h.get("old-2") != full {
		t.Errorf("没补上地址：\n%s\n%s", h.get("new-1"), h.get("old-2"))
	}
	if got := h.get("same-3"); got != `[{"model":"small","provider":"custom"}]` {
		t.Errorf("和 Hermes 用同一个接口的不用写地址：%s", got)
	}
}

// 没动过备用模型的修改（只改名字这些）：Hermes 里现在是什么就留着什么，用命令设的、它带的地址都在。
func TestFallbackKeep(t *testing.T) {
	h := newFbHome(t)
	h.chain("", dsEntry("a"))
	mine := fbEntry{"provider": "deepseek", "model": "b", "base_url": "https://proxy.example.com/v1", "key_env": "PROXY_API_KEY"}
	h.chain("news-1", mine, fbEntry{"provider": "relay", "model": "[官转] gpt x"})
	was := h.get("news-1")
	c := &agentCard{Profile: "news-1", botCard: botCard{Fallback: &botFallback{Mode: "own", List: []modelRef{{"deepseek", "z"}}}}}
	h.run(c.fallbackJob("update", false))
	if h.get("news-1") != was {
		t.Errorf("没动过的被改了：%s", h.get("news-1"))
	}
	h.run(c.fallbackJob("update", true))
	if got := h.names("news-1"); got != "z [官转] gpt x" {
		t.Errorf("自己选的：%s", got)
	}

	// 这个版本的 Hermes 没有备用模型：没动过的照常保存，动过的说清楚。
	os.Remove(filepath.Join(h.lib, "hermes_cli", "fallback_config.py"))
	h.run(c.fallbackJob("update", false))
	if out, err := h.try(c.fallbackJob("update", true)); err == nil || !strings.Contains(out, "先把它更新到新版本") {
		t.Errorf("%v %s", err, out)
	}
}

// 面板上写不了的名字（有空格、中文）：改别的时留在原来的位置；选“不用备用”才清掉；新建的智能体自己选时不带 Hermes 的。
func TestFallbackOdd(t *testing.T) {
	h := newFbHome(t)
	odd := fbEntry{"provider": "relay", "model": "[官转] gpt x", "base_url": "https://relay.example.com/v1", "key_env": "RELAY_API_KEY"}
	h.chain("", dsEntry("a"), odd, dsEntry("b"))
	for _, b := range []string{"follow-1", "own-2", "off-3", "new-4"} {
		h.chain(b, dsEntry("a"), odd, dsEntry("b"))
	}
	h.run(fallbackJob{List: []modelRef{{"deepseek", "b"}, {"deepseek", "a"}}, Bots: []fallbackBot{{ID: "follow-1", Mode: "auto"}}})
	for _, b := range []string{"", "follow-1"} {
		if got := h.names(b); got != "b [官转] gpt x a" || !strings.Contains(h.get(b), "RELAY_API_KEY") {
			t.Errorf("%q：%s", b, h.get(b))
		}
	}
	h.run(ownJob("own-2", modelRef{"deepseek", "c"}))
	h.run(fallbackJob{Bots: []fallbackBot{{ID: "off-3", Mode: "off"}}})
	h.run((&agentCard{Profile: "new-4", botCard: botCard{Fallback: &botFallback{Mode: "own", List: []modelRef{{"deepseek", "c"}}}}}).fallbackJob("create", false))
	if a, b, c := h.names("own-2"), h.names("off-3"), h.names("new-4"); a != "c [官转] gpt x" || b != "" || c != "c" {
		t.Errorf("自己选 %q，不用 %q，新建 %q", a, b, c)
	}
	// 全部去掉，也只去掉看得到的。
	h.run(fallbackJob{List: []modelRef{}})
	if got := h.names(""); got != "[官转] gpt x" {
		t.Errorf("清空：%q", got)
	}
}

// 有一个智能体的设置坏了：别的照样写，Hermes 先不换，说清楚是哪一个；修好以后再存一次（同一份或者换一份）都能接着做完。
// 用命令单独设过的一直不动。
func TestFallbackRetry(t *testing.T) {
	bots := []fallbackBot{{ID: "one-1", Name: "早报", Mode: "auto"}, {ID: "bad-2", Name: "写手", Mode: "auto"}, {ID: "two-3", Name: "晚报", Mode: "auto"}, {ID: "mine-4", Name: "翻译", Mode: "auto"}}
	for _, again := range []string{"b", "c"} {
		h := newFbHome(t)
		h.chain("", dsEntry("a"))
		for _, b := range []string{"one-1", "two-3"} {
			h.chain(b, dsEntry("a"))
		}
		h.chain("mine-4", dsEntry("m"))
		h.write("bad-2", `{"model": `)
		out, err := h.try(fallbackJob{List: []modelRef{{"deepseek", "b"}}, Bots: bots})
		if err == nil || strings.Count(out, "\n") != 1 || !strings.Contains(out, "智能体 写手 (") || !strings.Contains(out, "Hermes 的备用模型也先没换") || strings.Contains(out, "早报") {
			t.Fatalf("应该说清楚是哪一个没写进去：%v %s", err, out)
		}
		if h.names("") != "a" || h.names("one-1") != "b" || h.names("two-3") != "b" || h.names("mine-4") != "m" {
			t.Errorf("Hermes %q，前面的 %q，后面的 %q，单独设过的 %q", h.names(""), h.names("one-1"), h.names("two-3"), h.names("mine-4"))
		}
		h.chain("bad-2", dsEntry("a")) // 修好了，还是原来的名单
		h.run(fallbackJob{List: []modelRef{{"deepseek", again}}, Bots: bots})
		if h.names("") != again || h.names("one-1") != again || h.names("bad-2") != again || h.names("two-3") != again || h.names("mine-4") != "m" {
			t.Errorf("再存一次 %s：%q %q %q %q %q", again, h.names(""), h.names("one-1"), h.names("bad-2"), h.names("two-3"), h.names("mine-4"))
		}
	}

	// 先批准了新建、后批准改名单，改名单的请求里没有它：下次改的时候认得出是没跟上，不当成单独设过的。
	h := newFbHome(t)
	h.chain("", dsEntry("a"))
	h.chain("late-1", dsEntry("a"))
	h.run(fallbackJob{List: []modelRef{{"deepseek", "b"}}})
	h.run(fallbackJob{List: []modelRef{{"deepseek", "c"}}, Bots: []fallbackBot{{ID: "late-1", Mode: "auto"}}})
	if got := h.names("late-1"); got != "c" {
		t.Errorf("没跟上的：%q", got)
	}
	// Hermes 报的错里带着要写的内容，不能跟着打印出来；说写好了、再读却没有的，也不能当成写好了。
	for name, say := range map[string]string{"refused": "写手 (ValueError)", "dropped": "写手 (写入以后再读，备用模型对不上)"} {
		h.chain("bad-2", fbEntry{"provider": "custom", "model": name, "base_url": "https://llm.example.com/v1", "api_key": "sk-secret"}, dsEntry("a"))
		out, err := h.try(fallbackJob{Bots: []fallbackBot{{ID: "bad-2", Name: "写手", Mode: "own", List: []modelRef{{"custom", name}}}}})
		if err == nil || !strings.Contains(out, say) || strings.Contains(out, "sk-secret") || strings.Contains(out, "llm.example.com") {
			t.Errorf("%s：%v %s", name, err, out)
		}
	}
	// Hermes 自己的写不进去：说清楚，智能体那里已经换好的，下次照样接得上。
	if out, err := h.try(fallbackJob{List: []modelRef{{"custom", "refused"}}}); err == nil || !strings.Contains(out, "Hermes Agent 没有写进去") || strings.Contains(out, "Traceback") {
		t.Errorf("%v %s", err, out)
	}
	// Hermes 自己的设置坏了：读出来是空的，不能照着空的往智能体那里写。
	was := h.names("late-1")
	h.write("", `{"model": `)
	if out, err := h.try(fallbackJob{List: []modelRef{{"deepseek", "d"}}, Bots: []fallbackBot{{ID: "late-1", Mode: "auto"}}}); err == nil || !strings.Contains(out, "config.yaml 打不开，什么都没改") || strings.Contains(out, "Traceback") {
		t.Errorf("%v %s", err, out)
	}
	if got := h.names("late-1"); got != was {
		t.Errorf("Hermes 的设置坏了，智能体的却改了：%q，原来 %q", got, was)
	}
}

// 读清单的脚本：只有供应商、模型名和“是不是另一个接口地址”；认得出名单还是 Hermes 以前那一份的智能体。
func TestFallbackProbe(t *testing.T) {
	h := newFbHome(t)
	custom := fbConf{"provider": "custom", "default": "big", "base_url": "https://llm.example.com/v1/"}
	h.put("", fbConf{"model": custom, "fallback_providers": []fbEntry{{"provider": "custom", "model": "a"}}})
	h.put("late-1", fbConf{"model": custom, "fallback_providers": []fbEntry{{"provider": "custom", "model": "a"}}})
	h.run(fallbackJob{List: []modelRef{{"custom", "big"}, {"beta", "b"}}})
	h.put("", fbConf{"model": custom, "fallback_providers": []fbEntry{{"provider": "custom", "model": "big", "base_url": "https://two.example.com/v1", "api_key": "sk-secret"},
		{"provider": "custom", "model": "big", "base_url": "https://llm.example.com/v1"}, {"provider": "beta", "model": "b"}}})
	h.chain("mine-2", dsEntry("m"))
	_, probe, _ := strings.Cut(hermesProbe, "    def backups(ids):\n")
	probe, _, _ = strings.Cut(probe, "\n    data = ")
	out, err := h.python("import json, os\nfrom os import environ\n" + chainScript + "def backups(ids):\n" + probe + "\nprint(json.dumps(backups({'custom:beta', 'deepseek'})))\n")
	if err != nil {
		t.Fatal(err, out)
	}
	const want = `{"fallback": [{"provider": "custom", "model": "big", "url": true}, {"provider": "custom", "model": "big", "url": false}, {"provider": "custom:beta", "model": "b", "url": false}], ` +
		`"bots": {"late-1": [{"provider": "custom", "model": "a", "url": false}], "mine-2": [{"provider": "deepseek", "model": "m", "url": false}]}, "late": ["late-1"]}`
	if strings.TrimSpace(out) != want {
		t.Errorf("%s", out)
	}
}

func TestFallbackCheck(t *testing.T) {
	caps := &agentCaps{Provider: "zai", Model: "glm-5.4", Providers: []capProvider{
		{ID: "deepseek", Name: "DeepSeek", Models: []capModel{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}}},
		{ID: "nous", Name: "Nous Portal", Expired: true, Models: []capModel{{ID: "n"}}},
	}}
	ds := func(names ...string) (out []modelRef) {
		for _, n := range names {
			out = append(out, modelRef{"deepseek", n})
		}
		return
	}
	main := modelRef{"zai", "glm-5.4"}
	for _, x := range []struct {
		list, now []modelRef
		main      modelRef
		caps      *agentCaps
		want      string
	}{
		{ds("a", "b", "c"), nil, main, caps, ""},
		{ds("a", "b", "c", "d"), nil, main, caps, "最多 3 个"},
		{ds("d", "c", "b", "a"), ds("a", "b", "c", "d"), main, caps, ""}, // 用命令设过更多的能调顺序
		{ds("a", "a"), nil, main, caps, "重复了"},
		{ds("a"), nil, modelRef{"deepseek", "a"}, caps, "已经是默认模型"},
		{ds("b", "a"), ds("a", "b"), modelRef{"deepseek", "a"}, caps, ""}, // 原来就在名单里的能留着、能调顺序
		{ds("a"), nil, modelRef{"openrouter", "a"}, caps, ""},             // 同一个模型、不同的供应商
		{ds("zzz"), nil, main, caps, "现在用不了 zzz"},
		{ds("zzz"), ds("zzz"), main, caps, ""}, // 已经设着的总能留着
		{[]modelRef{{"nous", "n"}}, nil, main, caps, "Nous Portal 的登录过期了"},
		{[]modelRef{{"custom:nous", "N"}}, []modelRef{{"nous", "n"}}, main, caps, ""},
		{ds("a"), nil, main, nil, "先读取一次"},
		{ds("any"), nil, main, &agentCaps{Open: true}, ""},
		{[]modelRef{{"", "a"}}, nil, main, caps, "名字不对"},
		{[]modelRef{{"deepseek", "a b"}}, nil, main, caps, "名字不对"},
		{nil, nil, main, nil, ""},
	} {
		err := checkFallback(x.list, x.now, x.main, x.caps)
		if (err == nil) != (x.want == "") || err != nil && !strings.Contains(err.Error(), x.want) {
			t.Errorf("%+v：%v，应该是 %q", x.list, err, x.want)
		}
	}
}

// 读清单时带上备用模型：名字特殊的只报个数，同一个模型的几个接口地址合成一条，给接进来的应用看的那一份没有。
func TestFallbackCaps(t *testing.T) {
	s := appSetup(t)
	c, err := s.parseCaps(context.Background(), "hermes", `@caps {"provider":"a","model":"m","providers":[{"id":"a","name":"A","models":[{"id":"m","efforts":[]}]}],`+
		`"fallback":[{"provider":"b","model":"x","api_key":"sk-secret","url":true},{"provider":"b","model":"bad name"},{"provider":"custom:b","model":"X"},{"provider":"b","model":"z","count":9}],`+
		`"bots":{"news-1":[],"up-2":[{"provider":"c","model":"y"}],"../etc":[]},"late":["up-2","../etc"]}`)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(c)
	if !strings.Contains(string(b), `"fallback":{"list":[{"provider":"b","model":"x","url":true,"count":2},{"provider":"b","model":"z"}],"odd":1},`+
		`"bots":{"news-1":{"list":[]},"up-2":{"list":[{"provider":"c","model":"y"}],"late":true}}`) || strings.Contains(string(b), "secret") {
		t.Fatalf("%s", b)
	}
	if v := c.noFallback(); v.Fallback != nil || v.Bots != nil || len(c.Fallback.List) != 2 {
		t.Fatalf("%+v", v)
	}
}

// 在网页上改智能体的备用模型：只有所有者当场验证后能改；核对、请求说明、审计、卡片都对。
func TestBotFallback(t *testing.T) {
	s, token := linkSetup(t)
	ctx := context.Background()
	card := agentCard{V: 1, Host: "web-2", Kind: "hermes", Role: "general", Container: "hermes-docker", Profile: "news-aa11bb", Name: "早报", botCard: botCard{Ready: true, Face: "bloom.pink"}}
	if err := s.cardSave(card); err != nil {
		t.Fatal(err)
	}
	body := func(more string) string { return `{"name":"早报","face":"bloom.pink"` + more + `}` }
	own := func(list string) string { return body(`,"fallback":{"mode":"own","list":[` + list + `]}`) }
	const path, flash, qwen = "/web-2/news-aa11bb", `{"provider":"deepseek","model":"deepseek-flash"}`, `{"provider":"custom","model":"qwen3-coder:30b"}`
	put := func(b string) (int, map[string]any) { return botWeb(t, s, s.botUpdate, "PUT", path, b, true) }
	now := func() *botFallback {
		c, err := s.crewCard("web-2", "hermes", "news-aa11bb")
		if err != nil {
			t.Fatal(err)
		}
		return c.Fallback
	}

	if code, _ := botWeb(t, s, s.botUpdate, "PUT", path, own(flash), false); code != 403 {
		t.Fatalf("没有当场验证不能改：%d", code)
	}
	if code, out := put(own(flash)); code != 400 || !strings.Contains(out["error"].(string), "先读取一次") {
		t.Fatalf("没读过清单：%d %v", code, out)
	}
	// 读一次清单（同一个容器里的智能体共用）。
	in := `{"peers":[{"host":"web-2","kind":"hermes","container":"hermes-docker"}]}`
	w := httptest.NewRecorder()
	s.agentModelsRead(w, asOwner(httptest.NewRequest("POST", "/api/v1/agents/models", strings.NewReader(in))))
	var got struct{ Requests []*kernel.Request }
	if json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Requests) != 1 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	chatApprove(t, s, got.Requests)
	caps := s.capsLoad(ctx, card.peer()).caps
	if caps == nil || fallbackText(caps.Fallback.refs()) != "deepseek-flash (deepseek)" {
		t.Fatalf("清单：%+v", caps)
	}
	for _, x := range [][2]string{
		{own(""), "还没选备用模型"}, {own(`{"provider":"deepseek","model":"nope"}`), "现在用不了 nope"}, {own(flash + "," + flash), "重复了"},
		{own(`{"provider":"openai-codex","model":"gpt-6.2-sol"}`), "已经是默认模型"}, {own(`{"provider":"nous","model":"openai/gpt-5.5"}`), "登录过期了"},
		{body(`,"fallback":{"mode":"else"}`), "选项不对"}, {body(`,"provider":"custom","model":"qwen3-coder:30b","fallback":{"mode":"own","list":[` + qwen + `]}`), "已经是默认模型"},
	} {
		if code, out := put(x[0]); code != 400 || !strings.Contains(out["error"].(string), x[1]) {
			t.Errorf("%s：%d %v", x[1], code, out)
		}
	}
	if now() != nil || auditCount(t, s, "agents.bot") != 0 {
		t.Fatal("没核对过的不该写")
	}

	audit := func() string {
		list, err := s.Kernel.Audit().List(ctx, 0, 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range list {
			if strings.Contains(string(r.Body), `"type":"agents.bot"`) {
				return string(r.Body)
			}
		}
		return ""
	}
	for _, x := range []struct{ body, note, mode string }{
		{own(qwen + "," + flash), "qwen3-coder:30b (custom) → deepseek-flash (deepseek)", "own"},
		{body(`,"fallback":{"mode":"off","list":[` + flash + `]}`), "不用备用", "off"},
		{body(`,"fallback":{"mode":"follow"}`), "跟着 Hermes", "follow"},
	} {
		code, out := put(x.body)
		if code != 200 {
			t.Fatalf("%s：%d %v", x.mode, code, out)
		}
		q := botRequest(t, s, out)
		if q.Intent != "修改智能体 早报，备用模型："+x.note || q.Level != risk.L1 {
			t.Errorf("请求说明：%s %v", q.Intent, q.Level)
		}
		if a := audit(); !strings.Contains(a, "备用模型："+x.note) || !strings.Contains(a, `"fallback":"`+x.note+`"`) {
			t.Errorf("审计：%s", a)
		}
		if f := now(); f.Mode != x.mode || (x.mode == "own") != (len(f.List) == 2) {
			t.Errorf("卡片：%+v", f)
		}
		approveIt(t, s, q.ID)
	}
	if c, err := s.crewCard("web-2", "hermes", "news-aa11bb"); err != nil || c.Wrote.IsZero() || c.Job != nil {
		t.Errorf("写进去以后要记下时间：%v %+v", err, c)
	}
	// 没带备用模型的保存不改它，也不在说明和审计里提；只换头像不提交请求。
	code, out := put(`{"name":"早报","duty":"看新闻","face":"bloom.pink"}`)
	q := botRequest(t, s, out)
	if code != 200 || q.Intent != "修改智能体 早报" || now().Mode != "follow" || !strings.Contains(q.Targets[0].Command, `\"mode\":\"keep\"`) || strings.Contains(audit(), "fallback") {
		t.Fatalf("没改备用模型：%d %s %+v", code, q.Intent, now())
	}
	approveIt(t, s, q.ID)
	if code, out = put(`{"name":"早报","duty":"看新闻","face":"cat.sky"}`); code != 200 || len(out["requests"].([]any)) != 0 {
		t.Fatalf("只换头像：%d %v", code, out)
	}

	// 写备用模型的请求没批准：下次保存（没动备用模型）接着写上次选的，也说明白。
	_, out = put(own(flash))
	if _, err := s.Kernel.Deny(ctx, botRequest(t, s, out).ID, kernel.Actor{ID: "u1", Name: "owner", Kind: kernel.Human, Entry: "web", MaxLevel: risk.L2, CanApprove: true}, ""); err != nil {
		t.Fatal(err)
	}
	_, out = put(`{"name":"晚报","duty":"看新闻","face":"cat.sky"}`)
	if q = botRequest(t, s, out); q.Intent != "修改智能体 晚报，备用模型：deepseek-flash (deepseek)" || !strings.Contains(q.Targets[0].Command, `\"mode\":\"own\"`) || !strings.Contains(audit(), `"fallback":"deepseek-flash (deepseek)"`) {
		t.Fatalf("上次没写成的：%s", q.Intent)
	}
	approveIt(t, s, q.ID)
	_, out = put(`{"name":"早报","duty":"看新闻","face":"cat.sky"}`)
	if q = botRequest(t, s, out); q.Intent != "修改智能体 早报" {
		t.Fatalf("写成以后就不再写：%s", q.Intent)
	}
	approveIt(t, s, q.ID)

	// 接进来的应用新建智能体时带上备用模型：不收，什么都不建。
	before := auditCount(t, s, "agents.bot")
	w = link(s, token, "POST", "/chatlink/v1/bots", map[string]any{"host": "web-2", "name": "x", "face": "ghost.rose", "fallback": map[string]any{"mode": "own", "list": []modelRef{{"deepseek", "deepseek-flash"}}}})
	if w.Code != 400 || auditCount(t, s, "agents.bot") != before {
		t.Fatalf("会话入口不该收备用模型：%d %s", w.Code, w.Body)
	}
	w = link(s, token, "GET", "/chatlink/v1/models?host=web-2&kind=hermes", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "deepseek-flash") || strings.Contains(w.Body.String(), "fallback") {
		t.Fatalf("会话入口看到的清单：%d %s", w.Code, w.Body)
	}
	// 不带的照常新建：跟着 Hermes 由网关自己定，说明和审计里不提。
	w = link(s, token, "POST", "/chatlink/v1/bots", map[string]any{"host": "web-2", "name": "x", "face": "ghost.rose"})
	if w.Code != 200 || strings.Contains(audit(), "fallback") || strings.Contains(audit(), "备用") {
		t.Fatalf("会话入口新建：%d %s", w.Code, w.Body)
	}
}

// 在“应用”里改 Hermes 自己的备用模型：没单独设的智能体跟着换；换供应商时一起处理。
func TestAppFallback(t *testing.T) {
	s, _ := linkSetup(t)
	a, _ := s.apps.Get("hermes-docker")
	vals, err := a.Values(nil)
	if err != nil {
		t.Fatal(err)
	}
	in, err := a.PlanInstall("hermes-docker", vals, map[string]string{"api_key": "k"}, "")
	if err != nil {
		t.Fatal(err)
	}
	runApproved(t, s, "web-1", in.Command)
	making, err := s.Kernel.SubmitCommand(context.Background(), testOwner, kernel.CommandSpec{Hosts: []string{"web-1"}, Commands: map[string]string{"web-1": "systemctl restart nginx"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		id string
		f  *botFallback
	}{{"auto-1", nil}, {"follow-2", &botFallback{Mode: "follow"}}, {"own-3", &botFallback{Mode: "own", List: []modelRef{{"zai", "glm-5.4"}}}}, {"off-4", &botFallback{Mode: "off"}}, {"making-5", nil}, {"denied-6", nil}} {
		var job *botJob
		if x.id == "making-5" || x.id == "denied-6" {
			job = &botJob{Op: "create", State: "denied"}
			if x.id == "making-5" {
				job.State, job.Request = "pending", making.ID
			}
		}
		if err := s.cardSave(agentCard{V: 1, Host: "web-1", Kind: "hermes", Role: "general", Container: "hermes-docker", Profile: x.id, Name: x.id, botCard: botCard{Ready: job == nil, Job: job, Face: "bloom.pink", Fallback: x.f}}); err != nil {
			t.Fatal(err)
		}
	}
	readCaps := func() {
		w := httptest.NewRecorder()
		s.agentModelsRead(w, asOwner(httptest.NewRequest("POST", "/api/v1/agents/models", strings.NewReader(`{"peers":[{"host":"web-1","kind":"hermes","container":"hermes-docker"}]}`))))
		var got struct{ Requests []*kernel.Request }
		if json.Unmarshal(w.Body.Bytes(), &got) != nil {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		chatApprove(t, s, got.Requests)
	}
	peer := chatPeer{Host: "web-1", Kind: "hermes", Container: "hermes-docker"}
	post := func(body string, sess *auth.Session) (int, string, []*kernel.Request) {
		r := httptest.NewRequest("POST", "/x", strings.NewReader(`{"host":"web-1","instance":"hermes-docker",`+body+`}`))
		w := httptest.NewRecorder()
		s.appConfigure(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess)))
		var got struct{ Requests []*kernel.Request }
		json.Unmarshal(w.Body.Bytes(), &got)
		return w.Code, w.Body.String(), got.Requests
	}
	owner := &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: "owner"}, Dev: true}
	const flash = `"fallback":[{"provider":"deepseek","model":"deepseek-flash"},{"provider":"custom","model":"qwen3-coder:30b"}]`
	readCaps()

	if code, _, _ := post(flash, &auth.Session{User: &auth.User{ID: "u2", Name: "op", Role: "operator"}, Dev: true}); code != 403 {
		t.Fatalf("只有所有者能改：%d", code)
	}
	if code, _, _ := post(flash, &auth.Session{User: owner.User}); code != 403 {
		t.Fatalf("没有当场验证不能改：%d", code)
	}
	if code, b, _ := post(`"fallback":[{"provider":"openai-codex","model":"gpt-6.2-sol"}]`, owner); code != 400 || !strings.Contains(b, "已经是默认模型") {
		t.Fatalf("和默认的一样：%d %s", code, b)
	}
	if code, b, _ := post(flash+`,"preview":true`, owner); code != 200 || !strings.Contains(b, "deepseek-flash") || s.capsLoad(context.Background(), peer).caps == nil {
		t.Fatalf("预览没有副作用：%d %s", code, b)
	}
	code, b, reqs := post(flash, owner)
	if code != 200 || len(reqs) != 1 {
		t.Fatalf("%d %s", code, b)
	}
	q := reqs[0]
	if q.Intent != "修改应用实例 hermes-docker 的设置，备用模型：deepseek-flash (deepseek) → qwen3-coder:30b (custom)" || q.Level != risk.L1 {
		t.Errorf("请求说明：%s %v", q.Intent, q.Level)
	}
	jobOf := func(cmd string) (job fallbackJob) {
		t.Helper()
		_, rest, _ := strings.Cut(cmd, "main(json.loads(")
		var text string
		if json.NewDecoder(strings.NewReader(rest)).Decode(&text) != nil || json.Unmarshal([]byte(text), &job) != nil {
			t.Fatalf("没有要写的名单：%s", cmd)
		}
		return
	}
	cmd := q.Targets[0].Command
	job := jobOf(cmd)
	if strings.Contains(cmd, "config set model.") || len(job.List) != 2 || job.Was != nil {
		t.Errorf("只改备用模型不该动别的：%+v", job)
	}
	mode := map[string]string{}
	for _, b := range job.Bots {
		mode[b.ID] = b.Mode
	}
	if len(mode) != 5 || mode["auto-1"] != "auto" || mode["follow-2"] != "auto" || mode["own-3"] != "keep" || mode["off-4"] != "keep" || mode["making-5"] != "auto" {
		t.Errorf("跟着换的智能体：%v", mode)
	}
	if s.capsLoad(context.Background(), peer).caps != nil {
		t.Error("改过以后要重新读清单")
	}
	// 等批准的时候读到的还是旧的：做完了再丢一次。
	readCaps()
	approveIt(t, s, q.ID)
	done, _ := s.Kernel.Get(q.ID)
	if s.capsStale(done); s.capsLoad(context.Background(), peer).caps != nil {
		t.Error("做完以后要重新读清单")
	}
	readCaps()
	if got := fallbackText(s.capsLoad(context.Background(), peer).caps.Fallback.refs()); got != "deepseek-flash (deepseek) → qwen3-coder:30b (custom)" {
		t.Errorf("重新读到的：%s", got)
	}

	// 更新、重启过这个实例：新版本能用的可能不一样，也要重新读；别的实例的不影响，翻目录这些不算。
	for _, x := range []struct {
		snippet, cmd string
		gone         bool
	}{
		{"", "docker compose -f ~/.hostower/apps/other/compose.yaml up -d", false}, {"cmd:x", "cat ~/.hostower/apps/hermes-docker/app.json", false},
		{"", "cd ~/.hostower/apps/hermes-docker && docker compose pull", true}, {"app-auto:hermes-docker@v1", "sed -i x ~/.hostower/apps/hermes-docker/compose.yaml", true},
	} {
		s.capsStale(&kernel.Request{Snippet: x.snippet, Targets: []*kernel.Target{{Host: "web-1", Command: x.cmd}}})
		if gone := s.capsLoad(context.Background(), peer).caps == nil; gone != x.gone {
			t.Errorf("%s %s：丢掉了 %v", x.snippet, x.cmd, gone)
		}
		readCaps()
	}

	// 清空。
	_, _, reqs = post(`"fallback":[]`, owner)
	if len(reqs) != 1 || !strings.HasSuffix(reqs[0].Intent, "，备用模型：不用备用") {
		t.Fatalf("清空：%+v", reqs)
	}
	if job := jobOf(reqs[0].Targets[0].Command); job.List == nil || len(job.List) != 0 {
		t.Errorf("清空的名单：%+v", job)
	}

	// 换掉自己填地址的接口时，把原来的地址交给脚本；没动过模型设置、只改端口这些参数时不写备用模型。
	rec := apps.Record{Config: map[string]string{"provider": "custom", "base_url": "https://llm.example.com/v1", "key_env": "HOSTOWER_PROVIDER_API_KEY"}}
	if w := fallbackMoved(rec, &apps.AIConfig{Provider: "deepseek"}); w == nil || w.BaseURL != "https://llm.example.com/v1" || w.KeyEnv == "" {
		t.Errorf("换了供应商：%+v", w)
	}
	for _, ai := range []*apps.AIConfig{nil, {Provider: "custom", BaseURL: "https://llm.example.com/v1", Model: "other"}} {
		if fallbackMoved(rec, ai) != nil {
			t.Errorf("没换接口：%+v", ai)
		}
	}
	if _, _, reqs = post(`"params":{}`, owner); len(reqs) != 1 || strings.Contains(reqs[0].Targets[0].Command, "fallback") || strings.Contains(reqs[0].Intent, "备用") {
		t.Errorf("只改参数：%+v", reqs)
	}
}

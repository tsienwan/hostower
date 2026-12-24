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
	plain, err := botCommand("update", &c)
	if err != nil || strings.Contains(plain, "fallback") {
		t.Fatalf("没选过备用模型的不该写：%v", err)
	}
	for _, x := range []struct {
		f    botFallback
		want string
	}{
		{botFallback{Mode: "follow"}, `{"id":"writer-a1b2c3","mode":"follow"}`},
		{botFallback{Mode: "off"}, `{"id":"writer-a1b2c3","mode":"own"}`},
		{botFallback{Mode: "own", List: []modelRef{{"deepseek", "deepseek-flash"}, {"zai", "glm-5.4"}}},
			`{"id":"writer-a1b2c3","mode":"own","list":[{"provider":"deepseek","model":"deepseek-flash"},{"provider":"zai","model":"glm-5.4"}]}`},
	} {
		c.Fallback = &x.f
		for _, op := range []string{"create", "update"} {
			cmd, err := botCommand(op, &c)
			if err != nil {
				t.Fatal(err)
			}
			if arg, _ := json.Marshal(`{"list":null,"bots":[` + x.want + `]}`); !strings.Contains(cmd, "main(json.loads("+string(arg)+"))") {
				t.Errorf("%s %s：名单不对", op, x.f.Mode)
			}
			if d := risk.New().Classify(cmd); d.Level != risk.L1 {
				t.Errorf("%s %s 判成了 %v：%+v", op, x.f.Mode, d.Level, d.Findings)
			}
		}
	}
}

// hermesStub 是一份假的 hermes_cli：设置存成 JSON，写入时照真的那样把值打印出来（脚本要把它吞掉）。
var hermesStub = map[string]string{
	"config.py": `import json, os
def _at(): return os.path.join(os.environ["HERMES_HOME"], "config.yaml")
def read_raw_config():
    try:
        with open(_at()) as f: return json.load(f)
    except FileNotFoundError: return {}
def _put(c):
    with open(_at(), "w") as f: json.dump(c, f)
def set_config_value(key, value, force=False):
    c = read_raw_config(); d = c; *up, last = key.split(".")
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

// 写入的脚本真的跑一遍：条目原来带的字段留着，智能体各是各的，跟着 Hermes 的一起换，什么都不打印。
func TestFallbackScript(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("没有 python3")
	}
	type entry = map[string]any
	type conf = map[string]any
	home, lib := t.TempDir(), t.TempDir()
	os.Mkdir(filepath.Join(lib, "hermes_cli"), 0o755)
	for name, body := range hermesStub {
		if err := os.WriteFile(filepath.Join(lib, "hermes_cli", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	at := func(bot string) string {
		if bot != "" {
			bot = "profiles/" + bot
		}
		return filepath.Join(home, bot, "config.yaml")
	}
	put := func(bot string, c conf) {
		b, _ := json.Marshal(c)
		os.MkdirAll(filepath.Dir(at(bot)), 0o755)
		if err := os.WriteFile(at(bot), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	get := func(bot string) string {
		var c conf
		b, err := os.ReadFile(at(bot))
		if err != nil || json.Unmarshal(b, &c) != nil {
			t.Fatalf("读 %s：%v", bot, err)
		}
		if c["fallback_model"] != nil {
			t.Errorf("%q 旧的写法应该并进去", bot)
		}
		out, _ := json.Marshal(c["fallback_providers"])
		return string(out)
	}
	run := func(job fallbackJob) {
		t.Helper()
		b, _ := json.Marshal(job)
		arg, _ := json.Marshal(string(b))
		c := exec.Command(py, "-c", fallbackScript+"\nimport json\nmain(json.loads("+string(arg)+"))\n")
		c.Env = append(c.Environ(), "HERMES_HOME="+home, "PYTHONPATH="+lib, "PYTHONUTF8=1")
		if out, err := c.CombinedOutput(); err != nil || len(out) != 0 {
			t.Fatalf("%v %s", err, out)
		}
	}
	custom := conf{"provider": "custom", "default": "big", "base_url": "https://llm.example.com/v1", "key_env": "MY_API_KEY"}
	flash := entry{"provider": "deepseek", "model": "deepseek-flash", "base_url": "https://proxy.example.com/v1", "key_env": "PROXY_API_KEY", "api_key": "${PROXY}"}
	put("", conf{"model": custom, "providers": conf{"beta": conf{"api_key": "k"}}, "fallback_providers": []entry{flash}, "fallback_model": entry{"provider": "zai", "model": "glm-5.4"}})
	for _, b := range []string{"follow", "same"} {
		put(b, conf{"model": custom, "fallback_providers": []entry{flash, {"provider": "zai", "model": "glm-5.4"}}})
	}
	put("else", conf{"model": conf{"provider": "deepseek", "default": "deepseek-v4-pro"}, "fallback_providers": []entry{{"provider": "xai", "model": "grok-4.7", "note": "x"}}})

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

	// 智能体自己选：从 Hermes 那里带上字段；它用的是别家，要把自己填地址的接口写全；自己加的供应商一起带过去。
	run(botFallbackJob("else", modelRef{"custom", "small"}, modelRef{"deepseek", "deepseek-flash"}, modelRef{"beta", "b1"}))
	if got := get("else"); got != `[{"base_url":"https://llm.example.com/v1","key_env":"MY_API_KEY","model":"small","provider":"custom"},`+kept+`,{"model":"b1","provider":"beta"}]` {
		t.Errorf("自己选的：%s", got)
	}
	if b, _ := os.ReadFile(at("else")); !strings.Contains(string(b), `"providers": {"beta": {"api_key": "k"}}`) {
		t.Errorf("没带上自己加的供应商：%s", b)
	}
	if get("") != want || get("follow") != want {
		t.Error("改一个不该影响别的")
	}

	// 不用备用。
	run((&botFallback{Mode: "off"}).job("same"))
	if get("same") != "[]" || get("follow") != want {
		t.Errorf("不用备用：%s", get("same"))
	}

	// Hermes 换了别家：备用里那个自己填地址的接口要写明原来的地址。只改了地址的，写着旧地址的一起换。
	put("", conf{"model": conf{"provider": "deepseek", "default": "deepseek-v4-pro"}, "fallback_providers": json.RawMessage(want)})
	was := &fallbackWas{Provider: "custom", BaseURL: "https://llm.example.com/v1", KeyEnv: "MY_API_KEY"}
	run(fallbackJob{Was: was, Bots: []fallbackBot{{ID: "follow", Mode: "auto"}, {ID: "else", Mode: "keep"}}})
	const full = `{"base_url":"https://llm.example.com/v1","key_env":"MY_API_KEY","model":"small","provider":"custom"}`
	if got := get(""); !strings.HasSuffix(got, kept+`,`+full+`]`) {
		t.Errorf("换了别家：%s", got)
	}
	if got := get("else"); !strings.HasPrefix(got, "["+full+",") {
		t.Errorf("自己选的不该变：%s", got)
	}
	put("", conf{"model": conf{"provider": "custom", "default": "big", "base_url": "https://new.example.com/v1", "key_env": "MY_API_KEY"}, "fallback_providers": []entry{}})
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

func botFallbackJob(id string, list ...modelRef) fallbackJob {
	return (&botFallback{Mode: "own", List: list}).job(id)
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
		{ds("a"), nil, modelRef{"openrouter", "a"}, caps, ""}, // 同一个模型、不同的供应商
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

// 读清单时带上备用模型；不合规的名字去掉，给接进来的应用看的那一份没有。
func TestFallbackCaps(t *testing.T) {
	s := appSetup(t)
	c, err := s.parseCaps(context.Background(), "hermes", `@caps {"provider":"a","model":"m","providers":[{"id":"a","name":"A","models":[{"id":"m","efforts":[]}]}],`+
		`"fallback":[{"provider":"b","model":"x","api_key":"sk-secret"},{"provider":"b","model":"bad name"}],"own":{"news-1":[],"up-2":[{"provider":"c","model":"y"}],"../etc":[]}}`)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(c)
	if !strings.Contains(string(b), `"fallback":[{"provider":"b","model":"x"}],"own":{"news-1":[],"up-2":[{"provider":"c","model":"y"}]}`) || strings.Contains(string(b), "secret") {
		t.Fatalf("%s", b)
	}
	if v := c.noFallback(); v.Fallback != nil || v.Own != nil || len(c.Fallback) != 1 {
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
	if caps == nil || fallbackText(caps.Fallback) != "deepseek-flash (deepseek)" {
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
	// 没带备用模型的保存不改它，也不在说明里提；只换头像不提交请求。
	code, out := put(`{"name":"早报","duty":"看新闻","face":"bloom.pink"}`)
	q := botRequest(t, s, out)
	if code != 200 || q.Intent != "修改智能体 早报" || now().Mode != "follow" || !strings.Contains(q.Targets[0].Command, `\"mode\":\"follow\"`) {
		t.Fatalf("没改备用模型：%d %s %+v", code, q.Intent, now())
	}
	approveIt(t, s, q.ID)
	if code, out = put(`{"name":"早报","duty":"看新闻","face":"cat.sky","fallback":{"mode":"follow"}}`); code != 200 || len(out["requests"].([]any)) != 0 {
		t.Fatalf("只换头像：%d %v", code, out)
	}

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
	for _, x := range []struct {
		id string
		f  *botFallback
	}{{"auto-1", nil}, {"follow-2", &botFallback{Mode: "follow"}}, {"own-3", &botFallback{Mode: "own", List: []modelRef{{"zai", "glm-5.4"}}}}, {"off-4", &botFallback{Mode: "off"}}} {
		if err := s.cardSave(agentCard{V: 1, Host: "web-1", Kind: "hermes", Role: "general", Container: "hermes-docker", Profile: x.id, Name: x.id, botCard: botCard{Ready: true, Face: "bloom.pink", Fallback: x.f}}); err != nil {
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
	if len(mode) != 3 || mode["auto-1"] != "auto" || mode["follow-2"] != "follow" || mode["own-3"] != "keep" {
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
	if got := fallbackText(s.capsLoad(context.Background(), peer).caps.Fallback); got != "deepseek-flash (deepseek) → qwen3-coder:30b (custom)" {
		t.Errorf("重新读到的：%s", got)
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

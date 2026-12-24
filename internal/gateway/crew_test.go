package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/auth"
)

// 主 Agent：只有被指定的令牌有派发的工具；只能交给登记过的助手，只读助手不能放开改文件；
// 派出去的照常判级、记进派发记录；换了主 Agent 旧的立即失去工具，新的看得到之前的任务；有上限；吊销令牌时取消主 Agent。
func TestCrew(t *testing.T) {
	s, tok := mcpSetup(t)
	tok2, helper, err := s.Auth.CreateMCPToken("u1", "helper", 30)
	if err != nil {
		t.Fatal(err)
	}
	web := func(h http.HandlerFunc, method, body string, path ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/x", strings.NewReader(body))
		if len(path) == 2 {
			r.SetPathValue("host", path[0])
			r.SetPathValue("kind", path[1])
		}
		sess := &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: "owner"}, CreatedAt: time.Now(), Dev: true}
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess))
		w := httptest.NewRecorder()
		h(w, r)
		return w
	}
	listed := func(token, name string) bool {
		_, out := mcpPost(t, s, token, "", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
		for _, x := range out["result"].(map[string]any)["tools"].([]any) {
			if x.(map[string]any)["name"] == name {
				return true
			}
		}
		return false
	}

	if listed(tok, "dispatch_task") {
		t.Fatal("没指定主 Agent 时不该有派发工具")
	}
	if _, e := call(t, s, tok, "list_agents", map[string]any{}); !strings.Contains(e, "只有主 Agent") {
		t.Fatalf("不是主 Agent 应被拒：%s", e)
	}
	if w := web(s.crewSetMain, "PUT", `{"name":"nobody"}`); w.Code != 400 {
		t.Fatalf("没有这个令牌应 400：%d", w.Code)
	}
	if w := web(s.crewSetMain, "PUT", `{"name":"claude-code"}`); w.Code != 200 {
		t.Fatalf("指定主 Agent 失败：%d %s", w.Code, w.Body)
	}
	if !listed(tok, "dispatch_task") || listed(tok2, "dispatch_task") {
		t.Fatal("只有主 Agent 有派发工具")
	}
	// 指定过以后只能替换，不能取消。
	if w := web(s.crewSetMain, "PUT", `{"name":""}`); w.Code != 400 || s.crewMainNow() == nil {
		t.Fatalf("主 Agent 不能取消：%d", w.Code)
	}

	// 没登记的助手不能交。
	if _, e := call(t, s, tok, "dispatch_task", map[string]any{"host": "web-1", "kind": "codex", "task": "看看磁盘"}); !strings.Contains(e, "没有登记") {
		t.Fatalf("没登记应被拒：%s", e)
	}
	if w := web(s.crewSaveCard, "PUT", `{"host":"web-1","kind":"codex","name":"巡检员","role":"qa","dir":"/srv","duty":"看磁盘和日志"}`); w.Code != 200 {
		t.Fatalf("保存卡片失败：%d %s", w.Code, w.Body)
	}
	if w := web(s.crewSaveCard, "PUT", `{"host":"web-1","kind":"codex","name":"x","role":"boss","dir":"/srv"}`); w.Code != 400 {
		t.Fatal("不认识的角色应 400")
	}
	ag, e := call(t, s, tok, "list_agents", map[string]any{})
	if e != "" || len(ag["agents"].([]any)) != 1 {
		t.Fatalf("list_agents：%v %s", ag, e)
	}
	if ov, e := call(t, s, tok, "host_overview", map[string]any{"host": "web-1"}); e != "" || len(ov["hosts"].([]any)) != 1 {
		t.Fatalf("host_overview：%v %s", ov, e)
	}
	// 答疑助手只读。
	if _, e := call(t, s, tok, "dispatch_task", map[string]any{"host": "web-1", "kind": "codex", "task": "修一下配置", "write": true}); !strings.Contains(e, "只读") {
		t.Fatalf("只读助手不能放开改文件：%s", e)
	}
	d, e := call(t, s, tok, "dispatch_task", map[string]any{"host": "web-1", "kind": "codex", "task": "看看磁盘为什么满了"})
	if e != "" || d["taskId"] == nil {
		t.Fatalf("派发失败：%v %s", d, e)
	}
	req, _ := s.Kernel.Get(d["id"].(string))
	cmd := req.Targets[0].Command
	if req.Actor.Name != "claude-code" || req.Actor.Entry != "mcp" || !strings.Contains(cmd, "--sandbox read-only") || !strings.Contains(cmd, "巡检员") || !strings.Contains(cmd, "cd /srv") {
		t.Fatalf("派发的请求不对：%+v %s", req.Actor, cmd)
	}

	// 换主 Agent：旧的立即失去工具，新的看得到之前交出去的任务。
	if w := web(s.crewSetMain, "PUT", `{"name":"helper"}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if _, e := call(t, s, tok, "get_task", map[string]any{}); !strings.Contains(e, "只有主 Agent") {
		t.Fatalf("旧的主 Agent 应失去工具：%s", e)
	}
	list, e := call(t, s, tok2, "get_task", map[string]any{})
	if e != "" || len(list["tasks"].([]any)) != 1 {
		t.Fatalf("新的主 Agent 应看到之前的任务：%v %s", list, e)
	}
	got, e := call(t, s, tok2, "get_task", map[string]any{"id": d["taskId"]})
	if e != "" || got["dispatchedBy"] != "claude-code" {
		t.Fatalf("get_task：%v %s", got, e)
	}

	// 同时进行的上限。
	for i := 0; i < 2; i++ {
		if _, e := call(t, s, tok2, "dispatch_task", map[string]any{"host": "web-1", "kind": "codex", "task": "再看看"}); e != "" {
			t.Fatal(e)
		}
	}
	if _, e := call(t, s, tok2, "dispatch_task", map[string]any{"host": "web-1", "kind": "codex", "task": "第四个"}); !strings.Contains(e, "上限") {
		t.Fatalf("超过同时进行的上限应被拒：%s", e)
	}

	// 吊销主 Agent 的令牌：取消主 Agent。
	r := httptest.NewRequest("DELETE", "/x", nil)
	r.SetPathValue("id", helper.ID)
	r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: "owner"}, CreatedAt: time.Now(), Dev: true}))
	s.mcpTokenRevoke(httptest.NewRecorder(), r)
	if s.crewMainNow() != nil {
		t.Fatal("吊销令牌后应取消主 Agent")
	}
	if w := web(s.crewDeleteCard, "DELETE", "", "web-1", "codex"); w.Code != 200 {
		t.Fatalf("删除卡片失败：%d", w.Code)
	}
}

// 主 Agent 只能替换，不能删除：它的卡片删不掉，装着它的应用实例也不能卸载。
func TestMainAgentStays(t *testing.T) {
	m := &crewMain{Name: "web-1.hermes", Host: "web-1", Kind: "hermes"}
	bot := &crewMain{Name: "web-1.writer-a1b2c3", Host: "web-1", Kind: "hermes", Profile: "writer-a1b2c3"}
	for _, c := range []struct {
		m                             *crewMain
		host, kind, profile, instance string
		want                          bool
	}{
		{m, "web-1", "hermes", "", "hermes", true},
		{m, "web-1", "hermes", "writer-a1b2c3", "hermes", false}, // 住在里面的智能体不是
		{m, "web-2", "hermes", "", "hermes", false},
		{m, "web-1", "codex", "", "", false},
		{bot, "web-1", "hermes", "writer-a1b2c3", "hermes", true},
		{bot, "web-1", "hermes", "", "hermes", false},
		{&crewMain{Name: "web-1.hermes"}, "web-1", "hermes", "", "hermes", true}, // 没填主机的按一键接入的令牌名对
		{&crewMain{Name: "laptop"}, "web-1", "hermes", "", "hermes", false},
		{nil, "web-1", "hermes", "", "hermes", false},
	} {
		if got := c.m.is(c.host, c.kind, c.profile, c.instance); got != c.want {
			t.Errorf("%+v 对 %s/%s/%s/%s：%v", c.m, c.host, c.kind, c.profile, c.instance, got)
		}
	}
	// 同一台主机上装了两个容器版 Hermes：令牌名对得上哪个就只拦哪个，自己起名的令牌才都拦。
	s := appSetup(t)
	ha := hostApps{Host: "web-1", Installed: make([]installedView, 2)}
	ha.Installed[0].Instance, ha.Installed[1].Instance = "hermes-docker", "hermes-test"
	for _, c := range []struct {
		name, inst string
		want       bool
	}{{"web-1.hermes-docker", "hermes-docker", true}, {"web-1.hermes-docker", "hermes-test", false}, {"laptop", "hermes-test", true}} {
		b, _ := json.Marshal(crewMain{V: 1, Name: c.name, Host: "web-1", Kind: "hermes"})
		if _, err := s.DB.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, crewMainKey, string(b)); err != nil {
			t.Fatal(err)
		}
		if got := s.mainInstance(ha, c.inst, "hermes-docker"); got != c.want {
			t.Errorf("主 Agent 是 %s 时 %s：%v", c.name, c.inst, got)
		}
	}
}

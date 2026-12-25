package gateway

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

const resourceAgentsPath = "/chatlink/v1/agents?bots=1&resources=1"

func TestChatLinkResourceTargets(t *testing.T) {
	s, tok := linkSetup(t)
	withAliases(t, s, map[string]string{"web-1": "工作室"})
	installAs(t, s, "web-1", "hermes-docker", "books")
	installAs(t, s, "web-1", "hermes-docker", "daily")
	installAs(t, s, "web-2", "hermes-docker", "books")
	s.link.until = time.Time{}
	cmd, err := apps.PlanAction(installedOf(t, s, "web-1", "daily").Record, "", apps.ActStop)
	if err != nil {
		t.Fatal(err)
	}
	runApproved(t, s, "web-1", cmd)
	for _, c := range []agentCard{
		{Host: "web-1", Container: "daily", Name: "默认卡片"},
		{Host: "web-1", Container: "books", Profile: "writer", Name: "作者", botCard: botCard{Ready: true, Face: "ball.teal", Persona: "不会出现在资源列表"}},
		{Host: "web-1", Container: "daily", Profile: "news", Name: "早报", botCard: botCard{Ready: true}},
		{Host: "web-2", Container: "books", Profile: "writer", Name: "编辑", botCard: botCard{Ready: true}},
		{Host: "web-1", Container: "books", Profile: "pending", Name: "未建好"},
		{Host: "web-1", Container: "missing", Profile: "old", Name: "已卸载", botCard: botCard{Ready: true}},
		{Host: "web-2", Dir: "/srv/private", Name: "宿主机版"},
	} {
		c.V, c.Kind = 1, "hermes"
		if err := s.cardSave(c); err != nil {
			t.Fatal(err)
		}
	}
	if w := link(s, "", "GET", resourceAgentsPath, nil); w.Code != 401 {
		t.Fatal("缺少会话令牌", w.Code)
	}
	var prior string
	for _, suffix := range []string{"", "?resources=1", "?bots=0&resources=1", "?bots=1", "?bots=1&resources=true",
		"?bots=1&resources=1&resources=0", "?bots=1&bots=0&resources=1"} {
		w := link(s, tok, "GET", "/chatlink/v1/agents"+suffix, nil)
		if w.Code != 200 || strings.Contains(w.Body.String(), "resourceTargets") || strings.Contains(w.Body.String(), `"instance"`) {
			t.Fatal("影响原聊天名单", suffix, w.Code)
		}
		if suffix == "?bots=1" {
			prior = w.Body.String()
		}
	}
	w := link(s, tok, "GET", resourceAgentsPath, nil)
	var resp map[string]json.RawMessage
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &resp) != nil {
		t.Fatal("读取资源目标", w.Code)
	}
	raw := resp["resourceTargets"]
	delete(resp, "resourceTargets")
	same, _ := json.Marshal(resp)
	if string(same) != strings.TrimSpace(prior) {
		t.Fatal("不应更改聊天助手、主助手和会话标识")
	}
	want := []linkResourceTarget{
		{Host: "web-1", Alias: "工作室", Instance: "books", Name: "Hermes", Online: true},
		{Host: "web-1", Alias: "工作室", Instance: "books", Profile: "writer", Name: "作者", Face: "ball.teal", Online: true},
		{Host: "web-1", Alias: "工作室", Instance: "daily", Name: "默认卡片"},
		{Host: "web-1", Alias: "工作室", Instance: "daily", Profile: "news", Name: "早报"},
		{Host: "web-2", Instance: "books", Name: "Hermes", Online: true},
		{Host: "web-2", Instance: "books", Profile: "writer", Name: "编辑", Online: true},
	}
	var got []linkResourceTarget
	if json.Unmarshal(raw, &got) != nil || !slices.Equal(want, got) {
		t.Fatalf("实例、助手或状态不对应：%+v", got)
	}
	clean, _ := json.Marshal(want)
	if string(clean) != string(raw) || strings.Count(string(raw), `"profile":""`) != 3 {
		t.Fatal("多余字段或缺少默认助手空编号")
	}
	for _, p := range []struct{ method, path string }{
		{"POST", "/api/v1/apps/aleph-resources"}, {"PUT", "/api/v1/appsecrets"}, {"POST", "/api/v1/requests"},
	} {
		if code := link(s, tok, p.method, p.path, fields{}).Code; code != 401 && code != 403 {
			t.Errorf("会话令牌不能访问 %s：%d", p.path, code)
		}
	}
}

func TestChatLinkTargetedBot(t *testing.T) {
	s, tok := linkSetup(t)
	const path = "/chatlink/v1/bots"
	post := func(in fields, want int) linkBot {
		t.Helper()
		in["name"] = "小编"
		in["face"] = "ball.teal"
		if _, ok := in["host"]; !ok {
			in["host"] = "web-2"
		}
		w := link(s, tok, "POST", path, in)
		var v struct{ Bot linkBot }
		if w.Code != want || json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatalf("希望 %d，得到 %d：%.160s", want, w.Code, w.Body.String())
		}
		return v.Bot
	}
	if raw := link(s, tok, "GET", resourceAgentsPath, nil).Body.String(); !strings.Contains(raw, `"resourceTargets":[]`) {
		t.Fatal("没有受管实例时应返回空列表")
	}
	installAs(t, s, "web-2", "hermes-docker", "books")
	installAs(t, s, "web-2", "hermes-docker", "daily")
	installAs(t, s, "web-2", "aleph", "media")
	installAs(t, s, "web-1", "hermes-docker", "books")
	s.link.resourceUntil = time.Time{}
	if raw := link(s, tok, "GET", resourceAgentsPath, nil).Body.String(); !strings.Contains(raw, `"instance":"books"`) {
		t.Fatal("未发现已安装的实例")
	}
	before := len(s.Kernel.List(0))
	for _, x := range []any{nil, "", false, 123, "../books", "books; id", "BOOKS", "missing", "media", "hermes-docker"} {
		post(fields{"instance": x}, 400)
	}
	post(fields{"host": "unknown", "instance": "books"}, 400)
	post(fields{"instance": "books", "container": "daily"}, 400)
	post(fields{"instance": "books", "command": "uptime"}, 400)
	if len(s.Kernel.List(0)) != before {
		t.Fatal("无效选择生成了请求")
	}
	b := post(fields{"instance": "books"}, 200)
	if b.Host != "web-2" || b.Kind != "hermes" || b.Instance != "books" || b.Profile == "" || b.Wait == nil || b.State != "pending" {
		t.Fatalf("实例未正确回显：%+v", b)
	}
	q, err := s.Kernel.Get(b.Wait.ID)
	if err != nil || q.Level != risk.L1 || q.Actor.Kind != kernel.AI || q.Actor.Entry != "chatlink" || q.Actor.CanApprove ||
		q.Digest == "" || len(q.Targets) != 1 || q.Targets[0].Host != "web-2" ||
		!strings.HasPrefix(q.Targets[0].Command, apps.ManagedHermesCheck("books")) || !strings.Contains(q.Targets[0].Command, "docker exec -u hermes books ") {
		t.Fatal("审批、判级或容器归属不正确")
	}
	if _, err := s.Kernel.Approve(context.Background(), q.ID, q.Actor, kernel.Proof{Digest: q.Digest, Reauthed: true}); err == nil {
		t.Fatal("会话令牌不能自批")
	}
	if w := link(s, tok, "GET", path+"/web-2/"+b.Profile, nil); w.Code != 200 || strings.Contains(w.Body.String(), `"instance"`) {
		t.Fatal("旧查询格式发生变化")
	}
	denyIt(t, s, q.ID)
	// 即使默认聊天对象恰巧变成同一个容器，也不能省略实例绕过检查。
	s.link.boxes["web-2/hermes"] = "books"
	for _, x := range []fields{{"instance": "daily"}, {"host": "web-1", "instance": "books"}, {}} {
		x["retry"] = b.Profile
		post(x, 404)
	}
	again := post(fields{"retry": b.Profile, "instance": "books"}, 200)
	if again.Instance != "books" || again.Profile != b.Profile || again.Wait == nil {
		t.Fatal("重试丢失对象")
	}
	approveIt(t, s, again.Wait.ID)
	w := link(s, tok, "GET", resourceAgentsPath, nil)
	if !strings.Contains(w.Body.String(), `"instance":"books","profile":"`+b.Profile+`"`) {
		t.Fatal("已建成的助手未及时出现在对应容器下")
	}
	cmd, err := apps.PlanAction(installedOf(t, s, "web-2", "books").Record, "", apps.ActStop)
	if err != nil {
		t.Fatal(err)
	}
	runApproved(t, s, "web-2", cmd)
	post(fields{"instance": "books"}, 400)
}

func TestChatLinkManagedHermes(t *testing.T) {
	x := installedView{Known: true, Installed: apps.Installed{Record: apps.Record{App: "hermes-docker", Type: apps.TypeCompose, Instance: "books"}, Containers: []apps.Container{{Name: "books", State: "running"}}}}
	if !usableHermes(&x) {
		t.Fatal("正常实例不可用")
	}
	for _, change := range []func(*installedView){
		func(x *installedView) { x.Known = false },
		func(x *installedView) { x.MovedTo = "web-2" },
		func(x *installedView) { x.App = "hermes-agent" },
		func(x *installedView) { x.Containers = nil },
		func(x *installedView) { x.Containers[0].Name = "other" },
		func(x *installedView) { x.Containers[0].Status = "Up (unhealthy)" },
		func(x *installedView) { x.Containers[0].Status = "Up (health: starting)" },
	} {
		v := x
		v.Containers = slices.Clone(x.Containers)
		change(&v)
		if usableHermes(&v) {
			t.Fatal("不应选用异常或非受管容器")
		}
	}
}

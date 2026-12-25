package gateway

import (
	"github.com/tsienwan/hostower/internal/kernel"
	"strings"
	"testing"
)

// 两个 Hermes 共用同一个人的记忆；第三个另有归属。按人、按实例分别验证重新接入、换钥和断开。
func TestMemoryMultipleHermes(t *testing.T) {
	s := memorySetup(t, "mem")
	installAs(t, s, "web-1", "hermes-docker", "hermes-c")
	for _, name := range []string{"甲", "乙"} {
		memoryDo(t, s, mbody("add", "name", name), kernel.StateDone)
	}
	people := memoryGet(t, s, "mem", "").People
	person, other := people[0].ID, people[1].ID
	link := func(op, id, h string) *kernel.Request {
		return memoryDo(t, s, mbody(op, "person", id, "link", hermesAt("web-1", h), "size", 600), kernel.StateDone)
	}
	a, b, c := link("connect", person, "hermes-a"), link("connect", person, "hermes-b"), link("connect", other, "hermes-c")
	aKey, bKey, cKey := a.Targets[2].Input.Ref, b.Targets[2].Input.Ref, c.Targets[2].Input.Ref
	if aKey != bKey || aKey == cKey {
		t.Fatal("只有同一个人的实例能用同一份记忆")
	}
	v := memoryGet(t, s, "mem", "")
	if len(v.People[0].Links) != 2 || len(v.People[1].Links) != 1 {
		t.Fatal("不能漏掉已有的连接")
	}
	rotate := memoryDo(t, s, mbody("rotate", "person", person), kernel.StateDone)
	if len(rotate.Targets) != 4 {
		t.Fatal("应当写两次密钥、分别重接两个实例")
	}
	for _, step := range rotate.Targets[1:3] {
		if step.Input == nil || step.Input.Ref == aKey || step.Input.Ref == cKey || step.Input.Ref != rotate.Targets[1].Input.Ref ||
			!strings.Contains(step.Command, "/opt/data/hindsight/hostower.json") || strings.Contains(step.Command, "hermes-c") {
			t.Fatal("换钥时必须检查原归属，不能触及其他人的实例")
		}
	}
	req := link("disconnect", person, "hermes-a")
	if !strings.Contains(req.Targets[1].Command, "docker network disconnect hermes-a_default mem-api") ||
		strings.Contains(req.Targets[1].Command, "docker network disconnect hermes-b_default mem-api") {
		t.Fatal("只能断开选中的网络")
	}
	v = memoryGet(t, s, "mem", "")
	if len(v.People[0].Links) != 1 || v.People[0].Links[0].State != "ok" || v.People[1].Links[0].State != "ok" {
		t.Fatal("其他实例必须仍然在线")
	}
	link("connect", person, "hermes-a")
	req = memoryDo(t, s, mbody("remove", "person", person), kernel.StateDone)
	last := req.Targets[len(req.Targets)-1]
	if strings.Count(last.Command, "docker network disconnect ") != 2 || strings.Contains(last.Command, "docker network disconnect hermes-c_default") ||
		last.Input == nil || len(last.Input.Env) != 1 || last.Input.Env[0].Ref != cKey {
		t.Fatal("移除一个人时要退出他的全部网络，保留其他人的连接和密钥")
	}
	if v = memoryGet(t, s, "mem", ""); !v.People[0].Gone || v.People[1].Links[0].State != "ok" {
		t.Fatal("不能影响其他人")
	}
}

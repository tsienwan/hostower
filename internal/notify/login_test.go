package notify

import (
	"fmt"
	"strings"
	"testing"
)

func TestNewHostLogins(t *testing.T) {
	h := newHub(t)
	h.NewHostLogins("web-1", nil)
	if got := drain(h); len(got) != 0 {
		t.Fatalf("没有新来源不通知：%+v", got)
	}
	h.NewHostLogins("web-1", []HostLogin{{User: "root", From: "198.51.100.7", Method: "password", At: "2026-12-10 09:30:11"}})
	got := drain(h)
	if len(got) != 1 || got[0].Event != "host.login" || !urgent(got[0]) || got[0].Title.In("zh-CN") != "有人从新的地址登录了主机：root@web-1" {
		t.Fatalf("通知不对：%+v", got)
	}
	_, body := got[0].Text("zh-CN", "")
	for _, want := range []string{"账号：root", "来源：198.51.100.7", "认证方式：password", "时间：2026-12-10 09:30:11"} {
		if !strings.Contains(body, want) {
			t.Errorf("缺少 %s：%s", want, body)
		}
	}
	var many []HostLogin
	for i := range 12 {
		many = append(many, HostLogin{User: "root", From: fmt.Sprintf("198.51.100.%d", i), At: "x"})
	}
	h.NewHostLogins("web-1", many)
	got = drain(h)
	if len(got) != 1 || got[0].Title.In("zh-CN") != "有人从 12 个新的地址登录了主机：web-1" {
		t.Fatalf("一次检查合成一条：%+v", got)
	}
	if _, body := got[0].Text("zh-CN", ""); strings.Count(body, "root · ") != loginListMax || !strings.Contains(body, "另外还有：2") {
		t.Fatalf("列表不对：%s", body)
	}
}

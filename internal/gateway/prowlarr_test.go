package gateway

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/tsienwan/hostower/internal/apps"
)

func TestValidateSearchPeers(t *testing.T) {
	local := func(name string) installedView {
		return installedView{Known: true, Installed: apps.Installed{
			Record: apps.Record{App: "aleph", Type: apps.TypeCompose, Instance: name}, Containers: []apps.Container{{Name: name, State: "exited"}},
		}}
	}
	ha := hostApps{Host: "web-1", Installed: []installedView{local("one"), local("two")}}
	if err := validateSearchPeers(ha, "search", "one,two"); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*installedView){
		func(v *installedView) { v.MovedTo = "web-2" },
		func(v *installedView) { v.App = "hermes-docker" },
		func(v *installedView) { v.Known = false },
		func(v *installedView) { v.Containers = nil },
		func(v *installedView) { v.Containers[0].Name = "another" },
		func(v *installedView) { v.Type = apps.TypeNpm },
	} {
		bad := local("two")
		mutate(&bad)
		ha.Installed[1] = bad
		if validateSearchPeers(ha, "search", "one,two") == nil {
			t.Fatal("不应允许未确认归属的实例")
		}
		if validateSearchPeers(ha, "search", "one") != nil {
			t.Fatal("必须允许移除失效关联")
		}
	}
	if validateSearchPeers(ha, "one", "one") == nil || validateSearchPeers(ha, "search", "remote") == nil {
		t.Fatal("不应允许关联自身或外机实例")
	}
	ha.Error = "offline"
	if validateSearchPeers(ha, "search", "one") == nil {
		t.Fatal("读取失败仍接受了关联")
	}
}

func TestSearchOwnerAndUnlink(t *testing.T) {
	server := new(Server)
	for _, pair := range [][2]string{{"", "one"}, {"one", "two"}, {"one", ""}} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/v1/apps/configure", nil)
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, memorySession("operator", true)))
		if server.checkSearchPeers(w, r, &hostApps{}, "web-1", "search", map[string]string{"aleph": pair[0]}, map[string]string{"aleph": pair[1]}) || w.Code != 403 {
			t.Errorf("非所有者不应改变关联 %d", w.Code)
		}
	}
	ha := hostApps{Installed: []installedView{{Installed: apps.Installed{Record: apps.Record{App: "prowlarr", Params: map[string]string{"aleph": "one,two"}}}}}}
	if linkedSearch(ha, "two") == nil || linkedSearch(ha, "three") != nil {
		t.Fatal("关联未正确阻止移走 Aleph")
	}
	ha.Installed[0].MovedTo = "web-2"
	if linkedSearch(ha, "one") != nil {
		t.Fatal("已迁出的记录不应占用关联")
	}
}

func TestSearchCandidates(t *testing.T) {
	var hosts []hostApps
	for _, host := range []string{"west", "east"} {
		active := installedView{Known: true, Installed: apps.Installed{
			Record:     apps.Record{App: "aleph", Instance: "media", Type: apps.TypeCompose, Params: map[string]string{"public_url": "https://" + host + ".example.com", "port": "8660"}, Config: map[string]string{"private": "ref"}},
			Containers: []apps.Container{{Name: "media", State: "running", Ports: "8660"}},
		}}
		moved := active
		moved.MovedTo = "other"
		bot := active
		bot.App = "hermes-docker"
		hosts = append(hosts, hostApps{Host: host, Installed: []installedView{active, moved, bot}})
	}
	views := searchCandidates(hosts)
	for _, v := range views {
		if len(v.Installed) != 1 {
			t.Fatal("列表不能包含非 Aleph 或迁出实例")
		}
		x := v.Installed[0]
		if x.Params["public_url"] != "https://"+v.Host+".example.com" || len(x.Params) != 1 || x.Config != nil || x.Containers[0].Ports != "" {
			t.Fatal("候选没有按主机隔离或暴露了未授权字段")
		}
	}
}

func TestSearchReservationIncludesStopped(t *testing.T) {
	ha := hostApps{Host: "web-1", Installed: []installedView{
		{Known: true, Installed: apps.Installed{Record: apps.Record{App: "aleph", Type: apps.TypeCompose, Instance: "media"}, Containers: []apps.Container{{Name: "media", State: "running"}}}},
		{Known: true, Installed: apps.Installed{Record: apps.Record{App: "prowlarr", Type: apps.TypeCompose, Instance: "original", Params: map[string]string{"aleph": "media"}}, Containers: []apps.Container{{Name: "original", State: "exited"}}}},
	}}
	if err := validateSearchPeers(ha, "new", "media"); err == nil {
		t.Fatal("停机实例的关联被覆盖")
	}
	if err := validateSearchPeers(ha, "original", "media"); err != nil {
		t.Fatal("应能继续使用原关联")
	}
	if candidate := searchCandidates([]hostApps{ha})[0].Installed[0]; candidate.SearchOwner != "original" {
		t.Fatal("选择器未报告占用")
	}
	ha.Installed[1].Params["aleph"] = ""
	if err := validateSearchPeers(ha, "new", "media"); err != nil {
		t.Fatal("解除关联后应允许连接")
	}
}

package gateway

import (
	"testing"

	"github.com/tsienwan/hostower/internal/apps"
)

func TestAlephBrowserPeers(t *testing.T) {
	main := apps.Container{Name: "home", State: "running", Status: "Up (healthy)"}
	browser := apps.Container{Name: "home-creator-browser", State: "running", Status: "Up (healthy)"}
	for _, tc := range []struct {
		name       string
		on         bool
		containers []apps.Container
		want       bool
	}{
		{"旧实例", false, []apps.Container{main}, true},
		{"主服务在前", true, []apps.Container{main, browser}, true},
		{"浏览器在前", true, []apps.Container{browser, main}, true},
		{"浏览器重启中", true, []apps.Container{{Name: browser.Name, State: "restarting"}, main}, true},
		{"缺少主服务", true, []apps.Container{browser}, false},
		{"额外容器", true, []apps.Container{browser, main, main}, false},
		{"开关不符", false, []apps.Container{main, browser}, false},
		{"不是指定的浏览器", true, []apps.Container{main, {Name: "other", State: "running"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := apps.Record{App: "aleph", Type: apps.TypeCompose, Instance: "home"}
			if tc.on {
				r.Params = map[string]string{"creator_browser": "on"}
			}
			ha := hostApps{Host: "web-1", Installed: []installedView{{Known: true, Installed: apps.Installed{Record: r, Containers: tc.containers}}}}
			end := bindingEnd{host: ha.Host, installedView: &ha.Installed[0]}
			if end.ready() != tc.want {
				t.Fatal("助手绑定识别有误")
			}
			if err := validateSearchPeers(ha, "search", r.Instance); (err == nil) != tc.want {
				t.Fatalf("搜索关联识别有误：%v", err)
			}
			got := searchCandidates([]hostApps{ha})[0].Installed
			if (len(got) == 1) != tc.want {
				t.Fatal("候选列表与提交校验不一致")
			}
			if tc.want && (len(got[0].Containers) != 1 || got[0].Containers[0].Name != "home" || len(got[0].Params) > 0) {
				t.Fatal("候选列表应只列出主服务，不返回浏览器信息")
			}
		})
	}
}

package gateway

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
)

func TestAdapterSource(t *testing.T) {
	makeSource := func() installedView {
		return installedView{Known: true, Installed: apps.Installed{Record: apps.Record{App: "prowlarr", Type: apps.TypeCompose, Instance: "idx"}, Containers: []apps.Container{{Name: "idx", State: "running"}}}}
	}
	h := hostApps{Host: "web-1", Installed: []installedView{makeSource()}}
	if err := validateAdapterSource(h, "idx", false); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*installedView){
		func(x *installedView) { x.MovedTo = "web-2" },
		func(x *installedView) { x.App = "aleph" },
		func(x *installedView) { x.Known = false },
		func(x *installedView) { x.Containers = nil },
		func(x *installedView) { x.Containers[0].State = "exited" },
		func(x *installedView) { x.Containers[0].Status = "Up 5 minutes (unhealthy)" },
		func(x *installedView) { x.Containers[0].Name = "another" },
	} {
		h.Installed[0] = makeSource()
		mutate(&h.Installed[0])
		if validateAdapterSource(h, "idx", false) == nil {
			t.Error("接受了无效索引来源")
		}
	}
	h.Installed[0] = makeSource()
	h.Installed[0].Containers[0].State = "exited"
	if err := validateAdapterSource(h, "idx", true); err != nil {
		t.Fatal("来源停机时仍应允许撤权", err)
	}
	h.Installed = nil
	if validateAdapterSource(h, "idx", true) != nil || validateAdapterSource(h, "idx", false) == nil {
		t.Fatal("来源已被删除时只能撤权")
	}
}

func TestAdapterDeploymentApproval(t *testing.T) {
	s := memorySetup(t, "mem")
	installAs(t, s, "web-1", "prowlarr", "prowlarr")
	key := rand.Text()
	if err := s.Secrets.Put("app/index-ref", []byte(key)); err != nil {
		t.Fatal(err)
	}
	post := func(handler http.HandlerFunc, in any, role string, fresh bool, want int) string {
		t.Helper()
		raw, _ := json.Marshal(in)
		r := httptest.NewRequest("POST", "/", bytes.NewReader(raw))
		w := httptest.NewRecorder()
		handler(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, memorySession(role, fresh))))
		body := w.Body.String()
		if strings.Contains(body, key) {
			t.Fatal("响应泄露索引密钥")
		}
		if w.Code != want {
			t.Fatalf("%s 应返回 %d，得到 %d：%.150s", role, want, w.Code, body)
		}
		return body
	}
	target := appInstallTarget{Host: "web-1", Instance: "lookup", Secrets: map[string]string{"key": "index-ref"}}
	in := appInstallBody{App: apps.SearchAdapter, Targets: []appInstallTarget{target}, Preview: true}
	before := len(s.Kernel.List(0))
	post(s.appInstall, in, "ops", true, 403)
	if !strings.Contains(post(s.appInstall, in, "owner", false, 200), "search-relay") || len(s.Kernel.List(0)) != before {
		t.Fatal("预览未生成服务或触发了实际执行")
	}
	in.Targets[0].Host = "web-2"
	post(s.appInstall, in, "owner", true, 400)
	in.Targets = append(in.Targets, target)
	post(s.appInstall, in, "owner", true, 400)
	in.Targets = []appInstallTarget{target}
	in.Preview = false
	post(s.appInstall, in, "owner", false, 403)
	installAs(t, s, "web-1", apps.SearchAdapter, "lookup")
	if _, _, err := s.planMigrate(context.Background(), testOwner, appMigrateBody{From: "web-1", To: "web-2", Instance: "prowlarr", Mode: "check"}); err == nil || !strings.Contains(err.Error(), "独立搜索适配器") {
		t.Fatal("允许迁移被适配器引用的来源", err)
	}
	cfg := appConfigureBody{Host: "web-1", Instance: "lookup", Preview: true, Params: map[string]string{"public_url": "https://example.com"}}
	post(s.appConfigure, cfg, "ops", true, 403)
	post(s.appConfigure, cfg, "owner", false, 200)
	cfg.Preview = false
	post(s.appConfigure, cfg, "owner", false, 403)
	cfg.Params["prowlarr"] = "hermes-a"
	post(s.appConfigure, cfg, "owner", true, 400)
	for _, act := range []string{apps.ActUninstall, apps.ActPurge} {
		_, err := s.planAppAction(context.Background(), testOwner, appActionBody{Action: act, Targets: []appTarget{{Host: "web-1", Instance: "prowlarr"}}})
		if err == nil || !strings.Contains(err.Error(), "独立搜索适配器") {
			t.Fatal("允许移除正在被引用的来源", err)
		}
	}
	in.Targets[0].Instance = "lookup-next"
	var out struct{ Requests []*kernel.Request }
	if err := json.Unmarshal([]byte(post(s.appInstall, in, "owner", true, 200)), &out); err != nil || len(out.Requests) != 1 {
		t.Fatal("未生成安装审批", err)
	}
	q := out.Requests[0]
	if q.State != kernel.StatePending || q.Input == nil || q.Input.Kind != "dotenv" || len(q.Input.Env) != 1 || q.Input.Env[0].Ref != "app/index-ref" {
		t.Fatal("未使用审批与密钥引用")
	}
}

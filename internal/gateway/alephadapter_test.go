package gateway

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
)

func TestAlephAdapterSource(t *testing.T) {
	digest := strings.Repeat("a", 64)
	rec := apps.Record{App: apps.SearchAdapter, Type: apps.TypeCompose, Instance: "lookup", Params: map[string]string{"grants": "books:" + digest}}
	source := hostApps{Host: "web-1", Installed: []installedView{{Installed: apps.Installed{Record: rec, Containers: []apps.Container{{Name: "lookup-search", State: "running"}, {Name: "lookup-relay", State: "running"}}}}}}
	in := alephResourcesBody{Host: "web-1", AlephResources: apps.AlephResources{Op: "connect", Instance: "hermes-a", AdapterHost: "web-1", Adapter: "lookup", Local: "lookup", Mode: "search"}}
	in.Secret = in.secretPrefix() + digest[:16]
	if in.adapterGrant(source) != digest {
		t.Fatal("同机搜索授权没有正确匹配")
	}
	for _, change := range []func(*installedView){
		func(x *installedView) { x.App = "aleph" },
		func(x *installedView) { x.MovedTo = "web-2" },
		func(x *installedView) { x.Containers = x.Containers[:1] },
		func(x *installedView) { x.Containers[0].State = "exited" },
		func(x *installedView) { x.Containers[1].State = "paused" },
		func(x *installedView) { x.Containers[1].Status = "Up 1 minute (unhealthy)" },
		func(x *installedView) { x.Containers[0].Status = "Up 2 minutes (unhealthy)" },
		func(x *installedView) { x.Containers[1].Status = "Up 1 second (health: starting)" },
		func(x *installedView) { x.Containers[0].Name = "other-search" },
		func(x *installedView) { x.Containers[1].Name = "lookup" },
		func(x *installedView) { x.Params = map[string]string{"grants": "other:" + strings.Repeat("b", 64)} },
		func(x *installedView) { x.Params = map[string]string{"grants": "one:" + digest + ",two:" + digest} },
	} {
		x := source.Installed[0]
		x.Containers = append([]apps.Container(nil), x.Containers...)
		change(&x)
		if in.adapterGrant(hostApps{Host: source.Host, Installed: []installedView{x}}) != "" {
			t.Fatal("误接入错误或停机的适配器或使用了无效授权")
		}
	}
}

func TestAlephAdapterApproval(t *testing.T) {
	s := memorySetup(t, "mem")
	newKey := func() (string, string) {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			t.Fatal(err)
		}
		k := "aleph_res_" + base64.RawURLEncoding.EncodeToString(b)
		return k, fmt.Sprintf("%x", sha256.Sum256([]byte(k)))
	}
	key, hash := newKey()
	key2, hash2 := newKey()
	const addr = "https://lookup.example.com"
	a, ok := s.apps.Get(apps.SearchAdapter)
	if !ok {
		t.Fatal("目录缺少独立搜索适配器")
	}
	vals, err := a.Values(map[string]string{"public_url": addr, "grants": "books:" + hash + ",films:" + hash2})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := a.PlanInstall("lookup", vals, map[string]string{"key": "test-ref"}, "")
	if err != nil {
		t.Fatal(err)
	}
	runApproved(t, s, "web-1", plan.Command)
	if err := s.cardSave(agentCard{V: 1, Host: "web-1", Kind: "hermes", Container: "hermes-a", Profile: "writer", botCard: botCard{Ready: true}}); err != nil {
		t.Fatal(err)
	}

	local := alephResourcesBody{Host: "web-1", Preview: true, AlephResources: apps.AlephResources{Op: "connect", Instance: "hermes-a", Profile: "writer", Local: "lookup", AdapterHost: "web-1", Adapter: "lookup", Mode: "search"}}
	remote := local
	remote.Host, remote.Instance, remote.Profile, remote.Local, remote.Endpoint = "web-2", "hermes-c", "", "", addr+"/agent-resources"
	local.Secret = local.secretPrefix() + hash[:16]
	remote.Secret = remote.secretPrefix() + hash2[:16]
	for ref, k := range map[string]string{local.Secret: key, remote.Secret: key2} {
		if err := s.Secrets.Put("app/"+ref, []byte(k)); err != nil {
			t.Fatal(err)
		}
	}
	post := func(in alephResourcesBody, want int) string {
		t.Helper()
		raw, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", "/api/v1/apps/aleph-resources", bytes.NewReader(raw))
		w := httptest.NewRecorder()
		s.appAlephResources(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, memorySession("owner", true))))
		got := w.Body.String()
		for _, bad := range []string{key, key2, hash, hash2} {
			if strings.Contains(got, bad) {
				t.Fatal("资源连接响应暴露密钥或完整摘要")
			}
		}
		if w.Code != want {
			t.Fatalf("希望 %d，得到 %d：%.140s", want, w.Code, got)
		}
		return got
	}
	for _, change := range []func(*alephResourcesBody){
		func(x *alephResourcesBody) { x.Mode = "confirm" },
		func(x *alephResourcesBody) { x.Mode = "auto" },
		func(x *alephResourcesBody) { x.Secret += "0" },
		func(x *alephResourcesBody) { x.Secret = x.secretPrefix() + hash[:15] },
		func(x *alephResourcesBody) { x.Secret = remote.Secret },
		func(x *alephResourcesBody) { x.Instance = "hermes-b"; x.Profile = "" },
		func(x *alephResourcesBody) { x.Profile = "" },
		func(x *alephResourcesBody) { x.AdapterHost = "web-2" },
		func(x *alephResourcesBody) { x.Adapter = "" },
		func(x *alephResourcesBody) { x.AdapterHost = "" },
		func(x *alephResourcesBody) { x.Adapter = "mem"; x.Local = "mem" },
		func(x *alephResourcesBody) { x.Local = ""; x.Endpoint = remote.Endpoint },
	} {
		x := local
		change(&x)
		post(x, 400)
	}
	x := remote
	x.Adapter, x.AdapterHost = "", ""
	post(x, 400)
	for _, v := range []struct{ host, instance string }{{"web-1", "lookup-next"}, {"web-3", "lookup"}, {"", ""}} {
		x.AdapterHost, x.Adapter = v.host, v.instance
		if x.secretPrefix() == remote.secretPrefix() {
			t.Fatal("同一地址的不同适配器和直连 Aleph 不应共用凭据")
		}
	}
	x = remote
	x.AdapterHost = "missing"
	post(x, 404)
	x = remote
	x.Endpoint = "https://other.example.com/agent-resources"
	x.Secret = x.secretPrefix() + hash2[:16]
	if err := s.Secrets.Put("app/"+x.Secret, []byte(key2)); err != nil {
		t.Fatal(err)
	}
	post(x, 400)
	for _, in := range []alephResourcesBody{remote, local} {
		preview := post(in, 200)
		if (in.Local != "") != strings.Contains(preview, "peer=lookup-relay") || (in.Endpoint != "") != strings.Contains(preview, remote.Endpoint) {
			t.Fatal("同机和跨主机的连接地址或网络不正确")
		}
		in.Preview = false
		var out struct{ Requests []*kernel.Request }
		if err := json.Unmarshal([]byte(post(in, 200)), &out); err != nil || len(out.Requests) != 1 {
			t.Fatal("没有生成单独的连接审批")
		}
		q := out.Requests[0]
		if q.State != kernel.StatePending || q.Input == nil || q.Input.Kind != "secret" || q.Input.Ref != "app/"+in.Secret {
			t.Fatal("连接审批没有绑定对应助手的密钥引用")
		}
		post(in, 409)
	}
}

func TestAlephAdapterPending(t *testing.T) {
	s := memorySetup(t, "mem")
	// 模拟适配器安装后索引源被删除，纯撤权仍应能提交，其他配置变更不能。
	installAs(t, s, "web-1", apps.SearchAdapter, "lookup-next")
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		t.Fatal(err)
	}
	key := "aleph_res_" + base64.RawURLEncoding.EncodeToString(buf)
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(key)))
	a, _ := s.apps.Get(apps.SearchAdapter)
	const addr = "https://adapter.example.com"
	vals, err := a.Values(map[string]string{"public_url": addr, "grants": "books:" + hash})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := a.PlanInstall("lookup", vals, map[string]string{"key": "test-ref"}, "")
	if err != nil {
		t.Fatal(err)
	}
	runApproved(t, s, "web-1", plan.Command)
	in := alephResourcesBody{Host: "web-2", AlephResources: apps.AlephResources{Instance: "hermes-c", Op: "connect", Mode: "search", Endpoint: addr + "/agent-resources", AdapterHost: "web-1", Adapter: "lookup"}}
	in.Secret = in.secretPrefix() + hash[:16]
	if err := s.Secrets.Put("app/"+in.Secret, []byte(key)); err != nil {
		t.Fatal(err)
	}
	post := func(fn http.HandlerFunc, body any, want int) string {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", "/", bytes.NewReader(raw))
		w := httptest.NewRecorder()
		fn(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, memorySession("owner", true))))
		if w.Code != want {
			t.Fatalf("操作 %T 预期 %d，得到 %d", body, want, w.Code)
		}
		if want != 200 {
			return ""
		}
		var reply struct{ Requests []*kernel.Request }
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || len(reply.Requests) != 1 || reply.Requests[0].State != kernel.StatePending {
			t.Fatal("应进入待审批状态")
		}
		return reply.Requests[0].ID
	}
	deny := func(id string) {
		t.Helper()
		if _, err := s.Kernel.Deny(context.Background(), id, testOwner, "测试撤回"); err != nil {
			t.Fatal(err)
		}
	}
	cfg := appConfigureBody{Host: "web-1", Instance: "lookup", Params: map[string]string{"grants": ""}}
	post(s.appConfigure, appConfigureBody{Host: "web-1", Instance: "lookup", Params: map[string]string{"port": "8777"}}, 400)
	act := appActionBody{Action: apps.ActRestart, Targets: []appTarget{{Host: "web-1", Instance: "lookup"}}}
	other := appActionBody{Action: apps.ActStop, Targets: []appTarget{{Host: "web-1", Instance: "lookup-next"}}}
	pending := post(s.appAlephResources, in, 200)
	post(s.appConfigure, cfg, 409)
	for _, op := range []string{apps.ActStart, apps.ActStop, apps.ActRestart, apps.ActUninstall} {
		act.Action = op
		post(s.appAction, act, 409)
	}
	deny(post(s.appAction, other, 200))
	deny(pending)
	for _, op := range []string{apps.ActStop, apps.ActRestart} {
		act.Action = op
		pending = post(s.appAction, act, 200)
		post(s.appAlephResources, in, 409)
		deny(pending)
	}
	pending = post(s.appConfigure, cfg, 200)
	post(s.appAlephResources, in, 409)
	deny(pending)
	deny(post(s.appAlephResources, in, 200))

	// 正在提交还没有进入审批列表时，也只能有一侧成功。失败时不能留下另一台主机的占用。
	w := httptest.NewRecorder()
	release := s.reserveResources(w, act.Targets, false)
	if release == nil {
		t.Fatal("已撤回的操作遗留占用")
	}
	post(s.appAlephResources, in, 409)
	deny(post(s.appAction, other, 200))
	release()
	deny(post(s.appAlephResources, in, 200))
}

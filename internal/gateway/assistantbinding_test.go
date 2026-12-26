package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/netcfg"
)

func TestAssistantBindingGateway(t *testing.T) {
	s := memorySetup(t, "mem")
	installAs(t, s, "web-1", "aleph", "catalog")
	installAs(t, s, "web-2", "aleph", "catalog")
	secret := randomHex(32)
	if err := s.Secrets.Put("app/test-ref", []byte(secret)); err != nil {
		t.Fatal(err)
	}
	call := func(role string, fresh bool, path string, body *bindingBody, want int) []byte {
		t.Helper()
		method := "GET"
		if body != nil {
			method = "POST"
		}
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/api/v1/apps/assistant-binding"+path, bytes.NewReader(data))
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, memorySession(role, fresh)))
		w := httptest.NewRecorder()
		if body == nil {
			s.assistantBinding(w, r)
		} else {
			s.assistantBindingSet(w, r)
		}
		if strings.Contains(w.Body.String(), secret) {
			t.Fatal("响应泄露接口密钥")
		}
		if w.Code != want {
			t.Fatalf("期望 %d，得到 %d %.180s", want, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	path := "?host=web-1&instance=hermes-a&hosts=web-2,web-1,web-1"
	call("viewer", true, path, nil, 403)
	var view bindingView
	if err := json.Unmarshal(call("owner", false, path, nil, 200), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Peers) != 2 || view.Peers[0].Host != "web-1" || view.Peers[0].Route != "docker" || view.Peers[0].Reason != "" || view.Peers[1].Host != "web-2" || view.Peers[1].Reason == "" {
		t.Fatalf("未区分同名实例或不可达主机 %+v", view)
	}
	in := bindingBody{appTarget: appTarget{"web-1", "hermes-a"}, PeerHost: "web-1", Peer: "catalog", Key: "test-ref", Op: "bind", Route: "docker", Preview: true}
	before := len(s.Kernel.List(0))
	call("viewer", true, "", &in, 403)
	for _, change := range []func(*bindingBody){
		func(x *bindingBody) { x.Key = "missing" },
		func(x *bindingBody) { x.Route = "https" },
		func(x *bindingBody) { x.AlephURL = "https://other.example.com" },
		func(x *bindingBody) { x.URL = "https://wrong.example.com" },
		func(x *bindingBody) { x.Peer = "hermes-b" },
		func(x *bindingBody) { x.PeerHost = "web-2" },
		func(x *bindingBody) { x.PeerHost = "unknown" },
		func(x *bindingBody) { x.Op = "unbind"; x.ID = randomHex(16); x.Key = "" },
		func(x *bindingBody) { x.Peer = "../catalog" },
	} {
		x := in
		change(&x)
		call("owner", true, "", &x, 400)
	}
	for i := 0; i < 2; i++ {
		var p struct{ Check memoryPreview }
		if err := json.Unmarshal(call("owner", false, "", &in, 200), &p); err != nil {
			t.Fatal(err)
		}
		steps := p.Check.Steps
		if len(steps) != 6 || p.Check.Level != risk.L3 || !strings.Contains(steps[0].Command, "compare_digest") || !strings.Contains(steps[1].Command, "-check-bind") || !strings.Contains(steps[2].Command, "hw-ab-") || !strings.Contains(steps[3].Command, "HERMES_ALEPH_BINDING") || !strings.Contains(steps[5].Undo, "-unbind-hermes") {
			t.Fatalf("预检、专网或回滚缺失，共 %d 步", len(steps))
		}
		in.Instance, in.Peer = in.Peer, in.Instance
	}
	if len(s.Kernel.List(0)) != before {
		t.Fatal("预览产生审批")
	}
	in.Preview = false
	call("ops", true, "", &in, 403)
	var result struct{ Request *kernel.Request }
	if err := json.Unmarshal(call("owner", false, "", &in, 200), &result); err != nil {
		t.Fatal(err)
	}
	q := result.Request
	if q == nil || q.State != kernel.StatePending || len(q.Targets) != 6 || !strings.HasPrefix(q.Snippet, bindingSource) || q.Level != risk.L3 || !touchesApp(q, "web-1", "catalog") || !touchesApp(q, "web-1", "hermes-a") {
		t.Fatal("应产生一份同时锁定两端的分步审批")
	}
	for i, step := range q.Targets {
		if i == 0 || i == 1 || i == 5 {
			if step.Input == nil || step.Input.Ref != "app/test-ref" || step.Input.Kind != "secret" {
				t.Fatal("密钥必须使用凭据引用")
			}
		} else if step.Input != nil {
			t.Fatal("不应将密钥交给编排命令")
		}
	}
	in.Instance, in.Peer = in.Peer, in.Instance
	call("owner", true, "", &in, 409)

	// 绑定和解绑都只在批准时验证。走实际审批处理函数，开发会话仅模拟已完成强验证。
	approve := func(role string, verified bool, digest, typed string, want int) {
		t.Helper()
		data, _ := json.Marshal(fields{"digest": digest, "typed": typed})
		r := httptest.NewRequest("POST", "/api/v1/requests/"+q.ID+"/approve", bytes.NewReader(data))
		r.SetPathValue("id", q.ID)
		w := httptest.NewRecorder()
		s.approve(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, memorySession(role, verified))))
		if w.Code != want {
			t.Fatalf("期望 %d，得到 %d %.180s", want, w.Code, w.Body.String())
		}
	}
	for _, op := range []string{"bind", "unbind"} {
		if op == "unbind" {
			in = bindingBody{appTarget: in.appTarget, PeerHost: in.PeerHost, Peer: in.Peer, ID: strings.TrimPrefix(q.Snippet, bindingSource), Op: op, Preview: true}
			var p struct{ Check memoryPreview }
			if err := json.Unmarshal(call("owner", false, "", &in, 200), &p); err != nil || p.Check.Level != risk.L3 {
				t.Fatal("解绑预览必须声明 L3", err)
			}
			in.Preview = false
			call("ops", true, "", &in, 403)
			result.Request = nil
			if err := json.Unmarshal(call("owner", false, "", &in, 200), &result); err != nil || result.Request == nil {
				t.Fatal("解绑应无需先验证就可提交待审批计划", err)
			}
			q = result.Request
		}
		approve("ops", true, q.Digest, q.Confirm, 403)
		approve("owner", false, q.Digest, q.Confirm, 428)
		approve("owner", true, "changed", q.Confirm, 409)
		approve("owner", true, q.Digest, "", 400)
		pending, err := s.Kernel.Get(q.ID)
		if err != nil || pending.State != kernel.StatePending || pending.Level != risk.L3 || len(pending.Approvals) != 0 {
			t.Fatal("现场确认前不能放行", err)
		}
		for _, st := range pending.Targets {
			if st.StartedAt != nil || st.State != "waiting" || st.Level != risk.L3 {
				t.Fatal("未批准的步骤不应执行或降级")
			}
		}
		approve("owner", true, q.Digest, q.Confirm, 200)
		done := waitState(t, s, q.ID, kernel.StateDone)
		if len(done.Approvals) != 1 || !done.Approvals[0].DevBypass {
			t.Fatal("每份计划应只有一次批准，且保留验证来源")
		}
	}
}

func TestAssistantBindingRoute(t *testing.T) {
	s := memorySetup(t, "mem")
	installAs(t, s, "web-2", "aleph", "catalog")
	a := bindingEnd{"web-2", installedOf(t, s, "web-2", "catalog")}
	h := bindingEnd{"web-1", installedOf(t, s, "web-1", "hermes-a")}
	ip := func(n byte) string { return netip.AddrFrom4([4]byte{100, 64, 0, n}).String() }
	x, y := &netcfg.Status{}, &netcfg.Status{}
	x.Tailscale = netcfg.Tailscale{State: "Running", Tailnet: "example.com", IPs: []string{ip(1)}}
	y.Tailscale = netcfg.Tailscale{State: "Running", Tailnet: "example.com", IPs: []string{ip(2)}}
	st := map[string]*netcfg.Status{a.host: x, h.host: y}
	id := randomHex(16)
	b, route, reason := bindingRoute(a, h, st, id)
	if route != "tunnel" || reason != "" || b.AlephURL != "http://"+ip(1)+":8660" || b.HermesURL != "http://"+ip(2)+":8642" {
		t.Fatalf("隧道地址选择有误 %+v %s", b, reason)
	}
	p, err := s.assistantSteps(a, h, b, "test-ref", false)
	if err != nil || p.Steps[0].Host != h.host || p.Steps[1].Host != a.host || p.Steps[2].Host != a.host || p.Steps[3].Host != h.host {
		t.Fatalf("跨主机计划有误 %v", err)
	}
	y.Tailscale.Tailnet = "other.example.com"
	if _, _, reason = bindingRoute(a, h, st, id); reason == "" {
		t.Fatal("不同网络不能直连")
	}
	a.Params["public_url"] = "https://catalog.example.com"
	y.Sites = []netcfg.Site{{Kind: "proxy", Address: "panel.example.com", Target: "127.0.0.1:9120", TLS: "auto"}}
	if _, route, reason = bindingRoute(a, h, st, id); route != "manual" || reason != "" {
		t.Fatal("不能把控制台当成接口")
	}
	y.Sites = append(y.Sites, netcfg.Site{Kind: "proxy", Address: "api.example.com", Target: "127.0.0.1:8642", TLS: "le"})
	if b, route, _ = bindingRoute(a, h, st, id); route != "https" || b.HermesURL != "https://api.example.com" {
		t.Fatal("没有匹配到唯一接口反代")
	}
	h.Params["aleph_url"] = "https://other.example.com"
	if _, _, reason = bindingRoute(a, h, st, id); reason == "" {
		t.Fatal("不能覆盖原有的信任地址")
	}
	h.Params["aleph_url"] = a.Params["public_url"]
	if b, _, reason = bindingRoute(a, h, st, id); reason != "" || b.AlephURL != h.Params["aleph_url"] {
		t.Fatal("同一个手工地址应保留")
	}
	a.Binding, h.Binding = &b, &b
	p, err = s.assistantSteps(a, h, b, "", false)
	if err != nil || len(p.Steps) != 4 || p.Steps[1].Host != h.host || !strings.Contains(p.Steps[0].Command, "-check-bind -unbind-hermes") || !strings.Contains(p.Steps[3].Command, b.ID) {
		t.Fatalf("解绑顺序或身份错误 %v", err)
	}
	for _, step := range p.Steps {
		if step.Input != nil {
			t.Fatal("解除时不需要密钥")
		}
	}
}

func TestAssistantBindingKeyRefs(t *testing.T) {
	req := func(host, ref string) *kernel.Request {
		return &kernel.Request{Snippet: "app:hermes-docker@1", Input: &kernel.Input{Kind: "dotenv", Label: "hermes-a/.env", Env: []kernel.EnvRef{{Env: "HERMES_API_KEY", Ref: "app/" + ref}}}, Targets: []*kernel.Target{{Host: host, State: "ok"}}}
	}
	failed := req("web-2", "first")
	failed.Targets[0].State = "failed"
	keys := bindingKeyRefs([]*kernel.Request{req("web-1", "removed"), failed, req("web-2", "second"), req("web-1", "first")}, map[string]bool{"first": true, "second": true})
	if keys[appTarget{"web-1", "hermes-a"}] != "" || keys[appTarget{"web-2", "hermes-a"}] != "second" {
		t.Fatal("不能串用同名实例、已删除或失败的密钥引用")
	}
}

func TestAssistantBindingTunnelPair(t *testing.T) {
	ip := func(n byte) string { return netip.AddrFrom4([4]byte{10, 0, 0, n}).String() }
	iface := func(src, dst byte, own, peer string) netcfg.WGIface {
		return netcfg.WGIface{Up: true, Address: ip(src) + "/24", PublicKey: own, Peers: []netcfg.WGPeer{{AllowedIPs: []string{ip(dst) + "/32"}, PublicKey: peer}}}
	}
	var x, y netcfg.Status
	x.WireGuard.Ifaces = []netcfg.WGIface{iface(1, 2, "first", "second"), iface(3, 4, "third", "fourth")}
	y.WireGuard.Ifaces = []netcfg.WGIface{iface(4, 3, "fourth", "third"), iface(2, 1, "second", "first")}
	if l, r := appTunnelPair(x, y, "", ""); l != ip(1) || r != ip(2) {
		t.Fatal("两端网卡顺序不同，不能拼接两条隧道")
	}
	if l, r := appTunnelPair(x, y, "", ip(4)); l != ip(3) || r != ip(4) {
		t.Fatal("应优先选用对端已经监听的同一条隧道")
	}
}

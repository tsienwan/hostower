package gateway

import (
	"context"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/netcfg"
)

func TestTunnelBetween(t *testing.T) {
	var a, e netcfg.Status
	a.WireGuard.Ifaces = []netcfg.WGIface{{Name: "wg0", Up: true, Address: "10.66.0.2/24", Peers: []netcfg.WGPeer{{AllowedIPs: []string{"10.66.0.1/32"}}}}} // hygiene:allow 隧道地址
	e.WireGuard.Ifaces = []netcfg.WGIface{{Name: "wg0", Up: true, Address: "10.66.0.1/24", Peers: []netcfg.WGPeer{{AllowedIPs: []string{"10.66.0.2/32"}}}}} // hygiene:allow 隧道地址
	if addr, via := tunnelBetween(a, e); addr != "10.66.0.2" || via != "wireguard" {                                                                        // hygiene:allow 隧道地址
		t.Errorf("应找到 WireGuard 里的地址，得到 %q %q", addr, via)
	}
	// 只有一边认对方不算。
	e.WireGuard.Ifaces[0].Peers = nil
	if addr, _ := tunnelBetween(a, e); addr != "" {
		t.Errorf("对端不互认时不该算连通：%q", addr)
	}
	// 网卡没在运行也不算。
	e.WireGuard.Ifaces[0].Peers = []netcfg.WGPeer{{AllowedIPs: []string{"10.66.0.0/24"}}} // hygiene:allow 隧道地址
	a.WireGuard.Ifaces[0].Up = false
	if addr, _ := tunnelBetween(a, e); addr != "" {
		t.Errorf("网卡没在运行时不该算连通：%q", addr)
	}
	// 退回 Tailscale：两边都连着才算。
	a.Tailscale.State, a.Tailscale.IPs = "Running", []string{"fd7a:115c:a1e0::2", "100.64.0.2"} // hygiene:allow Tailscale 的网段
	if addr, _ := tunnelBetween(a, e); addr != "" {
		t.Errorf("入口主机没连 Tailscale 时不该算连通：%q", addr)
	}
	e.Tailscale.State = "Running"
	if addr, via := tunnelBetween(a, e); addr != "100.64.0.2" || via != "tailscale" { // hygiene:allow Tailscale 的网段
		t.Errorf("应找到 Tailscale 里的 IPv4 地址，得到 %q %q", addr, via)
	}
}

func TestAppExposeChecks(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	inst := "uptime-kuma"
	installPlain(t, s, "web-1", inst)
	for _, c := range []struct {
		body appExposeBody
		want string
	}{
		{appExposeBody{Host: "web-1", Instance: inst, Entry: "web-1", Domain: "app.example.com", Mode: "preview"}, "别的主机"},
		{appExposeBody{Host: "web-1", Instance: inst, Entry: "web-2", Domain: "app.example.com:8443", Mode: "preview"}, "不带端口"},
		{appExposeBody{Host: "web-1", Instance: "nope", Entry: "web-2", Domain: "app.example.com", Mode: "preview"}, "没有实例"},
		{appExposeBody{Host: "web-1", Instance: inst, Entry: "web-2", Mode: "check"}, "还没有隧道"},
	} {
		if _, spec, err := s.planExpose(ctx, testOwner, c.body); err == nil || spec != nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v：应报 %q，得到 %v", c.body, c.want, err)
		}
	}
}

// 在模拟主机上走一遍：web-1 装应用，两台都加入 Tailscale，web-2 装 Caddy；预览、提交、批准，
// 之后 web-1 上的应用只在隧道地址上监听，web-2 上有转到这个地址的站点。
func TestAppExposeFlow(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	inst := "uptime-kuma"
	installPlain(t, s, "web-1", inst)
	for _, h := range []string{"web-1", "web-2"} {
		_, st, err := s.detect(ctx, testOwner, h)
		if err != nil {
			t.Fatal(err)
		}
		for _, act := range []string{"install", "up"} {
			if act == "up" {
				_, st, _ = s.detect(ctx, testOwner, h)
			}
			cmd, err := netcfg.TSCommand(st, netcfg.TSRequest{Action: act, Options: netcfg.TSOptions{Hostname: h, AcceptDNS: true}}, false)
			if err != nil {
				t.Skipf("%s 的模拟系统不支持一键装 Tailscale：%v", h, err)
			}
			runApproved(t, s, h, cmd)
		}
		if h == "web-2" && !st.Caddy.Installed {
			cmd, err := netcfg.CaddyInstallCommand(st)
			if err != nil {
				t.Skipf("web-2 的模拟系统不支持一键装 Caddy：%v", err)
			}
			runApproved(t, s, h, cmd)
		}
	}
	body := appExposeBody{Host: "web-1", Instance: inst, Entry: "web-2", Domain: "status.example.com", Mode: "check"}
	view, spec, err := s.planExpose(ctx, testOwner, body)
	if err != nil {
		t.Fatal(err)
	}
	if spec != nil || view.Via != "tailscale" || view.Tunnel == "" || view.Server != "caddy" || view.Port == 0 {
		t.Fatalf("检查结果不对：%+v", view)
	}
	body.Mode = "preview"
	view, spec, err = s.planExpose(ctx, testOwner, body)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Steps) != 2 || spec.Steps[0].Host != "web-1" || spec.Steps[1].Host != "web-2" || spec.Steps[0].Undo == "" || spec.Steps[1].Undo == "" {
		t.Fatalf("应有两步：改监听地址、加站点，各带回滚：%+v", spec.Steps)
	}
	if !strings.Contains(spec.Steps[1].Command, "reverse_proxy "+view.Tunnel+":") || !strings.Contains(spec.Steps[0].Command, view.Tunnel+":") {
		t.Errorf("站点应经隧道转到应用，应用应监听隧道地址")
	}
	if view.Level > 1 {
		t.Errorf("公开应用的等级应不高于 L1，得到 %s", view.Level)
	}
	r, err := s.Kernel.SubmitPlan(ctx, testOwner, *spec)
	if err != nil {
		t.Fatal(err)
	}
	if r.State == kernel.StatePending {
		if _, err := s.Kernel.Approve(ctx, r.ID, testOwner, kernel.Proof{Digest: r.Digest, Reauthed: true, Typed: r.Confirm}); err != nil {
			t.Fatal(err)
		}
	}
	waitState(t, s, r.ID, kernel.StateDone)
	if iv := installedOf(t, s, "web-1", inst); iv == nil || iv.Params["bind"] != view.Tunnel {
		t.Errorf("应用应改成监听隧道地址：%+v", iv)
	}
	_, st, _ := s.detect(ctx, testOwner, "web-2")
	found := false
	for _, x := range st.Sites {
		found = found || (x.Address == "status.example.com" && strings.HasPrefix(x.Target, view.Tunnel+":"))
	}
	if !found {
		t.Errorf("web-2 上应有转到隧道地址的站点：%+v", st.Sites)
	}
	// 再来一次：监听地址已经是隧道地址，只剩加站点（换个域名）。
	body.Domain = "status2.example.com"
	if _, spec, err = s.planExpose(ctx, testOwner, body); err != nil || len(spec.Steps) != 1 {
		t.Errorf("监听地址已经对了时只该有一步：%v %+v", err, spec)
	}
}

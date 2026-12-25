package gateway

import (
	"net/netip"
	"testing"

	"github.com/tsienwan/hostower/internal/netcfg"
)

// 没有握手数据不等于没有配置；直接核验两边网卡、公钥与实际匹配的路由。
func TestMemoryTunnelIdentity(t *testing.T) {
	ip := func(octet byte) string { return netip.AddrFrom4([4]byte{10, 0, 0, octet}).String() }
	side := func(self, peer byte, own, remote string) netcfg.Status {
		var s netcfg.Status
		s.WireGuard.Ifaces = []netcfg.WGIface{{Up: true, Address: ip(self) + "/24", PublicKey: own,
			Peers: []netcfg.WGPeer{{AllowedIPs: []string{ip(peer) + "/32"}, PublicKey: remote}}}}
		return s
	}
	a, b := side(1, 2, "one", "two"), side(2, 1, "two", "one")
	if appTunnel(a, b, "") != ip(1) {
		t.Fatal("相互配对才可发送凭据")
	}
	b.WireGuard.Ifaces[0].Peers[0].PublicKey = "other"
	if appTunnel(a, b, "") != "" {
		t.Fatal("IP 相同、公钥不对不能发密钥")
	}
	b = side(2, 1, "two", "one")
	b.WireGuard.Ifaces[0].Peers[0].AllowedIPs = []string{ip(0) + "/24"}
	b.WireGuard.Ifaces[0].Peers = append(b.WireGuard.Ifaces[0].Peers, netcfg.WGPeer{PublicKey: "other", AllowedIPs: []string{ip(1) + "/32"}})
	if appTunnel(a, b, ip(1)) != "" {
		t.Fatal("不能忽略指向其他对端的更具体路由")
	}
	a.WireGuard.Ifaces[0].Up = false
	ts := func(n byte) string { return netip.AddrFrom4([4]byte{100, 64, 0, n}).String() }
	a.Tailscale = netcfg.Tailscale{State: "Running", Tailnet: "example.com", IPs: []string{ts(1)}}
	b.Tailscale = netcfg.Tailscale{State: "Running", Tailnet: "other.example.com", IPs: []string{ts(2)}}
	if appTunnel(a, b, "") != "" {
		t.Fatal("不能只看两边都开了 Tailscale")
	}
	b.Tailscale.Tailnet = a.Tailscale.Tailnet
	if appTunnel(a, b, "") != ts(1) {
		t.Fatal("同一个 Tailscale 网络应能连接")
	}
	a.WireGuard = side(1, 2, "one", "two").WireGuard
	b.WireGuard = side(2, 1, "two", "one").WireGuard
	if appTunnel(a, b, ts(1)) != ts(1) || appTunnel(a, b, "") != ip(1) {
		t.Fatal("有多个隧道时，优先保留原监听地址")
	}
}

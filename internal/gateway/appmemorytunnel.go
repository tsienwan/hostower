package gateway

import (
	"net/netip"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/netcfg"
)

// 传送长期记忆密钥前必须能确认隧道对端。仅有可路由地址、默认路由或两台机器各自
// 登录了 Tailscale 都不够。优先沿用现有监听地址，避免多块网卡时改断已有连接。
func appTunnel(a, b netcfg.Status, prefer string) string {
	src, _ := appTunnelPair(a, b, prefer, "")
	return src
}

// 从同一对已验证的接口取两个地址，避免两边网卡枚举顺序相反时混用不同隧道。
func appTunnelPair(a, b netcfg.Status, prefer, remotePrefer string) (string, string) {
	private := func(ip netip.Addr) bool {
		return ip.Is4() && (ip.IsPrivate() || netcfg.InTailnet(ip.String())) && apps.ValidBind(ip.String())
	}
	peer := func(links []netcfg.WGPeer, ip netip.Addr, key string) bool {
		best, found := -1, ""
		for _, p := range links {
			for _, allowed := range p.AllowedIPs {
				prefix, err := netip.ParsePrefix(allowed)
				if err != nil || !prefix.Contains(ip) || prefix.Bits() < best {
					continue
				}
				if best == prefix.Bits() && found != p.PublicKey {
					found = ""
					continue
				}
				best, found = prefix.Bits(), p.PublicKey
			}
		}
		return found != "" && found == key
	}
	var local, remote string
	best := -1
	consider := func(src, dst string) {
		score := 0
		if src == prefer {
			score++
		}
		if dst == remotePrefer {
			score++
		}
		if score > best {
			best, local, remote = score, src, dst
		}
	}
	for _, x := range a.WireGuard.Ifaces {
		src, err := netip.ParsePrefix(x.Address)
		if !x.Up || err != nil || !private(src.Addr()) || x.PublicKey == "" {
			continue
		}
		for _, y := range b.WireGuard.Ifaces {
			dst, err := netip.ParsePrefix(y.Address)
			if !y.Up || err != nil || !private(dst.Addr()) || y.PublicKey == "" || src.Addr() == dst.Addr() || x.PublicKey == y.PublicKey ||
				!peer(x.Peers, dst.Addr(), y.PublicKey) || !peer(y.Peers, src.Addr(), x.PublicKey) {
				continue
			}
			consider(src.Addr().String(), dst.Addr().String())
		}
	}
	x, y := a.Tailscale, b.Tailscale
	if x.State == "Running" && y.State == "Running" && x.Tailnet != "" && x.Tailnet == y.Tailnet {
		for _, src := range x.IPs {
			if !netcfg.InTailnet(src) || !apps.ValidBind(src) {
				continue
			}
			for _, dst := range y.IPs {
				if src != dst && netcfg.InTailnet(dst) && apps.ValidBind(dst) {
					consider(src, dst)
				}
			}
		}
	}
	return local, remote
}

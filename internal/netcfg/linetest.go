package netcfg

import (
	"errors"
	"net/netip"
	"strings"

	"github.com/tsienwan/hostower/internal/snippet"
)

// 线路测试：从一台主机分别经 IPv4、IPv6 和 WireGuard 隧道 ping 另一台主机，比较延迟、抖动和丢包，
// 用来决定两台主机连 WireGuard 时用哪种地址。只读（ping 是 L0），不用批准就执行。

// virtualIfacePrefixes 是隧道、容器这类虚拟网卡的名字前缀：它们上面的地址不算这台主机的公网地址。
var virtualIfacePrefixes = []string{"wg", "tailscale", "docker", "br-", "veth", "cni", "flannel", "cali", "virbr", "lo"}

// parsePublicAddrs 从 `ip -o addr show scope global` 的输出里挑出公网地址：
// 跳过虚拟网卡、私有地址（10/8、172.16/12、192.168/16、100.64/10、fc00::/7）和链路本地地址，去重，IPv4 在前。
func parsePublicAddrs(lines []string) []string {
	var v4, v6 []string
	seen := map[string]bool{}
	cgnat := netip.MustParsePrefix("100.64.0.0/10") // hygiene:allow：运营商级 NAT 的固定网段
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) < 4 || (f[2] != "inet" && f[2] != "inet6") {
			continue
		}
		virtual := false
		for _, p := range virtualIfacePrefixes {
			if strings.HasPrefix(f[1], p) {
				virtual = true
			}
		}
		pf, err := netip.ParsePrefix(f[3])
		if virtual || err != nil {
			continue
		}
		a := pf.Addr()
		if a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || cgnat.Contains(a) || seen[a.String()] {
			continue
		}
		seen[a.String()] = true
		if a.Is4() {
			v4 = append(v4, a.String())
		} else {
			v6 = append(v6, a.String())
		}
	}
	return append(v4, v6...)
}

// LineTarget 是线路测试的一个目标：Via 是 ipv4、ipv6 或 tunnel（WireGuard 隧道地址）。
type LineTarget struct {
	Via  string `json:"via"`
	Addr string `json:"addr"`
}

// LineTestCommand 渲染线路测试：对每个目标 ping 20 次（间隔 0.2 秒），只留下统计的两行。
// 每段输出以 “== linetest <via> <地址>” 开头，页面据此解析。
func LineTestCommand(targets []LineTarget) (string, error) {
	if len(targets) == 0 || len(targets) > 6 {
		return "", errors.New("要测 1 到 6 个地址")
	}
	var b strings.Builder
	for _, t := range targets {
		a, err := netip.ParseAddr(strings.Trim(strings.TrimSpace(t.Addr), "[]"))
		if err != nil || a.Zone() != "" {
			return "", errors.New("线路测试的地址 " + t.Addr + " 不是 IP 地址")
		}
		fam := "-4"
		switch t.Via {
		case "ipv4", "ipv6", "tunnel":
		default:
			return "", errors.New("线路只能是 IPv4、IPv6 或隧道")
		}
		if a.Is6() {
			fam = "-6"
		}
		if (t.Via == "ipv4" && !a.Is4()) || (t.Via == "ipv6" && !a.Is6()) {
			return "", errors.New("地址 " + a.String() + " 和线路类型对不上")
		}
		b.WriteString("echo " + snippet.Quote("== linetest "+t.Via+" "+a.String()) + "; ")
		b.WriteString("ping " + fam + " -n -c 20 -i 0.2 -W 1 " + snippet.Quote(a.String()) + " 2>&1 | tail -n 2; ")
	}
	b.WriteString("echo '== end'")
	return b.String(), nil
}

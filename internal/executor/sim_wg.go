package executor

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/inventory"
)

// 模拟主机上的 WireGuard：记住 Hostower 写的说明文件和哪些网卡在运行，好在开发模式里演示“网络”页的 WireGuard 卡片。
// 公钥按主机名和网卡名派生，两台模拟主机连起来以后，对端的公钥就是对方网卡的公钥。

var (
	simWGMetaRe = regexp.MustCompile(`cat > /etc/wireguard/([A-Za-z0-9_=+.-]+)\.hostower'`)
	simWGUpRe   = regexp.MustCompile(`then systemctl enable --now wg-quick@([A-Za-z0-9_=+.-]+);`)
	simWGDownRe = regexp.MustCompile(`then systemctl disable --now wg-quick@([A-Za-z0-9_=+.-]+);`)
	simWGRmRe   = regexp.MustCompile(`then rm -f /etc/wireguard/([A-Za-z0-9_=+.-]+)\.conf `)
	simWGPubRe  = regexp.MustCompile(`then wg show ([A-Za-z0-9_=+.-]+) public-key;`)
)

func simWGKey(host, iface string) string {
	sum := sha256.Sum256([]byte("hostower-sim-wg/" + host + "/" + iface))
	return base64.StdEncoding.EncodeToString(sum[:])
}

// simWGIsCmd 认出“网络”页 WireGuard 卡片的命令。
func simWGIsCmd(cmd string) bool {
	return strings.Contains(cmd, "wireguard") || strings.Contains(cmd, "wg-quick")
}

func (n *simNet) wgCommand(h inventory.Host, cmd string, say func(...string)) {
	if n.wgMeta == nil {
		n.wgMeta, n.wgUp = map[string]string{}, map[string]bool{}
	}
	if strings.Contains(cmd, "install -y -q wireguard-tools") {
		n.wg = true
		say("Setting up wireguard-tools (1.0.20210914-1) ...")
	}
	for _, m := range simWGMetaRe.FindAllStringSubmatchIndex(cmd, -1) {
		name := cmd[m[2]:m[3]]
		rest := cmd[m[1]:]
		if i := strings.IndexByte(rest, '\n'); i >= 0 {
			body := rest[i+1:]
			if j := strings.Index(body, "HOSTOWER_EOF"); j >= 0 {
				n.wgMeta[name] = body[:j]
			}
		}
	}
	for _, m := range simWGRmRe.FindAllStringSubmatch(cmd, -1) {
		delete(n.wgMeta, m[1])
	}
	for _, m := range simWGDownRe.FindAllStringSubmatch(cmd, -1) {
		n.wgUp[m[1]] = false
		say("Removed /etc/systemd/system/multi-user.target.wants/wg-quick@" + m[1] + ".service.")
	}
	for _, m := range simWGUpRe.FindAllStringSubmatch(cmd, -1) {
		n.wgUp[m[1]] = true
		say("Created symlink /etc/systemd/system/multi-user.target.wants/wg-quick@"+m[1]+".service → /lib/systemd/system/wg-quick@.service.",
			"[#] ip link add "+m[1]+" type wireguard", "[#] wg setconf "+m[1]+" /dev/fd/63", "[#] ip link set mtu 1420 up dev "+m[1],
			"[#] wg set "+m[1]+" private-key /etc/wireguard/"+m[1]+".key")
	}
	for _, m := range simWGPubRe.FindAllStringSubmatch(cmd, -1) {
		say(simWGKey(h.Name, m[1]))
	}
	if strings.Contains(cmd, "remove -y -q wireguard-tools") {
		n.wg, n.wgUp = false, map[string]bool{}
		say("Removing wireguard-tools (1.0.20210914-1) ...")
	}
	if strings.Contains(cmd, "then rm -rf /etc/wireguard;") {
		n.wgMeta = map[string]string{}
	}
}

// wgDetect 是检测脚本里 WireGuard 那几段的模拟输出。
func (n *simNet) wgDetect(h inventory.Host) []string {
	type peer struct{ key, ips, ep, ka string }
	type iface struct {
		addr, port string
		peers      []peer
	}
	ifs := map[string]iface{}
	out := []string{"== wg-ls"}
	for _, name := range sortedNames(n.wgMeta) {
		out = append(out, name+".conf", name+".hostower", name+".key")
		var i iface
		for _, l := range strings.Split(n.wgMeta[name], "\n") {
			f := strings.Fields(l)
			switch {
			case len(f) == 2 && f[0] == "address":
				i.addr = f[1]
			case len(f) == 2 && f[0] == "port":
				i.port = f[1]
			case len(f) == 6 && f[0] == "peer":
				i.peers = append(i.peers, peer{f[1], strings.ReplaceAll(f[2], ",", " "), f[3], f[4]})
			}
		}
		ifs[name] = i
	}
	out = append(out, "== wg-meta")
	for _, name := range sortedNames(n.wgMeta) {
		out = append(out, strings.Split(strings.TrimRight(n.wgMeta[name], "\n"), "\n")...)
	}
	up := []string{}
	for _, name := range sortedNames(ifs) {
		if n.wg && n.wgUp[name] {
			up = append(up, name)
		}
	}
	sec := func(title string, line func(name string, i iface) []string) {
		out = append(out, "== "+title)
		for _, name := range up {
			out = append(out, line(name, ifs[name])...)
		}
	}
	idx := 5
	sec("wg-addr", func(name string, i iface) []string {
		idx++
		return []string{fmt.Sprintf("%d: %s    inet %s scope global %s\\       valid_lft forever preferred_lft forever", idx, name, i.addr, name)}
	})
	sec("wg-pub", func(name string, _ iface) []string { return []string{name + "\t" + simWGKey(h.Name, name)} })
	sec("wg-port", func(name string, i iface) []string { return []string{name + "\t" + i.port} })
	each := func(f func(name string, p peer) string) func(string, iface) []string {
		return func(name string, i iface) []string {
			var o []string
			for _, p := range i.peers {
				o = append(o, f(name, p))
			}
			return o
		}
	}
	now := time.Now().Unix()
	sec("wg-ips", each(func(name string, p peer) string { return name + "\t" + p.key + "\t" + p.ips }))
	sec("wg-ep", each(func(name string, p peer) string {
		if p.ep == "-" {
			return name + "\t" + p.key + "\t(none)"
		}
		return name + "\t" + p.key + "\t" + p.ep
	}))
	// 带保活的对端（主机之间）算连上了：几十秒前握过手，收发了一些流量；不带保活的（等对方来连的设备）还没握过手。
	sec("wg-hs", each(func(name string, p peer) string {
		if p.ka == "0" {
			return name + "\t" + p.key + "\t0"
		}
		return fmt.Sprintf("%s\t%s\t%d", name, p.key, now-37)
	}))
	sec("wg-tx", each(func(name string, p peer) string {
		if p.ka == "0" {
			return name + "\t" + p.key + "\t0\t0"
		}
		return fmt.Sprintf("%s\t%s\t%d\t%d", name, p.key, 18_432_000+len(p.key)*1000, 7_340_000+len(p.ips)*1000)
	}))
	sec("wg-ka", each(func(name string, p peer) string {
		if p.ka == "0" {
			return name + "\t" + p.key + "\toff"
		}
		return name + "\t" + p.key + "\t" + p.ka
	}))
	out = append(out, "== wg-wants")
	for _, name := range up {
		out = append(out, "wg-quick@"+name+".service")
	}
	return out
}

// simAddrs 是检测脚本里 “== addrs” 那段的模拟输出：主机地址是 IPv4 时给它配一个同尾号的 IPv6，再加上 docker0 的私有地址（不算公网）。
func simAddrs(h inventory.Host) []string {
	out := []string{"== addrs"}
	ip := net.ParseIP(h.Addr)
	if ip == nil || ip.To4() == nil {
		return out
	}
	last := ip.To4()[3]
	return append(out,
		fmt.Sprintf("2: eth0    inet %s/24 brd %d.%d.%d.255 scope global eth0\\       valid_lft forever preferred_lft forever", h.Addr, ip.To4()[0], ip.To4()[1], ip.To4()[2]),
		fmt.Sprintf("2: eth0    inet6 2001:db8::%d/64 scope global \\       valid_lft forever preferred_lft forever", last),
		"3: docker0    inet 172.17.0.1/16 brd 172.17.255.255 scope global docker0\\       valid_lft forever preferred_lft forever") // hygiene:allow：Docker 默认网桥的私有地址，用来演示它不算公网地址
}

var simLineRe = regexp.MustCompile(`echo '== linetest (ipv4|ipv6|tunnel) ([0-9a-fA-F.:]+)'`)

// simLineTest 模拟线路测试：IPv6 比 IPv4 快一些、稳一些，隧道比最快的那条再慢一点点（加解密的开销）。按地址给一点固定的差别。
func simLineTest(cmd string) []string {
	var out []string
	fastest := 0.0 // 直连里最快的那条；隧道排在最后，在它上面加一点
	for _, m := range simLineRe.FindAllStringSubmatch(cmd, -1) {
		seed := 0
		for _, c := range m[2] {
			seed += int(c)
		}
		avg, mdev, loss := 38.0+float64(seed%7), 2.4, 5
		switch m[1] {
		case "ipv6":
			avg, mdev, loss = 31.0+float64(seed%5), 0.9, 0
		case "tunnel":
			avg, mdev, loss = fastest+0.8, 1.0, 0
		}
		if m[1] != "tunnel" && (fastest == 0 || avg < fastest) {
			fastest = avg
		}
		recv := 20 - 20*loss/100
		out = append(out, "== linetest "+m[1]+" "+m[2],
			fmt.Sprintf("20 packets transmitted, %d received, %d%% packet loss, time 3812ms", recv, loss),
			fmt.Sprintf("rtt min/avg/max/mdev = %.3f/%.3f/%.3f/%.3f ms", avg-mdev*1.5, avg, avg+mdev*3, mdev))
	}
	return append(out, "== end")
}

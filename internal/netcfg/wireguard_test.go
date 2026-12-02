package netcfg

import (
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func wgKey(c string) string { return strings.Repeat(c, 43) + "=" }

const wgOut = "== os\nID=debian\n== uid\n0\n== has\nwg\napt-get\nufw\n== ufw\nStatus: active\n" +
	"== wg-ls\nwg0.conf\nwg0.hostower\nwg0.key\nwg1.conf\nwg2.conf\n" +
	"== wg-meta\n# hostower-wg wg0 1\naddress 192.0.2.1/24\nport 51820\n" +
	"peer BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB= 192.0.2.2/32 198.51.100.7:51820 25 web-2\n" +
	"peer not-a-key 192.0.2.9/32 - 0 -\n" +
	"== wg-addr\n5: wg0    inet 192.0.2.1/24 scope global wg0\\       valid_lft forever preferred_lft forever\n" +
	"6: wg1    inet 198.51.100.1/24 scope global wg1\\       valid_lft forever preferred_lft forever\n" +
	"== wg-pub\nwg0\tAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\nwg1\tCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC=\n" +
	"== wg-port\nwg0\t51820\nwg1\t51821\n" +
	"== wg-ips\nwg0\tBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB=\t192.0.2.2/32\nwg0\tEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEE=\t192.0.2.5/32\n" +
	"wg1\tDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD=\t198.51.100.2/32 203.0.113.128/25\n" +
	"== wg-ep\nwg0\tBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB=\t198.51.100.7:51820\nwg1\tDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD=\t(none)\n" +
	"== wg-hs\nwg0\tBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB=\t1700000000\n" +
	"== wg-tx\nwg0\tBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB=\t100\t200\n" +
	"== wg-ka\nwg1\tDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD=\t25\n" +
	"== wg-wants\nwg-quick@wg0.service\nsshd.service\n== client\n203.0.113.9\n== end\n"

// 检测：Hostower 的网卡以说明文件为准，合上运行中的握手和流量；手写的网卡从 wg show 读；停着的手写网卡只认出名字。
func TestWireGuardDetect(t *testing.T) {
	st := Parse(wgOut, 0)
	w := st.WireGuard
	if !w.Installed || !w.Installable || len(w.Ifaces) != 3 {
		t.Fatalf("网卡数不对：%+v", w)
	}
	wg0, wg1, wg2 := w.Ifaces[0], w.Ifaces[1], w.Ifaces[2]
	if wg0.Name != "wg0" || !wg0.Managed || !wg0.Up || !wg0.Enabled || wg0.Address != "192.0.2.1/24" || wg0.Port != 51820 || wg0.PublicKey != wgKey("A") {
		t.Fatalf("wg0 不对：%+v", wg0)
	}
	if len(wg0.Peers) != 1 {
		t.Fatalf("wg0 只该有说明文件里合法的那个对端（运行中多出来的不算）：%+v", wg0.Peers)
	}
	p := wg0.Peers[0]
	if p.Name != "web-2" || p.Endpoint != "198.51.100.7:51820" || p.Keepalive != 25 || p.Handshake != 1700000000 || p.RX != 100 || p.TX != 200 || p.AllowedIPs[0] != "192.0.2.2/32" {
		t.Fatalf("wg0 的对端不对：%+v", p)
	}
	if wg1.Managed || !wg1.Up || wg1.Enabled || wg1.Address != "198.51.100.1/24" || wg1.Port != 51821 || len(wg1.Peers) != 1 ||
		len(wg1.Peers[0].AllowedIPs) != 2 || wg1.Peers[0].Endpoint != "" || wg1.Peers[0].Keepalive != 25 {
		t.Fatalf("手写的 wg1 不对：%+v", wg1)
	}
	if wg2.Managed || wg2.Up || !wg2.hasConf || len(wg2.Peers) != 0 {
		t.Fatalf("停着的 wg2 不对：%+v", wg2)
	}
	if wg0.Via || wg1.Via {
		t.Fatal("来源地址不在任何隧道里")
	}
	// 来源地址在 wg1 对端背后的子网里：Hostower 是经 wg1 连过来的。
	st = Parse(strings.Replace(wgOut, "== client\n203.0.113.9", "== client\n203.0.113.200", 1), 0)
	if !st.WireGuard.Ifaces[1].Via || st.WireGuard.Ifaces[0].Via {
		t.Fatalf("应该认出经 wg1 连过来：%+v", st.WireGuard.Ifaces)
	}
	if w := Parse("== os\nID=alpine\n== uid\n1000\n== has\n== end\n", 0).WireGuard; w.Installed || w.Installable || len(w.Ifaces) != 0 {
		t.Fatalf("没装时不应该有网卡：%+v", w)
	}
}

// 说明文件写出去再读回来，内容不变；配置里没有私钥，只有从密钥文件读的 PostUp。
func TestWireGuardMetaRoundTrip(t *testing.T) {
	i := WGIface{Name: "wg0", Managed: true, Address: "192.0.2.1/24", Port: 51820, Peers: []WGPeer{
		{PublicKey: wgKey("B"), AllowedIPs: []string{"192.0.2.2/32", "203.0.113.0/24"}, Endpoint: "web-2.example.com:51820", Keepalive: 25, Name: "web-2"},
		{PublicKey: wgKey("C"), AllowedIPs: []string{"192.0.2.3/32"}},
	}}
	got := parseMeta(strings.Split(i.meta(), "\n"))["wg0"]
	if got == nil || got.meta() != i.meta() {
		t.Fatalf("读回来不一样：\n%s\n%v", i.meta(), got)
	}
	c := i.conf()
	for _, w := range []string{"Address = 192.0.2.1/24", "ListenPort = 51820", "PostUp = wg set %i private-key /etc/wireguard/%i.key",
		"# web-2\nPublicKey = " + wgKey("B"), "AllowedIPs = 192.0.2.2/32, 203.0.113.0/24", "Endpoint = web-2.example.com:51820", "PersistentKeepalive = 25"} {
		if !strings.Contains(c, w) {
			t.Fatalf("配置里没有 %q：\n%s", w, c)
		}
	}
	if strings.Contains(c, "PrivateKey") {
		t.Fatal("配置里不能有私钥")
	}
}

// 改组网的操作都是 L2；校验不过的不渲染；会把自己断开的不渲染。
func TestWireGuardCommands(t *testing.T) {
	e := risk.New()
	st := Parse(wgOut, 0)
	l2 := func(what string, req WGRequest, want ...string) string {
		t.Helper()
		cmd, err := WGCommand(st, req)
		if err != nil {
			t.Fatalf("%s：%v", what, err)
		}
		for _, w := range want {
			if !strings.Contains(cmd, w) {
				t.Fatalf("%s：命令里没有 %q\n%s", what, w, cmd)
			}
		}
		if got := e.Classify(cmd); got.Level != risk.L2 {
			t.Fatalf("%s：应该是 L2，现在是 %s %+v\n%s", what, got.Level, got.Findings, cmd)
		}
		return cmd
	}
	bad := func(what string, s Status, req WGRequest) {
		t.Helper()
		if _, err := WGCommand(s, req); err == nil {
			t.Fatalf("%s：应该拒绝", what)
		}
	}
	cmd := l2("新建网卡", WGRequest{Action: "create", Iface: "wg3", Address: "2001:db8::1/64", Port: 51830, OpenPort: true},
		"wg genkey > /etc/wireguard/wg3.key", "cat > /etc/wireguard/wg3.conf", "cat > /etc/wireguard/wg3.hostower", "ufw allow 51830/udp",
		"systemctl enable --now wg-quick@wg3", "wg show wg3 public-key")
	if strings.Contains(cmd, "apt-get") {
		t.Fatal("装好了就不用再装")
	}
	fresh := Status{Root: true, Family: "debian"}
	l2c := func() string {
		c, err := WGCommand(fresh, WGRequest{Action: "create", Iface: "wg0", Address: "192.0.2.1/24", Port: 51820})
		if err != nil || !strings.Contains(c, "apt-get install -y -q wireguard-tools") || e.Classify(c).Level != risk.L2 {
			t.Fatalf("没装时新建要先装：%v\n%s", err, c)
		}
		return c
	}
	l2c()
	bad("网卡名重复", st, WGRequest{Action: "create", Iface: "wg1", Address: "2001:db8:1::1/64", Port: 51900})
	bad("网段重叠", st, WGRequest{Action: "create", Iface: "wg3", Address: "192.0.2.200/25", Port: 51900})
	bad("网段重叠（大网段包住已有的）", st, WGRequest{Action: "create", Iface: "wg3", Address: "198.51.100.200/16", Port: 51900})
	bad("端口重复", st, WGRequest{Action: "create", Iface: "wg3", Address: "2001:db8:1::1/64", Port: 51821})
	bad("网段本身的地址", st, WGRequest{Action: "create", Iface: "wg3", Address: "203.0.113.0/26", Port: 51900})
	bad("IPv6 网段本身的地址", st, WGRequest{Action: "create", Iface: "wg3", Address: "2001:db8:1::/64", Port: 51900})
	bad("网卡名不合法", st, WGRequest{Action: "create", Iface: "wg 3; reboot", Address: "2001:db8:1::1/64", Port: 51900})

	l2("添加对端", WGRequest{Action: "peer", Iface: "wg0", Peer: WGPeer{PublicKey: wgKey("F"), AllowedIPs: []string{"192.0.2.6/32", "203.0.113.0/25"}, Endpoint: "web-3.example.com:51820", Keepalive: 25, Name: "web-3"}},
		"peer "+wgKey("F")+" 192.0.2.6/32,203.0.113.0/25 web-3.example.com:51820 25 web-3",
		"wg set wg0 peer "+wgKey("F")+" allowed-ips 192.0.2.6/32,203.0.113.0/25 persistent-keepalive 25 endpoint web-3.example.com:51820",
		"ip route replace 203.0.113.0/25 dev wg0")
	cmd = l2("修改对端", WGRequest{Action: "peer", Iface: "wg0", Peer: WGPeer{PublicKey: wgKey("B"), AllowedIPs: []string{"192.0.2.2/32"}, Name: "web-2b"}}, "web-2b")
	if strings.Count(cmd, "\npeer ") != 1 {
		t.Fatalf("修改不应该多出一个对端：\n%s", cmd)
	}
	bad("公钥不对", st, WGRequest{Action: "peer", Iface: "wg0", Peer: WGPeer{PublicKey: "x", AllowedIPs: []string{"192.0.2.6/32"}}})
	bad("地址重叠", st, WGRequest{Action: "peer", Iface: "wg0", Peer: WGPeer{PublicKey: wgKey("F"), AllowedIPs: []string{"192.0.2.0/30"}}})
	bad("自己的公钥", st, WGRequest{Action: "peer", Iface: "wg0", Peer: WGPeer{PublicKey: wgKey("A"), AllowedIPs: []string{"192.0.2.6/32"}}})
	bad("手写网卡不能加对端", st, WGRequest{Action: "peer", Iface: "wg1", Peer: WGPeer{PublicKey: wgKey("F"), AllowedIPs: []string{"198.51.100.6/32"}}})
	bad("对方地址不合法", st, WGRequest{Action: "peer", Iface: "wg0", Peer: WGPeer{PublicKey: wgKey("F"), AllowedIPs: []string{"192.0.2.6/32"}, Endpoint: "x;reboot:1"}})
	l2("删除对端", WGRequest{Action: "unpeer", Iface: "wg0", Peer: WGPeer{PublicKey: wgKey("B")}}, "wg set wg0 peer "+wgKey("B")+" remove")
	l2("停用手写网卡", WGRequest{Action: "down", Iface: "wg1"}, "systemctl disable --now wg-quick@wg1", "wg-quick down wg1")
	l2("启用手写网卡", WGRequest{Action: "up", Iface: "wg2"}, "systemctl enable --now wg-quick@wg2")
	l2("给手动起来的网卡补上开机自启", WGRequest{Action: "up", Iface: "wg1"}, "systemctl enable wg-quick@wg1")
	bad("手写网卡不能删", st, WGRequest{Action: "delete", Iface: "wg1"})
	l2("删除网卡", WGRequest{Action: "delete", Iface: "wg0"}, "rm -f /etc/wireguard/wg0.conf /etc/wireguard/wg0.key /etc/wireguard/wg0.hostower")
	l2("卸载", WGRequest{Action: "uninstall"}, "wg-quick@wg0", "wg-quick@wg1", "apt-get remove -y -q wireguard-tools")
	l2("卸载并删配置", WGRequest{Action: "uninstall", Purge: true}, "rm -rf /etc/wireguard")

	// 经 wg1 连过来：wg1 停不得、卸载不得；wg0 照常。
	via := Parse(strings.Replace(wgOut, "== client\n203.0.113.9", "== client\n203.0.113.200", 1), 0)
	bad("停用自己经过的网卡", via, WGRequest{Action: "down", Iface: "wg1"})
	bad("卸载", via, WGRequest{Action: "uninstall"})
	if _, err := WGCommand(via, WGRequest{Action: "down", Iface: "wg0"}); err != nil {
		t.Fatalf("别的网卡照常能停：%v", err)
	}
	via0 := Parse(strings.Replace(wgOut, "== client\n203.0.113.9", "== client\n192.0.2.2", 1), 0)
	bad("删除自己经过的对端", via0, WGRequest{Action: "unpeer", Iface: "wg0", Peer: WGPeer{PublicKey: wgKey("B")}})
	bad("删除自己经过的网卡", via0, WGRequest{Action: "delete", Iface: "wg0"})
}

// 连接两台主机：对方的隧道地址收成 /32，没写端口时补上对方网卡的端口。
func TestPairPeer(t *testing.T) {
	other := WGIface{Name: "wg0", Address: "192.0.2.2/24", Port: 51820, PublicKey: wgKey("B")}
	p, err := PairPeer(other, "web-2", "198.51.100.7")
	if err != nil || p.AllowedIPs[0] != "192.0.2.2/32" || p.Endpoint != "198.51.100.7:51820" || p.Keepalive != 25 || p.Name != "web-2" {
		t.Fatalf("对端不对：%+v %v", p, err)
	}
	if p, _ = PairPeer(other, "web-2", ""); p.Endpoint != "" {
		t.Fatal("没给地址就等对方来连")
	}
	if _, err = PairPeer(WGIface{Name: "wg0", Address: "192.0.2.2/24"}, "web-2", ""); err == nil {
		t.Fatal("读不到公钥时应该拒绝")
	}
}

// 线路测试：只认 IP 地址，线路类型要和地址族对得上；整条命令是 L0。公网地址要跳过私有地址和虚拟网卡。
func TestLineTest(t *testing.T) {
	cmd, err := LineTestCommand([]LineTarget{{Via: "ipv4", Addr: "192.0.2.31"}, {Via: "ipv6", Addr: "[2001:db8::31]"}, {Via: "tunnel", Addr: "198.51.100.2"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"ping -4 -n -c 20 -i 0.2 -W 1 192.0.2.31 ", "ping -6 -n -c 20 -i 0.2 -W 1 2001:db8::31 ", "== linetest tunnel 198.51.100.2"} {
		if !strings.Contains(cmd, w) {
			t.Fatalf("命令里没有 %q\n%s", w, cmd)
		}
	}
	if got := risk.New().Classify(cmd); got.Level != risk.L0 {
		t.Fatalf("线路测试应该是 L0，现在是 %s", got.Level)
	}
	for _, bad := range [][]LineTarget{
		nil,
		{{Via: "ipv4", Addr: "example.com"}},
		{{Via: "ipv4", Addr: "2001:db8::1"}},
		{{Via: "ipv6", Addr: "192.0.2.1"}},
		{{Via: "icmp", Addr: "192.0.2.1"}},
		{{Via: "ipv4", Addr: "192.0.2.1; reboot"}},
	} {
		if _, err := LineTestCommand(bad); err == nil {
			t.Errorf("%v 应该被拒绝", bad)
		}
	}
	got := parsePublicAddrs([]string{
		"2: eth0    inet 192.0.2.30/24 brd 192.0.2.255 scope global eth0\\       valid_lft forever preferred_lft forever",
		"2: eth0    inet6 2001:db8::30/64 scope global \\       valid_lft forever preferred_lft forever",
		"2: eth0    inet6 fd00::30/64 scope global \\       valid_lft forever preferred_lft forever",
		"3: docker0    inet 172.17.0.1/16 brd 172.17.255.255 scope global docker0\\       valid_lft forever preferred_lft forever", // hygiene:allow：私有地址，测它会被去掉
		"4: ens4    inet 192.168.1.5/24 brd 192.168.1.255 scope global ens4\\       valid_lft forever preferred_lft forever",       // hygiene:allow：私有地址，测它会被去掉
		"5: wg0    inet 198.51.100.1/24 scope global wg0\\       valid_lft forever preferred_lft forever",
		"6: eth1    inet 192.0.2.30/24 scope global eth1\\       valid_lft forever preferred_lft forever",
	})
	if strings.Join(got, " ") != "192.0.2.30 2001:db8::30" {
		t.Fatalf("公网地址挑错了：%v", got)
	}
}

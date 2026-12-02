package netcfg

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/tsienwan/hostower/internal/snippet"
)

// ---------- WireGuard ----------
//
// WireGuard 在两台（或几台）主机之间搭一条加密的隧道，每台在隧道里有一个内网地址，互相访问不用把端口对公网开放。
// 和 Tailscale 一样，它决定这台主机能被谁连上：建网卡、加删对端、启停、卸载都是 L2，批准时要重新验证身份。
// 几条底线：
//   - 私钥只在主机上：建网卡时由主机自己生成，写进 /etc/wireguard/<网卡>.key（只有 root 能读），
//     配置里用 PostUp 让 wg 从这个文件读，私钥不出现在命令、输出、请求、审计和页面上。
//     /etc/wireguard 在判级里整个按凭据算（读就拒绝），只有 Hostower 写的 <网卡>.hostower 说明文件可以读：
//     里面只有地址、端口和对端的公钥、地址、名字。
//   - 只改自己建的网卡：主机上手写的网卡只显示状态、可以启停，配置不动。
//   - 不把自己断开：Hostower 就是经某个网卡连到这台主机的（来源地址在它的网段或对端地址里）时，不提供停用、删除和卸载。

// WGDir 是 WireGuard 配置的目录。
const WGDir = "/etc/wireguard"

// wgDetect 是检测脚本里 WireGuard 的部分（只读，L0）：说明文件、目录里的文件名、在运行的网卡和对端（不读私钥）、开机自启的网卡。
// /etc/wireguard 只有 root 能读：不是 root 时用免密 sudo。写成常量，和检测脚本的其余部分一起在测试里锁住等级。
const wgDetect = `echo '== wg-ls'; if [ "$(id -u)" = 0 ]; then ls -1 /etc/wireguard; else sudo -n ls -1 /etc/wireguard; fi 2>/dev/null; ` +
	`echo '== wg-meta'; if [ "$(id -u)" = 0 ]; then sh -c 'cat /etc/wireguard/*.hostower'; else sudo -n sh -c 'cat /etc/wireguard/*.hostower'; fi 2>/dev/null; ` +
	`echo '== wg-addr'; ip -o addr show type wireguard 2>/dev/null; ` +
	`echo '== wg-pub'; if [ "$(id -u)" = 0 ]; then wg show all public-key; else sudo -n wg show all public-key; fi 2>/dev/null; ` +
	`echo '== wg-port'; if [ "$(id -u)" = 0 ]; then wg show all listen-port; else sudo -n wg show all listen-port; fi 2>/dev/null; ` +
	`echo '== wg-ips'; if [ "$(id -u)" = 0 ]; then wg show all allowed-ips; else sudo -n wg show all allowed-ips; fi 2>/dev/null; ` +
	`echo '== wg-ep'; if [ "$(id -u)" = 0 ]; then wg show all endpoints; else sudo -n wg show all endpoints; fi 2>/dev/null; ` +
	`echo '== wg-hs'; if [ "$(id -u)" = 0 ]; then wg show all latest-handshakes; else sudo -n wg show all latest-handshakes; fi 2>/dev/null; ` +
	`echo '== wg-tx'; if [ "$(id -u)" = 0 ]; then wg show all transfer; else sudo -n wg show all transfer; fi 2>/dev/null; ` +
	`echo '== wg-ka'; if [ "$(id -u)" = 0 ]; then wg show all persistent-keepalive; else sudo -n wg show all persistent-keepalive; fi 2>/dev/null; ` +
	`echo '== wg-wants'; ls -1 /etc/systemd/system/multi-user.target.wants 2>/dev/null; `

// WGPeer 是一个对端。
type WGPeer struct {
	PublicKey  string   `json:"publicKey"`
	AllowedIPs []string `json:"allowedIps"`
	Endpoint   string   `json:"endpoint"`  // 对方的公网地址和端口；空表示等对方来连
	Keepalive  int      `json:"keepalive"` // 保活间隔（秒），0 表示不发
	Name       string   `json:"name"`      // Hostower 记下的名字（另一台主机的名字或自己起的名字）
	// 以下只在网卡运行时有：最近一次握手（Unix 秒，0 表示从没握过手）、收发的字节数。
	Handshake int64 `json:"handshake"`
	RX        int64 `json:"rx"`
	TX        int64 `json:"tx"`
}

// WGIface 是一块 WireGuard 网卡。
type WGIface struct {
	Name string `json:"name"`
	// Managed 表示这块网卡是 Hostower 建的（有说明文件）：只有它能在页面上加删对端、删除。
	Managed   bool     `json:"managed"`
	Address   string   `json:"address"` // 隧道里的地址，带前缀长度
	Port      int      `json:"port"`    // 监听的 UDP 端口，0 表示不知道
	PublicKey string   `json:"publicKey"`
	Up        bool     `json:"up"`      // 正在运行
	Enabled   bool     `json:"enabled"` // 开机自动启用（wg-quick@<网卡>）
	Peers     []WGPeer `json:"peers"`
	// Via 表示 Hostower 就是经这块网卡连到这台主机的：停用、删除会把自己断在外面。
	Via bool `json:"via"`
	// hasConf：/etc/wireguard 里有它的配置文件，可以用 wg-quick@ 启用。
	hasConf bool
}

// WireGuard 是 WireGuard 的现状。
type WireGuard struct {
	Installed   bool      `json:"installed"` // 有 wg 命令
	Installable bool      `json:"installable"`
	Ifaces      []WGIface `json:"ifaces"`
}

var (
	wgIfaceRe = regexp.MustCompile(`^[A-Za-z0-9_=+.-]{1,15}$`)
	wgNameRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
	wgHostRe  = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
)

func validIface(n string) bool { return wgIfaceRe.MatchString(n) && n != "." && n != ".." }

// ValidWGKey 校验 WireGuard 公钥：32 字节的 base64。
func ValidWGKey(k string) bool {
	b, err := base64.StdEncoding.DecodeString(k)
	return err == nil && len(b) == 32 && len(k) == 44
}

func wgPrefix(s string) (netip.Prefix, error) {
	p, err := netip.ParsePrefix(strings.TrimSpace(s))
	if err != nil {
		return p, fmt.Errorf("%q 不是带前缀长度的地址（例如 192.0.2.1/24）", s)
	}
	return p, nil
}

// wgEndpoint 校验并规整对方的地址：IP 或域名加端口。
func wgEndpoint(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	h, p, err := net.SplitHostPort(s)
	n, perr := strconv.Atoi(p)
	if err != nil || perr != nil || n < 1 || n > 65535 {
		return "", fmt.Errorf("对方地址 %q 要写成“地址:端口”，例如 203.0.113.5:51820", s)
	}
	if ip := net.ParseIP(h); ip != nil {
		return net.JoinHostPort(ip.String(), p), nil
	}
	if !wgHostRe.MatchString(h) {
		return "", fmt.Errorf("对方地址 %q 里的主机名不合法", s)
	}
	return net.JoinHostPort(strings.ToLower(h), p), nil
}

// normPeer 校验并规整一个对端。
func normPeer(p WGPeer) (WGPeer, error) {
	out := WGPeer{PublicKey: strings.TrimSpace(p.PublicKey), Keepalive: p.Keepalive, Name: strings.TrimSpace(p.Name)}
	if !ValidWGKey(out.PublicKey) {
		return out, errors.New("对端的公钥不对：应该是 44 个字符、以 = 结尾的一串（在对方设备上用 wg pubkey 得到）")
	}
	if out.Name != "" && !wgNameRe.MatchString(out.Name) {
		return out, errors.New("对端的名字只能用字母、数字、点、下划线和连字符，最长 63 个字符")
	}
	if out.Keepalive < 0 || out.Keepalive > 65535 {
		return out, errors.New("保活间隔要在 0 到 65535 秒之间")
	}
	if len(p.AllowedIPs) == 0 || len(p.AllowedIPs) > 32 {
		return out, errors.New("要填 1 到 32 个允许的地址（通常是对方在隧道里的地址，例如 192.0.2.2/32）")
	}
	seen := map[string]bool{}
	for _, a := range p.AllowedIPs {
		pf, err := wgPrefix(a)
		if err != nil {
			return out, err
		}
		s := pf.Masked().String()
		if !seen[s] {
			seen[s] = true
			out.AllowedIPs = append(out.AllowedIPs, s)
		}
	}
	ep, err := wgEndpoint(p.Endpoint)
	if err != nil {
		return out, err
	}
	out.Endpoint = ep
	return out, nil
}

// ---------- 说明文件 ----------
//
//	# hostower-wg <网卡> 1
//	address 192.0.2.1/24
//	port 51820
//	peer <公钥> <允许的地址,逗号分隔> <对方地址或 -> <保活秒数> <名字或 ->

func (i WGIface) meta() string {
	var b strings.Builder
	b.WriteString("# hostower-wg " + i.Name + " 1\naddress " + i.Address + "\nport " + strconv.Itoa(i.Port) + "\n")
	for _, p := range i.Peers {
		dash := func(s string) string {
			if s == "" {
				return "-"
			}
			return s
		}
		b.WriteString("peer " + p.PublicKey + " " + strings.Join(p.AllowedIPs, ",") + " " + dash(p.Endpoint) + " " +
			strconv.Itoa(p.Keepalive) + " " + dash(p.Name) + "\n")
	}
	return b.String()
}

// parseMeta 读说明文件（可能是几个文件接在一起）。读不懂的行跳过：这些值只用来显示和重写配置，重写前都会再校验一遍。
func parseMeta(lines []string) map[string]*WGIface {
	out := map[string]*WGIface{}
	var cur *WGIface
	for _, l := range lines {
		f := strings.Fields(l)
		switch {
		case len(f) == 4 && f[0] == "#" && f[1] == "hostower-wg" && validIface(f[2]) && f[3] == "1":
			cur = &WGIface{Name: f[2], Managed: true, Peers: []WGPeer{}}
			out[cur.Name] = cur
		case cur == nil:
		case len(f) == 2 && f[0] == "address":
			if p, err := netip.ParsePrefix(f[1]); err == nil {
				cur.Address = p.String()
			}
		case len(f) == 2 && f[0] == "port":
			if n, err := strconv.Atoi(f[1]); err == nil && n > 0 && n < 65536 {
				cur.Port = n
			}
		case len(f) == 6 && f[0] == "peer":
			ka, _ := strconv.Atoi(f[4])
			p := WGPeer{PublicKey: f[1], AllowedIPs: strings.Split(f[2], ","), Endpoint: f[3], Keepalive: ka, Name: f[5]}
			if p.Endpoint == "-" {
				p.Endpoint = ""
			}
			if p.Name == "-" {
				p.Name = ""
			}
			if np, err := normPeer(p); err == nil {
				cur.Peers = append(cur.Peers, np)
			}
		}
	}
	return out
}

func parseWireGuard(has map[string]bool, sec map[string][]string, clientIP string) WireGuard {
	wg := WireGuard{Installed: has["wg"], Ifaces: []WGIface{}}
	ifs := parseMeta(sec["wg-meta"])
	get := func(name string) *WGIface {
		if !validIface(name) {
			return nil
		}
		if ifs[name] == nil {
			ifs[name] = &WGIface{Name: name, Peers: []WGPeer{}}
		}
		return ifs[name]
	}
	// 目录里手写的配置：没有说明文件的就是不归 Hostower 管的网卡。
	for _, l := range sec["wg-ls"] {
		if n, ok := strings.CutSuffix(strings.TrimSpace(l), ".conf"); ok {
			if i := get(n); i != nil {
				i.hasConf = true
			}
		}
	}
	for _, l := range sec["wg-wants"] {
		if n, ok := strings.CutPrefix(strings.TrimSpace(l), "wg-quick@"); ok {
			if n, ok = strings.CutSuffix(n, ".service"); ok {
				if i := get(n); i != nil {
					i.Enabled = true
				}
			}
		}
	}
	// ip -o addr：“序号: 网卡 inet 地址/前缀 …”
	for _, l := range sec["wg-addr"] {
		f := strings.Fields(l)
		if len(f) >= 4 && (f[2] == "inet" || f[2] == "inet6") {
			if i := get(f[1]); i != nil && i.Address == "" {
				if p, err := netip.ParsePrefix(f[3]); err == nil {
					i.Address = p.String()
				}
			}
		}
	}
	for _, l := range sec["wg-pub"] {
		if f := strings.Split(l, "\t"); len(f) == 2 {
			if i := get(f[0]); i != nil {
				i.Up = true
				if ValidWGKey(f[1]) {
					i.PublicKey = f[1]
				}
			}
		}
	}
	for _, l := range sec["wg-port"] {
		if f := strings.Split(l, "\t"); len(f) == 2 {
			if i := get(f[0]); i != nil && i.Up {
				if n, err := strconv.Atoi(f[1]); err == nil && n > 0 && n < 65536 {
					i.Port = n
				}
			}
		}
	}
	// 运行中的对端：按公钥和说明文件里的合并；手写网卡的对端只来自这里。
	peer := func(ifn, key string) *WGPeer {
		i := ifs[ifn]
		if i == nil || !i.Up || !ValidWGKey(key) {
			return nil
		}
		for k := range i.Peers {
			if i.Peers[k].PublicKey == key {
				return &i.Peers[k]
			}
		}
		if i.Managed {
			return nil // Hostower 的网卡上多出来的对端：以说明文件为准，不显示
		}
		i.Peers = append(i.Peers, WGPeer{PublicKey: key, AllowedIPs: []string{}})
		return &i.Peers[len(i.Peers)-1]
	}
	for _, l := range sec["wg-ips"] {
		if f := strings.Split(l, "\t"); len(f) == 3 {
			if p := peer(f[0], f[1]); p != nil && !ifs[f[0]].Managed {
				for _, a := range strings.Fields(f[2]) {
					if pf, err := netip.ParsePrefix(a); err == nil {
						p.AllowedIPs = append(p.AllowedIPs, pf.String())
					}
				}
			}
		}
	}
	for _, l := range sec["wg-ep"] {
		if f := strings.Split(l, "\t"); len(f) == 3 {
			if p := peer(f[0], f[1]); p != nil && !ifs[f[0]].Managed {
				if ep, err := wgEndpoint(f[2]); err == nil {
					p.Endpoint = ep
				}
			}
		}
	}
	for _, l := range sec["wg-ka"] {
		if f := strings.Split(l, "\t"); len(f) == 3 {
			if p := peer(f[0], f[1]); p != nil && !ifs[f[0]].Managed {
				p.Keepalive, _ = strconv.Atoi(f[2])
			}
		}
	}
	for _, l := range sec["wg-hs"] {
		if f := strings.Split(l, "\t"); len(f) == 3 {
			if p := peer(f[0], f[1]); p != nil {
				p.Handshake, _ = strconv.ParseInt(f[2], 10, 64)
			}
		}
	}
	for _, l := range sec["wg-tx"] {
		if f := strings.Split(l, "\t"); len(f) == 4 {
			if p := peer(f[0], f[1]); p != nil {
				p.RX, _ = strconv.ParseInt(f[2], 10, 64)
				p.TX, _ = strconv.ParseInt(f[3], 10, 64)
			}
		}
	}
	client, _ := netip.ParseAddr(clientIP)
	for _, i := range ifs {
		i.Via = client.IsValid() && i.Up && i.reaches(client)
		wg.Ifaces = append(wg.Ifaces, *i)
	}
	sort.Slice(wg.Ifaces, func(a, b int) bool { return wg.Ifaces[a].Name < wg.Ifaces[b].Name })
	return wg
}

// reaches 报告 addr 是不是经这块网卡过来的：在它自己的网段里，或者在某个对端允许的地址里。
func (i WGIface) reaches(addr netip.Addr) bool {
	if p, err := netip.ParsePrefix(i.Address); err == nil && p.Masked().Contains(addr) {
		return true
	}
	for _, pe := range i.Peers {
		for _, a := range pe.AllowedIPs {
			if p, err := netip.ParsePrefix(a); err == nil && p.Bits() > 0 && p.Contains(addr) {
				return true
			}
		}
	}
	return false
}

// iface 找一块网卡。
func (w WireGuard) iface(name string) (WGIface, bool) {
	for _, i := range w.Ifaces {
		if i.Name == name {
			return i, true
		}
	}
	return WGIface{}, false
}

// Iface 找一块 Hostower 建的网卡（给“连接两台主机”用）。
func (w WireGuard) Iface(name string) (WGIface, error) {
	i, ok := w.iface(name)
	if !ok {
		return i, errors.New("没有这块 WireGuard 网卡：" + name)
	}
	if !i.Managed {
		return i, errors.New("网卡 " + name + " 不是 Hostower 建的，只能看状态和启停")
	}
	return i, nil
}

// conf 是网卡的 wg-quick 配置：不含私钥，PostUp 让 wg 从主机上的密钥文件读。
func (i WGIface) conf() string {
	var b strings.Builder
	b.WriteString("# 由 Hostower 管理（说明文件 " + i.Name + ".hostower）：请在面板上修改，手改的内容会在下次修改时被覆盖。\n")
	b.WriteString("[Interface]\nAddress = " + i.Address + "\nListenPort = " + strconv.Itoa(i.Port) + "\n")
	b.WriteString("PostUp = wg set %i private-key " + WGDir + "/%i.key\n")
	for _, p := range i.Peers {
		b.WriteString("\n[Peer]\n")
		if p.Name != "" {
			b.WriteString("# " + p.Name + "\n")
		}
		b.WriteString("PublicKey = " + p.PublicKey + "\nAllowedIPs = " + strings.Join(p.AllowedIPs, ", ") + "\n")
		if p.Endpoint != "" {
			b.WriteString("Endpoint = " + p.Endpoint + "\n")
		}
		if p.Keepalive > 0 {
			b.WriteString("PersistentKeepalive = " + strconv.Itoa(p.Keepalive) + "\n")
		}
	}
	return b.String()
}

// writeWG 以 root 身份写 /etc/wireguard 下的文件：只有 root 能读写（umask 077），内容原样（带引号的 heredoc）。
// 不用 tee：/etc/wireguard 在判级里按凭据目录算，把它当参数传给读写内容的命令会被拒绝；重定向写入按高危算。
func writeWG(file, content, fail string) string {
	return "{ " + asRoot("sh -c 'umask 077; cat > "+file+"'") + "; } <<'" + hdocEnd + "' || { echo " + snippet.Quote("hostower: "+fail) + "; exit 1; }\n" +
		content + hdocEnd + "\n"
}

// saveWG 写说明文件和配置。
func saveWG(i WGIface) string {
	return writeWG(WGDir+"/"+i.Name+".hostower", i.meta(), "写 WireGuard 说明文件失败") +
		writeWG(WGDir+"/"+i.Name+".conf", i.conf(), "写 WireGuard 配置失败")
}

// WGRequest 是一次 WireGuard 操作。
type WGRequest struct {
	// Action：create（新建网卡，没装就先装）| delete（删除 Hostower 建的网卡）| up | down（启用、停用任一网卡）
	// | peer（添加或修改对端，按公钥认）| unpeer（删除对端）| uninstall
	Action  string `json:"action"`
	Iface   string `json:"iface"`
	Address string `json:"address"` // create：隧道里的地址，例如 192.0.2.1/24
	Port    int    `json:"port"`    // create：监听的 UDP 端口
	// OpenPort：create 时在正在用的防火墙（ufw / firewalld）上放行这个 UDP 端口。
	OpenPort bool   `json:"openPort"`
	Peer     WGPeer `json:"peer"`
	// Purge：uninstall 时连配置和密钥一起删。不删的话，重新安装后网卡还在。
	Purge bool `json:"purge"`
}

func (st Status) wgVia(i WGIface) error {
	if i.Via {
		return errors.New("Hostower 就是经网卡 " + i.Name + " 连到这台主机的：停用或删除会把它自己断在外面。先把这台主机的地址改成不经过这块网卡的，再来操作")
	}
	return nil
}

// WGCommand 渲染 WireGuard 操作（“连接两台主机”见 WGPeerCommand）。
func WGCommand(st Status, req WGRequest) (string, error) {
	if !st.CanRoot() {
		return "", st.rootErr("管不了 WireGuard")
	}
	w := st.WireGuard
	done := func(msg string) string { return `echo ` + snippet.Quote("hostower: "+msg) }
	if req.Action == "uninstall" {
		if !w.Installed {
			return "", errors.New("这台主机没有装 WireGuard 工具")
		}
		var b strings.Builder
		for _, i := range w.Ifaces {
			if err := st.wgVia(i); err != nil {
				return "", err
			}
			if i.Up || i.Enabled {
				b.WriteString(wgStop(i))
			}
		}
		switch st.Family {
		case "debian":
			b.WriteString(step("apt-get remove -y -q wireguard-tools", "卸载 WireGuard 工具失败"))
		case "rhel":
			b.WriteString(step("dnf remove -y -q wireguard-tools", "卸载 WireGuard 工具失败"))
		default:
			return "", errors.New("这台主机的系统不支持一键卸载，请在主机上自己卸载 wireguard-tools")
		}
		if req.Purge {
			b.WriteString(step("rm -rf "+WGDir, "删除 WireGuard 配置和密钥失败"))
			return b.String() + done("WireGuard 已卸载，配置和密钥已删除"), nil
		}
		return b.String() + done("WireGuard 已卸载；配置和密钥留在 "+WGDir+"，重新安装后网卡还在"), nil
	}
	name := strings.TrimSpace(req.Iface)
	if !validIface(name) {
		return "", errors.New("网卡名只能用字母、数字和 _=+.-，最长 15 个字符，例如 wg0")
	}
	if req.Action == "create" {
		return wgCreate(st, name, req)
	}
	if !w.Installed {
		return "", errors.New("这台主机还没有装 WireGuard")
	}
	i, ok := w.iface(name)
	if !ok {
		return "", errors.New("没有这块 WireGuard 网卡：" + name)
	}
	switch req.Action {
	case "up":
		if i.Up && i.Enabled {
			return "", errors.New("网卡 " + name + " 已经在运行了")
		}
		if !i.Managed && !i.hasConf {
			return "", errors.New("网卡 " + name + " 不是用 " + WGDir + " 下的配置启动的，Hostower 不知道怎么启用它")
		}
		cmd := "systemctl enable --now wg-quick@" + name
		if i.Up {
			cmd = "systemctl enable wg-quick@" + name // 手动 wg-quick up 起来的：只补上开机自启，不重启它
		}
		return bringWG(cmd, name, "启用网卡 "+name+" 失败") + asRoot("wg show "+name) + "; " + done("网卡 "+name+" 已启用，开机也会自动启用"), nil
	case "down":
		if err := st.wgVia(i); err != nil {
			return "", err
		}
		if !i.Up && !i.Enabled {
			return "", errors.New("网卡 " + name + " 没有在运行")
		}
		return wgStop(i) + done("网卡 "+name+" 已停用，开机也不会再启用"), nil
	}
	if !i.Managed {
		return "", errors.New("网卡 " + name + " 不是 Hostower 建的：页面上只能看状态和启停，配置请在主机上改")
	}
	switch req.Action {
	case "delete":
		if err := st.wgVia(i); err != nil {
			return "", err
		}
		var b strings.Builder
		if i.Up || i.Enabled {
			b.WriteString(wgStop(i))
		}
		b.WriteString(step("rm -f "+WGDir+"/"+name+".conf "+WGDir+"/"+name+".key "+WGDir+"/"+name+".hostower", "删除网卡 "+name+" 的配置失败"))
		return b.String() + done("网卡 "+name+" 已删除，它的私钥也一起删了"), nil
	case "peer":
		return WGPeerCommand(st, name, req.Peer)
	case "unpeer":
		key := strings.TrimSpace(req.Peer.PublicKey)
		var gone *WGPeer
		var keep []WGPeer
		for k, p := range i.Peers {
			if p.PublicKey == key {
				gone = &i.Peers[k]
			} else {
				keep = append(keep, p)
			}
		}
		if gone == nil {
			return "", errors.New("网卡 " + name + " 上没有这个对端")
		}
		if i.Via {
			if a, err := netip.ParseAddr(st.ClientIP); err == nil && (WGIface{Peers: []WGPeer{*gone}}).reaches(a) {
				return "", errors.New("Hostower 就是经这个对端连到这台主机的：删掉它会把自己断在外面")
			}
		}
		i.Peers = keep
		var b strings.Builder
		b.WriteString(saveWG(i))
		if i.Up {
			b.WriteString(step("wg set "+name+" peer "+key+" remove", "从运行中的网卡上删除对端失败"))
			for _, a := range gone.AllowedIPs {
				if !i.inSubnet(a) {
					b.WriteString(asRoot("ip route del "+a+" dev "+name) + " 2>/dev/null; ")
				}
			}
		}
		return b.String() + done("对端已从网卡 "+name+" 上删除"), nil
	}
	return "", errors.New("未知的操作")
}

// bringWG 运行一条让网卡起来的 systemctl 命令；失败时把 wg-quick 的日志打出来。
func bringWG(cmd, name, fail string) string {
	return "{ " + asRoot(cmd) + "; } || { " + asRoot("journalctl -u wg-quick@"+name+" -n 20 --no-pager") + "; echo " +
		snippet.Quote("hostower: "+fail+"，原因见上面的日志") + "; exit 1; }; "
}

// wgStop 停用网卡并取消开机自启。不是由 systemd 起来的（手动 wg-quick up），再用 wg-quick down 停一次。
func wgStop(i WGIface) string {
	return step("systemctl disable --now wg-quick@"+i.Name, "停用网卡 "+i.Name+" 失败") +
		"if ip link show " + i.Name + " >/dev/null 2>&1; then " + step("wg-quick down "+i.Name, "停用网卡 "+i.Name+" 失败") + "fi; "
}

// inSubnet 报告一个允许的地址是不是落在网卡自己的网段里（那一段路由 wg-quick 建网卡时就有了）。
func (i WGIface) inSubnet(cidr string) bool {
	self, err1 := netip.ParsePrefix(i.Address)
	p, err2 := netip.ParsePrefix(cidr)
	return err1 == nil && err2 == nil && self.Masked().Bits() <= p.Bits() && self.Masked().Contains(p.Addr())
}

func wgCreate(st Status, name string, req WGRequest) (string, error) {
	w := st.WireGuard
	if _, ok := w.iface(name); ok {
		return "", errors.New("这台主机上已经有网卡 " + name + " 了，换个名字")
	}
	addr, err := wgPrefix(req.Address)
	if err != nil {
		return "", err
	}
	if addr.Addr().Is4() && (addr.Bits() < 8 || addr.Bits() > 32) || addr.Addr().Is6() && (addr.Bits() < 48 || addr.Bits() > 128) {
		return "", errors.New("隧道地址的前缀长度不合适：IPv4 用 /8 到 /32（通常 /24），IPv6 用 /48 到 /128（通常 /64）")
	}
	if a := addr.Addr(); a.IsUnspecified() || a.IsLoopback() || a.IsMulticast() || a == addr.Masked().Addr() && addr.Bits() < a.BitLen()-1 {
		return "", errors.New("隧道地址要是一个具体的主机地址，例如 192.0.2.1/24（不能是网段本身的地址）")
	}
	for _, o := range w.Ifaces {
		if p, err := netip.ParsePrefix(o.Address); err == nil && p.Masked().Overlaps(addr.Masked()) {
			return "", fmt.Errorf("隧道网段和网卡 %s 的 %s 重叠了，换一个网段", o.Name, o.Address)
		}
	}
	if req.Port < 1 || req.Port > 65535 {
		return "", errors.New("监听端口要在 1 到 65535 之间（通常用 51820）")
	}
	for _, o := range w.Ifaces {
		if o.Port == req.Port {
			return "", fmt.Errorf("端口 %d 已经被网卡 %s 用了", req.Port, o.Name)
		}
	}
	i := WGIface{Name: name, Managed: true, Address: addr.String(), Port: req.Port}
	var b strings.Builder
	if !w.Installed {
		in, err := installPkgs(st, "wireguard-tools", "安装 WireGuard 工具失败")
		if err != nil {
			return "", errors.New("这台主机的系统不支持一键安装 WireGuard，请在主机上自己安装 wireguard-tools")
		}
		b.WriteString(in)
	}
	// 私钥由主机自己生成，直接写进只有 root 能读的文件；输出里只出现公钥。
	b.WriteString(step("mkdir -p "+WGDir, "建目录 "+WGDir+" 失败") + step("chmod 700 "+WGDir, "设置 "+WGDir+" 的权限失败"))
	b.WriteString(step("sh -c 'umask 077; wg genkey > "+WGDir+"/"+name+".key'", "生成私钥失败"))
	b.WriteString(saveWG(i))
	if req.OpenPort {
		p := Port{Port: req.Port, Proto: "udp"}
		switch st.Firewall.Tool {
		case "ufw":
			b.WriteString(step("ufw allow "+p.String(), "在防火墙上放行 "+p.String()+" 失败"))
		case "firewalld":
			b.WriteString(step("firewall-cmd --permanent --add-port="+p.String(), "在防火墙上放行 "+p.String()+" 失败") +
				step("firewall-cmd --reload", "重新加载 firewalld 失败"))
		}
	}
	b.WriteString(bringWG("systemctl enable --now wg-quick@"+name, name, "启用网卡 "+name+" 失败"))
	b.WriteString(`echo 'hostower: 网卡 ` + name + ` 已建好并启用。这台主机的公钥（加到对方那边用）：'; ` + asRoot("wg show "+name+" public-key"))
	return b.String(), nil
}

// WGPeerCommand 渲染“在网卡上添加或修改一个对端”（按公钥认）：重写配置，网卡在运行时直接改上去，不重启、不打断别的对端。
// 允许的地址不在网卡自己网段里的（对方背后的子网），顺带加一条路由。
func WGPeerCommand(st Status, name string, in WGPeer) (string, error) {
	if !st.CanRoot() {
		return "", st.rootErr("管不了 WireGuard")
	}
	i, err := st.WireGuard.Iface(name)
	if err != nil {
		return "", err
	}
	p, err := normPeer(in)
	if err != nil {
		return "", err
	}
	if p.PublicKey == i.PublicKey {
		return "", errors.New("这是网卡 " + name + " 自己的公钥，不能加成对端")
	}
	var old *WGPeer
	for k := range i.Peers {
		if i.Peers[k].PublicKey == p.PublicKey {
			old = &i.Peers[k]
		}
	}
	for _, o := range i.Peers {
		if o.PublicKey == p.PublicKey {
			continue
		}
		for _, a := range p.AllowedIPs {
			pa, _ := netip.ParsePrefix(a)
			for _, b := range o.AllowedIPs {
				if pb, err := netip.ParsePrefix(b); err == nil && pa.Overlaps(pb) {
					return "", fmt.Errorf("允许的地址 %s 和对端 %s 的 %s 重叠了：同一个地址只能交给一个对端", a, peerLabel(o), b)
				}
			}
		}
	}
	if i.Via && old != nil {
		if a, err := netip.ParseAddr(st.ClientIP); err == nil && (WGIface{Peers: []WGPeer{*old}}).reaches(a) && !(WGIface{Peers: []WGPeer{p}}).reaches(a) {
			return "", errors.New("Hostower 就是经这个对端连到这台主机的：改掉它允许的地址会把自己断在外面")
		}
	}
	var gone []string
	if old != nil {
		for _, a := range old.AllowedIPs {
			if !contains(p.AllowedIPs, a) {
				gone = append(gone, a)
			}
		}
		*old = p
	} else {
		i.Peers = append(i.Peers, p)
	}
	var b strings.Builder
	b.WriteString(saveWG(i))
	if i.Up {
		set := "wg set " + name + " peer " + p.PublicKey + " allowed-ips " + strings.Join(p.AllowedIPs, ",") + " persistent-keepalive " + strconv.Itoa(p.Keepalive)
		if p.Endpoint != "" {
			set += " endpoint " + p.Endpoint
		}
		b.WriteString(step(set, "把对端加到运行中的网卡上失败"))
		for _, a := range gone {
			if !i.inSubnet(a) {
				b.WriteString(asRoot("ip route del "+a+" dev "+name) + " 2>/dev/null; ")
			}
		}
		for _, a := range p.AllowedIPs {
			if !i.inSubnet(a) {
				b.WriteString(step("ip route replace "+a+" dev "+name, "添加到 "+a+" 的路由失败"))
			}
		}
	}
	what := "已添加"
	if old != nil {
		what = "已修改"
	}
	return b.String() + `echo ` + snippet.Quote("hostower: 网卡 "+name+" 上的对端 "+peerLabel(p)+" "+what), nil
}

func peerLabel(p WGPeer) string {
	if p.Name != "" {
		return p.Name
	}
	return p.PublicKey[:8] + "…"
}

// PairPeer 是“连接两台主机”时一边要加的对端：对方的公钥、对方在隧道里的地址（/32 或 /128）、对方的公网地址。
func PairPeer(other WGIface, otherHost, endpoint string) (WGPeer, error) {
	a, err := netip.ParsePrefix(other.Address)
	if err != nil {
		return WGPeer{}, errors.New("网卡 " + other.Name + " 还没有隧道地址")
	}
	if !ValidWGKey(other.PublicKey) {
		return WGPeer{}, errors.New("读不到 " + otherHost + " 上网卡 " + other.Name + " 的公钥：网卡要在运行，才能读到公钥")
	}
	p := WGPeer{PublicKey: other.PublicKey, AllowedIPs: []string{netip.PrefixFrom(a.Addr(), a.Addr().BitLen()).String()}, Keepalive: 25, Name: otherHost}
	if endpoint = strings.TrimSpace(endpoint); endpoint != "" {
		if _, _, err := net.SplitHostPort(endpoint); err != nil {
			endpoint = net.JoinHostPort(strings.Trim(endpoint, "[]"), strconv.Itoa(other.Port))
		}
		p.Endpoint = endpoint
	}
	return normPeer(p)
}

package gateway

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/netcfg"
)

// 主机的网络入口：防火墙放行端口、Caddy / Nginx 站点和证书、Fail2ban、Tailscale、WireGuard。没有自己的执行通道：
// 现状是内核的只读查询（检测脚本和看日志是 L0），改动都渲染成一条命令走判级和审批
// （改防火墙和 Fail2ban 是 L2，改站点、申请和续期证书是 L1）。

// sshPortOf 是 Hostower 连这台主机用的 SSH 端口；本机（不走 SSH）返回 0，由检测脚本从 sshd_config 里读。
func sshPortOf(h inventory.Host) int {
	if h.Executor != "ssh" {
		return 0
	}
	if _, port, err := net.SplitHostPort(h.Addr); err == nil {
		if n, err := strconv.Atoi(port); err == nil {
			return n
		}
	}
	return 22
}

// keepPorts 是关不得的端口：SSH；Hostower 就装在这台主机上时，还有浏览器访问面板用的端口。
func (s *Server) keepPorts(h inventory.Host, st netcfg.Status) []netcfg.Port {
	keep := []netcfg.Port{{Port: st.SSHPort, Proto: "tcp"}}
	if h.Name == inventory.LocalName {
		if u, err := url.Parse(s.PublicURL); err == nil && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" {
			port := u.Port()
			if port == "" {
				port = map[string]string{"https": "443", "http": "80"}[u.Scheme]
			}
			if n, err := strconv.Atoi(port); err == nil && n != st.SSHPort {
				keep = append(keep, netcfg.Port{Port: n, Proto: "tcp"})
			}
		}
	}
	return keep
}

// detect 在主机上跑只读的检测脚本。
func (s *Server) detect(ctx context.Context, a kernel.Actor, name string) (inventory.Host, netcfg.Status, error) {
	h, ok := s.Kernel.Inventory().Host(name)
	if !ok {
		return h, netcfg.Status{}, kernel.ErrNotFound
	}
	out, _, err := s.Kernel.Query(ctx, a, name, netcfg.DetectCommand)
	if err != nil {
		return h, netcfg.Status{}, err
	}
	st := netcfg.Parse(out, sshPortOf(h))
	s.sites.remember(name, st, time.Now())
	return h, st, nil
}

func (s *Server) hostNetwork(w http.ResponseWriter, r *http.Request) {
	h, st, err := s.detect(r.Context(), actor(sessionOf(r)), r.PathValue("name"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"status": st, "keep": s.keepPorts(h, st), "siteWatch": s.siteWatchOn(), "siteChecks": s.siteChecks(r.Context(), h.Name)})
}

// hostLogins 是主机详情页的“登录记录”：现在谁登录着、最近的登录、sshd 日志里的失败记录。只读查询（L0）。
func (s *Server) hostLogins(w http.ResponseWriter, r *http.Request) {
	out, _, err := s.Kernel.Query(r.Context(), actor(sessionOf(r)), r.PathValue("name"), netcfg.LoginsCommand)
	if err != nil {
		fail(w, err)
		return
	}
	l := netcfg.ParseLogins(out)
	if h, ok := s.Kernel.Inventory().Host(r.PathValue("name")); ok {
		s.markNewLogins(r.Context(), h, &l)
	}
	writeJSON(w, 200, l)
}

type firewallBody struct {
	netcfg.FirewallRequest
	Preview bool `json:"preview"`
}

func (s *Server) hostFirewall(w http.ResponseWriter, r *http.Request) {
	var in firewallBody
	if !readJSON(w, r, &in) {
		return
	}
	name := r.PathValue("name")
	// 以执行前一刻的现状为准（重新检测），不信页面传来的状态。
	h, st, err := s.detect(r.Context(), actor(sessionOf(r)), name)
	if err != nil {
		fail(w, err)
		return
	}
	keep := s.keepPorts(h, st)
	cmd, tool, err := netcfg.FirewallCommand(st, in.FirewallRequest, keep)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	ports := make([]string, 0, len(in.Ports)+len(keep))
	list := in.Ports
	if in.Action == "setup" {
		list = append(append([]netcfg.Port{}, keep...), in.Ports...)
	}
	seen := map[string]bool{}
	for _, p := range list {
		if !seen[p.String()] {
			seen[p.String()] = true
			ports = append(ports, p.String())
		}
	}
	var intent string
	switch in.Action {
	case "setup":
		intent = "在 " + name + " 上启用防火墙 " + tool + "（放行 " + strings.Join(ports, "、") + "）"
	case "allow":
		intent = "在 " + name + " 的防火墙上放行 " + strings.Join(ports, "、")
	default:
		intent = "在 " + name + " 的防火墙上关闭 " + strings.Join(ports, "、")
	}
	s.submitPlan(w, r, []plannedTarget{{host: name, command: cmd}}, in.Preview, kernel.Strategy{}, func(int) string { return intent }, "")
}

type pingBody struct {
	Hide    bool `json:"hide"`
	Preview bool `json:"preview"`
}

// hostPing 让主机不再回应 ping，或者恢复回应：只改内核参数，和别的改动一样变成请求走判级和审批。
func (s *Server) hostPing(w http.ResponseWriter, r *http.Request) {
	var in pingBody
	if !readJSON(w, r, &in) {
		return
	}
	name := r.PathValue("name")
	_, st, err := s.detect(r.Context(), actor(sessionOf(r)), name)
	if err != nil {
		fail(w, err)
		return
	}
	cmd, err := netcfg.PingCommand(st, in.Hide)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	intent := "让 " + name + " 恢复回应 ping"
	if in.Hide {
		intent = "让 " + name + " 不再回应 ping"
	}
	s.submitPlan(w, r, []plannedTarget{{host: name, command: cmd}}, in.Preview, kernel.Strategy{}, func(int) string { return intent }, "")
}

type siteBody struct {
	Action string `json:"action"` // add | update | remove | install-caddy | install-nginx | start-caddy | start-nginx | uninstall-caddy | uninstall-nginx
	netcfg.SiteRequest
	Purge   bool `json:"purge"` // 卸载时连配置一起删
	Preview bool `json:"preview"`
}

func (s *Server) hostSites(w http.ResponseWriter, r *http.Request) {
	var in siteBody
	if !readJSON(w, r, &in) {
		return
	}
	name := r.PathValue("name")
	_, st, err := s.detect(r.Context(), actor(sessionOf(r)), name)
	if err != nil {
		fail(w, err)
		return
	}
	var cmd, intent string
	addr := strings.ToLower(strings.TrimSpace(in.Address))
	switch in.Action {
	case "add":
		var site netcfg.Site
		cmd, site, err = netcfg.SiteAddCommand(st, in.SiteRequest)
		switch site.Kind {
		case "static":
			intent = "在 " + name + " 上添加静态站点 " + site.Address + "（" + site.Target + "）"
		case "redirect":
			intent = "在 " + name + " 上添加跳转 " + site.Address + " → " + site.Target
		default:
			intent = "在 " + name + " 上添加站点 " + site.Address + " → " + site.Target
		}
		if site.Public != "" {
			intent = "在 " + name + " 上添加站点 " + site.Public + " → " + site.Target + "（经 nginx 分流表转给 Caddy 的 " + site.Address + "）"
		}
		if need := st.FirewallNeed(site); err == nil && in.OpenFirewall && len(need) > 0 {
			ports := make([]string, len(need))
			for i, p := range need {
				ports[i] = p.String()
			}
			// 写成后缀、固定文字够长：页面翻译时这个模板比“添加站点”那几条更具体，先匹配上。
			intent += "；同一个请求里先在防火墙上放行 " + strings.Join(ports, "、") + "，外面才连得上这个站点"
		}
	case "update":
		var site netcfg.Site
		cmd, site, err = netcfg.SiteUpdateCommand(st, in.SiteRequest)
		switch site.Kind {
		case "static":
			intent = "把 " + name + " 上的站点 " + site.Address + " 改成静态目录 " + site.Target
		case "redirect":
			intent = "把 " + name + " 上的站点 " + site.Address + " 改成跳转到 " + site.Target
		default:
			intent = "把 " + name + " 上的站点 " + site.Address + " 改成转发到 " + site.Target
		}
	case "remove":
		cmd, err = netcfg.SiteRemoveCommand(st, addr)
		intent = "在 " + name + " 上撤下站点 " + addr
	case "install-caddy":
		cmd, err = netcfg.CaddyInstallCommand(st)
		intent = "在 " + name + " 上安装 Caddy"
	case "install-nginx":
		cmd, err = netcfg.NginxInstallCommand(st)
		intent = "在 " + name + " 上安装 Nginx"
	case "start-caddy":
		cmd, err = netcfg.ServerStartCommand(st, "caddy")
		intent = "在 " + name + " 上启动 Caddy"
	case "start-nginx":
		cmd, err = netcfg.ServerStartCommand(st, "nginx")
		intent = "在 " + name + " 上启动 Nginx"
	case "uninstall-caddy", "uninstall-nginx":
		server := strings.TrimPrefix(in.Action, "uninstall-")
		// 浏览器访问面板用的主机名：有站点正是它时不让卸载（见 ServerUninstallCommand）。
		host := r.Host
		if h, _, e := net.SplitHostPort(host); e == nil {
			host = h
		}
		cmd, err = netcfg.ServerUninstallCommand(st, server, in.Purge, host)
		if server == "caddy" {
			intent = "在 " + name + " 上卸载 Caddy"
		} else {
			intent = "在 " + name + " 上卸载 Nginx"
		}
	default:
		writeErr(w, 400, "未知的操作")
		return
	}
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.submitPlan(w, r, []plannedTarget{{host: name, command: cmd}}, in.Preview, kernel.Strategy{}, func(int) string { return intent }, "")
}

type certBody struct {
	netcfg.CertRequest
	Preview bool `json:"preview"`
}

// hostCerts 续期 certbot 管理的证书（演练、续期快到期的、强制续期一张）。
func (s *Server) hostCerts(w http.ResponseWriter, r *http.Request) {
	var in certBody
	if !readJSON(w, r, &in) {
		return
	}
	name := r.PathValue("name")
	_, st, err := s.detect(r.Context(), actor(sessionOf(r)), name)
	if err != nil {
		fail(w, err)
		return
	}
	cmd, cert, err := netcfg.CertCommand(st, in.CertRequest)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	intent := map[string]string{"dry-run": "在 " + name + " 上演练证书续期", "renew": "在 " + name + " 上续期快到期的证书", "force": "在 " + name + " 上强制续期证书 " + cert}[in.Action]
	s.submitPlan(w, r, []plannedTarget{{host: name, command: cmd}}, in.Preview, kernel.Strategy{}, func(int) string { return intent }, "")
}

type f2bBody struct {
	netcfg.F2BRequest
	Preview bool `json:"preview"`
}

// hostFail2ban 安装 Fail2ban、改设置、解封 IP。都是 L2：它管着防火墙的封禁规则。
func (s *Server) hostFail2ban(w http.ResponseWriter, r *http.Request) {
	var in f2bBody
	if !readJSON(w, r, &in) {
		return
	}
	name := r.PathValue("name")
	_, st, err := s.detect(r.Context(), actor(sessionOf(r)), name)
	if err != nil {
		fail(w, err)
		return
	}
	cmd, err := netcfg.F2BCommand(st, in.F2BRequest)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	var intent string
	switch in.Action {
	case "install":
		intent = "在 " + name + " 上安装 Fail2ban"
	case "config":
		intent = "修改 " + name + " 上的 Fail2ban 设置"
	default:
		intent = "在 " + name + " 的 Fail2ban 里解封 " + strings.TrimSpace(in.IP)
	}
	s.submitPlan(w, r, []plannedTarget{{host: name, command: cmd}}, in.Preview, kernel.Strategy{}, func(int) string { return intent }, "")
}

type tsBody struct {
	netcfg.TSRequest
	// Secret 是存着授权密钥的应用密钥的名字（只是名字）；空表示不用密钥，由人打开登录链接。
	Secret  string `json:"secret"`
	Preview bool   `json:"preview"`
}

// hostTailscale 安装 Tailscale、加入网络、改设置、断开、退出登录、卸载。都是 L2：它决定这台主机能被谁连上。
// 授权密钥只以引用出现：执行时由内核从凭据存储里取出来，经标准输入送给 tailscale。
func (s *Server) hostTailscale(w http.ResponseWriter, r *http.Request) {
	var in tsBody
	if !readJSON(w, r, &in) {
		return
	}
	name := r.PathValue("name")
	_, st, err := s.detect(r.Context(), actor(sessionOf(r)), name)
	if err != nil {
		fail(w, err)
		return
	}
	var input *kernel.Input
	if in.Action == "up" && in.Secret != "" {
		if !appSecretRe.MatchString(in.Secret) {
			writeErr(w, 400, "应用密钥的名称不合法")
			return
		}
		if _, err := s.Secrets.Get("app/" + in.Secret); err != nil {
			writeErr(w, 400, "应用密钥 "+in.Secret+" 不存在或读不出来")
			return
		}
		input = &kernel.Input{Kind: "secret", Label: "Tailscale 授权密钥 " + in.Secret, Ref: "app/" + in.Secret}
	}
	cmd, err := netcfg.TSCommand(st, in.TSRequest, input != nil)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	intent := map[string]string{
		"install":   "在 " + name + " 上安装 Tailscale",
		"up":        "把 " + name + " 加入 Tailscale 网络",
		"set":       "修改 " + name + " 上的 Tailscale 设置",
		"down":      "断开 " + name + " 的 Tailscale",
		"logout":    "让 " + name + " 退出 Tailscale 登录",
		"uninstall": "在 " + name + " 上卸载 Tailscale",
	}[in.Action]
	s.submitPlan(w, r, []plannedTarget{{host: name, command: cmd, input: input}}, in.Preview, kernel.Strategy{}, func(int) string { return intent }, "")
}

type wgBody struct {
	netcfg.WGRequest
	// 以下只给 pair（连接两台主机）用：对方主机和它的网卡，以及两边的公网地址（对方怎么连到自己、自己怎么连到对方）。
	// 地址可以只写一边：没写的那一边等对方来连（两边都在 NAT 后面就连不上）。
	PairHost     string `json:"pairHost"`
	PairIface    string `json:"pairIface"`
	Endpoint     string `json:"endpoint"`     // 这台主机的公网地址（写进对方的配置）
	PeerEndpoint string `json:"peerEndpoint"` // 对方主机的公网地址（写进这台的配置）
	// Lines 只给 linetest（线路测试）用：从这台主机分别经哪些地址 ping 对方（PairHost 只用来写意图）。
	Lines   []netcfg.LineTarget `json:"lines"`
	Preview bool                `json:"preview"`
}

// hostWireGuard 管 WireGuard：新建、删除、启停网卡，加删对端，卸载，以及把两台已接入的主机连起来。
// 都是 L2：它决定这台主机能被谁连上。私钥由主机自己生成、只留在主机上，命令里只有公钥。
func (s *Server) hostWireGuard(w http.ResponseWriter, r *http.Request) {
	var in wgBody
	if !readJSON(w, r, &in) {
		return
	}
	name := r.PathValue("name")
	a := actor(sessionOf(r))
	_, st, err := s.detect(r.Context(), a, name)
	if err != nil {
		fail(w, err)
		return
	}
	if in.Action == "pair" {
		s.wgPair(w, r, name, st, in)
		return
	}
	if in.Action == "linetest" {
		cmd, err := netcfg.LineTestCommand(in.Lines)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		intent := "从 " + name + " 测线路"
		if in.PairHost != "" {
			if _, ok := s.Kernel.Inventory().Host(in.PairHost); !ok {
				writeErr(w, 400, "主机 "+in.PairHost+" 不存在")
				return
			}
			intent = "从 " + name + " 测到 " + in.PairHost + " 的线路"
		}
		s.submitPlan(w, r, []plannedTarget{{host: name, command: cmd}}, in.Preview, kernel.Strategy{}, func(int) string { return intent }, "")
		return
	}
	cmd, err := netcfg.WGCommand(st, in.WGRequest)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	ifn := strings.TrimSpace(in.Iface)
	intent := map[string]string{
		"create":    "在 " + name + " 上新建 WireGuard 网卡 " + ifn,
		"delete":    "删除 " + name + " 上的 WireGuard 网卡 " + ifn,
		"up":        "启用 " + name + " 上的 WireGuard 网卡 " + ifn,
		"down":      "停用 " + name + " 上的 WireGuard 网卡 " + ifn,
		"peer":      "修改 " + name + " 上 WireGuard 网卡 " + ifn + " 的对端",
		"unpeer":    "删除 " + name + " 上 WireGuard 网卡 " + ifn + " 的一个对端",
		"uninstall": "在 " + name + " 上卸载 WireGuard",
	}[in.Action]
	s.submitPlan(w, r, []plannedTarget{{host: name, command: cmd}}, in.Preview, kernel.Strategy{}, func(int) string { return intent }, "")
}

// wgPair 把两台主机的 WireGuard 网卡互相加成对端：一个请求、两台主机各一条命令，一起批准。
// 两边的现状都在提交这一刻重新检测，公钥和隧道地址以主机上读到的为准，不信页面传来的。
func (s *Server) wgPair(w http.ResponseWriter, r *http.Request, name string, st netcfg.Status, in wgBody) {
	other := strings.TrimSpace(in.PairHost)
	if other == "" || other == name {
		writeErr(w, 400, "请选另一台主机")
		return
	}
	_, ost, err := s.detect(r.Context(), actor(sessionOf(r)), other)
	if err != nil {
		fail(w, err)
		return
	}
	mine, err := st.WireGuard.Iface(strings.TrimSpace(in.Iface))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	theirs, err := ost.WireGuard.Iface(strings.TrimSpace(in.PairIface))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if strings.TrimSpace(in.Endpoint) == "" && strings.TrimSpace(in.PeerEndpoint) == "" {
		writeErr(w, 400, "两边都没写公网地址：至少要有一台能被对方直接连到")
		return
	}
	toTheirs, err := netcfg.PairPeer(theirs, other, in.PeerEndpoint)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	toMine, err := netcfg.PairPeer(mine, name, in.Endpoint)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	c1, err := netcfg.WGPeerCommand(st, mine.Name, toTheirs)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	c2, err := netcfg.WGPeerCommand(ost, theirs.Name, toMine)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	intent := "用 WireGuard 连接 " + name + " 和 " + other
	s.submitPlan(w, r, []plannedTarget{{host: name, command: c1}, {host: other, command: c2}}, in.Preview, kernel.Strategy{}, func(int) string { return intent }, "")
}

// hostNetLog 看站点或 Fail2ban 的日志：只读查询，最后 200 行。
func (s *Server) hostNetLog(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	a := actor(sessionOf(r))
	q := r.URL.Query()
	if _, ok := s.Kernel.Inventory().Host(name); !ok {
		writeErr(w, 404, "主机不存在")
		return
	}
	cmd := netcfg.F2BLogCommand
	if q.Get("kind") != "fail2ban" {
		var err error
		if cmd, err = netcfg.SiteLogCommand(q.Get("server"), q.Get("address"), q.Get("kind")); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
	}
	out, _, err := s.Kernel.Query(r.Context(), a, name, cmd)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"text": out})
}

type dnsBody struct {
	Name string `json:"name"`
}

// dnsLookup 在面板这边查一个域名解析到哪些地址：添加站点前对一下是不是这台主机，免得证书申请失败才发现。
// 只查 DNS，不碰任何主机。
func (s *Server) dnsLookup(w http.ResponseWriter, r *http.Request) {
	var in dnsBody
	if !readJSON(w, r, &in) {
		return
	}
	name := strings.ToLower(strings.TrimSpace(in.Name))
	if ip, err := netcfg.ValidAddress(name); err != nil || ip || strings.Contains(name, ":") {
		writeErr(w, 400, "只能查不带端口的域名")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, name)
	addrs := []string{}
	for _, ip := range ips {
		addrs = append(addrs, ip.IP.String())
	}
	var dnsErr *net.DNSError
	switch {
	case err == nil:
	case errors.As(err, &dnsErr) && dnsErr.IsNotFound:
	default:
		writeErr(w, 502, "查不到 "+name+" 的解析（面板这边的 DNS 出错了）")
		return
	}
	writeJSON(w, 200, map[string]any{"addrs": addrs})
}

package gateway

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/netcfg"
)

// ---------- 用另一台主机的域名公开一个应用 ----------
//
// 应用装在一台主机上（比如它的公网流量很贵，或者 443 不空），想经另一台主机（入口主机）的域名从公网打开它的网页面板。
// 两台主机之间先要有隧道（WireGuard 或 Tailscale）。面板把要做的事排成一个分步请求，批准一次：
//  1. 把应用的监听地址改成它在隧道里的地址（已经是了就跳过），面板端口不对公网开放；
//  2. 在入口主机上加一个反向代理站点，经隧道转到这个地址；443 由 nginx 按域名分流给 Caddy 时，顺带把域名加进分流表。
// 后一步失败时，前一步按回滚命令改回原来的监听地址。“打开面板”会自动跟到这个站点（见页面的 usePanelSites）。

type appExposeBody struct {
	Host     string `json:"host"`
	Instance string `json:"instance"`
	Entry    string `json:"entry"`  // 入口主机
	Domain   string `json:"domain"` // 公开用的域名（不带端口）
	Mode     string `json:"mode"`   // check | preview | submit
}

// exposeView 是检查和预览的结果。
type exposeView struct {
	Tunnel string            `json:"tunnel"` // 应用主机在隧道里的地址
	Via    string            `json:"via"`    // wireguard | tailscale
	Port   int               `json:"port"`   // 面板端口
	Bind   string            `json:"bind"`   // 现在的监听地址
	Server string            `json:"server"` // 入口主机上用哪个服务器
	SNI    bool              `json:"sni"`    // 入口主机的 443 由 nginx 分流：站点放在 Caddy 的端口上，并加进分流表
	URL    string            `json:"url"`    // 公开以后的地址
	Level  risk.Level        `json:"level"`
	Steps  []migrateStepView `json:"steps,omitempty"`
}

// tunnelBetween 找应用主机在通往入口主机的隧道里的地址：先看 WireGuard（两边各有一块运行中的网卡、互相是对方的对端），
// 再看 Tailscale（两边都连在网络里）。找不到返回空。
func tunnelBetween(app, entry netcfg.Status) (addr, via string) {
	has := func(peers []netcfg.WGPeer, ip netip.Addr) bool {
		for _, p := range peers {
			for _, a := range p.AllowedIPs {
				if pf, err := netip.ParsePrefix(a); err == nil && pf.Contains(ip) {
					return true
				}
			}
		}
		return false
	}
	for _, ai := range app.WireGuard.Ifaces {
		ap, err := netip.ParsePrefix(ai.Address)
		if !ai.Up || err != nil || !ap.Addr().Is4() {
			continue
		}
		for _, ei := range entry.WireGuard.Ifaces {
			ep, err := netip.ParsePrefix(ei.Address)
			if ei.Up && err == nil && has(ai.Peers, ep.Addr()) && has(ei.Peers, ap.Addr()) {
				return ap.Addr().String(), "wireguard"
			}
		}
	}
	if app.Tailscale.State == "Running" && entry.Tailscale.State == "Running" {
		for _, ip := range app.Tailscale.IPs {
			if a, err := netip.ParseAddr(ip); err == nil && a.Is4() {
				return a.String(), "tailscale"
			}
		}
	}
	return "", ""
}

// planExpose 检查能不能公开，并在 preview / submit 时生成分步请求。
func (s *Server) planExpose(ctx context.Context, a kernel.Actor, in appExposeBody) (*exposeView, *kernel.PlanSpec, error) {
	if !apps.InstanceRe.MatchString(in.Instance) {
		return nil, nil, errors.New("实例名不合法")
	}
	if in.Entry == "" || in.Entry == in.Host {
		return nil, nil, errors.New("请选一台别的主机当入口")
	}
	domain := strings.ToLower(strings.TrimSpace(in.Domain))
	if in.Mode != "check" || domain != "" {
		if ip, err := netcfg.ValidAddress(domain); err != nil || ip || strings.Contains(domain, ":") {
			return nil, nil, errors.New("域名只能是不带端口的域名，比如 app.example.com")
		}
	}
	ha := s.installedRecords(ctx, a, []string{in.Host})[0]
	if ha.Error != "" {
		return nil, nil, errors.New(ha.Host + "：" + ha.Error)
	}
	var rec *apps.Record
	for i := range ha.Installed {
		if ha.Installed[i].Instance == in.Instance {
			rec = &ha.Installed[i].Record
		}
	}
	if rec == nil {
		return nil, nil, errors.New(in.Host + " 上没有实例 " + in.Instance)
	}
	app, ok := s.apps.Get(rec.App)
	if !ok || app.Type != apps.TypeCompose {
		return nil, nil, errors.New(in.Instance + "：只有目录里的容器应用能这样公开")
	}
	if app.Version != rec.Version {
		return nil, nil, errors.New(in.Instance + " 有新版本 " + app.Version + "：先更新，再公开")
	}
	bindParam := ""
	for _, p := range app.Params {
		if p.Type == "bind" {
			bindParam = p.Name
			break
		}
	}
	if bindParam == "" {
		return nil, nil, errors.New(app.Title + " 不能改监听地址，不能这样公开")
	}
	guide, err := app.GuideFor(*rec)
	if err != nil || guide == nil {
		return nil, nil, errors.New(app.Title + " 没有网页面板")
	}
	port, path := 0, "/"
	for _, o := range guide.Open {
		if o.Panel {
			port, _ = strconv.Atoi(o.Port)
			if o.Path != "" {
				path = o.Path
			}
		}
	}
	if port <= 0 {
		return nil, nil, errors.New(app.Title + " 没有开网页面板（先在“修改设置”里打开它）")
	}
	_, ast, err := s.detect(ctx, a, in.Host)
	if err != nil {
		return nil, nil, errors.New(in.Host + "：" + err.Error())
	}
	_, est, err := s.detect(ctx, a, in.Entry)
	if err != nil {
		return nil, nil, errors.New(in.Entry + "：" + err.Error())
	}
	tunnel, via := tunnelBetween(ast, est)
	if tunnel == "" || !apps.ValidBind(tunnel) {
		return nil, nil, errors.New(in.Host + " 和 " + in.Entry + " 之间还没有隧道：先在“网络”页用 WireGuard 或 Tailscale 把两台主机连起来")
	}
	view := &exposeView{Tunnel: tunnel, Via: via, Port: port, Bind: rec.Params[bindParam]}
	req := netcfg.SiteRequest{Address: domain, Kind: "proxy", Port: port, Upstream: tunnel}
	switch {
	case !est.Caddy.Installed:
		return nil, nil, errors.New(in.Entry + " 上还没有装 Caddy：先在它的“网络”页装上（证书由 Caddy 自动申请）")
	case est.SNIRoute != nil:
		req.ViaSNI, view.Server, view.SNI = true, "caddy", true
	default:
		req.Server, view.Server = "caddy", "caddy"
	}
	view.URL = "https://" + domain + path
	if domain == "" {
		view.URL = ""
	}
	if in.Mode == "check" {
		return view, nil, nil
	}
	siteCmd, site, err := netcfg.SiteAddCommand(est, req)
	if err != nil {
		return nil, nil, errors.New(in.Entry + "：" + err.Error())
	}
	// 撤回这个站点：站点文件还在才撤（站点那一步自己失败时已经撤下了），分流表里 Hostower 加的那一行一起删。
	after := est
	after.Sites = append(append([]netcfg.Site{}, est.Sites...), site)
	if site.Public != "" {
		after.SNI = append([]netcfg.SNIMap{}, est.SNI...)
		after.AddSNIEntry(site.Public, site.Address)
	}
	rmCmd, err := netcfg.SiteRemoveCommand(after, site.Address)
	if err != nil {
		return nil, nil, err
	}
	undoSite := "if [ -e " + netcfg.SiteFile(site.Server, site.Address) + " ]; then " + rmCmd + "; fi"

	title := app.Title
	spec := &kernel.PlanSpec{Intent: "经 " + in.Entry + " 的 " + domain + " 公开 " + in.Host + " 上的应用 " + title, Snippet: "app-expose:" + app.Name + "@" + app.Version}
	if view.Bind != tunnel {
		p, err := app.PlanConfigure(*rec, map[string]string{bindParam: tunnel}, nil)
		if err != nil {
			return nil, nil, err
		}
		back, err := app.PlanConfigure(*rec, map[string]string{bindParam: view.Bind}, nil)
		if err != nil {
			return nil, nil, err
		}
		if len(p.Secrets) > 0 || len(back.Secrets) > 0 {
			return nil, nil, errors.New("改监听地址不应该需要密钥")
		}
		spec.Steps = append(spec.Steps, kernel.PlanStep{Title: "把 " + title + " 的监听地址改成隧道地址 " + tunnel, Host: in.Host, Command: p.Command, Undo: back.Command})
	}
	spec.Steps = append(spec.Steps, kernel.PlanStep{Title: "在 " + in.Entry + " 上添加站点 " + domain + "，经隧道转到 " + net.JoinHostPort(tunnel, strconv.Itoa(port)), Host: in.Entry, Command: siteCmd, Undo: undoSite})
	inv := s.Kernel.Inventory()
	for _, st := range spec.Steps {
		h, _ := inv.Host(st.Host)
		lvl, _ := s.Kernel.Assess(h, st.Command, risk.L0)
		ul, _ := s.Kernel.Assess(h, st.Undo, risk.L0)
		lvl = risk.Max(lvl, ul)
		view.Level = risk.Max(view.Level, lvl)
		view.Steps = append(view.Steps, migrateStepView{Title: st.Title, Host: st.Host, Command: st.Command, Undo: st.Undo, Level: lvl})
	}
	return view, spec, nil
}

// appExpose 检查、预览或提交“用另一台主机的域名公开”。
func (s *Server) appExpose(w http.ResponseWriter, r *http.Request) {
	var in appExposeBody
	if !readJSON(w, r, &in) {
		return
	}
	switch in.Mode {
	case "check", "preview", "submit":
	default:
		writeErr(w, 400, "未知的操作")
		return
	}
	a := actor(sessionOf(r))
	view, spec, err := s.planExpose(r.Context(), a, in)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if in.Mode != "submit" {
		writeJSON(w, 200, map[string]any{"check": view})
		return
	}
	req, err := s.Kernel.SubmitPlan(r.Context(), a, *spec)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"request": req})
}

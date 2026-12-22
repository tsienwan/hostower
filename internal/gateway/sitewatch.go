package gateway

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/netcfg"
	"github.com/tsienwan/hostower/internal/notify"
)

// 网站检查：每 5 分钟由面板像普通访客一样请求一次各个站点（“网络”页里 Caddy、Nginx 的站点）的首页，
// 连不上、证书不对、返回 5xx 连续两次就通知（判断在 notify/sitehealth.go）；4xx 算正常，很多站点要登录。
// 站点地址来自主机上的配置文件，是不可信内容：只连域名、只连公网地址，不跟随跳到别的域名，限时、限响应头大小，
// 不带 Cookie 和任何凭据，也不走环境变量里的代理。返回的内容不读，只记状态码和用了多久。
// 有哪些站点用“网络”页同一段只读检测（L0）得到，一小时看一次；快要通知时再看一次，已经撤下的不报。
// 没有启用的通知渠道订阅“网站打不开”或“网站恢复正常”时整个检查不做。

const (
	siteWatchFirst = 2 * time.Minute
	siteWatchEvery = 5 * time.Minute
	siteListEvery  = time.Hour        // 站点列表多久重新看一次
	siteTimeout    = 15 * time.Second // 一次请求（含同域名跳转）最多多久
	siteParallel   = 8
	siteMaxPerHost = 50
	siteMaxHeader  = 64 << 10
	siteMaxHops    = 5
)

// siteWatchActor 是后台检查的发起人。它只做只读查询。
var siteWatchActor = kernel.Actor{ID: "system:site-watch", Name: "网站检查", Kind: kernel.System, Entry: "schedule"}

// siteTarget 是要检查的一个站点。
type siteTarget struct {
	Address string
	URL     string
	SelfTLS bool   // Caddy 自签的证书：不校验
	Down    string // 转发的目标没有程序在监听时，那个目标
}

// siteResult 是一个站点上次检查的结果。Problem 为空表示正常；private 表示域名解析到内网地址，没有检查。
type siteResult struct {
	At      int64  `json:"at"`
	Problem string `json:"problem,omitempty"`
	Code    int    `json:"code,omitempty"`
	MS      int64  `json:"ms,omitempty"`
	Error   string `json:"error,omitempty"`
	fails   int
}

const sitePrivate = "private"

func (r siteResult) bad() bool { return r.Problem != "" && r.Problem != sitePrivate }

type siteHost struct {
	at      time.Time
	targets []siteTarget
	results map[string]siteResult
}

// siteWatch 记着每台主机有哪些站点和上次检查的结果，只在内存里。
type siteWatch struct {
	mu    sync.Mutex
	hosts map[string]*siteHost
}

// remember 记下一次检测看到的站点；撤下了的连同结果一起丢掉。
func (w *siteWatch) remember(host string, st netcfg.Status, now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.hosts == nil {
		w.hosts = map[string]*siteHost{}
	}
	h := &siteHost{at: now, targets: siteTargets(st), results: map[string]siteResult{}}
	if old := w.hosts[host]; old != nil {
		for _, t := range h.targets {
			if r, ok := old.results[t.Address]; ok {
				h.results[t.Address] = r
			}
		}
	}
	w.hosts[host] = h
}

func (w *siteWatch) forget(host string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.hosts, host)
}

// targets 返回一台主机的站点和是什么时候看到的。
func (w *siteWatch) targets(host string) ([]siteTarget, time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if h := w.hosts[host]; h != nil {
		return h.targets, h.at
	}
	return nil, time.Time{}
}

// store 记下一次结果，返回连续第几次有问题。检查期间被撤下的站点不记，返回 0。
func (w *siteWatch) store(host, address string, r siteResult) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	h := w.hosts[host]
	if h == nil || !siteListed(h.targets, address) {
		return 0
	}
	if r.bad() {
		r.fails = h.results[address].fails + 1
	}
	h.results[address] = r
	return r.fails
}

// drop 丢掉一个站点的结果（关掉检查时）。
func (w *siteWatch) drop(host, address string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if h := w.hosts[host]; h != nil {
		delete(h.results, address)
	}
}

func siteListed(ts []siteTarget, address string) bool {
	for _, t := range ts {
		if t.Address == address {
			return true
		}
	}
	return false
}

// siteTargets 从检测结果里挑出能检查的站点：地址是域名的。
func siteTargets(st netcfg.Status) []siteTarget {
	var out []siteTarget
	for _, site := range st.Sites {
		u, err := url.Parse(st.SiteURL(site))
		if err != nil || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			continue
		}
		if _, _, ok := domainAddr(u.Host, "443"); !ok || siteListed(out, site.Address) {
			continue
		}
		t := siteTarget{Address: site.Address, URL: u.Scheme + "://" + u.Host, SelfTLS: site.TLS == "internal"}
		if site.Down {
			t.Down = site.Target
		}
		if out = append(out, t); len(out) == siteMaxPerHost {
			break
		}
	}
	return out
}

func (s *Server) siteWatchOn() bool {
	return s.Notify != nil && (s.Notify.Subscribed("site.down") || s.Notify.Subscribed("site.up"))
}

// RunSiteWatch 是网站检查的后台循环。
func (s *Server) RunSiteWatch(ctx context.Context) {
	t := time.NewTimer(siteWatchFirst)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if s.siteWatchOn() {
			s.siteWatchOnce(ctx, siteProbeFor)
		}
		t.Reset(siteWatchEvery)
	}
}

type siteProbe func(ctx context.Context, t siteTarget) siteResult

// siteProbeFor 选一台主机的站点怎么检查。模拟主机只有开发模式有，它的站点是假的，不真的连出去。
func siteProbeFor(h inventory.Host) siteProbe {
	if h.Executor == "sim" {
		return simSite
	}
	return probeSite
}

func (s *Server) siteWatchOnce(ctx context.Context, probeFor func(inventory.Host) siteProbe) {
	off := s.sitesOff(ctx)
	status := s.mcpStatus()
	type job struct {
		host   string
		target siteTarget
		probe  siteProbe
		res    siteResult
	}
	var jobs []*job
	for _, h := range s.Kernel.Inventory().Hosts() {
		if ctx.Err() != nil {
			return
		}
		if st := status[h.Name]; st.Known && !st.Online {
			continue // 主机离线另有通知
		}
		targets, at := s.sites.targets(h.Name)
		if time.Since(at) > siteListEvery {
			targets = s.siteRefresh(ctx, h.Name)
		}
		for _, t := range targets {
			if !off[h.Name][t.Address] {
				jobs = append(jobs, &job{host: h.Name, target: t, probe: probeFor(h)})
			}
		}
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, siteParallel)
	for _, j := range jobs {
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-slots; wg.Done() }()
			j.res = j.probe(ctx, j.target)
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return
	}
	// 两台以上主机的站点全都连不上：多半是面板自己这边断网了，这一轮不算数。
	hosts, reached := map[string]bool{}, false
	for _, j := range jobs {
		hosts[j.host] = true
		reached = reached || j.res.Problem != notify.SiteConnect
	}
	if len(hosts) > 1 && !reached {
		s.Log.Warn("网站检查：所有站点都连不上，可能是面板自己的网络有问题，这一轮不算", "sites", len(jobs))
		return
	}
	for host := range hosts {
		confirm := false
		for _, j := range jobs {
			if j.host == host && s.sites.store(host, j.target.Address, j.res) == 2 {
				confirm = true
			}
		}
		if confirm {
			s.siteRefresh(ctx, host) // 快要通知了：看看是不是已经撤下，顺便看转发的目标还在不在
		}
		now, _ := s.sites.targets(host)
		seen := map[string]bool{}
		var checks []notify.SiteCheck
		for _, j := range jobs {
			if j.host != host || !siteListed(now, j.target.Address) {
				continue
			}
			seen[j.target.Address] = true
			if j.res.Problem == sitePrivate {
				continue
			}
			c := notify.SiteCheck{Address: j.target.Address, URL: j.target.URL, Problem: j.res.Problem, Code: j.res.Code, Detail: j.res.Error}
			for _, t := range now {
				if t.Address == c.Address {
					c.Down = t.Down
				}
			}
			checks = append(checks, c)
		}
		s.Notify.SitesSeen(host, seen)
		s.Notify.SiteHealth(host, checks)
	}
}

// siteRefresh 重新看一遍一台主机有哪些站点；看不了时沿用上次的。
func (s *Server) siteRefresh(ctx context.Context, host string) []siteTarget {
	qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	s.detect(qctx, siteWatchActor, host) // 成功时 detect 自己会记下来
	targets, _ := s.sites.targets(host)
	return targets
}

// probeSite 请求一次站点的首页。
func probeSite(ctx context.Context, t siteTarget) siteResult {
	return probeWith(ctx, t, publicDialer.DialContext, nil)
}

// probeWith 的 dial 和 tlsConf 只为了测试能换掉。
func probeWith(ctx context.Context, t siteTarget, dial func(context.Context, string, string) (net.Conn, error), tlsConf *tls.Config) siteResult {
	start := time.Now()
	res := siteResult{At: start.UnixMilli()}
	ctx, cancel := context.WithTimeout(ctx, siteTimeout)
	defer cancel()
	if tlsConf == nil {
		tlsConf = &tls.Config{}
	}
	if t.SelfTLS {
		tlsConf.InsecureSkipVerify = true // 本来就是自签的证书，访客也要点“继续”；这里只看打不打得开，不发也不信任何内容
	}
	tr := &http.Transport{DialContext: dial, TLSClientConfig: tlsConf, DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: siteMaxHeader}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= siteMaxHops || !strings.EqualFold(req.URL.Hostname(), via[0].URL.Hostname()) || !sitePort(req.URL, via[0].URL) {
			return http.ErrUseLastResponse // 跳到别处：这个站点自己是好的，不跟过去
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.URL+"/", nil)
	if err != nil {
		res.Problem, res.Error = notify.SiteConnect, err.Error()
		return res
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Hostower site check)")
	resp, err := client.Do(req)
	res.MS = time.Since(start).Milliseconds()
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // 去掉前面的“Get "网址":”
		}
		var ce *tls.CertificateVerificationError
		var de *net.DNSError
		switch {
		case errors.Is(err, errNotPublic):
			return siteResult{At: res.At, Problem: sitePrivate}
		case errors.As(err, &ce):
			res.Problem, res.Error = notify.SiteCert, ce.Err.Error()
		case errors.As(err, &de):
			res.Problem, res.Error = notify.SiteConnect, "lookup "+de.Name+": "+de.Err // 不带面板用的 DNS 服务器地址
		default:
			res.Problem, res.Error = notify.SiteConnect, err.Error()
		}
		return res
	}
	resp.Body.Close() // 只要状态码，内容不读
	res.Code = resp.StatusCode
	if resp.StatusCode >= 500 {
		res.Problem = notify.SiteHTTP
	}
	return res
}

// sitePort 报告跳转后的端口是不是还能跟：和原来一样，或者是网站的默认端口。
func sitePort(to, from *url.URL) bool {
	p := to.Port()
	return p == "" || p == "80" || p == "443" || p == from.Port()
}

// simSite 是模拟主机的结果：转发的目标没有程序在监听就是 502。
func simSite(_ context.Context, t siteTarget) siteResult {
	res := siteResult{At: time.Now().UnixMilli(), Code: 200, MS: 40}
	for _, c := range t.Address {
		res.MS += int64(c) % 23
	}
	if t.Down != "" {
		res.Code, res.Problem = 502, notify.SiteHTTP
	}
	return res
}

// sitesOff 返回关掉了检查的站点：主机 → 地址。
func (s *Server) sitesOff(ctx context.Context) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	rows, err := s.DB.QueryContext(ctx, "SELECT host, address FROM site_checks_off")
	if err != nil {
		s.Log.Warn("读取关掉的网站检查失败", "err", err)
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var host, address string
		if rows.Scan(&host, &address) == nil {
			if out[host] == nil {
				out[host] = map[string]bool{}
			}
			out[host][address] = true
		}
	}
	return out
}

// siteCheckView 是页面上一个站点的检查情况；还没检查过时 At 是 0。不能检查的站点（地址是 IP）不在表里。
type siteCheckView struct {
	siteResult
	Off bool `json:"off,omitempty"`
}

func (s *Server) siteChecks(ctx context.Context, host string) map[string]siteCheckView {
	off := s.sitesOff(ctx)[host]
	out := map[string]siteCheckView{}
	s.sites.mu.Lock()
	defer s.sites.mu.Unlock()
	if h := s.sites.hosts[host]; h != nil {
		for _, t := range h.targets {
			out[t.Address] = siteCheckView{siteResult: h.results[t.Address], Off: off[t.Address]}
		}
	}
	return out
}

// siteCheckSwitch 对一个站点关掉或恢复检查。能批准请求的人都可以改，先写审计、写不进去就不改。
func (s *Server) siteCheckSwitch(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := s.Kernel.Inventory().Host(name); !ok {
		writeErr(w, 404, "主机不存在")
		return
	}
	if !actor(sessionOf(r)).CanApprove {
		writeErr(w, 403, "你的角色不能改网站检查")
		return
	}
	var in struct {
		Address string `json:"address"`
		On      bool   `json:"on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if targets, _ := s.sites.targets(name); !siteListed(targets, in.Address) {
		writeErr(w, 404, "这台主机上没有这个站点")
		return
	}
	msg := "不再检查这个网站能不能打开"
	if in.On {
		msg = "恢复检查这个网站能不能打开"
	}
	if err := s.auditErr(r, audit.Entry{Type: "site.check", Host: name, Message: msg, Detail: map[string]any{"address": in.Address, "on": in.On}}); err != nil {
		writeErr(w, 500, "写审计失败，没有修改")
		return
	}
	q := "INSERT OR IGNORE INTO site_checks_off (host, address) VALUES (?, ?)"
	if in.On {
		q = "DELETE FROM site_checks_off WHERE host = ? AND address = ?"
	}
	if _, err := s.DB.ExecContext(r.Context(), q, name, in.Address); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.sites.drop(name, in.Address)
	writeJSON(w, 200, map[string]any{"ok": true})
}

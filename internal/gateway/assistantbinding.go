package gateway

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/netcfg"
)

const (
	bindingSource      = "assistant-binding:"
	bindingUnavailable = "请检查两端的应用是否已安装并正在运行"
	bindingConflict    = "请先解除 Aleph 和 Hermes 的双向绑定"
	bindingMismatch    = "Aleph 和 Hermes 的绑定信息与实例或地址不符"
	bindingNoRoute     = "请先接通两台主机的隧道，或为 Aleph 设置 HTTPS 对外地址"
	bindingOldURL      = "Hermes 已信任另一个地址，请先核对 Aleph 的对外地址"
	bindingKey         = "请选择这个 Hermes 实例的接口密钥"
)

type bindingPeer struct {
	appTarget
	Route    string `json:"route"`
	Key      string `json:"key,omitempty"`
	URL      string `json:"hermesURL,omitempty"`
	AlephURL string `json:"alephURL,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Bound    bool   `json:"bound,omitempty"`
}

type bindingRef struct {
	appTarget
	ID string `json:"id"`
}

type bindingView struct {
	Peers   []bindingPeer `json:"peers"`
	Offline []string      `json:"offline"`
	Binding *bindingRef   `json:"binding,omitempty"`
	Problem string        `json:"problem,omitempty"`
}

type bindingBody struct {
	appTarget
	PeerHost string `json:"peerHost"`
	Peer     string `json:"peer"`
	Op       string `json:"op"`
	Key      string `json:"key"`
	URL      string `json:"hermesURL"`
	Route    string `json:"route"`
	AlephURL string `json:"alephURL"`
	ID       string `json:"id"`
	Preview  bool   `json:"preview"`
}

type bindingEnd struct {
	host string
	*installedView
}

func (e bindingEnd) ready() bool {
	if e.installedView == nil || !e.Known {
		return false
	}
	if e.App == "aleph" {
		main, ok := e.AlephContainer()
		return ok && main.State == "running" && !searchUnready.MatchString(main.Status)
	}
	return e.App == "hermes-docker" && e.MovedTo == "" && e.Type == apps.TypeCompose && apps.InstanceRe.MatchString(e.Instance) &&
		len(e.Containers) == 1 && e.Containers[0].Name == e.Instance && running(e.installedView) && !searchUnready.MatchString(e.Containers[0].Status)
}

func (e bindingEnd) target() appTarget { return appTarget{Host: e.host, Instance: e.Instance} }

func (e bindingEnd) other() *bindingRef {
	b := e.Binding
	if b == nil {
		return nil
	}
	if e.App == "aleph" && e.host == b.AlephHost && e.Instance == b.Aleph {
		return &bindingRef{appTarget{b.HermesHost, b.Hermes}, b.ID}
	}
	if e.App == "hermes-docker" && e.host == b.HermesHost && e.Instance == b.Hermes {
		return &bindingRef{appTarget{b.AlephHost, b.Aleph}, b.ID}
	}
	return nil
}

// 两个入口共用相同的配对方向，始终以主机和实例名共同定位。
func orderedEnds(src, dst bindingEnd) (a, h bindingEnd) {
	if src.App == "aleph" {
		return src, dst
	}
	return dst, src
}

func (s *Server) bindingKeys() map[string]bool {
	out := map[string]bool{}
	if s.Secrets == nil {
		return out
	}
	metas, err := s.Secrets.List()
	if err != nil {
		return out
	}
	for _, m := range metas {
		if name, ok := strings.CutPrefix(m.Name, "app/"); ok && apps.SecretNameRe.MatchString(name) && !strings.HasPrefix(name, "aleph-res-") {
			out[name] = true
		}
	}
	return out
}

// 只按安装或改设置的成功记录预选引用，不按名称猜测，不读取密钥内容。
// 旧安装记录被清理后允许所有者重新选一次，执行时再与所选容器比对。
func bindingKeyRefs(reqs []*kernel.Request, keys map[string]bool) map[appTarget]string {
	refs := map[appTarget]string{}
	for _, q := range reqs {
		if q.Input == nil || q.Input.Kind != "dotenv" || !(strings.HasPrefix(q.Snippet, "app:hermes-docker@") || strings.HasPrefix(q.Snippet, "app-config:hermes-docker@")) {
			continue
		}
		inst, ok := strings.CutSuffix(q.Input.Label, "/.env")
		if !ok || !apps.InstanceRe.MatchString(inst) {
			continue
		}
		for _, v := range q.Input.Env {
			if v.Env != "HERMES_API_KEY" {
				continue
			}
			name, valid := strings.CutPrefix(v.Ref, "app/")
			for _, t := range q.Targets {
				target := appTarget{t.Host, inst}
				if _, seen := refs[target]; !seen && t.State == "ok" {
					refs[target] = ""
					if valid && keys[name] {
						refs[target] = name
					}
				}
			}
		}
	}
	return refs
}

// 仅匹配本机唯一的 HTTPS 反代和 Hermes API 端口，不能误用控制台地址。
func bindingProxy(st *netcfg.Status, h bindingEnd) string {
	if st == nil {
		return ""
	}
	bind := h.Params["bind"]
	if bind == apps.BindAll {
		bind = apps.BindLocal
	}
	target := net.JoinHostPort(bind, h.Params["port"])
	var endpoint string
	for _, site := range st.Sites {
		if site.Kind != "proxy" || site.Target != target || !slices.Contains([]string{"auto", "le", "custom"}, site.TLS) {
			continue
		}
		addr := "https://" + site.Address
		if !apps.AlephPublicEndpoint(addr) {
			continue
		}
		if endpoint != "" && endpoint != addr {
			return ""
		}
		endpoint = addr
	}
	return endpoint
}

// 地址由服务端根据两端最新安装记录推导。前端只能给未识别到反代的远程 Hermes 补填 HTTPS。
func bindingRoute(a, h bindingEnd, st map[string]*netcfg.Status, id string) (apps.HermesBinding, string, string) {
	b := apps.HermesBinding{Version: 1, ID: id, AlephHost: a.host, Aleph: a.Instance, HermesHost: h.host, Hermes: h.Instance}
	public, old := a.Params["public_url"], h.Params["aleph_url"]
	if old != "" && (!apps.AlephPublicEndpoint(old) || old != public) {
		return b, "manual", bindingOldURL
	}
	if a.host == h.host {
		suffix := "-hw-ab-" + id[:20]
		b.AlephURL = "http://" + a.Instance + suffix + ":8660"
		if old != "" {
			b.AlephURL = old
		}
		b.HermesURL = "http://" + h.Instance + suffix + ":8642"
		return b, "docker", ""
	}
	if x, y := st[a.host], st[h.host]; x != nil && y != nil {
		l, r := appTunnelPair(*x, *y, a.Params["bind"], h.Params["bind"])
		if l != "" && r != "" && l != r {
			b.AlephURL = "http://" + net.JoinHostPort(l, a.Params["port"])
			if old != "" {
				b.AlephURL = old
			}
			b.HermesURL = "http://" + net.JoinHostPort(r, h.Params["port"])
			return b, "tunnel", ""
		}
	}
	if !apps.AlephPublicEndpoint(public) {
		return b, "manual", bindingNoRoute
	}
	b.AlephURL = public
	if b.HermesURL = bindingProxy(st[h.host], h); b.HermesURL != "" {
		return b, "https", ""
	}
	return b, "manual", ""
}

func (s *Server) assistantBinding(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	q, inv := r.URL.Query(), s.Kernel.Inventory()
	host, inst := q.Get("host"), q.Get("instance")
	if _, ok := inv.Host(host); !ok || !apps.InstanceRe.MatchString(inst) {
		fail(w, kernel.ErrNotFound)
		return
	}
	hosts := []string{host}
	add := func(n string) {
		if _, ok := inv.Host(n); ok && !slices.Contains(hosts, n) {
			hosts = append(hosts, n)
		}
	}
	if list := q.Get("hosts"); list != "" {
		for _, n := range strings.Split(list, ",") {
			add(strings.TrimSpace(n))
		}
	} else {
		for _, h := range inv.Hosts() {
			add(h.Name)
		}
	}
	if len(hosts) > maxAppTargets+1 {
		writeErr(w, 400, "一次最多查询 50 台主机")
		return
	}
	actor := actor(sessionOf(r))
	rows := s.installedRecords(r.Context(), actor, hosts)
	src := bindingEnd{host, findInstalled(rows[0], inst)}
	view := bindingView{Peers: []bindingPeer{}, Offline: []string{}}
	if !src.ready() {
		view.Problem = bindingUnavailable
		writeJSON(w, 200, view)
		return
	}
	view.Binding = src.other()
	if src.Binding != nil && view.Binding == nil {
		view.Problem = bindingMismatch
		writeJSON(w, 200, view)
		return
	}
	var ends []bindingEnd
	remote := []string{host}
	for _, row := range rows {
		if row.Error != "" {
			view.Offline = append(view.Offline, row.Host)
			continue
		}
		for i := range row.Installed {
			e := bindingEnd{row.Host, &row.Installed[i]}
			if e.App == src.App || (e.App != "aleph" && e.App != "hermes-docker") || e.MovedTo != "" {
				continue
			}
			ends = append(ends, e)
			if e.ready() && e.Binding == nil && src.Binding == nil && !slices.Contains(remote, row.Host) {
				remote = append(remote, row.Host)
			}
		}
	}
	var st map[string]*netcfg.Status
	if len(remote) > 1 {
		st = s.detectAll(r.Context(), actor, remote)
	}
	refs := bindingKeyRefs(s.Kernel.List(0), s.bindingKeys())
	for _, e := range ends {
		p := bindingPeer{appTarget: e.target(), Route: "manual", Bound: e.Binding != nil}
		switch {
		case !e.ready():
			p.Reason = bindingUnavailable
		case view.Binding != nil:
			if view.Binding.appTarget == p.appTarget && (e.Binding == nil || *e.Binding != *src.Binding) {
				view.Problem = bindingMismatch
			}
		case !p.Bound:
			a, h := orderedEnds(src, e)
			b, route, problem := bindingRoute(a, h, st, randomHex(16))
			p.Route, p.Reason = route, problem
			if route != "manual" && problem == "" {
				p.Key = refs[h.target()]
			}
			if route != "docker" && problem == "" {
				p.AlephURL = b.AlephURL
			}
			if route == "https" || route == "tunnel" {
				p.URL = b.HermesURL
			}
		}
		view.Peers = append(view.Peers, p)
	}
	writeJSON(w, 200, view)
}

func (s *Server) planAssistant(ctx context.Context, actor kernel.Actor, in bindingBody) (kernel.PlanSpec, error) {
	var empty kernel.PlanSpec
	hosts := []string{in.Host}
	if in.PeerHost != in.Host {
		hosts = append(hosts, in.PeerHost)
	}
	for _, n := range hosts {
		if _, ok := s.Kernel.Inventory().Host(n); !ok {
			return empty, kernel.ErrNotFound
		}
	}
	if !apps.InstanceRe.MatchString(in.Instance) || !apps.InstanceRe.MatchString(in.Peer) {
		return empty, errors.New(bindingUnavailable)
	}
	rows := s.installedRecords(ctx, actor, hosts)
	src, dst := bindingEnd{in.Host, findInstalled(rows[0], in.Instance)}, bindingEnd{in.PeerHost, findInstalled(rows[len(rows)-1], in.Peer)}
	if !src.ready() || !dst.ready() || src.App == dst.App {
		return empty, errors.New(bindingUnavailable)
	}
	a, h := orderedEnds(src, dst)
	if in.Op == "unbind" {
		if in.Key != "" || in.URL != "" || in.AlephURL != "" || in.Route != "" || a.Binding == nil || h.Binding == nil || *a.Binding != *h.Binding || a.Binding.ID != in.ID || a.other() == nil || h.other() == nil {
			return empty, errors.New(bindingMismatch)
		}
		return s.assistantSteps(a, h, *a.Binding, "", false)
	}
	if in.Op != "bind" || in.ID != "" {
		return empty, errors.New(bindingMismatch)
	}
	if a.Binding != nil || h.Binding != nil {
		return empty, errors.New(bindingConflict)
	}
	if !s.bindingKeys()[in.Key] {
		return empty, errors.New(bindingKey)
	}
	var st map[string]*netcfg.Status
	if len(hosts) > 1 {
		st = s.detectAll(ctx, actor, hosts)
	}
	b, route, problem := bindingRoute(a, h, st, randomHex(16))
	if problem != "" {
		return empty, errors.New(problem)
	}
	// 只把浏览器回传的地址用作比对，防止选择后隧道或反代发生变化。
	if in.Route != route || route == "docker" && (in.AlephURL != "" || in.URL != "") || route != "docker" && in.AlephURL != b.AlephURL {
		return empty, errors.New(bindingMismatch)
	}
	if route == "manual" {
		if !apps.AlephPublicEndpoint(in.URL) {
			return empty, errors.New(bindingMismatch)
		}
		b.HermesURL = in.URL
	} else if route != "docker" && in.URL != b.HermesURL {
		return empty, errors.New(bindingMismatch)
	}
	return s.assistantSteps(a, h, b, in.Key, route == "manual")
}

func (s *Server) assistantBindingSet(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	var in bindingBody
	if !readJSON(w, r, &in) {
		return
	}
	a := actor(sessionOf(r))
	plan, err := s.planAssistant(r.Context(), a, in)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if in.Preview {
		v := memoryPreview{Level: plan.Declared}
		inv := s.Kernel.Inventory()
		for _, st := range plan.Steps {
			host, _ := inv.Host(st.Host)
			level, _ := s.Kernel.Assess(host, st.Command, plan.Declared)
			if st.Undo != "" {
				undo, _ := s.Kernel.Assess(host, st.Undo, plan.Declared)
				level = risk.Max(level, undo)
			}
			v.Level = risk.Max(v.Level, level)
			v.Steps = append(v.Steps, migrateStepView{Title: st.Title, Host: st.Host, Command: st.Command, Undo: st.Undo, Level: level})
		}
		writeJSON(w, 200, map[string]any{"check": v})
		return
	}
	s.memoryMu.Lock()
	defer s.memoryMu.Unlock()
	release := s.reserveConnections(w, []appTarget{in.appTarget, {Host: in.PeerHost, Instance: in.Peer}}, true, false)
	if release == nil {
		return
	}
	defer release()
	req, err := s.Kernel.SubmitPlan(r.Context(), a, plan)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"request": req})
}

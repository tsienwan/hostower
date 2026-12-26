package gateway

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/netcfg"
)

// ---------- “已安装 → 记忆”：长期记忆（Hindsight）的状态 ----------
//
// 只有所有者看得到。页面上只有名字、数量、时间和大小，没有任何人的记忆内容，也没有密钥。
// 名单跟着实例走（实例目录里的 config.json），数字来自容器自己的健康检查，两样都是内核的只读查询。
// 改动见 appmemoryops.go。

// memoryKeyGrace 是一把用不上的密钥至少留多久再删。
const memoryKeyGrace = time.Hour

// memoryNewRef 是预览时占位的引用：预览不生成密钥。
const memoryNewRef = apps.MemorySecretPrefix + "new"

// memorySource 是记忆类请求的来源标记开头，后面是“实例名@版本”。
const memorySource = "app-memory:"

// 读不到容器状态时的几种状态；别的见 apps.MemoryOK 那一组。
const (
	memoryOffline    = "offline"    // 主机连不上
	memoryUnreadable = "unreadable" // 名单读不出来
)

// 名单里一个 Hermes 的几种状态。
const (
	linkOK      = "ok"
	linkMoved   = "moved"   // Hindsight 的地址变了，要重新接上
	linkStopped = "stopped" // 这个 Hermes 没在运行
	linkOffline = "offline" // 它的主机连不上
	linkMissing = "missing" // 找不到这个 Hermes 了
)

type memoryLinkView struct {
	Host     string `json:"host"`
	Instance string `json:"instance"`
	Size     int    `json:"size"`
	State    string `json:"state"`
}

type memoryPersonView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Gone bool   `json:"gone,omitempty"`
	// Rotating 表示密钥换到一半，新旧两把都能用。
	Rotating bool `json:"rotating,omitempty"`
	// Count 是这个人的几个数字；这次没读到时没有。
	Count *apps.MemoryCount `json:"count,omitempty"`
	Links []memoryLinkView  `json:"links"`
}

// memoryHermes 是可以选来接的一个 Hermes。
type memoryHermes struct {
	Host     string `json:"host"`
	Instance string `json:"instance"`
	// State 是 ok（能接）、linked（已经接着别人或别的 Hindsight）、stopped、tunnel（两台主机之间没有隧道）、offline（查不了它的网络）。
	State  string `json:"state"`
	Person string `json:"person,omitempty"` // 接着谁（名字）
	Other  string `json:"other,omitempty"`  // 接着的是别的 Hindsight 时，写它的“实例 · 主机”
	// Bind 表示接它要先改 Hindsight 的监听地址。
	Bind bool `json:"bind,omitempty"`
}

type memoryView struct {
	State string `json:"state"`
	// KeysOff 表示容器里的密钥和名单对不上，要点“修好”。
	KeysOff bool `json:"keysOff,omitempty"`
	// At 是数字的时间，没有数字时不带；Bytes 是一共占多少。
	At     *time.Time         `json:"at,omitempty"`
	Bytes  int64              `json:"bytes,omitempty"`
	Busy   string             `json:"busy,omitempty"` // 还没做完的请求
	Max    int                `json:"max"`            // 最多几个人
	Sizes  []int              `json:"sizes"`          // 每轮带多少的三档：少、适中、多
	People []memoryPersonView `json:"people"`
	// Hermes 只在请求带了 hermes=1 时有；Offline 是这时连不上的主机。
	Hermes  []memoryHermes `json:"hermes,omitempty"`
	Offline []string       `json:"offline,omitempty"`
}

// memoryState 是一个 Hindsight 现在的样子。
type memoryState struct {
	host  string
	rec   apps.Record
	app   *apps.App
	list  *apps.Memory // 名单；读不出来或主机连不上时为 nil
	st    apps.MemoryStatus
	state string
	// hosts 是查过的主机上装了什么：这台主机，和名单里 Hermes 所在的主机。
	hosts map[string]hostApps
	// 每次从已登记的两端重查隧道，避免把新密钥发给已经改作别用的旧地址。
	tunnels map[string]string
}

// loadMemory 查一个 Hindsight 的名单、容器状态和接着的 Hermes。主机连不上不算错误，写在 state 里。
func (s *Server) loadMemory(ctx context.Context, a kernel.Actor, host, inst string) (*memoryState, error) {
	if !apps.InstanceRe.MatchString(inst) {
		return nil, errors.New("实例名不合法")
	}
	if _, ok := s.Kernel.Inventory().Host(host); !ok {
		return nil, kernel.ErrNotFound
	}
	ms := &memoryState{host: host, hosts: map[string]hostApps{}}
	ha := s.installedRecords(ctx, a, []string{host})[0]
	ms.hosts[host] = ha
	if ha.Error != "" {
		ms.state = memoryOffline
		return ms, nil
	}
	x := findInstalled(ha, inst)
	if x == nil {
		return nil, errors.New(host + " 上没有实例 " + inst)
	}
	app, ok := s.apps.Get(x.App)
	if !ok || !app.Memory || x.Type != app.Type {
		return nil, errors.New(inst + "：这个应用没有记忆可管")
	}
	if x.MovedTo != "" {
		return nil, errors.New("这个实例已经迁到 " + x.MovedTo + " 了")
	}
	ms.rec, ms.app = x.Record, app
	cmd, err := apps.MemoryStatusCommand(inst)
	if err != nil {
		return nil, err
	}
	out, _, err := s.Kernel.Query(ctx, a, host, cmd)
	if err != nil {
		ms.state = memoryOffline
		return ms, nil
	}
	ms.st = apps.ParseMemoryStatus(inst, out)
	ms.state = ms.st.State
	list, err := apps.ParseMemory(x.Record)
	// 有名单文件却没解析出来的，不能当成空名单：那样会把已有的人和密钥都盖掉。
	if err != nil || list.Rev == "" && ms.st.HasList {
		ms.state = memoryUnreadable
		return ms, nil
	}
	ms.list = list
	var more []string
	for _, l := range list.Links {
		if _, known := s.Kernel.Inventory().Host(l.Host); known && l.Host != host && !slices.Contains(more, l.Host) {
			more = append(more, l.Host)
		}
	}
	for _, h := range s.installedRecords(ctx, a, more) {
		ms.hosts[h.Host] = h
	}
	if len(more) > 0 {
		nets := s.detectAll(ctx, a, append([]string{host}, more...))
		ms.tunnels = map[string]string{}
		bind, _ := ms.bind()
		for _, peer := range more {
			if mine, theirs := nets[host], nets[peer]; mine != nil && theirs != nil {
				ms.tunnels[peer] = appTunnel(*mine, *theirs, bind)
			}
		}
	}
	return ms, nil
}

func findInstalled(ha hostApps, inst string) *installedView {
	for i := range ha.Installed {
		if ha.Installed[i].Instance == inst {
			return &ha.Installed[i]
		}
	}
	return nil
}

// running 看这个实例的容器是不是都在运行。
func running(x *installedView) bool {
	return len(x.Containers) > 0 && !slices.ContainsFunc(x.Containers, func(c apps.Container) bool { return c.State != "running" })
}

func isHermes(x *installedView) bool { return boxedAgents[x.App] == "hermes" && x.MovedTo == "" }

// keysOff 看容器里的密钥是不是名单上的那一份。
func (ms *memoryState) keysOff() bool {
	return ms.list != nil && ms.list.Rev != "" && ms.state == apps.MemoryOK && ms.st.KeysRead && ms.st.Keys != ms.list.Keys
}

// url 是一个已经接着的 Hermes 现在应该用的地址；moved 表示它连不到这里了（地址变了，或者 Hindsight 不在它的容器网络里），
// 要重新接上。
func (ms *memoryState) url(l apps.MemoryLink) (u string, moved bool) {
	if l.Host == ms.host {
		u = apps.MemoryLocalURL(ms.rec.Instance)
		return u, l.URL != u || !slices.Contains(ms.st.Networks, apps.MemoryNetwork(l.Instance))
	}
	bind, port := ms.bind()
	u = "http://" + net.JoinHostPort(bind, port)
	return u, bind == apps.BindLocal || bind == apps.BindAll || ms.tunnels[l.Host] != bind || l.URL != u
}

// bind 是 Hindsight 现在的监听地址和端口。
func (ms *memoryState) bind() (addr, port string) {
	values, err := ms.app.Values(ms.rec.Params)
	if err != nil {
		return apps.BindLocal, ms.rec.Params["port"]
	}
	return values["bind"], values["port"]
}

func (ms *memoryState) linkState(l apps.MemoryLink) string {
	ha, ok := ms.hosts[l.Host]
	switch {
	case !ok:
		return linkMissing // 这台主机已经从面板里移走了
	case ha.Error != "":
		return linkOffline
	}
	x := findInstalled(ha, l.Instance)
	switch {
	case x == nil || !isHermes(x):
		return linkMissing
	case !running(x):
		return linkStopped
	}
	// Hindsight 的容器不在时看不出它在哪些网络里，不说成地址变了。
	if _, moved := ms.url(l); moved && ms.state != apps.MemoryMissing {
		return linkMoved
	}
	return linkOK
}

func (ms *memoryState) view() *memoryView {
	v := &memoryView{State: ms.state, KeysOff: ms.keysOff(), Max: apps.MemoryMaxPeople, Sizes: apps.MemorySizes, People: []memoryPersonView{}}
	if ms.st.People != nil {
		v.At, v.Bytes = &ms.st.At, ms.st.Bytes
	}
	if ms.list == nil {
		return v
	}
	for _, p := range ms.list.People {
		pv := memoryPersonView{ID: p.ID, Name: p.Name, Gone: p.Gone, Rotating: p.Next != "", Links: []memoryLinkView{}}
		if ms.st.People != nil {
			c := ms.st.People[p.ID] // 还没有记过东西的人，库里没有他的那一份：都是 0
			pv.Count = &c
		}
		for _, l := range ms.list.LinksOf(p.ID) {
			pv.Links = append(pv.Links, memoryLinkView{Host: l.Host, Instance: l.Instance, Size: l.Size, State: ms.linkState(l)})
		}
		v.People = append(v.People, pv)
	}
	return v
}

// memoryRequest 看一个请求是不是在管这个 Hindsight。
func memoryRequest(r *kernel.Request, host, inst string) bool {
	return strings.HasPrefix(r.Snippet, memorySource+inst+"@") &&
		slices.ContainsFunc(r.Targets, func(t *kernel.Target) bool {
			return t.Host == host && strings.Contains(t.Command, "/.hostower/apps/"+inst+`"`)
		})
}

func memoryPending(r *kernel.Request) bool {
	return r.State == kernel.StatePending || r.State == kernel.StateRunning
}

// memoryBusy 是这个 Hindsight 还没做完的请求的编号，没有时为空：等批准的只看“记忆”自己的，执行中的连更新、启停、备份也算。
func (s *Server) memoryBusy(host, inst string) string {
	for _, r := range s.Kernel.List(0) {
		if memoryPending(r) && memoryRequest(r, host, inst) || r.State == kernel.StateRunning && touchesApp(r, host, inst) {
			return r.ID
		}
	}
	return ""
}

// touchesApp 看一个请求的命令有没有碰到这个实例的目录。
func touchesApp(r *kernel.Request, host, inst string) bool {
	for _, t := range r.Targets {
		if t.Host != host {
			continue
		}
		for _, rest := range strings.Split(t.Command, "/.hostower/apps/"+inst)[1:] {
			if rest == "" || !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz0123456789-", rune(rest[0])) {
				return true
			}
		}
	}
	return false
}

// memoryHosts 是有“记忆”的请求没做完的主机：它会依次重启几台主机上的应用，这期间不自动更新。
func memoryHosts(reqs []*kernel.Request) map[string]bool {
	out := map[string]bool{}
	for _, r := range reqs {
		if memoryPending(r) && (strings.HasPrefix(r.Snippet, memorySource) || strings.HasPrefix(r.Snippet, alephResourcesSource) || strings.HasPrefix(r.Snippet, bindingSource)) {
			for _, t := range r.Targets {
				out[t.Host] = true
			}
		}
	}
	return out
}

// appMemory 是“记忆”页的数据。带 hermes=1 时另外列出能选来接的 Hermes（要查每台主机，打开“接上 Hermes”时才查）。
func (s *Server) appMemory(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	q := r.URL.Query()
	host, inst := q.Get("host"), q.Get("instance")
	a := actor(sessionOf(r))
	ms, err := s.loadMemory(r.Context(), a, host, inst)
	if err != nil {
		fail(w, err)
		return
	}
	v := ms.view()
	v.Busy = s.memoryBusy(host, inst)
	if ms.list != nil && v.Busy == "" {
		s.cleanMemoryKeys(r, ms)
	}
	if q.Get("hermes") == "1" && ms.list != nil {
		v.Hermes, v.Offline = s.memoryCandidates(r.Context(), a, ms)
	}
	writeJSON(w, 200, v)
}

// memoryOwner 是一个 Hermes 接着谁。
type memoryOwner struct {
	host, inst, person string
	conflict           bool
}

// memoryOwners 从各台主机上所有 Hindsight 的名单里找出每个 Hermes 接着谁，键是“主机/实例”。
func (s *Server) memoryOwners(all []hostApps) map[string]memoryOwner {
	out := map[string]memoryOwner{}
	for _, ha := range all {
		for _, x := range ha.Installed {
			app, ok := s.apps.Get(x.App)
			if !ok || !app.Memory || x.MovedTo != "" {
				continue
			}
			m, err := apps.ParseMemory(x.Record)
			if err != nil {
				continue
			}
			for _, l := range m.Links {
				key := l.Host + "/" + l.Instance
				_, conflict := out[key]
				out[key] = memoryOwner{ha.Host, x.Instance, m.Person(l.Person).Name, conflict}
			}
		}
	}
	return out
}

func (s *Server) allInstalled(ctx context.Context, a kernel.Actor) []hostApps {
	var names []string
	for _, h := range s.Kernel.Inventory().Hosts() {
		names = append(names, h.Name)
	}
	return s.installedRecords(ctx, a, names)
}

// memoryCandidates 列出各台主机上装过的容器版 Hermes，和它们能不能接；offline 是查不到的主机。
func (s *Server) memoryCandidates(ctx context.Context, a kernel.Actor, ms *memoryState) (list []memoryHermes, offline []string) {
	all := s.allInstalled(ctx, a)
	owners := s.memoryOwners(all)
	var far []string // 要看隧道的主机
	for _, ha := range all {
		if ha.Error != "" {
			offline = append(offline, ha.Host)
			continue
		}
		for i := range ha.Installed {
			x := &ha.Installed[i]
			if !isHermes(x) {
				continue
			}
			c := memoryHermes{Host: ha.Host, Instance: x.Instance, State: linkOK}
			if o, linked := owners[ha.Host+"/"+x.Instance]; linked {
				c.State, c.Person = "linked", o.person
				if o.host != ms.host || o.inst != ms.rec.Instance {
					c.Other = o.inst + " · " + o.host
				}
			} else if !running(x) {
				c.State = linkStopped
			} else if ha.Host != ms.host && !slices.Contains(far, ha.Host) {
				far = append(far, ha.Host)
			}
			list = append(list, c)
		}
	}
	if len(far) == 0 {
		return list, offline
	}
	nets := s.detectAll(ctx, a, append([]string{ms.host}, far...))
	bind, _ := ms.bind()
	for i := range list {
		c := &list[i]
		if c.State != linkOK || c.Host == ms.host {
			continue
		}
		mine, theirs := nets[ms.host], nets[c.Host]
		if mine == nil || theirs == nil {
			c.State = linkOffline
			continue
		}
		addr := appTunnel(*mine, *theirs, bind)
		if addr == "" {
			c.State = "tunnel"
			continue
		}
		c.Bind = bind != addr
	}
	return list, offline
}

// detectAll 并行读几台主机的网络情况；读不到的不在结果里。
func (s *Server) detectAll(ctx context.Context, a kernel.Actor, hosts []string) map[string]*netcfg.Status {
	out := map[string]*netcfg.Status{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for _, h := range hosts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if _, st, err := s.detect(ctx, a, h); err == nil {
				mu.Lock()
				out[h] = &st
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return out
}

// cleanMemoryKeys 删掉用不上的旧密钥：名单里的人换下来的，和没做成的请求留下的。
// 名单读不到、有请求没做完时不来这里；还有哪台主机查不到、或者别的 Hindsight 的名单还引用着，也不删。
func (s *Server) cleanMemoryKeys(r *http.Request, ms *memoryState) {
	if s.Secrets == nil {
		return
	}
	s.memoryMu.Lock()
	defer s.memoryMu.Unlock()
	keep := map[string]bool{}
	for _, k := range ms.list.KeyLines() {
		keep[k.Ref] = true
	}
	stale := map[string]bool{}
	add := func(ref string) {
		if strings.HasPrefix(ref, apps.MemorySecretPrefix) && ref != memoryNewRef && !keep[ref] {
			stale[ref] = true
		}
	}
	have := map[string]bool{}
	metas, err := s.Secrets.List()
	if err != nil {
		return
	}
	recent := time.Now().Add(-memoryKeyGrace)
	for _, m := range metas {
		// 刚生成的先留着：面板和主机断开时请求算失败，主机上的命令可能还在跑，跑完就用上了。
		if at, err := time.Parse(time.RFC3339, m.UpdatedAt); err != nil || at.After(recent) {
			continue
		}
		have[m.Name] = true
		for _, p := range ms.list.People {
			if strings.HasPrefix(m.Name, apps.MemorySecretPrefix+p.ID+"-") {
				add(m.Name)
			}
		}
	}
	reqs := s.Kernel.List(0)
	for _, q := range reqs {
		if !memoryPending(q) && memoryRequest(q, ms.host, ms.rec.Instance) {
			for _, ref := range memoryRefs(q) {
				add(ref)
			}
		}
	}
	for _, q := range reqs {
		if memoryPending(q) {
			for _, ref := range memoryRefs(q) {
				delete(stale, ref)
			}
		}
	}
	for ref := range stale {
		if !have[ref] {
			delete(stale, ref)
		}
	}
	if len(stale) == 0 {
		return
	}
	for _, ha := range s.allInstalled(r.Context(), actor(sessionOf(r))) {
		if ha.Error != "" {
			return
		}
		for _, x := range ha.Installed {
			if app, ok := s.apps.Get(x.App); !ok || !app.Memory {
				continue
			}
			m, err := apps.ParseMemory(x.Record)
			if err != nil {
				return
			}
			for _, k := range m.KeyLines() {
				delete(stale, k.Ref)
			}
		}
	}
	for ref := range stale {
		s.dropMemoryKey(r, ref, ms.host, ms.rec.Instance, "unused")
	}
}

// memoryRefs 是一个请求用到的各把密钥的引用名。
func memoryRefs(r *kernel.Request) []string {
	var out []string
	for _, t := range r.Targets {
		if t.Input == nil {
			continue
		}
		if t.Input.Ref != "" {
			out = append(out, t.Input.Ref)
		}
		for _, e := range t.Input.Env {
			out = append(out, e.Ref)
		}
	}
	return out
}

func (s *Server) dropMemoryKey(r *http.Request, ref, host, inst, why string) {
	// 先记审计，再清理。写不进去时保留旧密钥，下次检查再试。
	if err := s.auditErr(r, audit.Entry{Type: "memory.key.dropped", Message: "准备删除不再用的记忆密钥 " + ref, Detail: map[string]any{"ref": ref, "host": host, "instance": inst, "reason": why}}); err != nil {
		return
	}
	if err := s.Secrets.Delete(ref); err != nil {
		s.Log.Error("清理记忆密钥失败", "ref", ref)
	}
}

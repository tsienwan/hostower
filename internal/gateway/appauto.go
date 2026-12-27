package gateway

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tsienwan/hostower/internal/kernel"
)

// 应用自动发起更新：定时检查已安装的实例，发现新版本就以“系统”的身份提交更新请求，等人批准。
// 它不会自己批准任何东西。所有者在网页上当场验证后打开“应用更新自动执行”时，内核（kernel/appauto.go）
// 会对它发起的 L1 和已单独授权的 L2 请求放行；判断全在内核里，这里只能提出请求。
// 同一个实例的同一个新版本只发起一次：请求还在等批准或执行中就不再提交；被人拒绝过就不再提交；
// 过期、失败、被取消的，隔一天再提交一次。
// 更新前要不要备份、更新后要不要删旧镜像由所有者设（appAutoOpts），默认都不做；两样都写在同一条更新命令里，照常判级。

const (
	appAutoKey      = "apps.autoupdate"
	appAutoStateKey = "apps.autoupdate.state"
	appAutoOptsKey  = "apps.autoupdate.options"
	appAutoEvery    = 6 * time.Hour
	appAutoFirst    = 2 * time.Minute
	appAutoRetry    = 24 * time.Hour
	appAutoForget   = 30 * 24 * time.Hour
)

// appAutoActor 是自动发起更新时的发起人。它只能发起，不能批准。
var appAutoActor = kernel.Actor{ID: kernel.AppUpdateActorID, Name: "应用自动更新", Kind: kernel.System, Entry: "schedule"}

type appAutoSent struct {
	Req string    `json:"req"`
	At  time.Time `json:"at"`
	// Denied 记下“人拒绝过这个版本”：内核只在内存里留最近的几百个请求，旧请求查不到以后也要记得。
	Denied bool `json:"denied,omitempty"`
}

// appAutoOpts 是自动发起的更新怎么做：先备份数据、更新成功后删掉换下来的镜像。
type appAutoOpts struct {
	Backup    bool `json:"backup"`
	RemoveOld bool `json:"removeOld"`
}

type appAuto struct {
	mu        sync.Mutex
	enabled   bool
	opts      appAutoOpts
	kick      chan struct{}
	running   bool
	lastRun   time.Time
	submitted int // 上一次检查提交了几个请求
	lastErr   string
	sent      map[string]appAutoSent // 主机/实例@版本 → 发起的请求
}

func (s *Server) loadAppAuto() {
	s.appAuto = &appAuto{kick: make(chan struct{}, 1), sent: map[string]appAutoSent{}}
	if s.DB == nil {
		return
	}
	var v string
	if s.DB.QueryRow("SELECT value FROM settings WHERE key = ?", appAutoKey).Scan(&v) == nil {
		s.appAuto.enabled = v == "1"
	}
	if s.DB.QueryRow("SELECT value FROM settings WHERE key = ?", appAutoOptsKey).Scan(&v) == nil {
		json.Unmarshal([]byte(v), &s.appAuto.opts)
	}
	if s.DB.QueryRow("SELECT value FROM settings WHERE key = ?", appAutoStateKey).Scan(&v) == nil {
		json.Unmarshal([]byte(v), &s.appAuto.sent)
	}
}

func (s *Server) saveSetting(key, value string) error {
	if s.DB == nil {
		return errors.New("设置存储不可用")
	}
	_, err := s.DB.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// RunAppUpdates 是自动发起更新的后台循环：启动后两分钟查一次，之后每 6 小时查一次；页面上点“立即检查”会提前查。
func (s *Server) RunAppUpdates(ctx context.Context) {
	t := time.NewTimer(appAutoFirst)
	defer t.Stop()
	events, unsubscribe := s.Kernel.Subscribe()
	defer unsubscribe()
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-events:
			// 所有者刚打开“应用更新自动执行”，或者改了备份、删旧镜像的选项：撤回还在等批准的自动更新请求，马上重新查一次，让它们按新设置提交。
			if d, _ := ev.Data.(map[string]any); ev.Type == "system" && (d["appAuto"] == true || d["appAutoOptions"] == true) {
				if n := s.withdrawPending(ctx); n > 0 {
					s.Log.Info("撤回了等批准的自动更新请求，按新设置重新提交", "requests", n)
				}
				s.appAuto.mu.Lock()
				on := s.appAuto.enabled
				s.appAuto.mu.Unlock()
				if on {
					s.autoUpdateOnce(ctx)
				}
				continue
			}
			// 人手动更新（或做了别的改动）之后，还在等批准的自动更新请求可能已经用不着了：撤回它，免得批准一个已经完成的更新。
			if r, _ := ev.Data.(*kernel.Request); ev.Type == "request" && s.touchesPendingAuto(r) {
				if n := s.withdrawStale(ctx); n > 0 {
					s.Log.Info("撤回了用不着的自动更新请求", "requests", n)
				}
			}
			continue
		case <-t.C:
		case <-s.appAuto.kick:
			if !t.Stop() {
				select {
				case <-t.C:
				default:
				}
			}
		}
		s.appAuto.mu.Lock()
		on := s.appAuto.enabled
		s.appAuto.mu.Unlock()
		if on {
			s.autoUpdateOnce(ctx)
		}
		t.Reset(appAutoEvery)
	}
}

func (s *Server) autoUpdateOnce(ctx context.Context) {
	aa := s.appAuto
	aa.mu.Lock()
	if aa.running {
		aa.mu.Unlock()
		return
	}
	aa.running = true
	aa.mu.Unlock()
	s.withdrawStale(ctx)
	submitted, err := s.autoUpdateCheck(ctx)
	aa.mu.Lock()
	defer aa.mu.Unlock()
	aa.running, aa.lastRun, aa.submitted, aa.lastErr = false, time.Now(), submitted, ""
	if err != nil {
		aa.lastErr = err.Error()
		s.Log.Warn("应用自动更新检查失败", "err", err)
	}
	if raw, err := json.Marshal(aa.sent); err == nil {
		s.saveSetting(appAutoStateKey, string(raw))
	}
}

// shouldSend 判断一个“实例的新版本”要不要（再）发起更新请求。调用时持有锁。
func (aa *appAuto) shouldSend(k *kernel.Kernel, key string, now time.Time) bool {
	prev, ok := aa.sent[key]
	if !ok {
		return true
	}
	if prev.Denied {
		return false // 人拒绝过这个版本：不再打扰
	}
	r, err := k.Get(prev.Req)
	if err == nil {
		switch r.State {
		case kernel.StatePending, kernel.StateRunning:
			return false // 还在等批准或执行中
		case kernel.StateDenied:
			prev.Denied = true
			aa.sent[key] = prev // 存下来：这个请求以后从内核里掉出去了也记得
			return false
		}
	}
	return now.Sub(prev.At) >= appAutoRetry
}

// autoKey 是“这个实例的这个新版本”的记录键；没有可以自动发起的更新时 ok 为 false。
func autoKey(host string, x installedView) (string, bool) {
	if (x.Update == "" && !x.Rebuilt && x.Newer == "") || !x.Known || x.MovedTo != "" {
		return "", false
	}
	version := cmp.Or(x.recordVersion, x.Version)
	switch {
	case x.Update != "":
		return host + "/" + x.Instance + "@" + x.Update, true
	case x.Newer != "":
		return host + "/" + x.Instance + "@" + version + "^" + x.Newer, true // 同一个上游新版本只发起一次
	default:
		return host + "/" + x.Instance + "@" + version + "#" + x.Remote, true // 同一个新构建只发起一次
	}
}

// keyHost 取出记录键里的主机名。
func keyHost(key string) string {
	host, _, _ := strings.Cut(key, "/")
	return host
}

// pendingAuto 列出还在等批准的自动更新请求：请求 → 它覆盖的记录键。
func (s *Server) pendingAuto() map[string][]string {
	aa := s.appAuto
	aa.mu.Lock()
	defer aa.mu.Unlock()
	out := map[string][]string{}
	for key, v := range aa.sent {
		if r, err := s.Kernel.Get(v.Req); err == nil && r.State == kernel.StatePending {
			out[v.Req] = append(out[v.Req], key)
		}
	}
	return out
}

// withdrawStale 撤回已经用不着的自动更新请求：它要更新的实例已经被人手动更新过（或者卸载了、换了版本）。
// 只撤回涉及的每台主机都查得到、并且每个实例都不再需要这次更新的请求；撤回以“应用自动更新”的身份取消，照常写审计。
// 它只取消自己发起、还在等批准的请求，不批准、不执行任何东西。返回撤回了几个。
func (s *Server) withdrawStale(ctx context.Context) int {
	pending := s.pendingAuto()
	if len(pending) == 0 {
		return 0
	}
	seen := map[string]bool{}
	var hosts []string
	for _, keys := range pending {
		for _, key := range keys {
			if h := keyHost(key); !seen[h] {
				seen[h] = true
				hosts = append(hosts, h)
			}
		}
	}
	sort.Strings(hosts)
	current := map[string]bool{}
	failed := map[string]bool{}
	for start := 0; start < len(hosts); start += maxAppTargets {
		end := min(start+maxAppTargets, len(hosts))
		for _, ha := range s.installedOn(ctx, appAutoActor, hosts[start:end]) {
			if ha.Error != "" {
				failed[ha.Host] = true
				continue
			}
			for _, x := range ha.Installed {
				if key, ok := autoKey(ha.Host, x); ok {
					current[key] = true
				}
			}
		}
	}
	n := 0
	for id, keys := range pending {
		stale := true
		for _, key := range keys {
			if failed[keyHost(key)] || current[key] {
				stale = false
				break
			}
		}
		if !stale {
			continue
		}
		if _, err := s.Kernel.Cancel(ctx, id, appAutoActor); err != nil {
			s.Log.Warn("撤回用不着的自动更新请求失败", "request", id, "err", err)
			continue
		}
		n++
	}
	return n
}

// withdrawPending 撤回所有还在等批准的自动更新请求，并忘掉它们，下一次检查会重新提交。返回撤回了几个。
func (s *Server) withdrawPending(ctx context.Context) int {
	n := 0
	for id, keys := range s.pendingAuto() {
		if _, err := s.Kernel.Cancel(ctx, id, appAutoActor); err != nil {
			s.Log.Warn("撤回等批准的自动更新请求失败", "request", id, "err", err)
			continue
		}
		s.appAuto.mu.Lock()
		for _, key := range keys {
			delete(s.appAuto.sent, key)
		}
		s.appAuto.mu.Unlock()
		n++
	}
	return n
}

// touchesPendingAuto 判断一个刚执行成功的请求是不是动过还有自动更新请求在等批准的主机。
func (s *Server) touchesPendingAuto(r *kernel.Request) bool {
	if r == nil || r.State != kernel.StateDone || r.Actor.ID == appAutoActor.ID {
		return false
	}
	hosts := map[string]bool{}
	for _, keys := range s.pendingAuto() {
		for _, key := range keys {
			hosts[keyHost(key)] = true
		}
	}
	for _, t := range r.Targets {
		if hosts[t.Host] {
			return true
		}
	}
	return false
}

func (s *Server) autoUpdateCheck(ctx context.Context) (int, error) {
	var hosts []string
	for _, h := range s.Kernel.Inventory().Hosts() {
		hosts = append(hosts, h.Name)
	}
	if len(hosts) == 0 {
		return 0, nil
	}
	now := time.Now()
	type group struct {
		app, version string
		newTags      map[appTarget]map[string]string
		targets      []appTarget
		keys         []string
	}
	// 分开发起，避免同一版本里还未授权的实例被连带放行，或挡住已授权的实例。
	allowed := map[[3]string]bool{}
	if s.Kernel.AppAuto().On {
		for _, g := range s.Kernel.AppAutoL2() {
			if !g.Stale {
				allowed[[3]string{g.Host, g.App, g.Instance}] = true
			}
		}
	}
	scopes := map[string]string{}
	for _, host := range hosts {
		scopes[host] = s.Kernel.AppHostScope(host)
	}
	groups := map[string]*group{}
	var order []string
	var failed []string
	var errs []string
	aa := s.appAuto
	inUse := memoryHosts(s.Kernel.List(0))
	for start := 0; start < len(hosts); start += maxAppTargets {
		end := min(start+maxAppTargets, len(hosts))
		for _, ha := range s.installedOn(ctx, appAutoActor, hosts[start:end]) {
			if ha.Error != "" {
				failed = append(failed, ha.Host)
				continue
			}
			if inUse[ha.Host] {
				continue // “记忆”正在改这台主机上的应用：下一轮再看
			}
			for _, x := range ha.Installed {
				key, ok := autoKey(ha.Host, x)
				if !ok {
					continue
				}
				aa.mu.Lock()
				send := aa.shouldSend(s.Kernel, key, now)
				aa.mu.Unlock()
				if !send {
					continue
				}
				if x.tagErr != nil {
					errs = append(errs, x.App+"："+x.tagErr.Error())
					continue
				}
				target := cmp.Or(x.Update, x.Newer)
				if target == "" {
					target = updateLabel(x.Version, x.Tags)
				}
				gk := x.App + "@" + target
				// 换到某个标签和已有这个标签、只拉取新构建的核对条件不同。
				if x.Update == "" && x.Newer != "" {
					gk = "tag/" + gk
				}
				if allowed[[3]string{ha.Host, x.App, x.Instance}] {
					gk = "l2/" + gk
				}
				g := groups[gk]
				if g == nil {
					g = &group{app: x.App, version: target, newTags: map[appTarget]map[string]string{}}
					groups[gk] = g
					order = append(order, gk)
				}
				t := appTarget{Host: ha.Host, Instance: x.Instance}
				g.targets = append(g.targets, t)
				g.newTags[t] = x.newTags
				g.keys = append(g.keys, key)
			}
		}
	}
	sort.Strings(order)
	aa.mu.Lock()
	opts := aa.opts
	aa.mu.Unlock()
	submitted := 0
	for _, gk := range order {
		g := groups[gk]
		for start := 0; start < len(g.targets); start += maxAppTargets {
			end := min(start+maxAppTargets, len(g.targets))
			p, err := s.planAppAction(ctx, appAutoActor, appActionBody{Action: actUpdate, Version: g.version, Targets: g.targets[start:end], RemoveOld: opts.RemoveOld})
			note := ""
			if err == nil && opts.Backup {
				var saved bool
				if saved, err = s.autoBackupFirst(ctx, appAutoActor, p); saved {
					note = "，先备份数据"
				}
			}
			if err == nil {
				err = s.bindAutoUpdates(p, g.targets[start:end], g.app, g.version, g.newTags, scopes)
			}
			if err != nil {
				errs = append(errs, gk+"："+err.Error())
				continue
			}
			// 检查索引与渲染备份命令期间，所有者可能已经关停正在进行的自动检查。
			aa.mu.Lock()
			stopped := aa.running && !aa.enabled
			aa.mu.Unlock()
			if stopped {
				return submitted, nil
			}
			intent := func(n int) string { return actionIntent(appActionNames[actUpdate], p.items, n, note) }
			reqs, err := s.submitPlanned(ctx, appAutoActor, p.plan, kernel.Strategy{Concurrency: 4, StopOnError: true}, intent, "app-auto:"+g.app+"@"+g.version)
			submitted += len(reqs)
			if err != nil {
				errs = append(errs, gk+"："+err.Error())
			}
			if len(reqs) > 0 {
				aa.mu.Lock()
				for _, key := range g.keys[start:end] {
					aa.sent[key] = appAutoSent{Req: reqs[0].ID, At: now}
				}
				aa.mu.Unlock()
			}
		}
	}
	aa.mu.Lock()
	for k, v := range aa.sent {
		if now.Sub(v.At) > appAutoForget {
			delete(aa.sent, k)
		}
	}
	aa.mu.Unlock()
	if len(errs) > 0 {
		return submitted, errors.New(errs[0])
	}
	if len(failed) > 0 && len(failed) == len(hosts) {
		return submitted, errors.New("所有主机都查不到已安装的应用")
	}
	return submitted, nil
}

func (s *Server) appAutoStatus(w http.ResponseWriter, r *http.Request) {
	aa := s.appAuto
	aa.mu.Lock()
	defer aa.mu.Unlock()
	out := map[string]any{"enabled": aa.enabled, "running": aa.running, "intervalHours": int(appAutoEvery / time.Hour), "submitted": aa.submitted, "exec": s.Kernel.AppAuto(), "options": aa.opts}
	if sess := sessionOf(r); sess != nil && sess.User.Role == "owner" {
		out["l2"] = s.Kernel.AppAutoL2()
	}
	if !aa.lastRun.IsZero() {
		out["lastRun"] = aa.lastRun.UnixMilli()
	}
	if aa.lastErr != "" {
		out["error"] = aa.lastErr
	}
	writeJSON(w, 200, out)
}

func (s *Server) appAutoSet(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	v, msg := "0", "关闭应用自动发起更新"
	if in.Enabled {
		v, msg = "1", "打开应用自动发起更新：发现新版本时以系统身份提交更新请求，等人批准"
	}
	if !s.mustAudit(w, r, "apps.autoupdate", msg, map[string]any{"enabled": in.Enabled}) {
		return
	}
	if err := s.saveSetting(appAutoKey, v); err != nil {
		writeErr(w, 500, "保存失败")
		return
	}
	s.appAuto.mu.Lock()
	was := s.appAuto.enabled
	s.appAuto.enabled = in.Enabled
	s.appAuto.mu.Unlock()
	if in.Enabled && !was {
		s.kickAppAuto()
	}
	s.appAutoStatus(w, r)
}

// appAutoOptions 改自动发起的更新怎么做。它只改命令里有没有备份和删旧镜像这两段，不改谁来批准。
func (s *Server) appAutoOptions(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	var in appAutoOpts
	if !readJSON(w, r, &in) {
		return
	}
	msg := map[appAutoOpts]string{
		{true, true}:   "自动更新应用时先备份数据，成功后删除旧镜像",
		{true, false}:  "自动更新应用时先备份数据，不删除旧镜像",
		{false, true}:  "自动更新应用时不备份数据，成功后删除旧镜像",
		{false, false}: "自动更新应用时不备份数据，也不删除旧镜像",
	}[in]
	if !s.mustAudit(w, r, "apps.autoupdate", msg, map[string]any{"backup": in.Backup, "removeOld": in.RemoveOld}) {
		return
	}
	raw, _ := json.Marshal(in)
	if err := s.saveSetting(appAutoOptsKey, string(raw)); err != nil {
		writeErr(w, 500, "保存失败")
		return
	}
	s.appAuto.mu.Lock()
	s.appAuto.opts = in
	s.appAuto.mu.Unlock()
	s.Kernel.Publish(kernel.Event{Type: "system", Data: map[string]any{"appAutoOptions": true}})
	s.appAutoStatus(w, r)
}

// appAutoExec 打开或关闭“应用更新自动执行”：和档位一样，只有所有者能在当场验证之后改（内核再核对一遍）。
func (s *Server) appAutoExec(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) || !s.requireVerified(w, r) {
		return
	}
	var in struct {
		On bool `json:"on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Kernel.SetAppAuto(r.Context(), actor(sessionOf(r)), in.On); err != nil {
		fail(w, err)
		return
	}
	s.appAutoStatus(w, r)
}

func (s *Server) appAutoCheck(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	s.appAuto.mu.Lock()
	on := s.appAuto.enabled
	s.appAuto.mu.Unlock()
	if !on {
		writeErr(w, 400, "自动发起更新没有打开")
		return
	}
	// 当场去仓库查：不用缓存里几个小时前的版本、摘要和标签列表。
	if s.appRegistry != nil {
		s.appRegistry.Forget()
	}
	s.kickAppAuto()
	s.appAutoStatus(w, r)
}

func (s *Server) kickAppAuto() {
	select {
	case s.appAuto.kick <- struct{}{}:
	default:
	}
}

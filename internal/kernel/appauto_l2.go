package kernel

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel/audit"
)

var ErrAppTargetChanged = errors.New("主机或应用实例已变化，请刷新后重试")

// AppUpdateTarget 由自动更新根据主机上重新读取的安装记录生成，和实际命令一起进摘要。
type AppUpdateTarget struct {
	Host, App, Instance, Version string
	HostScope                    string
}

type AppL2Grant struct {
	Host     string    `json:"host"`
	App      string    `json:"app"`
	Instance string    `json:"instance"`
	By       string    `json:"by"`
	At       time.Time `json:"at"`
	Stale    bool      `json:"stale,omitempty"`
}

type appL2Record struct {
	AppL2Grant
	Scope string `json:"scope"`
}

type appL2Config struct {
	Version int           `json:"version"`
	Grants  []appL2Record `json:"grants"`
}

func (k *Kernel) loadAppL2() {
	var raw string
	var c appL2Config
	if err := k.db.QueryRow("SELECT value FROM settings WHERE key = ?", audit.AppAutoL2Key).Scan(&raw); err == nil && json.Unmarshal([]byte(raw), &c) == nil && c.Version == 1 {
		k.appL2.Store(&c)
		return
	}
	k.appL2.Store(&appL2Config{Version: 1})
}

// AppHostScope 避免改址或替换同名主机时继承原授权。凭据只用引用名，不读凭据本体。
func (k *Kernel) AppHostScope(name string) string {
	h, ok := k.Inventory().Host(name)
	if !ok {
		return ""
	}
	return appHostScope(name, h)
}

func appHostScope(name string, h inventory.Host) string {
	return digest("app-auto-host", name, h.Executor, h.Addr, h.Credential, h.Source, string(h.Sensitivity))
}

func (k *Kernel) AppAutoL2() []AppL2Grant {
	grants := k.appL2.Load().Grants
	out := make([]AppL2Grant, 0, len(grants))
	for _, g := range grants {
		v := g.AppL2Grant
		v.Stale = g.Scope == "" || k.AppHostScope(g.Host) != g.Scope
		out = append(out, v)
	}
	return out
}

func (g appL2Record) matches(t AppUpdateTarget) bool {
	return t.Host == g.Host && t.App == g.App && t.Instance == g.Instance
}

// SetAppAutoL2 只有网页所有者刚验证过身份才可更改。撤销不依赖实例或主机仍在线。
func (k *Kernel) SetAppAutoL2(ctx context.Context, by Actor, t AppUpdateTarget, on bool) error {
	if err := k.checkTierActor(by); err != nil {
		return err
	}
	k.appAutoMu.Lock()
	defer k.appAutoMu.Unlock()
	if t.Host == "" || t.Instance == "" || t.App == "" {
		return ErrAppTargetChanged
	}
	if on {
		if !k.AppAuto().On {
			return errors.New("请先开启应用更新自动执行")
		}
		if t.HostScope == "" || t.HostScope != k.AppHostScope(t.Host) {
			return ErrAppTargetChanged
		}
	}
	cur := k.appL2.Load()
	next := appL2Config{Version: 1, Grants: slices.Clone(cur.Grants)}
	i := slices.IndexFunc(next.Grants, func(g appL2Record) bool { return g.matches(t) })
	if (i >= 0) == on {
		return ErrAppTargetChanged
	}
	msg := "已撤销此实例自动执行 L2 应用更新"
	if on {
		msg = "已允许此实例自动执行 L2 应用更新"
		next.Grants = append(next.Grants, appL2Record{AppL2Grant: AppL2Grant{Host: t.Host, App: t.App, Instance: t.Instance, By: by.Name, At: time.Now().UTC()}, Scope: t.HostScope})
	} else {
		next.Grants = slices.Delete(next.Grants, i, i+1)
	}
	b, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err = k.audit.AppendAppAutoL2(ctx, audit.Entry{Type: "system.app_auto_l2", Actor: by.Name, Host: t.Host, Entry: by.Entry, Message: msg, Detail: map[string]any{"on": on, "host": t.Host, "app": t.App, "instance": t.Instance}}, b); err != nil {
		return err
	}
	k.appL2.Store(&next)
	k.Publish(Event{Type: "system", Data: map[string]any{"appAutoL2": true}})
	return nil
}

// 不能根据用户可填的意图、命令文本或来源标签认定是应用自动更新。
func (k *Kernel) validAppUpdates(r *Request) bool {
	if r.Kind != "command" || r.Actor.Kind != System || r.Actor.ID != AppUpdateActorID || r.Actor.Entry != "schedule" || r.Schedule != "" || r.OneTime != "" || r.Input != nil || len(r.appUpdates) == 0 || len(r.Targets) == 0 {
		return false
	}
	hosts := map[string]bool{}
	for _, t := range r.Targets {
		hosts[t.Host] = false
	}
	seen := map[[2]string]bool{}
	for _, u := range r.appUpdates {
		key := [2]string{u.Host, u.Instance}
		if _, ok := hosts[u.Host]; !ok || seen[key] || u.Instance == "" || u.App == "" || u.Version == "" || r.Snippet != "app-auto:"+u.App+"@"+u.Version || u.HostScope == "" || u.HostScope != k.AppHostScope(u.Host) {
			return false
		}
		seen[key] = true
		hosts[u.Host] = true
	}
	for _, ok := range hosts {
		if !ok {
			return false
		}
	}
	return true
}

func (k *Kernel) appL2Release(r *Request) (string, bool) {
	if !k.validAppUpdates(r) {
		return "", false
	}
	grants := k.appL2.Load().Grants
	var reasons []string
	for _, u := range r.appUpdates {
		i := slices.IndexFunc(grants, func(g appL2Record) bool { return g.matches(u) && g.Scope == u.HostScope })
		if i < 0 {
			return "", false
		}
		g := grants[i]
		reasons = append(reasons, g.Host+"/"+g.Instance+" ("+g.App+") · "+g.By+" · "+g.At.Format(time.RFC3339))
	}
	return "L2 · " + strings.Join(reasons, "、"), true
}

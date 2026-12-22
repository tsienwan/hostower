package notify

import (
	"time"

	"github.com/tsienwan/hostower/internal/i18n"
)

// 应用健康：后台检查（gateway/appwatch.go）每隔几分钟看一遍各主机上应用实例的容器，把结果交到这里。
// 连续两次看到同一个实例有问题才通知（刚重启、正在拉镜像时会短暂不正常）；通知过以后恢复正常，再发一条恢复通知。
// 状态只在内存里：面板重启后从头看起，已经停着的应用会在两次检查后再提醒一次。

// AppCheck 是一个应用实例这次检查看到的状态。Problem 为空表示正常，否则是 AppStopped 这几种之一。
type AppCheck struct {
	Host     string
	Instance string
	Title    string // 应用名，比如 Lumibox
	Problem  string
	Detail   string // 有问题的容器和它的状态，比如“lumibox-app-1：Exited (1) 3 minutes ago”
}

// 应用的几种问题。
const (
	AppStopped    = "stopped"    // 有容器没在运行（退出了、没起来）
	AppRestarting = "restarting" // 有容器在反复重启
	AppUnhealthy  = "unhealthy"  // 容器在运行，但自带的健康检查不通过
	AppMissing    = "missing"    // 记录还在，容器不见了
)

// appTitle 是通知的标题：原因直接写进标题里，按渠道的语言翻译。
func appTitle(problem, app, host string) i18n.Text {
	switch problem {
	case AppRestarting:
		return i18n.Tx("应用在反复重启：{app}（{host}）", "app", app, "host", host)
	case AppUnhealthy:
		return i18n.Tx("应用健康检查不通过：{app}（{host}）", "app", app, "host", host)
	case AppMissing:
		return i18n.Tx("应用的容器不见了：{app}（{host}）", "app", app, "host", host)
	}
	return i18n.Tx("应用停止运行：{app}（{host}）", "app", app, "host", host)
}

// appBadAfter 是连续看到几次有问题才通知。
const appBadAfter = 2

type appTrack struct {
	bad       int
	announced bool
	since     time.Time
}

// AppHealth 记下一次检查的结果，到了该通知的时候发通知。
func (h *Hub) AppHealth(c AppCheck) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.appState == nil {
		h.appState = map[string]*appTrack{}
	}
	key := c.Host + "/" + c.Instance
	t := h.appState[key]
	if t == nil {
		t = &appTrack{}
		h.appState[key] = t
	}
	// 维护中不计数，也不说恢复：结束以后的检查照常判断（通知过的留着标记，好了再说一声）。
	if h.inMaintLocked(c.Host, time.Now()) {
		if !t.announced {
			delete(h.appState, key)
		}
		return
	}
	link := "/apps?tab=installed&host=" + c.Host
	if c.Problem == "" {
		if t.announced {
			h.queueLocked(Message{Event: "app.recovered", Severity: OK, Link: link,
				Title:  i18n.Tx("应用恢复正常：{app}（{host}）", "app", c.Title, "host", c.Host),
				Fields: []Field{f(i18n.Tx("主机"), c.Host), f(i18n.Tx("实例"), c.Instance)}})
		}
		delete(h.appState, key)
		return
	}
	if t.bad == 0 {
		t.since = time.Now()
	}
	t.bad++
	if t.announced || t.bad < appBadAfter {
		return
	}
	t.announced = true
	h.queueLocked(Message{Event: "app.down", Severity: Crit, Link: link,
		Title: appTitle(c.Problem, c.Title, c.Host),
		Fields: []Field{f(i18n.Tx("主机"), c.Host), f(i18n.Tx("实例"), c.Instance),
			f(i18n.Tx("容器"), clip(c.Detail, 300)), f(i18n.Tx("发现时间"), t.since.Format("2006-01-02 15:04:05"))}})
}

// AppPause 表示这个实例眼下有人在动它（启停、更新、改设置）：清掉计数，不当成故障。
func (h *Hub) AppPause(host, instance string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if t := h.appState[host+"/"+instance]; t != nil && !t.announced {
		delete(h.appState, host+"/"+instance)
	}
}

// AppsSeen 告诉通知中心这台主机上现在有哪些实例：卸载了的不再记着。
func (h *Hub) AppsSeen(host string, instances map[string]bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	prefix := host + "/"
	for key := range h.appState {
		if len(key) > len(prefix) && key[:len(prefix)] == prefix && !instances[key[len(prefix):]] {
			delete(h.appState, key)
		}
	}
}

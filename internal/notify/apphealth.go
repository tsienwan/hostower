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

// healthChange 是一次检查之后要不要说话。
type healthChange int

const (
	noChange healthChange = iota
	wentBad               // 连续两次有问题，该通知了
	wentGood              // 通知过以后恢复正常
)

// healthLocked 按“连续两次有问题才通知、恢复了再说一声”记下一次检查的结果，返回这次要不要通知和问题是什么时候开始的。
// 应用和网站共用。维护中不计数，也不说恢复：结束以后的检查照常判断（通知过的留着标记，好了再说一声）。
func (h *Hub) healthLocked(states map[string]*appTrack, key, host string, bad bool) (healthChange, time.Time) {
	t := states[key]
	if t == nil {
		t = &appTrack{}
		states[key] = t
	}
	if h.inMaintLocked(host, time.Now()) {
		if !t.announced {
			delete(states, key)
		}
		return noChange, time.Time{}
	}
	if !bad {
		delete(states, key)
		if t.announced {
			return wentGood, t.since
		}
		return noChange, time.Time{}
	}
	if t.bad == 0 {
		t.since = time.Now()
	}
	t.bad++
	if t.announced || t.bad < appBadAfter {
		return noChange, t.since
	}
	t.announced = true
	return wentBad, t.since
}

// AppHealth 记下一次检查的结果，到了该通知的时候发通知。
func (h *Hub) AppHealth(c AppCheck) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.appState == nil {
		h.appState = map[string]*appTrack{}
	}
	link := "/apps?tab=installed&host=" + c.Host
	switch change, since := h.healthLocked(h.appState, c.Host+"/"+c.Instance, c.Host, c.Problem != ""); change {
	case wentGood:
		h.queueLocked(Message{Event: "app.recovered", Severity: OK, Link: link,
			Title:  i18n.Tx("应用恢复正常：{app}（{host}）", "app", c.Title, "host", c.Host),
			Fields: []Field{f(i18n.Tx("主机"), c.Host), f(i18n.Tx("实例"), c.Instance)}})
	case wentBad:
		h.queueLocked(Message{Event: "app.down", Severity: Crit, Link: link,
			Title: appTitle(c.Problem, c.Title, c.Host),
			Fields: []Field{f(i18n.Tx("主机"), c.Host), f(i18n.Tx("实例"), c.Instance),
				f(i18n.Tx("容器"), clip(c.Detail, 300)), f(i18n.Tx("发现时间"), since.Format("2006-01-02 15:04:05"))}})
	}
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
	forgetGone(h.appState, host, instances)
}

// forgetGone 丢掉一台主机上已经不在 seen 里的记录。
func forgetGone(states map[string]*appTrack, host string, seen map[string]bool) {
	prefix := host + "/"
	for key := range states {
		if len(key) > len(prefix) && key[:len(prefix)] == prefix && !seen[key[len(prefix):]] {
			delete(states, key)
		}
	}
}

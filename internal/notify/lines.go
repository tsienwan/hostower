package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// 告警线：磁盘、内存、CPU 的使用率超过多少、持续多久才通知。默认的一套对所有主机生效，某台主机可以单独设某一项，或者关掉它。
// 恢复线不用设，自动比告警线低一段（见 clearGap）。存在设置表里，改动由网关先写审计再调 SetLines。

// Line 是一项资源的告警线。
type Line struct {
	Off     bool `json:"off,omitempty"`     // 这台主机上不看这一项（默认的一套不能关，不想要就在渠道里不订阅）
	Over    int  `json:"over,omitempty"`    // 使用率到百分之几开始计时
	Minutes int  `json:"minutes,omitempty"` // 持续多少分钟才通知
}

// Lines 是一套告警线，键是 disk | memory | cpu。
type Lines map[string]Line

// AlertLines 是全部设置：默认的一套，和单独设过的主机（只有单独设过的那几项）。
type AlertLines struct {
	V       int              `json:"v"`
	Default Lines            `json:"default"`
	Hosts   map[string]Lines `json:"hosts"`
}

const (
	alertLinesKey = "notify.alert_lines"
	minOver       = 20
	maxOver       = 99
	maxMinutes    = 24 * 60
)

// lineKinds 是可以设告警线的资源，按显示的顺序。
var lineKinds = []string{"disk", "memory", "cpu"}

// clearGap 是恢复线比告警线低多少：磁盘涨落慢，留得少一些。
var clearGap = map[string]int{"disk": 5, "memory": 10, "cpu": 10}

func defaultLines() Lines {
	return Lines{"disk": {Over: 90, Minutes: 5}, "memory": {Over: 90, Minutes: 5}, "cpu": {Over: 90, Minutes: 10}}
}

func (l Lines) clone() Lines {
	out := Lines{}
	for k, v := range l {
		out[k] = v
	}
	return out
}

func (a AlertLines) clone() AlertLines {
	out := AlertLines{V: a.V, Default: a.Default.clone(), Hosts: map[string]Lines{}}
	for h, l := range a.Hosts {
		out.Hosts[h] = l.clone()
	}
	return out
}

// For 返回一台主机某一项实际生效的告警线。
func (a AlertLines) For(host, kind string) Line {
	if l, ok := a.Hosts[host][kind]; ok {
		return l
	}
	return a.Default[kind]
}

// Of 返回一台主机三项实际生效的告警线。
func (a AlertLines) Of(host string) Lines {
	out := Lines{}
	for _, k := range lineKinds {
		out[k] = a.For(host, k)
	}
	return out
}

func (h *Hub) loadLines() {
	a := AlertLines{V: 1, Default: defaultLines(), Hosts: map[string]Lines{}}
	var raw string
	if h.db != nil && h.db.QueryRow("SELECT value FROM settings WHERE key = ?", alertLinesKey).Scan(&raw) == nil {
		var saved AlertLines
		if err := json.Unmarshal([]byte(raw), &saved); err != nil {
			h.log.Warn("保存的告警线读不出来，先用默认值", "err", err)
		} else {
			for _, k := range lineKinds {
				if l, ok := saved.Default[k]; ok {
					a.Default[k] = l
				}
			}
			for host, l := range saved.Hosts {
				a.Hosts[host] = l
			}
		}
	}
	h.lines = a
}

// Lines 返回当前的告警线设置。
func (h *Hub) Lines() AlertLines {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.lines.clone()
}

// CheckLines 校验一套告警线，返回整理好的。host 为空表示默认的一套：三项都要有，不能关。
func CheckLines(host string, in Lines) (Lines, error) {
	out := Lines{}
	for _, k := range lineKinds {
		l, ok := in[k]
		if !ok {
			if host == "" {
				return nil, errors.New("默认的告警线三项都要填")
			}
			continue
		}
		if l.Off {
			if host == "" {
				return nil, errors.New("默认的告警线不能关掉；不想收到这类通知，在通知渠道里不勾选它")
			}
			out[k] = Line{Off: true}
			continue
		}
		if l.Over < minOver || l.Over > maxOver {
			return nil, fmt.Errorf("告警线要在 %d%% 到 %d%% 之间", minOver, maxOver)
		}
		if l.Minutes < 1 || l.Minutes > maxMinutes {
			return nil, errors.New("持续时间要在 1 分钟到 24 小时之间")
		}
		out[k] = Line{Over: l.Over, Minutes: l.Minutes}
	}
	return out, nil
}

// SetLines 保存一套告警线（先用 CheckLines 校验过）。host 为空是默认的一套；主机的一套为空表示全部跟随默认。
// 生效的线变了的项重新计时。调高了或关掉了的，已经发过的告警作废：之后越过新的线会再通知，不补发“已回落”。
func (h *Hub) SetLines(host string, lines Lines) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	next := h.lines.clone()
	switch {
	case host == "":
		next.Default = lines.clone()
	case len(lines) == 0:
		delete(next.Hosts, host)
	default:
		next.Hosts[host] = lines.clone()
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if _, err := h.db.Exec("INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", alertLinesKey, string(raw)); err != nil {
		return err
	}
	old := h.lines
	h.lines = next
	for key, t := range h.resState {
		name, kind := splitResKey(key)
		was, now := old.For(name, kind), next.For(name, kind)
		if was == now {
			continue
		}
		t.overSince, t.clearSince = time.Time{}, time.Time{}
		if now.Off || now.Over > was.Over {
			t.loaded, t.alerted = true, false
			h.unmarkResourceLocked(name, kind)
		}
	}
	return nil
}

// rulesLocked 是一台主机现在要看的资源和它们的线。
func (h *Hub) rulesLocked(host string) []resourceRule {
	out := make([]resourceRule, 0, len(lineKinds))
	for _, k := range lineKinds {
		l := h.lines.For(host, k)
		if l.Off {
			continue
		}
		out = append(out, resourceRule{kind: k, over: float64(l.Over), clear: float64(l.Over - clearGap[k]), overFor: time.Duration(l.Minutes) * time.Minute, clearFor: clearFor})
	}
	return out
}

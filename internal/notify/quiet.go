package notify

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/i18n"
)

// 免打扰时段：每个渠道可以设一段时间（按保存时选的时区，可以跨零点）。时段里只发要紧的（严重程度是 Crit 的，和等待批准的），
// 其余的攒在 notify_held 表里，时段过了合成一条摘要发出；面板重启不丢。

// Quiet 是一个渠道的免打扰时段。
type Quiet struct {
	From string `json:"from"` // HH:MM
	To   string `json:"to"`   // HH:MM；比 From 早就是第二天
	TZ   string `json:"tz"`   // 时区名，如 Europe/Berlin
}

const (
	heldMax   = 500                // 每个渠道最多攒多少条，超出的丢最早的
	heldLines = 25                 // 摘要里最多列多少行
	heldRetry = 5 * time.Minute    // 摘要发不出去时隔多久再试
	heldKeep  = 3 * 24 * time.Hour // 一直发不出去的，攒这么久就不要了
)

func minuteOf(s string) (int, bool) {
	t, err := time.Parse("15:04", s)
	return t.Hour()*60 + t.Minute(), err == nil && len(s) == 5
}

func (q *Quiet) check() error {
	from, ok1 := minuteOf(q.From)
	to, ok2 := minuteOf(q.To)
	if !ok1 || !ok2 {
		return errors.New("免打扰的开始和结束时间不对，应该形如 23:00")
	}
	if from == to {
		return errors.New("免打扰的开始和结束时间不能一样")
	}
	if _, err := time.LoadLocation(q.TZ); err != nil || q.TZ == "" || q.TZ == "Local" {
		return errors.New("不认识的时区")
	}
	return nil
}

// at 报告 now 在不在时段里。
func (q *Quiet) at(now time.Time) bool {
	if q == nil {
		return false
	}
	loc, err := time.LoadLocation(q.TZ)
	from, ok1 := minuteOf(q.From)
	to, ok2 := minuteOf(q.To)
	if err != nil || !ok1 || !ok2 {
		return false
	}
	t := now.In(loc)
	m := t.Hour()*60 + t.Minute()
	if from < to {
		return m >= from && m < to
	}
	return m >= from || m < to
}

// urgent 报告一条通知要不要紧：要紧的在免打扰时段里也马上发。
func urgent(m Message) bool { return m.Severity == Crit || m.Event == "approval.pending" }

// heldText 是一条通知在摘要里的样子：标题，后面跟标题里没提到的主机和意图。
func heldText(lang string, m Message) string {
	s := m.Title.In(lang)
	for _, x := range m.Fields {
		if (x.Name.Key == hostField || x.Name.Key == "意图") && x.Value != "" && !strings.Contains(s, x.Value) {
			s += " · " + x.Value
		}
	}
	return clip(s, 120)
}

// hold 把一条不要紧的通知攒起来。
func (h *Hub) hold(c *Channel, m Message) error {
	if _, err := h.db.Exec("INSERT INTO notify_held (channel, at, severity, text) VALUES (?, ?, ?, ?)", c.ID, m.Time.UnixMilli(), string(m.Severity), heldText(c.Lang, m)); err != nil {
		return err
	}
	_, err := h.db.Exec("DELETE FROM notify_held WHERE channel = ? AND id NOT IN (SELECT id FROM notify_held WHERE channel = ? ORDER BY id DESC LIMIT ?)", c.ID, c.ID, heldMax)
	return err
}

type heldRow struct {
	id       int64
	at       time.Time
	severity Severity
	text     string
}

func (h *Hub) heldRows(channel string) ([]heldRow, error) {
	rows, err := h.db.Query("SELECT id, at, severity, text FROM notify_held WHERE channel = ? ORDER BY id", channel)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []heldRow
	for rows.Next() {
		var r heldRow
		var ms int64
		if err := rows.Scan(&r.id, &ms, &r.severity, &r.text); err != nil {
			return nil, err
		}
		r.at = time.UnixMilli(ms)
		out = append(out, r)
	}
	return out, rows.Err()
}

// heldCounts 是每个渠道攒着多少条。
func (h *Hub) heldCounts() map[string]int {
	out := map[string]int{}
	rows, err := h.db.Query("SELECT channel, COUNT(*) FROM notify_held GROUP BY channel")
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int
		if rows.Scan(&id, &n) == nil {
			out[id] = n
		}
	}
	return out
}

// digest 把攒着的通知合成一条。连着的、内容一样的并成一行。
func digest(c *Channel, rows []heldRow, now time.Time) Message {
	loc := time.Local
	if c.Quiet != nil {
		if l, err := time.LoadLocation(c.Quiet.TZ); err == nil {
			loc = l
		}
	}
	type line struct {
		first heldRow
		n     int
	}
	var ls []line
	sev := Info
	for _, r := range rows {
		if r.severity == Warn {
			sev = Warn
		}
		if n := len(ls); n > 0 && ls[n-1].first.text == r.text {
			ls[n-1].n++
			continue
		}
		ls = append(ls, line{r, 1})
	}
	m := Message{Event: "digest", Severity: sev, Time: now, Link: "/", Title: i18n.Tx("免打扰时段里的 {n} 条通知", "n", len(rows))}
	if skip := len(ls) - heldLines; skip > 0 {
		n := 0
		for _, l := range ls[:skip] {
			n += l.n
		}
		m.Lines = append(m.Lines, i18n.T(c.Lang, "更早的 {n} 条没有列出", "n", n))
		ls = ls[skip:]
	}
	// 攒了不止一天（发不出去、面板停过）时，光写几点分不清是哪天。
	layout := "15:04"
	if len(rows) > 0 && rows[len(rows)-1].at.Sub(rows[0].at) >= 24*time.Hour {
		layout = "01-02 15:04"
	}
	for _, l := range ls {
		s := l.first.at.In(loc).Format(layout) + "  " + l.first.text
		if l.n > 1 {
			s += fmt.Sprintf(" ×%d", l.n)
		}
		m.Lines = append(m.Lines, s)
	}
	return m
}

// releaseHeld 给过了免打扰时段的渠道发摘要。只在 worker 里调用，和 dispatch 不会同时跑。
func (h *Hub) releaseHeld(ctx context.Context, now time.Time) {
	counts := h.heldCounts()
	if len(counts) == 0 {
		return
	}
	h.mu.Lock()
	byID := map[string]*Channel{}
	for _, c := range h.channels {
		cc := *c
		byID[c.ID] = &cc
	}
	h.mu.Unlock()
	drop := func(id string, upTo int64) {
		if _, err := h.db.Exec("DELETE FROM notify_held WHERE channel = ? AND id <= ?", id, upTo); err != nil {
			h.log.Warn("清理攒着的通知失败", "err", err)
		}
	}
	for id := range counts {
		c := byID[id]
		if c != nil && c.Enabled && (c.Quiet.at(now) || now.Before(h.heldNext[id])) {
			continue
		}
		rows, err := h.heldRows(id)
		if err != nil || len(rows) == 0 {
			continue
		}
		last := rows[len(rows)-1].id
		if c == nil || !c.Enabled {
			drop(id, last) // 渠道删了或停用了：不用再告诉他
			continue
		}
		err = h.deliver(ctx, c, digest(c, rows, now))
		h.record(id, err)
		switch {
		case err == nil, errors.Is(err, errPushGone):
			drop(id, last)
			delete(h.heldNext, id)
		default:
			h.log.Warn("免打扰摘要发送失败，稍后再试", "channel", c.Name, "err", err)
			h.heldNext[id] = now.Add(heldRetry)
			if _, err := h.db.Exec("DELETE FROM notify_held WHERE channel = ? AND at < ?", id, now.Add(-heldKeep).UnixMilli()); err != nil {
				h.log.Warn("清理攒着的通知失败", "err", err)
			}
		}
	}
}

package notify

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/i18n"
)

func TestQuietAt(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	night := &Quiet{From: "23:00", To: "08:00", TZ: "Asia/Shanghai"}
	noon := &Quiet{From: "12:00", To: "14:30", TZ: "Europe/Berlin"}
	for _, c := range []struct {
		q    *Quiet
		now  string
		want bool
	}{
		{night, "2026-12-01T23:00:00+08:00", true},
		{night, "2026-12-02T00:00:00+08:00", true},
		{night, "2026-12-02T07:59:59+08:00", true},
		{night, "2026-12-02T08:00:00+08:00", false},
		{night, "2026-12-02T22:59:00+08:00", false},
		{night, "2026-12-01T16:00:00Z", true}, // 北京时间零点
		{noon, "2026-12-01T11:00:00Z", true},  // 冬令时：柏林 12:00
		{noon, "2026-07-01T10:00:00Z", true},  // 夏令时：柏林 12:00
		{noon, "2026-07-01T12:30:00Z", false},
		{nil, "2026-12-01T23:30:00+08:00", false},
		{&Quiet{From: "x", To: "08:00", TZ: "UTC"}, "2026-12-01T23:30:00Z", false}, // 读不懂的当没设，宁可吵到也不漏
	} {
		if got := c.q.at(at(c.now)); got != c.want {
			t.Errorf("%+v 在 %s：%v，应该是 %v", c.q, c.now, got, c.want)
		}
	}
	for _, q := range []Quiet{{"23:00", "23:00", "UTC"}, {"24:00", "08:00", "UTC"}, {"9:00", "10:00", "UTC"}, {"", "", "UTC"}, {"23:00", "08:00", ""}, {"23:00", "08:00", "Local"}, {"23:00", "08:00", "Mars/Base"}} {
		if q.check() == nil {
			t.Errorf("应该拒绝：%+v", q)
		}
	}
	if err := night.check(); err != nil {
		t.Error(err)
	}
}

func TestQuietHoldAndDigest(t *testing.T) {
	var tg captured
	fail := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail {
			http.Error(w, "down", 500)
			return
		}
		tg.handler(`{"ok":true}`)(w, r)
	}))
	defer srv.Close()
	telegramAPI = srv.URL
	defer func() { telegramAPI = "https://api.telegram.org" }()

	h := newHub(t)
	ctx := context.Background()
	// 一个现在正好在时段里的渠道。
	now := time.Now().UTC()
	quiet := &Quiet{From: now.Add(-time.Hour).Format("15:04"), To: now.Add(time.Hour).Format("15:04"), TZ: "UTC"}
	c, err := h.Save(Channel{Name: "tg", Kind: "telegram", Enabled: true, Events: []string{"approval.pending", "host.offline", "host.online", "host.disk"},
		Telegram: &TelegramConf{ChatID: "1"}, Quiet: quiet}, Secret{Token: "123456789:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"})
	if err != nil {
		t.Fatal(err)
	}
	msg := func(event string, sev Severity, title i18n.Text) Message {
		return Message{Event: event, Severity: sev, Time: time.Now(), Title: title, Fields: []Field{f(i18n.Tx("主机"), "web-1")}}
	}
	// 要紧的照发：离线（Crit）和等待批准。
	h.dispatch(ctx, msg("host.offline", Crit, i18n.Tx("主机离线：{host}", "host", "web-1")))
	h.dispatch(ctx, msg("approval.pending", Warn, i18n.Tx("有一个 {level} 请求等待批准", "level", "L1")))
	if tg.count() != 2 {
		t.Fatalf("要紧的应该马上发：%d", tg.count())
	}
	// 其余的攒着。
	h.dispatch(ctx, msg("host.online", OK, i18n.Tx("主机恢复在线：{host}", "host", "web-1")))
	h.dispatch(ctx, msg("host.disk", Warn, i18n.Tx("磁盘快满了")))
	if tg.count() != 2 {
		t.Fatal("时段里不要紧的不该发")
	}
	if _, st := h.Channels(); st[c.ID].Held != 2 {
		t.Fatalf("应攒着两条：%+v", st[c.ID])
	}
	h.releaseHeld(ctx, time.Now())
	if tg.count() != 2 {
		t.Fatal("时段没过不该发摘要")
	}

	// 面板重启不丢；发送失败时留着，隔一会儿再试。
	h2, err := New(h.db, h.secrets, slog.New(slog.NewTextHandler(io.Discard, nil)), h.base)
	if err != nil {
		t.Fatal(err)
	}
	after := now.Add(2 * time.Hour)
	fail = true
	h2.releaseHeld(ctx, after)
	fail = false
	h2.releaseHeld(ctx, after.Add(time.Minute))
	if tg.count() != 2 {
		t.Fatal("刚失败过，应该等一会儿再试")
	}
	h2.releaseHeld(ctx, after.Add(6*time.Minute))
	if tg.count() != 3 {
		t.Fatalf("时段过了应发一条摘要：%d", tg.count())
	}
	text := tg.body[2]["text"].(string)
	for _, want := range []string{"免打扰时段里的 2 条通知", "主机恢复在线：web-1\n", "磁盘快满了 · web-1", "https://hostower.example.com/"} {
		if !strings.Contains(text, want) {
			t.Errorf("摘要里应该有 %q：%s", want, text)
		}
	}
	h2.releaseHeld(ctx, after.Add(time.Hour))
	if tg.count() != 3 || len(h2.heldCounts()) != 0 {
		t.Fatal("发过的不该再发")
	}

	// 停用或删掉的渠道：攒着的直接清掉。
	h2.dispatch(ctx, msg("host.disk", Warn, i18n.Tx("磁盘快满了")))
	if h2.heldCounts()[c.ID] != 1 {
		t.Fatal("应攒着一条")
	}
	off := *c
	off.Enabled = false
	if _, err := h2.Save(off, Secret{}); err != nil {
		t.Fatal(err)
	}
	h2.releaseHeld(ctx, time.Now())
	if tg.count() != 3 || len(h2.heldCounts()) != 0 {
		t.Fatal("停用的渠道不该收到摘要，攒着的要清掉")
	}
	// 时间不对的不能保存。
	bad := *c
	bad.Quiet = &Quiet{From: "23:00", To: "23:00", TZ: "UTC"}
	if _, err := h2.Save(bad, Secret{}); err == nil {
		t.Fatal("开始和结束一样应该拒绝")
	}
}

func TestDigestLines(t *testing.T) {
	h := newHub(t)
	c := &Channel{ID: "c1", Lang: "zh-CN", Quiet: &Quiet{From: "23:00", To: "08:00", TZ: "Asia/Shanghai"}}
	base := time.Date(2026, 12, 1, 16, 0, 0, 0, time.UTC) // 北京时间 12-02 00:00
	m := func(i int, title string) Message {
		return Message{Event: "x", Severity: OK, Time: base.Add(time.Duration(i) * time.Minute), Title: i18n.Text{Key: title}}
	}
	// 连着的、一样的并成一行。
	for i := 0; i < 3; i++ {
		h.hold(c, m(i, "同一件事"))
	}
	h.hold(c, m(5, "另一件事"))
	rows, err := h.heldRows("c1")
	if err != nil {
		t.Fatal(err)
	}
	d := digest(c, rows, base)
	if strings.Join(d.Lines, "|") != "00:00  同一件事 ×3|00:05  另一件事" || d.Severity != Info {
		t.Fatalf("%q", d.Lines)
	}
	// 太多时只列最近的，说清楚还有多少条；攒的总数有上限。
	for i := 0; i < heldMax+10; i++ {
		h.hold(c, m(10, fmt.Sprintf("第 %d 件", i)))
	}
	rows, _ = h.heldRows("c1")
	if len(rows) != heldMax {
		t.Fatalf("最多攒 %d 条：%d", heldMax, len(rows))
	}
	d = digest(c, rows, base)
	if len(d.Lines) != heldLines+1 || d.Lines[0] != fmt.Sprintf("更早的 %d 条没有列出", heldMax-heldLines) || !strings.HasSuffix(d.Lines[heldLines], fmt.Sprintf("第 %d 件", heldMax+9)) {
		t.Fatalf("%d 行：%q", len(d.Lines), d.Lines[:2])
	}
}

package notify

import (
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestCheckLines(t *testing.T) {
	ok := Lines{"disk": {Over: 80, Minutes: 5}, "memory": {Over: 95, Minutes: 30}, "cpu": {Over: 99, Minutes: 60}}
	if _, err := CheckLines("", ok); err != nil {
		t.Fatal(err)
	}
	// 主机上可以只设一项，也可以关掉；不认识的项丢掉。
	got, err := CheckLines("web-1", Lines{"cpu": {Off: true, Over: 50}, "nope": {Over: 50, Minutes: 5}})
	if err != nil || len(got) != 1 || got["cpu"] != (Line{Off: true}) {
		t.Fatalf("%v %v", got, err)
	}
	for name, c := range map[string]struct {
		host string
		in   Lines
	}{
		"默认的缺一项":  {"", Lines{"disk": {Over: 80, Minutes: 5}}},
		"默认的不能关":  {"", Lines{"disk": {Off: true}, "memory": {Over: 90, Minutes: 5}, "cpu": {Over: 90, Minutes: 5}}},
		"太低":      {"web-1", Lines{"disk": {Over: 5, Minutes: 5}}},
		"到了 100%": {"web-1", Lines{"disk": {Over: 100, Minutes: 5}}},
		"没有持续时间":  {"web-1", Lines{"disk": {Over: 90}}},
		"持续太久":    {"web-1", Lines{"disk": {Over: 90, Minutes: 1441}}},
	} {
		if _, err := CheckLines(c.host, c.in); err == nil {
			t.Errorf("%s：应该报错", name)
		}
	}
}

func TestAlertLines(t *testing.T) {
	h := newHub(t)
	t0 := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)

	// 没改过时就是原来的行为：90%，磁盘和内存 5 分钟、CPU 10 分钟，恢复线 85%、80%、80%。
	for _, r := range h.rulesLocked("web-1") {
		want := map[string]resourceRule{
			"disk":   {"disk", 90, 85, 5 * time.Minute, 5 * time.Minute},
			"memory": {"memory", 90, 80, 5 * time.Minute, 5 * time.Minute},
			"cpu":    {"cpu", 90, 80, 10 * time.Minute, 5 * time.Minute},
		}[r.kind]
		if r != want {
			t.Fatalf("默认的告警线变了：%+v", r)
		}
	}

	// 改默认的：磁盘 80%，持续 2 分钟。
	def := h.Lines().Default
	def["disk"] = Line{Over: 80, Minutes: 2}
	if err := h.SetLines("", def); err != nil {
		t.Fatal(err)
	}
	got, now := feed(h, resStatus(10, 10, 82), t0, 3*time.Minute)
	if events(got) != "host.disk:warn" || !strings.Contains(got[0].Title.In("zh-CN"), "80%") {
		t.Fatalf("应按新的线告警：%s", events(got))
	}
	// 恢复线跟着走：75% 以下才算恢复。
	if got, now = feed(h, resStatus(10, 10, 76), now, 10*time.Minute); len(got) != 0 {
		t.Fatalf("没到恢复线不该通知恢复：%s", events(got))
	}
	if got, now = feed(h, resStatus(10, 10, 74), now, 6*time.Minute); events(got) != "host.disk:ok" {
		t.Fatalf("应通知恢复：%s", events(got))
	}

	// 这台主机单独设：磁盘 95%，CPU 不看；内存跟随默认。
	if err := h.SetLines("web-1", Lines{"disk": {Over: 95, Minutes: 5}, "cpu": {Off: true}}); err != nil {
		t.Fatal(err)
	}
	if got, now = feed(h, resStatus(100, 10, 94), now, time.Hour); len(got) != 0 {
		t.Fatalf("没到单独设的线、关掉的项都不该通知：%s", events(got))
	}
	if got, now = feed(h, resStatus(100, 95, 94), now, 6*time.Minute); events(got) != "host.memory:warn" {
		t.Fatalf("没单独设的项跟随默认：%s", events(got))
	}

	// 已经告警之后把线调高：原来的告警作废，不补发恢复；越过新的线会再通知。
	if err := h.SetLines("web-1", Lines{"memory": {Over: 97, Minutes: 5}}); err != nil {
		t.Fatal(err)
	}
	if got, now = feed(h, resStatus(10, 95, 10), now, time.Hour); len(got) != 0 {
		t.Fatalf("线调高以后没越线，不该有通知：%s", events(got))
	}
	if got, now = feed(h, resStatus(10, 98, 10), now, 6*time.Minute); events(got) != "host.memory:warn" {
		t.Fatalf("越过新的线应通知：%s", events(got))
	}
	// 线调低时已经告警的不重复通知。
	if err := h.SetLines("web-1", Lines{"memory": {Over: 60, Minutes: 5}}); err != nil {
		t.Fatal(err)
	}
	if got, _ = feed(h, resStatus(10, 98, 10), now, time.Hour); len(got) != 0 {
		t.Fatalf("已经告警的不该再通知：%s", events(got))
	}

	// 存进了数据库：重启后还在；清空就是跟随默认。
	h2, err := New(h.db, h.secrets, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if l := h2.Lines(); l.For("web-1", "memory").Over != 60 || l.For("web-1", "disk").Over != 80 || l.For("web-2", "memory").Over != 90 {
		t.Fatalf("重启后告警线不对：%+v", l)
	}
	if err := h2.SetLines("web-1", nil); err != nil {
		t.Fatal(err)
	}
	if l := h2.Lines(); len(l.Hosts) != 0 || l.For("web-1", "memory").Over != 90 {
		t.Fatalf("清空后应跟随默认：%+v", l)
	}
}

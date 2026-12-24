package notify

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/hostalias"
	"github.com/tsienwan/hostower/internal/i18n"
)

func TestAliasInNotifications(t *testing.T) {
	var tg captured
	srv := httptest.NewServer(tg.handler(`{"ok":true}`))
	defer srv.Close()
	telegramAPI = srv.URL
	defer func() { telegramAPI = "https://api.telegram.org" }()
	h := newHub(t)
	var err error
	if h.Aliases, err = hostalias.New(h.db, func() []string { return []string{"web-1", "web-2", "db-1"} }); err != nil {
		t.Fatal(err)
	}
	for host, a := range map[string]string{"web-1": "法兰克福, {level}", "db-1": "主库"} {
		if _, err := h.Aliases.Set(context.Background(), host, a, func(string, string) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	add := func(lang string, hosts []string) {
		c := Channel{Name: lang, Kind: "telegram", Enabled: true, Lang: lang, Hosts: hosts, Telegram: &TelegramConf{ChatID: "1"},
			Events: []string{"host.offline", "approval.pending", "request.failed"}}
		if _, err := h.Save(c, Secret{Token: "123456:" + strings.Repeat("a", 35)}); err != nil {
			t.Fatal(err)
		}
	}
	// 只看 web-1 的渠道：挑主机按真名，换了名也照样收得到。
	add("en", []string{"web-1"})
	send := func(m Message) string {
		t.Helper()
		m.Time = time.Now()
		n := tg.count()
		h.dispatch(context.Background(), m)
		if tg.count() != n+1 {
			t.Fatalf("应该发出一条，发了 %d 条", tg.count()-n)
		}
		b, _ := json.Marshal(tg.body[n]["text"])
		var s string
		json.Unmarshal(b, &s)
		return s
	}
	offline := Message{Event: "host.offline", Severity: Crit, Link: "/hosts/web-1", Title: i18n.Tx("主机离线：{host}", "host", "web-1"), Fields: []Field{f(i18n.Tx("主机"), "web-1")}}
	if s := send(offline); !strings.Contains(s, "Host offline: 法兰克福, {level}") || !strings.Contains(s, "Host: 法兰克福, {level}\n") || !strings.Contains(s, "/hosts/web-1") || strings.Contains(strings.ReplaceAll(s, "/hosts/web-1", ""), "web-1") {
		t.Fatalf("离线通知里应该是别名，链接还是真名：%s", s)
	}
	if offline.Title.Args[1] != "web-1" || offline.Fields[0].Value != "web-1" {
		t.Fatal("换名不能改到原来的那一条")
	}
	pending := Message{Event: "approval.pending", Severity: Warn, Title: i18n.Tx("有一个 {level} 请求等待批准", "level", "L1"),
		Fields: []Field{f(i18n.Tx("主机"), "web-1, web-2, db-1 … (+3)"), f(i18n.Tx("命令"), "ping web-1")}}
	if s := send(pending); !strings.Contains(s, "Host: 法兰克福, {level} (web-1), web-2, 主库 (db-1) … (+3)\n") || !strings.Contains(s, "ping web-1") {
		t.Fatalf("等人批准的要写明真名，命令不换：%s", s)
	}
	failed := Message{Event: "request.failed", Severity: Crit, Title: i18n.Tx("执行失败"), Fields: []Field{f(i18n.Tx("主机"), "web-1, db-1"), f(i18n.Tx("失败的主机"), "db-1")}}
	if s := send(failed); !strings.Contains(s, "主库") || strings.Contains(s, "db-1") {
		t.Fatalf("失败的通知：%s", s)
	}
	// 免打扰时段里攒着的也是换过名的。
	if s := heldText("zh-CN", h.named("zh-CN", offline)); s != "主机离线：法兰克福, {level}" {
		t.Fatal(s)
	}
}

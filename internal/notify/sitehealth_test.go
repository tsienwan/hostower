package notify

import (
	"strings"
	"testing"
	"time"
)

func TestSiteHealth(t *testing.T) {
	h := newHub(t)
	ok := SiteCheck{Address: "app.example.com", URL: "https://app.example.com"}
	bad := SiteCheck{Address: "app.example.com", URL: "https://app.example.com", Problem: SiteHTTP, Code: 502, Down: "127.0.0.1:3000"}
	h.SiteHealth("web-1", []SiteCheck{bad})
	h.SiteHealth("web-1", []SiteCheck{ok})
	h.SiteHealth("web-1", []SiteCheck{bad})
	if got := drain(h); len(got) != 0 {
		t.Fatalf("没有连续两次不该通知：%+v", got)
	}
	h.SiteHealth("web-1", []SiteCheck{bad})
	h.SiteHealth("web-1", []SiteCheck{bad})
	got := drain(h)
	if len(got) != 1 || got[0].Event != "site.down" || got[0].Severity != Crit || got[0].Title.In("zh-CN") != "网站返回 502：app.example.com（web-1）" {
		t.Fatalf("连续两次要通知一次：%+v", got)
	}
	if _, body := got[0].Text("zh-CN", ""); !strings.Contains(body, "没有程序在监听：127.0.0.1:3000") || strings.Contains(body, "原因") {
		t.Fatalf("明细不对：%s", body)
	}
	h.SiteHealth("web-1", []SiteCheck{ok})
	h.SiteHealth("web-1", []SiteCheck{ok})
	if got := drain(h); len(got) != 1 || got[0].Event != "site.up" || got[0].Severity != OK {
		t.Fatalf("恢复只说一次：%+v", got)
	}
}

func TestSiteHealthTogether(t *testing.T) {
	h := newHub(t)
	var bad, ok []SiteCheck
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"} {
		c := SiteCheck{Address: n + ".example.com", URL: "https://" + n + ".example.com"}
		ok = append(ok, c)
		c.Problem, c.Detail = SiteConnect, "connection refused"
		bad = append(bad, c)
	}
	h.SiteHealth("web-1", bad)
	h.SiteHealth("web-1", bad)
	got := drain(h)
	if len(got) != 1 || got[0].Title.In("zh-CN") != "12 个网站打不开（web-1）" {
		t.Fatalf("一台主机一起坏的合成一条：%+v", got)
	}
	_, body := got[0].Text("zh-CN", "")
	if strings.Count(body, "connection refused") != siteListMax || !strings.Contains(body, "另外还有：2") {
		t.Fatalf("列表不对：%s", body)
	}
	h.SiteHealth("web-1", ok)
	if got := drain(h); len(got) != 1 || got[0].Title.In("zh-CN") != "12 个网站恢复正常（web-1）" {
		t.Fatalf("恢复也合成一条：%+v", got)
	}
}

func TestSiteHealthMaintenanceAndGone(t *testing.T) {
	h := newHub(t)
	ok := SiteCheck{Address: "app.example.com", URL: "https://app.example.com"}
	bad := SiteCheck{Address: "app.example.com", URL: "https://app.example.com", Problem: SiteCert, Detail: "certificate has expired"}
	h.SiteHealth("web-1", []SiteCheck{bad})
	if err := h.SetMaintenance("web-1", Maintenance{Until: time.Now().Add(time.Hour).UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		h.SiteHealth("web-1", []SiteCheck{bad})
	}
	if got := drain(h); len(got) != 0 {
		t.Fatalf("维护中不通知：%+v", got)
	}
	if _, err := h.EndMaintenance("web-1"); err != nil {
		t.Fatal(err)
	}
	h.SiteHealth("web-1", []SiteCheck{bad})
	if got := drain(h); len(got) != 0 {
		t.Fatalf("维护结束后重新数两次：%+v", got)
	}
	h.SiteHealth("web-1", []SiteCheck{bad})
	if got := drain(h); len(got) != 1 || got[0].Title.In("zh-CN") != "网站证书有问题：app.example.com（web-1）" {
		t.Fatalf("还有问题照常通知：%+v", got)
	}
	// 撤下了的站点不再记着：以后同名的站点重新开始，也不会冒出一条“恢复”。
	h.SitesSeen("web-1", nil)
	h.SiteHealth("web-1", []SiteCheck{ok})
	if got := drain(h); len(got) != 0 {
		t.Fatalf("撤下的站点不说恢复：%+v", got)
	}
}

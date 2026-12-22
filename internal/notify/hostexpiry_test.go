package notify

import "testing"

func TestHostExpiring(t *testing.T) {
	h := newHub(t)
	e := HostExpiry{Host: "web-1", Provider: "Example Cloud", Expires: "2026-12-20", Price: "5.99 USD", URL: "https://example.com/renew", Days: 31}
	h.HostExpiring(e)
	if got := drain(h); len(got) != 0 {
		t.Fatalf("还早不该提醒：%v", got)
	}
	// 每一档只发一次，跨过几档只发最紧的；用词跟着天数变。
	for _, c := range []struct {
		days  int
		title string
		sev   Severity
	}{
		{30, "主机还有 30 天到期：web-1", Warn}, {12, "", ""}, {7, "主机还有 7 天到期：web-1", Warn}, {2, "主机还有 2 天到期：web-1", Crit},
		{0, "主机今天到期：web-1", Crit}, {-1, "主机已经过期：web-1", Crit}, {-9, "", ""},
	} {
		e.Days = c.days
		h.HostExpiring(e)
		h.HostExpiring(e)
		got := drain(h)
		if c.title == "" {
			if len(got) != 0 {
				t.Fatalf("%d 天：同一档不重发：%+v", c.days, got)
			}
			continue
		}
		if len(got) != 1 || got[0].Event != "host.expiring" || got[0].Severity != c.sev || got[0].Title.In("zh-CN") != c.title || len(got[0].Fields) != 5 {
			t.Fatalf("%d 天：%+v", c.days, got)
		}
	}
	// 续费后到期日变了：重新开始算；没填的不列出来。
	h.HostExpiring(HostExpiry{Host: "web-1", Expires: "2027-12-20", Days: 5})
	if got := drain(h); len(got) != 1 || len(got[0].Fields) != 2 {
		t.Fatalf("新的到期日要重新提醒：%+v", got)
	}
}

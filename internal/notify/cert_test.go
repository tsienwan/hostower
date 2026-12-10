package notify

import "testing"

func TestCertExpiring(t *testing.T) {
	h := newHub(t)
	c := CertExpiry{Host: "web-1", Name: "example.com", Domains: []string{"example.com"}, Expiry: "2026-12-20", Days: 30}
	h.CertExpiring(c)
	if got := drain(h); len(got) != 0 {
		t.Fatalf("还早不该提醒：%v", got)
	}
	// 第一次看到时已经只剩 6 天：只发 7 天那一档，不补发 14 天的。
	c.Days = 6
	h.CertExpiring(c)
	h.CertExpiring(c)
	got := drain(h)
	if len(got) != 1 || got[0].Event != "cert.expiring" || got[0].Severity != Warn || got[0].Title.In("zh-CN") != "证书还有 6 天到期：example.com" {
		t.Fatalf("应该只发一条：%+v", got)
	}
	c.Days = 5 // 还在同一档
	h.CertExpiring(c)
	if got := drain(h); len(got) != 0 {
		t.Fatalf("同一档不重发：%v", got)
	}
	c.Days = 2
	h.CertExpiring(c)
	if got := drain(h); len(got) != 1 || got[0].Severity != Crit {
		t.Fatalf("进了 3 天这一档要再发：%+v", got)
	}
	c.Days = -1
	h.CertExpiring(c)
	if got := drain(h); len(got) != 1 || got[0].Title.In("zh-CN") != "证书已经过期：example.com" {
		t.Fatalf("过期要发：%+v", got)
	}
	// 续期之后到期时间变了：重新开始算。
	c.Expiry, c.Days = "2027-03-20", 10
	h.CertExpiring(c)
	if got := drain(h); len(got) != 1 {
		t.Fatalf("新证书要重新提醒：%+v", got)
	}
	if h.Subscribed("cert.expiring") {
		t.Fatal("没有渠道时不该算有人订阅")
	}
}

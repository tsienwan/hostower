package notify

import "testing"

func TestAppHealth(t *testing.T) {
	h := newHub(t)
	bad := AppCheck{Host: "web-1", Instance: "drive", Title: "Lumibox", Problem: AppStopped, Detail: "drive-app-1：Exited (1) 3 minutes ago"}
	ok := AppCheck{Host: "web-1", Instance: "drive", Title: "Lumibox"}
	h.AppHealth(bad)
	if got := drain(h); len(got) != 0 {
		t.Fatalf("只看到一次不该通知：%v", got)
	}
	// 中间恢复过一次：重新计数。
	h.AppHealth(ok)
	h.AppHealth(bad)
	if got := drain(h); len(got) != 0 {
		t.Fatalf("恢复以后重新计数：%v", got)
	}
	h.AppHealth(bad)
	h.AppHealth(bad)
	got := drain(h)
	if len(got) != 1 || got[0].Event != "app.down" || got[0].Severity != Crit || got[0].Title.In("zh-CN") != "应用停止运行：Lumibox（web-1）" {
		t.Fatalf("连续两次要通知一次：%+v", got)
	}
	h.AppHealth(ok)
	if got := drain(h); len(got) != 1 || got[0].Event != "app.recovered" || got[0].Severity != OK {
		t.Fatalf("恢复要通知：%+v", got)
	}
	h.AppHealth(ok)
	if got := drain(h); len(got) != 0 {
		t.Fatalf("一直正常不通知：%v", got)
	}

	// 有人在动它的时候清掉计数；卸载了的不再记着。
	h.AppHealth(bad)
	h.AppPause("web-1", "drive")
	h.AppHealth(bad)
	h.AppHealth(AppCheck{Host: "web-1", Instance: "sso", Title: "Authelia", Problem: AppRestarting})
	h.AppsSeen("web-1", map[string]bool{"drive": true})
	h.AppHealth(AppCheck{Host: "web-1", Instance: "sso", Title: "Authelia", Problem: AppRestarting})
	if got := drain(h); len(got) != 0 {
		t.Fatalf("暂停、卸载之后都要重新计数：%v", got)
	}
	h.AppHealth(bad)
	if got := drain(h); len(got) != 1 {
		t.Fatalf("暂停以后连续两次照样通知：%+v", got)
	}
}

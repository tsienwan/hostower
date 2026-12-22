package notify

import "testing"

func TestPanelBackupFailed(t *testing.T) {
	h := newHub(t)
	h.PanelBackupFailed("磁盘空间不够")
	got := drain(h)
	if len(got) != 1 || got[0].Event != "system.backup" || got[0].Severity != Crit || got[0].Title.In("zh-CN") != "面板自动备份失败了" || got[0].Fields[0].Value != "磁盘空间不够" {
		t.Fatalf("通知不对：%+v", got)
	}
	if !knownEvent("system.backup") {
		t.Fatal("这个事件应该能订阅")
	}
}

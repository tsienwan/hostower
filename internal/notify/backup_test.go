package notify

import "testing"

// 定时备份出问题只提醒一次，面板重启也不重发；恢复以后再出问题重新提醒。
func TestBackupStale(t *testing.T) {
	h := newHub(t)
	p := BackupProblem{ID: "sc_1", Host: "web-1", Instance: "wiki", Title: "Wiki", Problem: BackupFailed, Reason: "磁盘空间不够", Last: "2026-12-20 03:30 UTC", Link: "/requests/rq_1"}
	h.BackupStale(p)
	h.BackupStale(p)
	p.Problem = BackupLate // 换了一种问题也算同一次
	h.BackupStale(p)
	got := drain(h)
	if len(got) != 1 || got[0].Event != "backup.stale" || got[0].Title.In("zh-CN") != "定时备份失败了：Wiki（web-1）" || got[0].Link != "/requests/rq_1" {
		t.Fatalf("同一次问题只提醒一回：%+v", got)
	}
	// 记录在数据库里：换一个通知中心（面板重启）也不重发。
	h2, err := New(h.db, h.secrets, h.log, nil)
	if err != nil {
		t.Fatal(err)
	}
	h2.BackupStale(p)
	if got := drain(h2); len(got) != 0 {
		t.Fatalf("重启后不该重发：%+v", got)
	}
	h2.BackupFine(p.ID)
	h2.BackupStale(p)
	if got := drain(h2); len(got) != 1 || got[0].Title.In("zh-CN") != "很久没有新的备份了：Wiki（web-1）" {
		t.Fatalf("恢复以后再出问题要重新提醒：%+v", got)
	}
}

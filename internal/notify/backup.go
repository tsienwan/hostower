package notify

import (
	"time"

	"github.com/tsienwan/hostower/internal/i18n"
)

// 应用的定时备份没有按时做成：后台检查（gateway/backupwatch.go）把有问题的交到这里。
// 同一个定时备份只提醒一次（记在 backup_alerts 里，面板重启也不重发）；之后有了新备份就清掉，下次再出问题重新提醒。
// 恢复时不另发通知。

// 定时备份的几种问题。
const (
	BackupFailed  = "failed"  // 上一次执行失败、被拒绝、过期或被取消
	BackupSkipped = "skipped" // 上一次到点了没有执行（比如上一次还没结束）
	BackupLate    = "late"    // 超过两个周期没有新备份
)

// BackupProblem 是一个出了问题的定时备份。
type BackupProblem struct {
	ID       string // 定时任务
	Host     string
	Instance string
	Title    string // 应用名
	Problem  string // 上面几种之一
	Last     string // 最近一份备份的时间（显示用），没有就空着
	Reason   string // 失败、跳过的原因
	Link     string
}

func backupTitle(p BackupProblem) i18n.Text {
	switch p.Problem {
	case BackupFailed:
		return i18n.Tx("定时备份失败了：{app}（{host}）", "app", p.Title, "host", p.Host)
	case BackupSkipped:
		return i18n.Tx("定时备份被跳过了：{app}（{host}）", "app", p.Title, "host", p.Host)
	}
	return i18n.Tx("很久没有新的备份了：{app}（{host}）", "app", p.Title, "host", p.Host)
}

// BackupStale 提醒一次；已经提醒过、还没恢复的不再发。
func (h *Hub) BackupStale(p BackupProblem) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.db != nil {
		res, err := h.db.Exec("INSERT OR IGNORE INTO backup_alerts (id, ts) VALUES (?, ?)", p.ID, time.Now().Unix())
		if err != nil {
			h.log.Warn("记录备份提醒失败", "schedule", p.ID, "err", err)
		} else if n, _ := res.RowsAffected(); n == 0 {
			return
		}
	}
	h.queueLocked(Message{Event: "backup.stale", Severity: Warn, Link: p.Link, Title: backupTitle(p),
		Fields: []Field{f(i18n.Tx("主机"), p.Host), f(i18n.Tx("实例"), p.Instance),
			f(i18n.Tx("最近一份备份"), p.Last), f(i18n.Tx("原因"), clip(p.Reason, 200))}})
}

// BackupFine 表示这个定时备份现在正常（或者已经停用、删掉了）：清掉提醒过的记录。
func (h *Hub) BackupFine(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.db != nil {
		h.db.Exec("DELETE FROM backup_alerts WHERE id = ?", id)
	}
}

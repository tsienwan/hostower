package notify

import "github.com/tsienwan/hostower/internal/i18n"

// PanelBackupFailed 提醒面板自动备份自己没有成功。一天最多做一次，所以不用另外去重。
func (h *Hub) PanelBackupFailed(reason string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.queueLocked(Message{Event: "system.backup", Severity: Crit, Link: "/settings?tab=panel", Title: i18n.Tx("面板自动备份失败了"),
		Fields: []Field{f(i18n.Tx("原因"), clip(reason, 300))}})
}

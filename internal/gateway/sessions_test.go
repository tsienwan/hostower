package gateway

import "testing"

// 退出登录只结束自己这个会话；“吊销所有会话”才连聊天账号的绑定一起解除。
func TestRevokeUnbindsChat(t *testing.T) {
	s := withHub(t, appSetup(t))
	bound := func() bool {
		s.bot.mu.Lock()
		defer s.bot.mu.Unlock()
		return s.bot.cfg.Binding != nil
	}
	s.bot.cfg.Binding = &chatBinding{}
	if w := as("owner", s.logout, "POST", ""); w.Code != 200 || !bound() {
		t.Fatalf("退出登录不该解除聊天绑定：%d", w.Code)
	}
	if w := as("owner", s.revokeSessions, "POST", ""); w.Code != 200 || bound() {
		t.Fatalf("吊销所有会话要解除聊天绑定：%d", w.Code)
	}
}

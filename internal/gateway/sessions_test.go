package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/auth"
)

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

// 登录、列出、单独退出走一遍真的接口：新设备在审计里标出来，退出别的设备之后它的会话立刻失效。
func TestSessionsAPI(t *testing.T) {
	s := withHub(t, appSetup(t))
	srv := s.Handler()
	call := func(method, path, cookie, ua, ip, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://hostower.example.com/api/v1"+path, strings.NewReader(body))
		r.RemoteAddr = ip + ":1234"
		r.Header.Set("User-Agent", ua)
		r.Header.Set("Origin", "https://hostower.example.com")
		r.Header.Set("X-Hostower", "1")
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: cookieName, Value: cookie})
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		return w
	}
	login := func(ua, ip string) string {
		t.Helper()
		w := call("POST", "/auth/dev", "", ua, ip, `{"token":"`+s.Auth.SetupToken()+`"}`)
		if w.Code != 200 {
			t.Fatalf("登录不了：%d %s", w.Code, w.Body)
		}
		return w.Result().Cookies()[0].Value
	}
	const chrome, phone = "Mozilla/5.0 (Windows NT 10.0) Chrome/140.0 Safari/537.36", "Mozilla/5.0 (iPhone) Version/26.0 Safari/604.1"
	a := login(chrome, "192.0.2.5")
	if e := lastAudit(t, s); !strings.Contains(e, `"newDevice":true`) || !strings.Contains(e, `"newSource":true`) || !strings.Contains(e, "Chrome · Windows") {
		t.Fatalf("第一次登录要标出来：%s", e)
	}
	login(chrome, "192.0.2.77")
	if e := lastAudit(t, s); strings.Contains(e, "newDevice") || strings.Contains(e, "newSource") {
		t.Fatalf("同一个网段、同一种设备不标：%s", e)
	}
	b := login(phone, "198.51.100.7")
	w := call("GET", "/auth/sessions", a, chrome, "192.0.2.5", "")
	var out struct{ Sessions []auth.SessionInfo }
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Sessions) != 3 || !out.Sessions[0].Current {
		t.Fatalf("列表不对：%s", w.Body)
	}
	if strings.Contains(w.Body.String(), a) || strings.Contains(w.Body.String(), b) {
		t.Fatal("列表里不能有会话令牌")
	}
	if w := call("DELETE", "/auth/sessions/"+out.Sessions[0].ID, a, chrome, "192.0.2.5", ""); w.Code != 400 {
		t.Fatalf("当前这个不在这里退出：%d", w.Code)
	}
	id := ""
	for _, v := range out.Sessions {
		if v.Device == "Safari · iPhone" {
			id = v.ID
		}
	}
	if w := call("DELETE", "/auth/sessions/"+id, a, chrome, "192.0.2.5", ""); w.Code != 200 {
		t.Fatalf("退出不了：%d %s", w.Code, w.Body)
	}
	if e := lastAudit(t, s); !strings.Contains(e, "auth.session.ended") || !strings.Contains(e, "198.51.100.7") {
		t.Fatalf("没写审计：%s", e)
	}
	if w := call("GET", "/auth/sessions", b, phone, "198.51.100.7", ""); w.Code != 401 {
		t.Fatalf("退出以后还能用：%d", w.Code)
	}
	if w := call("DELETE", "/auth/sessions/"+id, a, chrome, "192.0.2.5", ""); w.Code != 404 {
		t.Fatalf("已经退出的：%d", w.Code)
	}
}

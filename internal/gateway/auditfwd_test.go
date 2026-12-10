package gateway

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/auditfwd"
	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/secrets"
)

// 审计外发的设置：只有所有者、当场验证过才能改；改动写审计，审计里只有目的地的主机部分，没有令牌。
func TestAuditForwardSettings(t *testing.T) {
	s, _ := chatSetup(t)
	s.AuditFwd = auditfwd.New(s.DB, secrets.New(s.DB, make([]byte, 32)), slog.New(slog.NewTextHandler(io.Discard, nil)))
	put := func(sess *auth.Session, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("PUT", "/api/v1/audit-forward", strings.NewReader(body))
		w := httptest.NewRecorder()
		s.auditFwdPut(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess)))
		return w
	}
	body := `{"kind":"webhook","url":"https://logs.example.com/hook?key=in-url","token":"tok-for-test"}`
	owner := &auth.User{ID: "u1", Name: "owner", Role: "owner"}
	if w := put(&auth.Session{User: &auth.User{ID: "u2", Name: "op", Role: "operator"}, CreatedAt: time.Now()}, body); w.Code != 403 {
		t.Fatalf("不是所有者应该 403：%d", w.Code)
	}
	if w := put(&auth.Session{User: owner}, body); w.Code != 403 {
		t.Fatalf("没验证身份应该 403：%d", w.Code)
	}
	if s.AuditFwd.Config().Kind != "" {
		t.Fatal("被拒绝的请求不该改设置")
	}
	fresh := &auth.Session{User: owner, CreatedAt: time.Now()}
	if w := put(fresh, `{"kind":"syslog","proto":"udp","addr":"nope"}`); w.Code != 400 {
		t.Fatalf("地址不对应该 400：%d", w.Code)
	}
	w := put(fresh, body)
	if w.Code != 200 {
		t.Fatalf("保存失败：%d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "tok-for-test") || !strings.Contains(w.Body.String(), `"hasToken":true`) {
		t.Fatalf("响应里不该有令牌本体：%s", w.Body)
	}
	recs, err := s.Kernel.Audit().List(context.Background(), 0, 10)
	if err != nil || len(recs) == 0 {
		t.Fatal("应写了一条审计", err)
	}
	last := string(recs[0].Body)
	if !strings.Contains(last, "audit.forward.set") || !strings.Contains(last, "https://logs.example.com") {
		t.Fatalf("审计里应记下目的地：%s", last)
	}
	if strings.Contains(last, "tok-for-test") || strings.Contains(last, "in-url") || strings.Contains(last, "/hook") {
		t.Fatalf("审计里不该有令牌和地址里的路径、参数：%s", last)
	}
	// 凭据列表里看不到这个令牌。
	lr := httptest.NewRequest("GET", "/api/v1/secrets", nil)
	lw := httptest.NewRecorder()
	s.Secrets = secrets.New(s.DB, make([]byte, 32))
	s.listSecrets(lw, lr.WithContext(context.WithValue(lr.Context(), ctxKey{}, fresh)))
	if strings.Contains(lw.Body.String(), "audit/") {
		t.Fatalf("凭据列表里不该出现外发的令牌：%s", lw.Body)
	}
	var _ http.Handler = s.Handler()
}

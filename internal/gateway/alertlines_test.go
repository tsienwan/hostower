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

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/notify"
	"github.com/tsienwan/hostower/internal/secrets"
)

// withHub 给测试用的网关配上通知中心。
func withHub(t *testing.T, s *Server) *Server {
	t.Helper()
	s.Secrets = secrets.New(s.DB, make([]byte, 32))
	h, err := notify.New(s.DB, s.Secrets, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Notify = h
	return s
}

// as 以某个角色调用一个接口。values 是成对的路径参数。
func as(role string, h http.HandlerFunc, method, body string, values ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/", strings.NewReader(body))
	for i := 0; i+1 < len(values); i += 2 {
		r.SetPathValue(values[i], values[i+1])
	}
	w := httptest.NewRecorder()
	sess := &auth.Session{User: &auth.User{ID: "u1", Name: role, Role: role}, CreatedAt: time.Now()}
	h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess)))
	return w
}

func lastAudit(t *testing.T, s *Server) string {
	t.Helper()
	recs, err := s.Kernel.Audit().List(context.Background(), 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) == 0 {
		return ""
	}
	return string(recs[0].Body)
}

func TestAlertLinesAPI(t *testing.T) {
	s := withHub(t, appSetup(t))
	if w := as("operator", s.alertLines, "GET", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"disk":{"over":90,"minutes":5}`) {
		t.Fatalf("登录的人都能看：%d %s", w.Code, w.Body)
	}
	body := `{"host":"web-1","lines":{"cpu":{"off":true},"disk":{"over":80,"minutes":5}}}`
	if w := as("operator", s.alertLines, "PUT", body); w.Code != 403 {
		t.Fatalf("不是所有者不能改：%d", w.Code)
	}
	if w := as("owner", s.alertLines, "PUT", `{"host":"nope","lines":{}}`); w.Code != 404 {
		t.Fatalf("主机不存在：%d", w.Code)
	}
	if w := as("owner", s.alertLines, "PUT", `{"host":"web-1","lines":{"disk":{"over":100,"minutes":5}}}`); w.Code != 400 {
		t.Fatalf("越界的线：%d", w.Code)
	}
	if lastAudit(t, s) != "" {
		t.Fatal("被拒绝的改动不该写审计")
	}
	if w := as("owner", s.alertLines, "PUT", body); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if a := lastAudit(t, s); !strings.Contains(a, "notify.lines") || !strings.Contains(a, `"host":"web-1"`) || !strings.Contains(a, `"over":80`) {
		t.Fatalf("改动应写审计：%s", a)
	}
	if l := s.Notify.Lines(); !l.For("web-1", "cpu").Off || l.For("web-1", "disk").Over != 80 || l.For("web-2", "disk").Over != 90 {
		t.Fatalf("%+v", l)
	}
	// 没有变化的保存不写审计。
	n := lastAudit(t, s)
	as("owner", s.alertLines, "PUT", body)
	if lastAudit(t, s) != n {
		t.Fatal("没有变化不该写审计")
	}
	// 删除主机时一并清掉。
	if c := s.forgetHost(context.Background(), "web-1"); strings.Join(c, ",") != "告警线" {
		t.Fatalf("应清掉告警线：%v", c)
	}
	if len(s.Notify.Lines().Hosts) != 0 {
		t.Fatal("告警线没清掉")
	}
}

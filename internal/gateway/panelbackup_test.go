package gateway

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/backup"
	"github.com/tsienwan/hostower/internal/panelbackup"
	"github.com/tsienwan/hostower/internal/secrets"
	"github.com/tsienwan/hostower/internal/selfmon"
)

const testPanelPass = "correct horse battery"

func panelBackupServer(t *testing.T) (*Server, func(sess *auth.Session, method, body string) (*httptest.ResponseRecorder, panelBackupView)) {
	t.Helper()
	t.Setenv("HOSTOWER_MASTER_KEY_FILE", "")
	s := appSetup(t)
	var seq int
	var name string
	if err := s.DB.QueryRow("PRAGMA database_list").Scan(&seq, &name, &s.DataDir); err != nil {
		t.Fatal(err)
	}
	s.DataDir = filepath.Dir(s.DataDir)
	s.Secrets = secrets.New(s.DB, make([]byte, 32))
	return s, func(sess *auth.Session, method, body string) (*httptest.ResponseRecorder, panelBackupView) {
		r := httptest.NewRequest(method, "/api/v1/panel/backup", strings.NewReader(body))
		w := httptest.NewRecorder()
		h := map[string]func(){"GET": func() { s.panelBackupGet(w, r) }, "PUT": func() { s.panelBackupPut(w, r) }, "POST": func() { s.panelBackupNow(w, r) }}
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess))
		h[method]()
		var v panelBackupView
		json.Unmarshal(w.Body.Bytes(), &v)
		return w, v
	}
}

func auditTypes(t *testing.T, s *Server) string {
	t.Helper()
	recs, err := s.Kernel.Audit().List(context.Background(), 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, r := range recs {
		b.Write(r.Body)
		b.WriteByte('\n')
	}
	return b.String()
}

func TestPanelBackupSettings(t *testing.T) {
	s, do := panelBackupServer(t)
	owner := &auth.User{ID: "u1", Name: "owner", Role: "owner"}
	fresh := &auth.Session{User: owner, CreatedAt: time.Now()}
	on := `{"enabled":true,"at":"03:30","tz":"UTC","keep":2,"passphrase":"` + testPanelPass + `"}`

	op := &auth.Session{User: &auth.User{ID: "u2", Name: "op", Role: "operator"}, CreatedAt: time.Now()}
	for _, m := range []string{"GET", "PUT", "POST"} {
		if w, _ := do(op, m, on); w.Code != 403 {
			t.Fatalf("%s 不是所有者应该 403：%d", m, w.Code)
		}
	}
	if w, _ := do(&auth.Session{User: owner}, "PUT", on); w.Code != 403 {
		t.Fatalf("没验证身份应该 403：%d", w.Code)
	}
	if w, _ := do(fresh, "POST", ""); w.Code != 409 {
		t.Fatalf("没打开时不能备份：%d", w.Code)
	}
	for _, bad := range []string{
		`{"enabled":true,"at":"03:30","tz":"UTC","keep":2}`,
		`{"enabled":true,"at":"03:30","tz":"UTC","keep":2,"passphrase":"short-pass1"}`,
		`{"enabled":true,"at":"24:30","tz":"UTC","keep":2,"passphrase":"` + testPanelPass + `"}`,
		`{"enabled":true,"at":"03:30","tz":"Nowhere/City","keep":2,"passphrase":"` + testPanelPass + `"}`,
		`{"enabled":true,"at":"03:30","tz":"UTC","keep":0,"passphrase":"` + testPanelPass + `"}`,
	} {
		if w, _ := do(fresh, "PUT", bad); w.Code != 400 {
			t.Fatalf("%s 应该 400：%d", bad, w.Code)
		}
	}
	if strings.Contains(auditTypes(t, s), "backup.panel.set") {
		t.Fatal("被拒绝的修改不该写审计")
	}
	w, v := do(fresh, "PUT", on)
	if w.Code != 200 || !v.Enabled || v.Next == "" || v.Keep != 2 || len(v.Files) != 0 {
		t.Fatalf("打开失败：%d %s", w.Code, w.Body)
	}
	if got, err := s.Secrets.Get(panelBackupSecret); err != nil || string(got) != testPanelPass {
		t.Fatal("口令没存进凭据库", err)
	}
	// 口令不出现在响应、审计和凭据列表里。
	lr := httptest.NewRequest("GET", "/api/v1/secrets", nil)
	lw := httptest.NewRecorder()
	s.listSecrets(lw, lr.WithContext(context.WithValue(lr.Context(), ctxKey{}, fresh)))
	if log := auditTypes(t, s); !strings.Contains(log, "backup.panel.set") || strings.Contains(log+w.Body.String(), testPanelPass) || strings.Contains(lw.Body.String(), "panelbackup") {
		t.Fatalf("口令或它的名字漏出来了：%s %s", w.Body, lw.Body)
	}
	if !secrets.Reserved(panelBackupSecret) {
		t.Fatal("口令的名字应该是保留的，主机凭据不能引用它")
	}
	// 不带口令只改时间：口令不变，重新载入后还在。
	if w, _ := do(fresh, "PUT", `{"enabled":true,"at":"05:00","tz":"UTC","keep":3}`); w.Code != 200 {
		t.Fatalf("改时间失败：%s", w.Body)
	}
	s.loadPanelBackup()
	if _, v := do(fresh, "GET", ""); v.At != "05:00" || v.Keep != 3 {
		t.Fatalf("重新载入后不对：%+v", v)
	}
	if got, _ := s.Secrets.Get(panelBackupSecret); string(got) != testPanelPass {
		t.Fatal("口令不该变")
	}
	// 关掉：设置和口令都没有了。
	if w, v := do(fresh, "PUT", `{"enabled":false}`); w.Code != 200 || v.Enabled {
		t.Fatalf("关闭失败：%s", w.Body)
	}
	if _, err := s.Secrets.Get(panelBackupSecret); err == nil {
		t.Fatal("关掉后不该还留着口令")
	}
	s.loadPanelBackup()
	if s.panelBackup.cfg != nil {
		t.Fatal("重新载入后应该还是关着")
	}
}

func TestPanelBackupDue(t *testing.T) {
	s, _ := panelBackupServer(t)
	at := func(v string) time.Time {
		x, err := time.Parse("2006-01-02 15:04", v)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	if s.panelBackupDue(at("2026-01-02 03:30")) {
		t.Fatal("没打开时不该备份")
	}
	// 03:30（上海）是 19:30（UTC）。
	s.panelBackup.cfg = &panelBackupConfig{V: 1, At: "03:30", TZ: "Asia/Shanghai", Keep: 2, SetAt: at("2026-01-01 12:00")}
	for now, want := range map[string]bool{"2026-01-01 12:01": false, "2026-01-01 19:29": false, "2026-01-01 19:30": true, "2026-01-04 08:00": true} {
		if s.panelBackupDue(at(now)) != want {
			t.Fatalf("%s 应该是 %v", now, want)
		}
	}
	// 做过一次（不管成没成功）以后等下一天。
	s.panelBackup.last = &panelBackupLast{V: 1, At: at("2026-01-01 19:30"), Error: "x"}
	if s.panelBackupDue(at("2026-01-02 19:29")) || !s.panelBackupDue(at("2026-01-02 19:30")) {
		t.Fatal("应该等到第二天")
	}
	s.panelBackup.running = true
	if s.panelBackupDue(at("2026-01-02 19:30")) {
		t.Fatal("正在备份时不该再开始")
	}
}

func TestPanelBackupRun(t *testing.T) {
	s, do := panelBackupServer(t)
	fresh := &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: "owner"}, CreatedAt: time.Now()}
	if w, _ := do(fresh, "PUT", `{"enabled":true,"at":"03:30","tz":"UTC","keep":1,"passphrase":"`+testPanelPass+`"}`); w.Code != 200 {
		t.Fatal(w.Body)
	}
	wait := func() panelBackupView {
		t.Helper()
		for i := 0; i < 200; i++ {
			if _, v := do(fresh, "GET", ""); !v.Running {
				return v
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("一直没做完")
		return panelBackupView{}
	}
	old := filepath.Join(s.DataDir, panelbackup.DirName, "hostower-auto-20260101-030000.htbk")
	os.MkdirAll(filepath.Dir(old), 0o700)
	os.WriteFile(old, []byte("x"), 0o600)
	if w, v := do(fresh, "POST", ""); w.Code != 200 || !v.Running {
		t.Fatalf("没有开始：%d %s", w.Code, w.Body)
	}
	v := wait()
	if v.Last == nil || v.Last.Error != "" || len(v.Files) != 1 || v.Files[0].Name != v.Last.Name {
		t.Fatalf("应该只剩新的一份：%+v %+v", v.Last, v.Files)
	}
	f, err := os.Open(filepath.Join(s.DataDir, panelbackup.DirName, v.Last.Name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := backup.Verify(f, []byte(testPanelPass), panelbackup.Allowed); err != nil {
		t.Fatal("用设的口令应该解得开", err)
	}
	if log := auditTypes(t, s); !strings.Contains(log, `"backup.created"`) || !strings.Contains(log, `"actor":"owner"`) {
		t.Fatal("备份要写审计")
	}
	// 空间不够：不动手，说清楚原因，旧的备份还在。
	s.Self = func() selfmon.Status { return selfmon.Status{DiskTotal: 1 << 30, DiskUsed: 1<<30 - 1<<20} }
	keep, ok := s.panelBackupBegin()
	if !ok {
		t.Fatal("应该能开始")
	}
	s.panelBackupRun(context.Background(), keep, "", true)
	if v := wait(); v.Last == nil || !strings.Contains(v.Last.Error, "磁盘空间不够") || len(v.Files) != 1 {
		t.Fatalf("空间不够时：%+v", v)
	}
	if !strings.Contains(auditTypes(t, s), `"backup.failed"`) {
		t.Fatal("失败要写审计")
	}
	// 做到一半面板停了：留下“没有做完”。
	s.Self = nil
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	keep, _ = s.panelBackupBegin()
	s.panelBackupRun(ctx, keep, "", true)
	s.loadPanelBackup()
	if s.panelBackup.last == nil || !strings.Contains(s.panelBackup.last.Error, "没有做完") {
		t.Fatalf("应该记着没有做完：%+v", s.panelBackup.last)
	}
}

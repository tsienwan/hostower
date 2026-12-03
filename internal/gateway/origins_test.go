package gateway

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/app"
	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/store"
)

// 写请求的来源校验：访问地址和登记过的备用地址算本站，别的都不算。
func TestOriginCheckWithAltOrigins(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	inv, err := inventory.Parse([]byte(appInventory))
	if err != nil {
		t.Fatal(err)
	}
	k, err := kernel.New(kernel.Config{DataDir: dir}, db, risk.New(), audit.Open(db, nil), executor.Registry{"sim": executor.NewSim()}, inv)
	if err != nil {
		t.Fatal(err)
	}
	authSvc, err := auth.New(db, "https://panel.example.com", false)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(Options{PublicURL: "https://panel.example.com:443", AltOrigins: []string{"https://cn.panel.example.com"}, Kernel: k, Auth: authSvc, DB: db,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	post := func(origin string) int {
		r := httptest.NewRequest("POST", "/api/v1/auth/password/login", strings.NewReader(`{"name":"x","password":"y"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Hostower", "1")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code == 403 && !strings.Contains(w.Body.String(), "来源校验失败") {
			t.Fatalf("%s：意外的 403 %s", origin, w.Body.String())
		}
		return w.Code
	}
	for _, ok := range []string{"https://panel.example.com", "https://cn.panel.example.com"} {
		if c := post(ok); c == 403 {
			t.Errorf("%s 应该通过来源校验", ok)
		}
	}
	for _, bad := range []string{"", "https://evil.example.net", "https://edge.panel.example.com", "http://cn.panel.example.com", "https://panel.example.com:443"} {
		if c := post(bad); c != 403 {
			t.Errorf("%s 应该被来源校验拒绝，得到 %d", bad, c)
		}
	}
}

func TestAltChanged(t *testing.T) {
	cur := app.PanelView{Fields: []app.PanelField{{Key: "alt_urls", Stored: "https://cn.panel.example.com\nhttps://b.panel.example.com"}}}
	if altChanged(cur, "https://b.panel.example.com/, https://CN.panel.example.com") {
		t.Error("只是顺序、大小写、分隔符不同，不算修改")
	}
	if !altChanged(cur, "https://cn.panel.example.com") {
		t.Error("少了一个，算修改")
	}
	if !altChanged(app.PanelView{Fields: []app.PanelField{{Key: "alt_urls"}}}, "https://cn.panel.example.com") {
		t.Error("从无到有，算修改")
	}
	if altChanged(app.PanelView{Fields: []app.PanelField{{Key: "alt_urls"}}}, "") {
		t.Error("都是空的，不算修改")
	}
}

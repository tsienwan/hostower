package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/metrics"
)

func promGet(s *Server, token, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", "/metrics", nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestPromAuth(t *testing.T) {
	s, _ := chatSetup(t)
	// 没签发过令牌：什么都不通过。
	if w := promGet(s, "", ""); w.Code != 401 {
		t.Fatalf("没有令牌应该 401：%d", w.Code)
	}
	if w := promGet(s, "htm_whatever", ""); w.Code != 401 {
		t.Fatalf("没签发过时任何令牌都应该 401：%d", w.Code)
	}
	tok, _, err := s.promIssue("owner")
	if err != nil || !strings.HasPrefix(tok, promTokenPrefix) {
		t.Fatal(tok, err)
	}
	var stored string
	s.DB.QueryRow("SELECT value FROM settings WHERE key = ?", promTokenKey).Scan(&stored)
	if strings.Contains(stored, tok) || stored == "" {
		t.Fatal("数据库里只应该有摘要")
	}
	if w := promGet(s, tok+"x", ""); w.Code != 401 {
		t.Fatalf("错的令牌应该 401：%d", w.Code)
	}
	if w := promGet(s, tok, "https://evil.example.net"); w.Code != 403 {
		t.Fatalf("别的站点发来的应该 403：%d", w.Code)
	}
	// 会话 Cookie 不能代替令牌。
	r := httptest.NewRequest("GET", "/metrics", nil)
	r.AddCookie(&http.Cookie{Name: cookieName, Value: "whatever"})
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatalf("只带 Cookie 应该 401：%d", w.Code)
	}
	w = promGet(s, tok, "")
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain; version=0.0.4") || !strings.Contains(w.Body.String(), "hostower_build_info") {
		t.Fatalf("带对令牌应该拿到指标：%d %s", w.Code, w.Body.String())
	}
	// 指标令牌用不了别的接口，MCP 入口也不认它。
	for _, path := range []string{"/api/v1/hosts", "/api/v1/audit"} {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != 401 {
			t.Fatalf("%s 不应该认指标令牌：%d", path, w.Code)
		}
	}
	if w, _ := mcpPost(t, s, tok, "", `{"jsonrpc":"2.0","id":1,"method":"ping"}`); w.Code != 401 {
		t.Fatalf("MCP 入口不应该认指标令牌：%d", w.Code)
	}
	// 重新签发后旧的作废；吊销所有会话时一起作废。
	tok2, _, _ := s.promIssue("owner")
	if promGet(s, tok, "").Code != 401 || promGet(s, tok2, "").Code != 200 {
		t.Fatal("重新签发后旧令牌应该作废")
	}
	if err := s.Auth.RevokeAll(); err != nil {
		t.Fatal(err)
	}
	if promGet(s, tok2, "").Code != 401 {
		t.Fatal("吊销所有会话后指标令牌应该作废")
	}
}

func TestPromText(t *testing.T) {
	out := promText("1.2.3", map[string]metrics.Status{
		"web-1": {Known: true, OS: `Ubuntu "24.04"`, Kernel: "Linux 6.8", Hardware: &metrics.Hardware{Arch: "x86_64"}, Online: true, NCPU: 4, MemKB: 1024, Latest: &metrics.Sample{CPU: 12.5, Mem: 40},
			Disks:      []metrics.Disk{{Mount: `/data "x"`, Device: "/dev/sda1", TotalKB: 2, Used: 81}},
			Containers: []metrics.ContainerStat{{Name: "app\nevil 1", CPU: 3, MemBytes: 2048}}},
		"db-1": {Online: false, Latest: &metrics.Sample{CPU: 99}},
	})
	for _, want := range []string{
		`hostower_build_info{version="1.2.3"} 1`,
		"hostower_hosts 2",
		`hostower_host_info{host="web-1",os="Ubuntu \"24.04\"",kernel="Linux 6.8",arch="x86_64"} 1`,
		`hostower_host_up{host="db-1"} 0`,
		`hostower_host_up{host="web-1"} 1`,
		`hostower_host_cpu_percent{host="web-1"} 12.5`,
		`hostower_host_memory_total_bytes{host="web-1"} 1.048576e+06`,
		`hostower_host_filesystem_used_percent{host="web-1",mount="/data \"x\"",device="/dev/sda1"} 81`,
		`hostower_container_memory_bytes{host="web-1",container="app\nevil 1"} 2048`,
		"# TYPE hostower_host_up gauge",
	} {
		if !strings.Contains(out, want+"\n") {
			t.Errorf("缺少：%s\n%s", want, out)
		}
	}
	if strings.Contains(out, `hostower_host_cpu_percent{host="db-1"}`) {
		t.Error("离线主机不应该输出旧的采样")
	}
	if strings.Contains(out, `hostower_host_info{host="db-1"`) {
		t.Error("没采到系统信息的主机不应该输出 hostower_host_info")
	}
	if strings.Count(out, "# HELP hostower_host_up ") != 1 {
		t.Error("每个指标的 HELP 只应该出现一次")
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.Contains(line, "evil 1") && !strings.HasPrefix(line, "hostower_container_") {
			t.Errorf("换行没有转义，多出了一行：%q", line)
		}
	}
}

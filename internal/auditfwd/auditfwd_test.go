package auditfwd

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/secrets"
	"github.com/tsienwan/hostower/internal/store"
)

func setup(t *testing.T) (*Forwarder, *audit.Log) {
	t.Helper()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	f := New(db, secrets.New(db, make([]byte, 32)), slog.New(slog.NewTextHandler(io.Discard, nil)))
	l := audit.Open(db, nil, f)
	f.Attach(l)
	return f, l
}

func add(t *testing.T, l *audit.Log, msg string) {
	t.Helper()
	if _, err := l.Append(context.Background(), audit.Entry{Type: "test", Message: msg}); err != nil {
		t.Fatal(err)
	}
}

func TestValidate(t *testing.T) {
	for _, c := range []Config{
		{Kind: "syslog", Proto: "udp", Addr: "logs.example.com:514"},
		{Kind: "syslog", Proto: "tls", Addr: "[2001:db8::1]:6514"},
		{Kind: "webhook", URL: "https://logs.example.com/hook?x=1"},
		{},
	} {
		if _, err := c.Validate(); err != nil {
			t.Errorf("%+v 应该合法：%v", c, err)
		}
	}
	for _, c := range []Config{
		{Kind: "syslog", Proto: "http", Addr: "logs.example.com:514"},
		{Kind: "syslog", Proto: "udp", Addr: "logs.example.com"},
		{Kind: "syslog", Proto: "udp", Addr: "logs.example.com:0"},
		{Kind: "syslog", Proto: "udp", Addr: "a b:514"},
		{Kind: "webhook", URL: "ftp://logs.example.com/"},
		{Kind: "webhook", URL: "https://user:pw@logs.example.com/"},
		{Kind: "webhook", URL: "/hook"},
		{Kind: "kafka"},
	} {
		if _, err := c.Validate(); err == nil {
			t.Errorf("%+v 应该被拒绝", c)
		}
	}
	// 写进审计的目的地不带路径和参数（里面可能有令牌）。
	if got := (Config{Kind: "webhook", URL: "https://logs.example.com/hook?token=abc"}).Target(); got != "https://logs.example.com" {
		t.Fatalf("目的地不该带路径：%s", got)
	}
}

// Webhook：只发开启之后的记录，按顺序，带令牌；接收端坏了就停住，好了接着发，不丢不乱。
func TestWebhook(t *testing.T) {
	f, l := setup(t)
	add(t, l, "开启之前的记录")

	var mu sync.Mutex
	var got []string
	fail := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if fail {
			w.WriteHeader(503)
			return
		}
		if r.Header.Get("Authorization") != "Bearer s3cret-for-test" {
			w.WriteHeader(401)
			return
		}
		var body struct {
			Source  string         `json:"source"`
			Records []audit.Record `json:"records"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		for _, rec := range body.Records {
			var e audit.Entry
			json.Unmarshal(rec.Body, &e)
			if rec.Hash == "" || rec.Seq == 0 {
				t.Error("记录应带序号和哈希")
			}
			got = append(got, e.Message)
		}
	}))
	defer srv.Close()

	if err := f.Save(Config{Kind: "webhook", URL: srv.URL + "/hook"}, "s3cret-for-test", false); err != nil {
		t.Fatal(err)
	}
	add(t, l, "一")
	add(t, l, "二")
	if err := f.Flush(context.Background()); err == nil {
		t.Fatal("接收端返回 503 应该报错")
	}
	if st := f.Status(); st.Pending != 2 || !st.HasToken {
		t.Fatalf("应有两条没发出去：%+v", st)
	}
	mu.Lock()
	fail = false
	mu.Unlock()
	add(t, l, "三")
	if err := f.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "一,二,三" {
		t.Fatalf("应按顺序发出开启之后的三条：%v", got)
	}
	if st := f.Status(); st.Pending != 0 || st.LastOK == "" {
		t.Fatalf("发完后不该有积压：%+v", st)
	}
	// 状态里不出现令牌本体。
	if b, _ := json.Marshal(f.Status()); strings.Contains(string(b), "s3cret") {
		t.Fatal("状态里不该有令牌")
	}
	// 关掉之后不再发。
	if err := f.Save(Config{}, "", false); err != nil {
		t.Fatal(err)
	}
	add(t, l, "四")
	f.Flush(context.Background())
	if len(got) != 3 {
		t.Fatalf("关掉后不该再发：%v", got)
	}
	if st := f.Status(); st.HasToken {
		t.Fatal("关掉后令牌应一并删除")
	}
}

// 外发不改审计：发完之后链仍然完整，记录一条不少。
func TestForwardLeavesAuditIntact(t *testing.T) {
	f, l := setup(t)
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	f.Save(Config{Kind: "webhook", URL: srv.URL}, "", false)
	for _, m := range []string{"a", "b", "c"} {
		add(t, l, m)
	}
	if err := f.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	recs, err := l.After(context.Background(), 0, 100)
	if err != nil || len(recs) != 3 {
		t.Fatalf("审计记录应原样还在：%v %d", err, len(recs))
	}
	if res, err := audit.Verify(context.Background(), f.db); err != nil || !res.OK {
		t.Fatalf("哈希链应完整：%v %+v", err, res)
	}
}

// syslog（TCP）：一行一条，RFC 5424 的头，正文是记录的 JSON。
func TestSyslogTCP(t *testing.T) {
	f, l := setup(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	lines := make(chan string, 8)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		sc := bufio.NewScanner(c)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()
	if err := f.Save(Config{Kind: "syslog", Proto: "tcp", Addr: ln.Addr().String()}, "", false); err != nil {
		t.Fatal(err)
	}
	add(t, l, "hello")
	if err := f.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case line := <-lines:
		if !strings.HasPrefix(line, "<110>1 ") || !strings.Contains(line, " hostower hostower - audit - {") || !strings.Contains(line, `"hash"`) {
			t.Fatalf("syslog 消息格式不对：%s", line)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("没收到 syslog 消息")
	}
	// UDP 上太长的记录只发序号和哈希。
	big := audit.Record{Seq: 7, TS: "2026-01-01T00:00:00Z", Hash: "h", Body: json.RawMessage(`"` + strings.Repeat("x", 9000) + `"`)}
	if line := string(SyslogLine("hostower", big, udpMax)); len(line) > 400 || !strings.Contains(line, `"truncated":true`) || !strings.Contains(line, `"seq":7`) {
		t.Fatalf("超长记录应截成摘要：%d", len(line))
	}
}

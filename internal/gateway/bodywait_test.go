package gateway

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// 收请求体的时限（server.go 的 limitBody）。

// slowServer 起一个真的 HTTP 服务，把等请求体的时间改短。extra 是测试用的几个处理函数，套在同一层 headers 里。
func slowServer(t *testing.T, wait time.Duration, extra map[string]http.HandlerFunc) *httptest.Server {
	t.Helper()
	s := withHub(t, appSetup(t))
	h, mux := s.Handler(), http.NewServeMux()
	for p, h := range extra {
		mux.HandleFunc(p, h)
	}
	if extra != nil {
		mux.Handle("/", h)
		h = s.headers(mux)
	}
	old := bodyWait
	bodyWait = wait
	srv := httptest.NewUnstartedServer(h)
	srv.EnableHTTP2 = true
	t.Cleanup(func() { srv.CloseClientConnections(); srv.Close(); bodyWait = old })
	return srv
}

// 只发请求头、不发完请求体的连接，到时间要断开：读不读请求体的地址都一样，没登录、被拒绝的也算。
func TestBodyStallCloses(t *testing.T) {
	srv := slowServer(t, 300*time.Millisecond, nil)
	srv.Start()
	const site = "Origin: https://hostower.example.com\r\nX-Hostower: 1\r\n"
	for name, head := range map[string]string{
		"登录接口，一点没发": "POST /api/v1/auth/password/login HTTP/1.1\r\nHost: x\r\n" + site + "Content-Length: 100\r\n\r\n",
		"登录接口，发了一半": "POST /api/v1/auth/password/login HTTP/1.1\r\nHost: x\r\n" + site + "Content-Length: 100\r\n\r\n{\"name\":",
		"内容够了，长度没够": "POST /api/v1/auth/password/login HTTP/1.1\r\nHost: x\r\n" + site + "Content-Length: 100\r\n\r\n{\"name\":\"x\",\"password\":\"y\"}",
		"分块，没有结尾":   "POST /api/v1/auth/password/login HTTP/1.1\r\nHost: x\r\n" + site + "Transfer-Encoding: chunked\r\n\r\n1\r\n{\r\n",
		"首页":        "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 100\r\n\r\n",
		"要登录的接口":    "POST /api/v1/requests HTTP/1.1\r\nHost: x\r\n" + site + "Content-Length: 100\r\n\r\n",
		"没有的接口":     "POST /api/v1/nope HTTP/1.1\r\nHost: x\r\nContent-Length: 100\r\n\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			c, err := net.Dial("tcp", srv.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			io.WriteString(c, head)
			c.SetReadDeadline(time.Now().Add(5 * time.Second))
			if _, err := io.Copy(io.Discard, c); err != nil {
				t.Fatalf("5 秒了还占着连接：%v", err)
			}
		})
	}
}

// 慢慢传、收完以后处理很久、边收边慢慢写，都不能被断开；HTTP/1 和 HTTP/2 都要行。
func TestBodySlowButAlive(t *testing.T) {
	const wait = 400 * time.Millisecond
	var cancelled atomic.Bool
	long := func(w http.ResponseWriter, r *http.Request) { // 收完请求体，再处理很久
		var in struct{ A int }
		if !readJSON(w, r, &in) {
			return
		}
		io.Copy(io.Discard, r.Body) // 收完了再读一次，也不能把时限又带起来
		select {
		case <-r.Context().Done():
			cancelled.Store(true)
		case <-time.After(wait * 3 / 2):
		}
		fmt.Fprint(w, "done")
	}
	count := func(w http.ResponseWriter, r *http.Request) {
		n, err := io.Copy(io.Discard, r.Body)
		fmt.Fprint(w, n, err)
	}
	disk := func(w http.ResponseWriter, r *http.Request) { // 收一段，写很久，再收下一段
		var total int
		for buf := make([]byte, 5); ; {
			n, err := io.ReadFull(r.Body, buf)
			if total += n; err != nil {
				fmt.Fprint(w, total, err)
				return
			}
			if r.ProtoMajor == 1 { // HTTP/2 到点就关掉请求体，不看是谁慢；写一小段磁盘不会卡 30 秒，不管它
				time.Sleep(wait * 3 / 2)
			}
		}
	}
	for _, h2 := range []bool{false, true} {
		srv := slowServer(t, wait, map[string]http.HandlerFunc{"/t/long": long, "/t/count": count, "/t/disk": disk})
		if h2 {
			srv.StartTLS()
		} else {
			srv.Start()
		}
		post := func(path string, body io.Reader, size int64) string {
			t.Helper()
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			r, _ := http.NewRequestWithContext(ctx, "POST", srv.URL+path, body)
			r.ContentLength = size
			res, err := srv.Client().Do(r)
			if err != nil {
				t.Fatalf("%s（HTTP/2 %v）：%v", path, h2, err)
			}
			defer res.Body.Close()
			if want := map[bool]int{false: 1, true: 2}[h2]; res.ProtoMajor != want {
				t.Fatalf("应该用 HTTP/%d，实际 %s", want, res.Proto)
			}
			b, _ := io.ReadAll(res.Body)
			return string(b)
		}
		for _, size := range []int64{7, -1} { // 写明长度的和分块的
			if got := post("/t/long", io.NopCloser(strings.NewReader(`{"a":1}`)), size); got != "done" || cancelled.Load() {
				t.Errorf("HTTP/2 %v，长度 %d：收完以后处理得久，不该被断开：%q", h2, size, got)
			}
		}
		drip := func(parts int, every time.Duration) io.Reader {
			pr, pw := io.Pipe()
			go func() {
				for range parts {
					time.Sleep(every)
					pw.Write([]byte("12345"))
				}
				pw.Close()
			}()
			return pr
		}
		if got := post("/t/count", drip(8, wait/4), 40); got != "40 <nil>" { // 总共要两倍的时限
			t.Errorf("HTTP/2 %v：一直在传就不该断：%s", h2, got)
		}
		if got := post("/t/disk", strings.NewReader("1234512345"), 10); got != "10 EOF" {
			t.Errorf("HTTP/2 %v：自己这边写得慢，不该算成对方没发：%s", h2, got)
		}
		res, err := srv.Client().Get(srv.URL + "/api/v1/nope")
		if err != nil || res.StatusCode != 404 {
			t.Fatalf("之后的请求应该正常：%v", err)
		}
		res.Body.Close()
	}
}

// 同一条连接上，前一个请求的时限不能带到后面：空闲一阵再发下一个照样行。
func TestBodyDeadlineCleared(t *testing.T) {
	srv := slowServer(t, 200*time.Millisecond, nil)
	srv.Start()
	c, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	br := bufio.NewReader(c)
	for i := range 2 {
		io.WriteString(c, "POST /api/v1/auth/password/login HTTP/1.1\r\nHost: x\r\nOrigin: https://hostower.example.com\r\nX-Hostower: 1\r\nContent-Length: 27\r\n\r\n{\"name\":\"x\",\"password\":\"y\"}")
		res, err := http.ReadResponse(br, nil)
		if err != nil {
			t.Fatalf("第 %d 个请求：%v", i+1, err)
		}
		io.Copy(io.Discard, res.Body)
		if res.StatusCode != 401 || res.Close {
			t.Fatalf("第 %d 个请求：%s，关连接 %v", i+1, res.Status, res.Close)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

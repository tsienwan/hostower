package gateway

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/tsienwan/hostower/internal/webfiles"
)

// 接口返回的 JSON 压缩后再发：手机走流量打开面板时，主机列表、应用目录这些数据比页面脚本还大。
// 只压 JSON，而且一个网络包装不下的才压；下载、测速的数据、指标和实时连接都原样发。
// 带着新令牌、密钥、初始密码的响应和读出来的文件内容用 writeSecret 发，不压缩：密文的长短不能透露内容。

// gzipMin 是多大才压：更小的一个网络包就装下了，压了也不会更快。
const gzipMin = 1400

var gzipPool = sync.Pool{New: func() any { z, _ := gzip.NewWriterLevel(io.Discard, 5); return z }}

// zipJSON 在对方接受 gzip 时包一层，返回的 finish 要在处理函数结束后调用。WebSocket 升级请求不包。
func zipJSON(w http.ResponseWriter, r *http.Request) (_ http.ResponseWriter, finish func()) {
	if r.Header.Get("Upgrade") != "" || !webfiles.Accepts(r.Header.Get("Accept-Encoding"), "gzip") {
		return w, func() {}
	}
	g := &gzipJSON{ResponseWriter: w}
	return g, g.finish
}

// gzipJSON 等到第一次写内容时，才按类型和大小决定压不压，所以状态码要先留着。
type gzipJSON struct {
	http.ResponseWriter
	status int  // 留着还没发的状态码
	sent   bool // 状态码已经发了，压不压也已经定了
	plain  bool // 不压（writeSecret）
	z      *gzip.Writer
}

// Unwrap 让 http.ResponseController 找得到原来的那个。
func (g *gzipJSON) Unwrap() http.ResponseWriter { return g.ResponseWriter }

// may 报告这个响应能不能压：当文件下载的、只给一段的、已经压过的都不动。
func (g *gzipJSON) may() bool {
	h := g.Header()
	return !g.plain && strings.HasPrefix(h.Get("Content-Type"), "application/json") &&
		h.Get("Content-Disposition") == "" && h.Get("Content-Range") == "" && h.Get("Content-Encoding") == ""
}

func (g *gzipJSON) WriteHeader(status int) {
	if g.sent || g.status != 0 {
		return
	}
	g.status = status
	if !g.may() {
		g.send()
	}
}

func (g *gzipJSON) send() {
	if g.sent {
		return
	}
	g.sent = true
	if g.status != 0 {
		g.ResponseWriter.WriteHeader(g.status)
	}
}

func (g *gzipJSON) Write(p []byte) (int, error) {
	if !g.sent {
		if len(p) >= gzipMin && g.may() {
			h := g.Header()
			h.Set("Content-Encoding", "gzip")
			h.Add("Vary", "Accept-Encoding")
			h.Del("Content-Length")
			g.z = gzipPool.Get().(*gzip.Writer)
			g.z.Reset(g.ResponseWriter)
		}
		g.send()
	}
	if g.z != nil {
		return g.z.Write(p)
	}
	return g.ResponseWriter.Write(p)
}

// Flush 把已经写的先送出去：重启接口要在停服务之前让浏览器收到响应。
func (g *gzipJSON) Flush() {
	g.send()
	if g.z != nil {
		g.z.Flush()
	}
	http.NewResponseController(g.ResponseWriter).Flush()
}

func (g *gzipJSON) finish() {
	g.send()
	if g.z != nil {
		g.z.Close()
		g.z.Reset(io.Discard) // 放回去之前松开这次的连接
		gzipPool.Put(g.z)
		g.z = nil
	}
}

// writeSecret 和 writeJSON 一样，只是不压缩：响应里带着刚签发的令牌、密钥、配对码、初始密码或主机上的文件内容时用它。
func writeSecret(w http.ResponseWriter, status int, v any) {
	if g, ok := w.(*gzipJSON); ok {
		g.plain = true
	}
	writeJSON(w, status, v)
}

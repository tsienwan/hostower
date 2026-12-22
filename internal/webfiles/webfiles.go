// Package webfiles 发送前端构建时预先压缩好的文件。
//
// 构建时（web/scripts/precompress.mjs）给每个文本文件都放了一份 .br（Brotli）和一份 .gz，和原文件一起编进程序。
// 这里按浏览器支持的方式直接发压缩好的那一份，运行时不用现压。Go 标准库不带 Brotli，预先压好也就不需要新增依赖。
// 浏览器只在 HTTPS 和本机地址上接受 Brotli，用 http:// 加 IP 访问时发的是 gzip 那一份，所以两份都要有。
package webfiles

import (
	"io"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// 会预先压缩的类型和它们的 Content-Type，和 precompress.mjs 里的清单一致。
// 类型写死在这里，不查系统的 MIME 表：Windows 上注册表可能把 .js 登记成 text/plain。
var types = map[string]string{
	".js":   "text/javascript; charset=utf-8",
	".mjs":  "text/javascript; charset=utf-8", // PDF 预览的工作线程
	".css":  "text/css; charset=utf-8",
	".html": "text/html; charset=utf-8",
	".svg":  "image/svg+xml",
	".json": "application/json",
	".txt":  "text/plain; charset=utf-8",
}

// 按这个顺序挑：Brotli 更小，优先用它。
var encodings = []struct{ name, ext string }{{"br", ".br"}, {"gzip", ".gz"}}

// accepts 判断 Accept-Encoding 里有没有某种压缩方式；q=0（以及 q=0.0）表示明确拒绝。
func accepts(header, enc string) bool {
	for _, part := range strings.Split(header, ",") {
		name, params, _ := strings.Cut(part, ";")
		if !strings.EqualFold(strings.TrimSpace(name), enc) {
			continue
		}
		if k, v, ok := strings.Cut(strings.ReplaceAll(params, " ", ""), "="); ok && strings.EqualFold(k, "q") {
			if q, err := strconv.ParseFloat(v, 64); err == nil && q <= 0 {
				return false
			}
		}
		return true
	}
	return false
}

// Serve 在浏览器支持、又有压缩好的那一份时发送它，返回是否已经处理；没处理的由调用方原样发送。
// 缓存、安全相关的响应头由调用方在这之前设好。
func Serve(w http.ResponseWriter, r *http.Request, fsys fs.FS, name string) bool {
	ctype := types[strings.ToLower(path.Ext(name))]
	if ctype == "" || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		return false
	}
	// 不管这次发没发压缩版，缓存都要按 Accept-Encoding 区分。
	w.Header().Add("Vary", "Accept-Encoding")
	if r.Header.Get("Range") != "" {
		return false
	}
	for _, enc := range encodings {
		if accepts(r.Header.Get("Accept-Encoding"), enc.name) && send(w, r, fsys, name+enc.ext, ctype, enc.name) {
			return true
		}
	}
	return false
}

func send(w http.ResponseWriter, r *http.Request, fsys fs.FS, file, ctype, enc string) bool {
	f, err := fsys.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return false
	}
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Content-Encoding", enc)
	h.Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		io.Copy(w, f)
	}
	return true
}

package webfiles

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"testing/fstest"
)

func TestServe(t *testing.T) {
	files := fstest.MapFS{
		"app.js":     {Data: []byte("plain")},
		"app.js.br":  {Data: []byte("BR-JS")},
		"app.js.gz":  {Data: []byte("GZIP-JS")},
		"pdf.mjs":    {Data: []byte("plain")},
		"pdf.mjs.gz": {Data: []byte("GZIP-MJS")},
		"tiny.js":    {Data: []byte("x")},
		"logo.png":   {Data: []byte("png")},
	}
	for _, c := range []struct{ name, accept, rng, body, enc string }{
		{"app.js", "gzip, deflate, br, zstd", "", "BR-JS", "br"},
		{"app.js", "gzip, deflate", "", "GZIP-JS", "gzip"},
		{"app.js", "GZIP;q=0.5", "", "GZIP-JS", "gzip"},
		{"app.js", "br;q=0, gzip", "", "GZIP-JS", "gzip"},
		{"app.js", "br; q=0.0, gzip;q=0", "", "", ""},
		{"app.js", "", "", "", ""},
		{"app.js", "br", "bytes=0-1", "", ""}, // 要一段的请求不能发压缩版
		{"pdf.mjs", "gzip, br", "", "GZIP-MJS", "gzip"},
		{"tiny.js", "gzip, br", "", "", ""}, // 没有压缩好的那一份
		{"logo.png", "gzip, br", "", "", ""},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			r := httptest.NewRequest(method, "/"+c.name, nil)
			r.Header.Set("Accept-Encoding", c.accept)
			if c.rng != "" {
				r.Header.Set("Range", c.rng)
			}
			w := httptest.NewRecorder()
			done := Serve(w, r, files, c.name)
			if done != (c.enc != "") || w.Header().Get("Content-Encoding") != c.enc {
				t.Errorf("%s %s（%q）：%v %v", method, c.name, c.accept, done, w.Header())
				continue
			}
			if vary := w.Header().Get("Vary"); (vary == "Accept-Encoding") != (c.name != "logo.png") {
				t.Errorf("%s（%q）的 Vary 不对：%q", c.name, c.accept, vary)
			}
			if !done {
				continue
			}
			if w.Header().Get("Content-Type") != "text/javascript; charset=utf-8" || w.Header().Get("Content-Length") != strconv.Itoa(len(c.body)) {
				t.Errorf("%s（%q）的响应头不对：%v", c.name, c.accept, w.Header())
			}
			if want := map[string]string{http.MethodGet: c.body}[method]; w.Body.String() != want {
				t.Errorf("%s %s（%q）：内容是 %q", method, c.name, c.accept, w.Body)
			}
		}
	}
	w := httptest.NewRecorder()
	if Serve(w, httptest.NewRequest(http.MethodPost, "/app.js", nil), files, "app.js") {
		t.Error("只处理 GET 和 HEAD")
	}
}

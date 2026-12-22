package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestStatic(t *testing.T) {
	s := &Server{Options: Options{Web: fstest.MapFS{
		"index.html":         {Data: []byte("<!doctype html>")},
		"index.html.br":      {Data: []byte("BR-INDEX")},
		"index.html.gz":      {Data: []byte("GZ-INDEX")},
		"assets/app-1.js":    {Data: []byte("plain js")},
		"assets/app-1.js.br": {Data: []byte("BR-JS")},
		"assets/app-1.js.gz": {Data: []byte("GZ-JS")},
		"assets/logo.png":    {Data: []byte("png")},
	}}}
	h := s.static()
	for _, c := range []struct{ path, accept, body, enc, ctype, cache string }{
		{"/assets/app-1.js", "gzip, deflate, br", "BR-JS", "br", "text/javascript", "immutable"},
		{"/assets/app-1.js", "gzip", "GZ-JS", "gzip", "text/javascript", "immutable"},
		{"/assets/app-1.js", "", "plain js", "", "", "immutable"},
		{"/assets/logo.png", "gzip, br", "png", "", "image/png", "immutable"},
		{"/", "br", "BR-INDEX", "br", "text/html", "no-cache"},
		// 单页应用的路由回退到 index.html，也发压缩版，不缓存。
		{"/hosts/web-1", "gzip", "GZ-INDEX", "gzip", "text/html", "no-cache"},
		{"/hosts/web-1", "", "<!doctype html>", "", "text/html", "no-cache"},
	} {
		r := httptest.NewRequest(http.MethodGet, c.path, nil)
		r.Header.Set("Accept-Encoding", c.accept)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		hd := w.Header()
		if w.Code != http.StatusOK || w.Body.String() != c.body || hd.Get("Content-Encoding") != c.enc ||
			!strings.HasPrefix(hd.Get("Content-Type"), c.ctype) || !strings.Contains(hd.Get("Cache-Control"), c.cache) {
			t.Errorf("%s（%q）：%d %q %v", c.path, c.accept, w.Code, w.Body, hd)
		}
	}
}

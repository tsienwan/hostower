// Package portal 是统一登录（Authelia）前面的一层：用 Hostower 设计的登录界面替换 Authelia 自带的那套，
// 登录、两步验证、会话、OIDC 这些安全逻辑仍然全部由 Authelia 处理。
//
// 它作为 Authelia 实例旁边的一个容器运行（hostower portal），对外监听原来 Authelia 的端口：
//   - 界面的路由（/、/2fa、/settings、/logout、/consent、/revoke……）返回 portal.html；
//   - /assets/ 返回打包好的脚本、样式和字体（和面板同一份构建产物）；
//   - /hostower-portal.json 返回界面的设置（品牌名、是否允许只用 Passkey 登录）；
//   - 其余请求（/api/…、/.well-known/…、/jwks.json……）原样转给 Authelia。
//
// 没登录的人也看得到这些页面，所以界面和设置里都不带接入了哪些应用这类信息。
// 设置文件由“统一登录”的设置写进 Authelia 的配置目录（只读挂进来）。文件不在、或者没有启用时，
// 所有请求都原样转给 Authelia：用的就是 Authelia 自带的界面。
//
// 它不保存任何东西、不碰任何密钥：转发时保留前面那层反向代理带来的 X-Forwarded-* 头，
// Authelia 靠它们判断原始的协议、域名和来源地址。
package portal

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/tsienwan/hostower/internal/webfiles"
)

// Config 是界面的设置（/hostower-portal.json）。
type Config struct {
	Enabled bool `json:"enabled"`
	// Brand 是左边品牌区显示的名字（一般是登录状态通用的那个上一级域名）。
	Brand string `json:"brand"`
	// Passkey 为真时显示“用 Passkey 登录”（Authelia 那边也要打开 enable_passkey_login）。
	Passkey bool `json:"passkey"`
}

// 界面的路由：和 Authelia 自带界面的路由一一对应，这样 Authelia 发出来的链接（跳到登录页、撤销验证码、OIDC 同意）都落在我们的界面上。
var uiPrefixes = []string{"/2fa", "/authenticated", "/settings", "/logout", "/revoke", "/consent", "/reset-password"}

func isUIPath(p string) bool {
	if p == "/" {
		return true
	}
	for _, x := range uiPrefixes {
		if p == x || strings.HasPrefix(p, x+"/") {
			return true
		}
	}
	return false
}

// Server 是 hostower portal 的处理器。
type Server struct {
	upstream *url.URL
	files    fs.FS
	page     []byte
	cfgPath  string
	proxy    *httputil.ReverseProxy

	mu      sync.Mutex
	cfg     Config
	cfgMod  time.Time
	cfgSize int64
	cfgAt   time.Time
}

// New 创建处理器。files 是前端的构建产物（有 portal.html 和 assets/）；cfgPath 是设置文件的路径。
func New(upstream string, files fs.FS, cfgPath string) (*Server, error) {
	u, err := url.Parse(upstream)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("upstream 要是 http:// 或 https:// 开头的地址")
	}
	if files == nil {
		return nil, errors.New("这个构建没有带前端文件")
	}
	page, err := fs.ReadFile(files, "portal.html")
	if err != nil {
		return nil, errors.New("这个构建没有登录界面（portal.html）")
	}
	s := &Server{upstream: u, files: files, page: page, cfgPath: cfgPath}
	s.proxy = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(u)
			pr.Out.Host = pr.In.Host
			// Rewrite 之前标准库会去掉 X-Forwarded-*：原样放回前面那层反向代理带来的，再把直接连进来的地址接在 X-Forwarded-For 后面。
			for _, h := range []string{"X-Forwarded-Proto", "X-Forwarded-Host", "X-Forwarded-Port", "X-Forwarded-Uri", "X-Forwarded-Method", "X-Original-Url", "X-Original-Method"} {
				if v := pr.In.Header.Values(h); len(v) > 0 {
					pr.Out.Header[http.CanonicalHeaderKey(h)] = v
				}
			}
			ip, _, err := net.SplitHostPort(pr.In.RemoteAddr)
			if err != nil {
				ip = pr.In.RemoteAddr
			}
			if prior := pr.In.Header.Values("X-Forwarded-For"); len(prior) > 0 {
				pr.Out.Header.Set("X-Forwarded-For", strings.Join(prior, ", ")+", "+ip)
			} else {
				pr.Out.Header.Set("X-Forwarded-For", ip)
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "服务暂时不可用", http.StatusBadGateway)
		},
	}
	return s, nil
}

// config 读设置文件：按修改时间和大小缓存，最多一秒看一次。读不到就是没启用。
func (s *Server) config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.cfgAt) < time.Second {
		return s.cfg
	}
	s.cfgAt = time.Now()
	st, err := os.Stat(s.cfgPath)
	if err != nil {
		s.cfg, s.cfgMod, s.cfgSize = Config{}, time.Time{}, 0
		return s.cfg
	}
	if st.ModTime().Equal(s.cfgMod) && st.Size() == s.cfgSize {
		return s.cfg
	}
	var c Config
	if st.Size() > 64<<10 {
		c = Config{}
	} else if b, err := os.ReadFile(s.cfgPath); err != nil || json.Unmarshal(b, &c) != nil {
		c = Config{}
	}
	s.cfg, s.cfgMod, s.cfgSize = c, st.ModTime(), st.Size()
	return c
}

// 界面的安全头：只加载自己的脚本、样式和字体，不允许被嵌进别的页面。
func uiHeaders(h http.Header) {
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	h.Set("X-Frame-Options", "DENY")
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	cfg := s.config()
	if !cfg.Enabled {
		s.proxy.ServeHTTP(w, r)
		return
	}
	get := r.Method == http.MethodGet || r.Method == http.MethodHead
	p := r.URL.Path
	switch {
	case get && p == "/hostower-portal.json":
		uiHeaders(w.Header())
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(cfg)
	case get && strings.HasPrefix(p, "/assets/"):
		name := strings.TrimPrefix(p, "/")
		if strings.Contains(name, "..") || !fs.ValidPath(name) {
			http.NotFound(w, r)
			return
		}
		if st, err := fs.Stat(s.files, name); err != nil || st.IsDir() {
			http.NotFound(w, r)
			return
		}
		uiHeaders(w.Header())
		// 文件名带内容摘要，可以长期缓存。
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		if !webfiles.Serve(w, r, s.files, name) {
			http.ServeFileFS(w, r, s.files, name)
		}
	case get && isUIPath(p):
		uiHeaders(w.Header())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(s.page)
	default:
		s.proxy.ServeHTTP(w, r)
	}
}

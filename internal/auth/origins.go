package auth

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"unicode"

	"github.com/go-webauthn/webauthn/webauthn"
)

// 备用地址：同一个面板可以从几个地址打开，比如一个直连、一个经另一台机器中转。
// 它们都必须是访问地址的域名本身或它的子域名：这样 Passkey（绑定在访问地址的域名上）在每个地址上都能用，
// 也不会让任意外部网站被当成“本站”。备用地址只扩大“哪些来源算本站”，来源校验本身不变。

// MaxAltOrigins 是备用地址的上限。
const MaxAltOrigins = 10

// Origin 把地址规整成浏览器 Origin 头的写法：协议和主机名小写，去掉默认端口。
func Origin(u *url.URL) string {
	scheme, host, port := strings.ToLower(u.Scheme), strings.ToLower(u.Hostname()), u.Port()
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port != "" {
		host += ":" + port
	}
	return scheme + "://" + host
}

func loopbackHost(h string) bool {
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// AltOrigins 解析备用地址（空格、逗号或换行分隔），返回规整后的来源列表。
// 每个地址只能是 协议://域名[:端口]，不能带路径；必须是 https（只在本机回环地址上允许 http），
// 并且是访问地址的域名本身或它的子域名。
func AltOrigins(publicURL, raw string) ([]string, error) {
	fields := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '，' || unicode.IsSpace(r) })
	if len(fields) == 0 {
		return nil, nil
	}
	pu, err := url.Parse(publicURL)
	if err != nil || pu.Hostname() == "" {
		return nil, fmt.Errorf("HOSTOWER_PUBLIC_URL %q 无效", publicURL)
	}
	base := strings.ToLower(pu.Hostname())
	if net.ParseIP(base) != nil {
		return nil, errors.New("访问地址是 IP 时不能设置备用地址：先给访问地址配一个域名")
	}
	primary := Origin(pu)
	seen := map[string]bool{primary: true}
	var out []string
	for _, f := range fields {
		u, err := url.Parse(f)
		if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return nil, fmt.Errorf("备用地址 %s 不对：只写 https://域名，可以带端口，不要带路径", f)
		}
		host := strings.ToLower(u.Hostname())
		switch strings.ToLower(u.Scheme) {
		case "https":
		case "http":
			if !loopbackHost(host) {
				return nil, fmt.Errorf("备用地址 %s 要用 https://（Passkey 和登录都要求安全来源）", f)
			}
		default:
			return nil, fmt.Errorf("备用地址 %s 不对：只写 https://域名，可以带端口，不要带路径", f)
		}
		if host != base && !strings.HasSuffix(host, "."+base) {
			return nil, fmt.Errorf("备用地址 %s 要是 %s 或它的子域名（比如 cn.%s），这样 Passkey 在这些地址上都能用", f, base, base)
		}
		o := Origin(u)
		if seen[o] {
			continue
		}
		seen[o] = true
		out = append(out, o)
	}
	if len(out) > MaxAltOrigins {
		return nil, fmt.Errorf("备用地址最多 %d 个", MaxAltOrigins)
	}
	return out, nil
}

// AllowOrigins 让 Passkey 也接受这些备用地址（启动时调用一次）。RP ID 仍然是访问地址的域名。
func (s *Service) AllowOrigins(origins []string) error {
	if s.wa == nil || len(origins) == 0 {
		return nil
	}
	cfg := *s.wa.Config
	cfg.RPOrigins = append(append([]string{}, cfg.RPOrigins...), origins...)
	wa, err := webauthn.New(&cfg)
	if err != nil {
		return err
	}
	s.wa = wa
	return nil
}

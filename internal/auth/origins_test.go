package auth

import (
	"net/url"
	"strings"
	"testing"
)

func TestOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"https://Panel.Example.com":       "https://panel.example.com",
		"https://panel.example.com:443/":  "https://panel.example.com",
		"http://localhost:80":             "http://localhost",
		"https://panel.example.com:8443":  "https://panel.example.com:8443",
		"http://[::1]:8693":               "http://[::1]:8693",
		"https://panel.example.com/a?b=c": "https://panel.example.com",
	} {
		u, _ := url.Parse(in)
		if got := Origin(u); got != want {
			t.Errorf("Origin(%s) = %s，应为 %s", in, got, want)
		}
	}
}

func TestAltOrigins(t *testing.T) {
	const pub = "https://panel.example.com"
	got, err := AltOrigins(pub, "https://cn.panel.example.com, https://Edge.Panel.example.com:8443/\nhttps://cn.panel.example.com https://panel.example.com:443")
	if err != nil {
		t.Fatal(err)
	}
	// 去重、规整，访问地址本身不算备用地址。
	want := []string{"https://cn.panel.example.com", "https://edge.panel.example.com:8443"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("得到 %v，应为 %v", got, want)
	}
	if got, err := AltOrigins(pub, "  "); err != nil || got != nil {
		t.Fatalf("空的备用地址：%v %v", got, err)
	}
	// 本机回环地址可以用 http（开发、测试用）。
	if _, err := AltOrigins("http://localhost:8693", "http://a.localhost:8693"); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{
		"https://evil.example.net",           // 不是子域名
		"https://panel.example.com.evil.net", // 后缀拼接
		"https://xpanel.example.com",         // 不是以 .panel.example.com 结尾
		"https://example.com",                // 上级域名
		"http://cn.panel.example.com",        // 公网地址不能用 http
		"https://cn.panel.example.com/path",  // 带路径
		"https://cn.panel.example.com/?a=1",  // 带参数
		"https://user@cn.panel.example.com",  // 带账号
		"ftp://cn.panel.example.com",         // 不认识的协议
		"cn.panel.example.com",               // 没写协议
	} {
		if _, err := AltOrigins(pub, bad); err == nil {
			t.Errorf("%s 应该被拒绝", bad)
		}
	}
	// 访问地址是 IP 时不能设备用地址（Passkey 本来就用不了，也没有“子域名”可言）。
	if _, err := AltOrigins("https://192.0.2.10", "https://cn.example.com"); err == nil {
		t.Error("访问地址是 IP 时应该拒绝")
	}
	many := ""
	for i := 0; i <= MaxAltOrigins; i++ {
		many += " https://a" + string(rune('a'+i)) + ".panel.example.com"
	}
	if _, err := AltOrigins(pub, many); err == nil {
		t.Errorf("超过 %d 个应该被拒绝", MaxAltOrigins)
	}
}

func TestAllowOrigins(t *testing.T) {
	s, err := New(nil, "https://panel.example.com", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AllowOrigins([]string{"https://cn.panel.example.com"}); err != nil {
		t.Fatal(err)
	}
	if s.wa.Config.RPID != "panel.example.com" {
		t.Fatalf("RP ID 不应改变：%s", s.wa.Config.RPID)
	}
	if got := strings.Join(s.wa.Config.RPOrigins, " "); got != "https://panel.example.com https://cn.panel.example.com" {
		t.Fatalf("允许的来源：%s", got)
	}
}

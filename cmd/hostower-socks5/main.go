// hostower-socks5 是应用目录里“SOCKS5 代理”的镜像里跑的程序（ghcr.io/tsienwan/hostower-socks5）。
//
// 配置都从环境变量读：
//
//	PROXY_AUTH      认证方式：password（默认，要用户名和密码）或 source-ip（不要密码，只认来源地址）
//	PROXY_USER      用户名（password 时必填）
//	PROXY_PASSWORD  密码（password 时必填）
//	ALLOWED_IPS     只接受来自这些地址的连接：IP 或网段，多个用逗号或空格分开（source-ip 时必填）
//	PROXY_PORT      容器里监听的端口，默认 1080
//	ALLOW_PRIVATE   设成 1 才允许经代理连回环、内网、链路本地这类地址（默认不允许）
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/tsienwan/hostower/internal/socks5"
)

var version = "dev"

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println(version)
		return
	}
	port := os.Getenv("PROXY_PORT")
	if port == "" {
		port = "1080"
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		log.Fatal("PROXY_PORT 要在 1 到 65535 之间")
	}
	s := &socks5.Server{
		User:         os.Getenv("PROXY_USER"),
		Password:     os.Getenv("PROXY_PASSWORD"),
		AllowPrivate: os.Getenv("ALLOW_PRIVATE") == "1",
		Logf:         log.Printf,
	}
	switch os.Getenv("PROXY_AUTH") {
	case "", "password":
		if s.User == "" || s.Password == "" {
			log.Fatal("必须设置 PROXY_USER 和 PROXY_PASSWORD")
		}
	case "source-ip":
		s.SourceOnly = true
		if s.User == "" || s.Password == "" {
			s.User, s.Password = "", "" // 不完整的账号密码不用
		}
	default:
		log.Fatal("PROXY_AUTH 只能是 password 或 source-ip")
	}
	for _, f := range strings.FieldsFunc(os.Getenv("ALLOWED_IPS"), func(r rune) bool { return r == ',' || r == ' ' }) {
		p, err := parsePrefix(f)
		if err != nil {
			log.Fatalf("ALLOWED_IPS 里的 %q 不是 IP 或网段", f)
		}
		s.Allowed = append(s.Allowed, p)
	}
	if s.SourceOnly && len(s.Allowed) == 0 {
		log.Fatal("PROXY_AUTH=source-ip 时必须设置 ALLOWED_IPS")
	}
	l, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("hostower-socks5 %s 在 :%s 上监听，%s", version, port, s)
	if err := s.Serve(ctx, l); err != nil {
		log.Fatal(err)
	}
}

// parsePrefix 读一个 IP 或网段；单个 IP 当成只含它自己的网段。
func parsePrefix(s string) (netip.Prefix, error) {
	if p, err := netip.ParsePrefix(s); err == nil {
		return p.Masked(), nil
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	return netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()), nil
}

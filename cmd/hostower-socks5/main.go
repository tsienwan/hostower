// hostower-socks5 是应用目录里“SOCKS5 代理”的镜像里跑的程序（ghcr.io/tsienwan/hostower-socks5）。
//
// 配置都从环境变量读：
//
//	PROXY_USER      用户名（必填）
//	PROXY_PASSWORD  密码（必填）
//	PROXY_PORT      容器里监听的端口，默认 1080
//	ALLOW_PRIVATE   设成 1 才允许经代理连回环、内网、链路本地这类地址（默认不允许）
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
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
	if s.User == "" || s.Password == "" {
		log.Fatal("必须设置 PROXY_USER 和 PROXY_PASSWORD")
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

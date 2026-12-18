# syntax=docker/dockerfile:1
# 应用目录里“SOCKS5 代理”用的镜像：ghcr.io/tsienwan/hostower-socks5。
# 在仓库根目录构建：docker build -f cmd/hostower-socks5/Dockerfile .
# 产物是一个静态二进制，放进空镜像（没有 shell、没有包管理器），非 root 运行。

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS TARGETARCH VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
COPY internal/socks5 ./internal/socks5
COPY cmd/hostower-socks5 ./cmd/hostower-socks5
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/hostower-socks5 ./cmd/hostower-socks5

FROM scratch
COPY --from=build /out/hostower-socks5 /hostower-socks5
USER 65534:65534
EXPOSE 1080
ENTRYPOINT ["/hostower-socks5"]

# syntax=docker/dockerfile:1
# 多阶段构建：产物是一个静态二进制，放进没有 shell、没有包管理器的镜像里，非 root 运行。

ARG PREBUILT=0

FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --ignore-scripts
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26 AS binary-0
ARG TARGETOS TARGETARCH VERSION=dev
# 自我更新的来源和发布公钥：发布流程传进来；不传就是一个不会自我更新的构建。
ARG UPDATE_REPO="" UPDATE_KEY=""
WORKDIR /src
COPY tools/release/cross.sh tools/release/cross.sh
RUN test "$TARGETOS" = linux && bash tools/release/cross.sh "$TARGETARCH"
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
# 先编译增强采集程序（两种架构都要：Hostower 可能管着和自己架构不同的主机），它会被编译进 Hostower 里。
RUN mkdir -p /out/data && go run ./tools/buildagent "$VERSION" && \
    TAG="$VERSION" GITHUB_REPOSITORY="$UPDATE_REPO" bash tools/release/build.sh "$TARGETARCH" && \
    cp "dist/hostower_linux_$TARGETARCH" /out/hostower

# 发布镜像只取封签和验签后的程序，不重新构建前端、下载 Go 模块或改写程序。
FROM --platform=$BUILDPLATFORM alpine:3.22 AS binary-1
ARG TARGETARCH
COPY --chmod=755 dist/hostower_linux_$TARGETARCH /out/hostower
RUN mkdir -p /out/data

FROM binary-${PREBUILT} AS binary

# 宿主机版（docker build --target host）：容器部署也能开箱管理所在的这台机器。
# 它要以特权容器运行并进入宿主机的命名空间，等于宿主机上的 root；用法和取舍见 deploy/compose.host.yaml。
FROM alpine:3.22 AS host
# 自带一份静态的 docker 命令：宿主机上只有 Docker 服务、没有命令行时用它（宿主机自己有的优先）。
COPY --from=docker:29-cli /usr/local/bin/docker /opt/hostower/bin/docker
COPY --from=binary /out/hostower /hostower
COPY --from=binary /out/data /data
ENV HOSTOWER_DATA=/data \
    HOSTOWER_CONFIG=/config \
    HOSTOWER_LISTEN=0.0.0.0:8693 \
    HOSTOWER_LOCAL=host
EXPOSE 8693
VOLUME ["/data"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/hostower", "healthcheck"]
ENTRYPOINT ["/hostower"]
CMD ["serve"]

# 默认镜像（最后一个阶段）：不带 shell，非 root，管不到宿主机。
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=binary /out/hostower /hostower
COPY --from=binary --chown=65532:65532 /out/data /data
ENV HOSTOWER_DATA=/data \
    HOSTOWER_CONFIG=/config \
    HOSTOWER_LISTEN=0.0.0.0:8693
USER 65532:65532
EXPOSE 8693
VOLUME ["/data"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/hostower", "healthcheck"]
ENTRYPOINT ["/hostower"]
CMD ["serve"]

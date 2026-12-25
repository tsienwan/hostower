#!/usr/bin/env bash
# Ubuntu CI 和 Debian 构建镜像共用。只给异架构构建安装交叉工具链。
set -euo pipefail
case "$1" in
  "$(go env GOHOSTARCH)") exit 0 ;;
  arm64) triple=aarch64-linux-gnu ;;
  amd64) triple=x86_64-linux-gnu ;;
  *) echo "不支持的目标架构 $1" >&2; exit 1 ;;
esac
if command -v "$triple-gcc" >/dev/null && [[ -f "$("$triple-gcc" -print-file-name=libc.a)" ]]; then exit 0; fi
root=()
if [[ $EUID != 0 ]]; then root=(sudo); fi
"${root[@]}" apt-get update -qq
"${root[@]}" apt-get install -y --no-install-recommends "gcc-$triple" "libc6-dev-$1-cross"

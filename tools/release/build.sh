#!/usr/bin/env bash
# Linux 面板静态链接官方 SQLite。采集程序仍然独立用纯 Go 构建。
set -euo pipefail
case ${1:-} in
  '') targets=(amd64 arm64) ;;
  amd64|arm64) targets=("$1") ;;
  --test|--race) targets=(amd64 arm64) ;;
  *) echo '构建目标应为 amd64 或 arm64' >&2; exit 1 ;;
esac
mkdir -p dist
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
version=$(go run ./tools/sqlite -out "$tmp")
native=$(go env GOHOSTARCH)
tags=libsqlite3,sqlite_omit_load_extension,netgo,osusergo
flags="-linkmode external -extldflags=-static -s -w -X main.version=${TAG:-dev} -X main.updateRepo=${GITHUB_REPOSITORY:-} -X main.updateKey=${UPDATE_KEY:-}"
for arch in "${targets[@]}"; do
  (
    case "$arch" in
      "$native") export CC=gcc ;;
      arm64) export CC=aarch64-linux-gnu-gcc ;;
      amd64) export CC=x86_64-linux-gnu-gcc ;;
    esac
    echo "Linux/$arch · SQLite $version · $CC"
    lib="$tmp/$arch"
    mkdir "$lib"
    "$CC" -std=gnu99 -O2 -fPIC -DHAVE_USLEEP=1 -DSQLITE_THREADSAFE=1 \
      -DSQLITE_OMIT_LOAD_EXTENSION -DSQLITE_DEFAULT_WAL_SYNCHRONOUS=1 \
      -c "$tmp/sqlite3.c" -o "$lib/sqlite3.o"
    ar rcs "$lib/libsqlite3.a" "$lib/sqlite3.o"
    export CGO_ENABLED=1 GOOS=linux GOARCH="$arch" CGO_CFLAGS="-O2 -I$tmp" CGO_LDFLAGS="-L$lib"
    if [[ $arch == "$native" && ${1:-} == --* ]]; then
      race=()
      if [[ $1 == --race ]]; then race=(-race); fi
      go vet -tags "$tags" ./...
      go test -tags "$tags" "${race[@]}" -timeout 30m ./...
      bash tools/release/sqlite-compat.sh "$tags" "$tmp" "$version"
    fi
    out="dist/hostower_linux_$arch"
    go build -tags "$tags" -trimpath -ldflags "$flags" -o "$out" ./cmd/hostower
    elf=$(readelf -l -d "$out")
    if grep -Eq 'INTERP|NEEDED' <<< "$elf"; then echo '面板必须静态链接' >&2; exit 1; fi
    if [[ $arch == "$native" ]]; then
      "$out" version | grep -Fx "SQLite $version (C)"
    fi
  )
done

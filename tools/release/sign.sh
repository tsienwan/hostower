#!/usr/bin/env bash
# 用明确的文件清单签名，不把旧签名或多余文件当成程序。
set -euo pipefail
: "${UPDATE_KEY:?未配置发布公钥}"
: "${HOSTOWER_RELEASE_KEY:?未配置发布私钥}"
files=(dist/hostower_linux_amd64 dist/hostower_linux_arm64)
for file in "${files[@]}"; do test -s "$file"; done
go run ./tools/relsign seal "${files[@]}"
go run ./tools/relsign sign "${files[@]}"
for file in "${files[@]}"; do
  go run ./tools/relsign verify "$UPDATE_KEY" "$file"
done
(cd dist && sha256sum hostower_* > SHA256SUMS)

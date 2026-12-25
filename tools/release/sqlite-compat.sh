#!/usr/bin/env bash
# 新旧驱动双向读写同一份临时数据库。用两个进程，避免两套 SQLite 同时锁定数据库。
set -euo pipefail
tags=$1
tmp=$2
export SWITCH_DIR="$tmp/compat" SWITCH_VERSION="$3"
CGO_ENABLED=0 go test -c -tags sqlitecompat -o "$tmp/portable.test" ./tools/sqlite
go test -c -tags "$tags,sqlitecompat" -o "$tmp/official.test" ./tools/sqlite
SWITCH_STEP=0 "$tmp/portable.test" -test.run '^TestSwitch$' -test.v
SWITCH_STEP=1 "$tmp/official.test" -test.run '^TestSwitch$' -test.v
SWITCH_STEP=2 "$tmp/portable.test" -test.run '^TestSwitch$' -test.v

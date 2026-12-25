//go:build !libsqlite3

package store

import _ "modernc.org/sqlite"

// 纯 Go 源码构建保留原驱动。指定 libsqlite3 却缺少 CGO 时应当编译失败。
const (
	SQLiteEngine  = "Go"
	sqliteDriver  = "sqlite"
	sqliteOptions = "_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
)

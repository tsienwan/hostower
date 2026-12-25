//go:build libsqlite3 && cgo

package store

import _ "github.com/mattn/go-sqlite3"

// 正式构建使用 tools/sqlite 核验的官方 C 源码，静态链接到面板。
// 连接参数由驱动在每次建连时应用，包括连接池重建连接的情况。
const (
	SQLiteEngine  = "C"
	sqliteDriver  = "sqlite3"
	sqliteOptions = "_journal_mode=WAL&_busy_timeout=5000&_foreign_keys=1&_synchronous=NORMAL"
)

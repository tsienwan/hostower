package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSQLiteConnections(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "数据 #1 & 100%")
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := os.Stat(filepath.Join(dir, dbName)); err != nil {
		t.Fatal(err)
	}
	if v, err := SQLiteVersion(); err != nil || v == "" {
		t.Fatalf("查询 SQLite 版本失败 %s %v", v, err)
	}
	if db.Stats().MaxOpenConnections != 1 {
		t.Fatal("单连接约束丢失")
	}
	// 强制下一次查询重新建立连接，防止只初始化首个连接。
	db.SetMaxIdleConns(0)
	for pragma, want := range map[string]string{"journal_mode": "wal", "busy_timeout": "5000", "foreign_keys": "1", "synchronous": "1"} {
		var got string
		if err := db.QueryRow("PRAGMA " + pragma).Scan(&got); err != nil || got != want {
			t.Fatalf("%s = %q，需要 %q，%v", pragma, got, want, err)
		}
	}
	if _, err = db.Exec("INSERT INTO passkeys(id,user_id,name,credential,created_at) VALUES(?, 'absent','test','{}','')", []byte{1}); err == nil {
		t.Fatal("未执行外键约束")
	}
	put(t, db, "test", "原数据")
	if err = takeSnapshot(db, dir, SchemaVersion()); err != nil {
		t.Fatal(err)
	}
	all, err := Snapshots(dir)
	if err != nil || len(all) != 1 {
		t.Fatalf("快照异常 %v %v", all, err)
	}
	snap, err := OpenSnapshot(dir, all[0])
	if err != nil {
		t.Fatal(err)
	}
	defer snap.Close()
	if got := setting(t, snap, "test"); got != "原数据" {
		t.Fatalf("读回快照 %q", got)
	}
	if _, err = snap.Exec("UPDATE settings SET value='changed' WHERE key='test'"); err == nil {
		t.Fatal("快照应该只读")
	}
}

// 已经部署的自定义路径可能被旧驱动按 URI 截断或解码。不能静默初始化第二份数据库。
func TestAmbiguousDatabasePath(t *testing.T) {
	for name, old := range map[string]string{
		"data#one": "data", "data?one": "data", "data%00one": "data",
		"data%20one": "data one/" + dbName, "sale%20100%": "sale 100%/" + dbName,
	} {
		// 父目录本身不能含有测试名称里的 URI 分隔符。
		base := t.TempDir()
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(base, name)
			legacy := filepath.Join(base, old)
			if err := os.MkdirAll(filepath.Dir(legacy), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(legacy, []byte("原文件"), 0600); err != nil {
				t.Fatal(err)
			}
			if db, err := Open(dir); err == nil {
				db.Close()
				t.Fatal("旧库位置有歧义时不能创建新库")
			}
			if _, err := os.Stat(dir); err == nil {
				t.Fatal("不应该建库")
			}
			if b, err := os.ReadFile(legacy); err != nil || string(b) != "原文件" {
				t.Fatal("不应该修改旧文件")
			}
		})
	}
}

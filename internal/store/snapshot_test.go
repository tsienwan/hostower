package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// extend 临时多加一条迁移，模拟“更新的版本”；测试结束后还原。
func extend(t *testing.T, stmts ...string) {
	t.Helper()
	old := migrations
	migrations = append(append([]string{}, old...), stmts...)
	t.Cleanup(func() { migrations = old })
}

func setting(t *testing.T, db *sql.DB, key string) string {
	t.Helper()
	var v string
	if err := db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&v); err != nil && !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	return v
}

func put(t *testing.T, db *sql.DB, key, value string) {
	t.Helper()
	if _, err := db.Exec("INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", key, value); err != nil {
		t.Fatal(err)
	}
}

// 升级 → 留快照 → 旧版本打不开 → 换回快照 → 旧版本能用，原来的库还在。
func TestSnapshotAndRestore(t *testing.T) {
	dir := t.TempDir()
	base := migrations
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	put(t, db, "who", "旧版本")
	db.Close()
	if s, _ := Snapshots(dir); len(s) != 0 {
		t.Fatalf("新建和没有升级时不用留快照：%+v", s)
	}

	extend(t, "CREATE TABLE extra (a TEXT)", "ALTER TABLE extra ADD COLUMN b TEXT")
	if db, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	put(t, db, "who", "新版本")
	snaps, err := Snapshots(dir)
	if err != nil || len(snaps) != 1 || snaps[0].Schema != len(base) || snaps[0].Size == 0 || time.Since(snaps[0].At) > time.Minute {
		t.Fatalf("升级之前应该留一份快照：%+v %v", snaps, err)
	}
	if _, err := RestoreSnapshot(dir, snaps[0]); !errors.Is(err, ErrInUse) {
		t.Fatalf("面板还开着库时不能换：%v", err)
	}
	if got := setting(t, db, "who"); got != "新版本" {
		t.Fatalf("换不成时原来的库应原样能用：%q", got)
	}
	db.Close()

	migrations = base
	var newer *NewerError
	if _, err := Open(dir); !errors.As(err, &newer) || newer.Have != len(base)+2 {
		t.Fatalf("旧版本应该拒绝打开升级过的库：%v", err)
	}
	kept, err := RestoreSnapshot(dir, snaps[0])
	if err != nil {
		t.Fatal(err)
	}
	if db, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if got := setting(t, db, "who"); got != "旧版本" {
		t.Fatalf("应该换回升级之前的数据：%q", got)
	}
	old, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, kept, dbName)))
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if got := setting(t, old, "who"); got != "新版本" {
		t.Fatalf("原来的库应该留着：%q", got)
	}
	if s, _ := Snapshots(dir); len(s) != 1 {
		t.Fatalf("快照本身应该留着：%+v", s)
	}
}

// 快照只留最近几份；留不下来就不升级。
func TestSnapshotLimits(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	snapDir := filepath.Join(dir, SnapshotDir)
	os.MkdirAll(snapDir, 0o700)
	for _, n := range []string{"schema1-20260101T000000Z.db", "schema2-20260201T000000Z.db", "schema3-20260301T000000Z.db", "不相干的文件.db"} {
		os.WriteFile(filepath.Join(snapDir, n), []byte("x"), 0o600)
	}
	extend(t, "CREATE TABLE extra (a TEXT)")
	if db, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, _ := Snapshots(dir)
	if len(s) != keepSnapshots || s[len(s)-1].Schema != 2 {
		t.Fatalf("只留最近 %d 份：%+v", keepSnapshots, s)
	}
	if _, err := os.Stat(filepath.Join(snapDir, "不相干的文件.db")); err != nil {
		t.Fatal("不认识的文件不能动")
	}
	if _, err := RestoreSnapshot(dir, s[1]); err == nil {
		t.Fatal("坏的快照不能换上去")
	}

	dir = t.TempDir()
	if db, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	db.Close()
	know := len(migrations)
	os.WriteFile(filepath.Join(dir, SnapshotDir), []byte("占住名字，建不了目录"), 0o600)
	extend(t, "CREATE TABLE extra2 (a TEXT)")
	if _, err := Open(dir); err == nil {
		t.Fatal("留不下快照时不应该升级")
	}
	raw, err := OpenAsIs(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	var have int
	if raw.QueryRow("PRAGMA user_version").Scan(&have); have != know {
		t.Fatalf("结构应保持在 %d，现在是 %d", know, have)
	}
}

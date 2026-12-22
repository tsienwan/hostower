package panelbackup

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/backup"
	"github.com/tsienwan/hostower/internal/store"
)

var pass = []byte("correct horse battery")

// dataDir 是一个有数据的数据目录，数据库开着（面板在运行时也要能备份）。
func dataDir(t *testing.T) string {
	t.Helper()
	t.Setenv("HOSTOWER_MASTER_KEY_FILE", "")
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec("INSERT INTO settings (key, value) VALUES ('probe', 'here')"); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"master_key": "not-a-real-key", "audit.jsonl": "{}\n", "recordings/a.cast": "rec", "backups/rq_1/web-1/x": "old",
		DirName + "/hostower-20260101-000000.htbk": "命令行做的", DirName + "/note.txt": "x"} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestWrite(t *testing.T) {
	dir := dataDir(t)
	target := filepath.Join(dir, DirName, FileName(time.Now(), true))
	res, err := Write(context.Background(), Options{DataDir: dir, Target: target, Passphrase: pass, Version: "v1", Recordings: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 5 || !res.HasKey || res.Size == 0 {
		t.Fatalf("结果不对：%+v", res)
	}
	b, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if _, err := backup.Extract(bytes.NewReader(b), pass, out, Allowed); err != nil {
		t.Fatal(err)
	}
	// 已有的备份文件不会再套进新的备份里。
	if _, err := os.Stat(filepath.Join(out, DirName)); err == nil {
		t.Fatal("备份里不该有别的备份")
	}
	// 恢复出来的数据库打得开，内容还在。
	db, err := store.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var v string
	if err := db.QueryRow("SELECT value FROM settings WHERE key='probe'").Scan(&v); err != nil || v != "here" {
		t.Fatalf("数据库内容不对：%q %v", v, err)
	}
	// 快照和半份都没有留下；不带录像时里面没有录像。
	left, _ := os.ReadDir(filepath.Join(dir, DirName))
	if len(left) != 3 {
		t.Fatalf("目录里应该只有原来的两个文件和新备份：%v", left)
	}
	if res, err := Write(context.Background(), Options{DataDir: dir, Target: target + "2", Passphrase: pass}); err != nil || res.Files != 4 {
		t.Fatalf("不带录像：%+v %v", res, err)
	}
}

// 中途停下不留半份；断电留下的旧快照在下一次备份时清掉。
func TestWriteLeavesNothing(t *testing.T) {
	dir := dataDir(t)
	old := filepath.Join(dir, DirName, ".snapshot-1-1.db")
	fresh := filepath.Join(dir, DirName, "hostower-auto-20260102-000000.htbk.partial")
	for _, p := range []string{old, fresh} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	target := filepath.Join(dir, DirName, "hostower-auto-20260103-000000.htbk")
	if _, err := Write(ctx, Options{DataDir: dir, Target: target, Passphrase: pass}); err == nil {
		t.Fatal("应该报错")
	}
	for _, p := range []string{old, target, target + partial} {
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("%s 不该留着", filepath.Base(p))
		}
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("一天以内的可能是正在做的，不该删")
	}
}

func TestListAndPrune(t *testing.T) {
	dir := dataDir(t)
	for _, n := range []string{"hostower-auto-20260101-030000.htbk", "hostower-auto-20260103-030000.htbk", "hostower-auto-20260102-030000.htbk", "hostower-auto-20260104-030000.htbk.partial"} {
		if err := os.WriteFile(filepath.Join(dir, DirName, n), []byte(n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	items, err := List(dir)
	if err != nil || len(items) != 4 || items[0].Name != "hostower-auto-20260103-030000.htbk" || !items[0].Auto || items[3].Auto || items[0].Bytes == 0 {
		t.Fatalf("列表不对：%+v %v", items, err)
	}
	removed, err := Prune(dir, 2)
	if err != nil || len(removed) != 1 || removed[0] != "hostower-auto-20260101-030000.htbk" {
		t.Fatalf("应该只删最旧的那份自动备份：%v %v", removed, err)
	}
	// 命令行做的不参与清理。
	if items, _ := List(dir); len(items) != 3 || items[2].Name != "hostower-20260101-000000.htbk" {
		t.Fatalf("清理之后不对：%+v", items)
	}
	if items, err := List(t.TempDir()); err != nil || len(items) != 0 {
		t.Fatalf("没有备份时应该是空的：%v %v", items, err)
	}
}

//go:build sqlitecompat

package main

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/secrets"
	"github.com/tsienwan/hostower/internal/store"
)

// 构建脚本依次用两种驱动运行独立进程。前两次退出时故意留下已提交的 WAL，
// 下一次只能通过同一个数据目录恢复，不能靠进程内的连接、缓存或导出导入。
func TestSwitch(t *testing.T) {
	dir := os.Getenv("SWITCH_DIR")
	step, err := strconv.Atoi(os.Getenv("SWITCH_STEP"))
	if dir == "" || err != nil || step < 0 || step > 2 {
		t.Fatal("请通过构建脚本运行")
	}
	want := "Go"
	if step == 1 {
		want = "C"
	}
	if store.SQLiteEngine != want {
		t.Fatalf("实际引擎 %s，要求 %s", store.SQLiteEngine, want)
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	keyFile := filepath.Join(dir, "fixture")
	if step == 0 {
		check(os.Mkdir(dir, 0700))
		data := make([]byte, 96)
		_, err = rand.Read(data)
		check(err)
		check(os.WriteFile(keyFile, data, 0600))
	} else {
		fi, err := os.Stat(filepath.Join(dir, "hostower.db-wal"))
		check(err)
		if fi.Size() <= 32 {
			t.Fatal("预期 WAL 有待合入的页")
		}
	}
	data, err := os.ReadFile(keyFile)
	check(err)
	db, err := store.Open(dir)
	check(err)
	v, err := store.SQLiteVersion()
	check(err)
	t.Logf("第 %d 步，SQLite %s (%s)，结构 %d", step, v, want, store.SchemaVersion())
	if step == 1 && v != os.Getenv("SWITCH_VERSION") {
		t.Fatal("未链接已锁定的 SQLite")
	}
	sec := secrets.New(db, data[:32])
	const request = `{"id":"req-1","state":"approved","approver":"owner","intent":"测试审批"}`
	if step == 0 {
		_, err = db.Exec("INSERT INTO requests(id,created_at,state,body) VALUES('req-1','2026-01-01T00:00:00Z','approved',?)", request)
		check(err)
		_, err = db.Exec("INSERT INTO settings(key,value) VALUES('test.switch','保留设置')")
		check(err)
	} else {
		plain, err := sec.Get("test/switch")
		check(err)
		if !bytes.Equal(plain, data[32*step:32*(step+1)]) {
			t.Fatal("凭据没有保留")
		}
	}
	var body, setting, integrity string
	check(db.QueryRow("SELECT body FROM requests WHERE id='req-1' AND state='approved'").Scan(&body))
	check(db.QueryRow("SELECT value FROM settings WHERE key='test.switch'").Scan(&setting))
	check(db.QueryRow("PRAGMA integrity_check").Scan(&integrity))
	if body != request || setting != "保留设置" || integrity != "ok" {
		t.Fatal("审批记录、设置或数据库校验失败")
	}
	before, err := audit.Verify(t.Context(), db)
	check(err)
	if !before.OK || before.Count != int64(step) {
		t.Fatal("原审计链异常")
	}
	if step < 2 {
		check(sec.Put("test/switch", data[32*(step+1):32*(step+2)]))
	}
	_, err = audit.Open(db, nil).Append(t.Context(), audit.Entry{Type: "test.switch", Message: want})
	check(err)
	after, err := audit.Verify(t.Context(), db)
	check(err)
	if !after.OK || after.Count != before.Count+1 {
		t.Fatal("追加后审计链异常")
	}
	if step == 2 {
		check(db.Close())
	}
}

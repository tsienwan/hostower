package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/store"
)

// upgraded 做出一个“新版本刚升级过数据库”的数据目录：留了一份快照，库的结构版本比这个程序认识的新，多出 extra 这些审计记录。
func upgraded(t *testing.T, extra ...audit.Entry) (dir string, at time.Time) {
	t.Helper()
	dir, at = t.TempDir(), time.Now().UTC().Truncate(time.Second)
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	l := audit.Open(db, nil)
	add := func(e audit.Entry) {
		if _, err := l.Append(context.Background(), e); err != nil {
			t.Fatal(err)
		}
	}
	add(audit.Entry{Type: "system.started", Entry: "system", Detail: map[string]any{"version": "v1.0.0"}})
	if err := os.MkdirAll(filepath.Join(dir, store.SnapshotDir), 0o700); err != nil {
		t.Fatal(err)
	}
	snap := filepath.Join(dir, store.SnapshotDir, "schema"+itoa(store.SchemaVersion())+"-"+at.Format("20060102T150405Z")+".db")
	if _, err := db.Exec("VACUUM INTO ?", snap); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE from_the_future (a TEXT); PRAGMA user_version = " + itoa(store.SchemaVersion()+1)); err != nil {
		t.Fatal(err)
	}
	for _, e := range extra {
		add(e)
	}
	return dir, at
}

func itoa(n int) string {
	if n >= 10 {
		return itoa(n/10) + itoa(n%10)
	}
	return string(rune('0' + n))
}

// 新版本升级了数据库却没起来：换回快照，多出来的系统记录记下条数和最后一条的哈希。
func TestRollbackAfterFailedUpdate(t *testing.T) {
	dir, at := upgraded(t, audit.Entry{Type: "system.started", Entry: "system"})
	if _, err := store.Open(dir); err == nil {
		t.Fatal("这时旧版本应该打不开")
	}
	if r, err := RollbackAfterFailedUpdate(dir, at.Add(time.Hour)); r != nil || err != nil {
		t.Fatalf("快照不是这次切换留下的，不能用它：%+v %v", r, err)
	}
	r, err := RollbackAfterFailedUpdate(dir, at)
	if err != nil || r == nil || r.Dropped != 1 || r.LastHash == "" || r.From != store.SchemaVersion()+1 || r.To != store.SchemaVersion() {
		t.Fatalf("应该换回快照：%+v %v", r, err)
	}
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if res, err := audit.Verify(context.Background(), db); err != nil || !res.OK || res.Count != 1 {
		t.Fatalf("换回后审计链应该完整：%+v %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(dir, r.Kept, "hostower.db")); err != nil {
		t.Fatal("换下来的库要留着")
	}
	snaps, _ := store.Snapshots(dir)
	if v := SnapshotVersion(dir, snaps[0]); v != "v1.0.0" {
		t.Fatalf("应该认出快照当时的版本：%q", v)
	}
}

// 升级之后已经有人操作过：不自动换回，免得这些记录从现用的库里消失；人在命令行里明确要求时可以。
func TestRollbackKeepsActivity(t *testing.T) {
	dir, at := upgraded(t, audit.Entry{Type: "request.submitted", Entry: "web", Actor: "u1"})
	if r, err := RollbackAfterFailedUpdate(dir, at); !errors.Is(err, ErrActivity) || r != nil {
		t.Fatalf("有操作记录时不能自动换回：%+v %v", r, err)
	}
	snaps, _ := store.Snapshots(dir)
	if r, err := RollbackTo(dir, snaps[0]); err != nil || r.Dropped != 1 {
		t.Fatalf("人明确要求时可以换回：%+v %v", r, err)
	}
}

// 没有升级过结构：数据库原样不动。
func TestRollbackNothingToDo(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	if r, err := RollbackAfterFailedUpdate(dir, time.Now()); r != nil || err != nil {
		t.Fatalf("没有快照就什么也不做：%+v %v", r, err)
	}
}

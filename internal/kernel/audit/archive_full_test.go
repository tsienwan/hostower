package audit

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/store"
)

// fullDisk 写到 left 个字节就报“磁盘满了”。
type fullDisk struct{ left int }

var errFull = errors.New("磁盘满了")

func (d *fullDisk) Write(p []byte) (int, error) {
	if len(p) > d.left {
		n := d.left
		d.left = 0
		return n, errFull
	}
	d.left -= len(p)
	return len(p), nil
}

func fill(t *testing.T, n int) *Log {
	t.Helper()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	l := Open(db, nil)
	for i := 0; i < n; i++ {
		if _, err := l.Append(context.Background(), Entry{Type: "test", Message: time.Now().String()}); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

// 归档时磁盘写满：不管写到哪里断的，都要报错，不能当成写好了（调用方随后会从数据库里删掉这些记录）。
func TestExportReportsFullDisk(t *testing.T) {
	l := fill(t, 300)
	ctx := context.Background()
	size := 0
	for size = 1 << 10; ; size *= 2 {
		if _, _, err := l.export(ctx, &fullDisk{left: size}, Genesis, 1, 300); err == nil {
			break
		}
	}
	// 找到刚好写得下的大小，再从中间和结尾（gzip 的收尾）各截一刀。
	lo, hi := size/2, size
	for hi-lo > 1 {
		if mid := (lo + hi) / 2; func() bool { _, _, err := l.export(ctx, &fullDisk{left: mid}, Genesis, 1, 300); return err == nil }() {
			hi = mid
		} else {
			lo = mid
		}
	}
	for _, left := range []int{0, 1, hi / 3, hi / 2, hi - 9, hi - 1} {
		if _, n, err := l.export(ctx, &fullDisk{left: left}, Genesis, 1, 300); !errors.Is(err, errFull) || n != 0 {
			t.Errorf("只写得下 %d / %d 字节时应报错，得到 n=%d err=%v", left, hi, n, err)
		}
	}
}

// 归档写不进去时，数据库里的记录一条都不能少。
func TestArchiveKeepsRecordsWhenDiskFull(t *testing.T) {
	if _, err := os.Stat("/dev/full"); err != nil {
		t.Skip("这个系统没有 /dev/full")
	}
	l := fill(t, 300)
	dir := t.TempDir()
	if err := os.Symlink("/dev/full", filepath.Join(dir, "audit-0000000001-0000000250.jsonl.gz.tmp")); err != nil {
		t.Skip(err)
	}
	if cp, err := l.Archive(context.Background(), dir, 250); err == nil || cp != nil {
		t.Fatalf("写不进归档文件应报错，得到 %+v %v", cp, err)
	}
	var n int
	if err := l.db.QueryRow("SELECT COUNT(*) FROM audit WHERE seq <= 250").Scan(&n); err != nil || n != 250 {
		t.Fatalf("记录应原样留在数据库里，还剩 %d 条（%v）", n, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.gz")); len(left) != 0 {
		t.Errorf("不应留下归档文件：%v", left)
	}
}

package store

// 升级快照：新版本第一次启动、要升级数据库结构之前，先在数据目录的 db-snapshots 里留一份完整的数据库。
// 结构只进不退，旧版本打不开升级过的库；有了快照，退回旧版本时可以把库换回升级之前的样子。

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"time"
)

// SnapshotDir 是数据目录里放升级快照的子目录。
const SnapshotDir = "db-snapshots"

// keepSnapshots 是保留最近几份升级快照。
const keepSnapshots = 3

const dbName = "hostower.db"

const snapshotStamp = "20060102T150405Z"

var snapshotRe = regexp.MustCompile(`^schema([0-9]{1,6})-([0-9]{8}T[0-9]{6}Z)\.db$`)

// ErrInUse 表示数据库还被别的进程开着（多半是面板还在运行）。
var ErrInUse = errors.New("数据库还在使用中：先停掉面板")

// Snapshot 是一份升级之前留下的数据库。
type Snapshot struct {
	File   string // 文件名（在 SnapshotDir 里）
	Schema int    // 它的结构版本
	At     time.Time
	Size   int64
}

// Snapshots 列出升级快照，新的在前。
func Snapshots(dataDir string) ([]Snapshot, error) {
	entries, err := os.ReadDir(filepath.Join(dataDir, SnapshotDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Snapshot
	for _, e := range entries {
		m := snapshotRe.FindStringSubmatch(e.Name())
		if m == nil || !e.Type().IsRegular() {
			continue
		}
		at, err := time.Parse(snapshotStamp, m[2])
		info, ierr := e.Info()
		if err != nil || ierr != nil {
			continue
		}
		schema, _ := strconv.Atoi(m[1])
		out = append(out, Snapshot{File: e.Name(), Schema: schema, At: at, Size: info.Size()})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.After(out[j].At)
		}
		return out[i].Schema > out[j].Schema
	})
	return out, nil
}

// takeSnapshot 在升级结构之前留一份快照。留不下来就报错，调用方不升级。
func takeSnapshot(db *sql.DB, dataDir string, schema int) error {
	dir := filepath.Join(dataDir, SnapshotDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	name := fmt.Sprintf("schema%d-%s.db", schema, time.Now().UTC().Format(snapshotStamp))
	tmp := filepath.Join(dir, name+".tmp")
	os.Remove(tmp)
	defer os.Remove(tmp) // 成功时已经改名，这里删不到
	if _, err := db.Exec("VACUUM INTO ?", tmp); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	if err := checkSnapshot(tmp, schema); err != nil {
		return err
	}
	if err := syncFile(tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
		return err
	}
	// 只留最近几份；清不掉旧的不影响这次升级。
	if all, err := Snapshots(dataDir); err == nil && len(all) > keepSnapshots {
		for _, s := range all[keepSnapshots:] {
			os.Remove(filepath.Join(dir, s.File))
		}
	}
	return nil
}

// checkSnapshot 确认一份快照能打开、没有损坏、结构版本对得上。
func checkSnapshot(path string, schema int) error {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	var have int
	if err := db.QueryRow("PRAGMA user_version").Scan(&have); err != nil {
		return fmt.Errorf("快照打不开：%w", err)
	}
	if have != schema {
		return fmt.Errorf("快照的结构版本是 %d，应该是 %d", have, schema)
	}
	var res string
	if err := db.QueryRow("PRAGMA quick_check(1)").Scan(&res); err != nil {
		return fmt.Errorf("快照打不开：%w", err)
	}
	if res != "ok" {
		return errors.New("快照已损坏")
	}
	return nil
}

// OpenSnapshot 以只读方式打开一份快照。
func OpenSnapshot(dataDir string, s Snapshot) (*sql.DB, error) {
	path := filepath.Join(dataDir, SnapshotDir, s.File)
	if err := checkSnapshot(path, s.Schema); err != nil {
		return nil, err
	}
	return sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
}

// OpenAsIs 打开数据目录里现有的数据库，不建库、不升级结构。
// 只给退回快照用：那时的库可能比这个程序新，也可能故意要保持在旧的结构上。
func OpenAsIs(dataDir string) (*sql.DB, error) {
	if _, err := os.Stat(filepath.Join(dataDir, dbName)); err != nil {
		return nil, err
	}
	return open(dataDir)
}

// RestoreSnapshot 把数据库换成一份快照：先确认没有别的进程开着，再把现在的库挪进 db-snapshots/replaced-<时间>（不删），
// 放上快照的副本（快照本身留着）。返回原来的库挪到了哪里（相对数据目录）。
func RestoreSnapshot(dataDir string, s Snapshot) (kept string, err error) {
	src := filepath.Join(dataDir, SnapshotDir, s.File)
	if err := checkSnapshot(src, s.Schema); err != nil {
		return "", err
	}
	dst := filepath.Join(dataDir, dbName)
	if err := settle(dataDir); err != nil {
		return "", err
	}
	tmp := dst + ".restoring"
	defer os.Remove(tmp)
	if err := copyFile(src, tmp); err != nil {
		return "", err
	}
	kept = filepath.Join(SnapshotDir, "replaced-"+time.Now().UTC().Format(snapshotStamp))
	aside := filepath.Join(dataDir, kept)
	if err := os.MkdirAll(aside, 0o700); err != nil {
		return "", err
	}
	if err := os.Rename(dst, filepath.Join(aside, dbName)); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Rename(filepath.Join(aside, dbName), dst) // 放不上快照就把原来的放回去
		return "", err
	}
	return kept, nil
}

// settle 把还在 WAL 里的内容并回数据库文件，之后数据库就是单独一个文件。
// 退出 WAL 模式要独占数据库，所以别的进程还开着它时这一步会失败。
func settle(dataDir string) error {
	db, err := OpenAsIs(dataDir)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.Exec("PRAGMA busy_timeout = 1000"); err != nil {
		return err
	}
	var mode string
	if err := db.QueryRow("PRAGMA journal_mode = DELETE").Scan(&mode); err != nil || mode != "delete" {
		return ErrInUse
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

func syncFile(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	err = f.Sync()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

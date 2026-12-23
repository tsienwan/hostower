// Package panelbackup 把面板自己的数据收齐，写成一个用口令加密的备份文件（格式见 internal/backup）。
// 命令行 hostower backup 和面板里的自动备份都用它。备份里有主密钥：没有任何接口把这些文件发给浏览器。
package panelbackup

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/backup"
	"github.com/tsienwan/hostower/internal/store"
)

// Dirs 是备份里按目录收的内容；Files 是按单个文件收的。恢复时也只认这些名字。
// 备份文件自己放在 DirName 里，不在其中，所以不会一份套一份。
var (
	Files = []string{"hostower.db", "master_key", "audit.jsonl", "initial-password"}
	Dirs  = []string{"audit-archive", "recordings", "backups"}
)

// DirName 是数据目录里放备份文件的目录。
const DirName = "panel-backups"

// LastKey 是设置表里“上一次自动备份的结果”那一行。
const LastKey = "panel_backup_last"

const (
	ext     = ".htbk"
	partial = ".partial"
	// autoPrefix 是面板自己做的备份的名字开头。只有它们参与“留几份”的清理，命令行做的不动。
	autoPrefix = "hostower-auto-"
	stampFmt   = "20060102-150405"
)

var nameRe = regexp.MustCompile(`^hostower-(auto-)?(\d{8}-\d{6})\.htbk$`)

// Allowed 报告一个名字能不能出现在备份里。
func Allowed(name string) bool {
	for _, f := range Files {
		if name == f {
			return true
		}
	}
	for _, d := range Dirs {
		if strings.HasPrefix(name, d+"/") {
			return true
		}
	}
	return false
}

// MasterKeyPath 是主密钥文件的位置：显式配置的那个，否则是数据目录里自动生成的。
func MasterKeyPath(dataDir string) string {
	if p := os.Getenv("HOSTOWER_MASTER_KEY_FILE"); p != "" {
		return p
	}
	return filepath.Join(dataDir, "master_key")
}

// HasMasterKey 报告备份里会不会有主密钥（用环境变量直接给主密钥时没有文件，备份里也就没有）。
func HasMasterKey(dataDir string) bool {
	st, err := os.Stat(MasterKeyPath(dataDir))
	return err == nil && !st.IsDir()
}

// FileName 是新备份的文件名。auto 表示由面板自己做的。
func FileName(at time.Time, auto bool) string {
	if auto {
		return autoPrefix + at.Format(stampFmt) + ext
	}
	return "hostower-" + at.Format(stampFmt) + ext
}

// Options 说明一次备份。
type Options struct {
	DataDir    string
	Target     string // 备份文件的完整路径
	Passphrase []byte
	Version    string
	Recordings bool // 连终端录像一起
}

// Result 是写好的备份。
type Result struct {
	Files  int
	Raw    int64 // 原始大小
	Size   int64 // 备份文件的大小
	HasKey bool  // 里面有主密钥
}

// Write 写一份备份：数据库取一致的快照（面板在运行也可以），写到临时名字，重新读一遍、解开核对清单，全对才改成正式的名字。
// 中途失败不留下半份。
func Write(ctx context.Context, o Options) (Result, error) {
	var res Result
	dir := filepath.Join(o.DataDir, DirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return res, err
	}
	cleanStale(dir, time.Now())
	// 用自己的连接取快照：面板的数据库只有一个连接，占着它时别的读写都要等。
	db, err := store.Open(o.DataDir)
	if err != nil {
		return res, err
	}
	defer db.Close()
	snap := filepath.Join(dir, fmt.Sprintf(".snapshot-%d-%d.db", os.Getpid(), time.Now().UnixNano()))
	defer os.Remove(snap)
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", snap); err != nil {
		return res, fmt.Errorf("取数据库快照失败：%w", err)
	}
	if err := os.Chmod(snap, 0o600); err != nil {
		return res, err
	}
	sources := []backup.Source{
		{Name: "hostower.db", Path: snap},
		{Name: "master_key", Path: MasterKeyPath(o.DataDir)},
		{Name: "audit.jsonl", Path: filepath.Join(o.DataDir, "audit.jsonl")},
		{Name: "initial-password", Path: filepath.Join(o.DataDir, "initial-password")},
	}
	for _, d := range Dirs {
		if d == "recordings" && !o.Recordings {
			continue
		}
		sources = append(sources, backup.Source{Name: d, Path: filepath.Join(o.DataDir, d)})
	}
	tmp := o.Target + partial
	f, err := os.OpenFile(tmp, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return res, err
	}
	done := false
	defer func() {
		f.Close()
		if !done {
			os.Remove(tmp)
		}
	}()
	w := bufio.NewWriterSize(ctxWriter{ctx, f}, 1<<20)
	m, err := backup.Create(w, o.Passphrase, o.Version, store.SchemaVersion(), sources)
	if err == nil {
		err = w.Flush()
	}
	if err == nil {
		err = f.Sync()
	}
	if err != nil {
		return res, err
	}
	// 重新读一遍：解密、解压、逐个文件核对大小和 SHA-256。
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return res, err
	}
	back, err := backup.Verify(bufio.NewReaderSize(ctxReader{ctx, f}, 1<<20), o.Passphrase, Allowed)
	if err != nil {
		return res, fmt.Errorf("写完重新读一遍时没有通过核对：%w", err)
	}
	if len(back.Files) != len(m.Files) {
		return res, errors.New("写完重新读一遍时没有通过核对")
	}
	st, err := f.Stat()
	if err != nil {
		return res, err
	}
	if err := f.Close(); err != nil {
		return res, err
	}
	if err := os.Rename(tmp, o.Target); err != nil {
		return res, err
	}
	done = true
	res.Files, res.Size = len(m.Files), st.Size()
	for _, x := range m.Files {
		res.Raw += x.Size
		res.HasKey = res.HasKey || x.Name == "master_key"
	}
	return res, nil
}

// Estimate 是备份前数据的原始大小（不含快照），用来看剩余空间够不够。
func Estimate(dataDir string) int64 {
	var n int64
	for _, name := range []string{"hostower.db", "hostower.db-wal", "audit.jsonl"} {
		if st, err := os.Stat(filepath.Join(dataDir, name)); err == nil {
			n += st.Size()
		}
	}
	for _, d := range Dirs {
		filepath.WalkDir(filepath.Join(dataDir, d), func(_ string, e os.DirEntry, err error) error {
			if err == nil && e.Type().IsRegular() {
				if st, err := e.Info(); err == nil {
					n += st.Size()
				}
			}
			return nil
		})
	}
	return n
}

// Item 是一份已有的备份。
type Item struct {
	Name  string    `json:"name"`
	At    time.Time `json:"at"`
	Bytes int64     `json:"bytes"`
	Auto  bool      `json:"auto"` // 面板自己做的（另一种是命令行做的）
}

// List 列出数据目录里已有的备份，新的在前。改过名字的不认。
func List(dataDir string) ([]Item, error) {
	entries, err := os.ReadDir(filepath.Join(dataDir, DirName))
	if errors.Is(err, os.ErrNotExist) {
		return []Item{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Item{}
	for _, e := range entries {
		m := nameRe.FindStringSubmatch(e.Name())
		if m == nil || !e.Type().IsRegular() {
			continue
		}
		at, err := time.ParseInLocation(stampFmt, m[2], time.Local)
		if err != nil {
			continue
		}
		st, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, Item{Name: e.Name(), At: at, Bytes: st.Size(), Auto: m[1] != ""})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name[len(out[i].Name)-20:] > out[j].Name[len(out[j].Name)-20:] })
	return out, nil
}

// Extra 返回只留最近 keep 份时多出来的那些面板自己做的备份。命令行做的不算。
func Extra(dataDir string, keep int) ([]Item, error) {
	items, err := List(dataDir)
	if err != nil {
		return nil, err
	}
	var extra []Item
	n := 0
	for _, it := range items {
		if !it.Auto {
			continue
		}
		if n++; n > keep {
			extra = append(extra, it)
		}
	}
	return extra, nil
}

// Prune 只留最近 keep 份面板自己做的备份，返回删掉了哪些。命令行做的不动。
func Prune(dataDir string, keep int) ([]string, error) {
	extra, err := Extra(dataDir, keep)
	if err != nil {
		return nil, err
	}
	var removed []string
	for _, it := range extra {
		// 列出来之后刚被人在页面上删掉的，等于已经清理了。
		if err := Remove(dataDir, it); err != nil && !errors.Is(err, os.ErrNotExist) {
			return removed, err
		}
		removed = append(removed, it.Name)
	}
	return removed, nil
}

// Find 按文件名找一份已有的备份。只认 List 列得出来的，所以名字里带不进路径。
func Find(dataDir, name string) (Item, bool, error) {
	items, err := List(dataDir)
	for _, it := range items {
		if it.Name == name {
			return it, true, nil
		}
	}
	return Item{}, false, err
}

// Remove 删掉一份备份。it 要来自 List 或 Find。
func Remove(dataDir string, it Item) error {
	return os.Remove(filepath.Join(dataDir, DirName, it.Name))
}

// cleanStale 删掉中途断掉（比如进程被杀）留下的快照和半份备份。快照是没加密的，不能一直留着；一天以内的可能是正在做的，不动。
func cleanStale(dir string, now time.Time) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		n := e.Name()
		if !strings.HasPrefix(n, ".snapshot-") && !strings.HasSuffix(n, ext+partial) {
			continue
		}
		if st, err := e.Info(); err == nil && st.Mode().IsRegular() && now.Sub(st.ModTime()) > 24*time.Hour {
			os.Remove(filepath.Join(dir, n))
		}
	}
}

type ctxWriter struct {
	ctx context.Context
	w   io.Writer
}

func (c ctxWriter) Write(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.w.Write(p)
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

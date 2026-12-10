package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/tsienwan/hostower/internal/app"
	"github.com/tsienwan/hostower/internal/backup"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/store"
)

// 面板自己的备份和恢复。只有命令行入口：恢复会整个替换数据库，不适合在面板运行时从网页上触发；
// 能执行它的人本来就能读到数据目录。

const backupPassEnv = "HOSTOWER_BACKUP_PASSPHRASE"

// backupDirs 是备份里按目录收的内容；backupFiles 是按单个文件收的。恢复时也只认这些名字。
var (
	backupFiles = []string{"hostower.db", "master_key", "audit.jsonl", "initial-password"}
	backupDirs  = []string{"audit-archive", "recordings", "backups"}
)

func backupAllowed(name string) bool {
	for _, f := range backupFiles {
		if name == f {
			return true
		}
	}
	for _, d := range backupDirs {
		if strings.HasPrefix(name, d+"/") {
			return true
		}
	}
	return false
}

// masterKeyPath 是主密钥文件的位置：显式配置的那个，否则是数据目录里自动生成的。
func masterKeyPath(dataDir string) string {
	if p := os.Getenv("HOSTOWER_MASTER_KEY_FILE"); p != "" {
		return p
	}
	return filepath.Join(dataDir, "master_key")
}

// readPassphrase 取口令：口令文件 → 环境变量 → 终端上输入（不回显）。confirm 为真时要输入两遍。
func readPassphrase(file string, confirm bool) ([]byte, error) {
	var pass string
	switch {
	case file != "":
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("读取口令文件：%w", err)
		}
		pass = strings.TrimRight(string(b), "\r\n")
	case os.Getenv(backupPassEnv) != "":
		pass = os.Getenv(backupPassEnv)
	case term.IsTerminal(int(os.Stdin.Fd())):
		fmt.Fprint(os.Stderr, "口令（输入时不显示）：")
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return nil, err
		}
		pass = string(b)
		if confirm {
			fmt.Fprint(os.Stderr, "再输入一遍：")
			b2, err := term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Fprintln(os.Stderr)
			if err != nil {
				return nil, err
			}
			if string(b2) != pass {
				return nil, errors.New("两次输入的口令不一样")
			}
		}
	default:
		return nil, errors.New("没有口令：在终端里运行（会提示输入），或者用 --passphrase-file 指向一个只含口令的文件，或者设置环境变量 " + backupPassEnv)
	}
	if utf8.RuneCountInString(pass) < backup.MinPassphrase {
		return nil, fmt.Errorf("口令至少要 %d 个字符", backup.MinPassphrase)
	}
	return []byte(pass), nil
}

func backupCmd(args []string) error {
	fs := flag.NewFlagSet("backup", flag.ExitOnError)
	out := fs.String("o", "", "备份文件的路径（默认写到数据目录的 panel-backups 下）")
	passFile := fs.String("passphrase-file", "", "只含口令的文件")
	noRec := fs.Bool("no-recordings", false, "不备份终端录像")
	fs.Parse(args)
	if fs.NArg() != 0 {
		return errors.New("用法：hostower backup [-o 文件] [--passphrase-file 文件] [--no-recordings]")
	}
	cfg := app.ConfigFromEnv(false)
	if _, err := os.Stat(filepath.Join(cfg.DataDir, "hostower.db")); err != nil {
		return fmt.Errorf("数据目录 %s 里没有数据库：%w", cfg.DataDir, err)
	}
	pass, err := readPassphrase(*passFile, true)
	if err != nil {
		return err
	}
	dir := filepath.Join(cfg.DataDir, "panel-backups")
	target := *out
	if target == "" {
		target = filepath.Join(dir, "hostower-"+time.Now().Format("20060102-150405")+".htbk")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	db, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer db.Close()
	// 先写审计再动手：备份里有主密钥，谁在什么时候做过备份要留痕。写不进去就不做。
	if _, err := audit.Open(db, nil).Append(context.Background(), audit.Entry{Type: "backup.created", Entry: "cli",
		Message: "在命令行备份面板的数据", Detail: map[string]any{"file": filepath.Base(target), "recordings": !*noRec}}); err != nil {
		return fmt.Errorf("写审计失败，没有备份：%w", err)
	}
	// 数据库用 VACUUM INTO 取一份一致的快照：面板在运行也可以，不用停。
	snap := filepath.Join(dir, fmt.Sprintf(".snapshot-%d.db", os.Getpid()))
	os.Remove(snap)
	defer os.Remove(snap)
	if _, err := db.Exec("VACUUM INTO ?", snap); err != nil {
		return fmt.Errorf("取数据库快照失败：%w", err)
	}
	sources := []backup.Source{
		{Name: "hostower.db", Path: snap},
		{Name: "master_key", Path: masterKeyPath(cfg.DataDir)},
		{Name: "audit.jsonl", Path: filepath.Join(cfg.DataDir, "audit.jsonl")},
		{Name: "initial-password", Path: filepath.Join(cfg.DataDir, "initial-password")},
		{Name: "audit-archive", Path: filepath.Join(cfg.DataDir, "audit-archive")},
		{Name: "backups", Path: filepath.Join(cfg.DataDir, "backups")},
	}
	if !*noRec {
		sources = append(sources, backup.Source{Name: "recordings", Path: filepath.Join(cfg.DataDir, "recordings")})
	}
	tmp := target + ".partial"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(f, 1<<20)
	m, err := backup.Create(w, pass, version, store.SchemaVersion(), sources)
	if err == nil {
		err = w.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		os.Remove(tmp)
		return err
	}
	hasKey := false
	var total int64
	for _, x := range m.Files {
		total += x.Size
		hasKey = hasKey || x.Name == "master_key"
	}
	info, _ := os.Stat(target)
	fmt.Printf("已备份到 %s（%d 个文件，原始大小 %.1f MB，备份文件 %.1f MB）\n", target, len(m.Files), float64(total)/1e6, float64(info.Size())/1e6)
	if hasKey {
		fmt.Println("备份里有主密钥：这个文件加上口令就能解开所有主机凭据。把它和口令分开保管；口令丢了就恢复不了。")
	} else {
		fmt.Println("注意：备份里没有主密钥（没找到主密钥文件 " + masterKeyPath(cfg.DataDir) + "）。主密钥是用环境变量 HOSTOWER_MASTER_KEY 直接给的话，恢复时要自己提供同一把，否则凭据解不开。")
	}
	return nil
}

func restoreCmd(args []string) error {
	fs := flag.NewFlagSet("restore", flag.ExitOnError)
	passFile := fs.String("passphrase-file", "", "只含口令的文件")
	force := fs.Bool("force", false, "数据目录里已经有数据时也恢复：原来的数据挪进 pre-restore-<时间> 目录，不删")
	fs.Parse(args)
	if fs.NArg() != 1 {
		return errors.New("用法：hostower restore [--force] [--passphrase-file 文件] <备份文件>")
	}
	cfg := app.ConfigFromEnv(false)
	in, err := os.Open(fs.Arg(0))
	if err != nil {
		return err
	}
	defer in.Close()
	keyPath := masterKeyPath(cfg.DataDir)
	existing := []string{}
	for _, n := range append(append([]string{}, backupFiles...), append(backupDirs, "hostower.db-wal", "hostower.db-shm")...) {
		if n == "master_key" {
			continue
		}
		if _, err := os.Stat(filepath.Join(cfg.DataDir, n)); err == nil {
			existing = append(existing, n)
		}
	}
	keyExists := false
	if _, err := os.Stat(keyPath); err == nil {
		keyExists = true
	}
	if (len(existing) > 0 || keyExists) && !*force {
		return fmt.Errorf("数据目录 %s 里已经有数据。确认面板已经停掉，再加 --force：原来的数据会挪进 pre-restore-<时间> 目录，不会删除", cfg.DataDir)
	}
	pass, err := readPassphrase(*passFile, false)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return err
	}
	// 先完整解到一个临时目录、核对清单，全部通过才动现有的数据。
	stage, err := os.MkdirTemp(cfg.DataDir, ".restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	m, err := backup.Extract(bufio.NewReaderSize(in, 1<<20), pass, stage, backupAllowed)
	if err != nil {
		return err
	}
	if m.Schema > store.SchemaVersion() {
		return fmt.Errorf("备份来自更新的版本（%s，数据结构 %d），这个程序只认识到 %d：请用不低于 %s 的版本恢复", m.Version, m.Schema, store.SchemaVersion(), m.Version)
	}
	if _, err := os.Stat(filepath.Join(stage, "hostower.db")); err != nil {
		return errors.New("备份里没有数据库")
	}
	_, kerr := os.Stat(filepath.Join(stage, "master_key"))
	hasKey := kerr == nil
	stamp := time.Now().Format("20060102-150405")
	if len(existing) > 0 || keyExists {
		old := filepath.Join(cfg.DataDir, "pre-restore-"+stamp)
		if err := os.MkdirAll(old, 0o700); err != nil {
			return err
		}
		for _, n := range existing {
			if err := os.Rename(filepath.Join(cfg.DataDir, n), filepath.Join(old, n)); err != nil {
				return fmt.Errorf("挪开原来的 %s 失败（面板是不是还在运行？）：%w", n, err)
			}
		}
		if keyExists && hasKey {
			if err := moveFile(keyPath, filepath.Join(old, "master_key")); err != nil {
				return fmt.Errorf("挪开原来的主密钥失败：%w", err)
			}
		}
		fmt.Println("原来的数据挪到了", old)
	}
	entries, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	for _, e := range entries {
		dst := filepath.Join(cfg.DataDir, e.Name())
		if e.Name() == "master_key" {
			dst = keyPath
			if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
				return err
			}
		}
		if err := moveFile(filepath.Join(stage, e.Name()), dst); err != nil {
			return fmt.Errorf("放回 %s 失败：%w", e.Name(), err)
		}
	}
	// 打开一次：结构比这个程序旧的话在这里迁移；再把“恢复过”记进审计。
	db, err := store.Open(cfg.DataDir)
	if err != nil {
		return fmt.Errorf("数据已经放回，但打开数据库失败：%w", err)
	}
	defer db.Close()
	if _, err := audit.Open(db, nil).Append(context.Background(), audit.Entry{Type: "backup.restored", Entry: "cli",
		Message: "在命令行从备份恢复面板的数据", Detail: map[string]any{"file": filepath.Base(fs.Arg(0)), "createdAt": m.CreatedAt, "version": m.Version, "schema": m.Schema}}); err != nil {
		return fmt.Errorf("数据已经恢复，但写审计失败：%w", err)
	}
	fmt.Printf("已恢复 %s 的备份（来自 %s，%d 个文件）。现在可以启动面板了。\n", m.CreatedAt, m.Version, len(m.Files))
	if !hasKey && !keyExists && os.Getenv("HOSTOWER_MASTER_KEY") == "" {
		fmt.Println("注意：备份里没有主密钥。启动前要提供做备份时用的那一把，否则凭据解不开。")
	}
	return nil
}

// moveFile 把文件或目录挪到 dst。主密钥文件可能在另一个文件系统上，改名不行时退到复制。
func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	info, err := os.Stat(src)
	if err != nil || info.IsDir() {
		return os.Rename(src, dst)
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, b, 0o600); err != nil {
		return err
	}
	return os.Remove(src)
}

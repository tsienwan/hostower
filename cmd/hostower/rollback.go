package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/tsienwan/hostower/internal/app"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/store"
	"github.com/tsienwan/hostower/internal/update"
)

// recoverUpdate 处理上一次“切换过去却没起来”的更新：数据库换回升级之前的快照，程序换回上一份，并记下是哪个版本。
// 写审计要等数据库打开以后，由 noteFailedUpdate 补上。
func recoverUpdate(dataDir string, log *slog.Logger) {
	f, failed := update.FailedSwitch(dataDir, updateKey)
	if !failed {
		return
	}
	log.Error("上一次更新没能启动，退回原来的版本", "version", f.Version)
	r, err := app.RollbackAfterFailedUpdate(dataDir, time.UnixMilli(f.At))
	switch {
	case err != nil:
		log.Error("没能把数据库换回升级之前的快照；可以运行 hostower rollback 手动处理", "err", err)
	case r != nil:
		f.Restored, f.Kept, f.DB = r.Snapshot, r.Kept, r.Detail()
		log.Warn("数据库已换回升级之前的快照", "snapshot", r.Snapshot, "kept", r.Kept)
	}
	if err := update.RecordFailure(dataDir, f); err != nil {
		log.Error("没能记下这次失败的更新", "err", err)
	}
}

// noteFailedUpdate 把没起来的更新写进审计（每次失败只写一条）。
func noteFailedUpdate(dataDir string, l *audit.Log) {
	f := update.LastFailure(dataDir)
	if f == nil || f.Noted {
		return
	}
	detail := map[string]any{"version": f.Version, "current": version}
	for k, v := range f.DB {
		detail[k] = v
	}
	msg := "更新后没能启动，已退回 " + version
	if f.Version != "" {
		msg = "更新到 " + f.Version + " 后没能启动，已退回 " + version
	}
	if f.Restored != "" {
		msg += "，数据库换回了升级之前的快照"
	}
	if _, err := l.Append(context.Background(), audit.Entry{Type: "system.update.failed", Entry: "system", Message: msg, Detail: detail}); err == nil {
		update.NoteFailure(dataDir, *f)
	}
}

func rollbackCmd(args []string) error {
	fs := flag.NewFlagSet("rollback", flag.ExitOnError)
	fs.Parse(args)
	dataDir := app.ConfigFromEnv(false).DataDir
	snaps, err := store.Snapshots(dataDir)
	if err != nil {
		return err
	}
	switch fs.NArg() {
	case 0:
		if len(snaps) == 0 {
			fmt.Println("还没有快照。新版本要升级数据库结构时，会先自动留一份（保留最近 3 份）。")
			return nil
		}
		fmt.Println("升级数据库之前留的快照，新的在前：")
		for _, s := range snaps {
			v := app.SnapshotVersion(dataDir, s)
			if v == "" {
				v = "版本未知"
			}
			fmt.Printf("  %s  %s  当时的版本 %s  %.1f MB\n", s.File, s.At.Local().Format("2006-01-02 15:04:05"), v, float64(s.Size)/1e6)
		}
		fmt.Println("换回某一份：先停掉面板，再运行 hostower rollback <文件名>")
		return nil
	case 1:
	default:
		return errors.New("用法：hostower rollback [快照文件名]")
	}
	for _, s := range snaps {
		if s.File != filepath.Base(fs.Arg(0)) {
			continue
		}
		v := app.SnapshotVersion(dataDir, s)
		r, err := app.RollbackTo(dataDir, s)
		if err != nil {
			return err
		}
		// 数据目录里更新过的程序也不再用，否则一启动又会切换过去、再升级一次。
		update.Discard(dataDir)
		db, err := store.OpenAsIs(dataDir)
		if err != nil {
			return fmt.Errorf("快照已经换上，但打开数据库失败：%w", err)
		}
		defer db.Close()
		if _, err := audit.Open(db, nil).Append(context.Background(), audit.Entry{Type: "backup.restored", Entry: "cli",
			Message: "在命令行把数据库换回升级之前的快照", Detail: r.Detail()}); err != nil {
			return fmt.Errorf("快照已经换上，但写审计失败：%w", err)
		}
		fmt.Printf("已换回 %s。原来的数据库在 %s，没有删除；%s 之后的改动和 %d 条审计记录只在那一份里。\n",
			s.File, filepath.Join(dataDir, r.Kept), s.At.Local().Format("2006-01-02 15:04:05"), r.Dropped)
		if v != "" {
			fmt.Printf("现在用 %s 启动面板。用更新的版本启动会再次升级数据库。\n", v)
		} else {
			fmt.Println("现在用原来的版本启动面板。用更新的版本启动会再次升级数据库。")
		}
		return nil
	}
	return fmt.Errorf("没有这份快照：%s（不带参数运行 hostower rollback 可以列出来）", fs.Arg(0))
}

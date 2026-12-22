package gateway

import (
	"context"
	"errors"
	"net/http"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 把一份应用备份复制到另一台主机、从那里取回、删掉复制品。
//
// 和迁移一样没有自己的执行通道：检查是内核的只读查询，复制是一个分步请求（同一台主机上放回去是一条普通命令），
// 照常判级、审批、执行、审计。每次提交都重新检查两台主机，不信页面带回来的结果。

type backupCopyBody struct {
	Host string `json:"host"` // 这份备份现在在哪台主机上
	// From 非空表示它是从那台主机复制到 Host 的，这一次是取回（放进 To 上装着的那个应用的备份里）；
	// 空表示它是 Host 上应用自己的备份，这一次是复制出去。
	From     string `json:"from"`
	Instance string `json:"instance"`
	Backup   string `json:"backup"`
	To       string `json:"to"`
	Addr     string `json:"addr"` // To 用来连 Host 的 SSH 地址；空表示用查到的公网地址
	Mode     string `json:"mode"` // check | submit | delete
}

// backupCopyView 是检查结果。Blockers 是不能复制的原因（代码，页面按语言显示）。
type backupCopyView struct {
	Bytes    int64             `json:"bytes"`
	FreeKB   int64             `json:"freeKB"`
	Addr     string            `json:"addr"`
	Local    bool              `json:"local,omitempty"` // 两边是同一台主机，不经过 SSH
	Blockers []string          `json:"blockers"`
	Level    risk.Level        `json:"level,omitempty"`
	Steps    []migrateStepView `json:"steps,omitempty"`
}

func (s *Server) appBackupCopy(w http.ResponseWriter, r *http.Request) {
	var in backupCopyBody
	if !readJSON(w, r, &in) {
		return
	}
	res, err := s.doBackupCopy(r.Context(), actor(sessionOf(r)), in)
	if err != nil {
		if errors.Is(err, kernel.ErrPaused) {
			fail(w, err)
			return
		}
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) doBackupCopy(ctx context.Context, a kernel.Actor, in backupCopyBody) (map[string]any, error) {
	inv := s.Kernel.Inventory()
	host, ok := inv.Host(in.Host)
	if !ok {
		return nil, errors.New("主机 " + in.Host + " 不存在")
	}
	src := apps.BackupRef{From: in.From, Instance: in.Instance, Name: in.Backup}
	if in.Mode == "delete" {
		cmd, err := apps.BackupCopyDeleteCommand(src)
		if err != nil {
			return nil, err
		}
		req, err := s.Kernel.SubmitCommand(ctx, a, kernel.CommandSpec{Hosts: []string{in.Host}, Commands: map[string]string{in.Host: cmd},
			Intent: "删除 " + in.Host + " 上从 " + in.From + " 复制来的备份 " + in.Instance + " " + in.Backup, Snippet: "app-backup-delete:" + in.Instance})
		if err != nil {
			return nil, err
		}
		return map[string]any{"request": req}, nil
	}
	if in.Mode != "check" && in.Mode != "submit" {
		return nil, errors.New("未知的操作")
	}

	if _, ok := inv.Host(in.To); !ok {
		return nil, errors.New("主机 " + in.To + " 不存在")
	}
	if in.From == "" && in.Host == in.To {
		return nil, errors.New("目标主机和这份备份所在的主机不能是同一台")
	}
	cmd, err := apps.BackupCopySourceCommand(src)
	if err != nil {
		return nil, err
	}
	out, _, err := s.Kernel.Query(ctx, a, in.Host, cmd)
	if err != nil {
		return nil, errors.New(in.Host + "：" + err.Error())
	}
	info, err := apps.ParseBackupCopySource(out)
	if err != nil {
		return nil, err
	}
	dst := apps.BackupRef{Instance: in.Instance, Name: in.Backup}
	intent := "把 " + in.Host + " 上应用 " + in.Instance + " 的备份 " + in.Backup + " 复制到 " + in.To
	if in.From == "" {
		dst.From = in.Host
	} else {
		// 取回：只能放进装着同一个应用、实例名也一样的主机，之后才能照常恢复。
		inst, _, err := s.composeInstance(ctx, a, in.To, in.Instance)
		if err != nil {
			return nil, err
		}
		if inst.App != info.Record.App {
			return nil, errors.New("这份备份是另一个应用的：" + info.Record.App)
		}
		intent = "把应用 " + in.Instance + " 的备份 " + in.Backup + " 从 " + in.Host + " 取回到 " + in.To
	}

	view := &backupCopyView{Bytes: info.Bytes, Local: in.Host == in.To, Blockers: []string{}}
	t := &apps.BackupTransfer{Src: src, Dst: dst, To: in.To, Bytes: info.Bytes, SrcUser: info.User, SrcHostKey: info.HostKey}
	if !view.Local {
		if t.SrcAddr, t.SrcPort, view.Addr, err = sshAddrOf(host, info.IP, in.Addr); err != nil {
			return nil, err
		}
	}
	tcmd, err := apps.BackupCopyTargetCommand(dst, t.SrcAddr, t.SrcPort)
	if err != nil {
		return nil, err
	}
	tout, _, err := s.Kernel.Query(ctx, a, in.To, tcmd)
	if err != nil {
		return nil, errors.New(in.To + "：" + err.Error())
	}
	tg, exists, err := apps.ParseBackupCopyTarget(dst, tout, info.HostKey)
	if err != nil {
		return nil, err
	}
	t.TargetIP, view.FreeKB = tg.From, tg.FreeKB
	block := func(cond bool, code string) {
		if cond {
			view.Blockers = append(view.Blockers, code)
		}
	}
	block(exists, "exists")
	block(tg.FreeKB > 0 && tg.FreeKB < info.Bytes/1024+102400, "disk")
	if !view.Local {
		block(!tg.SSH, "no-ssh")
		block(info.HostKey == "" || info.User == "", "no-hostkey")
		block(t.SrcAddr == "", "no-addr")
		if t.SrcAddr != "" && info.HostKey != "" {
			block(tg.Reach == "unreachable", "unreachable")
			block(tg.Reach == "mismatch", "mismatch")
		}
	}
	if len(view.Blockers) > 0 {
		if in.Mode == "submit" {
			return nil, errors.New("现在不能复制：检查没有通过，请重新检查")
		}
		return map[string]any{"check": view}, nil
	}

	snip := "app-backup-copy:" + in.Instance
	if view.Local {
		cmd, err := t.Local()
		if err != nil {
			return nil, err
		}
		view.Level, _ = s.Kernel.Assess(host, cmd, risk.L0)
		view.Steps = []migrateStepView{{Title: "把备份放进应用的备份里，核对大小和 SHA-256", Host: in.To, Command: cmd, Level: view.Level}}
		if in.Mode == "check" {
			return map[string]any{"check": view}, nil
		}
		req, err := s.Kernel.SubmitCommand(ctx, a, kernel.CommandSpec{Hosts: []string{in.To}, Commands: map[string]string{in.To: cmd}, Intent: intent, Snippet: snip, Timeout: apps.BackupTimeout})
		if err != nil {
			return nil, err
		}
		return map[string]any{"request": req}, nil
	}
	steps, err := t.Steps()
	if err != nil {
		return nil, err
	}
	spec := kernel.PlanSpec{Intent: intent, Snippet: snip}
	spec.Steps, view.Steps, view.Level = s.planSteps(steps, map[string]string{"src": in.Host, "dst": in.To}, nil)
	if in.Mode == "check" {
		return map[string]any{"check": view}, nil
	}
	req, err := s.Kernel.SubmitPlan(ctx, a, spec)
	if err != nil {
		return nil, err
	}
	return map[string]any{"request": req}, nil
}

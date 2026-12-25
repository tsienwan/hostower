package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 应用备份：把一个容器应用的数据打包留在它所在的主机上，需要时恢复。
//
// 和应用市场的其他操作一样没有自己的执行通道：查看是内核的只读查询（Query），马上备份和删除是普通的命令请求（SubmitCommand），
// 恢复是分步请求（SubmitPlan）。定时备份就是一个普通的定时任务：页面把这里渲染好的命令交给定时任务的接口保存，
// 所有者当场验证身份才批准；这里只负责渲染和认出哪个定时任务是这个应用的备份。

type appBackupBody struct {
	Host     string `json:"host"`
	Instance string `json:"instance"`
	// Mode：check 查看 | command 只渲染备份命令（存成定时任务用）| run 马上备份 | delete 删除一份 | prune 只留最近 Keep 份 |
	// preview 预览恢复的步骤 | restore 提交恢复。
	Mode string `json:"mode"`
	// 备份的内容。
	Items []string `json:"items"`
	Keep  int      `json:"keep"`
	Pause bool     `json:"pause"`
	// Backup 是要删除或恢复的那一份；WithVersion 表示连当时的版本和设置一起换回去。
	Backup      string `json:"backup"`
	WithVersion bool   `json:"withVersion"`
}

// backupSchedule 是这个应用的定时备份：定时任务本身，加上从命令里认出来的备份内容。
type backupSchedule struct {
	kernel.ScheduleView
	Spec apps.BackupSpec `json:"spec"`
}

type appBackupView struct {
	App     string             `json:"app"`
	Version string             `json:"version"`
	Items   []apps.MigrateItem `json:"items"`
	// HostMounts、Shared、Anon、Skipped 是不会备份的东西：挂进容器的主机路径、别的应用的数据卷、匿名数据卷的个数、名字不规范的条目。
	HostMounts []string         `json:"hostMounts"`
	Shared     []string         `json:"shared"`
	Anon       int              `json:"anon"`
	Skipped    []string         `json:"skipped"`
	Backups    []apps.AppBackup `json:"backups"`
	FreeKB     int64            `json:"freeKB"`
	Schedule   *backupSchedule  `json:"schedule,omitempty"`
}

// backupScheduleOf 找出一个应用的定时备份（见 backupwatch.go）。
func (s *Server) backupScheduleOf(host, instance string) *backupSchedule {
	return s.backupSchedules()[host+"/"+instance]
}

func (s *Server) appBackup(w http.ResponseWriter, r *http.Request) {
	var in appBackupBody
	if !readJSON(w, r, &in) {
		return
	}
	res, err := s.doAppBackup(r.Context(), actor(sessionOf(r)), in)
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

// backupState 用一次只读查询看这个应用现在有哪些数据、主机上有哪些备份。
func (s *Server) backupState(ctx context.Context, a kernel.Actor, host, instance string, containers []string) (*apps.BackupState, error) {
	check, err := apps.BackupCheckCommand(instance, containers)
	if err != nil {
		return nil, err
	}
	out, _, err := s.Kernel.Query(ctx, a, host, check)
	if err != nil {
		return nil, errors.New(host + "：" + err.Error())
	}
	return apps.ParseBackupCheck(instance, out)
}

func (s *Server) doAppBackup(ctx context.Context, a kernel.Actor, in appBackupBody) (map[string]any, error) {
	h, ok := s.Kernel.Inventory().Host(in.Host)
	if !ok {
		return nil, errors.New("主机 " + in.Host + " 不存在")
	}
	if !apps.InstanceRe.MatchString(in.Instance) {
		return nil, errors.New("实例名不合法")
	}
	inst, names, err := s.composeInstance(ctx, a, in.Host, in.Instance)
	if err != nil {
		return nil, err
	}
	if inst.App == apps.SearchAdapter && in.Mode != "delete" {
		return nil, errors.New("独立搜索适配器不保存业务数据，请重新安装并授权")
	}
	title := inst.App
	if app, ok := s.apps.Get(inst.App); ok {
		title = app.Title
	}
	ref := inst.App + "@" + inst.Version
	submit := func(cmd, intent, snippet string, timeout time.Duration) (map[string]any, error) {
		req, err := s.Kernel.SubmitCommand(ctx, a, kernel.CommandSpec{Hosts: []string{in.Host}, Commands: map[string]string{in.Host: cmd},
			Intent: intent, Snippet: snippet, Timeout: timeout})
		if err != nil {
			return nil, err
		}
		return map[string]any{"request": req}, nil
	}

	if in.Mode == "delete" {
		cmd, err := apps.BackupDeleteCommand(in.Instance, in.Backup)
		if err != nil {
			return nil, err
		}
		return submit(cmd, "删除 "+in.Host+" 上应用 "+title+" 的备份 "+in.Backup, "app-backup-delete:"+ref, 0)
	}

	// 其余的都先看一遍主机上现在的情况，不信页面带回来的结果。
	st, err := s.backupState(ctx, a, in.Host, in.Instance, names)
	if err != nil {
		return nil, err
	}

	switch in.Mode {
	case "check":
		view := appBackupView{App: inst.App, Version: inst.Version, Items: st.Data.Items, HostMounts: st.Data.HostMounts, Skipped: append([]string{}, st.Data.Skipped...),
			Shared: []string{}, Backups: st.Backups, FreeKB: st.FreeKB, Schedule: s.backupScheduleOf(in.Host, in.Instance)}
		for _, m := range st.Data.Mounts {
			if m.Class == "anon" {
				view.Anon++
			} else if m.Class == "shared" && !slices.Contains(view.Shared, m.Source) {
				view.Shared = append(view.Shared, m.Source)
			}
		}
		return map[string]any{"check": view}, nil

	case "command", "run":
		avail := map[string]bool{}
		for _, it := range st.Data.Items {
			avail[it.Kind+":"+it.Name] = true
		}
		for _, k := range in.Items {
			if !avail[k] {
				return nil, errors.New("主机上没有这一项数据：" + k)
			}
		}
		cmd, err := apps.BackupSpec{Instance: in.Instance, Items: in.Items, Volumes: st.Volumes, Keep: in.Keep, Pause: in.Pause}.Command()
		if err != nil {
			return nil, err
		}
		if in.Mode == "command" {
			lvl, _ := s.Kernel.Assess(h, cmd, risk.L0)
			return map[string]any{"command": cmd, "level": lvl, "timeoutSec": int(apps.BackupTimeout / time.Second)}, nil
		}
		return submit(cmd, "备份 "+in.Host+" 上应用 "+title+" 的数据", "app-backup:"+ref, apps.BackupTimeout)

	case "prune":
		if in.Keep < apps.BackupKeepMin || in.Keep > apps.BackupKeepMax {
			return nil, errors.New("保留的份数要在 1 到 60 之间")
		}
		extra := st.Extra(in.Keep)
		if len(extra) == 0 {
			return nil, errors.New("没有多出来的备份")
		}
		cmd, err := apps.BackupDeleteCommand(in.Instance, extra...)
		if err != nil {
			return nil, err
		}
		return submit(cmd, fmt.Sprintf("删除 %s 上应用 %s 更早的 %d 份备份，只留最近 %d 份", in.Host, title, len(extra), in.Keep), "app-backup-delete:"+ref, 0)

	case "preview", "restore":
		var from *apps.AppBackup
		for i := range st.Backups {
			if st.Backups[i].Name == in.Backup {
				from = &st.Backups[i]
			}
		}
		if from == nil {
			return nil, errors.New("主机上没有这份备份：" + in.Backup)
		}
		if len(from.Items) == 0 {
			return nil, errors.New("这份备份旁边的说明文件读不出来，没法自动恢复")
		}
		plan := &apps.AppRestore{Rec: inst.Record, Backup: *from, At: time.Now()}
		if in.WithVersion {
			cmd, err := apps.BackupComposeCommand(in.Instance, in.Backup)
			if err != nil {
				return nil, err
			}
			old, _, err := s.Kernel.Query(ctx, a, in.Host, cmd)
			if err != nil {
				return nil, errors.New(in.Host + "：" + err.Error())
			}
			plan.Compose, plan.OldCompose = st.Data.Compose, old
		}
		steps, err := plan.Steps()
		if err != nil {
			return nil, err
		}
		spec := kernel.PlanSpec{Intent: "把 " + in.Host + " 上应用 " + title + " 的数据恢复到备份 " + in.Backup, Snippet: "app-restore:" + ref}
		var view []migrateStepView
		var level risk.Level
		spec.Steps, view, level = s.planSteps(steps, map[string]string{"": in.Host}, nil) // 恢复的步骤都在同一台主机上，不写 On
		if in.Mode == "preview" {
			return map[string]any{"steps": view, "level": level}, nil
		}
		req, err := s.Kernel.SubmitPlan(ctx, a, spec)
		if err != nil {
			return nil, err
		}
		return map[string]any{"request": req}, nil
	}
	return nil, errors.New("未知的操作")
}

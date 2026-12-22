package gateway

import (
	"context"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/cron"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/notify"
)

// 应用的定时备份有没有按时做成：“已安装”列表上标出来，后台每小时看一遍，有问题就通知一次。
//
// 只看设过定时备份、而且开着的应用；每台主机一条只读命令（apps.BackupsCommand，L0）看完它上面的所有应用。
// 判断以主机上真有的备份为准：上一次触发之后有了新备份就算正常，不管它是定时做的还是手动做的。
// 没有启用的通知渠道订阅“应用没有按时备份”时，后台检查不做。

const (
	backupWatchFirst = 6 * time.Minute
	backupWatchEvery = time.Hour
	// backupSlack 是面板和主机的时钟可能差出来的时间。
	backupSlack = 5 * time.Minute
)

// backupWatchActor 是后台检查的发起人。它只做只读查询。
var backupWatchActor = kernel.Actor{ID: "system:backup-watch", Name: "应用备份检查", Kind: kernel.System, Entry: "schedule"}

// RunBackupWatch 是定时备份检查的后台循环。
func (s *Server) RunBackupWatch(ctx context.Context) {
	t := time.NewTimer(backupWatchFirst)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if s.Notify != nil && s.Notify.Subscribed("backup.stale") {
			s.backupWatchOnce(ctx, time.Now())
		}
		t.Reset(backupWatchEvery)
	}
}

func (s *Server) backupWatchOnce(ctx context.Context, now time.Time) {
	byHost := map[string][]*backupSchedule{}
	for _, sc := range s.backupSchedules() {
		if !sc.Enabled {
			s.Notify.BackupFine(sc.ID)
			continue
		}
		byHost[sc.Hosts[0]] = append(byHost[sc.Hosts[0]], sc)
	}
	for host, list := range byHost {
		if ctx.Err() != nil {
			return
		}
		qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		out, _, err := s.Kernel.Query(qctx, backupWatchActor, host, apps.ListCommand+"; "+apps.BackupsCommand)
		cancel()
		if err != nil {
			continue // 离线、暂停执行：主机离线另有通知，这里不猜
		}
		briefs, _, ok := apps.ParseBackups(out)
		if !ok {
			continue
		}
		installed := map[string]apps.Installed{}
		for _, x := range apps.ParseList(out) {
			installed[x.Instance] = x
		}
		for _, sc := range list {
			x, ok := installed[sc.Spec.Instance]
			if !ok || x.MovedTo != "" {
				s.Notify.BackupFine(sc.ID) // 应用卸载了、迁走了：没有要备份的
				continue
			}
			newest := briefs[sc.Spec.Instance].Newest
			problem, reason := s.backupProblem(sc, newest, now)
			if problem == "" {
				s.Notify.BackupFine(sc.ID)
				continue
			}
			p := notify.BackupProblem{ID: sc.ID, Host: host, Instance: sc.Spec.Instance, Title: x.App, Problem: problem, Reason: reason,
				Link: "/apps?tab=installed&host=" + host}
			if a, ok := s.apps.Get(x.App); ok {
				p.Title = a.Title
			}
			if !newest.IsZero() {
				loc, err := time.LoadLocation(sc.TZ)
				if err != nil {
					loc = time.UTC
				}
				p.Last = newest.In(loc).Format("2006-01-02 15:04") + " " + sc.TZ
			}
			if problem == notify.BackupFailed && sc.LastRequest != "" {
				p.Link = "/requests/" + sc.LastRequest
			}
			s.Notify.BackupStale(p)
		}
	}
}

// backupSchedules 是全部应用的定时备份：“主机/实例” → 只在这台主机上、命令正是这个实例的备份命令的那个定时任务。
func (s *Server) backupSchedules() map[string]*backupSchedule {
	out := map[string]*backupSchedule{}
	for _, v := range s.Kernel.Schedules() {
		if len(v.Hosts) != 1 {
			continue
		}
		if spec, ok := apps.ParseBackupCommand(v.Command); ok && out[v.Hosts[0]+"/"+spec.Instance] == nil {
			out[v.Hosts[0]+"/"+spec.Instance] = &backupSchedule{ScheduleView: v, Spec: spec}
		}
	}
	return out
}

// backupProblem 看一个开着的定时备份有没有按时做成；newest 是主机上最近一份备份的时间（没有时是零值）。
func (s *Server) backupProblem(sc *backupSchedule, newest, now time.Time) (problem, reason string) {
	running := false
	if sc.LastRun != nil && newest.Before(sc.LastRun.Add(-backupSlack)) {
		if sc.LastNote != "" {
			return notify.BackupSkipped, sc.LastNote
		}
		if r, err := s.Kernel.Get(sc.LastRequest); err == nil {
			switch r.State {
			case kernel.StateRunning:
				running = true
			case kernel.StatePending, kernel.StateDone:
			default:
				return notify.BackupFailed, failureReason(r)
			}
		}
	}
	// 超过两个周期没有新备份：从最近一份（还没有过备份时从设好那一刻）往后数两次触发的时间。
	base := newest
	if base.IsZero() {
		base = sc.UpdatedAt
	}
	sp, err := cron.Parse(sc.Cron)
	loc, lerr := time.LoadLocation(sc.TZ)
	if err != nil || lerr != nil || running {
		return "", ""
	}
	second := sp.Next(sp.Next(base.Add(backupSlack).In(loc)))
	if !second.IsZero() && now.After(second.Add(backupSlack)) {
		return notify.BackupLate, ""
	}
	return "", ""
}

// failureReason 从一个没成功的请求里挑出一行原因：执行的错误、命令自己说的那一行（“hostower: …”），没有就取输出的最后一行。
func failureReason(r *kernel.Request) string {
	switch r.State {
	case kernel.StateDenied:
		return strings.TrimSpace("被拒绝 " + r.DenyReason)
	case kernel.StateExpired:
		return "没有人批准，已过期"
	case kernel.StateCancelled:
		return "被取消"
	}
	for _, t := range r.Targets {
		if t.State != "failed" && t.State != "error" {
			continue
		}
		if t.Error != "" {
			line, _, _ := strings.Cut(t.Error, "\n")
			return line
		}
		lines := strings.Split(strings.TrimSpace(t.Output), "\n")
		for _, l := range lines {
			if l, ok := strings.CutPrefix(strings.TrimSpace(l), "hostower: "); ok {
				return kernel.Redact(l)
			}
		}
		if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
			return kernel.Redact(last)
		}
	}
	return ""
}

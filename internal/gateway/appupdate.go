package gateway

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
)

// 更新应用前先备份数据：每台主机一个分步请求，按实例依次“先备份、再更新”。
// 分步请求一步失败就停，所以备份没成功就不会更新；更新出了问题，用这份备份连版本带数据一起换回（见 appbackup.go 的恢复）。
//
// 这次的备份本身只新增、不删旧的。选了“只留最近几份”时，更新成功后再多一步删掉更早的：提交时就写明是哪几份，
// 有要删的那台主机上的请求因此是 L2。设过定时备份的应用不走这一步，下一次定时备份会按它自己的保留份数一起清理。
// 自动发起的更新也能先备份（见 autoBackupFirst）：它是一条普通命令，“应用更新自动执行”只认普通命令（见 kernel/appauto.go）；
// 只新增、从不删旧的，因为删备份是 L2，那样每次都得等人批准。旧的由应用自己的定时备份按保留份数清理。

// updateWithBackup 把一次更新改成先备份再更新。没有数据的实例照常更新；一台主机上全都没有数据时，它还是普通的更新请求。
func (s *Server) updateWithBackup(w http.ResponseWriter, r *http.Request, p *actionPlan, keep int, preview bool, st kernel.Strategy) {
	a := actor(sessionOf(r))
	specs, rest, err := s.backupFirst(r.Context(), a, p, keep)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if preview {
		plan := rest
		for _, spec := range specs {
			for _, step := range spec.Steps {
				plan = append(plan, plannedTarget{host: step.Host, command: step.Command})
			}
		}
		s.submitPlan(w, r, plan, true, st, p.intent, "")
		return
	}
	reqs := []*kernel.Request{}
	for _, spec := range specs {
		var req *kernel.Request
		if req, err = s.Kernel.SubmitPlan(r.Context(), a, spec); err != nil {
			break
		}
		reqs = append(reqs, req)
	}
	if err == nil && len(rest) > 0 {
		var more []*kernel.Request
		items := slices.DeleteFunc(slices.Clone(p.items), func(it actionItem) bool {
			return !slices.ContainsFunc(rest, func(pt plannedTarget) bool { return pt.host == it.host })
		})
		more, err = s.submitPlanned(r.Context(), a, rest, st, func(n int) string { return actionIntent(appActionNames[actUpdate], items, n, "") }, "")
		reqs = append(reqs, more...)
	}
	switch {
	case err != nil && len(reqs) == 0:
		fail(w, err)
	case err != nil:
		// 前面的请求已经提交了：把它们和这次的错误一起告诉页面。
		writeJSON(w, 200, map[string]any{"requests": reqs, "error": err.Error()})
	default:
		writeJSON(w, 200, map[string]any{"requests": reqs})
	}
}

// backupFirst 查出每个实例有哪些数据，把有数据的主机渲染成分步请求；其余主机的命令原样放在 rest 里。
func (s *Server) backupFirst(ctx context.Context, a kernel.Actor, p *actionPlan, keep int) (specs []kernel.PlanSpec, rest []plannedTarget, err error) {
	if keep < 0 || keep > apps.BackupKeepMax {
		return nil, nil, errors.New("保留的份数要在 1 到 60 之间")
	}
	backups, prunes := make([]string, len(p.items)), make([]string, len(p.items))
	errs := make([]error, len(p.items))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, it := range p.items {
		if it.rec.Type != apps.TypeCompose {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			backups[i], prunes[i], errs[i] = s.backupBeforeUpdate(ctx, a, it, keep)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			return nil, nil, errors.New(p.items[i].instance + "：" + err.Error())
		}
	}
	verb := appActionNames[actUpdate]
	for _, pt := range p.plan {
		var items []actionItem
		var steps []kernel.PlanStep
		note := "，先备份数据"
		flush := func() {
			specs = append(specs, kernel.PlanSpec{Steps: steps, Intent: actionIntent(verb, items, 1, note)})
			steps, items, note = nil, nil, "，先备份数据"
		}
		saved := false
		for i, it := range p.items {
			saved = saved || it.host == pt.host && backups[i] != ""
		}
		if !saved {
			rest = append(rest, pt)
			continue
		}
		for i, it := range p.items {
			if it.host != pt.host {
				continue
			}
			if len(steps)+3 > kernel.MaxPlanSteps {
				flush()
			}
			if backups[i] != "" {
				steps = append(steps, kernel.PlanStep{Title: "备份 " + it.instance + " 的数据", Host: it.host, Command: backups[i], Timeout: apps.BackupTimeout})
			}
			steps = append(steps, kernel.PlanStep{Title: "更新 " + it.instance, Host: it.host, Command: it.command})
			if prunes[i] != "" {
				steps = append(steps, kernel.PlanStep{Title: "删除 " + it.instance + " 更早的备份", Host: it.host, Command: prunes[i]})
				note = "，先备份数据，成功后删除更早的备份"
			}
			items = append(items, it)
		}
		flush()
	}
	return specs, rest, nil
}

// autoBackupFirst 给自动发起的更新加上备份：同一条命令里每个实例先备份、再更新，备份没成功后面的都不做。
// 备份在子 shell 里跑：它自己的 cd、trap 和 exit 不影响后面的更新。返回有没有实例真的要备份。
func (s *Server) autoBackupFirst(ctx context.Context, a kernel.Actor, p *actionPlan) (bool, error) {
	cmds, saved := map[string][]string{}, map[string]bool{}
	for _, it := range p.items {
		if it.rec.Type == apps.TypeCompose {
			backup, _, err := s.backupBeforeUpdate(ctx, a, it, 0)
			if err != nil {
				return false, errors.New(it.instance + "：" + err.Error())
			}
			if backup != "" {
				cmds[it.host] = append(cmds[it.host], "(\n"+backup+"\n)")
				saved[it.host] = true
			}
		}
		cmds[it.host] = append(cmds[it.host], it.command)
	}
	for i, pt := range p.plan {
		if saved[pt.host] {
			p.plan[i].command, p.plan[i].timeout = inOrder(cmds[pt.host]), apps.BackupTimeout
		}
	}
	return len(saved) > 0, nil
}

// backupBeforeUpdate 渲染一个实例更新前的备份命令，和更新后删掉更早的备份的命令（keep 份以内的留着，算上这次新做的）；
// 没有数据时两样都是空的。
// 设过定时备份的沿用它选的数据（特意不备份的大目录不会因为更新而备份），之后新出现的数据卷也算上；没设过的全部备份。
func (s *Server) backupBeforeUpdate(ctx context.Context, a kernel.Actor, it actionItem, keep int) (backup, prune string, err error) {
	if it.rec.App == apps.SearchAdapter {
		// 适配器唯一的绑定目录是只读授权表，不能作为可恢复的业务数据备份。
		return "", "", nil
	}
	st, err := s.backupState(ctx, a, it.host, it.instance, it.containers)
	if err != nil {
		return "", "", err
	}
	sched := s.backupScheduleOf(it.host, it.instance)
	var items []string
	for _, d := range st.Data.Items {
		k := d.Kind + ":" + d.Name
		if sched == nil || slices.Contains(sched.Spec.Items, k) || d.Kind == "volume" && !slices.Contains(sched.Spec.Volumes, d.Name) {
			items = append(items, k)
		}
	}
	if len(items) == 0 {
		return "", "", nil
	}
	if keep > 0 && (sched == nil || !sched.Enabled) {
		if extra := st.Extra(keep - 1); len(extra) > 0 {
			if prune, err = apps.BackupDeleteCommand(it.instance, extra...); err != nil {
				return "", "", err
			}
		}
	}
	backup, err = apps.BackupSpec{Instance: it.instance, Items: items, Volumes: st.Volumes, KeepAll: true, Pause: true}.Command()
	return backup, prune, err
}

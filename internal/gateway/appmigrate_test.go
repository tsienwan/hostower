package gateway

import (
	"context"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// installPlain 装一个没有密钥的容器应用。
func installPlain(t *testing.T, s *Server, host, name string) {
	t.Helper()
	a, ok := s.apps.Get(name)
	if !ok {
		t.Fatal("目录里没有 " + name)
	}
	vals, _ := a.Values(nil)
	in, err := a.PlanInstall(name, vals, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	runApproved(t, s, host, in.Command)
}

func installedOf(t *testing.T, s *Server, host, inst string) *installedView {
	t.Helper()
	for _, ha := range s.installedRecords(context.Background(), testOwner, []string{host}) {
		for i := range ha.Installed {
			if ha.Installed[i].Instance == inst {
				return &ha.Installed[i]
			}
		}
	}
	return nil
}

// 在模拟主机上把一个应用从 web-1 迁到 web-2：检查 → 预览 → 提交 → 批准 → 两边的状态。
func TestAppMigrate(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	inst := "uptime-kuma"
	installPlain(t, s, "web-1", inst)
	if installedOf(t, s, "web-1", inst) == nil {
		t.Fatal("web-1 上应已装好")
	}
	body := appMigrateBody{From: "web-1", Instance: inst, To: "web-2", Mode: "check"}
	view, spec, err := s.planMigrate(ctx, testOwner, body)
	if err != nil {
		t.Fatal(err)
	}
	if spec != nil || len(view.Blockers) != 0 {
		t.Fatalf("检查不应生成步骤，也不应有拦截：%v", view.Blockers)
	}
	if view.Target.Reach != "ok" || view.Addr == "" || len(view.Source.Items) != 2 || len(view.Source.Mounts) == 0 {
		t.Fatalf("检查结果：reach=%s addr=%s items=%+v", view.Target.Reach, view.Addr, view.Source.Items)
	}
	// 同一台主机、不存在的数据项、已经装了同名应用的目标：都拒绝或拦截。
	if _, _, err := s.planMigrate(ctx, testOwner, appMigrateBody{From: "web-1", Instance: inst, To: "web-1", Mode: "check"}); err == nil {
		t.Error("同一台主机应被拒绝")
	}
	if _, _, err := s.planMigrate(ctx, testOwner, appMigrateBody{From: "web-1", Instance: inst, To: "web-2", Mode: "preview", Items: []string{"volume:nope"}}); err == nil {
		t.Error("不存在的数据项应被拒绝")
	}

	// 只选数据卷，不选应用目录里的 config。
	body.Mode, body.Items = "preview", []string{"volume:" + inst + "_data"}
	view, spec, err = s.planMigrate(ctx, testOwner, body)
	if err != nil {
		t.Fatal(err)
	}
	if view.Level != risk.L2 || len(view.Steps) != 9 || spec == nil {
		t.Fatalf("预览应是 9 步、L2：%s %d", view.Level, len(view.Steps))
	}
	found := false
	for _, w := range view.Warnings {
		found = found || w == "partial"
	}
	if !found {
		t.Errorf("没全选时应提醒：%v", view.Warnings)
	}
	all := ""
	for _, st := range view.Steps {
		all += st.Command
	}
	if !strings.Contains(all, inst+"_data:/m/vol/") || strings.Contains(all, "/m/dir/config") {
		t.Error("只应搬选中的数据卷")
	}

	req, err := s.Kernel.SubmitPlan(ctx, testOwner, *spec)
	if err != nil {
		t.Fatal(err)
	}
	if req.State != kernel.StatePending || req.Level != risk.L2 || req.Confirm != "2" {
		t.Fatalf("迁移应是等批准的 L2，确认内容是 2：%s %s %s", req.State, req.Level, req.Confirm)
	}
	if _, err := s.Kernel.Approve(ctx, req.ID, testOwner, kernel.Proof{Digest: req.Digest, Reauthed: true, Typed: "2"}); err != nil {
		t.Fatal(err)
	}
	done := waitState(t, s, req.ID, kernel.StateDone)
	for _, tg := range done.Targets {
		if tg.State != "ok" || tg.UndoState != "" {
			t.Fatalf("第 %d 步：%s %s %s", tg.Step, tg.State, tg.UndoState, tg.Output)
		}
	}
	// 新主机上在运行；旧主机上停着、标了迁到哪里，不能再启动。
	nw, old := installedOf(t, s, "web-2", inst), installedOf(t, s, "web-1", inst)
	if nw == nil || nw.MovedTo != "" || len(nw.Containers) == 0 || nw.Containers[0].State != "running" {
		t.Fatalf("新主机上应在运行：%+v", nw)
	}
	if old == nil || old.MovedTo != "web-2" || old.Containers[0].State != "exited" {
		t.Fatalf("旧主机上应停着并标记已迁出：%+v", old)
	}
	if _, err := s.planAppAction(ctx, testOwner, appActionBody{Action: apps.ActStart, Targets: []appTarget{{Host: "web-1", Instance: inst}}}); err == nil {
		t.Error("迁出的实例不应能再启动")
	}
	if _, err := s.planAppAction(ctx, testOwner, appActionBody{Action: apps.ActPurge, Targets: []appTarget{{Host: "web-1", Instance: inst}}}); err != nil {
		t.Errorf("迁出的实例应能清理：%v", err)
	}
	if _, _, err := s.planMigrate(ctx, testOwner, body); err == nil {
		t.Error("已经迁出的实例不应能再迁一次")
	}
	// 往回迁：web-1 上还留着同名的应用目录，要拦住。
	back, _, err := s.planMigrate(ctx, testOwner, appMigrateBody{From: "web-2", Instance: inst, To: "web-1", Mode: "check"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(back.Blockers, ",") != "exists" {
		t.Errorf("目标上已有同名应用时应拦截：%v", back.Blockers)
	}
}

// 中途失败：新主机上建出来的东西清掉，旧应用重新启动，记录不变。
func TestAppMigrateRollback(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	inst := "uptime-kuma"
	installPlain(t, s, "web-1", inst)
	_, spec, err := s.planMigrate(ctx, testOwner, appMigrateBody{From: "web-1", Instance: inst, To: "web-2", Mode: "preview", Items: []string{"volume:" + inst + "_data"}})
	if err != nil {
		t.Fatal(err)
	}
	// 让“搬数据”那一步失败。
	spec.Steps[5].Command = "false"
	req, err := s.Kernel.SubmitPlan(ctx, testOwner, *spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Kernel.Approve(ctx, req.ID, testOwner, kernel.Proof{Digest: req.Digest, Reauthed: true, Typed: req.Confirm}); err != nil {
		t.Fatal(err)
	}
	got := waitState(t, s, req.ID, kernel.StateFailed)
	if got.Targets[6].State != "skipped" || got.Targets[4].UndoState != "ok" || got.Targets[0].UndoState != "ok" {
		t.Fatalf("应回滚：%+v", got.Targets)
	}
	if installedOf(t, s, "web-2", inst) != nil {
		t.Error("新主机上不应留下东西")
	}
	old := installedOf(t, s, "web-1", inst)
	if old == nil || old.MovedTo != "" || old.Containers[0].State != "running" {
		t.Fatalf("旧应用应重新运行、记录不变：%+v", old)
	}
}

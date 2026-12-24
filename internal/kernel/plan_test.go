package kernel_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/store"
)

func step(host, command, undo string) kernel.PlanStep {
	return kernel.PlanStep{Title: command, Host: host, Command: command, Undo: undo}
}

func states(r *kernel.Request) string {
	var s []string
	for _, t := range r.Targets {
		st := t.State
		if t.UndoState != "" {
			st += "/" + t.UndoState
		}
		s = append(s, st)
	}
	return strings.Join(s, " ")
}

// auditTypes 返回一个请求在审计里留下的记录类型和主机，按写入顺序。
func auditTypes(t *testing.T, k *kernel.Kernel, id string) []string {
	t.Helper()
	recs, err := k.Audit().List(context.Background(), 0, 200)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for i := len(recs) - 1; i >= 0; i-- {
		body := string(recs[i].Body)
		if !strings.Contains(body, id) {
			continue
		}
		for _, typ := range []string{"exec.host", "exec.undo", "exec.finished"} {
			if strings.Contains(body, `"type":"`+typ+`"`) {
				host := ""
				for _, h := range []string{"web-1", "web-2", "db-1"} {
					if strings.Contains(body, `"host":"`+h+`"`) {
						host = " " + h
					}
				}
				out = append(out, typ+host)
			}
		}
	}
	return out
}

// 全部成功：按顺序执行，同一台主机可以出现多次，不执行回滚。
func TestPlanRunsInOrder(t *testing.T) {
	k, verify := setup(t)
	r, err := k.SubmitPlan(context.Background(), ai, kernel.PlanSpec{Intent: "按顺序", Steps: []kernel.PlanStep{
		step("web-1", "echo one", "echo undo-one"), step("web-2", "echo two", ""), step("web-1", "echo three", "echo undo-three"),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Kind != "plan" || r.Level != risk.L0 {
		t.Fatalf("应是 L0 的分步请求：%s %s", r.Kind, r.Level)
	}
	r = wait(t, k, r.ID)
	if r.State != kernel.StateDone || states(r) != "ok ok ok" {
		t.Fatalf("应全部成功：%s %s", r.State, states(r))
	}
	for i, tg := range r.Targets {
		if tg.Step != i+1 || tg.UndoOutput != "" {
			t.Fatalf("第 %d 步：%+v", i+1, tg)
		}
	}
	if !(r.Targets[0].EndedAt.Before(*r.Targets[1].StartedAt) || r.Targets[0].EndedAt.Equal(*r.Targets[1].StartedAt)) {
		t.Fatal("第 2 步应在第 1 步结束之后才开始")
	}
	if got := strings.Join(auditTypes(t, k, r.ID), ","); got != "exec.host web-1,exec.host web-2,exec.host web-1,exec.finished" {
		t.Fatalf("审计顺序：%s", got)
	}
	if res := verify(); !res.OK {
		t.Fatalf("审计链：%+v", res)
	}
}

// 中间一步失败：后面的不执行，已经开始过的步骤倒着回滚（包括失败的那一步），每条回滚都写审计。
func TestPlanUndoOnFailure(t *testing.T) {
	k, verify := setup(t)
	ctx := context.Background()
	r, err := k.SubmitPlan(ctx, owner, kernel.PlanSpec{Declared: risk.L1, Steps: []kernel.PlanStep{
		step("web-1", "echo one", "echo undo-one"), step("web-2", "echo two", ""), step("web-2", "false", "echo undo-three"), step("web-1", "echo four", "echo undo-four"),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if r.State != kernel.StatePending {
		t.Fatalf("声明为 L1 的请求应等批准：%s", r.State)
	}
	if _, err := k.Approve(ctx, r.ID, owner, kernel.Proof{Digest: r.Digest}); err != nil {
		t.Fatal(err)
	}
	r = wait(t, k, r.ID)
	if r.State != kernel.StateFailed || states(r) != "ok/ok ok failed/ok skipped" {
		t.Fatalf("应失败并回滚：%s %s", r.State, states(r))
	}
	if strings.TrimSpace(r.Targets[0].UndoOutput) != "undo-one" || strings.TrimSpace(r.Targets[0].Output) != "one" {
		t.Fatalf("回滚的输出应单独记：%+v", r.Targets[0])
	}
	if got := strings.Join(auditTypes(t, k, r.ID), ","); got != "exec.host web-1,exec.host web-2,exec.host web-2,exec.undo web-2,exec.undo web-1,exec.finished" {
		t.Fatalf("审计顺序：%s", got)
	}
	if res := verify(); !res.OK {
		t.Fatalf("审计链：%+v", res)
	}
}

// 回滚命令和正常步骤一样判级：一条高危的回滚命令会把整个请求抬到它的等级。
func TestPlanUndoIsClassified(t *testing.T) {
	k, _ := setup(t)
	ctx := context.Background()
	r, err := k.SubmitPlan(ctx, ai, kernel.PlanSpec{Steps: []kernel.PlanStep{
		step("web-1", "echo one", "echo 'ssh-ed25519 AAAA' >> ~/.ssh/authorized_keys"),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Level != risk.L2 || r.State != kernel.StatePending {
		t.Fatalf("回滚命令是 L2，请求应是 L2 并等批准：%s %s", r.Level, r.State)
	}
	// 涉及一台主机时确认内容是主机名；L2 要当场验证。
	if _, err := k.Approve(ctx, r.ID, owner, kernel.Proof{Digest: r.Digest, Typed: "web-1"}); !errors.Is(err, kernel.ErrReauth) {
		t.Fatalf("L2 没有当场验证应被拒绝：%v", err)
	}
	// L3 的回滚命令同样把请求变成 L3。
	r3, err := k.SubmitPlan(ctx, owner, kernel.PlanSpec{Steps: []kernel.PlanStep{step("web-1", "echo one", "rm -rf /")}})
	if err != nil {
		t.Fatal(err)
	}
	if r3.Level != risk.L3 {
		t.Fatalf("回滚命令是 L3，请求应是 L3：%s", r3.Level)
	}
	if _, err := k.Approve(ctx, r3.ID, owner, kernel.Proof{Digest: r3.Digest, Reauthed: true, Typed: "web-1"}); !errors.Is(err, kernel.ErrNotAllowed) {
		t.Fatalf("上限是 L2 的人不能批 L3：%v", err)
	}
}

// 摘要覆盖顺序、回滚命令、超时和输入关系：任何一样变了，摘要就不同。
func TestPlanDigestCoversEverything(t *testing.T) {
	k, _ := setup(t)
	ctx := context.Background()
	base := func() []kernel.PlanStep {
		return []kernel.PlanStep{step("web-1", "touch /tmp/a", "touch /tmp/b"), step("web-2", "touch /tmp/c", "")}
	}
	sum := func(steps []kernel.PlanStep) string {
		r, err := k.SubmitPlan(ctx, owner, kernel.PlanSpec{Steps: steps})
		if err != nil {
			t.Fatal(err)
		}
		return r.Digest
	}
	want := sum(base())
	if sum(base()) != want {
		t.Fatal("同样的步骤摘要应相同")
	}
	variants := map[string]func(s []kernel.PlanStep) []kernel.PlanStep{
		"顺序":   func(s []kernel.PlanStep) []kernel.PlanStep { return []kernel.PlanStep{s[1], s[0]} },
		"回滚命令": func(s []kernel.PlanStep) []kernel.PlanStep { s[0].Undo = "touch /tmp/x"; return s },
		"超时":   func(s []kernel.PlanStep) []kernel.PlanStep { s[1].Timeout = time.Hour; return s },
		"输入来源": func(s []kernel.PlanStep) []kernel.PlanStep { s[1].StdinFrom = 1; return s },
		"凭据": func(s []kernel.PlanStep) []kernel.PlanStep {
			s[1].Input = &kernel.Input{Kind: "secret", Ref: "app/x"}
			return s
		},
		"主机": func(s []kernel.PlanStep) []kernel.PlanStep { s[1].Host = "web-1"; return s },
	}
	for name, f := range variants {
		if sum(f(base())) == want {
			t.Errorf("改了%s，摘要应不同", name)
		}
	}
}

func TestPlanValidation(t *testing.T) {
	k, _ := setup(t)
	ctx := context.Background()
	bad := map[string][]kernel.PlanStep{
		"没有步骤":   nil,
		"主机不存在":  {step("nope", "echo a", "")},
		"没有命令":   {step("web-1", " ", "")},
		"超时太长":   {{Host: "web-1", Command: "echo a", Timeout: kernel.MaxStepTimeout + time.Second}},
		"输入来自自己": {{Host: "web-1", Command: "echo a", StdinFrom: 1}},
		"输入来自后面": {{Host: "web-1", Command: "echo a", StdinFrom: 2}, step("web-1", "echo b", "")},
		"两个输入来源": {step("web-1", "echo a", ""), {Host: "web-1", Command: "echo b", StdinFrom: 1, Input: &kernel.Input{Kind: "secret", Ref: "app/x"}}},
		"步数超过上限": make([]kernel.PlanStep, kernel.MaxPlanSteps+1),
	}
	for name, steps := range bad {
		for i := range steps {
			if steps[i].Host == "" {
				steps[i] = step("web-1", "echo a", "")
			}
		}
		if _, err := k.SubmitPlan(ctx, owner, kernel.PlanSpec{Steps: steps}); err == nil {
			t.Errorf("%s：应被拒绝", name)
		}
	}
}

// 把前一步的输出送进后一步的标准输入（传公钥用）；太大的输出不送，这一步失败并触发回滚。
func TestPlanStdinRelay(t *testing.T) {
	k, _ := setup(t)
	ctx := context.Background()
	approve := func(steps []kernel.PlanStep) *kernel.Request {
		r, err := k.SubmitPlan(ctx, owner, kernel.PlanSpec{Steps: steps})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := k.Approve(ctx, r.ID, owner, kernel.Proof{Digest: r.Digest, Reauthed: true, Typed: r.Confirm}); err != nil {
			t.Fatal(err)
		}
		return wait(t, k, r.ID)
	}
	r := approve([]kernel.PlanStep{
		step("web-1", "echo ssh-ed25519 AAAAexample", ""),
		{Host: "web-2", Command: "mkdir -p /tmp/m && cat > /tmp/m/key", StdinFrom: 1},
	})
	if r.State != kernel.StateDone {
		t.Fatalf("应成功：%s %s %+v", r.State, states(r), r.Targets[1])
	}
	if r.Confirm != "2" {
		t.Fatalf("涉及两台主机，确认内容应是 2：%s", r.Confirm)
	}
	got, err := k.ReadFile(ctx, owner, "web-2", "/tmp/m/key")
	if err != nil || strings.TrimSpace(string(got)) != "ssh-ed25519 AAAAexample" {
		t.Fatalf("第 2 步应收到第 1 步的输出：%q %v", got, err)
	}
	if _, err := k.ReadFile(ctx, owner, "web-1", "/tmp/m/key"); err == nil {
		t.Fatal("输入不应送到别的主机")
	}

	big := "echo " + strings.Repeat("x", kernel.MaxStepRelay+1)
	r = approve([]kernel.PlanStep{
		step("web-1", big, "echo undo-one"),
		{Host: "web-2", Command: "mkdir -p /tmp/m && cat > /tmp/m/big", StdinFrom: 1},
	})
	if r.State != kernel.StateFailed || states(r) != "ok/ok error" {
		t.Fatalf("输出太大应失败并回滚：%s %s", r.State, states(r))
	}
	if _, err := k.ReadFile(ctx, owner, "web-2", "/tmp/m/big"); err == nil {
		t.Fatal("太大的输出不应被写下去")
	}
}

// 凭据只送给指定的那一步，别的步骤（别的主机）拿不到。
func TestPlanStepSecret(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	inv, _ := inventory.Parse([]byte(testInventory))
	k, err := kernel.New(kernel.Config{DataDir: dir, Secret: func(name string) ([]byte, error) { return []byte("s3cret-" + name), nil }},
		db, risk.New(), audit.Open(db, nil), executor.Registry{"sim": executor.NewSim()}, inv)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	r, err := k.SubmitPlan(ctx, owner, kernel.PlanSpec{Steps: []kernel.PlanStep{
		step("web-1", "mkdir -p /tmp/s && cat > /tmp/s/none", ""),
		{Host: "web-2", Command: "mkdir -p /tmp/s && cat > /tmp/s/env", Input: &kernel.Input{Kind: "dotenv", Env: []kernel.EnvRef{{Env: "TOKEN", Ref: "app/x"}}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.Approve(ctx, r.ID, owner, kernel.Proof{Digest: r.Digest, Reauthed: true, Typed: r.Confirm}); err != nil {
		t.Fatal(err)
	}
	r = wait(t, k, r.ID)
	if r.State != kernel.StateDone {
		t.Fatalf("应成功：%s %+v %+v", r.State, r.Targets[0], r.Targets[1])
	}
	got, err := k.ReadFile(ctx, owner, "web-2", "/tmp/s/env")
	if err != nil || !strings.Contains(string(got), "s3cret-app/x") {
		t.Fatalf("第 2 步应收到凭据：%q %v", got, err)
	}
	if got, err := k.ReadFile(ctx, owner, "web-1", "/tmp/s/none"); err == nil && strings.Contains(string(got), "s3cret") {
		t.Fatal("凭据不应送到第 1 步")
	}
	for _, tg := range r.Targets {
		if strings.Contains(tg.Output, "s3cret") {
			t.Fatal("凭据不应出现在输出里")
		}
	}
}

// 暂停：停在当前这一步，不再执行后面的，也不执行回滚。
func TestPlanPauseDoesNotUndo(t *testing.T) {
	k, _ := setupSlow(t)
	ctx := context.Background()
	if err := k.SetPaused(ctx, owner, true); err != nil {
		t.Fatal(err)
	}
	if _, err := k.SubmitPlan(ctx, owner, kernel.PlanSpec{Steps: []kernel.PlanStep{step("web-1", "echo a", "")}}); !errors.Is(err, kernel.ErrPaused) {
		t.Fatalf("暂停时不能提交：%v", err)
	}
	if err := k.SetPaused(ctx, owner, false); err != nil {
		t.Fatal(err)
	}
	// apt 在模拟主机上会分几行慢慢输出，足够在它执行时按下暂停。
	r, err := k.SubmitPlan(ctx, owner, kernel.PlanSpec{Declared: risk.L1, Steps: []kernel.PlanStep{
		step("web-1", "echo one", "echo undo-one"), step("web-1", "apt update", "echo undo-two"), step("web-1", "echo three", ""),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.Approve(ctx, r.ID, owner, kernel.Proof{Digest: r.Digest}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 400; i++ {
		if g, _ := k.Get(r.ID); g.Targets[1].State == "running" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := k.SetPaused(ctx, owner, true); err != nil {
		t.Fatal(err)
	}
	r = wait(t, k, r.ID)
	if r.State != kernel.StateCancelled {
		t.Fatalf("暂停后应停止：%s %s", r.State, states(r))
	}
	for _, tg := range r.Targets {
		if tg.UndoState != "" {
			t.Fatalf("暂停时不应执行回滚：%s", states(r))
		}
	}
	if r.Targets[2].State != "skipped" {
		t.Fatalf("后面的步骤不应执行：%s", states(r))
	}
}

// 人取消：停下并回滚已经做了的。
func TestPlanCancelUndoes(t *testing.T) {
	k, _ := setupSlow(t)
	ctx := context.Background()
	r, err := k.SubmitPlan(ctx, owner, kernel.PlanSpec{Declared: risk.L1, Steps: []kernel.PlanStep{
		step("web-1", "echo one", "echo undo-one"), step("web-1", "apt update", ""), step("web-1", "echo three", ""),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.Approve(ctx, r.ID, owner, kernel.Proof{Digest: r.Digest}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 400; i++ {
		if g, _ := k.Get(r.ID); g.Targets[1].State == "running" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := k.Cancel(ctx, r.ID, owner); err != nil {
		t.Fatal(err)
	}
	r = wait(t, k, r.ID)
	if r.State != kernel.StateCancelled || r.Targets[0].UndoState != "ok" || r.Targets[2].State != "skipped" {
		t.Fatalf("取消后应回滚第 1 步：%s %s", r.State, states(r))
	}
}

// AI 发起的分步请求：涉及的每台主机的档位都允许才按策略放行。
func TestPlanTierPolicy(t *testing.T) {
	k, _ := setup(t)
	ctx := context.Background()
	steps := []kernel.PlanStep{step("web-1", "touch /tmp/a", ""), step("web-2", "touch /tmp/b", "")}
	r, err := k.SubmitPlan(ctx, ai, kernel.PlanSpec{Steps: steps})
	if err != nil {
		t.Fatal(err)
	}
	if r.State != kernel.StatePending {
		t.Fatalf("默认档位下 AI 的 L1 应等批准：%s", r.State)
	}
	if err := k.SetHostTier(ctx, owner3, "web-1", kernel.TierAuto); err != nil {
		t.Fatal(err)
	}
	if r, _ = k.SubmitPlan(ctx, ai, kernel.PlanSpec{Steps: steps}); r.State != kernel.StatePending {
		t.Fatalf("只有一台主机放开时仍应等批准：%s", r.State)
	}
	if err := k.SetHostTier(ctx, owner3, "web-2", kernel.TierAuto); err != nil {
		t.Fatal(err)
	}
	r, _ = k.SubmitPlan(ctx, ai, kernel.PlanSpec{Steps: steps})
	if r = wait(t, k, r.ID); r.State != kernel.StateDone || len(r.Approvals) != 1 || r.Approvals[0].Policy == "" {
		t.Fatalf("两台主机都放开后应按策略放行：%s %+v", r.State, r.Approvals)
	}
}

// 写进 compose 的 .env 的密钥用单引号包着：含单引号、以反斜杠结尾的都会让 compose 读不了，后一种还会把密钥打进报错里。
// 执行之前就要拒绝，说清楚原因，而且不带出密钥本身。
func TestDotenvUnsafeSecret(t *testing.T) {
	for val, want := range map[string]string{`s3cret'x`: "含单引号", `s3cret\`: "以反斜杠结尾", `s3c\ret`: ""} {
		dir := t.TempDir()
		db, err := store.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		inv, _ := inventory.Parse([]byte(testInventory))
		k, err := kernel.New(kernel.Config{DataDir: dir, Secret: func(string) ([]byte, error) { return []byte(val), nil }},
			db, risk.New(), audit.Open(db, nil), executor.Registry{"sim": executor.NewSim()}, inv)
		if err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()
		r, err := k.SubmitPlan(ctx, owner, kernel.PlanSpec{Steps: []kernel.PlanStep{
			{Host: "web-2", Command: "mkdir -p /tmp/s && cat > /tmp/s/env", Input: &kernel.Input{Kind: "dotenv", Env: []kernel.EnvRef{{Env: "TOKEN", Ref: "app/x"}}}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := k.Approve(ctx, r.ID, owner, kernel.Proof{Digest: r.Digest, Reauthed: true, Typed: r.Confirm}); err != nil {
			t.Fatal(err)
		}
		tg := wait(t, k, r.ID).Targets[0]
		if said := tg.Error + tg.Output; (want == "") != (tg.ExitCode != nil && *tg.ExitCode == 0) || !strings.Contains(said, want) || strings.Contains(said, "s3c") {
			t.Errorf("密钥是 %q：%+v", val, tg)
		}
	}
}

package kernel_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/agentbin"
	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/store"
)

// 这里的 web-1 用名为 ssh 的执行器（其实也是模拟的），好让“不是模拟主机”这一条能被测到。
const agentInventory = `
apiVersion: hostower/v1
kind: Inventory
hosts:
  web-1: {addr: 192.0.2.10, executor: ssh}
  web-2: {addr: 192.0.2.11, executor: sim}
`

var updater = kernel.Actor{ID: "system:agent-updates", Name: "增强采集自动更新", Kind: kernel.System, Entry: "schedule"}

func agentSetup(t *testing.T) (*kernel.Kernel, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	inv, err := inventory.Parse([]byte(agentInventory))
	if err != nil {
		t.Fatal(err)
	}
	k, err := kernel.New(kernel.Config{DataDir: dir}, db, risk.New(), audit.Open(db, nil),
		executor.Registry{"sim": executor.NewSim(), "ssh": executor.NewSim()}, inv)
	if err != nil {
		t.Fatal(err)
	}
	return k, dir
}

// stage 把内容放进上传暂存区，返回对应的输入（摘要按 claim 写，默认是真实摘要）。
func stage(t *testing.T, k *kernel.Kernel, id string, data []byte, claim string) *kernel.Input {
	t.Helper()
	p, err := k.UploadPath(id)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(p), 0o700)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if claim == "" {
		h := sha256.Sum256(data)
		claim = hex.EncodeToString(h[:])
	}
	return &kernel.Input{Kind: "upload", Label: "hostower-agent", Upload: id, Size: int64(len(data)), SHA256: claim}
}

func agentSpec(command string, in *kernel.Input, hosts ...string) kernel.CommandSpec {
	s := cmd(command, hosts...)
	s.Intent = "更新增强采集程序"
	s.Input = in
	return s
}

func TestAgentAutoSwitch(t *testing.T) {
	k, _ := agentSetup(t)
	ctx := context.Background()
	if k.AgentAuto().On {
		t.Fatal("默认应关闭")
	}
	chat := owner3
	chat.Entry = "chat"
	for _, a := range []kernel.Actor{owner, ai, chat, updater} {
		if err := k.SetAgentAuto(ctx, a, true); !errors.Is(err, kernel.ErrTierOwner) {
			t.Fatalf("%s 不应能打开: %v", a.Name, err)
		}
	}
	if err := k.SetAgentAuto(ctx, owner3, true); err != nil {
		t.Fatal(err)
	}
	if s := k.AgentAuto(); !s.On || s.By != owner3.Name {
		t.Fatalf("开关应记下是谁打开的: %+v", s)
	}
	entries, _ := k.Audit().After(ctx, 0, 100)
	found := false
	for _, e := range entries {
		found = found || strings.Contains(string(e.Body), `"system.agent_auto"`)
	}
	if !found {
		t.Fatal("改开关应写审计")
	}
}

func TestAgentAutoRelease(t *testing.T) {
	data, sum, ok := agentbin.Get("amd64")
	if !ok {
		t.Skip("这个构建里没有采集程序（go run ./tools/buildagent）")
	}
	k, _ := agentSetup(t)
	ctx := context.Background()
	good := func(id string) *kernel.Input { return stage(t, k, id, data, "") }

	// 开关没开：照常等人批。
	r, err := k.SubmitCommand(ctx, updater, agentSpec(executor.AgentUpdateCommand, good("a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"), "web-1"))
	if err != nil {
		t.Fatal(err)
	}
	if r.State != kernel.StatePending {
		t.Fatalf("开关没开应等人批: %s", r.State)
	}
	if err := k.SetAgentAuto(ctx, owner3, true); err != nil {
		t.Fatal(err)
	}

	// 条件都满足：直接执行，批准记录写明依据。
	r, err = k.SubmitCommand(ctx, updater, agentSpec(executor.AgentUpdateCommand, good("b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2"), "web-1"))
	if err != nil {
		t.Fatal(err)
	}
	if got := wait(t, k, r.ID); got.State == kernel.StatePending || len(got.Approvals) != 1 || got.Approvals[0].By != kernel.AgentApprover {
		t.Fatalf("应按增强采集自动更新放行: %s %+v", got.State, got.Approvals)
	}

	// 任何一条不满足都照常等人批。
	cases := map[string]struct {
		actor kernel.Actor
		spec  kernel.CommandSpec
	}{
		"首次安装的命令":    {updater, agentSpec(executor.AgentInstallCommand, good("c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3"), "web-1")},
		"别的命令":       {updater, agentSpec("systemctl restart nginx", good("d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4"), "web-1")},
		"模拟主机":       {updater, agentSpec(executor.AgentUpdateCommand, good("e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5"), "web-2")},
		"AI 发起":      {ai, agentSpec(executor.AgentUpdateCommand, good("f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6"), "web-1")},
		"不是自带的程序":    {updater, agentSpec(executor.AgentUpdateCommand, stage(t, k, "0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a", []byte("别的程序"), ""), "web-1")},
		"摘要对、内容被换掉了": {updater, agentSpec(executor.AgentUpdateCommand, stage(t, k, "1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b", []byte("别的程序"), sum), "web-1")},
		"没有输入":       {updater, agentSpec(executor.AgentUpdateCommand, nil, "web-1")},
	}
	for name, c := range cases {
		r, err := k.SubmitCommand(ctx, c.actor, c.spec)
		if err != nil {
			continue // 提交本身被拒也算没放行
		}
		if r.State != kernel.StatePending {
			t.Fatalf("%s：应等人批，实际 %s", name, r.State)
		}
	}

	// 暂停时不放行。
	if err := k.SetPaused(ctx, owner3, true); err == nil {
		r, err := k.SubmitCommand(ctx, updater, agentSpec(executor.AgentUpdateCommand, good("2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c"), "web-1"))
		if err == nil && r.State != kernel.StatePending {
			t.Fatalf("暂停时应等人批: %s", r.State)
		}
	}
}

// 删除主机后清除它的档位；主机还在清单里时清不了，别人也清不了。
func TestForgetHostTier(t *testing.T) {
	k, _ := setup(t)
	ctx := context.Background()
	if err := k.SetHostTier(ctx, owner3, "web-1", kernel.TierFull); err != nil {
		t.Fatal(err)
	}
	if _, err := k.ForgetHostTier(ctx, owner3, "web-1"); err == nil {
		t.Fatal("主机还在时不应能清除")
	}
	inv, _ := inventory.Parse([]byte(`
apiVersion: hostower/v1
kind: Inventory
hosts:
  web-2: {addr: 192.0.2.11, executor: sim}
`))
	k.SetInventory(inv)
	if _, err := k.ForgetHostTier(ctx, ai, "web-1"); !errors.Is(err, kernel.ErrTierOwner) {
		t.Fatalf("AI 不应能清除: %v", err)
	}
	if had, err := k.ForgetHostTier(ctx, owner3, "web-1"); err != nil || !had {
		t.Fatalf("应清除: %v %v", had, err)
	}
	// 同名的新主机接入后跟随默认。
	k.SetInventory(mustInv(t, testInventory))
	if h, _ := k.Inventory().Host("web-1"); k.TierOf(h).Source != "default" {
		t.Fatalf("新主机应跟随默认: %+v", k.TierOf(h))
	}
}

func mustInv(t *testing.T, s string) *inventory.Inventory {
	t.Helper()
	inv, err := inventory.Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

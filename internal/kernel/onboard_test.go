package kernel_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

const testPub = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHNpbXVsYXRlZC1ob3N0LWtleS1mb3ItZGV2LW1vZGUwMA"

// 接入命令内容固定、判成 L2（不是 L3，也不能低于 L2）；公钥夹带别的内容时渲染不出来。
func TestOnboardCommand(t *testing.T) {
	c, err := kernel.OnboardCommand(testPub)
	if err != nil {
		t.Fatal(err)
	}
	if v := risk.New().Classify(c); v.Level != risk.L2 {
		t.Errorf("接入命令被判为 %s，应该是 L2：%+v", v.Level, v.Findings)
	}
	for _, s := range []string{"useradd -m -s /bin/bash hostower", "visudo -cf", "NOPASSWD:ALL", testPub + " hostower"} {
		if !strings.Contains(c, s) {
			t.Errorf("接入命令里没有 %q", s)
		}
	}
	for _, bad := range []string{"", "ssh-rsa AAAA", testPub + "'; reboot; '", testPub + " x"} {
		if _, err := kernel.OnboardCommand(bad); err == nil {
			t.Errorf("公钥 %q 应该被拒绝", bad)
		}
	}
}

// 一次性凭据：只有所有者在网页上能用；不进请求、审计和接口；执行时交给执行器；请求一结束就丢掉，不能再用。
func TestSubmitOnboard(t *testing.T) {
	k, verify := setup(t)
	ctx := context.Background()
	const pw = "one-time-test-password-7f3a"
	auth := func() *executor.OneTimeAuth { return &executor.OneTimeAuth{User: "root", Password: pw} }
	for _, a := range []kernel.Actor{owner, ai, {Name: "chat", Kind: kernel.Human, Entry: "chat", MaxLevel: risk.L3, CanApprove: true}} {
		if _, err := k.SubmitOnboard(ctx, a, "web-1", testPub, auth()); err == nil {
			t.Errorf("%s（%s）不应该能接入主机", a.Name, a.Entry)
		}
	}
	if _, err := k.SubmitOnboard(ctx, owner3, "web-1", testPub, &executor.OneTimeAuth{User: "root"}); err == nil {
		t.Error("没填密码也没填私钥应该被拒绝")
	}

	r, err := k.SubmitOnboard(ctx, owner3, "web-1", testPub, auth())
	if err != nil {
		t.Fatal(err)
	}
	if r.Level != risk.L2 || r.State != kernel.StatePending || r.OneTime != "password" {
		t.Fatalf("接入请求应该等人批准（L2），得到 %s %s %q", r.Level, r.State, r.OneTime)
	}
	if r.ExpiresAt == nil || r.ExpiresAt.Sub(r.CreatedAt) > kernel.OnboardTTL+1e9 {
		t.Errorf("接入请求的等待时限应该是 %s", kernel.OnboardTTL)
	}
	body, _ := json.Marshal(r)
	if strings.Contains(string(body), pw) {
		t.Fatal("请求里出现了一次性凭据")
	}
	// 批准要当场验证、输入主机名。
	if _, err := k.Approve(ctx, r.ID, owner3, kernel.Proof{Digest: r.Digest}); err == nil {
		t.Fatal("没有当场验证不应该能批准")
	}
	if _, err := k.Approve(ctx, r.ID, owner3, kernel.Proof{Digest: r.Digest, Reauthed: true, Typed: "web-1"}); err != nil {
		t.Fatal(err)
	}
	done := wait(t, k, r.ID)
	if done.State != kernel.StateDone || !strings.Contains(done.Targets[0].Output, "一次性凭据（password）以 root 登录") {
		t.Fatalf("接入没有用一次性凭据执行：%s %q", done.State, done.Targets[0].Output)
	}

	// 被拒绝的请求，凭据当场丢掉：之后再有人批准也执行不了（这里请求已经不在等待状态）。
	r2, err := k.SubmitOnboard(ctx, owner3, "web-2", testPub, auth())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.Deny(ctx, r2.ID, owner3, "不接了"); err != nil {
		t.Fatal(err)
	}

	// 普通请求带不上一次性凭据：模拟主机上没有凭据的接入命令会失败。
	plain, err := k.SubmitCommand(ctx, owner3, cmd(mustOnboard(t), "web-2"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.Approve(ctx, plain.ID, owner3, kernel.Proof{Digest: plain.Digest, Reauthed: true, Typed: "web-2"}); err != nil {
		t.Fatal(err)
	}
	if got := wait(t, k, plain.ID); got.State == kernel.StateDone {
		t.Error("没有一次性凭据的接入命令不应该成功")
	}

	ents, err := k.Audit().List(ctx, 0, 200)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(ents)
	if strings.Contains(string(b), pw) {
		t.Fatal("审计里出现了一次性凭据")
	}
	if !strings.Contains(string(b), `"oneTime":"password"`) {
		t.Error("审计里应该记下用了一次性凭据（类型）")
	}
	if res := verify(); !res.OK {
		t.Fatalf("审计链校验失败：%+v", res)
	}
}

func mustOnboard(t *testing.T) string {
	c, err := kernel.OnboardCommand(testPub)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// 一次性凭据打印、序列化都不会露出内容。
func TestOneTimeAuthNeverPrinted(t *testing.T) {
	a := &executor.OneTimeAuth{User: "root", Password: "secret-value-123"}
	for _, s := range []string{a.String(), (*a).GoString()} {
		if strings.Contains(s, "secret-value") {
			t.Fatal("一次性凭据被打印出来了")
		}
	}
	if _, err := json.Marshal(a); err == nil {
		t.Fatal("一次性凭据不应该能序列化")
	}
}

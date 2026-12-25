package executor

import (
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/inventory"
)

// 演示主机要跟随安装计划中的版本，包括升级面板前已经生成的计划。
func TestSimNpmNodeVersion(t *testing.T) {
	c, err := apps.Builtin()
	if err != nil {
		t.Fatal(err)
	}
	a, _ := c.Get("codex")
	plan, err := a.PlanInstall("codex", nil, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	s := NewSim()
	for _, v := range []string{apps.NodeVersion, "24.0.1"} {
		cmd := strings.Replace(plan.Command, "nv="+apps.NodeVersion+";", "nv="+v+";", 1)
		for _, seed := range []float64{0, 1} {
			lines, code, ok := s.appCommand(inventory.Host{}, &simHost{seed: seed}, cmd)
			out := strings.Join(lines, "\n")
			if !ok || code != 0 || (seed == 1 && !strings.Contains(out, "下载 Node.js "+v)) || (seed == 0 && strings.Contains(out, "下载 Node.js")) {
				t.Fatalf("模拟安装 Node.js %s（seed=%v）输出不符：%s", v, seed, out)
			}
		}
	}
}

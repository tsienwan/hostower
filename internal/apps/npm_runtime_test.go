package apps

import (
	"os/exec"
	"strings"
	"testing"
)

func TestNodeFloors(t *testing.T) {
	data, err := catalogFS.ReadFile("catalog/openclaw.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"[[22, 0, 0]]", "[[24, 0, 0], [24, 1, 0]]", "[[24, 0, 0], [23, 0, 0]]", "[[24, 0]]", "[[24, -1, 0]]"} {
		manifest := strings.Replace(string(data), "[[24, 16, 0], [26, 1, 0]]", invalid, 1)
		if _, err := Parse([]byte(manifest)); err == nil {
			t.Errorf("接受了不合法的运行时要求 %s", invalid)
		}
	}
}

// 用假的 node 和 npm 在本地执行安装命令中的版本探测，不联网或安装软件。
func TestNpmRuntime(t *testing.T) {
	for _, tool := range []string{"sh", "awk"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("本机没有 %s", tool)
		}
	}
	c := catalog(t)
	check := func(app, node, npm string, want bool) {
		t.Helper()
		a, _ := c.Get(app)
		// 标准输入有待配置的密钥，版本探测不能把它传给子进程。
		script := `node() { if read -r secret; then return 3; fi; printf '%s\n' "$nv"; }
npm() { if read -r secret; then return 3; fi; printf '%s\n' "$np"; }
nv="$1"; np="$2"
if ` + a.Npm.runtimeCheck() + `; then echo yes; else echo no; fi
read -r check && test "$check" = input`
		cmd := exec.Command("sh", "-c", script, "probe", node, npm)
		cmd.Stdin = strings.NewReader("input\n")
		out, err := cmd.CombinedOutput()
		expected := "no"
		if want {
			expected = "yes"
		}
		if err != nil || strings.TrimSpace(string(out)) != expected {
			t.Errorf("%s Node %q npm %q 应兼容=%v，得到 %s %v", app, node, npm, want, out, err)
		}
	}
	for _, a := range c.List() {
		if a.Npm == nil {
			continue
		}
		check(a.Name, NodeVersion, "11.0.0", true)
		up, err := a.PlanUpdate(Record{App: a.Name, Type: TypeNpm, Instance: a.Name}, a.Version)
		if err != nil || !strings.Contains(up.Command, a.Npm.runtimeCheck()) {
			t.Errorf("%s 更新时也要检查运行时：%v", a.Name, err)
		}
	}
	for _, tt := range []struct {
		node               string
		openclaw, deepseek bool
	}{
		{"24.15.9", false, false}, {"24.16.0", true, false},
		{"24.22.2", true, false}, {"24.22.3", true, true},
		{"25.9.0", false, false}, {"26.0.9", false, false},
		{"26.1.0", true, false}, {"26.13.0", true, false},
		{"26.13.1", true, true}, {"27.0.0", true, true},
		{"26.13.1-rc.1", false, false}, {"", false, false},
	} {
		check("openclaw", tt.node, "11.0.0", tt.openclaw)
		check("deepseek-harness", tt.node, "11.0.0", tt.deepseek)
	}
	check("bitwarden-cli", "21.9.0", "11.0.0", false)
	check("bitwarden-cli", "22.0.0", "9.9.0", false)
	check("bitwarden-cli", "22.0.0", "10.0.0", true)
	check("bitwarden-cli", "22.0.0", "", false)
	check("openclaw", NodeVersion, "", false)
}

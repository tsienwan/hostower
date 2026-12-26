package apps

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// 只在本机借 Compose 解析 YAML，不启动容器，也不连接 Docker 服务。
func TestBindingComposeConfig(t *testing.T) {
	docker, err := exec.LookPath("docker")
	if err != nil || exec.Command(docker, "compose", "version").Run() != nil {
		t.Skip("没有 Docker Compose")
	}
	b, a, h := bindingFixture(t)
	for _, remote := range []bool{false, true} {
		if remote {
			b.HermesHost = "web-2"
			b.AlephURL = "http://10.0.0.1:8660"  // hygiene:allow 内网测试地址
			b.HermesURL = "http://10.0.0.2:8642" // hygiene:allow 内网测试地址
		}
		for _, rec := range []Record{a, h} {
			app, _ := catalog(t).Get(rec.App)
			p, err := app.PlanBinding(rec, &b)
			if err != nil {
				t.Fatal(err)
			}
			check := exec.Command(docker, "compose", "-p", rec.Instance, "-f", "-", "config", "--no-interpolate", "-q")
			check.Dir = t.TempDir()
			check.Env = append(os.Environ(), "DOCKER_HOST=unix:///nonexistent")
			check.Stdin = strings.NewReader(p.Compose)
			if out, err := check.CombinedOutput(); err != nil {
				t.Fatalf("%s 的 Compose 无法解析 %v %s", rec.App, err, out)
			}
		}
	}
}

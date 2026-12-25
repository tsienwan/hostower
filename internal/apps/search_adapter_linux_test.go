package apps

import (
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// 直接运行审批生成的命令，用临时目录里的替身模拟 Docker，不接触宿主机服务。
func TestAdapterApplyFailure(t *testing.T) {
	if _, err := exec.LookPath("flock"); err != nil {
		t.Skip("没有 flock")
	}
	home := t.TempDir()
	docker := `#!/bin/sh
case "$1 $2" in
  'inspect --type')
    case "$*" in *State.Running*) printf 'true/';; esac
    echo 'idx/idx/prowlarr/joined';;
  'network inspect') echo 'idx/default';;
  'network ls'|'compose version') exit 0;;
  'compose -p')
    case "$*" in
      *' down') touch "$HOME/stopped";;
      *' up '*) [ "$FAIL" != yes ];;
      *) exit 3;;
    esac;;
  *) exit 3;;
esac
`
	if err := os.WriteFile(filepath.Join(home, "docker"), []byte(docker), 0700); err != nil {
		t.Fatal(err)
	}
	a, _ := catalog(t).Get(SearchAdapter)
	v, err := a.Values(map[string]string{"prowlarr": "idx", "grants": testGrants(2)})
	if err != nil {
		t.Fatal(err)
	}
	install, err := a.PlanInstall("lookup", v, map[string]string{"key": "index-ref"}, "")
	if err != nil {
		t.Fatal(err)
	}
	key := rand.Text()
	run := func(plan *Install, fail string, want bool) {
		t.Helper()
		c := exec.Command("sh", "-c", plan.Command+"\n")
		c.Env = []string{"HOME=" + home, "PATH=" + home + ":" + os.Getenv("PATH"), "FAIL=" + fail}
		if len(plan.Secrets) > 0 {
			c.Stdin = strings.NewReader("ALEPH_SEARCH_KEY=" + key + "\n")
		}
		out, err := c.CombinedOutput()
		if strings.Contains(string(out), key) {
			t.Fatal("输出含有索引密钥")
		}
		if (err == nil) != want {
			t.Fatalf("执行结果与预期不符 %v %s", err, out)
		}
	}
	file := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(home, ".hostower", "apps", "lookup", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	run(install, "", true)
	prev, env, compose := file("app.json"), file(".env"), file("compose.yaml")
	if strings.Contains(prev+compose, key) || !strings.Contains(env, key) || !strings.Contains(env, "ALEPH_SEARCH_TOKEN=aleph_res_") {
		t.Fatal("凭据落盘位置不符合预期")
	}
	rec := Record{App: SearchAdapter, Instance: "lookup", Type: TypeCompose, Version: a.Version, Params: v, Envs: []string{"ALEPH_SEARCH_KEY"}}
	plan, err := a.PlanConfigure(rec, map[string]string{"grants": testGrants(1), "port": "8662"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(plan, "yes", false)
	if _, err := os.Stat(filepath.Join(home, "stopped")); err != nil {
		t.Fatal("部署失败未清理未就绪容器")
	}
	if file("app.json") != prev || file(".env") != env || file("compose.yaml") != compose || file(".env.next") != "" || file("access/grants") != testGrants(2)+"\n" {
		t.Fatal("部署失败时应保留上次记录并清空临时凭据")
	}
	run(plan, "", true)
	if file(".env") == env || !strings.Contains(file(".env"), key) || strings.Contains(file("app.json")+file("compose.yaml"), "bot-1:") {
		t.Fatal("重试后未完成凭据轮换或撤权")
	}
	run(plan, "", false)
	rec.Params["port"] = "8662"
	rec.Params["grants"] = testGrants(1)
	hot, err := a.PlanConfigure(rec, map[string]string{"grants": ""}, nil)
	if err != nil {
		t.Fatal(err)
	}
	env = file(".env")
	run(hot, "yes", true)
	if file(".env") != env || file("access/grants") != "\n" {
		t.Fatal("只撤权时不应更换内部凭据或重启容器")
	}
}

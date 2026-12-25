package apps

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func TestProwlarrPeers(t *testing.T) {
	a, _ := catalog(t).Get("prowlarr")
	var max []string
	for i := range 16 {
		max = append(max, fmt.Sprintf("peer-%02d", i))
	}
	for _, raw := range []string{"a,b,a", "a, a ", "a, ", "a,,b", ",b", "a/B", "a,$(id)", "a,b\nother", "a,foo_bar", "a," + strings.Repeat("x", 32), strings.Join(max, ",") + ",last"} {
		if _, err := a.Values(map[string]string{"aleph": raw}); err == nil {
			t.Errorf("不应接受 %q", raw)
		}
	}
	for _, raw := range []string{"", "one", "two, one", strings.Join(max, ",")} {
		v, err := a.Values(map[string]string{"aleph": raw})
		if err != nil {
			t.Fatal(err)
		}
		if raw == "two, one" && v["aleph"] != "one,two" {
			t.Fatal("未规范化")
		}
		plan, err := a.PlanInstall("search", v, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		names, err := ProwlarrAlephs(raw)
		if err != nil {
			t.Fatal(err)
		}
		ext := parseExternals(plan.Compose)
		if len(ext.networks) != len(names) {
			t.Fatalf("外部网络 %v 与 %v 不符", ext.networks, names)
		}
		for _, name := range names {
			if !ext.networks[name+"_default"] || !strings.Contains(plan.Command, "in "+name+"|search)") || !strings.Contains(plan.Command, name+"/"+name+"/aleph") {
				t.Fatalf("没有核对 %s 的归属或网络成员", name)
			}
		}
		if level(t, plan.Command) != risk.L1 {
			t.Fatal("安装审批等级变化")
		}
		shellOK(t, plan.Command)
	}
}

func TestProwlarrEditAndRecover(t *testing.T) {
	a, _ := catalog(t).Get("prowlarr")
	old := Record{App: a.Name, Type: TypeCompose, Instance: "search", Version: "3.2.1-1", Params: map[string]string{"aleph": "one"}}
	for _, target := range []string{"one", "two", "one,two", "", "search"} {
		in, err := a.PlanConfigure(old, map[string]string{"aleph": target}, nil)
		if target == "search" {
			if err == nil {
				t.Fatal("不能关联自身")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(in.Command, "--force-recreate") != (target != "one") {
			t.Fatal("切换同名网络引用时没有重建")
		}
		if strings.Contains(in.Compose, "one_default") != strings.Contains(target, "one") || strings.Contains(in.Compose, "two_default") != strings.Contains(target, "two") {
			t.Fatal("遗留或遗漏网络")
		}
		if strings.Index(in.Command, "sha256sum") < 0 || strings.Index(in.Command, "sha256sum") > strings.Index(in.Command, "cat > compose.yaml.pending") || strings.Index(in.Command, "mv -f app.json.pending") < strings.Index(in.Command, " up -d") {
			t.Fatal("没有先核对记录或过早切换配置")
		}
		if level(t, in.Command) != risk.L1 {
			t.Fatalf("设置审批等级变化 %v", level(t, in.Command))
		}
		shellOK(t, in.Command)
		if (checkProwlarrRestore(old, &old, in.Compose) == nil) != (target == "one") {
			t.Fatal("恢复没有检查实际网络")
		}
	}
	in, err := a.PlanUpdate(old, "")
	if err != nil || !strings.Contains(in.Compose, "name: one_default") {
		t.Fatalf("升级没有保留单个关联 %v", err)
	}
	if checkProwlarrRestore(old, nil, in.Compose) == nil || checkProwlarrRestore(old, nil, "") != nil {
		t.Fatal("缺记录时应允许仅恢复数据")
	}
	other := old
	other.Params = map[string]string{"aleph": "two"}
	if checkProwlarrRestore(old, &other, in.Compose) == nil {
		t.Fatal("备份记录错配")
	}
	m := Migration{Rec: old, Compose: in.Compose}
	if err := m.check(); err == nil || !strings.Contains(err.Error(), "解除 Aleph") {
		t.Fatal("允许跨机继承关联")
	}
	for _, action := range []string{ActStart, ActRestart} {
		cmd, err := PlanAction(old, "", action)
		if err != nil || !strings.Contains(cmd, "one/one/aleph") {
			t.Fatalf("重启前未核验 %s %v", cmd, err)
		}
		shellOK(t, cmd)
	}
}

func TestProwlarrObservedPeers(t *testing.T) {
	r := func(app, inst string) string { return recordJSON(Record{App: app, Type: TypeCompose, Instance: inst}) }
	link := "hw-ar-" + strings.Repeat("a", 20)
	lines := []string{r("aleph", "one"), r("aleph", "two"), r("prowlarr", "search"), r("hermes-docker", "bot"), "---",
		"one\tone\trunning\tUp\t\tone_default," + link,
		"two\ttwo\trunning\tUp\t\ttwo_default",
		"search\tsearch\trunning\tUp\t\tsearch_default,two_default,unknown_default,one_default",
		"bot\tbot\trunning\tUp\t\tbot_default," + link, "---"}
	list := ParseList(strings.Join(lines, "\n"))
	if len(list) != 4 || !slices.Equal(list[2].SearchPeers, []string{"one", "two"}) || !slices.Equal(list[3].SearchPeers, []string{"one"}) {
		t.Fatalf("错误的关联 %v", list)
	}
	if list[2].searchRevision != searchRevision(lines[2]) || strings.Contains(recordJSON(list[2].Record), "searchRevision") {
		t.Fatal("版本摘要未绑定原始行或被持久化")
	}
	lines[5] = "one\tother\trunning\tUp\t\tone_default," + link
	list = ParseList(strings.Join(lines, "\n"))
	if !slices.Equal(list[2].SearchPeers, []string{"two"}) || len(list[3].SearchPeers) != 0 {
		t.Fatal("容器名不一致时不应显示关联")
	}
}

func TestProwlarrRemoteHosts(t *testing.T) {
	a, _ := catalog(t).Get("prowlarr")
	const endpoint = "https://search.example.com"
	for _, url := range []string{"", "http://search.example.com", "https://localhost", endpoint + "/indexer", endpoint + "?key=x", "https://user@example.com", endpoint + ":65536"} {
		if _, err := a.Values(map[string]string{"remote_aleph": "west/media", "search_url": url}); err == nil {
			t.Errorf("不能接受 %s", url)
		}
	}
	for _, raw := range []string{"bad", "../media", "host/media,host/media", "host/A", "web-1/other/path", "a b/peer", "host/", "/peer"} {
		if _, err := a.Values(map[string]string{"remote_aleph": raw, "search_url": endpoint}); err == nil {
			t.Errorf("不能接受 %s", raw)
		}
	}
	if _, err := a.Values(map[string]string{"remote_aleph": "west/media", "search_url": endpoint, "bind": BindAll}); err == nil {
		t.Fatal("跨机不应放开整机监听")
	}
	tunnel := bindNets[0].Addr().Next().String()
	if _, err := a.Values(map[string]string{"remote_aleph": "west/media", "search_url": endpoint, "bind": tunnel}); err == nil {
		t.Fatal("填写反代时不能同时裸露私有端口")
	}
	if _, err := a.Values(map[string]string{"remote_aleph": "west/media", "bind": tunnel}); err != nil {
		t.Fatal("允许通过已选择的隧道连接", err)
	}
	v, err := a.Values(map[string]string{"aleph": "local", "remote_aleph": "west/media, east/media", "search_url": endpoint})
	if err != nil || v["remote_aleph"] != "east/media,west/media" {
		t.Fatalf("未保留异机同名实例 %v %v", v, err)
	}
	plan, err := a.PlanInstall("search", v, nil, "")
	if err != nil || !strings.Contains(plan.Compose, "local_default") || strings.Contains(plan.Compose, "media") || strings.Contains(plan.Compose, endpoint) {
		t.Fatalf("远端不应进入容器网络 %v", err)
	}
	rec := Record{App: a.Name, Type: a.Type, Instance: "search", Version: a.Version, Params: v}
	g, err := a.GuideFor(rec)
	if err != nil || !strings.Contains(strings.Join(g.Steps, " "), endpoint) {
		t.Fatalf("没有远机指引 %v", err)
	}
	if err := checkProwlarrRestore(rec, &Record{App: a.Name, Instance: "search", Params: map[string]string{"aleph": "local"}}, plan.Compose); err == nil {
		t.Fatal("没有拒绝远机关联不一致的设置恢复")
	}
	shellOK(t, plan.Command)
}

func TestProwlarrRestoreAfterRevocation(t *testing.T) {
	a, _ := catalog(t).Get("prowlarr")
	v, _ := a.Values(map[string]string{"aleph": "media"})
	r := Record{App: a.Name, Type: a.Type, Version: a.Version, Instance: "search", Params: v}
	in, err := a.PlanInstall(r.Instance, v, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	old := r
	old.Version = "3.2.1-1"
	plan := AppRestore{Rec: r, Backup: AppBackup{Name: "20261221T033000Z", Items: []string{"volume:search_data"}, Record: &old}, Compose: in.Compose, OldCompose: in.Compose}
	steps, err := plan.Steps()
	if err != nil {
		t.Fatal(err)
	}
	for i, step := range steps {
		for _, cmd := range []string{step.Command, step.Undo} {
			if cmd == "" {
				continue
			}
			if !strings.Contains(cmd, "flock -n 9") || !strings.Contains(cmd, "sha256sum") || !strings.Contains(cmd, "media/media/aleph") {
				t.Fatalf("第 %d 步缺少关联检查", i)
			}
			shellOK(t, cmd)
		}
	}
	for _, cmd := range []string{steps[2].Command, steps[2].Undo} {
		if !strings.Contains(cmd, "> app.json.pending && cat > compose.yaml.pending") || !strings.Contains(cmd, "mv -f app.json.pending app.json && mv -f compose.yaml.pending compose.yaml") {
			t.Fatal("设置恢复和回滚须先写临时文件")
		}
	}
	if !strings.Contains(steps[0].Command, searchRevision(recordJSON(r))) || !strings.Contains(steps[len(steps)-1].Command, searchRevision(recordJSON(old))) {
		t.Fatal("恢复前后没有分别核对记录")
	}
}

// 使用独立目录执行真实的换版脚本。没有关联的实例不需要 Docker，只有恢复设置这一步会在此处执行。
func TestProwlarrRestoreWriteFailure(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("恢复命令在 Linux 宿主机运行")
	}
	if _, err := exec.LookPath("flock"); err != nil {
		t.Skip("没有 flock")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".hostower", "apps", "search")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	rec := Record{App: "prowlarr", Instance: "search", Type: TypeCompose, Version: "3.2.1-2"}
	old := rec
	old.Version = "3.2.1-1"
	legacy := `{"instance":"search","type":"compose","app":"prowlarr","version":"3.2.1-2"}`
	rec.searchRevision = searchRevision(legacy)
	r := AppRestore{Rec: rec, Compose: "services: {} # current", OldCompose: "services: {} # previous", Backup: AppBackup{Name: "20261221T033000Z", Items: []string{"volume:search_data"}, Record: &old}}
	steps, err := r.Steps()
	if err != nil {
		t.Fatal(err)
	}
	run := func(cmd string, ok bool) {
		t.Helper()
		p := exec.Command("sh", "-c", cmd)
		p.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
		if out, err := p.CombinedOutput(); (err == nil) != ok {
			t.Fatalf("恢复设置结果异常 %v %s", err, out)
		}
	}
	write := func(n, line string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, n), []byte(line+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(n, line string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil || string(b) != line+"\n" {
			t.Fatalf("%s 被意外覆盖 %v", n, err)
		}
	}
	write("app.json", legacy)
	write("compose.yaml", r.Compose)
	// 让第二个临时文件无法写入，正式文件必须都保持原样。
	block := filepath.Join(dir, "compose.yaml.pending")
	if err := os.Mkdir(block, 0700); err != nil {
		t.Fatal(err)
	}
	run(steps[2].Command, false)
	expect("app.json", legacy)
	expect("compose.yaml", r.Compose)
	if err := os.Remove(block); err != nil {
		t.Fatal(err)
	}
	// 模拟内核执行失败步骤的 Undo，然后回滚到最初的启动步骤。
	restart := strings.Replace(steps[0].Undo, "docker compose -p search up -d", "true", 1)
	if strings.Contains(restart, "docker ") {
		t.Fatal("不应接触真实 Docker")
	}
	run(steps[2].Undo, true)
	run(restart, true)
	write("app.json", legacy)
	run(steps[2].Command, true)
	expect("app.json", recordJSON(old))
	expect("compose.yaml", r.OldCompose)
	run(steps[2].Undo, true)
	expect("app.json", recordJSON(rec))
	expect("compose.yaml", r.Compose)
	run(restart, true)
	changed := rec
	changed.Params = map[string]string{"aleph": "new"}
	write("app.json", recordJSON(changed))
	run(steps[2].Command, false)
	run(steps[2].Undo, false)
	run(restart, false)
	expect("app.json", recordJSON(changed))
	expect("compose.yaml", r.Compose)
}

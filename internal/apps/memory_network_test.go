package apps

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func memoryRecords(t *testing.T) []Installed {
	t.Helper()
	m := testMemory()
	m.Links = append(m.Links,
		MemoryLink{Host: "web-1", Instance: "hermes-b", Person: memA, URL: MemoryLocalURL("mem"), Size: 600},
		MemoryLink{Host: "web-2", Instance: "far", Person: memA, URL: MemoryLocalURL("mem"), Size: 1000})
	list := []Installed{{Record: recordOf(t, m)}}
	for _, id := range []string{"hermes", "hermes-b", "far"} {
		list = append(list, Installed{Record: Record{App: "hermes-docker", Type: TypeCompose, Instance: id}})
	}
	IndexMemoryPeers(list, "web-1")
	return list
}

func TestMemoryPeersOnBothEnds(t *testing.T) {
	list := memoryRecords(t)
	c, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	sh, _ := exec.LookPath("sh")
	for i, x := range list {
		rec := x.Record
		a, _ := c.Get(rec.App)
		rec.Version = a.Version
		rec.Params, err = a.Values(nil)
		if err != nil {
			t.Fatal(err)
		}
		rec.Envs = []string{"HERMES_API_KEY", "HINDSIGHT_LLM_KEY", "POSTGRES_PASSWORD"}
		wantA, wantB := i == 0 || i == 1, i == 0 || i == 2
		check := func(cmd string, err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(cmd, "docker network connect hermes_default mem-api") != wantA ||
				strings.Contains(cmd, "docker network connect hermes-b_default mem-api") != wantB ||
				strings.Contains(cmd, "far_default") || strings.Contains(cmd, "default mem-db") {
				t.Fatalf("%s 的补接范围不对", rec.Instance)
			}
			if (wantA || wantB) && (!strings.Contains(cmd, "hostower.json") || !strings.Contains(cmd, memRev) || !strings.Contains(cmd, memA)) {
				t.Fatal("补接前没有确认名单版本和目标归属")
			}
			if sh != "" {
				run := exec.Command(sh, "-n")
				run.Stdin = strings.NewReader(cmd)
				if out, err := run.CombinedOutput(); err != nil {
					t.Fatalf("命令不能执行：%v %s", err, out)
				}
			}
			if got := risk.New().Classify(cmd).Level; got != risk.L1 {
				t.Fatalf("%s 操作等级 %v", rec.Instance, got)
			}
		}
		check(PlanAction(rec, "", ActStart))
		check(PlanAction(rec, "", ActRestart))
		p, err := a.PlanConfigure(rec, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		check(p.Command, nil)
		p, err = a.PlanUpdate(rec, a.Version)
		if err != nil {
			t.Fatal(err)
		}
		check(p.Command, nil)
		restore := AppRestore{Rec: rec, Backup: AppBackup{Name: "20261225T010101Z", Items: []string{"volume:" + rec.Instance + "_data"}}}
		steps, err := restore.Steps()
		if err != nil {
			t.Fatal(err)
		}
		check(steps[len(steps)-1].Command, nil)
		check(steps[0].Undo, nil)
		for _, act := range []string{ActUninstall, ActPurge} {
			cmd, err := PlanAction(rec, "", act)
			if err != nil {
				t.Fatal(err)
			}
			leave := strings.Index(cmd, "docker network disconnect "+MemoryNetwork(rec.Instance)+" mem-api")
			down := strings.Index(cmd, "docker compose -p "+rec.Instance+" down")
			if (leave >= 0) != (i == 1 || i == 2) || down < 0 || leave > down {
				t.Fatalf("%s %s 退出网络不对", act, rec.Instance)
			}
		}
	}
}

func TestMemoryPeersCannotCrossInstances(t *testing.T) {
	for _, change := range []string{"远端", "迁走", "跨主机地址", "冲突", "不是助手", "名单损坏"} {
		list := memoryRecords(t)
		switch change {
		case "远端":
			list[1].Instance = "elsewhere"
		case "迁走":
			list[1].MovedTo = "web-2"
		case "跨主机地址":
			list[0].Config["memory"] = strings.Replace(list[0].Config["memory"], MemoryLocalURL("mem"), "http://192.0.2.8:8888", 1)
		case "冲突":
			other := recordOf(t, testMemory())
			other.Instance = "other"
			other.Config["memory"] = strings.ReplaceAll(other.Config["memory"], MemoryLocalURL("mem"), MemoryLocalURL("other"))
			list = append(list, Installed{Record: other})
		case "不是助手":
			list[1].App = "aleph"
		case "名单损坏":
			list[0].Config["memory"] = "?"
		}
		IndexMemoryPeers(list, "web-1")
		if change == "冲突" {
			for _, act := range []string{ActUninstall, ActPurge} {
				if cmd, err := PlanAction(list[1].Record, "", act); err == nil || cmd != "" {
					t.Fatal("关联归属冲突时不能部分卸载")
				}
				if _, err := PlanAction(list[2].Record, "", act); err != nil {
					t.Fatal("其他实例应能正常卸载")
				}
			}
		}
		for _, x := range list {
			if strings.Contains(memoryRejoin(x.Record), "hermes_default") || strings.Contains(memoryBeforeDown(x.Record), "hermes_default") {
				t.Fatalf("%s：不能跨过归属检查", change)
			}
		}
		if change != "名单损坏" && !strings.Contains(memoryRejoin(list[0].Record), "hermes-b_default") {
			t.Fatal("其他连接应保留")
		}
	}
	x := memoryRecords(t)[1].Record
	body, _ := json.Marshal(x)
	var y Record
	if json.Unmarshal(body, &y) != nil || strings.Contains(memoryRejoin(y), "network connect") || strings.Contains(string(body), memA) {
		t.Fatal("关联不能落进应用记录或返回给浏览器")
	}
}

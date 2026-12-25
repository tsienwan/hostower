package apps

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

const (
	memA, memB = "p1a2b3c4d", "p5e6f7a8b"
	memRev     = "0a1b2c3d"
)

func testMemory() *Memory {
	return &Memory{Rev: memRev, Keys: "00000001", People: []MemoryPerson{
		{ID: memA, Name: "甲's", Key: "memory/" + memA + "-00000001", Next: "memory/" + memA + "-00000002"},
		{ID: memB, Name: "乙", Gone: true},
	}, Links: []MemoryLink{{Host: "web-1", Instance: "hermes", Person: memA, URL: MemoryLocalURL("mem"), Size: 1000}}}
}

// recordOf 把名单走一遍“写进 config.json、再从列表里读回来”。
func recordOf(t *testing.T, m *Memory) Record {
	t.Helper()
	var c struct {
		Instance string
		Config   map[string]string
	}
	if err := json.Unmarshal([]byte(m.configJSON("mem")), &c); err != nil || c.Instance != "mem" {
		t.Fatal("写出来的 config.json 读不回来", err)
	}
	return Record{App: "hindsight", Type: TypeCompose, Instance: "mem", Config: c.Config}
}

func TestMemoryList(t *testing.T) {
	m := testMemory()
	got, err := ParseMemory(recordOf(t, m))
	if err != nil || len(got.People) != 2 || got.People[0].Name != "甲's" || got.Rev != memRev || got.Links[0].URL != "http://mem-api:8888" {
		t.Fatalf("名单读不回来：%+v %v", got, err)
	}
	if k := got.KeyLines(); len(k) != 2 || k[0].ID != memA || k[1].Ref != "memory/"+memA+"-00000002" {
		t.Fatalf("换密钥期间应有两把：%+v", k)
	}
	if empty, err := ParseMemory(Record{}); err != nil || empty.Rev != "" || len(empty.People) != 0 {
		t.Fatalf("还没有名单时应是空的：%+v %v", empty, err)
	}
	preview := testMemory()
	preview.People[0].Next = MemorySecretPrefix + "new"
	if _, err := ParseMemory(recordOf(t, preview)); err == nil {
		t.Fatal("预览占位符不能用作实际密钥")
	}
	// 坏的名单要报错，不能当成空名单。
	for name, f := range map[string]func(*Memory){
		"重复已移除的编号":   func(m *Memory) { m.People = append(m.People, m.People[1]) },
		"其他人的密钥":     func(m *Memory) { m.People[0].Key = "memory/" + memB + "-00000001" },
		"其他人的备用密钥":   func(m *Memory) { m.People[0].Next = "memory/" + memB + "-00000002" },
		"新旧密钥相同":     func(m *Memory) { m.People[0].Next = m.People[0].Key },
		"重名":         func(m *Memory) { m.People[1].Name = m.People[0].Name },
		"名字带换行":      func(m *Memory) { m.People[0].Name = "甲\n乙" },
		"编号重复":       func(m *Memory) { m.People[1].ID = memA },
		"编号不合法":      func(m *Memory) { m.People[1].ID = "p1; rm" },
		"引用别的凭据":     func(m *Memory) { m.People[0].Key = "auth/totp/u1" },
		"没有密钥":       func(m *Memory) { m.People[0].Key = "" },
		"移除了还有密钥":    func(m *Memory) { m.People[1].Key = m.People[0].Key },
		"接着不在名单里的人":  func(m *Memory) { m.Links[0].Person = "pffffffff" },
		"接着已经移除的人":   func(m *Memory) { m.Links[0].Person = memB },
		"地址不合法":      func(m *Memory) { m.Links[0].URL = "http://x:1/$(id)" },
		"不在三档里":      func(m *Memory) { m.Links[0].Size = 5 },
		"同一个接了两次":    func(m *Memory) { m.Links = append(m.Links, m.Links[0]) },
		"编号（rev）不合法": func(m *Memory) { m.Rev = "x" },
	} {
		m := testMemory()
		f(m)
		if _, err := ParseMemory(recordOf(t, m)); err == nil {
			t.Errorf("%s：应报错", name)
		}
		if _, err := m.SetKeys("mem", memRev); err == nil {
			t.Errorf("%s：不该渲染出命令", name)
		}
	}
	if _, err := ParseMemory(Record{Config: map[string]string{"model": "x"}}); err == nil {
		t.Error("config.json 里没有名单时应报错")
	}
	for in, ok := range map[string]bool{" 甲 ": true, "": false, "a\nb": false, "a\tb": false, strings.Repeat("长", 20): true, strings.Repeat("长", 21): false, "it's": true} {
		if _, err := MemoryName(in); (err == nil) != ok {
			t.Errorf("名字 %q：%v", in, err)
		}
	}
}

// memoryCommands 是各种操作渲染出来的命令和应该的等级。
func memoryCommands(t *testing.T) map[string]struct {
	cmd  string
	want risk.Level
} {
	t.Helper()
	out := map[string]struct {
		cmd  string
		want risk.Level
	}{}
	add := func(name string, want risk.Level, cmd string, err error) {
		if err != nil {
			t.Fatal(name, err)
		}
		out[name] = struct {
			cmd  string
			want risk.Level
		}{cmd, want}
	}
	m := testMemory()
	c, err := m.SetKeys("mem", memRev)
	add("写密钥", risk.L1, c, err)
	c, err = m.SetKeys("mem", "")
	add("第一次写密钥", risk.L1, c, err)
	none := &Memory{People: []MemoryPerson{}, Links: []MemoryLink{}, Keys: "00000001", Rev: "00000002"}
	c, err = none.SetKeys("mem", memRev)
	add("一个人都没有", risk.L1, c, err)
	c, err = m.Save("mem", memRev, "hermes")
	add("记名单", risk.L1, c, err)
	c, undo, err := MemoryJoin("mem", "hermes")
	add("加入网络", risk.L1, c, err)
	add("退出网络", risk.L1, undo, nil)
	c, err = MemoryConnect("hermes", memA, "http://192.0.2.10:8888", 1000)
	add("接上", risk.L1, c, err)
	c, err = MemoryReconnect("hermes", memA, MemoryLocalURL("mem"), 1000, true)
	add("同机修复", risk.L1, c, err)
	c, err = MemoryReconnect("hermes", memA, "http://192.0.2.10:8888", 1000, false)
	add("跨机修复", risk.L1, c, err)
	c, err = m.SetKeys("mem", memRev, "hermes-a", "hermes-b")
	add("移除多台", risk.L1, c, err)
	c, err = MemoryDisconnect("hermes", memA)
	add("断开", risk.L1, c, err)
	c, err = MemoryDisconnect("hermes", MemoryAnyone)
	add("清掉旧设置", risk.L1, c, err)
	c, err = MemoryResize("hermes", memA, 600)
	add("每轮带多少", risk.L1, c, err)
	c, err = MemoryRetry("mem", memA)
	add("重新整理", risk.L1, c, err)
	c, err = MemoryClear("mem", memRev, memA)
	add("清空", risk.L2, c, err)
	c, err = MemoryStatusCommand("mem")
	add("状态", risk.L0, c, err)
	return out
}

func TestMemoryLevels(t *testing.T) {
	e := risk.New()
	for name, c := range memoryCommands(t) {
		if got := e.Classify(c.cmd).Level; got != c.want {
			t.Errorf("%s：%s，应是 %s", name, got, c.want)
		}
		if regexp.MustCompile(`memory/p[0-9a-f]{8}-`).MatchString(c.cmd) && !strings.Contains(c.cmd, "config.json.new") {
			t.Errorf("%s：命令里不该有密钥的引用", name)
		}
	}
}

// 生成的命令 sh 读得懂，两段 Python 也没有语法错误。
func TestMemorySyntax(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("没有 sh")
	}
	for name, c := range memoryCommands(t) {
		// 带 Hermes 脚本的命令较长，Windows 的部分 sh 会截断 -c 参数。
		// 用标准输入让语法检查读到完整内容，不执行其中任何命令。
		check := exec.Command(sh, "-n")
		check.Stdin = strings.NewReader(c.cmd)
		if out, err := check.CombinedOutput(); err != nil {
			t.Errorf("%s：%v %s", name, err, out)
		}
	}
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("没有 python3")
	}
	for _, src := range []string{memoryHermesPy, memoryRetryPy, memoryProbePy} {
		if out, err := exec.Command(py, "-I", "-c", "import sys; compile(sys.argv[1], 'x', 'exec')", src).CombinedOutput(); err != nil {
			t.Errorf("%v %s", err, out)
		}
	}
}

func TestMemoryBadInput(t *testing.T) {
	bad := func(name string, err error) {
		if err == nil {
			t.Errorf("%s：应报错", name)
		}
	}
	_, err := MemoryConnect("hermes; id", memA, "http://192.0.2.10:8888", 1000)
	bad("实例名", err)
	_, err = MemoryConnect("hermes", "any", "http://192.0.2.10:8888", 1000)
	bad("人", err)
	_, err = MemoryConnect("hermes", memA, "https://192.0.2.10:8888/$(id)", 1000)
	bad("地址", err)
	_, err = MemoryConnect("hermes", memA, "http://192.0.2.10:8888", 999)
	bad("大小", err)
	_, err = MemoryDisconnect("hermes", "' ; id")
	bad("断开的人", err)
	_, err = MemoryResize("hermes", memA, 0)
	bad("每轮带多少", err)
	_, err = MemoryClear("mem", "", memA)
	bad("没有名单时清空", err)
	_, err = MemoryClear("mem", memRev, `x"; DROP DATABASE hindsight; --`)
	bad("清空的人", err)
	_, err = MemoryRetry("mem", "")
	bad("重新整理的人", err)
	_, err = MemoryStatusCommand("../x")
	bad("状态", err)
	_, _, err = MemoryJoin("mem", "x y")
	bad("加入网络", err)
	_, err = testMemory().Save("mem", memRev, "$(id)")
	bad("退出网络", err)
}

// 只写名单的命令真的跑一遍：编号对得上才写，名字里的引号、空格原样写进去。
func TestMemorySaveRuns(t *testing.T) {
	sh, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("没有 bash")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".hostower", "apps", "mem")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	run := func(cmd string) (int, string) {
		// Windows 自带的 bash 通过 WSL 启动，不沿用 Windows 的 HOME 或盘符。
		// 让所用的 shell 自己解析临时目录，测试不能读写用户真正的家目录。
		c := exec.Command(sh, "-s")
		c.Dir = home
		c.Stdin = strings.NewReader("export HOME=\"$PWD\"\n" + cmd + "\n")
		out, _ := c.CombinedOutput()
		return c.ProcessState.ExitCode(), string(out)
	}
	m := testMemory()
	first, _ := m.Save("mem", "", "")
	if code, out := run(first); code != 3 || !strings.Contains(out, "没有这个实例") {
		t.Fatalf("没有实例时应停下：%d %s", code, out)
	}
	os.WriteFile(filepath.Join(dir, "app.json"), []byte("{}"), 0o600)
	if code, out := run(first); code != 0 {
		t.Fatalf("第一次写应成功：%d %s", code, out)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "config.json"))
	if strings.TrimSpace(string(b)) != m.configJSON("mem") {
		t.Fatalf("写进去的不一样：%s", b)
	}
	if code, _ := run(first); code != 3 {
		t.Fatal("已经有名单时，按“还没有”写应停下")
	}
	m2 := m.Clone()
	m2.Rev = "ffffffff"
	stale, _ := m2.Save("mem", "12345678", "")
	if code, out := run(stale); code != 3 || !strings.Contains(out, "别处改过") {
		t.Fatalf("编号对不上应停下：%d %s", code, out)
	}
	next, _ := m2.Save("mem", memRev, "")
	if code, out := run(next); code != 0 {
		t.Fatalf("编号对得上应写进去：%d %s", code, out)
	}
	if code, _ := run(next); code != 3 {
		t.Fatal("同一条命令再跑一次应停下")
	}
}

func TestParseMemoryStatus(t *testing.T) {
	quote := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	state := func(status, health string, logs ...string) string {
		var l []string
		for i, o := range logs {
			l = append(l, `{"Start":"2026-12-24T10:00:0`+string(rune('0'+i))+`Z","End":"2026-12-24T10:00:0`+string(rune('0'+i))+`Z","ExitCode":0,"Output":`+quote(o)+`}`)
		}
		run := "false"
		if status == "running" {
			run = "true"
		}
		return `{"Status":"` + status + `","Running":` + run + `,"Health":{"Status":"` + health + `","FailingStreak":0,"Log":[` + strings.Join(l, ",") + `]}}`
	}
	good := `{"v":1,"keys":"00000001","bytes":99,"people":{"` + memA + `":{"n":12,"last":1700000000,"todo":3,"queue":1,"bad":2,"bytes":50},"evil<script>":{"n":1}}}`
	db := "/mem-db " + state("running", "healthy") + " mem_default \n"
	st := ParseMemoryStatus("mem", "/mem-api "+state("running", "healthy", good)+" hermes_default mem_default \n"+db+"/home/deploy/.hostower/apps/mem/config.json\n")
	if st.State != MemoryOK || st.Keys != "00000001" || !st.KeysRead || !st.HasList || st.Bytes != 99 || len(st.People) != 1 || st.People[memA].N != 12 || st.At.IsZero() ||
		!slices.Equal(st.Networks, []string{"hermes_default", "mem_default"}) {
		t.Fatalf("解析不对：%+v", st)
	}
	// 最近一次没数出来：编号看最新的，数字用上一次的，时间也是上一次的。
	st = ParseMemoryStatus("mem", "/mem-api "+state("running", "healthy", good, `{"v":1,"keys":"00000002"}`)+" mem_default\n"+db)
	if st.Keys != "00000002" || st.People[memA].N != 12 || st.At.Second() != 0 {
		t.Fatalf("应退回上一次的数字：%+v", st)
	}
	for name, c := range map[string]struct{ out, want string }{
		"没有容器":  {"", MemoryMissing},
		"少一个":   {db, MemoryMissing},
		"启动中":   {"/mem-api " + state("running", "starting") + " mem_default\n" + db, MemoryStarting},
		"不正常":   {"/mem-api " + state("running", "unhealthy", "curl: refused") + " mem_default\n" + db, MemoryUnhealthy},
		"停了":    {"/mem-api " + state("exited", "unhealthy") + " mem_default\n" + db, MemoryStopped},
		"反复重启":  {"/mem-api " + state("restarting", "unhealthy") + " mem_default\n" + db, MemoryUnhealthy},
		"数据库停了": {"/mem-api " + state("running", "healthy") + " mem_default\n/mem-db " + state("exited", "") + " mem_default\n", MemoryStopped},
		"乱的输出":  {"/mem-api {not json\n/mem-db nope\n", MemoryMissing},
	} {
		st := ParseMemoryStatus("mem", c.out)
		if st.State != c.want || st.People != nil {
			t.Errorf("%s：%+v", name, st)
		}
	}
}

// 重建容器的命令（更新、改设置）后面把同一台主机上接着的 Hermes 补接回去；别的应用、别的主机上的不加。
func TestMemoryRejoin(t *testing.T) {
	c, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	a, _ := c.Get("hindsight")
	vals, _ := a.Values(nil)
	m := testMemory()
	m.Links = append(m.Links, MemoryLink{Host: "web-2", Instance: "far", Person: memA, URL: "http://192.0.2.10:8888", Size: 600})
	rec := recordOf(t, m)
	rec.Version, rec.Params, rec.Envs = a.Version, vals, []string{"HINDSIGHT_LLM_KEY", "POSTGRES_PASSWORD"}
	list := []Installed{{Record: rec}, {Record: Record{Instance: "hermes", App: "hermes-docker", Type: TypeCompose}}}
	IndexMemoryPeers(list, "web-1")
	rec = list[0].Record
	in, err := a.PlanConfigure(rec, map[string]string{"port": "8889"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(in.Command, "docker network connect hermes_default mem-api") || strings.Contains(in.Command, "far_default") {
		t.Fatalf("应只补接同一台主机上的")
	}
	if got := risk.New().Classify(in.Command).Level; got != risk.L1 {
		t.Fatalf("应是 L1：%s", got)
	}
	rec.Config = nil
	list[0].Record = rec
	IndexMemoryPeers(list, "web-1")
	rec = list[0].Record
	if in, err = a.PlanConfigure(rec, map[string]string{"port": "8889"}, nil); err != nil || strings.Contains(in.Command, "network connect") {
		t.Fatal("没有名单时不该补接", err)
	}
}

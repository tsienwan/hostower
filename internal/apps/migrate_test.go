package apps

import (
	"os"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func hex64(c string) string { return strings.Repeat(c, 64) }

func sampleMigration() *Migration {
	return &Migration{
		Rec:     Record{App: "lumibox", Version: "0.1.5-1", Type: TypeCompose, Instance: "lumibox", Params: map[string]string{"port": "8650"}},
		Compose: "services:\n  lumibox:\n    image: ghcr.io/tsienwan/lumibox:0.1.5\n    volumes:\n      - data:/data\nvolumes:\n  data: {}\n",
		Images: []MigrateImage{{Ref: "ghcr.io/tsienwan/lumibox:0.1.5", ID: "sha256:" + hex64("a"),
			Pull: "ghcr.io/tsienwan/lumibox@sha256:" + hex64("b")}},
		Volumes: []string{"lumibox_data"}, Paths: []string{"db"},
		SrcAddr: "192.0.2.10", SrcPort: 22, SrcUser: "hostower", SrcHostKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIEexampleexampleexampleexampleexampleexample",
		TargetIP: "192.0.2.20", To: "web-2",
	}
}

// 旧主机的检查结果（在真实的 Docker 上跑出来的输出）：每一项挂载都有去向，不会漏。
func TestParseMigrateSource(t *testing.T) {
	out, err := os.ReadFile("testdata/migrate-source.txt")
	if err != nil {
		t.Fatal(err)
	}
	src, err := ParseMigrateSource("demo", string(out))
	if err != nil {
		t.Fatal(err)
	}
	class := map[string]string{}
	for _, m := range src.Mounts {
		class[m.Dest] = m.Class + " " + m.Item
	}
	want := map[string]string{
		"/data":                "item volume:demo_data",
		"/db":                  "item path:db",
		"/note.txt":            "item path:note.txt",
		"/files":               "host ",
		"/anon":                "anon ",
		"/var/run/docker.sock": "system ",
	}
	for dest, w := range want {
		if class[dest] != w {
			t.Errorf("挂载 %s：得到 %q，应为 %q", dest, class[dest], w)
		}
	}
	if len(src.Mounts) != len(want) {
		t.Errorf("挂载应有 %d 项：%+v", len(want), src.Mounts)
	}
	var items []string
	for _, it := range src.Items {
		items = append(items, it.Kind+":"+it.Name)
	}
	if got := strings.Join(items, " "); got != "volume:demo_data path:db path:note.txt" {
		t.Errorf("可迁移的数据：%s", got)
	}
	if strings.Join(src.HostMounts, " ") != "/srv/files" {
		t.Errorf("要提醒的主机路径：%v", src.HostMounts)
	}
	// 写在挂载之外的文件要报出来；挂载点本身、临时目录不算。
	if src.LooseCount != 1 || len(src.Loose) != 1 || src.Loose[0] != "/home/loose.txt" {
		t.Errorf("挂载之外的文件：%d %v", src.LooseCount, src.Loose)
	}
	if len(src.Images) != 1 || src.Images[0].Ref != "busybox:1.36" || !strings.HasPrefix(src.Images[0].Pull, "busybox@sha256:") {
		t.Errorf("镜像：%+v", src.Images)
	}
	if src.Arch != "x86_64" || src.User != "root" || src.IP != "203.0.113.10" || !strings.HasPrefix(src.HostKey, "ssh-ed25519 ") {
		t.Errorf("主机信息：%s %s %s %q", src.Arch, src.User, src.IP, src.HostKey)
	}
	if strings.Contains(src.Compose, "==") || !strings.Contains(src.Compose, "image: busybox:1.36") {
		t.Errorf("compose：%q", src.Compose)
	}
	if _, err := ParseMigrateSource("demo", "== compose\nservices: {}\n"); err == nil {
		t.Error("没跑完的输出应报错")
	}
}

// compose 里写成 external 的数据卷是别的应用的：不算这个应用的数据，备份、恢复和迁移都不能碰它。
func TestExternalVolumeIsNotOurs(t *testing.T) {
	out, err := os.ReadFile("testdata/migrate-source.txt")
	if err != nil {
		t.Fatal(err)
	}
	raw := strings.Replace(string(out), "  data: {}\n", "  data: {}\n  other: {name: lumibox_data, external: true}\n  plain: {external: true}\n", 1)
	raw = strings.Replace(raw, "== mounts\n", "== mounts\n/demo-app-1|volume|lumibox_data|/var/lib/docker/volumes/lumibox_data/_data|/data/offline\n/demo-app-1|volume|plain|/var/lib/docker/volumes/plain/_data|/plain\n", 1)
	src, err := ParseMigrateSource("demo", raw)
	if err != nil {
		t.Fatal(err)
	}
	shared := 0
	for _, m := range src.Mounts {
		if m.Class == "shared" {
			shared++
		}
	}
	if shared != 2 {
		t.Errorf("应认出两个别的应用的数据卷：%+v", src.Mounts)
	}
	for _, it := range src.Items {
		if it.Name == "lumibox_data" || it.Name == "plain" {
			t.Errorf("别的应用的数据卷不能算成可以备份、迁移的数据：%+v", it)
		}
	}
}

// 只挂数据卷一个子目录的应用，迁到新主机时也要先看那边的 Docker 够不够新。
func TestMigrateChecksSubpath(t *testing.T) {
	m := sampleMigration()
	steps, err := m.Steps()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(steps[0].Command, "docker version") {
		t.Error("没用到子目录挂载时不用检查版本")
	}
	m.Compose = "services:\n  a:\n    image: busybox:1.36\n    volumes:\n      - {type: volume, source: data, target: /d, volume: {subpath: offline}}\nvolumes:\n  data: {}\n"
	if steps, err = m.Steps(); err != nil {
		t.Fatal(err)
	}
	guard, write := strings.Index(steps[0].Command, "docker version --format"), strings.Index(steps[0].Command, "mkdir")
	if guard < 0 || write < guard {
		t.Errorf("新主机的准备步骤没有先检查 Docker 的版本：%s", steps[0].Command)
	}
	if v := risk.New().Classify(steps[0].Command); v.Level >= risk.L3 {
		t.Errorf("准备步骤被判为 %s：%+v", v.Level, v.Findings)
	}
}

func TestParseMigrateTarget(t *testing.T) {
	out, err := os.ReadFile("testdata/migrate-target.txt")
	if err != nil {
		t.Fatal(err)
	}
	key := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIEexampleexampleexampleexampleexampleexample"
	tg, err := ParseMigrateTarget(string(out), []string{"/srv/files"}, key)
	if err != nil {
		t.Fatal(err)
	}
	if !tg.Docker || !tg.Compose || !tg.SSH || tg.Exists || tg.Arch != "x86_64" || tg.FreeKB <= 0 || tg.IP != "203.0.113.20" {
		t.Errorf("新主机：%+v", tg)
	}
	if strings.Join(tg.Missing, " ") != "/srv/files" || tg.Reach != "ok" {
		t.Errorf("缺的路径和连通：%v %s", tg.Missing, tg.Reach)
	}
	// 连上了，但对方的主机公钥不是从旧主机直接读到的那一把：不是同一台机器。
	if tg, _ := ParseMigrateTarget(string(out), nil, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOtherotherotherotherotherotherotherotherother"); tg.Reach != "mismatch" {
		t.Errorf("公钥对不上应是 mismatch：%s", tg.Reach)
	}
	if tg, _ := ParseMigrateTarget("== keyscan\n== end\n", nil, key); tg.Reach != "unreachable" {
		t.Errorf("没扫到应是 unreachable：%s", tg.Reach)
	}
	if !SameArch("x86_64", "amd64") || !SameArch("aarch64", "arm64") || SameArch("x86_64", "aarch64") || SameArch("", "") {
		t.Error("架构比较不对")
	}
}

// 检查命令必须是只读的（内核的 Query 只放行 L0）；迁移的每一步和每条回滚都不能到 L3，整个迁移是 L2。
func TestMigrateLevels(t *testing.T) {
	e := risk.New()
	c1, err := MigrateSourceCommand("lumibox", []string{"lumibox", "lumibox-db-1"})
	if err != nil {
		t.Fatal(err)
	}
	c2, err := MigrateTargetCommand("lumibox", []string{"/srv/files", "~/keys/master key"}, "192.0.2.10", 2222)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{c1, c2} {
		if v := e.Classify(c); v.Level != risk.L0 {
			t.Errorf("检查命令应是 L0，得到 %s：%+v", v.Level, v.Findings)
		}
	}
	for _, withData := range []bool{true, false} {
		m := sampleMigration()
		if !withData {
			m.Volumes, m.Paths = nil, nil
		}
		steps, err := m.Steps()
		if err != nil {
			t.Fatal(err)
		}
		max := risk.L0
		for _, s := range steps {
			for _, c := range []string{s.Command, s.Undo} {
				if c == "" {
					continue
				}
				v := e.Classify(c)
				if v.Level >= risk.L3 || v.Level == risk.L0 {
					t.Errorf("“%s”的命令被判为 %s：%+v", s.Title, v.Level, v.Findings)
				}
				max = risk.Max(max, v.Level)
			}
		}
		if max != risk.L2 {
			t.Errorf("整个迁移应是 L2，得到 %s", max)
		}
	}
}

func TestMigrateSteps(t *testing.T) {
	m := sampleMigration()
	m.HasEnv = true
	steps, err := m.Steps()
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, s := range steps {
		order = append(order, s.On)
	}
	if got := strings.Join(order, " "); got != "dst dst src dst src dst dst src dst" {
		t.Fatalf("步骤顺序：%s", got)
	}
	all := ""
	for _, s := range steps {
		all += s.Command + "\n" + s.Undo + "\n"
	}
	// 按摘要拉取，再打上和旧主机一样的标签；启动后核对镜像编号。
	if !strings.Contains(steps[0].Command, "docker pull ghcr.io/tsienwan/lumibox@sha256:"+hex64("b")+" && docker tag ghcr.io/tsienwan/lumibox@sha256:"+hex64("b")+" ghcr.io/tsienwan/lumibox:0.1.5") {
		t.Error("应按摘要拉取镜像")
	}
	if !strings.Contains(steps[6].Command, "'sha256:"+hex64("a")+" '") {
		t.Error("启动后应核对镜像编号")
	}
	// .env 只在新主机的准备那一步从标准输入写入；公钥只从“生成密钥”那一步送到旧主机。
	for i, s := range steps {
		if s.Env != (i == 0) || (s.StdinFrom != 0) != (i == 2) {
			t.Errorf("第 %d 步的标准输入不对：%+v", i+1, s)
		}
	}
	if steps[2].StdinFrom != 2 || !strings.Contains(steps[0].Command, "cat > .env && ") {
		t.Error("标准输入的来源不对")
	}
	// 旧主机上的密钥有限制；停旧应用在试连成功之后；旧主机的数据只读挂载。
	for _, want := range []string{`restrict,from=\"192.0.2.20\",expiry-time=`, `command=\"sh $HOME/.hostower/migrate/lumibox/send\"`, "-v lumibox_data:/m/vol/lumibox_data:ro", "StrictHostKeyChecking=yes"} {
		if !strings.Contains(all, want) {
			t.Errorf("命令里应有 %s", want)
		}
	}
	if !strings.Contains(steps[4].Command, "compose -p lumibox stop") || !strings.Contains(steps[4].Undo, "compose -p lumibox start") {
		t.Error("第 5 步应停旧应用，回滚是重新启动")
	}
	// 旧主机上没有任何删数据的命令：不 down -v、不删应用目录。
	for _, s := range steps {
		if s.On == "src" && (strings.Contains(s.Command+s.Undo, "down") || strings.Contains(s.Command+s.Undo, "rm -rf ~/.hostower/apps")) {
			t.Errorf("旧主机上不应删应用的任何东西：%s", s.Title)
		}
	}
	if !strings.Contains(steps[7].Command, `"movedTo":"web-2"`) || strings.Contains(steps[7].Undo, "movedTo") {
		t.Error("成功后旧主机记下迁到了哪里，回滚时改回去")
	}

	// 不搬数据：没有密钥和 SSH 的步骤。
	m.Volumes, m.Paths = nil, nil
	steps, err = m.Steps()
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 5 {
		t.Fatalf("不搬数据时应是 5 步：%d", len(steps))
	}
	for _, s := range steps {
		if strings.Contains(s.Command, "ssh") || s.StdinFrom != 0 {
			t.Errorf("不搬数据时不应用到 SSH：%s", s.Title)
		}
	}
}

func TestMigrateRejects(t *testing.T) {
	bad := map[string]func(m *Migration){
		"命令行工具":          func(m *Migration) { m.Rec.Type = TypeNpm },
		"没有摘要的镜像":        func(m *Migration) { m.Images[0].Pull = "" },
		"地址里有空格":         func(m *Migration) { m.SrcAddr = "192.0.2.10 -oProxyCommand=x" },
		"账号里有特殊字符":       func(m *Migration) { m.SrcUser = "root;id" },
		"没有主机公钥":         func(m *Migration) { m.SrcHostKey = "" },
		"数据卷名带引号":        func(m *Migration) { m.Volumes = []string{"a'b"} },
		"条目名带斜杠":         func(m *Migration) { m.Paths = []string{"../etc"} },
		"条目是配置文件":        func(m *Migration) { m.Paths = []string{".env"} },
		"compose 里有分隔标记": func(m *Migration) { m.Compose += heredocTag + "\n" },
		"新主机地址不对":        func(m *Migration) { m.TargetIP = "x\" y" },
	}
	for name, f := range bad {
		m := sampleMigration()
		f(m)
		if _, err := m.Steps(); err == nil {
			t.Errorf("%s：应被拒绝", name)
		}
	}
}

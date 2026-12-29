package apps

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/kernel/risk"
	"gopkg.in/yaml.v3"
)

func TestAlephBrowserInstall(t *testing.T) {
	a, _ := catalog(t).Get("aleph")
	if _, err := a.Values(map[string]string{"creator_browser": "yes"}); err == nil {
		t.Fatal("只允许开关的两个值")
	}
	for _, state := range []string{"", "off", "on"} {
		input := map[string]string{}
		if state != "" {
			input["creator_browser"] = state
		}
		values, err := a.Values(input)
		if err != nil {
			t.Fatal(err)
		}
		p, err := a.PlanInstall("home", values, map[string]string{"key": "test-key"}, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := risk.New().Classify(p.Command); got.Level != risk.L1 {
			t.Fatalf("安装判级异常：%s", got.Level)
		}
		rec := Record{App: a.Name, Instance: "home", Type: a.Type, Version: a.Version, Params: values, Envs: []string{"ALEPH_KEY"}}
		images := a.ImagesFor(rec)
		if !strings.Contains(p.Compose, `container_name: "home"`) || strings.Contains(p.Command, "test-key") ||
			!strings.Contains(p.Command, "docker compose version </dev/null") || !strings.Contains(p.Command, alephKeyGuard) {
			t.Fatal("主容器名称或密钥处理不正确")
		}
		guide, err := a.GuideFor(rec)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(fmt.Sprint(guide.Steps), "VPS 浏览器") != (state == "on") {
			t.Fatal("登录指引没有跟着开关走")
		}
		if state != "on" {
			if len(images) != 1 || strings.Contains(p.Compose, "creator-") || strings.Contains(p.Compose, "BROWSER_SOCKET") || strings.Contains(p.Command, creatorPolicy) {
				t.Fatal("关闭时不应部署或检查浏览器")
			}
			continue
		}
		var doc struct {
			Services map[string]struct {
				Image, User              string
				Environment              map[string]string
				Ports, Volumes, Networks []string
				ReadOnly                 bool     `yaml:"read_only"`
				Security                 []string `yaml:"security_opt"`
				Dropped                  []string `yaml:"cap_drop"`
				Healthcheck              struct{ Test []string }
			}
		}
		if err := yaml.Unmarshal([]byte(p.Compose), &doc); err != nil {
			t.Fatal(err)
		}
		main, b := doc.Services["aleph"], doc.Services["creator-browser"]
		if len(doc.Services) != 2 || len(images) != 2 || !slices.Contains(images, b.Image) || !strings.HasPrefix(b.Image, "ghcr.io/tsienwan/hostower:aleph-browser-"+strings.TrimPrefix(main.Image, "ghcr.io/tsienwan/aleph:")+"-") || strings.Contains(p.Compose, "build:") {
			t.Fatal("启用时应使用独立的预构建镜像")
		}
		if check, commit := strings.Index(p.Command, "--wait-timeout 90 creator-browser"), strings.Index(p.Command, "mv -f app.json.pending app.json"); check < 0 || check >= commit ||
			!strings.Contains(p.Command, "docker compose -p home down </dev/null") || strings.Contains(p.Command, "down -v") {
			t.Fatal("首次启用失败应撤回本次安装，不留错误的安装记录或删除数据")
		}
		if main.Environment["ALEPH_BROWSER_SOCKET"] != "/run/aleph-browser/control.sock" ||
			!slices.Equal(main.Volumes, []string{"data:/data", "creator-bridge:/run/aleph-browser"}) ||
			!slices.Equal(b.Volumes, []string{"creator-bridge:/run/aleph-browser", "creator-profiles:/profile"}) ||
			len(b.Ports) != 0 || len(b.Environment) != 0 || !slices.Equal(b.Networks, []string{"creator-egress"}) {
			t.Fatal("浏览器只能和主服务共享通信卷，不能暴露端口或继承密钥")
		}
		if !b.ReadOnly || b.User != "65534:65534" || !slices.Contains(b.Dropped, "ALL") ||
			!slices.Contains(b.Security, "no-new-privileges:true") || !slices.Contains(b.Security, "seccomp=./"+creatorPolicy) ||
			!strings.Contains(strings.Join(b.Healthcheck.Test, " "), "about:blank") || strings.Contains(p.Compose, "--no-sandbox") {
			t.Fatal("缺少沙箱、权限限制或实际启动检查")
		}
		next, err := a.PlanUpdate(rec, "")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(next.Command, writeCreatorPolicy(rec)) || risk.New().Classify(next.Command).Level != risk.L1 ||
			!strings.Contains(next.Command, "|| { docker compose -p home up -d --wait") {
			t.Fatal("日常更新应保留浏览器，且不新增删除操作")
		}
	}
}

func TestAlephBrowserExisting(t *testing.T) {
	a, _ := catalog(t).Get("aleph")
	b, old, _ := bindingFixture(t)
	old.Version = "0.25.1-1"
	old.Tags = map[string]string{"ghcr.io/tsienwan/aleph": "0.36.0"}
	for _, binding := range []*HermesBinding{nil, &b} {
		old.Binding = binding
		p, err := a.PlanConfigure(old, map[string]string{"creator_browser": "on"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if first, start := strings.Index(p.Command, alephKeyGuard), strings.Index(p.Command, "ab_active=1"); first < 0 || first >= start {
			t.Fatal("必须在切换之前检查原口令")
		}
		if !strings.Contains(p.Compose, "aleph:0.36.0") || len(p.Secrets) != 0 || strings.Contains(p.Command, "cat > .env") ||
			!strings.Contains(p.Command, "--wait-timeout 90 creator-browser") || !strings.Contains(p.Command, "ab_restore") ||
			!strings.Contains(p.Command, "rm -sf creator-browser") || strings.Contains(p.Command, "--remove-orphans") {
			t.Fatal("切换不应降级、重写原口令或批量清除容器")
		}
		if binding != nil && (!strings.Contains(p.Compose, b.network()) || !strings.Contains(p.Compose, "creator-egress") || p.BindingRecord == nil || p.BindingRecord.Binding != binding) {
			t.Fatal("浏览器出站网络与绑定专网应当共存")
		}
		next := old
		next.Version = a.Version
		next.Params = map[string]string{"port": "8660", "creator_browser": "on"}
		if binding == nil {
			linked, err := a.PlanBinding(next, &b)
			if err != nil || !strings.Contains(linked.Command, "--no-deps aleph") {
				t.Fatalf("绑定助手不应重启浏览器：%v", err)
			}
		}
		off, err := a.PlanConfigure(next, map[string]string{"creator_browser": "off"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(off.Compose, "creator-") || !strings.Contains(off.Command, "-f compose.yaml.prev rm -sf creator-browser") ||
			strings.Contains(off.Command, "volume rm") || strings.Contains(off.Command, "--remove-orphans") {
			t.Fatal("关闭只能移除浏览器服务并保留登录数据")
		}
	}
	old.Binding = nil
	undo, err := PlanAction(old, "", ActPurge)
	if err != nil || !strings.Contains(undo, "creator-profiles") || !strings.Contains(undo, "com.docker.compose.volume=") || risk.New().Classify(undo).Level != risk.L2 {
		t.Fatal("关闭后彻底卸载仍要核对并删除登录卷")
	}
}

func TestAlephBrowserOffUpdate(t *testing.T) {
	a, _ := catalog(t).Get("aleph")
	_, old, _ := bindingFixture(t)
	old.Binding = nil
	old.Version = "0.25.1-1"
	delete(old.Params, "creator_browser")
	update, err := a.PlanUpdate(old, "")
	if err != nil {
		t.Fatal(err)
	}
	change, err := a.PlanConfigure(old, map[string]string{"port": "8661"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []*Install{update, change} {
		if !strings.Contains(p.Command, bindingLock+bindingUnchanged(old)+alephKeyGuard) || strings.Contains(p.Command, creatorPolicy) ||
			!strings.Contains(p.Command, "mv -f app.json.pending app.json") || !strings.Contains(p.Command, "--wait-timeout 90") {
			t.Fatal("未启用浏览器的旧实例也必须先核对审批版本和原口令，探活成功才更新记录")
		}
	}
	repair, err := a.PlanConfigure(old, nil, map[string]string{"key": "saved-key"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(repair.Command, "cat > .env.pending") || !strings.Contains(repair.Command, ".env.prev") ||
		!strings.Contains(repair.Command, "ab_restore") || strings.Contains(repair.Command, creatorPolicy) {
		t.Fatal("重选口令需要暂存、校验和失败回退")
	}
}

func TestAlephBrowserPolicy(t *testing.T) {
	dir := t.TempDir()
	rec := Record{App: "aleph", Params: map[string]string{"creator_browser": "on"}}
	if !json.Valid([]byte(creatorSeccomp)) {
		t.Fatal("沙箱策略不是有效 JSON")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("本机没有 sh")
	}
	cmd := exec.Command("sh", "-c", "umask 077 && "+writeCreatorPolicy(rec)+"cat")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader("stdin-check")
	if out, err := cmd.CombinedOutput(); err != nil || string(out) != "stdin-check" {
		t.Fatalf("策略落盘或标准输入异常：%v %s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(dir, creatorPolicy))
	want := strings.ReplaceAll(creatorSeccomp, "\r\n", "\n")
	if err != nil || string(data) != want || !strings.Contains(writeCreatorPolicy(rec), fmt.Sprintf("%x", sha256.Sum256(data))) {
		t.Fatal("策略文件和审批内容不一致")
	}
}

func TestAlephBrowserData(t *testing.T) {
	a, _ := catalog(t).Get("aleph")
	rec := Record{App: a.Name, Instance: "home", Type: a.Type, Params: map[string]string{"creator_browser": "on"}, Version: a.Version}
	v, err := a.Values(rec.Params)
	if err != nil {
		t.Fatal(err)
	}
	body, err := a.render(v, rec.Instance)
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string][]string{
		"compose":          {body},
		"entries":          {creatorPolicy, creatorPolicy + ".pending", "compose.yaml", "app.json"},
		"mounts":           {"/home|volume|home_data|/vol/data|/data", "/home|volume|home_creator-bridge|/vol/bridge|/run/aleph-browser"},
		"creator profiles": {"else_creator-profiles", "home_creator-profiles"},
	}
	// 开关关闭后可能没有挂载，或者两个容器同时使用通信卷。
	for _, mounted := range []bool{false, true} {
		if mounted {
			parts["mounts"] = append(parts["mounts"], "/home-creator-browser|volume|home_creator-bridge|/vol/bridge|/run/aleph-browser", "/home-creator-browser|volume|home_creator-profiles|/vol/profile|/profile")
		}
		x, err := parseAppData("home", parts)
		if err != nil || len(x.Items) != 2 || x.Items[0].Name != "home_data" || x.Items[1].Name != "home_creator-profiles" {
			t.Fatalf("备份应包含数据和登录卷，不含套接字、临时素材或内置策略：%v %v", x, err)
		}
	}
	parts["compose"] = []string{"services:\n  example:\n    image: example/app:1"}
	other, err := parseAppData("home", parts)
	if err != nil || !slices.ContainsFunc(other.Items, func(item MigrateItem) bool { return item.Name == creatorPolicy }) {
		t.Fatalf("不应忽略其他应用的同名文件：%v %v", other, err)
	}
	m := sampleMigration()
	m.Rec = rec
	m.Compose = body
	m.Volumes = []string{"home_data", "home_creator-profiles"}
	m.Paths = nil
	steps, err := m.Steps()
	if err != nil || !strings.Contains(steps[0].Command, writeCreatorPolicy(rec)) {
		t.Fatalf("迁移时未预先写入沙箱策略：%v", err)
	}
	prev := rec
	prev.Params = map[string]string{"creator_browser": "off"}
	v, _ = a.Values(prev.Params)
	off, err := a.render(v, prev.Instance)
	if err != nil {
		t.Fatal(err)
	}
	m.Rec, m.Compose = prev, off
	steps, err = m.Steps()
	if err != nil || !strings.Contains(steps[0].Command, "com.docker.compose.volume=creator-profiles home_creator-profiles") || strings.Contains(steps[0].Command, creatorPolicy) {
		t.Fatalf("迁移已关闭的浏览器应保留登录卷所属项目：%v", err)
	}
	r := AppRestore{Rec: prev, Compose: off, OldCompose: body, At: time.Date(2026, 12, 22, 1, 2, 3, 0, time.UTC),
		Backup: AppBackup{Name: "20261221T033000Z", Items: []string{"volume:home_data"}, Record: &rec}}
	steps, err = r.Steps()
	if err != nil || !slices.ContainsFunc(steps, func(step MigrateStep) bool { return strings.Contains(step.Command, writeCreatorPolicy(rec)) }) {
		t.Fatalf("恢复到启用浏览器的配置时必须重建策略：%v", err)
	}
	if strings.Contains(steps[0].Command, "docker volume create") {
		t.Fatal("只恢复主数据时不应额外创建登录卷")
	}
	last := steps[len(steps)-1]
	if strings.Contains(last.Command, "--remove-orphans") || !strings.Contains(last.Undo, "rm -sf creator-browser") {
		t.Fatal("恢复启用失败时只清理浏览器")
	}
	r.Backup.Items = append(r.Backup.Items, "volume:home_creator-profiles")
	for _, text := range []string{body, ""} {
		r.OldCompose = text
		steps, err = r.Steps()
		if err != nil || !strings.Contains(steps[0].Command, ensureCreatorProfile("home")) ||
			!strings.Contains(steps[0].Command, "grep -qxF -- home_creator-profiles") {
			t.Fatalf("挂载备份快照前应当先确认登录卷归属：%v", err)
		}
	}
	r.Rec, r.Compose, r.OldCompose, r.Backup.Record = rec, body, off, &prev
	steps, err = r.Steps()
	if err != nil || !strings.Contains(steps[2].Command, "rm -sf creator-browser") ||
		strings.Contains(steps[len(steps)-1].Command, "--remove-orphans") {
		t.Fatalf("切回旧版本时应按原清单定点清理浏览器：%v", err)
	}
}

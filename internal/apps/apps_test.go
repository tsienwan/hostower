package apps

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func catalog(t *testing.T) *Catalog {
	t.Helper()
	c, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.List()) < 8 {
		t.Fatalf("内置应用只有 %d 个", len(c.List()))
	}
	return c
}

// 每个内置应用按默认参数生成的安装、卸载命令，交给真正的判级引擎判级：等级必须符合预期。
func TestBuiltinLevels(t *testing.T) {
	c := catalog(t)
	e := risk.New()
	want := map[string]risk.Level{"portainer": risk.L2, "3x-ui": risk.L2}
	for _, a := range c.List() {
		values, err := a.Values(nil)
		if err != nil {
			t.Fatalf("%s：%v", a.Name, err)
		}
		secrets := map[string]string{}
		for _, p := range a.Params {
			if p.Type == "secret" {
				secrets[p.Name] = a.Name + "-" + p.Name
			}
		}
		in, err := a.PlanInstall(a.Name, values, secrets, "")
		if err != nil {
			t.Fatalf("%s：%v", a.Name, err)
		}
		lvl := risk.L1
		if w, ok := want[a.Name]; ok {
			lvl = w
		}
		if got := e.Classify(in.Command); got.Level != lvl {
			t.Errorf("%s 的安装命令：期望 %s，得到 %s：%+v", a.Name, lvl, got.Level, got.Findings)
		}
		if (len(a.Permissions()) > 0) != (lvl == risk.L2) {
			t.Errorf("%s：目录页展示的权限和判级不一致：%+v", a.Name, a.Permissions())
		}
		rec := Record{App: a.Name, Type: a.Type, Instance: a.Name, Bins: a.Bins(), Params: values}
		pkg := ""
		if a.Npm != nil {
			pkg = a.Npm.Package
		}
		un, err := PlanAction(rec, pkg, ActUninstall)
		if a.OwnUninstall() {
			un, err = a.PlanUninstall(rec)
		}
		if err != nil {
			t.Fatalf("%s：%v", a.Name, err)
		}
		if got := e.Classify(un).Level; got != risk.L1 {
			t.Errorf("%s 的卸载命令应是 L1，得到 %s", a.Name, got)
		}
		if a.Type == TypeCompose {
			for _, act := range []string{ActStart, ActStop, ActRestart} {
				cmd, _ := PlanAction(rec, "", act)
				if got := e.Classify(cmd).Level; got != risk.L1 {
					t.Errorf("%s %s 应是 L1，得到 %s", a.Name, act, got)
				}
			}
			cmd, _ := PlanAction(rec, "", ActPurge)
			if got := e.Classify(cmd).Level; got != risk.L2 {
				t.Errorf("%s 连数据删除应是 L2，得到 %s", a.Name, got)
			}
			// 数据卷还被别的应用挂着时删不掉，docker compose 却不报错：要先看清楚，再动手。
			if used, down := strings.Index(cmd, "--filter volume="), strings.Index(cmd, " down -v"); used < 0 || used > down {
				t.Errorf("%s 删数据之前没有先看数据卷还有没有别人在用：%s", a.Name, cmd)
			}
			// 连备份一起删：只卸载、留着数据时也是 L2。
			drop, err := BackupsDropCommand(rec.Instance)
			if err != nil || !strings.HasSuffix(drop, "/app-backups/"+rec.Instance) {
				t.Fatalf("%s：%q %v", a.Name, drop, err)
			}
			for _, c := range []string{un, cmd} {
				if got := e.Classify(c + " && " + drop).Level; got != risk.L2 {
					t.Errorf("%s 连备份删除应是 L2，得到 %s", a.Name, got)
				}
			}
		}
	}
	if got := e.Classify(ListCommand).Level; got != risk.L0 {
		t.Errorf("已安装列表的查询必须是 L0，得到 %s", got)
	}
}

func TestRender(t *testing.T) {
	c := catalog(t)
	a, _ := c.Get("redis")
	values, err := a.Values(map[string]string{"port": "6380", "bind": "0.0.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	in, err := a.PlanInstall("cache", values, map[string]string{"password": "redis-pass"}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`0.0.0.0:6380:6379`, `com.hostower.app: "cache"`, `container_name: "cache"`, `${REDIS_PASSWORD}`} {
		if !strings.Contains(in.Compose, s) {
			t.Errorf("compose 里缺少 %q：\n%s", s, in.Compose)
		}
	}
	if in.Secrets["REDIS_PASSWORD"] != "redis-pass" || !strings.Contains(in.Command, "cat > .env") || !strings.Contains(in.Command, "-p cache up -d") {
		t.Errorf("命令或密钥不对：%v\n%s", in.Secrets, in.Command)
	}
	if _, err := a.Values(map[string]string{"port": "70000"}); err == nil {
		t.Error("端口越界应被拒绝")
	}
	if _, err := a.Values(map[string]string{"bind": "192.0.2.1"}); err == nil {
		t.Error("不在选项里的值应被拒绝")
	}
	if _, err := a.PlanInstall("cache", values, nil, ""); err == nil {
		t.Error("没选密钥应被拒绝")
	}
	if _, err := a.PlanInstall("../x", values, map[string]string{"password": "p"}, ""); err == nil {
		t.Error("不合法的实例名应被拒绝")
	}
	pg, _ := c.Get("postgres")
	if _, err := pg.Values(map[string]string{"database": "a'; rm -rf /"}); err == nil {
		t.Error("不符合格式的字符串参数应被拒绝")
	}
	cx, _ := c.Get("codex")
	if _, err := cx.PlanInstall("codex", nil, nil, "1.0.0; reboot"); err == nil {
		t.Error("不合法的版本号应被拒绝")
	}
	in, err = cx.PlanInstall("codex", nil, nil, "latest")
	if err != nil || !strings.Contains(in.Command, "@openai/codex@latest ") {
		t.Errorf("换版本失败：%v %s", err, in.Command)
	}
}

func TestParseRejects(t *testing.T) {
	head := "apiVersion: hostower/v1\nkind: App\nname: demo\nversion: \"1\"\ntitle: Demo\ncategory: 运维\nicon: box\nsummary: x\ntype: compose\n"
	for name, body := range map[string]string{
		"隐含 latest":   "compose: |\n  services:\n    a:\n      image: nginx\n",
		"明写 latest":   "compose: |\n  services:\n    a:\n      image: nginx:latest\n",
		"现场构建":        "compose: |\n  services:\n    a:\n      build: .\n      image: x:1\n",
		"自带 labels":   "compose: |\n  services:\n    a:\n      image: x:1\n      labels: {a: b}\n",
		"未知字段":        "unknown: 1\ncompose: |\n  services:\n    a:\n      image: x:1\n",
		"字符串参数没有格式":   "params:\n  - {name: p, title: P, type: string}\ncompose: |\n  services:\n    a:\n      image: x:1\n",
		"可选参数有默认值":    "params:\n  - {name: p, title: P, type: string, pattern: x, optional: true, default: x}\ncompose: |\n  services:\n    a:\n      image: x:1\n",
		"可选的端口":       "params:\n  - {name: p, title: P, type: port, optional: true}\ncompose: |\n  services:\n    a:\n      image: x:1\n",
		"密钥有默认值":      "params:\n  - {name: p, title: P, type: secret, env: P, default: x}\ncompose: |\n  services:\n    a:\n      image: x:1\n",
		"可选密钥没写缺省值":   "params:\n  - {name: p, title: P, type: secret, env: PW, optional: true}\ncompose: |\n  services:\n    a:\n      image: x:1\n      environment: {A: \"${PW}\"}\n",
		"when 指向不存在的": "params:\n  - {name: p, title: P, type: port, default: \"80\", when: web=on}\ncompose: |\n  services:\n    a:\n      image: x:1\n",
		"when 不是选项":   "params:\n  - {name: web, title: W, type: enum, options: [a, b], default: a}\n  - {name: p, title: P, type: port, default: \"80\", when: web=on}\ncompose: |\n  services:\n    a:\n      image: x:1\n",
		"模板引用未知参数":    "compose: |\n  services:\n    a:\n      image: x:{{ .nope }}\n",
	} {
		if _, err := Parse([]byte(head + body)); err == nil {
			t.Errorf("%s：应被拒绝", name)
		}
	}
}

func TestParseList(t *testing.T) {
	out := `{"app":"redis","version":"7.4-1","type":"compose","instance":"cache","params":{"port":"6379"}}
{"app":"codex","version":"0.169.0","type":"npm","instance":"codex","bins":["codex"]}
not json
---
cache	cache-redis-1	running	Up 2 hours	127.0.0.1:6379->6379/tcp
ghost	ghost-1	exited	Exited (0)
`
	list := ParseList(out)
	if len(list) != 2 || list[0].Instance != "cache" || len(list[0].Containers) != 1 || list[0].Containers[0].State != "running" || list[1].Type != TypeNpm {
		t.Fatalf("解析结果不对：%+v", list)
	}
	if got := ParseList("---\n"); len(got) != 0 {
		t.Fatalf("空列表解析出了 %d 项", len(got))
	}
}

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"0.169.0", "0.168.9", 1}, {"0.169.0", "0.169.0", 0}, {"1.10.0", "1.9.9", 1},
		{"0.2.2-rc.1", "0.2.2", -1}, {"0.2.2-rc.2", "0.2.2-rc.1", 1}, {"0.2.3-rc.1", "0.2.2", 1},
		{"7.4-2", "7.4-1", 1}, {"17-1", "16-3", 1}, {"lts-2", "lts-1", 1}, {"2.1.326", "2.1.400", -1},
	} {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%s, %s) = %d，期望 %d", c.a, c.b, got, c.want)
		}
	}
}

func TestUpdate(t *testing.T) {
	c := catalog(t)
	e := risk.New()
	r, _ := c.Get("redis")
	rec := Record{App: "redis", Type: TypeCompose, Instance: "cache", Version: "7.4-0", Params: map[string]string{"port": "6380", "bind": "127.0.0.1"}, Envs: []string{"REDIS_PASSWORD"}}
	up, err := r.PlanUpdate(rec, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(up.Compose, "127.0.0.1:6380:6379") || strings.Contains(up.Command, "cat > .env") || !strings.Contains(up.Command, "-p cache pull && docker compose -p cache up -d") {
		t.Errorf("更新要沿用参数、不动 .env、先拉取再重建：\n%s", up.Command)
	}
	if got := e.Classify(up.Command).Level; got != risk.L1 {
		t.Errorf("更新 redis 应是 L1，得到 %s", got)
	}
	rec.Envs = nil
	if _, err := r.PlanUpdate(rec, ""); err == nil {
		t.Error("主机上没有需要的密钥时应要求重新安装")
	}
	x, _ := c.Get("3x-ui")
	up, err = x.PlanUpdate(Record{App: "3x-ui", Type: TypeCompose, Instance: "3x-ui"}, "")
	if err != nil || e.Classify(up.Command).Level != risk.L2 {
		t.Errorf("更新 3x-ui 也要按内容判成 L2：%v", err)
	}
	cx, _ := c.Get("codex")
	up, err = cx.PlanUpdate(Record{App: "codex", Type: TypeNpm, Instance: "codex"}, "0.200.0")
	if err != nil || !strings.Contains(up.Command, "@openai/codex@0.200.0") {
		t.Errorf("命令行工具更新到指定版本失败：%v", err)
	}
	logos := 0
	for _, a := range c.List() {
		if a.Logo != "" {
			logos++
		}
	}
	if logos < 7 {
		t.Errorf("只有 %d 个应用有官方图标", logos)
	}
}

func TestCheckSVG(t *testing.T) {
	for _, bad := range []string{`<svg onload="x"><script>alert(1)</script></svg>`, `<svg ><a href="https://example.com"/></svg>`, `<svg ><foreignObject/></svg>`, `<html></html>`} {
		if checkSVG([]byte(bad)) == nil {
			t.Errorf("应拒绝 %q", bad)
		}
	}
}

func TestConfigure(t *testing.T) {
	c := catalog(t)
	e := risk.New()
	r, _ := c.Get("redis")
	rec := Record{App: "redis", Type: TypeCompose, Instance: "cache", Version: r.Version, Params: map[string]string{"port": "6379", "bind": "127.0.0.1"}, Envs: []string{"REDIS_PASSWORD"}}
	// 只改端口：密钥不动，不拉取镜像（版本没变），重建生效。
	in, err := r.PlanConfigure(rec, map[string]string{"port": "6390"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(in.Compose, "127.0.0.1:6390:6379") || strings.Contains(in.Command, "cat > .env") || strings.Contains(in.Command, " pull ") ||
		!strings.Contains(in.Command, "-p cache up -d\n") || !strings.Contains(in.Command, `"port":"6390"`) {
		t.Errorf("改端口的命令不对：\n%s", in.Command)
	}
	if got := e.Classify(in.Command).Level; got != risk.L1 {
		t.Errorf("改设置应是 L1，得到 %s", got)
	}
	// 换密钥：重写 .env。
	in, err = r.PlanConfigure(rec, nil, map[string]string{"password": "new-pass"})
	if err != nil || in.Secrets["REDIS_PASSWORD"] != "new-pass" || !strings.Contains(in.Command, "cat > .env && ") {
		t.Errorf("换密钥不对：%v %+v", err, in)
	}
	// 不合法的参数照样拒绝。
	if _, err := r.PlanConfigure(rec, map[string]string{"port": "99999"}, nil); err == nil {
		t.Error("越界端口应被拒绝")
	}
	// 实例版本比目录旧：改设置时顺带拉取新镜像。
	rec.Version = "7.4-0"
	if in, _ := r.PlanConfigure(rec, nil, nil); !strings.Contains(in.Command, "-p cache pull && ") {
		t.Errorf("版本较旧时应先拉取：\n%s", in.Command)
	}
	cx, _ := c.Get("codex")
	if _, err := cx.PlanConfigure(Record{App: "codex", Type: TypeNpm, Instance: "codex"}, nil, nil); err == nil {
		t.Error("命令行工具没有这种设置")
	}
}

func TestUpgradeBlocked(t *testing.T) {
	c := catalog(t)
	pg, _ := c.Get("postgres")
	old := Record{App: "postgres", Type: TypeCompose, Instance: "db", Version: "17-1", Params: map[string]string{"port": "5432", "bind": "127.0.0.1", "database": "app"}, Envs: []string{"POSTGRES_PASSWORD"}}
	if !pg.UpgradeBlocked("17-1") || !pg.UpgradeBlocked("18-1") || pg.UpgradeBlocked(pg.Version) {
		t.Fatal("PostgreSQL 17 和 18 不能原地升级到 19")
	}
	if _, err := pg.PlanUpdate(old, ""); err == nil {
		t.Error("PostgreSQL 17 的实例不应能一键更新")
	}
	if _, err := pg.PlanConfigure(old, map[string]string{"port": "5433"}, nil); err == nil {
		t.Error("PostgreSQL 17 的实例改设置会换成 19 的镜像，应拒绝")
	}
	k, _ := c.Get("uptime-kuma")
	if k.UpgradeBlocked("1-1") || k.Upgrade == nil || k.Upgrade.Note == "" {
		t.Error("Uptime Kuma 1 → 2 可以原地升级，并带提示")
	}
}

func TestParseListDigests(t *testing.T) {
	out := "{\"app\":\"uptime-kuma\",\"version\":\"2-1\",\"type\":\"compose\",\"instance\":\"kuma\"}\n---\nkuma\tkuma-kuma-1\trunning\tUp 2 hours\t\n---\nlouislam/uptime-kuma:2\tsha256:abc\n<none>:<none>\t<none>\nredis:8-alpine\tsha256:def\n"
	l, d := ParseListDigests(out)
	if len(l) != 1 || len(l[0].Containers) != 1 || d["louislam/uptime-kuma:2"] != "sha256:abc" || d["redis:8-alpine"] != "sha256:def" || len(d) != 2 {
		t.Fatalf("三段输出解析不对：%+v %v", l, d)
	}
	// 没有容器那一段也要能解析。
	if l, d := ParseListDigests("---\n---\nx:1\tsha256:1\n"); len(l) != 0 || d["x:1"] != "sha256:1" {
		t.Fatalf("空列表解析不对：%+v %v", l, d)
	}
}

// 多个服务时容器名是“实例名-服务名”，不会出现 compose 默认的“项目名-服务名-序号”。
func TestRenderContainerNames(t *testing.T) {
	a := &App{Name: "demo", Type: TypeCompose, Compose: "services:\n  web:\n    image: example/web:1.0\n  db:\n    image: example/db:1.0\n"}
	s, err := a.render(nil, "shop")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{`container_name: "shop-web"`, `container_name: "shop-db"`} {
		if !strings.Contains(s, w) {
			t.Errorf("缺少 %q：\n%s", w, s)
		}
	}
}

// 上手指南：每个内置应用都要有；“读取初始账号”的命令交给真正的判级引擎，必须是只读的 L0。
func TestGuides(t *testing.T) {
	// 没有网页的容器应用：数据库和代理，用连接地址，不用访问入口。Hindsight 在“已安装”的“记忆”里管。
	noPage := map[string]bool{"postgres": true, "mariadb": true, "redis": true, "socks5-proxy": true, "hindsight": true, SearchAdapter: true}
	c := catalog(t)
	e := risk.New()
	for _, a := range c.List() {
		if a.Guide == nil {
			t.Errorf("%s 没有上手指南", a.Name)
			continue
		}
		values, err := a.Values(nil)
		if err != nil {
			t.Fatalf("%s：%v", a.Name, err)
		}
		rec := Record{App: a.Name, Type: a.Type, Instance: a.Name, Params: values}
		g, err := a.GuideFor(rec)
		if err != nil || g == nil {
			t.Fatalf("%s 的上手指南渲染不出来：%v", a.Name, err)
		}
		texts := append([]string{g.Account}, g.Steps...)
		if g.Reveal != nil {
			texts = append(texts, g.Reveal.Hint)
		}
		for _, s := range texts {
			if strings.Contains(s, "{{") || strings.Count(s, "`")%2 != 0 {
				t.Errorf("%s 的上手指南里还有没填的参数或者反引号没配对：%s", a.Name, s)
			}
		}
		if a.Type == TypeCompose && !noPage[a.Name] && len(g.Open) == 0 {
			t.Errorf("%s 是带页面的容器应用，上手指南里要有访问入口", a.Name)
		}
		if a.Guide.Reveal == nil {
			continue
		}
		cmd, err := a.RevealCommand(rec)
		if err != nil {
			t.Fatalf("%s：%v", a.Name, err)
		}
		if v := e.Classify(cmd); v.Level != risk.L0 {
			t.Errorf("%s 读取初始账号的命令被判为 %s，页面上会查不出来：%s", a.Name, v.Level, cmd)
		}
	}
}

// 主机上记的参数不直接信：渲染指南和读取命令之前重新校验，夹带命令的值渲染不出来。
func TestGuideRejectsBadParams(t *testing.T) {
	c := catalog(t)
	a, _ := c.Get("uptime-kuma")
	bad := Record{App: a.Name, Type: a.Type, Instance: a.Name, Params: map[string]string{"bind": "0.0.0.0", "port": "80; reboot"}}
	if g, err := a.GuideFor(bad); err == nil {
		t.Errorf("不合法的端口应该被拒绝，得到 %+v", g)
	}
	x, _ := c.Get("3x-ui")
	if _, err := x.RevealCommand(Record{App: x.Name, Type: x.Type, Instance: "x; reboot"}); err == nil {
		t.Error("不合法的实例名应该被拒绝")
	}
	g, err := a.GuideFor(Record{App: a.Name, Type: a.Type, Instance: "kuma", Params: map[string]string{"bind": "127.0.0.1", "port": "3001"}})
	if err != nil || len(g.Open) != 1 || !g.Open[0].Local || g.Open[0].Port != "3001" {
		t.Errorf("只在本机监听的入口要标出来：%+v %v", g, err)
	}
}

// Lumibox 的对外地址和主密钥文件都可以不填：不填时不挂文件、地址留空；填了要合格式，夹带别的内容的值渲染不出来。
func TestLumiboxOptionalParams(t *testing.T) {
	a, _ := catalog(t).Get("lumibox")
	v, err := a.Values(nil)
	if err != nil || v["public_url"] != "" || v["master_key_file"] != "" {
		t.Fatalf("默认值不对：%v %v", v, err)
	}
	s, err := a.render(v, "lumibox")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, `LUMIBOX_PUBLIC_URL: ""`) || strings.Contains(s, "MASTER_KEY") || strings.Contains(s, "/run/secrets") || strings.Contains(s, "TRUSTED_PROXIES") {
		t.Errorf("不填时不该写进去：\n%s", s)
	}
	v, err = a.Values(map[string]string{"public_url": "https://files.example.com", "master_key_file": "/srv/lumibox/master.key", "trusted_proxies": "192.0.2.0/24"})
	if err != nil {
		t.Fatal(err)
	}
	s, err = a.render(v, "lumibox")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{`LUMIBOX_PUBLIC_URL: "https://files.example.com"`, "LUMIBOX_MASTER_KEY_FILE: /run/secrets/lumibox_master_key", `LUMIBOX_TRUSTED_PROXIES: "192.0.2.0/24"`, "- /srv/lumibox/master.key:/run/secrets/lumibox_master_key:ro", "data:/data"} {
		if !strings.Contains(s, w) {
			t.Errorf("缺少 %q：\n%s", w, s)
		}
	}
	if strings.Contains(s, "ALT_URLS") {
		t.Errorf("没填备用地址时不该写进去：\n%s", s)
	}
	for _, bad := range []string{"proxy.example.com", "192.0.2.1,192.0.2.2", `192.0.2.1" #`, "192.0.2.1\n        X: y"} {
		if _, err := a.Values(map[string]string{"trusted_proxies": bad}); err == nil {
			t.Errorf("反向代理的地址不该接受 %q", bad)
		}
	}
	v, err = a.Values(map[string]string{"public_url": "https://files.example.com", "alt_urls": "https://cn.files.example.com https://files.example.com:8443"})
	if err != nil {
		t.Fatal(err)
	}
	if s, err = a.render(v, "lumibox"); err != nil || !strings.Contains(s, `LUMIBOX_ALT_URLS: "https://cn.files.example.com`) || !strings.Contains(s, "https://files.example.com:8443") {
		t.Errorf("备用地址没有写进去：%v\n%s", err, s)
	}
	if _, err := a.Values(map[string]string{"public_url": "https://files.example.com", "alt_urls": "https://files.example.net"}); err == nil {
		t.Error("别的域名不能当备用地址")
	}
	for k, bad := range map[string]string{
		"public_url":      "https://files.example.com/x",
		"master_key_file": "/srv/../etc/shadow",
	} {
		if _, err := a.Values(map[string]string{k: bad}); err == nil {
			t.Errorf("%s=%q 应该被拒绝", k, bad)
		}
	}
	if _, err := a.Values(map[string]string{"master_key_file": "master.key"}); err == nil {
		t.Error("主密钥文件要是绝对路径")
	}
}

// Aleph：口令只以变量引用出现，由 Hostower 负责更新；对外地址不填时不带参数（只认本机地址），上手指南跟着变。
func TestAlephParams(t *testing.T) {
	a, ok := catalog(t).Get("aleph")
	if !ok {
		t.Fatal("目录里没有 aleph")
	}
	v, err := a.Values(nil)
	if err != nil || v["public_url"] != "" {
		t.Fatalf("默认值不对：%v %v", v, err)
	}
	if _, err := a.PlanInstall("aleph", v, nil, ""); err == nil {
		t.Error("没选加密口令应被拒绝")
	}
	in, err := a.PlanInstall("aleph", v, map[string]string{"key": "aleph-key"}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"ALEPH_KEY: ${ALEPH_KEY}", "ALEPH_MANAGED_BY: hostower", `"127.0.0.1:8660:8660"`, "- data:/data", "read_only: true", "cap_drop: [ALL]", "no-new-privileges:true", "/tmp:size=64m", `user: "65534:65534"`} {
		if !strings.Contains(in.Compose, w) {
			t.Errorf("缺少 %q：\n%s", w, in.Compose)
		}
	}
	if strings.Contains(in.Compose, "public-url") || strings.Contains(in.Compose, "command:") {
		t.Errorf("不填对外地址、没有禁用主机时不该带参数：\n%s", in.Compose)
	}
	if in.Secrets["ALEPH_KEY"] != "aleph-key" || !strings.Contains(in.Command, "cat > .env") || strings.Contains(in.Command, "aleph-key") {
		t.Errorf("口令要从标准输入写进 .env，命令里不出现：%v\n%s", in.Secrets, in.Command)
	}
	v, err = a.Values(map[string]string{"public_url": "https://aleph.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.render(v, "aleph")
	if err != nil || !strings.Contains(s, `command: ["-public-url", "https://aleph.example.com"]`) {
		t.Errorf("对外地址没有传进去：%v\n%s", err, s)
	}
	g, err := a.GuideFor(Record{App: a.Name, Type: a.Type, Instance: "aleph", Params: v})
	if err != nil || !strings.Contains(g.Steps[0], "`https://aleph.example.com`") {
		t.Errorf("上手指南没有跟着对外地址变：%+v %v", g, err)
	}
	for _, bad := range []string{"https://aleph.example.com/x", "aleph.example.com", `https://a.example.com", "-reset-login`} {
		if _, err := a.Values(map[string]string{"public_url": bad}); err == nil {
			t.Errorf("对外地址 %q 应该被拒绝", bad)
		}
	}
	if f := a.RevealFields("AbC-dEf_1234"); len(f) != 1 || f[0].Value != "AbC-dEf_1234" {
		t.Errorf("设置码没取出来：%+v", f)
	}
}

// Prowlarr：填了 Aleph 的实例名才加入它的容器网络，上手指南跟着写明地址；镜像要用能查到新版本的写法。
func TestProwlarrParams(t *testing.T) {
	a, ok := catalog(t).Get("prowlarr")
	if !ok {
		t.Fatal("目录里没有 prowlarr")
	}
	if a.Logo == "" {
		t.Error("没有图标")
	}
	v, err := a.Values(nil)
	if err != nil || v["bind"] != BindLocal || v["aleph"] != "" {
		t.Fatalf("默认值不对：%v %v", v, err)
	}
	s, err := a.render(v, "prowlarr")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{`"127.0.0.1:9696:9696"`, "- data:/config", "cap_drop: [AUDIT_WRITE, ", "no-new-privileges:true"} {
		if !strings.Contains(s, w) {
			t.Errorf("缺少 %q：\n%s", w, s)
		}
	}
	// 写 cap_add 会判成 L2：每次更新都要当场验证，也不能自动更新。
	if strings.Contains(s, "cap_add") {
		t.Errorf("不要用 cap_add：\n%s", s)
	}
	if strings.Contains(s, "networks:") {
		t.Errorf("没填 Aleph 时不该加入别的网络：\n%s", s)
	}
	// lscr.io 的标签有一万多个，列不到最新的：用那个地址永远提示不出新版本。
	for _, img := range a.Images() {
		if strings.HasPrefix(img, "lscr.io/") {
			t.Errorf("镜像 %s 查不到新版本，要用 Docker Hub 的地址", img)
		}
		_, tag := splitImage(img)
		if _, ok := parseSemverTag(tag); !ok {
			t.Errorf("镜像 %s 的标签要写成 x.y.z，才能比较新旧", img)
		}
	}
	if v, err = a.Values(map[string]string{"aleph": "my-aleph"}); err != nil {
		t.Fatal(err)
	}
	if s, err = a.render(v, "prowlarr"); err != nil || !strings.Contains(s, "networks: [default, aleph]") || !strings.Contains(s, "name: my-aleph_default") || !strings.Contains(s, "external: true") {
		t.Errorf("没有加入 Aleph 的容器网络：%v\n%s", err, s)
	}
	in, err := a.PlanInstall("search", v, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := risk.New().Classify(in.Command); got.Level != risk.L1 {
		t.Errorf("加入 Aleph 的容器网络以后安装应该还是 L1，得到 %s：%+v", got.Level, got.Findings)
	}
	g, err := a.GuideFor(Record{App: a.Name, Type: a.Type, Instance: "search", Params: v})
	if err != nil || !strings.Contains(strings.Join(g.Steps, "\n"), "`http://search:9696`") {
		t.Errorf("上手指南没有写明给 Aleph 填的地址：%+v %v", g, err)
	}
	for _, bad := range []string{"My Aleph", "a_default", "../x", "x\n    privileged: true"} {
		if _, err := a.Values(map[string]string{"aleph": bad}); err == nil {
			t.Errorf("实例名 %q 应该被拒绝", bad)
		}
	}
}

// qBittorrent：填了 Lumibox 的实例名才加入它的容器网络、挂它的下载目录，而且只挂那一个子目录（整个数据卷里有数据库和主密钥）。
func TestQbittorrentParams(t *testing.T) {
	a, ok := catalog(t).Get("qbittorrent")
	if !ok {
		t.Fatal("目录里没有 qbittorrent")
	}
	if a.Logo == "" {
		t.Error("没有图标")
	}
	secrets := map[string]string{"password": "test"}
	// plan 渲染一次安装，返回 compose 和命令；怎么填都应该还是 L1。
	plan := func(params map[string]string) (string, string) {
		t.Helper()
		v, err := a.Values(params)
		if err != nil {
			t.Fatal(err)
		}
		s, err := a.render(v, "bt")
		if err != nil {
			t.Fatal(err)
		}
		in, err := a.PlanInstall("bt", v, secrets, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := risk.New().Classify(in.Command); got.Level != risk.L1 {
			t.Errorf("%v：安装应该是 L1，得到 %s：%+v", params, got.Level, got.Findings)
		}
		return s, in.Command
	}
	guide := func(params map[string]string) string {
		t.Helper()
		v, _ := a.Values(params)
		g, err := a.GuideFor(Record{App: a.Name, Type: a.Type, Instance: "bt", Params: v})
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(g.Steps, "\n")
	}

	s, cmd := plan(nil)
	for _, w := range []string{`"127.0.0.1:8080:8080"`, `PUID: "65532"`, `PGID: "65532"`, "QBITTORRENT_PASSWORD: ${QBITTORRENT_PASSWORD}", "- downloads:/downloads", `"PortForwardingEnabled", "false"`,
		// 不关掉的话，端口不是 8080、隧道换了本地端口、反向代理不在 443 上时，整个网页端都是 401，密码对也登录不了。
		`put("[WebUI]", "HostHeaderValidation", "false")`, "cap_drop: [AUDIT_WRITE, ", "no-new-privileges:true"} {
		if !strings.Contains(s, w) {
			t.Errorf("缺少 %q：\n%s", w, s)
		}
	}
	// 写 cap_add 会判成 L2：每次更新都要当场验证，也不能自动更新。
	for _, bad := range []string{"cap_add", "networks:", "external:", "subpath", "TORRENTING_PORT", "6881"} {
		if strings.Contains(s, bad) {
			t.Errorf("默认的 compose 里不该有 %q：\n%s", bad, s)
		}
	}
	if strings.Contains(cmd, "docker version") || strings.Contains(cmd, "docker network") || strings.Contains(cmd, "docker run") {
		t.Error("没连 Lumibox 时不用检查 Docker 的版本，也不用找 Lumibox")
	}
	// lscr.io 的标签太多，列不到最新的；标签要能比较新旧。
	for _, img := range a.Images() {
		_, tag := splitImage(img)
		if _, ok := parseSemverTag(tag); !ok || strings.HasPrefix(img, "lscr.io/") {
			t.Errorf("镜像 %s 查不到新版本", img)
		}
	}

	if s, _ = plan(map[string]string{"bt": "on", "bt_port": "29881"}); !strings.Contains(s, `"29881:29881/tcp"`) || !strings.Contains(s, `"29881:29881/udp"`) || !strings.Contains(s, `TORRENTING_PORT: "29881"`) {
		t.Errorf("没有开放 BT 传入端口：\n%s", s)
	}
	if g := guide(map[string]string{"bt": "on", "bt_port": "29881"}); !strings.Contains(g, "放行 29881 端口") {
		t.Errorf("上手指南没有写明要放行的端口：%s", g)
	}

	// 容器里的 8080 是网页端：BT 端口也填 8080 的话，两个抢同一个端口，网页端还会被发布到所有网卡上。
	if _, err := a.Values(map[string]string{"bt": "on", "bt_port": "8080"}); err == nil {
		t.Error("BT 传入端口不能填 8080")
	}

	linked := map[string]string{"lumibox": "my-lumibox"}
	s, cmd = plan(linked)
	var doc struct {
		Services map[string]struct {
			Networks []string
			Volumes  []any
		}
		Volumes, Networks map[string]struct {
			Name     string
			External bool
		}
	}
	if err := yaml.Unmarshal([]byte(s), &doc); err != nil {
		t.Fatal(err)
	}
	if v := doc.Volumes["lumibox"]; v.Name != "my-lumibox_data" || !v.External {
		t.Errorf("数据卷不对：%+v", doc.Volumes)
	}
	if n := doc.Networks["lumibox"]; n.Name != "my-lumibox_default" || !n.External || strings.Join(doc.Services["qbittorrent"].Networks, " ") != "default lumibox" {
		t.Errorf("没有加入 Lumibox 的容器网络：\n%s", s)
	}
	mounts := 0
	for _, v := range doc.Services["qbittorrent"].Volumes {
		if x, ok := v.(string); ok && strings.HasPrefix(x, "lumibox") {
			t.Errorf("把 Lumibox 的整个数据卷挂进去了：%s", x)
		}
		if x, ok := v.(map[string]any); ok && x["source"] == "lumibox" {
			mounts++
			if o, _ := x["volume"].(map[string]any); o["subpath"] != "offline" || x["target"] != "/data/offline" {
				t.Errorf("只能挂 offline 这一个子目录，两边路径要一样：%v", x)
			}
		}
	}
	if mounts != 1 {
		t.Errorf("Lumibox 的下载目录应该挂一次，得到 %d 次", mounts)
	}
	if g := guide(linked); !strings.Contains(g, "`http://bt:8080`") {
		t.Errorf("上手指南没有写明给 Lumibox 填的地址：%s", g)
	}
	for _, bad := range []string{"My Lumibox", "a_data", "../x", "x\n    privileged: true"} {
		if _, err := a.Values(map[string]string{"lumibox": bad}); err == nil {
			t.Errorf("实例名 %q 应该被拒绝", bad)
		}
	}

	// 旧版 Docker 会悄悄挂上整个数据卷：安装、改设置、更新都要先查版本，再写文件和启动。
	v, _ := a.Values(linked)
	rec := Record{App: a.Name, Version: a.Version, Type: a.Type, Instance: "bt", Params: v, Envs: []string{"QBITTORRENT_PASSWORD"}}
	cfg, err := a.PlanConfigure(rec, linked, nil)
	if err != nil {
		t.Fatal(err)
	}
	upd, err := a.PlanUpdate(rec, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]string{"安装": cmd, "改设置": cfg.Command, "更新": upd.Command} {
		write := strings.Index(c, "umask 077")
		for what, s := range map[string]string{
			"Docker 的版本": "docker version --format", "Lumibox 的容器网络在不在": "grep -qxF my-lumibox_default", "Lumibox 的数据卷在不在": "grep -qxF my-lumibox_data",
			"Lumibox 建没建好下载目录": "-v my-lumibox_data:/d:ro",
		} {
			if guard := strings.Index(c, s); guard < 0 || guard > write {
				t.Errorf("%s之前没有先检查%s：%s", name, what, c)
			}
		}
		if got := risk.New().Classify(c); got.Level != risk.L1 {
			t.Errorf("%s应该是 L1，得到 %s：%+v", name, got.Level, got.Findings)
		}
	}
}

// 只接容器网络的应用（Prowlarr 接 Aleph）：实例名填错时也要在动手之前说清楚；不接的不多查。
func TestLinkGuard(t *testing.T) {
	a, _ := catalog(t).Get("prowlarr")
	for name, want := range map[string]bool{"": false, "my-aleph": true} {
		v, err := a.Values(map[string]string{"aleph": name})
		if err != nil {
			t.Fatal(err)
		}
		in, err := a.PlanInstall("prowlarr", v, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(in.Command, "没有应用实例 my-aleph"); got != want {
			t.Errorf("要连接的实例名填 %q：%s", name, in.Command)
		}
		if strings.Contains(in.Command, "docker run") {
			t.Errorf("没有共用目录，不用起临时容器：%s", in.Command)
		}
		if got := risk.New().Classify(in.Command); got.Level != risk.L1 {
			t.Errorf("安装应该是 L1，得到 %s：%+v", got.Level, got.Findings)
		}
	}
}

// Hindsight：每个人的密钥只从数据卷里的文件读，compose 里没有；数字由健康检查带出来；安装和更新都是 L1。
func TestHindsightParams(t *testing.T) {
	a, ok := catalog(t).Get("hindsight")
	if !ok {
		t.Fatal("目录里没有 hindsight")
	}
	if a.Logo == "" || !a.Memory {
		t.Error("要有图标，还要标上 memory")
	}
	v, err := a.Values(nil)
	if err != nil || v["bind"] != BindLocal {
		t.Fatalf("默认值不对：%v %v", v, err)
	}
	s, err := a.render(v, "hindsight")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{`"127.0.0.1:8888:8888"`, "/home/hindsight/.pg0/hostower/keys", `HINDSIGHT_ENABLE_CP: "false"`, "HINDSIGHT_API_LOG_LEVEL: error", `HINDSIGHT_API_LLM_TRACE_ENABLED: "false"`,
		"- db:/var/lib/postgresql", `["CMD", "python3", "-I", "/opt/hostower/health.py"]`, "hs-embed-1", "hs-rerank-1", `RERANKER_MAX_CANDIDATES: "40"`,
		`EMBEDDINGS_ONNX_BATCH_SIZE: "8"`, `RERANKER_ONNX_BATCH_SIZE: "8"`} {
		if !strings.Contains(s, w) {
			t.Errorf("缺少 %q", w)
		}
	}
	// 可选的几项没填就不该出现；自带的管理网页看得到记忆内容，不开。
	for _, w := range []string{"cap_add", "privileged", "networks:", ":9999", "HINDSIGHT_CP_", "HINDSIGHT_API_LLM_MODEL:", "HINDSIGHT_API_LLM_BASE_URL:", "HINDSIGHT_API_TENANT_USERS:"} {
		if strings.Contains(s, w) {
			t.Errorf("不该有 %q", w)
		}
	}
	var doc struct {
		Services map[string]struct {
			Command     []string
			Ports       []string
			CapDrop     []string `yaml:"cap_drop"`
			SecurityOpt []string `yaml:"security_opt"`
			MemLimit    string   `yaml:"mem_limit"`
		}
		Configs map[string]struct{ Content string }
	}
	if err := yaml.Unmarshal([]byte(s), &doc); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"api", "db"} {
		c := doc.Services[name]
		if len(c.CapDrop) != 1 || c.CapDrop[0] != "ALL" || len(c.SecurityOpt) != 1 {
			t.Errorf("%s 要去掉全部内核能力、不许再提权：%+v", name, c)
		}
	}
	if len(doc.Services["db"].Ports) != 0 || doc.Services["api"].MemLimit == "" {
		t.Error("数据库不该开放端口，接口要有内存上限")
	}
	// 附加组件要和官方 v1.4.1 里的一字不差：除了 compose 要的 $$ 和仓库检查用的行尾注释。
	for name, want := range map[string]string{
		"ext_init": "b6e88f829fa3acb70a77e4f469dad52d150c099961252737c7d836834c70a60c",
		"ext_main": "48a98c3f02ad4356fb1534e1bc1be66c11263b20c7934796a8862ab983f85951",
	} {
		text := strings.ReplaceAll(doc.Configs[name].Content, "$$", "$")
		text = strings.ReplaceAll(text, "  # hygiene:allow\n", "\n")
		if got := fmt.Sprintf("%x", sha256.Sum256([]byte(text))); got != want {
			t.Errorf("附加组件 %s 和官方的不一样：%s", name, got)
		}
	}
	hindsightKeys(t, strings.ReplaceAll(doc.Services["api"].Command[2], "$$", "$"))
	// 接口的镜像要写成 x.y.z，才查得到新版本；带 -slim 的是少了模型运行库的另一种镜像，不能当成新版本。
	found := false
	for _, img := range a.Images() {
		if name, tag := splitImage(img); strings.HasSuffix(name, "/hindsight") {
			found = true
			if same, _ := NewerTags(tag, []string{"latest", "99", tag + "-slim", "1.99.0-slim", "1.99.0-rc.1", "nightly"}); same != "" {
				t.Errorf("%s 被当成了新版本", same)
			}
			if same, _ := NewerTags(tag, []string{tag, "1.99.0", "1.99.0-slim"}); same != "1.99.0" {
				t.Errorf("没找到新版本：%q", same)
			}
		}
	}
	if !found {
		t.Error("没有 hindsight 的镜像")
	}

	// 选项全填：等级还是 L1，密钥不进命令。
	v, err = a.Values(map[string]string{
		"bind": "10.8.0.2", // hygiene:allow（内网网段的测试地址）
		"port": "8899", "llm": "deepseek", "llm_model": "some/model:x", "llm_base_url": "https://llm.example.com/v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	secrets := map[string]string{"llm_key": "hs-llm", "db_password": "hs-db"}
	in, err := a.PlanInstall("memory", v, secrets, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := risk.New().Classify(in.Command); got.Level != risk.L1 {
		t.Errorf("安装应该是 L1，得到 %s：%+v", got.Level, got.Findings)
	}
	for _, name := range secrets {
		if strings.Contains(in.Command, name) {
			t.Errorf("命令里不该有 %q", name)
		}
	}
	rec := Record{App: a.Name, Type: a.Type, Instance: "memory", Version: a.Version, Params: v, Envs: []string{"HINDSIGHT_LLM_KEY", "POSTGRES_PASSWORD"}}
	if in, err = a.PlanUpdate(rec, ""); err != nil {
		t.Fatal(err)
	}
	if got := risk.New().Classify(in.Command); got.Level != risk.L1 {
		t.Errorf("更新应该是 L1，得到 %s：%+v", got.Level, got.Findings)
	}
	g, err := a.GuideFor(rec)
	if err != nil {
		t.Fatal(err)
	}
	steps := strings.Join(g.Steps, "\n")
	for _, w := range []string{"点“记忆”", "`memory_db`", "`docker logs --tail 20 memory-api`"} {
		if !strings.Contains(steps, w) {
			t.Errorf("上手指南里没有 %s：\n%s", w, steps)
		}
	}
	// 接口不是给浏览器打开的：列成入口的话，页面会提示把监听地址改成 0.0.0.0，和这里的要求相反。
	if len(g.Open) != 0 {
		t.Errorf("不该有访问入口：%+v", g.Open)
	}
	// 里面是私人记忆，也不限制试密钥的次数：不能监听在所有网卡上，页面也不提供对公网开放的办法。
	if !g.Private {
		t.Error("指南要标成 private")
	}

	for k, bad := range map[string][]string{
		"bind":         {BindAll, "203.0.113.5"},
		"llm":          {"other"},
		"llm_model":    {"a b", "x\"y", "$HOME"},
		"llm_base_url": {"ftp://llm.example.com", "https://u:p@llm.example.com", "https://llm.example.com/?k=1", "llm.example.com"},
	} {
		for _, x := range bad {
			if _, err := a.Values(map[string]string{k: x}); err == nil {
				t.Errorf("%s 填 %q 应该被拒绝", k, x)
			}
		}
	}
}

// hindsightKeys 真的跑一遍启动命令里读密钥文件的那一段：只收写法对的行，一个人都没有时用一把随机的密钥（空名单会让它启动不了）。
func hindsightKeys(t *testing.T, script string) {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("没有 sh")
	}
	k1, k2, k3 := strings.Repeat("ab", 32), strings.Repeat("cd", 32), strings.Repeat("ef", 32)
	file := filepath.Join(t.TempDir(), "keys")
	script = strings.Replace(script, "/home/hindsight/.pg0/hostower/keys", "'"+filepath.ToSlash(file)+"'", 1)
	script = strings.Replace(script, "exec /app/start-all.sh", `printf 'USERS=%s\n' "$HINDSIGHT_API_TENANT_USERS"`, 1)
	run := func() string {
		out, err := exec.Command(sh, "-c", script).CombinedOutput()
		if err != nil {
			t.Fatalf("%v：%s", err, out)
		}
		return string(out)
	}
	random := regexp.MustCompile(`USERS=nobody:[0-9a-f]{64}\n`)
	if out := run(); !random.MatchString(out) {
		t.Errorf("没有密钥文件时应该用一把随机的：%s", out)
	}
	os.WriteFile(file, []byte("# 5ca1ab1e\n"), 0o600)
	if out := run(); !random.MatchString(out) || strings.Contains(out, "写法不对") {
		t.Errorf("一个人都没有时应该用一把随机的：%s", out)
	}
	// 同一个人两把（正在换密钥）都要认；写法不对的跳过，不能让它启动不了，也不能把内容打出来。
	os.WriteFile(file, []byte("# 5ca1ab1e\np1a2b3c4d="+k1+"\np1a2b3c4d="+k2+"\np5e6f7a8b="+k3+"\nme=abc,def:secretx\n"), 0o600)
	out := run()
	if !strings.Contains(out, "USERS=p1a2b3c4d:"+k1+",p1a2b3c4d:"+k2+",p5e6f7a8b:"+k3+",\n") {
		t.Errorf("密钥拼得不对：%s", out)
	}
	if !strings.Contains(out, "写法不对") || strings.Contains(out, "secretx") {
		t.Errorf("写法不对的行要提示，但不能打出来：%s", out)
	}
}

// Aleph 的备用地址：不合它要求的写法会让容器启动不了、一直重启，所以提交之前就要拦住。
func TestAlephAltURLs(t *testing.T) {
	a, _ := catalog(t).Get("aleph")
	const pub = "https://aleph.example.com"
	for in, want := range map[string]string{
		"": "", " , ": "",
		"https://cn.aleph.example.com": "https://cn.aleph.example.com",
		"https://cn.aleph.example.com, https://CN.aleph.example.com:443 https://aleph.example.com https://aleph.example.com:8443": "https://cn.aleph.example.com,https://aleph.example.com:8443",
		"https://a.aleph.example.com，https://b.c.aleph.example.com":                                                               "https://a.aleph.example.com,https://b.c.aleph.example.com",
	} {
		v, err := a.Values(map[string]string{"public_url": pub, "alt_urls": in})
		if err != nil || v["alt_urls"] != want {
			t.Errorf("%q：得到 %q %v", in, v["alt_urls"], err)
			continue
		}
		// 规整过的值再校验一次不变：更新和改设置时会重新校验主机上记下的参数。
		if again, err := a.Values(v); err != nil || again["alt_urls"] != want {
			t.Errorf("%q 再校验一次变了：%q %v", want, again["alt_urls"], err)
		}
		s, err := a.render(v, "aleph")
		cmd := `command: ["-public-url", "` + pub + `"]`
		if want != "" {
			cmd = `command: ["-public-url", "` + pub + `", "-alt-urls", "` + want + `"]`
		}
		if err != nil || !strings.Contains(s, cmd) {
			t.Errorf("启动参数不对，应有 %s：%v\n%s", cmd, err, s)
		}
		g, err := a.GuideFor(Record{App: a.Name, Type: a.Type, Instance: "aleph", Params: v})
		if err != nil || strings.Contains(strings.Join(g.Steps, "\n"), "备用地址") != (want != "") {
			t.Errorf("填了备用地址才提醒给它加站点：%+v %v", g, err)
		}
	}
	var many []string
	for i := range maxAltURLs + 1 {
		many = append(many, fmt.Sprintf("https://a%d.aleph.example.com", i))
	}
	if _, err := a.Values(map[string]string{"public_url": pub, "alt_urls": strings.Join(many[:maxAltURLs], " ")}); err != nil {
		t.Errorf("%d 个应该可以：%v", maxAltURLs, err)
	}
	for _, c := range []struct{ public, alt, want string }{
		{"", "https://cn.aleph.example.com", "备用地址：要先填对外地址"},
		{"https://192.0.2.1", "https://192.0.2.1:8443", "对外地址是 IP"},
		{pub, "http://cn.aleph.example.com", "不对"},
		{pub, "cn.aleph.example.com", "不对"},
		{pub, "https://cn.aleph.example.com/x", "不对"},
		{pub, "https://cn.aleph.example.com:99999", "不对"},
		{pub, "https://u@cn.aleph.example.com", "不对"},
		{pub, `https://cn.aleph.example.com","-reset-login`, "不对"},
		{pub, "https://${ALEPH_KEY}.aleph.example.com", "不对"},
		{pub, "https://cn.example.com", "不是 aleph.example.com 的子域名"},
		{pub, "https://evilaleph.example.com", "不是 aleph.example.com 的子域名"},
		{pub, strings.Join(many, " "), "最多 10 个"},
	} {
		if _, err := a.Values(map[string]string{"public_url": c.public, "alt_urls": c.alt}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("对外地址 %q、备用地址 %q 应被拒绝（%s），得到 %v", c.public, c.alt, c.want, err)
		}
	}
}

// Aleph 的“禁用主机”：和对外地址、备用地址怎么搭配，传进去的参数都要完整；上手指南跟着变，不再叫人去连 Hostower。
func TestAlephNoHosts(t *testing.T) {
	a, _ := catalog(t).Get("aleph")
	const pub, alt = "https://aleph.example.com", "https://cn.aleph.example.com"
	for _, c := range []struct {
		in   map[string]string
		want []string
	}{
		{map[string]string{}, nil},
		{map[string]string{"no_hosts": "off", "public_url": pub}, []string{"-public-url", pub}},
		{map[string]string{"no_hosts": "on"}, []string{"-no-hosts"}},
		{map[string]string{"no_hosts": "on", "public_url": pub}, []string{"-no-hosts", "-public-url", pub}},
		{map[string]string{"no_hosts": "on", "public_url": pub, "alt_urls": alt}, []string{"-no-hosts", "-public-url", pub, "-alt-urls", alt}},
	} {
		v, err := a.Values(c.in)
		if err != nil {
			t.Fatal(err)
		}
		in, err := a.PlanInstall("aleph", v, map[string]string{"key": "aleph-key"}, "")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, line := range strings.Split(in.Compose, "\n") {
			if s, ok := strings.CutPrefix(strings.TrimSpace(line), "command: "); ok {
				if err := json.Unmarshal([]byte(s), &got); err != nil {
					t.Errorf("%v：参数写法不对 %q：%v", c.in, s, err)
				}
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%v：得到 %q，应是 %q", c.in, got, c.want)
		}
		if l := risk.New().Classify(in.Command).Level; l != risk.L1 {
			t.Errorf("%v：安装应是 L1，得到 %s", c.in, l)
		}
		g, err := a.GuideFor(Record{App: a.Name, Type: a.Type, Instance: "aleph", Params: v})
		steps := strings.Join(g.Steps, "\n")
		if err != nil || strings.Contains(steps, "再连接 Hostower") == (c.in["no_hosts"] == "on") {
			t.Errorf("%v：上手指南没有跟着变：%v\n%s", c.in, err, steps)
		}
	}
	if _, err := a.Values(map[string]string{"no_hosts": `on", "-reset-login`}); err == nil {
		t.Error("只能选 off 或 on")
	}
}

// 装着 0.2.0 的实例（记录里没有备用地址这个参数）：能直接更新，也能在“修改设置”里补填。
func TestAlephFrom020(t *testing.T) {
	a, _ := catalog(t).Get("aleph")
	old := Record{App: "aleph", Type: TypeCompose, Instance: "aleph", Version: "0.2.0-1", Envs: []string{"ALEPH_KEY"},
		Params: map[string]string{"bind": "127.0.0.1", "port": "8661", "public_url": "https://aleph.example.com"}}
	up, err := a.PlanUpdate(old, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"image: ghcr.io/tsienwan/aleph:" + strings.TrimSuffix(a.Version, "-1") + "\n", `"127.0.0.1:8661:8660"`, `command: ["-public-url", "https://aleph.example.com"]`, "- data:/data", "-p aleph -f compose.yaml.pending pull && ", "docker compose -p aleph -f compose.yaml.pending up -d --wait", "mv -f compose.yaml.pending compose.yaml"} {
		if !strings.Contains(up.Command, w) {
			t.Errorf("更新命令缺少 %q：\n%s", w, up.Command)
		}
	}
	if strings.Contains(up.Command, "cat > .env") || strings.Contains(up.Command, "alt-urls") {
		t.Errorf("更新不该动 .env，也不该带备用地址：\n%s", up.Command)
	}
	in, err := a.PlanConfigure(old, map[string]string{"alt_urls": "https://cn.aleph.example.com"}, nil)
	if err != nil || !strings.Contains(in.Command, `"-alt-urls", "https://cn.aleph.example.com"]`) || !strings.Contains(in.Command, "-p aleph -f compose.yaml.pending pull && ") || strings.Contains(in.Command, "cat > .env") {
		t.Fatalf("补填备用地址不对：%v\n%+v", err, in)
	}
	if g, err := a.GuideFor(old); err != nil || len(g.Steps) == 0 {
		t.Errorf("旧记录的上手指南打不开：%v", err)
	}
	hid, err := a.PlanConfigure(old, map[string]string{"no_hosts": "on"}, nil)
	if err != nil || !strings.Contains(hid.Command, `command: ["-no-hosts", "-public-url", "https://aleph.example.com"]`) {
		t.Fatalf("补选禁用主机不对：%v\n%+v", err, hid)
	}
	for _, c := range []string{up.Command, in.Command, hid.Command} {
		if got := risk.New().Classify(c).Level; got != risk.L1 {
			t.Errorf("应是 L1，得到 %s", got)
		}
	}
	// 填了备用地址以后又清掉或换掉对外地址：说清楚原因，不写出启动不了的配置。
	old.Params["alt_urls"] = "https://cn.aleph.example.com"
	for _, pub := range []string{"", "https://other.example.com"} {
		if _, err := a.PlanConfigure(old, map[string]string{"public_url": pub}, nil); err == nil || !strings.Contains(err.Error(), "备用地址") {
			t.Errorf("对外地址改成 %q 时应提示备用地址不合适，得到 %v", pub, err)
		}
	}
}

// 容器版的 Agent：数据只放在命名卷里、不挂主机目录；OpenClaw 容器内外用同一个端口
// （控制界面默认只认 http://localhost:<这个端口> 这个来源），空数据卷也要能启动。
func TestAgentContainers(t *testing.T) {
	for name, c := range map[string]struct {
		want []string
		bad  []string
	}{
		"openclaw-docker": {
			want: []string{`"127.0.0.1:28789:28789"`, "--bind lan --port 28789 --allow-unconfigured", "openclaw config unset gateway.http.endpoints.chatCompletions.enabled", `OPENCLAW_GATEWAY_PORT: "28789"`, "OPENCLAW_GATEWAY_TOKEN: ${OPENCLAW_GATEWAY_TOKEN}", "- state:/home/node/.openclaw", "- auth:/home/node/.config/openclaw"},
			bad:  []string{"18789"},
		},
		"hermes-docker": {
			want: []string{`"127.0.0.1:28789:8642"`, "API_SERVER_KEY: ${HERMES_API_KEY}", "- data:/opt/data"},
			// 镜像要先以 root 启动再自己降权，入口脚本也不能换。
			bad: []string{"user:", "entrypoint:", "init:"},
		},
	} {
		a, ok := catalog(t).Get(name)
		if !ok {
			t.Fatalf("目录里没有 %s", name)
		}
		v, err := a.Values(map[string]string{"port": "28789"})
		if err != nil {
			t.Fatal(err)
		}
		s, err := a.render(v, name)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range c.want {
			if !strings.Contains(s, w) {
				t.Errorf("%s 缺少 %q：\n%s", name, w, s)
			}
		}
		for _, b := range append(c.bad, "/var/run/docker.sock", "privileged") {
			if strings.Contains(s, b) {
				t.Errorf("%s 不该出现 %q：\n%s", name, b, s)
			}
		}
	}
}

// OpenClaw 的聊天接口默认不开（启动时删掉开关，失败也照样启动）；开了要在启动网关之前设好，设不上就不启动。
func TestOpenClawChatAPI(t *testing.T) {
	a, _ := catalog(t).Get("openclaw-docker")
	for api, want := range map[string]string{
		"off": "openclaw config unset gateway.http.endpoints.chatCompletions.enabled >/dev/null 2>&1; exec node",
		"on":  "openclaw config set gateway.http.endpoints.chatCompletions.enabled true --strict-json >/dev/null && exec node",
	} {
		v, err := a.Values(map[string]string{"api": api})
		if err != nil {
			t.Fatal(err)
		}
		s, err := a.render(v, "claw")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(strings.Fields(s), " "), want) {
			t.Errorf("api=%s 缺少 %q：\n%s", api, want, s)
		}
	}
	if _, err := a.Values(map[string]string{"api": "yes"}); err == nil {
		t.Error("聊天接口只能是 on 或 off")
	}
}

// Hermes 的网页端默认不开：不开时不发布端口、不设登录、指南里没有这个入口；开了要发布端口、设好登录，入口是网页面板。
// 老实例记的参数里没有 webapp，按默认的不开处理，升级不用重新选密钥。
func TestHermesWebapp(t *testing.T) {
	a, _ := catalog(t).Get("hermes-docker")
	for _, on := range []bool{false, true} {
		in := map[string]string{"bind": "127.0.0.1", "port": "8642"}
		if on {
			in["webapp"], in["webapp_port"] = "on", "9130"
		}
		v, err := a.Values(in)
		if err != nil {
			t.Fatal(err)
		}
		s, err := a.render(v, "hermes")
		if err != nil {
			t.Fatal(err)
		}
		has := func(x string) bool { return strings.Contains(s, x) }
		if has("127.0.0.1:9130:9120") != on || has("HERMES_DASHBOARD_BASIC_AUTH_PASSWORD: ${HERMES_WEB_PASSWORD:-${HERMES_API_KEY}}") != on {
			t.Errorf("网页端 %v 时 compose 不对：\n%s", on, s)
		}
		if want := map[bool]string{false: "webapp.enabled false", true: "webapp.enabled true"}[on]; !has(want) {
			t.Errorf("网页端 %v 时没有设 %s：\n%s", on, want, s)
		}
		g, err := a.GuideFor(Record{App: a.Name, Type: a.Type, Instance: "hermes", Params: in})
		if err != nil {
			t.Fatal(err)
		}
		if web := len(g.Open) == 2 && g.Open[0].Panel && g.Open[0].Port == "9130"; web != on || (!on && len(g.Open) != 1) {
			t.Errorf("网页端 %v 时指南的入口不对：%+v", on, g.Open)
		}
		for _, s := range g.Steps {
			if strings.TrimSpace(s) == "" || strings.Contains(s, "admin") != on && strings.HasPrefix(s, "网页端") {
				t.Errorf("网页端 %v 时指南的步骤不对：%q", on, s)
			}
		}
	}
	old := Record{App: a.Name, Type: TypeCompose, Instance: "hermes", Version: "1.0.3-1", Envs: []string{"HERMES_API_KEY"}, Params: map[string]string{"bind": "127.0.0.1", "port": "8642"}}
	in, err := a.PlanUpdate(old, "")
	if err != nil || strings.Contains(in.Compose, "9120:9120") || !strings.Contains(in.Compose, "webapp.enabled false") {
		t.Errorf("老实例应该能直接升级，网页端保持不开：%v", err)
	}
}

// 网页端登录密码可以不设；装好以后能单独补设或单独换，接口密钥沿用主机上原来的那一行，不用重新选。
func TestHermesWebPassword(t *testing.T) {
	a, _ := catalog(t).Get("hermes-docker")
	v, err := a.Values(map[string]string{"webapp": "on"})
	if err != nil {
		t.Fatal(err)
	}
	in, err := a.PlanInstall("hermes", v, map[string]string{"api_key": "k"}, "")
	if err != nil || len(in.Secrets) != 1 || strings.Contains(in.Command, `"HERMES_WEB_PASSWORD"`) {
		t.Fatalf("不设网页端密码也应该能装，记录里没有这个变量：%v %+v", err, in)
	}
	in, err = a.PlanInstall("hermes", v, map[string]string{"api_key": "k", "web_password": "w"}, "")
	if err != nil || in.Secrets["HERMES_WEB_PASSWORD"] != "w" || !strings.Contains(in.Command, `"envs":["HERMES_API_KEY","HERMES_WEB_PASSWORD"]`) {
		t.Fatalf("两个都设：%v %+v", err, in)
	}
	if _, err := a.PlanInstall("hermes", v, map[string]string{"web_password": "w"}, ""); err == nil {
		t.Error("接口密钥必须选")
	}

	e := risk.New()
	rec := Record{App: a.Name, Type: TypeCompose, Instance: "hermes", Version: a.Version, Envs: []string{"HERMES_API_KEY"}, Params: v}
	in, err = a.PlanConfigure(rec, nil, map[string]string{"web_password": "w"})
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Secrets) != 1 || in.Secrets["HERMES_WEB_PASSWORD"] != "w" || !strings.Contains(in.Command, "grep '^HERMES_API_KEY=' .env") ||
		!strings.Contains(in.Command, "> .env.new && mv -f .env.new .env && ") || !strings.Contains(in.Command, `"envs":["HERMES_API_KEY","HERMES_WEB_PASSWORD"]`) {
		t.Errorf("补设网页端密码的命令不对：\n%s", in.Command)
	}
	if got := e.Classify(in.Command).Level; got != risk.L1 {
		t.Errorf("补设密码应是 L1，得到 %s", got)
	}
	// 反过来只换接口密钥（一键连接别的应用时就是这样）：网页端密码留着。
	rec.Envs = []string{"HERMES_API_KEY", "HERMES_WEB_PASSWORD"}
	in, err = a.PlanConfigure(rec, nil, map[string]string{"api_key": "k2"})
	if err != nil || len(in.Secrets) != 1 || in.Secrets["HERMES_API_KEY"] != "k2" || !strings.Contains(in.Command, "grep '^HERMES_WEB_PASSWORD=' .env") {
		t.Errorf("只换接口密钥时网页端密码要留着：%v\n%s", err, in.Command)
	}
	// 都换：整份重写；都不换：.env 不动。
	if in, _ = a.PlanConfigure(rec, nil, map[string]string{"api_key": "k2", "web_password": "w2"}); !strings.Contains(in.Command, "cat > .env && ") || strings.Contains(in.Command, ".env.new") {
		t.Errorf("都换时应整份重写：\n%s", in.Command)
	}
	if in, _ = a.PlanConfigure(rec, map[string]string{"port": "8700"}, nil); strings.Contains(in.Command, ".env") && strings.Contains(in.Command, "cat > .env") || len(in.Secrets) != 0 {
		t.Errorf("都不换时不该动 .env：\n%s", in.Command)
	}
}

// writeEnv 写出来的命令真的在 sh 里跑一遍：换掉的用新值，没换的一字不差；找不到要沿用的就停下，原来的文件不动。
func TestWriteEnvRuns(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("没有 sh")
	}
	dir := t.TempDir()
	env := filepath.Join(dir, ".env")
	old := "A_KEY='old $HOME \"x\" \\n'\nB_KEY='gone'\n"
	run := func(keep []string) (string, error) {
		if err := os.WriteFile(env, []byte(old), 0o600); err != nil {
			t.Fatal(err)
		}
		c := exec.Command(sh, "-c", "umask 077 && "+writeEnv(keep)+"echo ok")
		c.Dir, c.Stdin = dir, strings.NewReader("B_KEY='new'\n")
		out, err := c.CombinedOutput()
		raw, _ := os.ReadFile(env)
		if strings.Contains(string(out), "old") {
			t.Errorf("密钥的值不该出现在输出里：%s", out)
		}
		return string(raw), err
	}
	if got, err := run([]string{"A_KEY"}); err != nil || got != "B_KEY='new'\nA_KEY='old $HOME \"x\" \\n'\n" {
		t.Errorf("只换一个：%v %q", err, got)
	}
	if got, err := run(nil); err != nil || got != "B_KEY='new'\n" {
		t.Errorf("都换：%v %q", err, got)
	}
	if got, err := run([]string{"A_KEY", "C_KEY"}); err == nil || got != old {
		t.Errorf("缺一个应停下、不动原文件：%v %q", err, got)
	}
}

// 监听地址可以是一个隧道地址：只放行内网网段；选了它，安装和更新都会先打开 ip_nonlocal_bind，
// 上手指南和面板按钮用这个地址打开。
func TestTunnelBind(t *testing.T) {
	c := catalog(t)
	a, _ := c.Get("uptime-kuma")
	for v, ok := range map[string]bool{
		"127.0.0.1": true, "0.0.0.0": true, "100.101.102.103": true, "10.8.0.2": true, "172.20.0.1": true, "192.168.50.2": true, // hygiene:allow（内网网段的测试地址）
		"192.0.2.1": false, "203.0.113.9": false, "100.128.0.1": false, "::1": false, "fd7a:115c:a1e0::1": false, "10.8.0.02": false, "10.8.0.2;id": false, "localhost": false, // hygiene:allow（内网网段的测试地址）
	} {
		if _, err := a.Values(map[string]string{"bind": v}); (err == nil) != ok {
			t.Errorf("监听地址 %q：期望合法=%v，得到 %v", v, ok, err)
		}
	}
	plain, _ := a.Values(nil)
	in, err := a.PlanInstall("kuma", plain, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(in.Command, "ip_nonlocal_bind") {
		t.Error("监听 127.0.0.1 时不该改内核参数")
	}
	values, err := a.Values(map[string]string{"bind": "100.101.102.103"}) // hygiene:allow（内网网段的测试地址）
	if err != nil {
		t.Fatal(err)
	}
	in, err = a.PlanInstall("kuma", values, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(in.Compose, `100.101.102.103:3001:3001`) || !strings.Contains(in.Command, "net.ipv4.ip_nonlocal_bind=1") || // hygiene:allow（内网网段的测试地址）
		strings.Index(in.Command, "ip_nonlocal_bind") > strings.Index(in.Command, "docker compose -p") {
		t.Errorf("隧道地址的安装命令不对：\n%s", in.Command)
	}
	if v := risk.New().Classify(in.Command); v.Level > risk.L1 {
		t.Errorf("监听隧道地址的安装应是 L1，得到 %v：%+v", v.Level, v.Findings)
	}
	rec := Record{App: a.Name, Type: a.Type, Instance: "kuma", Version: a.Version, Params: values}
	up, err := a.PlanConfigure(rec, map[string]string{"port": "3002"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(up.Command, "net.ipv4.ip_nonlocal_bind=1") || !strings.Contains(up.Compose, "100.101.102.103:3002:3001") { // hygiene:allow（内网网段的测试地址）
		t.Errorf("修改设置时也要保留隧道地址并打开 ip_nonlocal_bind：\n%s", up.Command)
	}
	g, err := a.GuideFor(rec)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Open) == 0 || g.Open[0].Addr != "100.101.102.103" || g.Open[0].Local { // hygiene:allow（内网网段的测试地址）
		t.Errorf("上手指南的地址不对：%+v", g.Open)
	}
}

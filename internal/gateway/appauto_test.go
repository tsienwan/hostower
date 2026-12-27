package gateway

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/store"
)

const appInventory = `
apiVersion: hostower/v1
kind: Inventory
hosts:
  web-1: {addr: 192.0.2.10, executor: sim, tags: [docker]}
  web-2: {addr: 192.0.2.11, executor: sim, tags: [docker]}
`

var testOwner = kernel.Actor{ID: "u1", Name: "owner", Kind: kernel.Human, Entry: "web", MaxLevel: risk.L2, CanApprove: true}

func appSetup(t *testing.T) *Server {
	t.Helper()
	return appSetupInventory(t, appInventory)
}

// 测试只连接模拟执行器。用 ssh 名称可以覆盖实际主机的审批条件。
func appSetupInventory(t *testing.T, hosts string) *Server {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	inv, err := inventory.Parse([]byte(hosts))
	if err != nil {
		t.Fatal(err)
	}
	k, err := kernel.New(kernel.Config{DataDir: dir}, db, risk.New(), audit.Open(db, nil), executor.Registry{"sim": executor.NewSim(), "ssh": executor.NewSim()}, inv)
	if err != nil {
		t.Fatal(err)
	}
	authSvc, err := auth.New(db, "http://localhost:8693", true)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(Options{PublicURL: "https://hostower.example.com", Kernel: k, Auth: authSvc, DB: db, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	// 测试不碰网络：镜像仓库和 npm 都指到一个连不上的本机地址（查不到就当没有更新）。
	s.appRegistry.RegistryBase = func(string) string { return "http://127.0.0.1:1" }
	s.appModels.URL = "http://127.0.0.1:1"
	s.appRegistry.Base = "http://127.0.0.1:1"
	return s
}

// runApproved 以人的身份提交并批准一条命令，等它执行完。
func runApproved(t *testing.T, s *Server, host, cmd string) {
	t.Helper()
	ctx := context.Background()
	r, err := s.Kernel.SubmitCommand(ctx, testOwner, kernel.CommandSpec{Hosts: []string{host}, Commands: map[string]string{host: cmd}})
	if err != nil {
		t.Fatal(err)
	}
	if r.State == kernel.StatePending {
		if _, err := s.Kernel.Approve(ctx, r.ID, testOwner, kernel.Proof{Digest: r.Digest, Reauthed: true, Typed: r.Confirm}); err != nil {
			t.Fatal(err)
		}
	}
	waitState(t, s, r.ID, kernel.StateDone)
}

func waitState(t *testing.T, s *Server, id string, want kernel.State) *kernel.Request {
	t.Helper()
	for i := 0; i < 200; i++ {
		r, err := s.Kernel.Get(id)
		if err == nil && r.State == want {
			return r
		}
		time.Sleep(20 * time.Millisecond)
	}
	r, _ := s.Kernel.Get(id)
	t.Fatalf("请求 %s 没有到 %s，现在是 %+v", id, want, r)
	return nil
}

// 装一个“旧版本”的 Redis：用真正的安装命令，只把记下的版本号改旧。
func installOld(t *testing.T, s *Server, host string) {
	t.Helper()
	a, _ := s.apps.Get("redis")
	vals, _ := a.Values(nil)
	in, err := a.PlanInstall("cache", vals, map[string]string{"password": "p"}, "")
	if err != nil {
		t.Fatal(err)
	}
	cmd := strings.Replace(strings.Replace(in.Command, `"version":"`+a.Version+`"`, `"version":"7.4-0"`, 1), "cat > .env && ", "", 1)
	runApproved(t, s, host, cmd)
}

// 同名实例分别留在旧版和提前跟随上游。面板更新清单后只对真正落后的主机发起审批。
func TestAppAutoCatalogCatchUp(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	a, _ := s.apps.Get("aleph")
	name, _, _ := strings.Cut(a.Images()[0], ":")
	setVersion := func(version string) {
		a.Compose = strings.Replace(a.Compose, a.Images()[0], name+":"+version, 1)
		a.Version = version + "-1"
	}
	setVersion("0.20.2")
	for _, host := range []string{"web-1", "web-2"} {
		installAs(t, s, host, "aleph", "catalog")
	}
	before := installedOf(t, s, "web-1", "catalog")
	p, err := a.PlanUpdateRemoveOld(before.Record, "", map[string]string{name: "0.21.1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	runApproved(t, s, "web-1", p.Command)
	setVersion("0.21.1")
	check := func() installedView {
		t.Helper()
		h := s.installedOn(ctx, testOwner, []string{"web-1"})[0]
		if h.Error != "" || len(h.Installed) != 1 {
			t.Fatalf("查不到应用：%+v", h)
		}
		return h.Installed[0]
	}
	if x := check(); x.Version != a.Version || x.ImageVersion != "0.21.1" || x.ImageUpdate != "" || len(x.Tags) != 0 || x.Update != "" || x.Rebuilt || x.Newer != "" {
		t.Fatalf("已按上游更新的实例不应重复更新：%+v", x)
	}
	if x := s.installedOn(ctx, testOwner, []string{"web-2"})[0].Installed[0]; x.ImageVersion != "0.20.2" || x.ImageUpdate != "0.21.1" || x.Update != a.Version {
		t.Fatalf("另一台主机仍应显示自己的旧镜像和目录目标：%+v", x)
	}
	if raw := installedOf(t, s, "web-1", "catalog"); raw.Version != "0.20.2-1" || raw.Tags[name] != "0.21.1" {
		t.Fatalf("读取时不能改写原始记录：%+v", raw)
	}
	if n, err := s.autoUpdateCheck(ctx); err != nil || n != 1 {
		t.Fatalf("只应发起一次更新：%d %v", n, err)
	}
	key := "web-2/catalog@" + a.Version
	r, err := s.Kernel.Get(s.appAuto.sent[key].Req)
	if err != nil || len(s.appAuto.sent) != 1 || len(r.Targets) != 1 || r.Targets[0].Host != "web-2" || r.State != kernel.StatePending || r.Snippet != "app-auto:aleph@"+a.Version {
		t.Fatalf("只有另一台主机需要批准：%+v %v", r, err)
	}
	// 两台主机的实例名和原设置一致，在另一台也执行之前生成的上游更新。
	runApproved(t, s, "web-2", p.Command)
	if n := s.withdrawStale(ctx); n != 1 {
		t.Fatalf("已追平的自动申请没有撤回：%d", n)
	}
	if n, err := s.autoUpdateCheck(ctx); n != 0 || err != nil {
		t.Fatalf("已追平不应再次发起申请：%d %v", n, err)
	}
	// 追平后同一标签出了新构建，或上游又有了新标签，仍要能查到并更新。
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodHead {
			w.Header().Set("Docker-Content-Digest", "sha256:"+strings.Repeat("1", 64))
			return
		}
		io.WriteString(w, `{"tags":["0.21.1","0.21.2"]}`)
	}))
	defer reg.Close()
	s.appRegistry.RegistryBase = func(string) string { return reg.URL }
	s.appRegistry.Forget()
	x := check()
	if x.Update != "" || !x.Rebuilt || x.Newer != "0.21.2" || x.ImageVersion != "0.21.1" || x.ImageUpdate != "0.21.2" {
		t.Fatalf("后续镜像更新丢失：%+v", x)
	}
	if k, _ := autoKey("web-1", x); k != "web-1/catalog@0.20.2-1^0.21.2" {
		t.Fatalf("不能因目录追平而重复提交曾被拒绝的标签：%s", k)
	}
	x.Newer = ""
	if k, _ := autoKey("web-1", x); k != "web-1/catalog@0.20.2-1#"+x.Remote {
		t.Fatalf("镜像构建的去重键改变了：%s", k)
	}
	plan, err := s.planAppAction(ctx, testOwner, appActionBody{Action: actUpdate, Targets: []appTarget{{Host: "web-1", Instance: "catalog"}}})
	if err != nil || !strings.Contains(plan.items[0].command, name+":0.21.2") {
		t.Fatalf("计划没有使用新的上游标签：%v", err)
	}
}

// 同名实例中，一台在换上游标签，另一台已经用这个标签、只需要拉取同标签的新构建。
func TestAppAutoUpstreamVersion(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	a, _ := s.apps.Get("aleph")
	a.Version = "0.25.0-1"
	a.Compose = "services:\n  aleph:\n    image: example/aleph:0.25.0\n"
	for _, host := range []string{"web-1", "web-2"} {
		installAs(t, s, host, "aleph", "home")
	}
	p, err := a.PlanUpdateRemoveOld(installedOf(t, s, "web-2", "home").Record, "", map[string]string{"example/aleph": "0.25.1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	runApproved(t, s, "web-2", p.Command)
	digest := "sha256:" + strings.Repeat("1", 64)
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodHead {
			w.Header().Set("Docker-Content-Digest", digest)
			return
		}
		io.WriteString(w, `{"tags":["0.25.1"]}`)
	}))
	defer reg.Close()
	s.appRegistry.RegistryBase = func(string) string { return reg.URL }
	if n, err := s.autoUpdateCheck(ctx); err != nil || n != 2 {
		t.Fatalf("新标签和重建应分开核对：%d %v", n, err)
	}
	var batch []kernel.AppApproval
	for _, key := range []string{"web-1/home@0.25.0-1^0.25.1", "web-2/home@0.25.0-1#" + digest} {
		r, err := s.Kernel.Get(s.appAuto.sent[key].Req)
		if err != nil || r.Snippet != "app-auto:aleph@0.25.1" || len(r.Targets) != 1 || r.Targets[0].Host != keyHost(key) ||
			!strings.Contains(r.Targets[0].Command, "example/aleph:0.25.1") || !strings.Contains(r.Intent, "home → 0.25.1") {
			t.Fatalf("自动请求与镜像不一致：%s %+v %v", key, r, err)
		}
		batch = append(batch, kernel.AppApproval{ID: r.ID, Digest: r.Digest})
	}
	if n, err := s.autoUpdateCheck(ctx); err != nil || n != 0 {
		t.Fatalf("待批请求不应重复：%d %v", n, err)
	}
	owner := testOwner
	owner.MaxLevel = risk.L3
	if _, err := s.Kernel.ApproveAppUpdates(ctx, batch, owner, kernel.Proof{Reauthed: true, Typed: "2"}); err != nil {
		t.Fatal(err)
	}
	for _, b := range batch {
		waitState(t, s, b.ID, kernel.StateDone)
	}
	if got := installedOf(t, s, "web-1", "home"); got.Version != a.Version || got.Tags["example/aleph"] != "0.25.1" {
		t.Fatalf("更新后应保留清单版本和实际标签：%+v", got)
	}
	// 只发布新的清单修订时，仍保留较新的镜像，审批里需要能看出到底改了什么。
	a.Version = "0.25.0-2"
	if n, err := s.autoUpdateCheck(ctx); err != nil || n != 1 {
		t.Fatalf("清单修订应该合单提交：%d %v", n, err)
	}
	r, err := s.Kernel.Get(s.appAuto.sent["web-1/home@0.25.0-2"].Req)
	if err != nil || r.Snippet != "app-auto:aleph@0.25.0-2" || !strings.Contains(r.Intent, "home → 0.25.0-2 (example/aleph:0.25.1)") {
		t.Fatalf("清单修订和保留的镜像都应写进说明：%+v %v", r, err)
	}
}

// 两次查询间首个标签变化，不能沿用旧的去重键。下一轮按新标签提交，命令保留其他镜像的更新。
func TestAppAutoUpstreamChanged(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	a, _ := s.apps.Get("aleph")
	a.Version = "0.25.0-1"
	a.Compose = "services:\n  aleph:\n    image: example/main:0.25.0\n  db:\n    image: example/db:0.25.0\n"
	installAs(t, s, "web-1", "aleph", "home")
	var calls atomic.Int32
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch {
		case req.Method == http.MethodHead:
			w.Header().Set("Docker-Content-Digest", "sha256:"+strings.Repeat("0", 64))
		case strings.Contains(req.URL.Path, "/db/"):
			io.WriteString(w, `{"tags":["0.25.1"]}`)
		case calls.Add(1) == 1:
			io.WriteString(w, `{"tags":["0.25.1"]}`)
		default:
			io.WriteString(w, `{"tags":["0.25.2"]}`)
		}
	}))
	defer reg.Close()
	s.appRegistry.RegistryBase = func(string) string { return reg.URL }
	s.appRegistry.TTL = 0
	if n, err := s.autoUpdateCheck(ctx); err == nil || n != 0 || len(s.appAuto.sent) != 0 {
		t.Fatalf("不能按过时的版本提交或记为已提交：%d %v", n, err)
	}
	if n, err := s.autoUpdateCheck(ctx); err != nil || n != 1 {
		t.Fatalf("下次检查应按新标签提交：%d %v", n, err)
	}
	r, err := s.Kernel.Get(s.appAuto.sent["web-1/home@0.25.0-1^0.25.2"].Req)
	if err != nil || r.Snippet != "app-auto:aleph@0.25.2" || !strings.Contains(r.Targets[0].Command, "example/main:0.25.2") || !strings.Contains(r.Targets[0].Command, "example/db:0.25.1") {
		t.Fatalf("多镜像更新不符：%+v %v", r, err)
	}
}

func TestAppAutoDependencyTags(t *testing.T) {
	for _, test := range []struct {
		name         string
		first, later string
	}{
		{"依赖标签变化", "1.0.1", "1.0.2"},
		{"依赖标签消失", "1.0.1", "1.0.0"},
		{"首次查询失败", "", "1.0.0"},
		{"依赖查询失败", "1.0.0", ""},
		{"依赖标签不变", "1.0.1", "1.0.1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := appSetup(t)
			ctx := context.Background()
			a, _ := s.apps.Get("aleph")
			a.Version = "0.25.0-1"
			a.Compose = "services:\n  aleph:\n    image: example/main:0.25.0\n  db:\n    image: example/db:1.0.0\n"
			installAs(t, s, "web-1", "aleph", "home")
			var calls atomic.Int32
			reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				switch {
				case req.Method == http.MethodHead:
					w.Header().Set("Docker-Content-Digest", "sha256:"+strings.Repeat("0", 64))
				case strings.Contains(req.URL.Path, "/db/"):
					tag := test.later
					if calls.Add(1) == 1 {
						tag = test.first
					}
					if tag == "" {
						w.WriteHeader(http.StatusBadGateway)
						return
					}
					io.WriteString(w, `{"tags":["`+tag+`"]}`)
				default:
					// 主镜像有新大版本也不能漏查后面的依赖。
					io.WriteString(w, `{"tags":["0.25.1","1.0.0"]}`)
				}
			}))
			defer reg.Close()
			s.appRegistry.RegistryBase = func(string) string { return reg.URL }
			s.appRegistry.TTL = 0
			n, err := s.autoUpdateCheck(ctx)
			if test.first == test.later {
				if err != nil || n != 1 {
					t.Fatalf("目标不变应该正常提交：%d %v", n, err)
				}
			} else if err == nil || n != 0 || len(s.appAuto.sent) != 0 {
				t.Fatalf("依赖无法核对时不能提交或写入去重记录：%d %v", n, err)
			}
			if test.later == "" {
				p, err := s.planAppAction(ctx, testOwner, appActionBody{Action: actUpdate, Targets: []appTarget{{Host: "web-1", Instance: "home"}}})
				if err != nil || !strings.Contains(p.items[0].command, "example/main:0.25.1") || !strings.Contains(p.items[0].command, "example/db:1.0.0") {
					t.Fatalf("手动计划仍应使用查到的镜像：%v", err)
				}
			}
		})
	}
}

func TestAppAutoUpdate(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	installOld(t, s, "web-1")
	installOld(t, s, "web-2")

	n, err := s.autoUpdateCheck(ctx)
	if err != nil || n != 1 {
		t.Fatalf("应该为两台主机合并提交 1 个更新请求，得到 %d，%v", n, err)
	}
	var req *kernel.Request
	for _, r := range s.Kernel.List(10) {
		if r.Actor.Kind == kernel.System {
			req = r
		}
	}
	if req == nil || req.State != kernel.StatePending || len(req.Targets) != 2 || req.Level != risk.L1 || !strings.Contains(req.Intent, "更新应用实例 cache") {
		t.Fatalf("自动发起的请求不对：%+v", req)
	}
	// 系统身份不能批准任何东西。
	if _, err := s.Kernel.Approve(ctx, req.ID, appAutoActor, kernel.Proof{Digest: req.Digest}); err == nil {
		t.Fatal("系统身份不应能批准")
	}
	// 还在等批准：再查一次不重复提交。
	if n, _ := s.autoUpdateCheck(ctx); n != 0 {
		t.Fatalf("等批准时不应重复提交，提交了 %d 个", n)
	}
	// 人拒绝之后：这个版本不再打扰。
	if _, err := s.Kernel.Deny(ctx, req.ID, testOwner, "先不更新"); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.autoUpdateCheck(ctx); n != 0 {
		t.Fatalf("被拒绝的版本不应再提交，提交了 %d 个", n)
	}
	// 过期或失败的，隔一天再提交。
	for k, v := range s.appAuto.sent {
		v.At = v.At.Add(-25 * time.Hour)
		s.appAuto.sent[k] = v
	}
	if n, _ := s.autoUpdateCheck(ctx); n != 0 {
		t.Fatalf("拒绝过的版本过了一天也不应再提交，提交了 %d 个", n)
	}
	redis, _ := s.apps.Get("redis")
	s.appAuto.sent = map[string]appAutoSent{"web-1/cache@" + redis.Version: {Req: "rq_gone", At: time.Now().Add(-25 * time.Hour)}}
	n, err = s.autoUpdateCheck(ctx)
	if err != nil || n != 1 {
		t.Fatalf("找不到上次的请求、过了一天，应重新提交：%d %v", n, err)
	}
	// 批准后执行，主机上的版本变新，再查就没有更新了。
	for _, r := range s.Kernel.List(10) {
		if r.Actor.Kind == kernel.System && r.State == kernel.StatePending {
			if _, err := s.Kernel.Approve(ctx, r.ID, testOwner, kernel.Proof{Digest: r.Digest, Reauthed: true, Typed: r.Confirm}); err != nil {
				t.Fatal(err)
			}
			waitState(t, s, r.ID, kernel.StateDone)
		}
	}
	s.appAuto.sent = map[string]appAutoSent{}
	if n, _ := s.autoUpdateCheck(ctx); n != 0 {
		t.Fatalf("都更新过了，不应再提交，提交了 %d 个", n)
	}

	// 版本没变、但镜像仓库里同一个标签有了新构建：提交一次“更新”（重新拉取），等批准时不重复。
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/manifests/8-alpine") {
			w.Header().Set("Docker-Content-Digest", "sha256:fresh")
			return
		}
		w.WriteHeader(404)
	}))
	defer reg.Close()
	s.appRegistry.RegistryBase = func(string) string { return reg.URL }
	hs := s.installedOn(ctx, appAutoActor, []string{"web-1"})
	if len(hs[0].Installed) != 1 || !hs[0].Installed[0].Rebuilt || hs[0].Installed[0].Update != "" {
		t.Fatalf("应识别出镜像有新构建：%+v", hs[0].Installed)
	}
	if n, err := s.autoUpdateCheck(ctx); err != nil || n != 1 {
		t.Fatalf("新构建应自动发起 1 个更新请求，得到 %d %v", n, err)
	}
	if n, _ := s.autoUpdateCheck(ctx); n != 0 {
		t.Fatalf("同一个新构建在等批准时不应重复提交，提交了 %d 个", n)
	}
}

// 自动发起的更新可以先备份、成功后删旧镜像：还是一条 L1 的普通命令，备份没成功就不更新。
func TestAppAutoOptions(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	installOld(t, s, "web-1")
	put := func(role, body string) int {
		r := httptest.NewRequest("PUT", "/api/v1/apps/autoupdate/options", strings.NewReader(body))
		w := httptest.NewRecorder()
		s.appAutoOptions(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: role}, CreatedAt: time.Now()})))
		return w.Code
	}
	if code := put("viewer", `{"backup":true,"removeOld":true}`); code != 403 {
		t.Fatalf("只有所有者能改：%d", code)
	}
	if code := put("owner", `{"backup":true,"removeOld":true}`); code != 200 {
		t.Fatalf("所有者改设置：%d", code)
	}
	entries, _ := s.Kernel.Audit().After(ctx, 0, 100)
	if !slices.ContainsFunc(entries, func(e audit.Record) bool {
		return strings.Contains(string(e.Body), "自动更新应用时先备份数据，成功后删除旧镜像")
	}) {
		t.Fatal("改设置应写审计")
	}
	s.loadAppAuto() // 重启后还在
	if n, err := s.autoUpdateCheck(ctx); err != nil || n != 1 {
		t.Fatalf("应提交 1 个：%d %v", n, err)
	}
	i := slices.IndexFunc(s.Kernel.List(10), func(r *kernel.Request) bool { return r.Actor.ID == appAutoActor.ID })
	r := s.Kernel.List(10)[i]
	cmd := r.Targets[0].Command
	at := []int{strings.Index(cmd, "# hostower app-backup "), strings.Index(cmd, " pull && "), strings.Index(cmd, "docker rmi ")}
	if check := strings.Index(cmd, "cat app.json"); check < 0 || check > at[0] {
		t.Fatal("备份前应先核对安装记录")
	}
	if r.Kind != "command" || r.Level != risk.L1 || at[0] < 0 || at[0] > at[1] || at[1] > at[2] || r.Targets[0].TimeoutSec != 6*3600 {
		t.Fatalf("命令不对：%s %s %v %d\n%s", r.Kind, r.Level, at, r.Targets[0].TimeoutSec, cmd)
	}
	if !strings.HasSuffix(r.Intent, "，先备份数据，成功后删除旧镜像") {
		t.Fatalf("说明不对：%s", r.Intent)
	}
	if out, err := exec.Command("sh", "-n", "-c", cmd).CombinedOutput(); err != nil {
		t.Fatalf("命令语法不对：%v %s", err, out)
	}
	if _, err := s.Kernel.Approve(ctx, r.ID, testOwner, kernel.Proof{Digest: r.Digest}); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, r.ID, kernel.StateDone)
	if st, err := s.backupState(ctx, testOwner, "web-1", "cache", nil); err != nil || len(st.Backups) != 1 {
		t.Fatalf("更新前应留下一份备份：%v %v", st, err)
	}
	if hs := s.installedOn(ctx, appAutoActor, []string{"web-1"}); hs[0].Installed[0].Update != "" {
		t.Fatal("备份之后应接着更新")
	}
}

// 人手动更新之后，还在等批准的自动更新请求用不着了：撤回它，不留一个“已经完成”的更新等人批准。
func TestAppAutoWithdrawStale(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	installOld(t, s, "web-1")
	if n, err := s.autoUpdateCheck(ctx); err != nil || n != 1 {
		t.Fatalf("应提交 1 个自动更新请求，得到 %d %v", n, err)
	}
	var auto *kernel.Request
	for _, r := range s.Kernel.List(10) {
		if r.Actor.ID == appAutoActor.ID {
			auto = r
		}
	}
	if auto == nil || auto.State != kernel.StatePending {
		t.Fatalf("自动更新请求不对：%+v", auto)
	}
	// 还需要更新：不撤回。
	if n := s.withdrawStale(ctx); n != 0 {
		t.Fatalf("实例还没更新，不应撤回，撤回了 %d 个", n)
	}
	// 人自己点了更新并批准执行。
	redis, _ := s.apps.Get("redis")
	p, err := s.planAppAction(ctx, testOwner, appActionBody{Action: actUpdate, Version: redis.Version, Targets: []appTarget{{Host: "web-1", Instance: "cache"}}})
	if err != nil {
		t.Fatal(err)
	}
	reqs, err := s.submitPlanned(ctx, testOwner, p.plan, kernel.Strategy{}, p.intent, "")
	if err != nil || len(reqs) != 1 {
		t.Fatalf("手动更新提交失败：%v", err)
	}
	r := reqs[0]
	if _, err := s.Kernel.Approve(ctx, r.ID, testOwner, kernel.Proof{Digest: r.Digest, Reauthed: true, Typed: r.Confirm}); err != nil {
		t.Fatal(err)
	}
	done := waitState(t, s, r.ID, kernel.StateDone)
	if !s.touchesPendingAuto(done) {
		t.Fatal("手动更新动过有自动更新请求在等的主机，应触发检查")
	}
	if n := s.withdrawStale(ctx); n != 1 {
		t.Fatalf("实例已经更新过，应撤回 1 个，撤回了 %d 个", n)
	}
	if got, _ := s.Kernel.Get(auto.ID); got.State != kernel.StateCancelled {
		t.Fatalf("自动更新请求应被取消，现在是 %s", got.State)
	}
	// 撤回之后也不会再提交。
	if n, _ := s.autoUpdateCheck(ctx); n != 0 {
		t.Fatalf("已经是新版本，不应再提交，提交了 %d 个", n)
	}
}

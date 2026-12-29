package apps

import (
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func bindingFixture(t *testing.T) (HermesBinding, Record, Record) {
	t.Helper()
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	b := HermesBinding{
		Version: 1, ID: fmt.Sprintf("%x", nonce),
		AlephHost: "web-1", Aleph: "catalog", HermesHost: "web-1", Hermes: "hermes-a",
	}
	b.AlephURL = b.localURL(b.Aleph, "8660")
	b.HermesURL = b.localURL(b.Hermes, "8642")
	a := Record{App: "aleph", Version: "0.17.0-1", Instance: b.Aleph, Type: TypeCompose, Envs: []string{"ALEPH_KEY"}, Params: map[string]string{"port": "8660"}}
	h := Record{App: "hermes-docker", Version: "1.1.1-2", Instance: b.Hermes, Type: TypeCompose, Envs: []string{"HERMES_API_KEY"}, Params: map[string]string{"port": "8642"}}
	return b, a, h
}

type bindingCompose struct {
	Services map[string]struct {
		Ports       []string
		Labels      map[string]string
		Environment map[string]string
		Networks    map[string]struct{ Aliases []string }
	}
	Networks map[string]struct {
		Name     string
		External bool
	}
}

func TestHermesBinding(t *testing.T) {
	b, a, h := bindingFixture(t)
	for _, rec := range []Record{a, h} {
		app, _ := catalog(t).Get(rec.App)
		x, err := app.PlanBinding(rec, &b)
		if err != nil {
			t.Fatal(err)
		}
		var doc bindingCompose
		if err := yaml.Unmarshal([]byte(x.Compose), &doc); err != nil {
			t.Fatal(err)
		}
		svc := doc.Services[bindingService(rec.App)]
		_, hasDefault := svc.Networks["default"]
		aliases := svc.Networks["binding"].Aliases
		if !hasDefault || len(aliases) != 1 || aliases[0] != rec.Instance+"-"+b.network() || svc.Labels["com.hostower.binding"] != b.ID ||
			doc.Networks["binding"].Name != b.network() || !doc.Networks["binding"].External ||
			len(svc.Ports) != 1 || len(x.Secrets) != 0 || x.BindingRecord == nil || *x.BindingRecord.Binding != b {
			t.Fatal("专网、默认网络、容器归属或端口不符合预期", rec.App)
		}
		if rec.App == "hermes-docker" && (svc.Environment["HERMES_ALEPH_URL"] != b.AlephURL ||
			svc.Environment["HERMES_ALEPH_BINDING"] != b.ID || svc.Environment["HERMES_ALEPH_PEER"] != a.Instance ||
			x.BindingRecord.Params["aleph_url"] != "") {
			t.Fatal("没有单独设置受管插件配置")
		}
		current := *x.BindingRecord
		rotate := map[string]string{"api_key": "next", "key": "next"}
		if _, err := app.PlanConfigure(current, nil, rotate); err == nil {
			t.Error("允许更换绑定中的接口密钥或加密口令")
		}
		for _, action := range []string{ActStart, ActRestart} {
			cmd, err := PlanAction(current, "", action)
			if err != nil || !strings.Contains(cmd, "ab_open") || !strings.Contains(cmd, BindingContainer(current)) {
				t.Error("重建未核对专网或容器归属", err)
			}
		}
		for _, op := range []string{"重复绑定", "改设置", "升级"} {
			var y *Install
			switch op {
			case "重复绑定":
				y, err = app.PlanBinding(current, &b)
			case "改设置":
				y, err = app.PlanConfigure(current, nil, nil)
			case "升级":
				y, err = app.PlanUpdate(current, "")
			}
			if err != nil || y.Compose != x.Compose || !strings.Contains(y.Command, searchRevision(recordJSON(current))) {
				t.Fatalf("%s 未保留绑定或版本检查 %v", op, err)
			}
		}
		if _, err := PlanAction(current, "", ActPurge); err == nil {
			t.Error("允许直接删除绑定中的容器")
		}
		y, err := app.PlanBinding(current, nil)
		if err != nil || strings.Contains(y.Compose, b.ID) || strings.Contains(y.Compose, "HERMES_ALEPH_URL") || y.BindingRecord.Binding != nil {
			t.Fatal("解绑时遗留受管配置", err)
		}
	}
}

func TestBindingRemote(t *testing.T) {
	b, a, h := bindingFixture(t)
	b.HermesHost = "web-2"
	// 只渲染清单，不访问主机。
	b.AlephURL = "http://10.0.0.1:8660"  // hygiene:allow 内网测试地址
	b.HermesURL = "http://10.0.0.2:8642" // hygiene:allow 内网测试地址
	for _, rec := range []Record{a, h} {
		app, _ := catalog(t).Get(rec.App)
		_, endpoint, internal := b.endpoint(rec.App)
		ip, port := bindingTunnel(endpoint)
		for _, bind := range []string{BindLocal, BindAll, ip} {
			rec.Params["bind"] = bind
			x, err := app.PlanBinding(rec, &b)
			if err != nil {
				t.Fatal(err)
			}
			var doc bindingCompose
			if err := yaml.Unmarshal([]byte(x.Compose), &doc); err != nil {
				t.Fatal(err)
			}
			svc := doc.Services[bindingService(rec.App)]
			if len(doc.Networks) > 0 || strings.Contains(x.Command, "docker network create") || !contains(svc.Ports, bind+":"+port+":"+internal) ||
				(bind == BindLocal && !contains(svc.Ports, ip+":"+port+":"+internal)) || (bind != BindLocal && len(svc.Ports) != 1) {
				t.Fatal("隧道监听不正确", svc.Ports)
			}
			if _, err := app.PlanConfigure(*x.BindingRecord, map[string]string{"port": "8201"}, nil); err == nil {
				t.Error("允许单方面换端口")
			}
		}
	}
}

func TestBindingChecks(t *testing.T) {
	b, a, h := bindingFixture(t)
	aleph, _ := catalog(t).Get(a.App)
	hermes, _ := catalog(t).Get(h.App)
	for _, change := range []func(*HermesBinding){
		func(v *HermesBinding) { v.Version++ },
		func(v *HermesBinding) { v.ID = "short" },
		func(v *HermesBinding) { v.AlephHost = "other" },
		func(v *HermesBinding) { v.Hermes = "other" },
		func(v *HermesBinding) { v.Aleph = "x;exit" },
		func(v *HermesBinding) { v.AlephURL = "http://example.com:8660" },
		func(v *HermesBinding) { v.HermesURL += "/" },
		func(v *HermesBinding) { v.HermesURL = "http://127.0.0.1:8642" },
	} {
		v := b
		change(&v)
		if _, err := hermes.PlanBinding(h, &v); err == nil {
			t.Errorf("接受错误绑定 %+v", v)
		}
	}
	h.Params["aleph_url"] = "https://catalog.example.com"
	if _, err := hermes.PlanBinding(h, &b); err == nil {
		t.Error("覆盖了既有手填地址")
	}
	b.AlephURL = h.Params["aleph_url"]
	if _, err := aleph.PlanBinding(a, &b); err == nil {
		t.Error("接受其他实例的 HTTPS 地址")
	}
	a.Params["public_url"] = b.AlephURL
	if _, err := aleph.PlanBinding(a, &b); err != nil {
		t.Fatal(err)
	}
	x, err := hermes.PlanBinding(h, &b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hermes.PlanConfigure(*x.BindingRecord, map[string]string{"aleph_url": ""}, nil); err == nil {
		t.Error("允许单方面清空原地址")
	}
	other, _, _ := bindingFixture(t)
	if _, err := hermes.PlanBinding(*x.BindingRecord, &other); err == nil {
		t.Error("允许替换其他绑定")
	}
	y, err := hermes.PlanBinding(*x.BindingRecord, nil)
	if err != nil || !strings.Contains(y.Compose, b.AlephURL) || strings.Contains(y.Compose, "HERMES_ALEPH_BINDING:") {
		t.Fatal("未保留原手填配置", err)
	}
}

func TestBindingIPv6(t *testing.T) {
	b, a, h := bindingFixture(t)
	b.HermesHost = "web-2"
	b.AlephURL = "https://[2001:db8::1]:8660"
	b.HermesURL = "https://[2001:db8::2]"
	a.Params["public_url"] = b.AlephURL
	h.Params["aleph_url"] = b.AlephURL
	for _, rec := range []Record{a, h} {
		app, _ := catalog(t).Get(rec.App)
		if _, err := app.PlanBinding(rec, &b); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBindingRestore(t *testing.T) {
	b, a, _ := bindingFixture(t)
	bound := a
	bound.Binding = &b
	plan := AppRestore{
		Rec: a, Backup: AppBackup{Name: "20261221T033000Z", Record: &bound, Items: []string{"volume:" + a.Instance + "_data"}},
	}
	if _, err := plan.Steps(); err != errBindingRestore {
		t.Fatal("解绑后不应从卷恢复旧绑定", err)
	}
	plan.Rec = bound
	steps, err := plan.Steps()
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range steps {
		if !strings.Contains(step.Command, searchRevision(recordJSON(bound))) {
			t.Error("审批后未核对原绑定")
		}
	}
	other, _, _ := bindingFixture(t)
	plan.Rec.Binding = &other
	if _, err := plan.Steps(); err != errBindingRestore {
		t.Fatal("不应向另一绑定恢复凭据", err)
	}
}

func TestManagedPluginHTTP(t *testing.T) {
	runAlephConfig(t, alephPluginTestSource(t)+`
binding=secrets.token_hex(16)
local=f"http://catalog-hw-ab-{binding[:20]}:8660"
tunnel="http://10.0.0.1:8660"  # hygiene:allow 内网测试地址
def denied(origin):
    try:
        _endpoint(origin)
    except ValueError:
        return
    raise AssertionError(origin)
os.environ.pop("HERMES_ALEPH_BINDING",None)
os.environ.pop("HERMES_ALEPH_PEER",None)
denied(local)
denied(tunnel)
assert "binding" not in _targets("a",local,{})[1]
os.environ["HERMES_ALEPH_BINDING"]=binding
os.environ["HERMES_ALEPH_PEER"]="catalog"
assert _targets("a",local,{})[1]["binding"] == binding
for s in (local,tunnel,"https://catalog.example.com","https://[2001:db8::1]:8660"):
    assert _endpoint(s)==s+"/agent-resources"
for s in (local+"/", local.replace("catalog","other"),local+"?x", local.replace("8660","8661"), "http://127.0.0.1:8660", "http://example.com:8660", "http://192.0.2.1:8660",tunnel+"/"):
    denied(s)
for s in ("https://[::1]", "https://[::ffff:127.0.0.1]", "https://[2001:db8::1%zone]"):
    denied(s)
`)
}

// 在隔离目录执行两个实例的完整计划，只替换 Docker 和文件锁。不需要 Docker 服务。
func TestBindingRollback(t *testing.T) {
	sh, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("没有 bash")
	}
	b, a, h := bindingFixture(t)
	c := catalog(t)
	home := t.TempDir()
	dir := func(rec Record) string { return filepath.Join(home, ".hostower", "apps", rec.Instance) }
	for _, rec := range []Record{a, h} {
		if err := os.MkdirAll(dir(rec), 0700); err != nil {
			t.Fatal(err)
		}
		for name, content := range map[string]string{"app.json": recordJSON(rec) + "\n", "compose.yaml": "initial\n"} {
			if err := os.WriteFile(filepath.Join(dir(rec), name), []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	const fake = `
export HOME="$PWD"
apps="$HOME/.hostower/apps"
flock() { return 0; }
docker() {
  local ctr="${!#}" svc=aleph suffix=""
  case "$1" in
    inspect)
      if read -r unexpected; then return 1; fi
      if [ "$ctr" = hermes-a ]; then svc=hermes; fi
      if [ -f "$apps/$ctr/active" ]; then suffix=" $id"; fi
      if [ "$scenario" = switched ]; then svc=other; fi
      echo "/$ctr $ctr $ctr $svc$suffix" ;;
    compose)
      case " $* " in
        *" up -d "*)
          echo "up:$4" >> "$apps/log"
          if grep -q 'com.hostower.binding:' compose.yaml; then
            touch active
          else
            rm -f active
          fi
          if [ "$scenario" = fail ]; then scenario=; return 1; fi ;;
        *" version "*|*" pull "*) true ;;
        *) return 1 ;;
      esac ;;
    network)
      case "$2" in
        create)
          [ ! -f "$apps/network" ] || return 1
          touch "$apps/network"
          echo netid ;;
        inspect)
          [ -f "$apps/network" ] || return 1
          case "$4" in
            *Internal*) if [ "$scenario" = foreign ]; then echo "wrong"; else echo "$net bridge true $id"; fi ;;
            *Containers*)
              for name in catalog hermes-a; do
                if [ -f "$apps/$name/active" ]; then echo "$name"; fi
              done
              if [ "$scenario" = shared ]; then echo third; fi ;;
            *Id*) echo netid ;;
            *) return 1 ;;
          esac ;;
        rm) [ "$3" = netid ] && rm -f "$apps/network" ;;
        ls) true ;;
        *) return 1 ;;
      esac ;;
    *) return 1 ;;
  esac
}
`
	run := func(rec Record, binding *HermesBinding, scenario string) Record {
		t.Helper()
		app, _ := c.Get(rec.App)
		plan, err := app.PlanBinding(rec, binding)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir(rec), "app.json")
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		p := exec.Command(sh, "-s")
		p.Dir = home
		p.Stdin = strings.NewReader(fake + "\nid=" + b.ID + "\nnet=" + b.network() + "\nscenario=" + scenario + "\n" + plan.Command + "\n")
		out, err := p.CombinedOutput()
		if (err == nil) != (scenario == "") {
			t.Fatalf("%s %s 执行结果异常 %v %s", rec.App, scenario, err, out)
		}
		expected := string(before)
		if scenario == "" {
			rec = *plan.BindingRecord
			expected = recordJSON(rec) + "\n"
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != expected {
			t.Fatalf("%s %s 记录被意外改写 %v", rec.App, scenario, err)
		}
		return rec
	}
	check := func(name string, present bool) {
		t.Helper()
		if _, err := os.Stat(filepath.Join(home, ".hostower", "apps", name)); (err == nil) != present {
			t.Fatalf("%s 存在应为 %t，实际 %v", name, present, err)
		}
	}
	run(a, &b, "missing-key")
	check("network", false)
	if err := os.WriteFile(filepath.Join(dir(a), ".env"), []byte("ALEPH_KEY="+rand.Text()+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run(a, &b, "switched")
	check("log", false)
	run(a, &b, "fail")
	check("network", false)
	check("catalog/active", false)
	bound := run(a, &b, "")
	p := exec.Command(sh, "-s")
	p.Dir = home
	p.Stdin = strings.NewReader(fake + bindingInstallGuard(a.Instance) + "echo overwrite\n")
	if out, err := p.CombinedOutput(); err == nil || !strings.Contains(string(out), errBindingInUse.Error()) {
		t.Fatalf("未拒绝同名重装 %v %s", err, out)
	}
	check("network", true)
	check("catalog/active", true)
	run(a, &b, "stale")
	run(h, &b, "foreign")
	run(h, &b, "shared")
	run(h, &b, "fail")
	check("network", true)
	check("hermes-a/active", false)
	connected := run(h, &b, "")
	check("hermes-a/active", true)
	run(connected, nil, "fail")
	check("hermes-a/active", true)
	run(connected, nil, "")
	check("network", true)
	check("hermes-a/active", false)
	run(bound, nil, "")
	check("network", false)
	check("catalog/active", false)
}

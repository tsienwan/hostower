package apps

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func TestAlephResourceEndpoints(t *testing.T) {
	for _, host := range []string{"example.com", "search.example.com:8443", "192.0.2.1", "[2001:db8::1]:8660"} {
		if !validAlephURL("https://" + host + "/agent-resources") {
			t.Errorf("拒绝合法地址 %q", host)
		}
	}
	for _, url := range []string{"http://example.com/agent-resources", "https://x@example.com/agent-resources",
		"https://example.com/agent-resources?", "https://example.com/agent-resources#", "https://example.com/agent-resources/",
		"https://example.com/%61gent-resources", "https://example.com/a/../agent-resources", "https://example.com:65536/agent-resources",
		"https://example.com:0/agent-resources", "https://example.com/agent-memory", "https://127.0.0.1/agent-resources", "https://[::1]/agent-resources",
		"https://localhost/agent-resources", "https://demo.localhost/agent-resources", "https://example.com;id/agent-resources"} {
		if validAlephURL(url) {
			t.Errorf("接受非法地址 %q", url)
		}
	}
}

func TestAlephResources(t *testing.T) {
	local := AlephResources{Instance: "hermes-a", Local: "catalog", Mode: "search", Op: "connect"}
	for _, change := range []func(*AlephResources){
		func(x *AlephResources) { x.Op = "delete" },
		func(x *AlephResources) { x.Instance = "a;id" },
		func(x *AlephResources) { x.Profile = "../writer" },
		func(x *AlephResources) { x.Profile = "default" },
		func(x *AlephResources) { x.Local = "a;id" },
		func(x *AlephResources) { x.Local = x.Instance },
		func(x *AlephResources) { x.Mode = "all" },
		func(x *AlephResources) { x.Endpoint = "https://example.com/agent-resources" },
		func(x *AlephResources) { x.Op = "disconnect" },
	} {
		x := local
		change(&x)
		if _, err := x.Command(); err == nil {
			t.Errorf("应拒绝 %+v", x)
		}
	}
	check := func(cmd string) {
		t.Helper()
		if runtime.GOOS != "windows" {
			p := exec.Command("sh", "-n")
			p.Stdin = strings.NewReader(cmd)
			if b, err := p.CombinedOutput(); err != nil {
				t.Fatalf("命令语法错误 %v %s", err, b)
			}
		}
	}
	for _, p := range []string{"", "writer"} {
		for _, op := range []string{"connect", "check", "recover", "disconnect"} {
			x := AlephResources{Instance: local.Instance, Profile: p, Op: op}
			if op == "connect" {
				x.Local = local.Local
				x.Mode = "confirm"
			}
			cmd, err := x.Command()
			if err != nil {
				t.Fatal(err)
			}
			check(cmd)
			if risk.New().Classify(cmd).Level == risk.L0 {
				t.Errorf("不应判成只读 %s", op)
			}
			if !strings.Contains(cmd, "docker exec -i -u hermes") || strings.Contains(cmd, "docker restart") != (p == "" && op != "check") {
				t.Errorf("错误的重载范围 %s %s", op, p)
			}
			if strings.Contains(cmd, "docker network create --internal") != (op == "connect") {
				t.Errorf("不应在 %s 时改变网络", op)
			}
		}
	}
	if cmd, err := (AlephResources{Instance: local.Instance, Op: "connect", Mode: "auto", Endpoint: "https://example.com/agent-resources"}).Command(); err != nil || strings.Contains(cmd, "network create") {
		t.Fatal("远程地址不应创建网络")
	}
	for app, role := range map[string]string{"aleph": "peer", "hermes-docker": "hermes", "hermes": "", "hindsight": ""} {
		s := alephRejoin(Record{Instance: "example", App: app})
		if role == "" && s != "" || role != "" && !strings.Contains(s, "label=com.hostower.aleph."+role+"=example") {
			t.Errorf("补网范围错误 %s", app)
		}
		check("true" + s)
		purge := alephNetworks(Record{Instance: "example", App: app}, true)
		if strings.Contains(purge, "docker network rm") != (role != "") || strings.Contains(purge, "docker network connect") {
			t.Errorf("删除数据时清理了其他应用的网络或重新连上网络 %s", app)
		}
		check("true" + purge)
		for _, action := range []string{ActUninstall, ActPurge} {
			cmd, err := PlanAction(Record{Type: TypeCompose, App: app, Instance: "example"}, "", action)
			if err != nil || strings.Contains(cmd, "docker network rm") != (role != "") {
				t.Errorf("卸载时未正确回收专网 %s %s", app, action)
			}
		}
	}
	cmd, _ := local.Command()
	if i, j := strings.Index(cmd, "run status"), strings.Index(cmd, "docker network create"); i < 0 || j < i || !strings.Contains(cmd[i:j], "&& owned; then drop") {
		t.Fatal("创建专网之前应先清理无配置的孤立网络")
	}
	cmd, _ = (AlephResources{Instance: local.Instance, Op: "recover"}).Command()
	if !strings.Contains(cmd, `[ "$status" = drop ]; then drop`) || !strings.Contains(cmd, "run commit") {
		t.Fatal("恢复初次接入时应在提交前清理孤立网络")
	}
}

// 只模拟 Docker 和容器返回的状态，实际运行网关生成的恢复命令。
func TestAlephRecoverBeforeJournal(t *testing.T) {
	sh, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("没有 bash")
	}
	cmd, err := (AlephResources{Op: "recover", Instance: "hermes-a", Profile: "writer"}).Command()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".hostower", "apps", "hermes-a")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	const fake = `
export HOME="$PWD"
flock() { return 0; }
docker() {
  case "$1" in
    inspect) if [ "$2" = --type ]; then echo 'hermes-a hermes'; else echo true; fi ;;
    exec)
      echo "run:${10}" >&2
      case "${10}" in
        recover-status) case "$scenario" in pending) echo pending;; refused) return 1;; *) echo empty;; esac ;;
        rollback) echo keep ;;
        idle|reload-profile|ready|commit) true ;;
        *) return 1 ;;
      esac ;;
    network)
      case "$2" in
        inspect)
          case "$4" in
            *Internal*) case "$scenario" in missing) return 1;; other) echo "true $net hermes-b";; *) echo "true $net hermes-a";; esac ;;
            *peer*) echo catalog ;;
            *Containers*) echo 'hermes-a catalog'; if [ "$scenario" = shared ]; then echo third; fi ;;
          esac ;;
        disconnect|rm) echo "change:$2" >&2 ;;
        *) return 1 ;;
      esac ;;
    *) return 1 ;;
  esac
}
`
	for _, scenario := range []string{"orphan", "pending", "refused", "missing", "other", "shared"} {
		t.Run(scenario, func(t *testing.T) {
			p := exec.Command(sh, "-s")
			p.Dir, p.Stdin = home, strings.NewReader(fake+"scenario="+scenario+"\n"+cmd+"\n")
			b, err := p.CombinedOutput()
			out := string(b)
			orphan, pending := scenario == "orphan", scenario == "pending"
			if (err == nil) != (orphan || pending) || strings.Contains(out, "change:") != orphan ||
				strings.Contains(out, "change:rm") != orphan || strings.Contains(out, "run:rollback") != pending ||
				strings.Contains(out, "run:reload-profile") != pending || strings.Contains(out, "run:commit") != pending {
				t.Fatalf("恢复范围不符 %v %s", err, out)
			}
		})
	}
}

// 用 JSON 表示 YAML 的同一组对象，不要求测试机器安装容器里的 Python 依赖。
func TestAlephConfigRecovery(t *testing.T) {
	py, err := exec.LookPath("python3")
	if runtime.GOOS == "windows" {
		// WindowsApps 的 python3 可能只是商店占位程序，优先使用 Python 启动器。
		if launcher, e := exec.LookPath("py"); e == nil {
			py, err = launcher, nil
		}
	}
	if err != nil {
		t.Skip("没有 python3")
	}
	src := strings.Replace(alephResourcesPy, "from ruamel.yaml import YAML", `
class YAML:
    def load(self, raw):
        return json.loads(raw)
    def dump(self, value, out):
        json.dump(value, out)
`, 1)
	src, _, _ = strings.Cut(src, "if __name__ ==")
	src += `
import secrets, contextlib
url = "http://example.com:8660/agent-resources"
key = "aleph_res_"+secrets.token_urlsafe(32)
inspect_grant = lambda url, key, mode: dict(version=1, url=url, mode=mode, grant=secrets.token_hex(8), limit=3)
separate_grant = lambda *args: None
home = Path.cwd()
def recovery_status():
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        apply_change(home, "recover-status", "", "")
    return out.getvalue().strip()
for tool, entry in (({"aleph_resources":{}}, ""), ({"custom":{"url":url}}, ""), ({"hostower_aleph":{}}, ""),
                    ({}, TOKEN+"="+key), ({}, "CUSTOM_TOKEN="+key)):
    (home/"config.yaml").write_text(json.dumps({"mcp_servers":tool}))
    (home/".env").write_text(entry)
    try:
        recovery_status()
    except Refused:
        pass
    else:
        raise AssertionError("手工配置不能被当成孤立网络")
    assert (home/".env").read_text()==entry
(home/".env").unlink()
for initial in (b"", b"null", b'{"mcp_servers":null}', b'{"mcp_servers":{"custom":{"command":"example"}}}'):
    (home/"config.yaml").write_bytes(initial)
    assert recovery_status()=="empty"
    sys.stdin = io.StringIO(key)
    apply_change(home, "connect", "search", url)
    assert recovery_status()=="pending"
    try:
        apply_change(home, "status", "", "")
    except Refused:
        pass
    else:
        raise AssertionError("存在待恢复记录时不应继续接入")
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        apply_change(home, "rollback", "", "")
    assert out.getvalue().strip()=="drop"
    assert (home/".hostower-aleph-pending.json").exists()
    apply_change(home, "commit", "", "")
    assert not (home/".hostower-aleph.json").exists()
    assert not (home/".hostower-aleph-pending.json").exists()
    assert key.encode() not in (home/".env").read_bytes()
    cfg = json.loads((home/"config.yaml").read_bytes())
    assert SERVICE not in cfg.get("mcp_servers", {})
    if b'custom' in initial:
        assert cfg["mcp_servers"]["custom"]["command"]=="example"

sys.stdin = io.StringIO(key)
apply_change(home, "connect", "search", url)
apply_change(home, "commit", "", "")
try:
    recovery_status()
except Refused:
    pass
else:
    raise AssertionError("正常托管配置不能被当成孤立网络")

# 网关端口已打开也不代表目标助手已就绪。只查询目标助手的解析状态。
from types import SimpleNamespace
responses = [{"state":"starting", "attachable":False}, {"state":"ready", "attachable":True}]
def resolve(base, verb, params, timeout):
    assert verb=="resolve-profile" and params=={"home":str(home)}
    return responses.pop(0) if responses else {"state":"ready", "attachable":False}
sys.modules["gateway.control_socket"] = SimpleNamespace(query_gateway_control=resolve)
socket.create_connection = lambda *args: SimpleNamespace(close=lambda: None)
time.sleep = lambda _: None
wait_profile(home, 2)
assert responses==[]
try:
    wait_profile(home, 0.01)
except Refused:
    pass
else:
    raise AssertionError("网关未接管目标助手时不应通过")
`
	p := exec.Command(py, "-I", "-B", "-")
	p.Dir = t.TempDir()
	p.Stdin = strings.NewReader(src)
	if b, err := p.CombinedOutput(); err != nil {
		t.Fatalf("恢复配置失败 %v %s", err, b)
	}
}

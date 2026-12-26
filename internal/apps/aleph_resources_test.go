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
		"https://127.1/agent-resources", "https://0x7f.0.0.1/agent-resources", "https://0177.0.0.1/agent-resources",
		"https://[example.com]/agent-resources", "https://[192.0.2.1]/agent-resources", "https://demo.-host.example.com/agent-resources",
		"https://[::ffff:127.0.0.1]/agent-resources",
		"https://169.254.1.1/agent-resources", // hygiene:allow 验证禁止链路本地地址，不发起请求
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
func runAlephConfig(t *testing.T, script string) {
	t.Helper()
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
	src = strings.ReplaceAll(src, `Path("/opt/data")`, "Path.cwd()")
	// Windows 管道可能默认使用 GBK，按 Hermes 容器的 UTF-8 编码读写脚本和状态。
	p := exec.Command(py, "-I", "-X", "utf8", "-B", "-")
	p.Dir = t.TempDir()
	p.Stdin = strings.NewReader(src + script)
	if b, err := p.CombinedOutput(); err != nil {
		t.Fatalf("授权配置验证失败 %v %s", err, b)
	}
}

func TestAlephWaitForNewProfileBeforeConnect(t *testing.T) {
	runAlephConfig(t, `
from types import SimpleNamespace
home = Path.cwd()/"profiles"/"writer"
home.mkdir(parents=True)
events = []
def live(base, profile):
    events.append(("live", profile))
    return dict(active_agents=0, active_work=[])
sys.modules["hermes_cli.gateway_lifecycle_guards"] = SimpleNamespace(live_work=live)
def wait(where, seconds):
    events.append(("wait", where, seconds))
wait_profile = wait
sys.argv = ["script", "idle", "writer", "search", "https://catalog.example.com/agent-resources"]
main()
assert events == [("wait", home, 45), ("live", "writer")]
events.clear()
def missing(where, seconds):
    raise Refused()
wait_profile = missing
try:
    main()
except Refused:
    pass
else:
    raise AssertionError("助手尚未就绪时不能继续接入")
assert not events and not list(home.iterdir())
sys.argv[3] = ""  # 断开、恢复
main()
sys.argv[2:4] = ["", "search"]  # 默认助手
main()
assert events == [("live", "writer"), ("live", None)]
`)
}

// 隔离传输层，实际执行握手、工具和授权核对，不访问网络。
func TestAlephRemoteGrant(t *testing.T) {
	runAlephConfig(t, `
import secrets
home = Path.cwd()/"profiles"/"writer"
home.mkdir(parents=True)
endpoint = "https://catalog.example.com:8443/agent-resources"
credential = "aleph_res_"+secrets.token_urlsafe(32)
grant = secrets.token_hex(8)
limit = 4
calls = []
addresses = []
class Client:
    def open(self, req, timeout):
        addresses.append(req.full_url)
        assert req.full_url==endpoint and req.get_header("Authorization")=="Bearer "+credential
        assert credential.encode() not in req.data and timeout==12
        body=json.loads(req.data)
        calls.append(body["method"])
        if body["method"]=="initialize":
            assert body["params"]["protocolVersion"]=="2025-06-18"
            result={"serverInfo":{"name":"aleph-resources"}}
        else:
            assert body["method"]=="tools/list"
            result={"tools":[{"name":n} for n in ("find_resources","list_downloads","save_resource")],
                    "_meta":{"aleph":{"mode":"confirm","id":grant,"limit":limit}}}
        reply=io.BytesIO(json.dumps({"jsonrpc":"2.0","id":body["id"],"result":result}).encode())
        reply.status,reply.url=200,endpoint
        return reply
urllib.request.build_opener=lambda *args:Client()
sys.stdin=io.StringIO(credential)
apply_change(home,"connect","confirm",endpoint)
apply_change(home,"commit","","")
assert calls==["initialize","tools/list"]
files=[home/name for name in (".env","config.yaml",".hostower-aleph.json")]
saved=[p.read_bytes() for p in files]
assert credential.encode() in saved[0] and not any(credential.encode() in f for f in saved[1:])
assert json.loads(saved[1])["mcp_servers"][SERVICE]==spec(endpoint,TOKEN+"_PROFILE_WRITER")
assert json.loads(saved[2])["limit"]==4
for mode,address in (("auto",endpoint),("confirm","https://other.example.com/agent-resources")):
    sys.stdin=io.StringIO(credential)
    try:
        apply_change(home,"connect",mode,address)
    except Refused:
        pass
    else:
        raise AssertionError("错误授权或地址竟能覆盖原配置")
    assert [p.read_bytes() for p in files]==saved and not (home/".hostower-aleph-pending.json").exists()
assert calls==["initialize","tools/list"]*2
assert addresses==[endpoint]*4
profile="writer"
import contextlib
subprocess.run=lambda *a, **kw: type("Response", (), {"returncode":0})()
with contextlib.redirect_stdout(io.StringIO()):
    for limit in (1,10,11,20):
        apply_change(home,"check","","")
for limit in (0,21,True,"20",2.5):
    try:
        apply_change(home,"check","","")
    except Refused:
        pass
    else:
        raise AssertionError("无效的限额竟被接受")
grant,limit=secrets.token_hex(8),20
try:
    apply_change(home,"check","","")
except Refused:
    pass
else:
    raise AssertionError("另一个授权竟被接受")
assert [p.read_bytes() for p in files]==saved
`)
}

func TestAlephConfigRecovery(t *testing.T) {
	runAlephConfig(t, `
import secrets, contextlib
url = "http://example.com:8660/agent-resources"
key = "aleph_res_"+secrets.token_urlsafe(32)
inspect_grant = lambda url, key, mode: dict(version=1, url=url, mode=mode, grant=secrets.token_hex(8), limit=3)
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
    try:
        apply_change(home, "status", "search", url)
    except Refused:
        pass
    else:
        raise AssertionError("接入前不能清理手工配置占用的网络")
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

# 同一个容器内，不同 Aleph 可各有一份 legacy 授权；同机别名不同不代表是不同 Aleph。
inspect_grant = lambda url, key, mode: dict(version=1, url=url, mode=mode, grant="legacy", limit=3)
def local(peer):
    return "http://"+peer+"-hw-ar-"+secrets.token_hex(10)+":8660/agent-resources"
one, two = local("catalog"), local("other")
a, b = [home/"profiles"/s for s in ("cinema", "field-notes")]
ka, kb = ["aleph_res_"+secrets.token_urlsafe(32) for _ in range(2)]
for target in (a,b):
    target.mkdir(parents=True)
def connect(target, endpoint, credential):
    sys.stdin=io.StringIO(credential)
    apply_change(target, "connect", "confirm", endpoint)
    apply_change(target, "commit", "", "")
original = marker(home/".hostower-aleph.json")
try:
    separate_grant(home,a,dict(original,url="https://catalog.example.com/agent-resources"))
except Refused:
    pass
else:
    raise AssertionError("使用另一地址复用了同一份授权")
connect(a,one,ka)
try:
    connect(b,local("catalog"),ka)
except Refused:
    pass
else:
    raise AssertionError("允许同一份授权绑定第二位助手")
assert not (b/".env").exists() and not (b/"config.yaml").exists()
connect(b,two,kb)
assert ka in (a/".env").read_text() and kb not in (a/".env").read_text()
assert kb in (b/".env").read_text() and ka not in (b/".env").read_text()
assert "HOSTOWER_ALEPH_TOKEN_PROFILE_CINEMA" in (a/"config.yaml").read_text()
assert "HOSTOWER_ALEPH_TOKEN_PROFILE_FIELD_NOTES" in (b/"config.yaml").read_text()
assert authority("https://catalog.example.com:443/agent-resources")==authority("https://catalog.example.com/agent-resources")
other_files = [(b/x).read_bytes() for x in (".env", "config.yaml", ".hostower-aleph.json")]
# 模拟既有单一变量配置，在重接后切到专用变量，中断后可以单独恢复原配置。
(a/"config.yaml").write_text(json.dumps({"mcp_servers":{SERVICE:spec(one)}}))
(a/".env").write_text(TOKEN+"='"+ka+"'\n")
sys.stdin=io.StringIO("aleph_res_"+secrets.token_urlsafe(32))
apply_change(a, "connect", "confirm", one)
try:
    connect(b,two,kb)
except Refused as exc:
    assert "恢复" in str(exc)
else:
    raise AssertionError("其他助手仍有待恢复记录时不应接入")
apply_change(a, "rollback", "", "")
apply_change(a, "commit", "", "")
assert (a/".env").read_text()==TOKEN+"='"+ka+"'\n"
assert json.loads((a/"config.yaml").read_text())["mcp_servers"][SERVICE]==spec(one)
apply_change(a, "disconnect", "", "")
apply_change(a, "commit", "", "")
assert ka not in (a/".env").read_text()
connect(a,local("third"),"aleph_res_"+secrets.token_urlsafe(32))
assert "HOSTOWER_ALEPH_TOKEN_PROFILE_CINEMA" in (a/".env").read_text()
assert other_files == [(b/x).read_bytes() for x in (".env", "config.yaml", ".hostower-aleph.json")]
assert key in (home/".env").read_text() and ka not in (home/".env").read_text()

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
`)
}

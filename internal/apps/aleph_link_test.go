package apps

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
	"gopkg.in/yaml.v3"
)

func TestAlephLinkInstallation(t *testing.T) {
	a, _ := catalog(t).Get("hermes-docker")
	old := Record{App: a.Name, Type: TypeCompose, Instance: "hermes-a", Version: "1.1.1-1",
		Envs: []string{"HERMES_API_KEY"}, Params: map[string]string{"port": "8642"}}
	if x, err := a.PlanUpdate(old, ""); err != nil || strings.Contains(x.Compose, "aleph-link") {
		t.Fatal("升级不能自动开启配对", err)
	}
	for _, bad := range []string{"http://example.com", "https://127.0.0.1", "https://example.com/a",
		"https://example.com:65536", "https://x@example.com", "https://example.com?q=1"} {
		if _, err := a.Values(map[string]string{"aleph_url": bad}); err == nil {
			t.Errorf("接受无效的 Aleph 地址 %s", bad)
		}
	}
	x, err := a.PlanConfigure(old, map[string]string{"aleph_url": "https://catalog.example.com:8443"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if risk.New().Classify(x.Command).Level == risk.L0 || strings.Contains(x.Compose, "docker.sock") {
		t.Fatal("启用配对应走审批，且不能拿到 Docker 管理权限")
	}
	var doc struct {
		Services map[string]struct {
			Command     []string
			Environment map[string]string
		}
	}
	if err := yaml.Unmarshal([]byte(x.Compose), &doc); err != nil {
		t.Fatal(err)
	}
	svc := doc.Services["hermes"]
	if len(svc.Command) != 3 || svc.Environment["HERMES_ALEPH_URL"] != "https://catalog.example.com:8443" ||
		svc.Environment["HERMES_ALEPH_INSTANCE"] != old.Instance || len(x.Secrets) != 0 {
		t.Fatal("接入时应限定实例和来源，不重发已有凭据")
	}
	cmd := strings.ReplaceAll(svc.Command[2], "$$", "$")
	if !strings.Contains(cmd, "hermes plugins enable aleph-link") || !strings.Contains(cmd, "exec hermes gateway run") {
		t.Fatal("未启用插件或启动 Hermes")
	}
	if runtime.GOOS != "windows" {
		p := exec.Command("sh", "-n")
		p.Stdin = strings.NewReader(cmd)
		if b, err := p.CombinedOutput(); err != nil {
			t.Fatalf("命令语法错误 %v %s", err, b)
		}
	}
	// 实际运行渲染出来的安装程序，确保 Compose 的缩进和变量转义正确。
	_, setup, ok := strings.Cut(cmd, "\n")
	setup, _, end := strings.Cut(setup, "\nALEPH_LINK_SETUP")
	if !ok || !end {
		t.Fatal("安装程序缺失")
	}
	setup = strings.ReplaceAll(setup, "/opt/data/plugins/aleph-link", "plugins/aleph-link")
	setup = strings.ReplaceAll(setup, "root = Path(\"plugins/aleph-link\")", "root = Path.cwd()/\"plugins/aleph-link\"")
	runAlephConfig(t, setup+`
for name, value in files.items():
    raw = (root/name).read_bytes()
    assert raw == value.encode()
    if name.endswith(".py"):
        compile(raw, name, "exec")
`)
}

// 用实际插件处理请求。只替换 Hermes 的 SDK、主机和外部握手，测试不访问网络。
func TestAlephLinkIsolation(t *testing.T) {
	_, plugin, ok := strings.Cut(alephLinkPlugin, "from .aleph_resources import")
	if !ok {
		t.Fatal("缺少共享模块")
	}
	_, plugin, _ = strings.Cut(plugin, "\n")
	runAlephConfig(t, `
import ipaddress, secrets, types, contextlib
class RouteResponse:
    def __init__(self, status, body, content_type):
        self.status, self.body = status, body
sys.modules["gateway.platform_adapter"]=types.SimpleNamespace(RouteResponse=RouteResponse)
sys.modules["hermes_cli.config_backend"]=types.SimpleNamespace(path_write_lock=lambda *a:contextlib.nullcontext())
`+plugin+`
base = Path.cwd()
other = base/"profiles"/"writer"
other.mkdir(parents=True)
(other/"SOUL.md").write_text("你叫「书灯」。你负责：查书。", encoding="utf-8")
assert _display_name(other,"bot-abcdef",{})=="书灯"
assert _display_name(other,"bot-abcdef",{"display_name":"新名字"})=="新名字"
assert _display_name(other,"writer",{})=="writer"
_profiles=lambda b: [("", "reader", b), ("writer", "reader", other)]
held=False
@contextlib.contextmanager
def lock(*args):
    global held
    assert not held
    held=True
    try: yield
    finally: held=False
url = _endpoint("https://catalog.example.com:8443")
for invalid in ("http://catalog.example.com", "https://example.com/path", "https://127.1",
                "https://example.com#", "https://example.com/", "https://x@example.com", "https://localhost"):
    try: _endpoint(invalid)
    except ValueError: pass
    else: raise AssertionError(invalid)
grant = secrets.token_hex(8)
key = "aleph_res_"+secrets.token_urlsafe(32)
def invoke(op="targets", status=200, **fields):
    req = types.SimpleNamespace(body=json.dumps(fields).encode(),query={},content_type="application/json")
    reply = _handle(base,url,op,req)
    assert reply.status==status and key not in reply.body
    return json.loads(reply.body)
def inspect(endpoint,k,m):
    assert not held and endpoint == url and k == key
    return dict(version=1,mode=m,grant=grant,url=url,limit=20)
inspect_grant=inspect
data=invoke()
default,writer=data["targets"]
assert default["identity"] != writer["identity"] and invoke()==data
disconnect=dict(version=1,profile="writer",bridge=data["instance"],identity=writer["identity"],
                grant=grant,url=url,mode="confirm")
request=dict(disconnect,transaction=secrets.token_hex(16))
body=dict(request,key=key)
invoke("connect",400,**dict(disconnect,key=key))
invoke("rollback",400,**dict(request,transaction="bad"))
invoke("disconnect",400,**request)
for fields,status in [({"profile":"../writer"},403),({"profile":""},403),({"url":"https://other.example.com/agent-resources"},403),
                     ({"bridge":secrets.token_hex(16)},403),({"identity":default["identity"]},403),
                     ({"version":True},400),({"mode":"all"},400),({"cmd":"x"},400),({"grant":secrets.token_hex(8)},409)]:
    invoke("connect", status, **dict(body,**fields))
assert not (other/".env").exists()
aborted=dict(request,transaction=secrets.token_hex(16))
invoke("rollback",**aborted)
invoke("rollback",**aborted)
invoke("connect",409,**dict(aborted,key=key))
# 探测未完成时撤回，不等网络返回。迟到的第一次请求不能越过回执。
cancelled=dict(request,transaction=secrets.token_hex(16))
def cancel_during_probe(*args):
    invoke("rollback",**cancelled)
    return inspect(*args)
inspect_grant=cancel_during_probe
invoke("connect",409,**dict(cancelled,key=key))
assert marker(other/".aleph-link-receipts.json")["items"][-1]["request"]==cancelled
assert not (other/".env").exists() and not (other/"config.yaml").exists()
inspect_grant=inspect
initial=dict(request,transaction=secrets.token_hex(16))
invoke("connect",**dict(initial,key=key))
invoke("rollback",**initial)
assert not (other/".env").exists() and not (other/"config.yaml").exists()
initial["transaction"]=secrets.token_hex(16)
(other/"config.yaml").write_bytes(b'{"model":"first"}')
invoke("connect",**dict(initial,key=key))
cfg=json.loads((other/"config.yaml").read_bytes())
cfg["model"]="second"
(other/"config.yaml").write_bytes(json.dumps(cfg).encode())
invoke("rollback",**initial)
assert json.loads((other/"config.yaml").read_bytes())=={"model":"second"}
assert not (other/".env").exists()
result=invoke("connect",**body)
assert result["reload"] and result["bridge"]==data["instance"] and result["identity"]==writer["identity"]
assert invoke("connect",**body)==result and result["transaction"]==request["transaction"]
pending=other/".hostower-aleph-pending.json"
row=invoke()["targets"][1]
assert row["state"]=="managed" and row["online"] and row["transaction"]==request["transaction"]
assert not (base/".env").exists() and key in (other/".env").read_text()
assert key not in (other/"config.yaml").read_text()
assert pending.exists() and key not in pending.read_text()
for op in ("rollback","commit","recover-status"):
    try: apply_change(other,op,"","")
    except Refused: pass
    else: raise AssertionError("旧命令不能处理直连事务")
for op in ("finalize","rollback"):
    invoke(op,409,**dict(request,transaction=secrets.token_hex(16)))
    invoke(op,409,**dict(request,mode="auto"))
    invoke(op,409,**dict(request,grant=secrets.token_hex(8)))
    invoke(op,403,**dict(request,identity=default["identity"]))
    invoke(op,403,**dict(request,url="https://other.example.com/agent-resources"))
invoke("connect",409,**dict(body,key="aleph_res_"+secrets.token_urlsafe(32)))
invoke("disconnect",409,**disconnect)
invoke("connect",409,**dict(body,profile="",identity=default["identity"]))
separate_grant(base,base,dict(grant=secrets.token_hex(8),url=url))
for filename in (".env","config.yaml",".hostower-aleph.json"):
    f=other/filename
    orig=f.read_bytes()
    edited=orig.replace(key.encode(),b"changed") if filename==".env" else orig.replace(url.encode(),b"changed")
    assert edited!=orig
    f.write_bytes(edited)
    assert invoke()["targets"][1]["state"]=="conflict"
    invoke("finalize",409,**request)
    invoke("rollback",409,**request)
    assert f.read_bytes()==edited and pending.exists()
    f.write_bytes(orig)
(other/".env").write_bytes((other/".env").read_bytes()+b"OTHER=on\n")
assert invoke("finalize",**request)==result
assert not pending.exists() and "transaction" not in invoke()["targets"][1]
assert invoke("finalize",**request)==result
invoke("rollback",409,**request)
invoke("connect",409,**dict(body,profile="",identity=default["identity"]))
old_key,key=key,"aleph_res_"+secrets.token_urlsafe(32)
rotation=dict(request,mode="auto",transaction=secrets.token_hex(16))
assert invoke("connect",**dict(rotation,key=key))["mode"]=="auto"
assert old_key not in (other/".env").read_text() and old_key in pending.read_text()
cfg=json.loads((other/"config.yaml").read_bytes())
cfg["mcp_servers"]["other"]={"url":"https://other.example.com/other"}
(other/"config.yaml").write_bytes(json.dumps(cfg).encode())
(other/".env").write_bytes((other/".env").read_bytes().replace(b"OTHER=on",b"OTHER=off"))
invoke("rollback",**rotation)
invoke("rollback",**rotation)
assert "OTHER=off" in (other/".env").read_text()
assert json.loads((other/"config.yaml").read_bytes())==cfg
assert old_key in (other/".env").read_text() and key not in (other/".env").read_text()
assert invoke()["targets"][1]["mode"]=="confirm" and not pending.exists()
assert old_key not in (other/".aleph-link-receipts.json").read_text()
invoke("finalize",409,**rotation)
rotation["transaction"]=secrets.token_hex(16)
invoke("connect",**dict(rotation,key=key))
invoke("finalize",**rotation)
# 子助手复用旧版默认变量时，直连不得接管或覆盖。
saved=[(other/f).read_bytes() for f in (".env","config.yaml")]
for f,raw in zip((".env","config.yaml"),saved):
    (other/f).write_bytes(raw.replace(b"HOSTOWER_ALEPH_TOKEN_PROFILE_WRITER",b"HOSTOWER_ALEPH_TOKEN"))
assert invoke()["targets"][1]["state"]=="conflict"
invoke("connect",409,**dict(body,transaction=secrets.token_hex(16)))
invoke("disconnect",409,**dict(disconnect,mode="auto"))
for f,raw in zip((".env","config.yaml"),saved):
    (other/f).write_bytes(raw)
invoke("disconnect",409,**disconnect)
disconnect["mode"]="auto"
invoke("disconnect",409,**dict(disconnect,grant=secrets.token_hex(8)))
# 模拟断开时已更新环境文件，网关在下一次原子写入前退出。
real_write=write
def interrupt(path, value):
    if path.name=="config.yaml": raise OSError()
    real_write(path,value)
write=interrupt
invoke("disconnect",409,**disconnect)
write=real_write
assert pending.exists() and invoke()["targets"][1]["state"]=="managed"
invoke("disconnect",409,**dict(disconnect,grant=secrets.token_hex(8)))
invoke("disconnect",**disconnect)
invoke("disconnect",**disconnect)
assert invoke()["targets"][1]["state"]=="empty" and not pending.exists()
request["transaction"]=secrets.token_hex(16)
body=dict(request,key=key)
invoke("connect",**body)
invoke("rollback",**request)
assert invoke()["targets"][1]["state"]=="empty" and key not in (other/".env").read_text()
body["transaction"]=secrets.token_hex(16)
manual=json.dumps({"mcp_servers":{"personal":{"url":url}}}).encode()
(other/"config.yaml").write_bytes(manual)
assert invoke()["targets"][1]["state"]=="conflict"
invoke("connect",409,**body)
assert (other/"config.yaml").read_bytes()==manual
(other/".aleph-link-id").unlink()
invoke("connect",403,**body)
(other/"config.yaml").unlink()
body["identity"]=invoke()["targets"][1]["identity"]
def replace_profile(*args):
    (other/".aleph-link-id").unlink()
    return inspect(*args)
inspect_grant=replace_profile
invoke("connect",403,**body)
assert not (other/"config.yaml").exists() and not (other/".hostower-aleph-pending.json").exists()
`)
}

package apps

import (
	"os/exec"
	"runtime"
	"strconv"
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
	if !strings.Contains(cmd, "'ALEPH_LINK_SETUP' || exit 1") || !strings.Contains(cmd, "exec hermes gateway run") {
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
	const mock = `
import subprocess, time, types
time.sleep = lambda seconds: None
slot = Path.cwd()/"gateway-default"
slot.mkdir()
sys.modules["hermes_cli.service_manager"]=types.SimpleNamespace(detect_service_manager=lambda:"s6",
    get_service_manager=lambda:types.SimpleNamespace(scandir=slot.parent))
status = "true 17 @first"
def probe(args, **kw):
    assert args == ["/command/s6-svstat","-o","up,pid,updownsince",str(slot)]
    return status
subprocess.check_output = probe
calls = []
failure = None
def run(args, **kw):
    global status
    assert kw["check"]
    if args == ["hermes","plugins","enable","aleph-link"]:
        calls.append("enable")
        return
    assert args == ["hermes","gateway","restart","--yes","--detach"] and kw["timeout"] > 0
    assert json.loads(stamp.read_bytes())["pending_gateway"] == "17 @first"
    calls.append("reload")
    if failure == "no-change":
        return
    if failure:
        raise failure
    status = "true 18 @changed"
subprocess.run = run
`
	const prior = `
# 复现旧插件的三份受管文件，升级时只替换未被修改的版本。
root=Path.cwd()/"plugins"/"aleph-link"
root.mkdir(parents=True)
old={}
for name in ("plugin.yaml", "__init__.py", "aleph_resources.py"):
    (root/name).write_bytes(b"previous")
    old[name]=hashlib.sha256(b"previous").hexdigest()
(root/".hostower-install.json").write_bytes(json.dumps(dict(version=1,files=old)).encode())
`
	for _, scenario := range []struct{ prelude, running, reload string }{
		{"", "True", "False"},
		{prior, "False", "False"},
		{prior, "True", "True"},
	} {
		runAlephConfig(t, mock+scenario.prelude+`
if not `+scenario.running+`:
    status = "false -1 @stopped"
`+setup+`
assert calls==(["enable","reload"] if `+scenario.reload+` else ["enable"])
for name, value in files.items():
    raw = (root/name).read_bytes()
    assert raw == value.encode()
    if name.endswith(".py"):
        compile(raw, name, "exec")
assert RESOURCE_SKILL.startswith("---") and "name: aleph-resources" in files["aleph_resources.py"]
calls.clear()
try:
    exec(`+strconv.Quote(setup)+`)
except SystemExit as e:
    assert e.code==0
else:
    raise AssertionError("已安装的插件不应重复写入")
assert calls==["enable"]
`)
	}
	// 仅修改清单也要重载。服务仍是旧进程时重试，超时后若已换代则避免重复打断。
	runAlephConfig(t, mock+`
install = `+strconv.Quote(setup)+`
exec(install)
for error, new_gateway in (("no-change", False),
                           (subprocess.CalledProcessError(1, "hermes"), False),
                           (subprocess.TimeoutExpired("hermes", 120), True)):
    status = "true 17 @first"
    (root/"plugin.yaml").write_bytes(b"previous")
    previous = json.loads(stamp.read_bytes())
    previous["files"]["plugin.yaml"] = digest(b"previous")
    stamp.write_bytes(json.dumps(previous).encode())
    calls.clear()
    failure = error
    try:
        exec(install)
    except SystemExit as e:
        assert e.code and "重载未确认" in str(e)
    else:
        raise AssertionError("未报告重启失败")
    assert calls == ["enable","reload"]
    assert json.loads(stamp.read_bytes())["pending_gateway"] == "17 @first"
    failure = None
    if new_gateway:
        status = "true 17 @second"
    calls.clear()
    exec(install)
    assert calls == (["enable"] if new_gateway else ["enable","reload"])
    assert json.loads(stamp.read_bytes()) == expected
    calls.clear()
    try:
        exec(install)
    except SystemExit as e:
        assert e.code == 0
    assert calls == ["enable"]
`)
	// 升级写了一部分便被中断。重试只能接受旧版与当前版本的混合，不能误覆盖手工修改。
	runAlephConfig(t, mock+prior+`
install = `+strconv.Quote(setup)+`
real_replace = os.replace
def interrupt(src, dst):
    if Path(dst).name == "aleph_resources.py":
        raise OSError("interrupted")
    real_replace(src, dst)
os.replace = interrupt
try:
    exec(install)
except OSError as e:
    assert str(e) == "interrupted"
else:
    raise AssertionError("未复现升级中断")
finally:
    os.replace = real_replace
assert (root/"__init__.py").read_bytes() == files["__init__.py"].encode()
assert json.loads(stamp.read_bytes())["files"] == old
path = root/"aleph_resources.py"
assert path.read_bytes() == b"previous"
path.write_bytes(b"custom")
try:
    exec(install)
except SystemExit as e:
    assert e.code and path.read_bytes() == b"custom"
else:
    raise AssertionError("覆盖了手工修改")
path.write_bytes(b"previous")
extra = root/"notes.txt"
extra.write_bytes(b"local")
exec(install)
assert extra.read_bytes() == b"local"
assert json.loads(stamp.read_bytes()) == expected
assert all((root/k).read_bytes() == v.encode() for k,v in files.items())
`)
}

func TestAlephSkillUpgrade(t *testing.T) {
	app, _ := catalog(t).Get("hermes-docker")
	binding, _, prior := bindingFixture(t)
	prior.Version, prior.Binding = "1.1.1-3", &binding
	update, err := app.PlanUpdate(prior, "")
	if err != nil {
		t.Fatal(err)
	}
	if update.Version == prior.Version || !strings.Contains(update.Compose, "name: aleph-resources") ||
		!strings.Contains(update.Compose, binding.ID) || !strings.Contains(update.Compose, binding.AlephURL) ||
		len(update.Secrets) != 0 {
		t.Fatal("原配对实例应从应用市场更新到带技能的模板，沿用绑定和原有密钥")
	}
}

func TestAlephSearchCardTemplateUpgrade(t *testing.T) {
	app, _ := catalog(t).Get("hermes-docker")
	binding, _, prior := bindingFixture(t)
	prior.Version, prior.Binding = "1.1.1-5", &binding
	update, err := app.PlanUpdate(prior, "")
	if err != nil {
		t.Fatal(err)
	}
	if update.Version == prior.Version || !strings.Contains(update.Compose, "find_resources 的参数表") ||
		!strings.Contains(update.Compose, binding.ID) || !strings.Contains(update.Compose, binding.AlephURL) ||
		len(update.Secrets) != 0 {
		t.Fatal("原配对实例应能更新检索回执说明，沿用绑定和原有密钥")
	}
}

func TestAlephProactiveTemplateUpgrade(t *testing.T) {
	app, _ := catalog(t).Get("hermes-docker")
	binding, _, prior := bindingFixture(t)
	prior.Version, prior.Binding = "1.1.1-4", &binding
	update, err := app.PlanUpdate(prior, "")
	if err != nil {
		t.Fatal(err)
	}
	if update.Version == prior.Version || !strings.Contains(update.Compose, "proactive.py") ||
		!strings.Contains(update.Compose, binding.ID) || !strings.Contains(update.Compose, binding.AlephURL) ||
		len(update.Secrets) != 0 {
		t.Fatal("已绑定的旧技能模板应能从市场更新主动沟通插件，保留配对且不重发密钥")
	}
}

// 用实际插件处理请求。只替换 Hermes 的 SDK、主机和外部握手，测试不访问网络。
func TestAlephLinkIsolation(t *testing.T) {
	runAlephConfig(t, alephPluginTestSource(t)+`
class RouteResponse:
    def __init__(self, status, body, content_type):
        self.status, self.body = status, body
sys.modules["gateway.platform_adapter"]=types.SimpleNamespace(RouteResponse=RouteResponse)
sys.modules["hermes_cli.config_backend"]=types.SimpleNamespace(path_write_lock=lambda *a:contextlib.nullcontext())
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
assert default["skill"]==writer["skill"]=="available"
latest=_skill_version(RESOURCE_SKILL.encode())
stale="0.0.0" if latest!="0.0.0" else "0.0.1"
assert latest and default["skill_latest"]==writer["skill_latest"]==latest and "skill_version" not in writer
def skill_request(t,action="install"):
    return dict(version=1,instance=data["instance"],profile=t["profile"],identity=t["identity"],
                skill="aleph-resources",action=action)
install=skill_request(default)
for patch in (dict(version=True),dict(key=key),dict(skill="../other"),dict(action="connect")):
    invoke("skill",400,**dict(install,**patch))
for patch in (dict(instance=secrets.token_hex(16)),dict(profile="writer"),dict(identity=writer["identity"]),
              dict(profile="other")):
    invoke("skill",403,**dict(install,**patch))
assert invoke()==data
expected=dict(install,state="installed",skill_version=latest,skill_latest=latest)
del expected["action"]
assert invoke("skill",**install)==invoke("skill",**install)==expected
assert invoke()["targets"][0]["skill"]=="installed" and invoke()["targets"][1]["skill"]=="available"
assert not (base/".env").exists() and not (base/"config.yaml").exists()
expect_off=dict(expected,state="disabled")
del expect_off["skill_version"]
assert invoke("skill",**skill_request(default,"remove"))==expect_off
assert invoke()["targets"][0]["skill"]=="disabled"
preview=dict(install,expected_version=latest,installed_version="")
for patch in (dict(expected_version=""),dict(expected_version="v1.0.0"),dict(expected_version="01.0.0"),
              dict(installed_version=None),dict(installed_version="192.0.2.1"),dict(installed_version="0.0.1234567890")):
    invoke("skill",400,**dict(preview,**patch))
invoke("skill",400,**dict(install,expected_version=latest))
invoke("skill",400,**dict(install,installed_version=""))
invoke("skill",409,**dict(preview,expected_version=stale))
invoke("skill",409,**dict(preview,installed_version=latest))
assert invoke()["targets"][0]["skill"]=="disabled"
assert invoke("skill",**preview)==expected
assert invoke()["targets"][0]["skill_version"]==latest
invoke("skill",409,**dict(preview,action="remove"))
assert invoke()["targets"][0]["skill"]=="installed"
assert invoke("skill",**dict(preview,action="remove",installed_version=latest))==expect_off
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
skill=Path("skills")/"aleph-resources"/"SKILL.md"
assert not (other/skill).exists()
sys.modules["hermes_constants"]=types.SimpleNamespace(get_default_hermes_root=lambda:base,get_hermes_home=lambda:base)
ctx=types.SimpleNamespace(register_sdk_http_route=lambda *args:None)
os.environ["HERMES_ALEPH_URL"]=url.removesuffix("/agent-resources")
register(ctx)
assert not (other/skill).exists()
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
assert (other/skill).read_bytes()==RESOURCE_SKILL.encode() and not (base/skill).exists()
assert invoke()["targets"][1]["skill"]=="installed"
# 旧配对在插件重启后补回说明，但不能接管原来指向别处的助手。
(other/skill).unlink()
os.environ["HERMES_ALEPH_URL"]="https://other.example.com"
register(ctx)
assert not (other/skill).exists()
os.environ["HERMES_ALEPH_URL"]=url.removesuffix("/agent-resources")
register(ctx)
assert (other/skill).read_bytes()==RESOURCE_SKILL.encode()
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
assert (other/skill).exists()
invoke("disconnect",409,**dict(disconnect,grant=secrets.token_hex(8)))
invoke("disconnect",**disconnect)
invoke("disconnect",**disconnect)
assert not (other/skill).exists()
assert invoke()["targets"][1]["state"]=="empty" and not pending.exists()
request["transaction"]=secrets.token_hex(16)
body=dict(request,key=key)
invoke("connect",**body)
invoke("rollback",**request)
assert invoke()["targets"][1]["state"]=="empty" and key not in (other/".env").read_text()
stored=snapshot(other)
assert invoke("skill",**skill_request(writer,"remove"))["state"]=="disabled"
assert snapshot(other)==stored
request["transaction"]=secrets.token_hex(16)
invoke("connect",**dict(request,key=key))
invoke("finalize",**request)
register(ctx)
assert invoke()["targets"][1]["skill"]=="disabled" and not (other/skill).exists()
stored=snapshot(other)
assert invoke("skill",**skill_request(writer))["state"]=="installed"
assert snapshot(other)==stored
invoke("disconnect",**dict(disconnect,mode="confirm"))
assert (other/skill).exists() and invoke()["targets"][1]["skill"]=="installed"
(other/skill).write_text("personal")
assert invoke()["targets"][1]["skill"]=="conflict"
invoke("skill",409,**skill_request(writer))
invoke("skill",409,**skill_request(writer,"remove"))
assert (other/skill).read_text()=="personal"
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

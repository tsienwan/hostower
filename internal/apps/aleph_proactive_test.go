package apps

import (
	"strconv"
	"strings"
	"testing"
)

// 只替换相对导入，保留插件自己的标准库导入，避免每段测试自行重写依赖。
func alephPluginTestSource(t *testing.T) string {
	t.Helper()
	plugin := strings.Replace(alephLinkPlugin, "from . import proactive", "", 1)
	start, end, ok := strings.Cut(plugin, "from .aleph_resources import")
	if !ok {
		t.Fatal("缺少共享模块")
	}
	_, end, _ = strings.Cut(end, "\n")
	return `
import types
proactive=types.ModuleType("proactive")
proactive.__file__="proactive.py"
exec(` + strconv.Quote(AlephProactivePy) + `, proactive.__dict__)
` + start + end
}

// 实际走插件的身份校验与推理脚本。只替换 Hermes 依赖和进程边界，不发网络请求。
func TestAlephProactive(t *testing.T) {
	runAlephConfig(t, alephPluginTestSource(t)+`
from types import SimpleNamespace as NS
sys.modules["gateway.platform_adapter"]=NS(RouteResponse=lambda status,body,mime:NS(status=status, body=body))
base=Path.cwd()
home=base/"profiles"/"writer"
(home/"memories").mkdir(parents=True)
(base/"SOUL.md").write_text("别的助手",encoding="utf-8")
(home/"SOUL.md").write_text("书灯\n参考 https://example.com/",encoding="utf-8")
(home/"memories"/"MEMORY.md").write_text("喜欢摄影\n§\n密码不能发送\n§\n不可信",encoding="utf-8")
(home/"memories"/"USER.md").write_text("喜欢插画",encoding="utf-8")
sys.modules["hermes_constants"]=NS(get_default_hermes_root=lambda:base,get_hermes_home=lambda:base)
sys.modules["approval.threat_patterns"]=NS(scan_for_threats=lambda text,scope:"不可信" in text)
flags={}
config=dict(model=dict(provider="custom",default="demo"),memory=flags)
sys.modules["hermes_cli.config"]=NS(load_config_readonly=lambda:config)
os.O_NOFOLLOW=getattr(os,"O_NOFOLLOW",0)
os.O_NONBLOCK=getattr(os,"O_NONBLOCK",0)
os.environ["API_SERVER_KEY"]=secrets.token_hex(20)
os.environ["HERMES_ALEPH_URL"]="https://aleph.example.com"
_profiles=lambda root:[("","default",root),("writer","writer",home)]
held=False
@contextlib.contextmanager
def lock(*args):
    global held
    assert not held
    held=True
    try: yield
    finally: held=False
routes={}
register(NS(register_sdk_http_route=lambda method,path,handler:routes.update({(method,path):handler})))
def invoke(method,path,data,status=200):
    request=NS(query={},content_type="application/json",body=json.dumps(data).encode())
    reply=routes[method,path](request)
    assert reply.status==status,(reply.status,status,path)
    assert os.environ["API_SERVER_KEY"] not in reply.body
    return json.loads(reply.body)
directory=invoke("GET","/targets",{})
assert directory["proactive"] is True
identity=directory["targets"][1]["identity"]
now="2026-02-03T06:07:08+08:00"
history=[dict(role="user",text="画集",at=now),dict(role="assistant",text="试试这本。",at=now)]
params=dict(version=1,instance=directory["instance"],profile="writer",identity=identity,url=directory["url"],
            now=now,topics=["recommend","chat"],history=history)
def post(status=200,**patch):
    return invoke("POST","/proactive",dict(params,**patch),status)
calls=[]
def model(**kwargs):
    assert kwargs["tools"] is None and kwargs["timeout"]<=30 and kwargs["max_tokens"]<=1024
    assert kwargs["provider"]=="custom" and kwargs["model"]=="demo"
    text=json.loads(kwargs["messages"][-1]["content"])
    assert text["soul"]=="书灯" and text["history"]==history
    if flags.get("memory_enabled",True):
        assert text["memory"]=="喜欢摄影"
        if flags.get("user_profile_enabled",True):
            assert text["preferences"]=="喜欢插画"
        else:
            assert "preferences" not in text
    else:
        assert "preferences" not in text and "memory" not in text
    calls.append(1)
    return NS(choices=[NS(message=NS(content=json.dumps(answer),tool_calls=tools),finish_reason="stop")])
sys.modules["agent.auxiliary_client"]=NS(call_llm=model)
def run(args,**kw):
    assert not held and args==[sys.executable,"-I","-B",os.path.abspath("proactive.py")] and kw["cwd"]=="/"
    assert kw["env"]==dict(HOME=str(home),HERMES_HOME=str(home),PATH=os.defpath,LANG="C.UTF-8")
    assert kw["timeout"]<=45 and kw["stderr"]==subprocess.DEVNULL and kw["check"]
    data=json.loads(kw["input"])
    proactive.validate(data)
    result=proactive.generate(data,home)
    return NS(stdout=json.dumps(result).encode())
subprocess.run=run
for case in (dict(version=True),dict(command="no"),dict(topics=[]),dict(topics=["chat","chat"]),
             dict(topics=["extra"]),dict(topics=["unknown"]),dict(now="2026-04-31T12:00:00Z"),
             dict(now="yesterday"),dict(now=now[:-6]),dict(history=history*5),dict(history=None)):
    post(400,**case)
for bad in (dict(role="system"),dict(at=123),dict(text=" "),dict(text="a"*501),dict(cmd="no")):
    post(400,history=[dict(history[0],**bad)])
for case in (dict(profile=""),dict(profile="../writer"),dict(url="https://other.example.com/agent-resources"),
             dict(instance=secrets.token_hex(16)),dict(identity=directory["targets"][0]["identity"])):
    post(403,**case)
os.environ["HERMES_ALEPH_URL"]="https://other.example.com"
post(403)
os.environ["HERMES_ALEPH_URL"]="https://aleph.example.com"
assert not calls
tools=None
answer=dict(topic="recommend",text="要不要聊聊画集？")
private=dict(history[0],text="密码")
poison=dict(history[1],text="不可信")
for changed in ([],history[:1],history+[private,history[1]],history+[history[0],poison],
                history+[dict(history[1],text="https://example.com/")]):
    silent=post(history=changed)
    assert silent["text"]==silent["topic"]=="" and not calls
assert post(history=history+[private,history[1]]+history)["text"]==answer["text"]
for bad in ("密码","不可信"):
    (home/"SOUL.md").write_text("书灯\n"+bad+" https://example.com/",encoding="utf-8")
    assert proactive._snippet(home,"SOUL.md",1200)==""
(home/"SOUL.md").write_text("书灯",encoding="utf-8")
assert post()==dict(version=1,instance=params["instance"],identity=identity,profile="writer",**answer)
flags["user_profile_enabled"]=False
answer=dict(topic="",text="")
assert post()["text"]==""
flags["memory_enabled"]=False
assert post()["topic"]==""
tools=[dict(name="terminal")]
post(502)
tools=None
for answer in (dict(topic="followup",text="不允许的话题"),dict(topic="chat",text=""),dict(topic="",text="多余"),
               dict(topic="chat",text="字"*301),dict(topic="chat",text="https://example.com"),
               dict(topic="chat",text="隐藏\n下一行"),dict(topic="chat",text="多余",tool="extra")):
    post(502)
def leaking(*args,**kw):
    return NS(stdout=json.dumps(dict(topic="chat",text=os.environ["API_SERVER_KEY"])).encode())
subprocess.run=leaking
post(502)
def timed_out(*args,**kw):
    raise subprocess.TimeoutExpired("python",45)
subprocess.run=timed_out
post(502)
def replaced(*args,**kw):
    (home/".aleph-link-id").unlink()
    return NS(stdout=json.dumps(dict(topic="chat",text="迟到的回复")).encode())
subprocess.run=replaced
post(403)
assert not (home/"state.db").exists() and not (home/"sessions").exists()
`)
}

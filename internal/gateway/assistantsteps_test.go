package gateway

import (
	"os/exec"
	"testing"
)

// 运行实际等待脚本，隔离 HTTP 和进程调用。容器重新创建时，已有卷的网关
// 可能先于插件启动。缺失路由或同地址的旧插件可引起一次重载，其他错误不能误触发。
func TestAssistantBindingReadiness(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("缺少 Python 3")
	}
	const program = `import http.client,json,os,secrets,subprocess,sys,time
key=secrets.token_hex(32)
identity=secrets.token_hex(16)
callback="https://aleph.example.com/agent-resources"
script=sys.argv[1]
sys.argv=["probe",identity,callback]
os.environ["API_SERVER_KEY"]=key
clock=0
def monotonic():
    return clock
def sleep(n):
    global clock
    clock+=n
time.monotonic,time.sleep=monotonic,sleep
class Response:
    def __init__(self,status,obj):
        self.status=status
        self.data=json.dumps(obj).encode()
    def getheader(self,name):
        return "Bearer"
    def read(self,n):
        return self.data[:n]
class Connection:
    def __init__(self,host,port,timeout):
        self.local=host=="127.0.0.1"
        assert timeout<=4
        assert (self.local and port==8642) or (host=="aleph.example.com" and port==None)
    def request(self,method,path,headers=None):
        assert method=="GET"
        if self.local:
            assert path=="/plugins/aleph-link/targets" and headers=={"Authorization":"Bearer "+key}
        else:
            assert path=="/agent-resources" and not headers
    def getresponse(self):
        if self.local:
            status=404 if case=="missing" or case=="recover" and not restarts else 200
            if case=="legacy" and not restarts or case=="stale":
                return Response(status,dict(version=1,url=callback))
            if case=="wrong-url":
                return Response(status,dict(version=1,url="https://other.example.com/agent-resources"))
            return Response(status,dict(version=1,binding="other" if case=="wrong" else identity,url=callback))
        return Response(302 if case=="redirect" else 401,dict(error=dict(code="wrong" if case=="proxy" else "unauthorized")))
    def close(self):pass
http.client.HTTPConnection=http.client.HTTPSConnection=Connection
def restart(args,**opts):
    assert args==["hermes","gateway","restart","--yes","--detach"] and opts["timeout"]<=25
    restarts.append(1)
subprocess.run=restart
def check():
    global clock
    clock=0
    try:
        exec(script,dict())
    except SystemExit as e:
        return e.code==0
    raise AssertionError()
for case,ok,count in [("ok",True,0),("missing",False,1),("recover",True,1),("wrong",False,0),("legacy",True,1),("stale",False,1),("wrong-url",False,0),("redirect",False,0),("proxy",False,0)]:
    restarts=[]
    assert check()==ok and len(restarts)==count,case`
	cmd := exec.Command(py, "-I", "-c", program, waitHermesLink)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("连接就绪检测失败 %v %s", err, out)
	}
}

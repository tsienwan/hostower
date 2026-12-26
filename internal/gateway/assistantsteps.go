package gateway

import (
	"errors"
	"time"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/snippet"
)

// 校验的是所选容器正在使用的接口密钥。标准输入由内核在批准后注入，
// 比对过程不输出容器环境，也不把密钥放进命令行或写到文件。
const checkHermesKey = `import hmac,os,sys
expected=os.environ.get("API_SERVER_KEY","").encode()
key=sys.stdin.buffer.read(8193)
if not expected or len(key)>8192 or not hmac.compare_digest(expected+b"\n",key):
    sys.exit("hostower: 请选择这个 Hermes 实例的接口密钥")`

// 插件初始化比容器启动晚。密钥只发送给本容器，回连探测不带凭据且不跟随跳转。
const waitHermesLink = `import http.client,json,os,subprocess,sys,time,urllib.parse
# 请求不带凭据，必须由 Aleph 自己要求 Bearer，代理的登录页或跳转均视为未接通。
def callback():
    u=urllib.parse.urlsplit(sys.argv[2])
    client=http.client.HTTPSConnection if u.scheme=="https" else http.client.HTTPConnection
    c=client(u.hostname,u.port,timeout=4)
    try:
        c.request("GET",u.path)
        r=c.getresponse()
        return r.status==401 and r.getheader("WWW-Authenticate")=="Bearer" and json.loads(r.read(4096)).get("error",{}).get("code")=="unauthorized"
    finally:
        c.close()
deadline=time.monotonic()+100
missing=0
while time.monotonic()<deadline:
    conn=http.client.HTTPConnection("127.0.0.1",8642,timeout=3)
    try:
        conn.request("GET","/plugins/aleph-link/targets",headers={"Authorization":"Bearer "+os.environ["API_SERVER_KEY"]})
        resp=conn.getresponse()
        # 已有卷会先由 s6 恢复旧网关，再由容器启动脚本启用插件。
        # 旧网关可能找不到路由，也可能已经启用不带绑定编号的旧版插件。
        # 只在回连地址吻合且缺少编号时兼容旧版，错误的编号或地址立即拒绝。
        legacy=resp.status==404
        if resp.status==200:
            info=json.loads(resp.read(1048576))
            if not isinstance(info,dict) or info.get("version")!=1 or info.get("url")!=sys.argv[2]:
                break
            if "binding" not in info:
                legacy=True
            elif info["binding"]!=sys.argv[1]:
                break
            elif callback():
                sys.exit(0)
        if legacy:
            missing+=1
            if missing==3 and deadline-time.monotonic()>35:
                subprocess.run(["hermes","gateway","restart","--yes","--detach"],stdin=subprocess.DEVNULL,
                               stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,timeout=25,check=True)
    except Exception:
        pass
    finally:
        conn.close()
    time.sleep(2)
sys.exit("hostower: 请检查 Hermes 的启动状态和 Aleph 回连地址")`

func (s *Server) assistantSteps(a, h bindingEnd, b apps.HermesBinding, key string, existing bool) (kernel.PlanSpec, error) {
	var plan kernel.PlanSpec
	bind := key != ""
	// 提交只进入待审批队列。绑定与解除都会改变两端的信任关系，
	// 声明 L3 让最终批准也只限所有者，并由内核要求现场验证和手动确认。
	plan.Declared = risk.L3
	plan.Snippet = bindingSource + b.ID
	action := "解除绑定"
	order := []bindingEnd{h, a}
	var next *apps.HermesBinding
	if bind {
		action = "双向绑定"
		order = []bindingEnd{a, h}
		next = &b
	}
	plan.Intent = action + " Aleph " + a.host + "/" + a.Instance + " ↔ Hermes " + h.host + "/" + h.Instance
	var changes []kernel.PlanStep
	updated := map[string]apps.Record{}
	for _, e := range order {
		app, ok := s.apps.Get(e.App)
		if !ok {
			return plan, errors.New(bindingUnavailable)
		}
		p, err := app.PlanBinding(e.Record, next)
		if err != nil {
			return plan, err
		}
		undo, err := app.PlanBinding(*p.BindingRecord, e.Binding)
		if err != nil {
			return plan, err
		}
		updated[e.App] = *p.BindingRecord
		changes = append(changes, kernel.PlanStep{Title: action + " · " + e.Instance, Host: e.host, Command: p.Command, Undo: undo.Command, Timeout: 5 * time.Minute})
	}
	step := func(title, host, cmd, undo string, input *kernel.Input) {
		plan.Steps = append(plan.Steps, kernel.PlanStep{Title: title, Host: host, Command: cmd, Undo: undo, Input: input, Timeout: 2 * time.Minute})
	}
	// 两端先预检，避免旧版本、同名容器、手动配置冲突或未撤销的授权引起无谓重建。
	run := "docker exec " + a.Instance + " /aleph -data /data "
	withKey := "docker exec -i " + a.Instance + " /aleph -data /data "
	id := "-bind-id " + snippet.Quote(b.ID)
	unbind := run + "-unbind-hermes " + id
	guard := apps.BindingContainer(a.Record) + " && "
	// 重建后等待本地管理接口，等待时不消费提供给最终绑定的标准输入。
	ready := apps.BindingContainer(updated[a.App]) + " && { for n in $(seq 1 25); do " + run + "-check-bind " + id + " </dev/null >/dev/null 2>&1 && break; sleep 1; done; } && "
	if !bind {
		step("检查是否还有助手授权", a.host, guard+run+"-check-bind -unbind-hermes "+id, "", nil)
		plan.Steps = append(plan.Steps, changes...)
		step("解除 Aleph 中的托管连接", a.host, ready+unbind, "", nil)
		return plan, nil
	}
	secret := &kernel.Input{Kind: "secret", Ref: "app/" + key, Label: "Hermes 接口密钥"}
	args := "-bind-hermes " + snippet.Quote(b.HermesURL) + " -bind-callback " + snippet.Quote(b.AlephURL) + " " + id
	if existing {
		args += " -bind-existing"
	}
	step("核对 Hermes 接口密钥", h.host, apps.BindingContainer(h.Record)+" && docker exec -i "+h.Instance+" python3 -I -c "+snippet.Quote(checkHermesKey), "", secret)
	step("检查 Aleph 版本和已有连接", a.host, guard+withKey+"-check-bind "+args+" || { echo 'hostower: 请检查 Aleph 是否已更新并确认现有连接'; exit 1; }", "", secret)
	plan.Steps = append(plan.Steps, changes...)
	step("等待 Hermes 回连接口就绪", h.host, apps.BindingContainer(updated[h.App])+" && docker exec --user hermes "+h.Instance+" python3 -I -c "+snippet.Quote(waitHermesLink)+" "+snippet.Quote(b.ID)+" "+snippet.Quote(b.AlephURL+"/agent-resources"), "", nil)
	step("验证并连接 Aleph 和 Hermes", a.host, ready+withKey+args, apps.BindingContainer(updated[a.App])+" && "+unbind, secret)
	return plan, nil
}

package apps

import (
	"errors"

	"github.com/tsienwan/hostower/internal/snippet"
)

// ---------- 给别的应用开启 Agent 的接口服务 ----------
//
// 别的应用（比如所有者自己的个人门户）要调用 Agent 时，经网页上的 /link/agent 把它生成的接口密钥交给面板。
// 容器版的 Hermes Agent 本来就开着接口服务，密钥是安装参数，走“修改设置”就行；
// 命令行版（脚本安装）的接口服务默认关着：由这里渲染的命令把开关、监听地址、端口写进 ~/.hermes/.env，
// 密钥从标准输入写进同一个文件，再重启它的网关。密钥不出现在命令、请求和审计里。

// AgentAPIKeyEnv 是命令行版 Hermes 的 .env 里接口密钥的变量名。
const AgentAPIKeyEnv = "API_SERVER_KEY"

// AgentAPIDefaultPort 是 Hermes 接口服务的默认端口。
const AgentAPIDefaultPort = "8642"

// AgentAPIScript 报告这个应用是不是命令行版 Hermes：接口服务要经 PlanAgentAPI 打开。
func (a *App) AgentAPIScript() bool {
	return a.Configure != nil && a.Configure.Kind == "hermes" && IsCLI(a.Type)
}

// PlanAgentAPI 渲染开启命令行版 Hermes 接口服务的命令。标准输入是一行 API_SERVER_KEY='密钥'。
// 命令换掉 .env 里接口服务的四行（别的行不动），重启网关，等它就绪，最后带着密钥在本机请求一次 /v1/models。
func (a *App) PlanAgentAPI(rec Record, bind, port string) (string, error) {
	if !a.AgentAPIScript() {
		return "", errors.New("这个应用不能这样开启接口服务")
	}
	if rec.App != a.Name || !InstanceRe.MatchString(rec.Instance) {
		return "", errors.New("实例和应用对不上")
	}
	if len(rec.Bins) == 0 {
		return "", errors.New("这台主机上的记录里没有命令名")
	}
	if !ValidBind(bind) {
		return "", errors.New("监听地址只能是 127.0.0.1、0.0.0.0，或者这台主机在 Tailscale / WireGuard 里的内网 IPv4 地址")
	}
	if !validPort(port) {
		return "", errors.New("端口要在 1 到 65535 之间")
	}
	bin := `"$HOME/.local/bin/` + rec.Bins[0] + `"`
	probeHost := bind
	if bind == BindAll {
		probeHost = BindLocal
	}

	var b []byte
	w := func(s string) { b = append(b, s...) }
	w(`umask 077; a="$HOME/.hostower/apps/` + rec.Instance + `"; `)
	w(`[ -r "$a/app.json" ] || { echo 'hostower: 这台主机上没有这个实例'; exit 3; }; `)
	// .env：去掉接口服务原来的四行，接上标准输入里的密钥和这里定的开关、地址、端口。
	script := `umask 077; e="$HOME/.hermes/.env"; mkdir -p "$HOME/.hermes" && touch "$e" || exit 1; ` +
		`{ grep -Ev '^(API_SERVER_ENABLED|API_SERVER_KEY|API_SERVER_HOST|API_SERVER_PORT)=' "$e"; cat; ` +
		`printf 'API_SERVER_ENABLED=true\nAPI_SERVER_HOST=%s\nAPI_SERVER_PORT=%s\n' ` + snippet.Quote(bind) + ` ` + snippet.Quote(port) + `; } > "$e.hostower" && mv -f "$e.hostower" "$e"`
	w("sh -c " + snippet.Quote(script) + ` || { echo 'hostower: 改不了 Hermes Agent 的 .env'; exit 1; }; `)
	// 网关只在启动时读 .env：重启（没装成服务时在后台另起一个），再等它就绪。
	w(`timeout 120 ` + bin + ` gateway restart --yes --detach >/dev/null 2>&1 </dev/null; `)
	w(`if ! out=$(timeout 120 ` + bin + ` gateway ensure --timeout 90 2>&1 </dev/null); then printf '%s\n' "$out" | tail -n 8; echo 'hostower: 配置已写入，但网关没有起来'; exit 1; fi; `)
	// 试连：密钥从 .env 读出来，经标准输入交给 curl，不出现在命令行参数里。
	w(`if command -v curl >/dev/null 2>&1; then i=0; while :; do code=$(sed -n "s/^API_SERVER_KEY='\(.*\)'$/header = \"Authorization: Bearer \1\"/p" "$HOME/.hermes/.env" | `)
	w(`curl -sS -o /dev/null -w '%{http_code}' -m 10 -K - ` + snippet.Quote("http://"+probeHost+":"+port+"/v1/models") + ` 2>/dev/null); `)
	w(`case "$code" in 2*) break;; 401|403) echo 'hostower: 接口服务起来了，但不认这个密钥'; exit 1;; esac; i=$((i+1)); `)
	w(`if [ "$i" -ge 30 ]; then echo "hostower: 配置已写入，但 ` + probeHost + `:` + port + ` 上没有接口服务（HTTP $code）"; exit 1; fi; sleep 2; done; fi; `)
	w(`echo 'hostower: 已开启 Hermes Agent 的接口服务：` + bind + `:` + port + `'`)
	return string(b), nil
}

package apps

import (
	"errors"

	"github.com/tsienwan/hostower/internal/snippet"
)

// ---------- 给别的应用开启 Agent 的接口服务 ----------
//
// 别的应用（比如所有者自己的个人门户）要调用 Agent 时，经网页上的 /link/agent 把它生成的接口密钥交给面板。
// 容器版的 Hermes Agent 本来就开着接口服务，密钥是安装参数，走“修改设置”就行；
// 命令行版的接口服务默认关着，由这里渲染的命令打开，密钥都经标准输入交给命令，不出现在命令、请求和审计里：
//   - Hermes Agent（脚本安装）：把开关、监听地址、端口写进 ~/.hermes/.env，密钥写进同一个文件，再重启它的网关。
//   - OpenClaw（npm 安装）：用 openclaw config set 的批量文件写好网关的监听地址、端口、令牌，打开聊天接口，
//     装成了服务就重启服务，没装就在后台起一个网关。它的聊天接口认的就是网关令牌，所以别的应用交来的密钥会成为新的网关令牌。

// AgentAPIKeyEnv 是标准输入里装密钥的那一行的变量名（命令行版 Hermes 的 .env 里也是这个名字）。
func (a *App) AgentAPIKeyEnv() string {
	if a.Configure != nil && a.Configure.Kind == "openclaw" {
		return "OPENCLAW_GATEWAY_TOKEN"
	}
	return "API_SERVER_KEY"
}

// AgentAPIScript 报告这个应用是不是命令行版 Hermes 或 OpenClaw：接口服务要经 PlanAgentAPI 打开。
func (a *App) AgentAPIScript() bool {
	return a.Configure != nil && (a.Configure.Kind == "hermes" || a.Configure.Kind == "openclaw") && IsCLI(a.Type)
}

// PlanAgentAPI 渲染开启命令行版 Agent 接口服务的命令。标准输入是一行 变量名='密钥'（变量名见 AgentAPIKeyEnv）。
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
	if a.Configure.Kind == "openclaw" {
		return planOpenClawAPI(rec, bin, bind, port, probeHost), nil
	}

	// Hermes：换掉 .env 里接口服务的四行（别的行不动），重启网关，等它就绪，最后带着密钥在本机请求一次 /v1/models。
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

// planOpenClawAPI 渲染开启命令行版 OpenClaw 聊天接口的命令。标准输入是一行 OPENCLAW_GATEWAY_TOKEN='密钥'。
func planOpenClawAPI(rec Record, bin, bind, port, probeHost string) string {
	// 监听地址：本机回环、所有网卡，或者指定的内网地址。
	mode, host := "custom", bind
	switch bind {
	case BindLocal:
		mode, host = "loopback", ""
	case BindAll:
		mode, host = "lan", ""
	}
	ops := `{"path":"gateway.mode","value":"local"},{"path":"gateway.bind","value":"` + mode + `"},`
	if host != "" {
		ops += `{"path":"gateway.customBindHost","value":"` + host + `"},`
	}
	ops += `{"path":"gateway.port","value":` + port + `},{"path":"gateway.auth.mode","value":"token"},` +
		`{"path":"gateway.http.endpoints.chatCompletions.enabled","value":true},{"path":"gateway.auth.token","value":"%s"}`

	var b []byte
	w := func(s string) { b = append(b, s...) }
	w(`umask 077; a="$HOME/.hostower/apps/` + rec.Instance + `"; `)
	w(`[ -r "$a/app.json" ] || { echo 'hostower: 这台主机上没有这个实例'; exit 3; }; `)
	// 密钥从标准输入读进变量；只认页面生成密钥时用的字符，这样放进 JSON 不用转义。
	w(`IFS= read -r line || [ -n "$line" ]; k=${line#OPENCLAW_GATEWAY_TOKEN=\'}; k=${k%\'}; `)
	w(`case "$k" in *[!A-Za-z0-9._~-]*|'') echo 'hostower: 接口密钥的格式不对'; exit 1;; esac; `)
	w(`[ ${#k} -ge 32 ] || { echo 'hostower: 接口密钥太短'; exit 1; }; `)
	// 批量文件只有本账号能读，写完设置马上删掉；printf 是 shell 内建命令，密钥不会出现在进程的参数里。
	w(`f=$(mktemp) || exit 1; trap 'rm -f "$f"' EXIT; `)
	w(`printf ` + snippet.Quote("["+ops+"]") + ` "$k" > "$f" || exit 1; `)
	w(`if ! out=$(timeout 120 ` + bin + ` config set --batch-file "$f" 2>&1 </dev/null); then rm -f "$f"; printf '%s\n' "$out" | tail -n 8; echo 'hostower: 改不了 OpenClaw 的网关设置'; exit 1; fi; rm -f "$f"; `)
	// 装成了服务（systemd 用户服务等）就重启它；没装就在后台起一个，--force 先停掉占着这个端口的旧网关。
	w(`if timeout 60 ` + bin + ` gateway status --json --no-probe 2>/dev/null </dev/null | grep -q '"loaded": *true'; then `)
	w(`if ! out=$(timeout 180 ` + bin + ` gateway restart 2>&1 </dev/null); then printf '%s\n' "$out" | tail -n 8; echo 'hostower: 设置已写入，但重启网关服务失败'; exit 1; fi; `)
	w(`else mkdir -p "$HOME/.openclaw" && nohup setsid ` + bin + ` gateway --force > "$HOME/.openclaw/hostower-gateway.log" 2>&1 </dev/null & fi; `)
	// 网关启动要十几秒：最多等两分钟，带着密钥在本机请求一次 /v1/models。密钥经标准输入交给 curl。
	w(`if command -v curl >/dev/null 2>&1; then i=0; while :; do code=$(printf 'header = "Authorization: Bearer %s"\n' "$k" | `)
	w(`curl -sS -o /dev/null -w '%{http_code}' -m 10 -K - ` + snippet.Quote("http://"+probeHost+":"+port+"/v1/models") + ` 2>/dev/null); `)
	// 401 也接着等：换令牌时旧网关可能还没被换下来。
	w(`case "$code" in 2*) break;; esac; i=$((i+1)); `)
	w(`if [ "$i" -ge 60 ]; then tail -n 8 "$HOME/.openclaw/hostower-gateway.log" 2>/dev/null; `)
	w(`case "$code" in 401|403) echo 'hostower: 网关起来了，但不认这个令牌';; *) echo "hostower: 设置已写入，但 ` + probeHost + `:` + port + ` 上没有聊天接口（HTTP $code）";; esac; exit 1; fi; sleep 2; done; fi; `)
	w(`echo 'hostower: 已开启 OpenClaw 的聊天接口：` + bind + `:` + port + `'`)
	return string(b)
}

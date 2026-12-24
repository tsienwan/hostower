package apps

import (
	"errors"
	"net/url"
	"strings"

	"github.com/tsienwan/hostower/internal/snippet"
)

// ---------- 把 Agent 接到 Hostower 的 MCP 入口 ----------
//
// 所有者在“已安装”里点“连接到 Hostower”：网关签发一个 MCP 令牌、存成凭据，再提交一个普通请求，
// 把 MCP 地址写进 Agent 的配置、令牌从标准输入写进它的 .env（配置里只写 ${HOSTOWER_MCP_TOKEN}）。
// 令牌不出现在命令、请求和审计里。断开时删掉这两处。

// MCPEnv 是 MCP 令牌在 Agent 的 .env 里的变量名。
const MCPEnv = "HOSTOWER_MCP_TOKEN"

// MCPServerName 是写进 Agent 配置里的 MCP 服务名。
const MCPServerName = "hostower"

// mcpKinds 是能一键接入的 Agent。Claude Code 和 Codex 由面板包了启动脚本：令牌放在实例目录的 mcp.env，由启动脚本读进环境。
var mcpKinds = map[string]bool{"hermes": true, "openclaw": true, "claude": true, "codex": true}

// mcpWrapped 是令牌经启动脚本读入的那几种（配置里只引用环境变量）。
var mcpWrapped = map[string]bool{"claude": true, "codex": true}

// codexMCPAppend 是 Codex 的 config.toml 里接入 Hostower 的那一段：地址从实例目录的 mcp.url 读（配 API Key 重写 config.toml 时据此补回去）。
const codexMCPAppend = `if [ -r "$a/mcp.url" ]; then read -r u < "$a/mcp.url"; printf '\n[mcp_servers.hostower]\nurl = "%s"\nbearer_token_env_var = "HOSTOWER_MCP_TOKEN"\n' "$u" >> "$a/home/config.toml" || exit 1; fi; `

// MCPCapable 报告这个应用能不能一键接入 Hostower 的 MCP 入口：脚本装的和容器版都算。
func (a *App) MCPCapable() bool {
	if a.Configure == nil || !mcpKinds[a.Configure.Kind] {
		return false
	}
	_, inContainer := agentContainers[a.Configure.Kind]
	return IsCLI(a.Type) || (inContainer && a.Type == TypeCompose)
}

// ValidMCPEndpoint 核对 MCP 地址：完整的 http(s) 地址，不带账号、参数，也没有会被 shell 或 JSON 误解的字符。
func ValidMCPEndpoint(s string) error {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		len(s) > 300 || strings.ContainsAny(s, "'\"`$\\ \n\r\t{}") {
		return errors.New("面板的访问地址不能用来接入 MCP")
	}
	return nil
}

// PlanMCP 渲染接入（connect 为真）或断开的命令。接入时标准输入是一行 HOSTOWER_MCP_TOKEN='令牌'，
// 由命令合并进 Agent 的 .env；断开时没有标准输入。接入的最后用 Agent 自己的命令试连一次，连不上就算失败。
func (a *App) PlanMCP(rec Record, endpoint string, connect bool) (string, error) {
	if !a.MCPCapable() {
		return "", errors.New("这个应用不能接入 Hostower 的 MCP")
	}
	if rec.App != a.Name || !InstanceRe.MatchString(rec.Instance) {
		return "", errors.New("实例和应用对不上")
	}
	if connect {
		if err := ValidMCPEndpoint(endpoint); err != nil {
			return "", err
		}
	}
	kind, inst := a.Configure.Kind, rec.Instance
	_, inContainer := agentContainers[kind]
	inContainer = inContainer && a.Type == TypeCompose
	if mcpWrapped[kind] {
		return a.planWrappedMCP(rec, endpoint, connect)
	}

	// run 把一条 Agent 自己的命令包成在主机上（或容器里）运行的样子。
	var run func(args string) string
	var envFile, execIn string
	if inContainer {
		ct := agentContainers[kind]
		execIn = "docker exec "
		if ct.user != "" {
			execIn += "-u " + ct.user + " "
		}
		run = func(args string) string { return execIn + inst + " " + kind + " " + args }
		envFile = ct.env
	} else {
		if len(rec.Bins) == 0 {
			return "", errors.New("这台主机上的记录里没有命令名")
		}
		bin := `"$HOME/.local/bin/` + rec.Bins[0] + `"`
		run = func(args string) string { return bin + " " + args }
		envFile = `$HOME/` + agentHome[kind] + `/.env`
	}

	var b strings.Builder
	w := func(s string) { b.WriteString(s) }
	w(`umask 077; a="$HOME/.hostower/apps/` + inst + `"; `)
	w(`[ -r "$a/app.json" ] || { echo 'hostower: 这台主机上没有这个实例'; exit 3; }; `)
	if inContainer {
		w(`[ "$(docker inspect -f '{{.State.Running}}' ` + inst + ` 2>/dev/null)" = true ] || { echo 'hostower: 容器没在运行：先在“已安装”里启动它'; exit 3; }; `)
	}

	// .env：接入时换掉（或加上）令牌那一行，断开时删掉它；别的行不动。
	edit := `{ grep -v "^` + MCPEnv + `=" "$e"; cat; }`
	if !connect {
		edit = `grep -v "^` + MCPEnv + `=" "$e"`
	}
	script := `umask 077; e="` + envFile + `"; mkdir -p "$(dirname "$e")" && touch "$e" || exit 1; ` + edit + ` > "$e.hostower"; mv -f "$e.hostower" "$e"`
	if inContainer {
		ct := agentContainers[kind]
		w("docker exec -i ")
		if ct.user != "" {
			w("-u " + ct.user + " ")
		}
		w(inst + " sh -c " + snippet.Quote(script))
	} else {
		w("sh -c " + snippet.Quote(script))
	}
	if !connect {
		w(" </dev/null")
	}
	w(` || { echo 'hostower: 改不了 ` + kind + ` 的 .env'; exit 1; }; `)

	header := "Bearer ${" + MCPEnv + "}"
	fail := ` || { echo 'hostower: 写入 MCP 配置失败'; exit 1; }; `
	switch {
	case connect && kind == "hermes":
		w(run("config set mcp_servers."+MCPServerName+".url "+snippet.Quote(endpoint)) + ` >/dev/null </dev/null` + fail)
		w(run("config set mcp_servers."+MCPServerName+".headers.Authorization "+snippet.Quote(header)) + ` >/dev/null </dev/null` + fail)
	case connect && kind == "openclaw":
		cfg := `{"url":"` + endpoint + `","transport":"streamable-http","headers":{"Authorization":"` + header + `"}}`
		w(run("mcp set "+MCPServerName+" "+snippet.Quote(cfg)) + ` >/dev/null </dev/null` + fail)
	case kind == "hermes":
		// 没配过时 unset 会报错，断开照样算成功。
		w(run("config unset mcp_servers."+MCPServerName) + ` >/dev/null 2>&1 </dev/null; `)
	default:
		w(run("mcp unset "+MCPServerName) + ` >/dev/null 2>&1 </dev/null; `)
	}

	if inContainer {
		// OpenClaw 的网关只在启动时连 MCP 服务、读 .env；Hermes 旧一点的版本也是，新的会自己发现配置变了。一律重启，
		// 等健康检查通过（镜像没有健康检查的，等它跑起来）。
		w("docker restart " + inst + " >/dev/null || exit 1; ")
		w(`i=0; until [ "$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else if .State.Running}}healthy{{end}}' ` + inst + ` 2>/dev/null)" = healthy ]; do i=$((i+1)); `)
		w(`if [ "$i" -ge 120 ]; then echo 'hostower: 容器两分钟内没有起来，最近的日志：'; docker logs --tail 30 ` + inst + ` 2>&1; exit 1; fi; sleep 1; done; `)
	}
	if !connect {
		w(`echo 'hostower: 已从 ` + kind + ` 的配置里删掉 Hostower 的 MCP'`)
		return b.String(), nil
	}
	// 试连：用 Agent 自己的命令，带着写好的令牌连一次面板。
	probe := "mcp test " + MCPServerName
	if kind == "openclaw" {
		probe = "mcp probe " + MCPServerName
	}
	w(`if ! out=$(timeout 90 ` + run(probe) + ` 2>&1 </dev/null); then printf '%s\n' "$out" | tail -n 8; `)
	w(`echo 'hostower: 配置已写入，但连不上 ` + endpoint + `：确认这台主机能打开面板的访问地址、证书是正式的'; exit 1; fi; `)
	if kind == "hermes" {
		w(`echo 'hostower: 已接入 Hostower 的 MCP；已经开着的对话用 /reload mcp 或者重新开始后生效'`)
	} else {
		w(`echo 'hostower: 已接入 Hostower 的 MCP'`)
	}
	return b.String(), nil
}

// planWrappedMCP 是 Claude Code、Codex 这类由面板包了启动脚本的命令行工具：
// 令牌写进实例目录的 mcp.env（只有登录账号可读），地址写进 mcp.url，启动脚本运行时把 mcp.env 读进环境；
// 再用工具自己的 mcp 命令登记服务（配置里只引用环境变量）。Claude Code 登记在用户级配置（~/.claude.json）里，
// Codex 登记在面板给它的 CODEX_HOME 里。接入的最后用 curl 带着令牌连一次面板。
func (a *App) planWrappedMCP(rec Record, endpoint string, connect bool) (string, error) {
	if !IsCLI(a.Type) || len(rec.Bins) == 0 {
		return "", errors.New("这台主机上的记录里没有命令名")
	}
	kind, inst := a.Configure.Kind, rec.Instance
	bin := `"$HOME/.local/bin/` + rec.Bins[0] + `"`
	binDir := npmBinDir
	if a.Type == TypeBinary {
		binDir = `$a/bin`
	}
	var b strings.Builder
	w := func(s string) { b.WriteString(s) }
	w(`umask 077; a="$HOME/.hostower/apps/` + inst + `"; `)
	w(`[ -r "$a/app.json" ] || { echo 'hostower: 这台主机上没有这个实例'; exit 3; }; `)
	remove := bin + " mcp remove " + MCPServerName
	if kind == "claude" {
		remove = bin + " mcp remove -s user " + MCPServerName
	}
	// 先删掉旧的登记（没有时报错，不管它）。
	w(remove + ` >/dev/null 2>&1 </dev/null; `)
	if !connect {
		w(`rm -f "$a/mcp.env" "$a/mcp.url"; `)
		w(`echo 'hostower: 已从 ` + rec.Bins[0] + ` 的配置里删掉 Hostower 的 MCP'`)
		return b.String(), nil
	}
	w(`cat > "$a/mcp.env" || exit 1; printf '%s\n' ` + snippet.Quote(endpoint) + ` > "$a/mcp.url" || exit 1; `)
	// 老版本装的启动脚本不读 mcp.env：换成新的。
	w(wrapperScript(inst, rec.Bins, binDir))
	fail := ` || { echo 'hostower: 写入 MCP 配置失败'; exit 1; }; `
	if kind == "claude" {
		w(bin + " mcp add -s user --transport http " + MCPServerName + " " + snippet.Quote(endpoint) + " -H " + snippet.Quote("Authorization: Bearer ${"+MCPEnv+"}") + ` >/dev/null </dev/null` + fail)
	} else {
		w(bin + " mcp add " + MCPServerName + " --url " + snippet.Quote(endpoint) + " --bearer-token-env-var " + MCPEnv + ` >/dev/null 2>&1 </dev/null` + fail)
	}
	// 试连：令牌从 mcp.env 读，经标准输入交给 curl，不出现在命令行参数里。
	w(`if command -v curl >/dev/null 2>&1; then code=$( (set -a; . "$a/mcp.env"; printf 'header = "Authorization: Bearer %s"\n' "$` + MCPEnv + `") | `)
	w(`curl -sS -o /dev/null -w '%{http_code}' -m 20 -K - -X POST -H 'Content-Type: application/json' --data '{"jsonrpc":"2.0","id":1,"method":"ping"}' ` + snippet.Quote(endpoint) + ` 2>/dev/null); `)
	w(`case "$code" in 2*) ;; 401|403) echo 'hostower: 配置已写入，但面板不认这个令牌'; exit 1;; *) echo "hostower: 配置已写入，但连不上 ` + endpoint + `（HTTP $code）：确认这台主机能打开面板的访问地址、证书是正式的"; exit 1;; esac; fi; `)
	w(`echo 'hostower: 已接入 Hostower 的 MCP，下次运行 ` + rec.Bins[0] + ` 时生效'`)
	return b.String(), nil
}

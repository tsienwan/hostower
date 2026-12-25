package apps

import (
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/tsienwan/hostower/internal/snippet"
)

// 只在目标 Hermes 容器内由普通用户运行。命令里只有目标、权限和由面板生成的连接参数。
//
//go:embed aleph_resources.py
var alephResourcesPy string

type AlephResources struct {
	Instance string `json:"instance"`
	Profile  string `json:"profile"`
	Op       string `json:"op"`
	Mode     string `json:"mode"`
	Local    string `json:"local"`
	Endpoint string `json:"endpoint"`
}

var alephProfile = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
var alephHost = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)
var alephNumericHost = regexp.MustCompile(`^(?:[0-9]+|0x[0-9a-f]+)(?:\.(?:[0-9]+|0x[0-9a-f]+))*$`)

// 网络由 Hostower 单独创建，Compose 重建容器不会删除它。只补回本实例原先的连接；
// 既不加入用户创建的网络，也不从标签拼命令或接受任意别名。
func alephRejoin(rec Record) string {
	return alephNetworks(rec, false)
}

// 卸载任一端都释放专网，避免重用实例名后接入旧网络。保留数据时可在重装后手动接回。
func alephNetworks(rec Record, remove bool) string {
	var role string
	switch rec.App {
	case "aleph":
		role = "peer"
	case "hermes-docker":
		role = "hermes"
	default:
		return ""
	}
	if !InstanceRe.MatchString(rec.Instance) {
		return ""
	}
	other := "peer"
	if role == "peer" {
		other = "hermes"
	}
	// 同一个 Aleph 可以连多份专网。逐条核对两端和实际成员，不让一份异常连接影响别的助手。
	action := `if ! printf '%s\n' "$members" | grep -qxF "$ares"; then docker network connect --alias "$ares-$n" "$n" "$ares" || failed=1; fi; `
	if remove {
		action = `if printf '%s\n' "$members" | grep -qxF -- "$other"; then docker network disconnect "$n" "$other" || { failed=1; continue; }; fi; docker network rm "$n" >/dev/null || failed=1; `
	}
	return ` && ( failed=0; ares=` + rec.Instance + `; nets="$(docker network ls --filter label=com.hostower.aleph.` + role + `=` + rec.Instance + ` --format '{{.Name}}')" || exit 1; ` +
		`for n in $nets; do printf '%s\n' "$n" | grep -Eq '^hw-ar-[0-9a-f]{20}$' || continue; ` +
		`[ "$(docker network inspect -f '{{.Internal}} {{index .Labels "com.hostower.aleph"}} {{index .Labels "com.hostower.aleph.` + role + `"}}' "$n")" = "true $n $ares" ] || continue; ` +
		`other="$(docker network inspect -f '{{index .Labels "com.hostower.aleph.` + other + `"}}' "$n")" || { failed=1; continue; }; ` +
		`printf '%s\n' "$other" | grep -Eq '^[a-z0-9][a-z0-9-]{0,30}$' && [ "$other" != "$ares" ] || continue; ` +
		`members="$(docker network inspect -f '{{range .Containers}}{{println .Name}}{{end}}' "$n")" || { failed=1; continue; }; ` +
		`for c in $members; do [ "$c" = "$ares" ] || [ "$c" = "$other" ] || { failed=1; continue 2; }; done; ` +
		action + `done; [ "$failed" = 0 ]; )`
}

// 远程地址不接受参数、片段、凭据、重定向和路径变体。同机明文地址只能由安装记录推导。
func validAlephURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || len(raw) > 300 ||
		raw != "https://"+u.Host+"/agent-resources" || u.Path != "/agent-resources" ||
		strings.HasSuffix(u.Host, ":") || strings.ContainsAny(u.Host, "%\\") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	// 只接受标准写法的 IP。缩写、八进制或十六进制的数字地址在不同客户端的解释不一致。
	if ip := net.ParseIP(host); ip != nil {
		if strings.HasPrefix(u.Host, "[") != strings.Contains(host, ":") || ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
			return false
		}
	} else if strings.HasPrefix(u.Host, "[") || len(host) > 253 || !alephHost.MatchString(host) || alephNumericHost.MatchString(host) || strings.HasSuffix(host, ".localhost") {
		return false
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != p {
			return false
		}
	}
	return true
}

func (a AlephResources) Command() (string, error) {
	bad := errors.New("请选择 Hermes 助手、Aleph 地址和匹配的授权")
	if !InstanceRe.MatchString(a.Instance) || a.Profile != "" && (!alephProfile.MatchString(a.Profile) || a.Profile == "default") {
		return "", bad
	}
	switch a.Op {
	case "connect":
		if a.Mode != "search" && a.Mode != "confirm" && a.Mode != "auto" {
			return "", bad
		}
		if a.Local != "" {
			if a.Endpoint != "" || !InstanceRe.MatchString(a.Local) || a.Local == a.Instance {
				return "", bad
			}
		} else if !validAlephURL(a.Endpoint) {
			return "", bad
		}
	case "check", "disconnect", "recover":
		if a.Local != "" || a.Endpoint != "" || a.Mode != "" {
			return "", bad
		}
	default:
		return "", bad
	}
	// 每个助手使用独立的内部网络。不让它加入 Aleph 的默认网络，也不接触索引或网盘容器。
	sum := sha256.Sum256([]byte(a.Instance + "/" + a.Profile))
	network := fmt.Sprintf("hw-ar-%x", sum[:10])
	endpoint := a.Endpoint
	if a.Local != "" {
		endpoint = "http://" + a.Local + "-" + network + ":8660/agent-resources"
	}
	q := snippet.Quote
	cmd := memoryHead(a.Instance) + memoryUp(a.Instance) +
		`[ "$(docker inspect --type container -f '{{index .Config.Labels "com.hostower.app"}} {{index .Config.Labels "com.docker.compose.service"}}' ` + a.Instance + ` 2>/dev/null)" = "` + a.Instance + ` hermes" ] || { echo 'hostower: 请选择正在运行的容器版 Hermes'; exit 1; }; ` +
		`exec 9>>"$a/aleph.lock"; flock -n 9 || { echo 'hostower: 上一个操作还没做完，等它做完再试'; exit 1; }; ` +
		"h=" + a.Instance + "; net=" + network + "; script=" + q(strings.TrimSpace(alephResourcesPy)) + "; " +
		`run() { docker exec -i -u hermes "$h" python3 -I -c "$script" "$1" ` + q(a.Profile) + " " + q(a.Mode) + " " + q(endpoint) + `; }; `
	if a.Op == "check" {
		return cmd + "run check </dev/null", nil
	}
	cmd += `run idle </dev/null || exit 1; `
	if a.Profile != "" {
		cmd += `reload() { run reload-profile </dev/null; }; `
	} else {
		cmd += `reload() { run idle </dev/null && docker restart -t 60 "$h" >/dev/null; }; `
	}
	cmd += `owned() { [ "$(docker network inspect -f '{{.Internal}} {{index .Labels "com.hostower.aleph"}} {{index .Labels "com.hostower.aleph.hermes"}}' "$net" 2>/dev/null)" = "true $net $h" ]; }; ` +
		`pair() { printf '%s\n' "$1" | grep -Eq '^[a-z0-9][a-z0-9-]{0,30}$' && [ "$1" != "$h" ] || return 1; ` +
		`members="$(docker network inspect -f '{{range .Containers}}{{println .Name}}{{end}}' "$net")" || return 1; ` +
		`for c in $members; do [ "$c" = "$h" ] || [ "$c" = "$1" ] || return 1; done; }; ` +
		`drop() { if owned; then old="$(docker network inspect -f '{{index .Labels "com.hostower.aleph.peer"}}' "$net")" || return 1; pair "$old" || return 1; ` +
		`for c in $members; do docker network disconnect "$net" "$c" || return 1; done; docker network rm "$net" >/dev/null; fi; }; ` +
		`restore() { status="$(run rollback </dev/null)" || { echo "$status"; return 1; }; reload && run ready </dev/null || return 1; if [ "$status" = drop ]; then drop || return 1; fi; run commit </dev/null; }; `
	if a.Op == "recover" {
		// 写恢复记录之前断电，只清理本助手专网。若有其他容器加入，保留整个网络。
		return cmd + `status="$(run recover-status </dev/null)" || { echo "$status"; exit 1; }; ` +
			`if [ "$status" = pending ]; then restore; else ` +
			`[ "$status" = empty ] && owned || { echo 'hostower: 没有需要恢复的配置'; exit 1; }; ` +
			`drop || exit 1; echo 'hostower: 已移除托管的 Aleph 连接'; fi`, nil
	}
	// 断电可能发生在创建网络之后、写恢复记录之前。持锁读取实际配置，确认没有
	// 托管连接和待恢复记录后，才可以回收上次遗留的专网并切换到另一个同机实例。
	cmd += `status="$(run status </dev/null)" || { echo "$status"; exit 1; }; if [ "$status" = empty ] && owned; then drop || exit 1; `
	if a.Op == "disconnect" {
		cmd += `echo 'hostower: 已移除托管的 Aleph 连接'; exit 0; `
	}
	cmd += `fi; `
	cmd += `created=0; applied=0; attached=""; undo() { if [ "$applied" = 1 ]; then restore || echo 'hostower: 回滚未完成，请检查 Hermes'; elif [ "$created" = 1 ]; then drop; else for c in $attached; do docker network disconnect "$net" "$c" 2>/dev/null; done; fi; }; trap undo EXIT; `
	if a.Local != "" {
		cmd += `peer=` + a.Local + `; [ -r "$HOME/.hostower/apps/` + a.Local + `/app.json" ] && [ "$(docker inspect --type container -f '{{.State.Running}} {{index .Config.Labels "com.hostower.app"}} {{index .Config.Labels "com.docker.compose.service"}}' "$peer" 2>/dev/null)" = "true $peer aleph" ] || { echo 'hostower: 请选择同一主机上正在运行的 Aleph'; exit 1; }; ` +
			`if ! owned; then docker network create --internal --label "com.hostower.aleph=$net" --label "com.hostower.aleph.hermes=$h" --label "com.hostower.aleph.peer=$peer" "$net" >/dev/null || exit 1; created=1; fi; ` +
			`[ "$(docker network inspect -f '{{index .Labels "com.hostower.aleph.peer"}}' "$net")" = "$peer" ] || { echo 'hostower: 更换地址前请先断开原连接'; exit 1; }; ` +
			`pair "$peer" || { echo 'hostower: Aleph 资源配置不一致，请检查助手的配置'; exit 1; }; ` +
			`attach() { if ! docker network inspect -f '{{range .Containers}}{{println .Name}}{{end}}' "$net" | grep -qxF "$1"; then docker network connect --alias "$1-$net" "$net" "$1" || exit 1; attached="$attached $1"; fi; }; attach "$peer"; attach "$h"; `
	}
	verify := "removed"
	if a.Op == "connect" {
		verify = "verified"
	}
	cmd += "run " + a.Op + ` || exit 1; applied=1; reload && run ` + verify + ` </dev/null && run commit </dev/null || exit 1; trap - EXIT; `
	if a.Op == "disconnect" {
		cmd += `drop || exit 1; echo 'hostower: 已移除托管的 Aleph 连接'`
	} else {
		cmd += `echo 'hostower: 已接入 Aleph 资源'`
	}
	return cmd, nil
}

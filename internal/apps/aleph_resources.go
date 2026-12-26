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
//go:embed aleph-link/aleph_resources.py
var alephResourcesTemplate string

//go:embed aleph-link/aleph-resources/SKILL.md
var alephResourceSkill string

// 直连插件和面板命令共用同一份说明。只在构建时打包，运行时不接收远端传来的提示词。
var alephResourcesPy = strings.Replace(alephResourcesTemplate, `"__ALEPH_RESOURCE_SKILL__"`,
	strconv.Quote(strings.ReplaceAll(alephResourceSkill, "\r\n", "\n")), 1)

type AlephResources struct {
	Instance    string `json:"instance"`
	Profile     string `json:"profile"`
	Op          string `json:"op"`
	Mode        string `json:"mode"`
	Local       string `json:"local"`
	Endpoint    string `json:"endpoint"`
	AdapterHost string `json:"adapterHost,omitempty"`
	Adapter     string `json:"adapter,omitempty"`
	// 由网关从适配器已登记的授权中取得，不接受浏览器指定的摘要。
	GrantSHA256 string `json:"-"`
}

var alephProfile = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
var alephGrantHash = regexp.MustCompile(`^[0-9a-f]{64}$`)
var alephHost = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)
var alephNumericHost = regexp.MustCompile(`^(?:[0-9]+|0x[0-9a-f]+)(?:\.(?:[0-9]+|0x[0-9a-f]+))*$`)

// 网络由 Hostower 单独创建，Compose 重建容器不会删除它。只补回本实例原先的连接；
// 既不加入用户创建的网络，也不从标签拼命令或接受任意别名。
func alephRejoin(rec Record) string {
	return alephNetworks(rec, false)
}

// 保留旧专网的逻辑实例名。适配器另带类型标记，以免接错同名的 Aleph 或恰好叫 xxx-relay 的实例。
const alephPeerLabel = `{{index .Labels "com.hostower.aleph.peer"}}{{with index .Labels "com.hostower.aleph.adapter"}}/{{.}}{{end}}`
const alephHermesLabel = `{{index .Labels "com.hostower.aleph.hermes"}}`
const alephLabels = `ares_label() { [ "$(docker inspect --type container -f '{{index .Config.Labels "com.hostower.app"}} {{index .Config.Labels "com.docker.compose.project"}} {{index .Config.Labels "com.docker.compose.service"}}' "$1" 2>/dev/null)" = "$2 $2 $3" ]; }; `

// 卸载任一端都释放专网，避免重用实例名后接入旧网络。保留数据时可在重装后手动接回。
func alephNetworks(rec Record, remove bool) string {
	if !InstanceRe.MatchString(rec.Instance) {
		return ""
	}
	role, self, other := "peer", alephPeerLabel, alephHermesLabel
	expect, name := rec.Instance, rec.Instance
	alias := "$ares-$n"
	check := ""
	switch rec.App {
	case "aleph":
		if strings.HasSuffix(name, "-relay") && !remove {
			check = `ares_label "$ares" "$ares" aleph || { failed=1; continue; }; `
		}
	case SearchAdapter:
		expect += "/relay"
		name += "-relay"
		alias = rec.Instance + "-$n.relay.invalid"
		if !remove {
			check = `ares_label "$ares" ` + rec.Instance + ` relay || { failed=1; continue; }; `
		}
		check += `if member "$other"; then ares_label "$other" "$other" hermes || { failed=1; continue; }; fi; `
	case "hermes-docker":
		role, self, other = "hermes", alephHermesLabel, alephPeerLabel
		check = `case "$other" in */relay) source=${other%/relay}; valid "$source" || { failed=1; continue; }; other="$source-relay"; `
		if !remove {
			check += `ares_label "$ares" "$ares" hermes || { failed=1; continue; }; `
		}
		check += `if member "$other"; then ares_label "$other" "$source" relay || { failed=1; continue; }; fi;; ` +
			`*-relay) if member "$other"; then ares_label "$other" "$other" aleph || { failed=1; continue; }; fi;; esac; `
	default:
		return ""
	}
	// 同一个来源可以连多份专网。逐条核对本端标签、对端名称和成员，不让一份异常连接影响别的助手。
	action := `if ! member "$ares"; then docker network connect --alias "` + alias + `" "$n" "$ares" || failed=1; fi; `
	if remove {
		action = `if member "$other"; then docker network disconnect "$n" "$other" || { failed=1; continue; }; fi; docker network rm "$n" >/dev/null || failed=1; `
	}
	return ` && ( failed=0; ares=` + name + `; ` + alephLabels +
		`valid() { printf '%s\n' "$1" | grep -Eq '^[a-z0-9][a-z0-9-]{0,30}$'; }; member() { printf '%s\n' "$members" | grep -qxF -- "$1"; }; ` +
		`nets="$(docker network ls --filter label=com.hostower.aleph.` + role + `=` + rec.Instance + ` --format '{{.Name}}')" || exit 1; ` +
		`for n in $nets; do printf '%s\n' "$n" | grep -Eq '^hw-ar-[0-9a-f]{20}$' || continue; ` +
		`[ "$(docker network inspect -f '{{.Internal}} {{index .Labels "com.hostower.aleph"}} ` + self + `' "$n")" = "true $n ` + expect + `" ] || continue; ` +
		`other="$(docker network inspect -f '` + other + `' "$n")" || { failed=1; continue; }; ` +
		`valid "${other%/relay}" && [ "$other" != "$ares" ] || continue; ` +
		`members="$(docker network inspect -f '{{range .Containers}}{{println .Name}}{{end}}' "$n")" || { failed=1; continue; }; ` +
		check +
		`[ "$other" != "$ares" ] || { failed=1; continue; }; ` +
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

// ManagedHermesCheck 在批准的命令内再次核对容器归属，防止等待期间被同名的其他服务替换。
func ManagedHermesCheck(instance string) string {
	if !InstanceRe.MatchString(instance) {
		return "exit 1; "
	}
	return `[ "$(docker inspect --type container -f '{{index .Config.Labels "com.hostower.app"}} {{index .Config.Labels "com.docker.compose.service"}}' ` + instance + ` 2>/dev/null)" = "` + instance + ` hermes" ] || { echo 'hostower: 请选择正在运行的容器版 Hermes'; exit 1; }; `
}

func (a AlephResources) Command() (string, error) {
	bad := errors.New("请选择 Hermes 助手、Aleph 地址和匹配的授权")
	if !InstanceRe.MatchString(a.Instance) || a.Profile != "" && (!alephProfile.MatchString(a.Profile) || a.Profile == "default") {
		return "", bad
	}
	switch a.Op {
	case "connect":
		if a.Adapter != "" || a.AdapterHost != "" || a.GrantSHA256 != "" {
			if a.Mode != "search" || !InstanceRe.MatchString(a.Adapter) || a.AdapterHost == "" ||
				(a.Local != "" && (a.Local != a.Adapter || a.Instance == a.Adapter+"-relay" || a.Instance == a.Adapter+"-search")) ||
				!alephGrantHash.MatchString(a.GrantSHA256) {
				return "", errors.New("请选择与搜索适配器匹配的只读授权")
			}
		}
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
		if a.Local != "" || a.Endpoint != "" || a.Mode != "" || a.Adapter != "" || a.AdapterHost != "" || a.GrantSHA256 != "" {
			return "", bad
		}
	default:
		return "", bad
	}
	// 每个助手使用独立的内部网络。不让它加入 Aleph 的默认网络，也不接触索引或网盘容器。
	sum := sha256.Sum256([]byte(a.Instance + "/" + a.Profile))
	network := fmt.Sprintf("hw-ar-%x", sum[:10])
	endpoint := a.Endpoint
	alias := a.Local + "-" + network
	if a.Adapter != "" {
		// 单独的 DNS 后缀与任何直连 Aleph 实例名都不相同，专网消失后也不会落到公网域名。
		alias += ".relay.invalid"
	}
	if a.Local != "" {
		endpoint = "http://" + alias + ":8660/agent-resources"
	}
	q := snippet.Quote
	grant := ""
	if a.GrantSHA256 != "" {
		// 与适配器的公开授权编号一致。命令和审计均不包含密钥或其完整摘要。
		id := sha256.Sum256([]byte("hostower/search-relay/grant/" + a.GrantSHA256))
		grant = fmt.Sprintf(" %x", id[:8])
	}
	cmd := memoryHead(a.Instance) + memoryUp(a.Instance) + ManagedHermesCheck(a.Instance) +
		`exec 9>>"$a/aleph.lock"; flock -n 9 || { echo 'hostower: 上一个操作还没做完，等它做完再试'; exit 1; }; ` +
		"h=" + a.Instance + "; net=" + network + "; script=" + q(strings.TrimSpace(alephResourcesPy)) + "; " +
		`run() { docker exec -i -u hermes "$h" python3 -I -c "$script" "$1" ` + q(a.Profile) + " " + q(a.Mode) + " " + q(endpoint) + grant + `; }; `
	if a.Op == "check" {
		return cmd + "run check </dev/null", nil
	}
	cmd += `run idle </dev/null || exit 1; `
	if a.Profile != "" {
		cmd += `reload() { run reload-profile </dev/null; }; `
	} else {
		cmd += `reload() { run idle </dev/null && docker restart -t 60 "$h" >/dev/null; }; `
	}
	cmd += alephLabels +
		`owned() { [ "$(docker network inspect -f '{{.Internal}} {{index .Labels "com.hostower.aleph"}} {{index .Labels "com.hostower.aleph.hermes"}}' "$net" 2>/dev/null)" = "true $net $h" ]; }; ` +
		`pair() { logical=${1%/relay}; printf '%s\n' "$logical" | grep -Eq '^[a-z0-9][a-z0-9-]{0,30}$' && [ "$logical" != "$h" ] || return 1; ` +
		`member="$logical"; if [ "$logical" != "$1" ]; then member="$logical-relay"; fi; [ "$member" != "$h" ] || return 1; ` +
		`members="$(docker network inspect -f '{{range .Containers}}{{println .Name}}{{end}}' "$net")" || return 1; ` +
		`for c in $members; do [ "$c" = "$h" ] || [ "$c" = "$member" ] || return 1; ` +
		`if [ "$logical" != "$1" ] && [ "$c" = "$member" ]; then ares_label "$c" "$logical" relay || return 1; fi; done; }; ` +
		`drop() { if owned; then old="$(docker network inspect -f '` + alephPeerLabel + `' "$net")" || return 1; pair "$old" || return 1; ` +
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
		peer, marker, label := a.Local, a.Local, ""
		guard := `[ "$(docker inspect --type container -f '{{.State.Running}} {{index .Config.Labels "com.hostower.app"}} {{index .Config.Labels "com.docker.compose.service"}}' "$peer" 2>/dev/null)" = "true $peer aleph" ] || { echo 'hostower: 请选择同一主机上正在运行的 Aleph'; exit 1; }; `
		if a.Adapter != "" {
			peer += "-relay"
			marker += "/relay"
			label = ` --label "com.hostower.aleph.adapter=relay"`
			guard = `ares_label "$h" "$h" hermes && ares_label "$peer" ` + a.Local + ` relay && ares_label ` + a.Local + `-search ` + a.Local + ` search && ` +
				`[ "$(docker inspect --type container -f '{{.State.Running}}' "$peer" ` + a.Local + `-search | grep -cx true)" = 2 ] || { echo 'hostower: 请选择运行中的搜索适配器，并核对地址和只读授权'; exit 1; }; `
		}
		cmd += `peer=` + peer + `; [ -r "$HOME/.hostower/apps/` + a.Local + `/app.json" ] && ` + guard +
			`if ! owned; then docker network create --internal --label "com.hostower.aleph=$net" --label "com.hostower.aleph.hermes=$h" --label "com.hostower.aleph.peer=` + a.Local + `"` + label + ` "$net" >/dev/null || exit 1; created=1; fi; ` +
			`[ "$(docker network inspect -f '` + alephPeerLabel + `' "$net")" = "` + marker + `" ] || { echo 'hostower: 更换地址前请先断开原连接'; exit 1; }; ` +
			`pair ` + marker + ` || { echo 'hostower: Aleph 资源配置不一致，请检查助手的配置'; exit 1; }; ` +
			`attach() { if ! docker network inspect -f '{{range .Containers}}{{println .Name}}{{end}}' "$net" | grep -qxF "$1"; then docker network connect --alias "$2" "$net" "$1" || exit 1; attached="$attached $1"; fi; }; attach "$peer" ` + alias + `; attach "$h" "$h-$net"; `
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
